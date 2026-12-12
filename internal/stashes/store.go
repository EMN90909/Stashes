package stashes

import (
	"database/sql"
	"bytes"
	"crypto/rand"
 "crypto/sha256"
 "crypto/subtle"
 "errors"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type User struct {
	AuthID    string `json:"auth_id"`
	Email     string `json:"email"`
	GitHubID  string `json:"github_id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
}

type Release struct {
	Namespace        string `json:"namespace"`
	Name             string `json:"name"`
	Version          string `json:"version"`
	ArchiveKey       string `json:"archive_key"`
	ArchiveIntegrity string `json:"archive_integrity"`
	Entry            string `json:"entry"`
	Bytes            int64  `json:"bytes"`
	Files            int    `json:"files"`
	Yanked           bool   `json:"yanked"`
	PublishedAt      string `json:"published_at"`
}

type Package struct {
	Namespace     string    `json:"namespace"`
	Name          string    `json:"name"`
	License       string    `json:"license"`
	Description   string    `json:"description"`
	Category      string    `json:"category"`
	RepositoryURL string    `json:"repository_url"`
	Provider      string    `json:"provider"`
	OwnerGitHub   string    `json:"owner_github"`
	OwnerAuthID   string    `json:"owner_auth_id"`
	OwnerEmail    string    `json:"owner_email"`
	LatestVersion string    `json:"latest_version"`
	CreatedAt     string    `json:"created_at"`
	UpdatedAt     string    `json:"updated_at"`
	Releases      []Release `json:"releases"`
}

type NqonPackageImport struct {
	Name        string
	Version     string
	Repository  string
	License     string
	Description string
	Category    string
}

type CatalogSnapshot struct {
	Packages map[string]*Package `json:"packages"`
	Users    map[string]*User    `json:"users"`
}

type Store struct {
	mu            sync.RWMutex
	dataDir       string
	neonbaseURL   string
	neonbaseKey   string
	packages      map[string]*Package
	users         map[string]*User
	sessions      map[string]User
	publishTokens map[string]User
	neonDB        *sql.DB
}

func NewStore(dataDir string) (*Store, error) {
	if dataDir == "" {
		dataDir = filepath.Join(os.TempDir(), "stashes-data")
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "blobs"), 0755); err != nil {
		return nil, err
	}
	s := &Store{
		dataDir:       dataDir,
		neonbaseURL:   strings.TrimRight(firstNonEmpty(os.Getenv("NEONBASE_URL"), os.Getenv("NODULES_SUPABASE_URL")), "/"),
		neonbaseKey:   firstNonEmpty(os.Getenv("NEONBASE_SERVICE_KEY"), os.Getenv("NODULES_SUPABASE_ANON_KEY")),
		packages:      make(map[string]*Package),
		users:         make(map[string]*User),
		sessions:      make(map[string]User),
		publishTokens: make(map[string]User),
		neonDB:        openNeonDatabase(),
	}
	if tok := firstNonEmpty(os.Getenv("STASHES_PUBLISH_TOKEN"), os.Getenv("NODULES_PUBLISH_TOKEN")); tok != "" {
		s.publishTokens[tok] = User{GitHubID: "cli-token", Username: "noqeri-cli", AuthID: "publisher:noqeri"}
	}
	_ = s.loadFromDatabase()
	return s, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (s *Store) loadFromDatabase() error {
	// 1. Read persisted local catalog DB if present
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, "catalog.json")); err == nil {
		var snap CatalogSnapshot
		if err := json.Unmarshal(raw, &snap); err == nil {
			if snap.Packages != nil {
				s.packages = snap.Packages
			}
			if snap.Users != nil {
				s.users = snap.Users
			}
		}
	}
	// 2. Hydrate live packages & releases from Neonbase PostgreSQL REST API if configured
	if s.neonDB != nil {
		s.fetchNeonCatalogSQL()
	} else if s.neonbaseURL != "" && s.neonbaseKey != "" {
		s.fetchNeonbaseCatalog()
	}
	return nil
}

func (s *Store) fetchNeonbaseCatalog() {
	req, err := http.NewRequest(http.MethodGet, s.neonbaseURL+"/rest/v1/stashes_packages?select=*,stashes_releases(*)", nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+s.neonbaseKey)
	req.Header.Set("apikey", s.neonbaseKey)
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return
	}
	defer resp.Body.Close()
	var rows []struct {
		Namespace     string    `json:"namespace"`
		Name          string    `json:"name"`
		License       string    `json:"license"`
		Description   string    `json:"description"`
		Category      string    `json:"category"`
		RepositoryURL string    `json:"repository_url"`
		Provider      string    `json:"provider"`
		OwnerGitHub   string    `json:"owner_github_id"`
		CreatedAt     string    `json:"created_at"`
		UpdatedAt     string    `json:"updated_at"`
		Releases      []Release `json:"stashes_releases"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range rows {
		key := r.Namespace + "/" + r.Name
		latest := pickLatestVersion(r.Releases)
		s.packages[key] = &Package{
			Namespace:     r.Namespace,
			Name:          r.Name,
			License:       r.License,
			Description:   r.Description,
			Category:      r.Category,
			RepositoryURL: r.RepositoryURL,
			Provider:      r.Provider,
			OwnerGitHub:   r.OwnerGitHub,
			LatestVersion: latest,
			CreatedAt:     r.CreatedAt,
			UpdatedAt:     r.UpdatedAt,
			Releases:      r.Releases,
		}
	}
}

func ParseNqonImports(nqonText string) []NqonPackageImport {
	var out []NqonPackageImport
	blockRe := regexp.MustCompile(`(?s)packages\s*(?:=\s*)?\{(.*)\}`)
	m := blockRe.FindStringSubmatch(nqonText)
	if len(m) < 2 {
		return out
	}
	body := m[1]
	entryObjRe := regexp.MustCompile(`(?s)([A-Za-z0-9_-]+)\s*(?:=\s*)?\{([^{}]*)\}`)
	for _, em := range entryObjRe.FindAllStringSubmatch(body, -1) {
		imp := NqonPackageImport{Name: em[1], Version: ">", License: "MIT OR Apache-2.0", Category: "Libraries"}
		kvRe := regexp.MustCompile(`([A-Za-z0-9_]+)\s*=\s*(?:"([^"]*)"|([^\s,\}]+))`)
		for _, kv := range kvRe.FindAllStringSubmatch(em[2], -1) {
			val := kv[2]
			if val == "" {
				val = kv[3]
			}
			switch kv[1] {
			case "version":
				imp.Version = val
			case "repository", "repository_url":
				imp.Repository = val
			case "license":
				imp.License = val
			case "description":
				imp.Description = val
			case "category":
				imp.Category = val
			}
		}
		out = append(out, imp)
	}
	return out
}

func (s *Store) SyncFromNqonFile(nqonPath string) error {
	raw, err := os.ReadFile(nqonPath)
	if err != nil {
		return err
	}
	imports := ParseNqonImports(string(raw))
	for _, imp := range imports {
		ns := "noqeri"
		name := strings.ToLower(imp.Name)
		if strings.Contains(name, "/") {
			sp := strings.SplitN(name, "/", 2)
			ns, name = sp[0], sp[1]
		}
		// Resolve version = ">" against existing DB releases first
		if pkg, ok := s.Get(ns, name); ok && (imp.Version == ">" || imp.Version == "") {
			if latest := pickLatestVersion(pkg.Releases); latest != "" {
				continue
			}
		}
		if imp.Repository == "" {
			continue
		}
		ver := imp.Version
		if ver == "" || ver == ">" {
			ver = "0.1.0"
		}
		pack, provider, err := ImportPublicRepoToStash(imp.Repository, ns+"/"+name, ver, imp.License, imp.Description)
		if err != nil {
			continue
		}
		_, _ = s.Publish(PublishInput{
			Namespace:     ns,
			Name:          name,
			Version:       ver,
			License:       imp.License,
			Description:   imp.Description,
			Category:      imp.Category,
			RepositoryURL: imp.Repository,
			Provider:      provider,
			Actor:         "stashes-nqon",
			Pack:          pack,
		})
	}
	return nil
}

func semverTuple(v string) [3]int {
	v = strings.TrimPrefix(strings.SplitN(v, "-", 2)[0], "v")
	parts := strings.Split(v, ".")
	var t [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		t[i], _ = strconv.Atoi(parts[i])
	}
	return t
}

func compareSemver(a, b string) int {
	ta, tb := semverTuple(a), semverTuple(b)
	for i := 0; i < 3; i++ {
		if ta[i] != tb[i] {
			if ta[i] < tb[i] {
				return -1
			}
			return 1
		}
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func pickLatestVersion(releases []Release) string {
	best := ""
	for _, r := range releases {
		if r.Yanked {
			continue
		}
		if best == "" || compareSemver(r.Version, best) > 0 {
			best = r.Version
		}
	}
	return best
}

func (s *Store) ResolveVersion(ns, name, requested string) (string, bool) {
	pkg, ok := s.Get(ns, name)
	if !ok {
		return "", false
	}
	if requested == "" || requested == ">" || requested == "latest" {
		latest := pickLatestVersion(pkg.Releases)
		return latest, latest != ""
	}
	for _, r := range pkg.Releases {
		if r.Version == requested && !r.Yanked {
			return r.Version, true
		}
	}
	return "", false
}

func (s *Store) saveLocked() error {
	snap := CatalogSnapshot{Packages: s.packages, Users: s.users}
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dataDir, "catalog.json"), raw, 0644)
}

func (s *Store) CreateSession(u User) (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[u.Username] = &u
	s.sessions[tok] = u
	_ = s.saveLocked()
	return tok, nil
}

func (s *Store) LookupSession(tok string) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if u, ok := s.sessions[tok]; ok {
		return u, true
	}
	if u, ok := s.publishTokens[tok]; ok {
		return u, true
	}
	return User{}, false
}

func (s *Store) DeleteSession(tok string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, tok)
}

var ErrImmutableRelease = errors.New("immutable release already exists")
var ErrPackageOwner = errors.New("package belongs to another publisher")
var releaseVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?package stashes

import (
	"database/sql"
	"bytes"
	"crypto/rand"
 "crypto/sha256"
 "crypto/subtle"
 "errors"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type User struct {
	AuthID    string `json:"auth_id"`
	Email     string `json:"email"`
	GitHubID  string `json:"github_id"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
}

type Release struct {
	Namespace        string `json:"namespace"`
	Name             string `json:"name"`
	Version          string `json:"version"`
	ArchiveKey       string `json:"archive_key"`
	ArchiveIntegrity string `json:"archive_integrity"`
	Entry            string `json:"entry"`
	Bytes            int64  `json:"bytes"`
	Files            int    `json:"files"`
	Yanked           bool   `json:"yanked"`
	PublishedAt      string `json:"published_at"`
}

type Package struct {
	Namespace     string    `json:"namespace"`
	Name          string    `json:"name"`
	License       string    `json:"license"`
	Description   string    `json:"description"`
	Category      string    `json:"category"`
	RepositoryURL string    `json:"repository_url"`
	Provider      string    `json:"provider"`
	OwnerGitHub   string    `json:"owner_github"`
	OwnerAuthID   string    `json:"owner_auth_id"`
	OwnerEmail    string    `json:"owner_email"`
	LatestVersion string    `json:"latest_version"`
	CreatedAt     string    `json:"created_at"`
	UpdatedAt     string    `json:"updated_at"`
	Releases      []Release `json:"releases"`
}

type NqonPackageImport struct {
	Name        string
	Version     string
	Repository  string
	License     string
	Description string
	Category    string
}

type CatalogSnapshot struct {
	Packages map[string]*Package `json:"packages"`
	Users    map[string]*User    `json:"users"`
}

type Store struct {
	mu            sync.RWMutex
	dataDir       string
	neonbaseURL   string
	neonbaseKey   string
	packages      map[string]*Package
	users         map[string]*User
	sessions      map[string]User
	publishTokens map[string]User
	neonDB        *sql.DB
}

func NewStore(dataDir string) (*Store, error) {
	if dataDir == "" {
		dataDir = filepath.Join(os.TempDir(), "stashes-data")
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "blobs"), 0755); err != nil {
		return nil, err
	}
	s := &Store{
		dataDir:       dataDir,
		neonbaseURL:   strings.TrimRight(firstNonEmpty(os.Getenv("NEONBASE_URL"), os.Getenv("NODULES_SUPABASE_URL")), "/"),
		neonbaseKey:   firstNonEmpty(os.Getenv("NEONBASE_SERVICE_KEY"), os.Getenv("NODULES_SUPABASE_ANON_KEY")),
		packages:      make(map[string]*Package),
		users:         make(map[string]*User),
		sessions:      make(map[string]User),
		publishTokens: make(map[string]User),
		neonDB:        openNeonDatabase(),
	}
	if tok := firstNonEmpty(os.Getenv("STASHES_PUBLISH_TOKEN"), os.Getenv("NODULES_PUBLISH_TOKEN")); tok != "" {
		s.publishTokens[tok] = User{GitHubID: "cli-token", Username: "noqeri-cli", AuthID: "publisher:noqeri"}
	}
	_ = s.loadFromDatabase()
	return s, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (s *Store) loadFromDatabase() error {
	// 1. Read persisted local catalog DB if present
	if raw, err := os.ReadFile(filepath.Join(s.dataDir, "catalog.json")); err == nil {
		var snap CatalogSnapshot
		if err := json.Unmarshal(raw, &snap); err == nil {
			if snap.Packages != nil {
				s.packages = snap.Packages
			}
			if snap.Users != nil {
				s.users = snap.Users
			}
		}
	}
	// 2. Hydrate live packages & releases from Neonbase PostgreSQL REST API if configured
	if s.neonDB != nil {
		s.fetchNeonCatalogSQL()
	} else if s.neonbaseURL != "" && s.neonbaseKey != "" {
		s.fetchNeonbaseCatalog()
	}
	return nil
}

func (s *Store) fetchNeonbaseCatalog() {
	req, err := http.NewRequest(http.MethodGet, s.neonbaseURL+"/rest/v1/stashes_packages?select=*,stashes_releases(*)", nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+s.neonbaseKey)
	req.Header.Set("apikey", s.neonbaseKey)
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		return
	}
	defer resp.Body.Close()
	var rows []struct {
		Namespace     string    `json:"namespace"`
		Name          string    `json:"name"`
		License       string    `json:"license"`
		Description   string    `json:"description"`
		Category      string    `json:"category"`
		RepositoryURL string    `json:"repository_url"`
		Provider      string    `json:"provider"`
		OwnerGitHub   string    `json:"owner_github_id"`
		CreatedAt     string    `json:"created_at"`
		UpdatedAt     string    `json:"updated_at"`
		Releases      []Release `json:"stashes_releases"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rows); err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range rows {
		key := r.Namespace + "/" + r.Name
		latest := pickLatestVersion(r.Releases)
		s.packages[key] = &Package{
			Namespace:     r.Namespace,
			Name:          r.Name,
			License:       r.License,
			Description:   r.Description,
			Category:      r.Category,
			RepositoryURL: r.RepositoryURL,
			Provider:      r.Provider,
			OwnerGitHub:   r.OwnerGitHub,
			LatestVersion: latest,
			CreatedAt:     r.CreatedAt,
			UpdatedAt:     r.UpdatedAt,
			Releases:      r.Releases,
		}
	}
}

func ParseNqonImports(nqonText string) []NqonPackageImport {
	var out []NqonPackageImport
	blockRe := regexp.MustCompile(`(?s)packages\s*(?:=\s*)?\{(.*)\}`)
	m := blockRe.FindStringSubmatch(nqonText)
	if len(m) < 2 {
		return out
	}
	body := m[1]
	entryObjRe := regexp.MustCompile(`(?s)([A-Za-z0-9_-]+)\s*(?:=\s*)?\{([^{}]*)\}`)
	for _, em := range entryObjRe.FindAllStringSubmatch(body, -1) {
		imp := NqonPackageImport{Name: em[1], Version: ">", License: "MIT OR Apache-2.0", Category: "Libraries"}
		kvRe := regexp.MustCompile(`([A-Za-z0-9_]+)\s*=\s*(?:"([^"]*)"|([^\s,\}]+))`)
		for _, kv := range kvRe.FindAllStringSubmatch(em[2], -1) {
			val := kv[2]
			if val == "" {
				val = kv[3]
			}
			switch kv[1] {
			case "version":
				imp.Version = val
			case "repository", "repository_url":
				imp.Repository = val
			case "license":
				imp.License = val
			case "description":
				imp.Description = val
			case "category":
				imp.Category = val
			}
		}
		out = append(out, imp)
	}
	return out
}

func (s *Store) SyncFromNqonFile(nqonPath string) error {
	raw, err := os.ReadFile(nqonPath)
	if err != nil {
		return err
	}
	imports := ParseNqonImports(string(raw))
	for _, imp := range imports {
		ns := "noqeri"
		name := strings.ToLower(imp.Name)
		if strings.Contains(name, "/") {
			sp := strings.SplitN(name, "/", 2)
			ns, name = sp[0], sp[1]
		}
		// Resolve version = ">" against existing DB releases first
		if pkg, ok := s.Get(ns, name); ok && (imp.Version == ">" || imp.Version == "") {
			if latest := pickLatestVersion(pkg.Releases); latest != "" {
				continue
			}
		}
		if imp.Repository == "" {
			continue
		}
		ver := imp.Version
		if ver == "" || ver == ">" {
			ver = "0.1.0"
		}
		pack, provider, err := ImportPublicRepoToStash(imp.Repository, ns+"/"+name, ver, imp.License, imp.Description)
		if err != nil {
			continue
		}
		_, _ = s.Publish(PublishInput{
			Namespace:     ns,
			Name:          name,
			Version:       ver,
			License:       imp.License,
			Description:   imp.Description,
			Category:      imp.Category,
			RepositoryURL: imp.Repository,
			Provider:      provider,
			Actor:         "stashes-nqon",
			Pack:          pack,
		})
	}
	return nil
}

func semverTuple(v string) [3]int {
	v = strings.TrimPrefix(strings.SplitN(v, "-", 2)[0], "v")
	parts := strings.Split(v, ".")
	var t [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		t[i], _ = strconv.Atoi(parts[i])
	}
	return t
}

func compareSemver(a, b string) int {
	ta, tb := semverTuple(a), semverTuple(b)
	for i := 0; i < 3; i++ {
		if ta[i] != tb[i] {
			if ta[i] < tb[i] {
				return -1
			}
			return 1
		}
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func pickLatestVersion(releases []Release) string {
	best := ""
	for _, r := range releases {
		if r.Yanked {
			continue
		}
		if best == "" || compareSemver(r.Version, best) > 0 {
			best = r.Version
		}
	}
	return best
}

func (s *Store) ResolveVersion(ns, name, requested string) (string, bool) {
	pkg, ok := s.Get(ns, name)
	if !ok {
		return "", false
	}
	if requested == "" || requested == ">" || requested == "latest" {
		latest := pickLatestVersion(pkg.Releases)
		return latest, latest != ""
	}
	for _, r := range pkg.Releases {
		if r.Version == requested && !r.Yanked {
			return r.Version, true
		}
	}
	return "", false
}

func (s *Store) saveLocked() error {
	snap := CatalogSnapshot{Packages: s.packages, Users: s.users}
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dataDir, "catalog.json"), raw, 0644)
}

func (s *Store) CreateSession(u User) (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[u.Username] = &u
	s.sessions[tok] = u
	_ = s.saveLocked()
	return tok, nil
}

func (s *Store) LookupSession(tok string) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if u, ok := s.sessions[tok]; ok {
		return u, true
	}
	if u, ok := s.publishTokens[tok]; ok {
		return u, true
	}
	return User{}, false
}

func (s *Store) DeleteSession(tok string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, tok)
}

)

// The configured official token is scoped to publication, not login or user APIs.
func (s *Store) officialPublisher(token string) (User, bool) {
 s.mu.RLock(); defer s.mu.RUnlock()
 if token=="" { return User{},false }
 for expected,u:=range s.publishTokens { if subtle.ConstantTimeCompare([]byte(expected),[]byte(token))==1 {return u,true} }
 return User{},false
}

type PublishInput struct {
	Namespace     string
	Name          string
	Version       string
	License       string
	Description   string
	Category      string
	RepositoryURL string
	Provider      string
	Actor         string
	OwnerAuthID   string
	OwnerEmail    string
	Pack          *StashPackResult
}

func (s *Store) Publish(in PublishInput) (*Package, error) {
 if !validIdent.MatchString(in.Namespace)||!validIdent.MatchString(in.Name)||!releaseVersion.MatchString(in.Version)||in.Pack==nil {return nil,fmt.Errorf("invalid package release")}
 if in.Pack.Bytes!=int64(len(in.Pack.Archive))||len(in.Pack.Archive)==0||len(in.Pack.Archive)>MaxStashBytes {return nil,fmt.Errorf("invalid archive size")}
 digest:=sha256.Sum256(in.Pack.Archive)
 if in.Pack.Integrity!="sha256:"+hex.EncodeToString(digest[:]) {return nil,fmt.Errorf("archive integrity mismatch")}
 if in.OwnerAuthID=="publisher:noqeri"&&in.Namespace!="noqeri" {return nil,ErrPackageOwner}
 key:=in.Namespace+"/"+in.Name
 archiveKey:=fmt.Sprintf("%s/%s/%s-%s.stash",in.Namespace,in.Name,in.Name,in.Version)
 s.mu.Lock();defer s.mu.Unlock()
 old,exists:=s.packages[key]
 if exists {
   if old.OwnerAuthID!="" && old.OwnerAuthID!=in.OwnerAuthID && !(in.OwnerAuthID=="publisher:noqeri"&&in.Namespace=="noqeri") {return nil,ErrPackageOwner}
   for _,r:=range old.Releases {if r.Version==in.Version {return nil,ErrImmutableRelease}}
 }
 // A remote REST-only fallback cannot establish atomic immutable publication.
 if s.neonDB==nil && (s.neonbaseURL!=""||firstNonEmpty(os.Getenv("NEONBASE_DATABASE_URL"),os.Getenv("DATABASE_URL"))!="") {return nil,fmt.Errorf("transactional registry storage unavailable")}
 now:=time.Now().UTC().Format(time.RFC3339)
 rel:=Release{Namespace:in.Namespace,Name:in.Name,Version:in.Version,ArchiveKey:archiveKey,ArchiveIntegrity:in.Pack.Integrity,Entry:in.Pack.Entry,Bytes:in.Pack.Bytes,Files:in.Pack.Files,PublishedAt:now}
 var pkg *Package
 if exists {
   cp:=*old;cp.Releases=append([]Release(nil),old.Releases...);pkg=&cp
 } else {
   pkg=&Package{Namespace:in.Namespace,Name:in.Name,License:in.License,Description:in.Description,Category:firstNonEmpty(in.Category,"Libraries"),RepositoryURL:in.RepositoryURL,Provider:in.Provider,OwnerGitHub:in.Actor,OwnerAuthID:in.OwnerAuthID,OwnerEmail:in.OwnerEmail,CreatedAt:now}
 }
 pkg.UpdatedAt=now;pkg.Releases=append([]Release{rel},pkg.Releases...);pkg.LatestVersion=pickLatestVersion(pkg.Releases)
 if s.neonDB!=nil {
   if err:=s.publishNeonSQL(in,archiveKey);err!=nil{return nil,err}
   // Database bytes are authoritative. No overwriteable cache is used.
   s.packages[key]=pkg
 } else {
   blobPath:=filepath.Join(s.dataDir,"blobs",strings.ReplaceAll(archiveKey,"/","_"))
   f,err:=os.OpenFile(blobPath,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0644)
   if os.IsExist(err){return nil,ErrImmutableRelease}
   if err!=nil{return nil,err}
   if _,err=f.Write(in.Pack.Archive);err==nil {err=f.Sync()}
   if closeErr:=f.Close();err==nil {err=closeErr}
   if err!=nil{_ = os.Remove(blobPath);return nil,err}
   s.packages[key]=pkg
   if err=s.saveLocked();err!=nil {if exists{s.packages[key]=old}else{delete(s.packages,key)};_ = os.Remove(blobPath);return nil,err}
 }
 cp:=*pkg;cp.Releases=append([]Release(nil),pkg.Releases...);return &cp,nil
}

func (s *Store) syncToNeonbase(in PublishInput, archiveKey string) {
	objURL := fmt.Sprintf("%s/storage/v1/object/stashes/%s", s.neonbaseURL, archiveKey)
	req, err := http.NewRequest(http.MethodPost, objURL, bytes.NewReader(in.Pack.Archive))
	if err == nil {
		req.Header.Set("Authorization", "Bearer "+s.neonbaseKey)
		req.Header.Set("apikey", s.neonbaseKey)
		req.Header.Set("Content-Type", "application/vnd.noqeri.stash")
		req.Header.Set("x-upsert", "false")
		_, _ = (&http.Client{Timeout: 10 * time.Second}).Do(req)
	}
	meta, _ := json.Marshal(map[string]any{
		"namespace":      in.Namespace,
		"name":           in.Name,
		"license":        in.License,
		"description":    in.Description,
		"category":       in.Category,
		"repository_url": in.RepositoryURL,
		"provider":       in.Provider,
	})
	mreq, err := http.NewRequest(http.MethodPost, s.neonbaseURL+"/rest/v1/stashes_packages", bytes.NewReader(meta))
	if err == nil {
		mreq.Header.Set("Authorization", "Bearer "+s.neonbaseKey)
		mreq.Header.Set("apikey", s.neonbaseKey)
		mreq.Header.Set("Content-Type", "application/json")
		mreq.Header.Set("Prefer", "resolution=merge-duplicates")
		_, _ = (&http.Client{Timeout: 10 * time.Second}).Do(mreq)
	}
}

func (s *Store) List(query, category, sortBy string) []*Package {
	s.mu.RLock()
	defer s.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(query))
	cat := strings.ToLower(strings.TrimSpace(category))
	var out []*Package
	for _, p := range s.packages {
		if cat != "" && cat != "all" && strings.ToLower(p.Category) != cat {
			continue
		}
		if q != "" {
			hay := strings.ToLower(p.Namespace + "/" + p.Name + " " + p.Description + " " + p.License + " " + p.Category)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		cp := *p
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool {
		switch sortBy {
		case "name-desc":
			return out[i].Name > out[j].Name
		case "category":
			if out[i].Category != out[j].Category {
				return out[i].Category < out[j].Category
			}
			return out[i].Name < out[j].Name
		case "recent":
			return out[i].UpdatedAt > out[j].UpdatedAt
		default:
			return out[i].Name < out[j].Name
		}
	})
	return out
}

func (s *Store) Get(ns, name string) (*Package, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.packages[ns+"/"+name]
	if !ok {
		return nil, false
	}
	cp := *p
	return &cp, true
}

func (s *Store) ReadBlob(ns, name, ver string) ([]byte, string, error) {
	resolved, ok := s.ResolveVersion(ns, name, ver)
 if !ok {return nil,"",os.ErrNotExist}
 ver=resolved
 if s.neonDB!=nil {data,err:=s.readNeonBlob(ns,name,ver);return data,fmt.Sprintf("%s-%s.stash",name,ver),err}
	archiveKey := fmt.Sprintf("%s/%s/%s-%s.stash", ns, name, name, ver)
	blobPath := filepath.Join(s.dataDir, "blobs", strings.ReplaceAll(archiveKey, "/", "_"))
	data, err := os.ReadFile(blobPath)
	if err != nil && s.neonDB != nil {
		data, err = s.readNeonBlob(ns, name, ver)
	}
	return data, fmt.Sprintf("%s-%s.stash", name, ver), err
}
