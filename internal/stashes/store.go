package stashes

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type User struct {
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
	LatestVersion string    `json:"latest_version"`
	CreatedAt     string    `json:"created_at"`
	UpdatedAt     string    `json:"updated_at"`
	Releases      []Release `json:"releases"`
}

type CatalogSnapshot struct {
	Packages map[string]*Package `json:"packages"`
	Users    map[string]*User    `json:"users"`
}

type Store struct {
	mu               sync.RWMutex
	dataDir          string
	neonbaseURL      string
	neonbaseKey      string
	packages         map[string]*Package
	users            map[string]*User
	sessions         map[string]User
	publishTokens    map[string]User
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
	}
	if tok := firstNonEmpty(os.Getenv("STASHES_PUBLISH_TOKEN"), os.Getenv("NODULES_PUBLISH_TOKEN")); tok != "" {
		s.publishTokens[tok] = User{GitHubID: "cli-token", Username: "noqeri-cli"}
	}
	_ = s.load()
	if len(s.packages) == 0 {
		s.seedDefaults()
	}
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

func (s *Store) seedDefaults() {
	type seed struct {
		ns, name, ver, lic, cat, desc, repo string
	}
	seeds := []seed{
		{"noqeri", "nqon", "0.4.0", "Apache-2.0", "Data & Formats", "Noqeri Object Notation (.nqon) parser, serializer, and > latest-version resolver with 36 language bindings.", "https://github.com/EMN90909/NQON"},
		{"noqeri", "nqonl", "0.2.0", "Apache-2.0", "Data & Formats", "High-speed line-oriented Noqeri Object Notation streaming engine backed by libnqonl C ABI.", "https://github.com/EMN90909/NQONL"},
		{"noqeri", "nqsv", "0.2.0", "0BSD", "Data & Formats", "SIMD-friendly space-separated tabular data format (35x faster than CSV/TSV) with 36 language bindings.", "https://github.com/EMN90909/NQSV"},
		{"noqeri", "nqnx", "0.2.0", "MIT", "AI & Compute", "Zero-copy native tensor/GEMM/softmax runtime with i-p-k vectorization and 36 language bindings.", "https://github.com/EMN90909/NQNX"},
		{"noqeri", "cli", "0.3.0", "MIT OR Apache-2.0", "Tooling", "Official Stashes CLI for .stash packaging, publishing, and dependency resolution.", "https://github.com/EMN90909/noqeri-cli"},
		{"noqeri", "noqeri-http", "0.2.0", "MIT OR Apache-2.0", "Web & Network", "Native HTTP/1.1 & TLS client/server primitives for Noqeri.", "https://github.com/EMN90909/noqeri-http"},
		{"noqeri", "noqeri-json", "0.2.0", "MIT OR Apache-2.0", "Data & Formats", "Streaming JSON parser and encoder with zero-allocation token scanning.", "https://github.com/EMN90909/noqeri-json"},
		{"noqeri", "noqeri-crypto", "0.2.0", "MIT OR Apache-2.0", "Security", "SHA-256, HMAC, Ed25519, and constant-time crypto primitives for Noqeri.", "https://github.com/EMN90909/noqeri-crypto"},
		{"noqeri", "noqeri-web", "0.2.0", "MIT OR Apache-2.0", "Web & Network", "Declarative Noqeri view {} UI compiler and DOM hydrator.", "https://github.com/EMN90909/noqeri-web"},
	}
	tmpRoot, err := os.MkdirTemp("", "stashes-seed-*")
	if err != nil {
		return
	}
	defer os.RemoveAll(tmpRoot)

	for _, sd := range seeds {
		pkgDir := filepath.Join(tmpRoot, sd.name)
		_ = os.MkdirAll(filepath.Join(pkgDir, "src"), 0755)
		_ = os.WriteFile(filepath.Join(pkgDir, "src", "main.noqeri"), []byte(fmt.Sprintf("// %s/%s@%s\nprint(\"%s ready\")\n", sd.ns, sd.name, sd.ver, sd.name)), 0644)
		res, err := PackDirectoryToStash(pkgDir, sd.ns+"/"+sd.name, sd.ver, sd.lic, sd.desc)
		if err != nil {
			continue
		}
		_, _ = s.Publish(PublishInput{
			Namespace:     sd.ns,
			Name:          sd.name,
			Version:       sd.ver,
			License:       sd.lic,
			Description:   sd.desc,
			Category:      sd.cat,
			RepositoryURL: sd.repo,
			Provider:      "github",
			Actor:         "EMN90909",
			Pack:          res,
		})
	}
}

func (s *Store) load() error {
	raw, err := os.ReadFile(filepath.Join(s.dataDir, "catalog.json"))
	if err != nil {
		return err
	}
	var snap CatalogSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return err
	}
	if snap.Packages != nil {
		s.packages = snap.Packages
	}
	if snap.Users != nil {
		s.users = snap.Users
	}
	return nil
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
	Pack          *StashPackResult
}

func (s *Store) Publish(in PublishInput) (*Package, error) {
	key := in.Namespace + "/" + in.Name
	archiveKey := fmt.Sprintf("%s/%s/%s-%s.stash", in.Namespace, in.Name, in.Name, in.Version)
	blobPath := filepath.Join(s.dataDir, "blobs", strings.ReplaceAll(archiveKey, "/", "_"))
	if err := os.WriteFile(blobPath, in.Pack.Archive, 0644); err != nil {
		return nil, err
	}

	if s.neonbaseURL != "" && s.neonbaseKey != "" {
		go s.syncToNeonbase(in, archiveKey)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	rel := Release{
		Namespace:        in.Namespace,
		Name:             in.Name,
		Version:          in.Version,
		ArchiveKey:       archiveKey,
		ArchiveIntegrity: in.Pack.Integrity,
		Entry:            in.Pack.Entry,
		Bytes:            in.Pack.Bytes,
		Files:            in.Pack.Files,
		PublishedAt:      now,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	pkg, ok := s.packages[key]
	if !ok {
		cat := in.Category
		if cat == "" {
			cat = "Libraries"
		}
		pkg = &Package{
			Namespace:     in.Namespace,
			Name:          in.Name,
			License:       in.License,
			Description:   in.Description,
			Category:      cat,
			RepositoryURL: in.RepositoryURL,
			Provider:      in.Provider,
			OwnerGitHub:   in.Actor,
			CreatedAt:     now,
		}
		s.packages[key] = pkg
	} else {
		pkg.License = in.License
		pkg.Description = in.Description
		if in.RepositoryURL != "" {
			pkg.RepositoryURL = in.RepositoryURL
		}
	}
	pkg.UpdatedAt = now
	pkg.LatestVersion = in.Version
	replaced := false
	for i := range pkg.Releases {
		if pkg.Releases[i].Version == in.Version {
			pkg.Releases[i] = rel
			replaced = true
			break
		}
	}
	if !replaced {
		pkg.Releases = append([]Release{rel}, pkg.Releases...)
	}
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	cp := *pkg
	return &cp, nil
}

func (s *Store) syncToNeonbase(in PublishInput, archiveKey string) {
	// Upload .stash archive to Neonbase Object Storage bucket "stashes"
	objURL := fmt.Sprintf("%s/storage/v1/object/stashes/%s", s.neonbaseURL, archiveKey)
	req, err := http.NewRequest(http.MethodPost, objURL, bytes.NewReader(in.Pack.Archive))
	if err == nil {
		req.Header.Set("Authorization", "Bearer "+s.neonbaseKey)
		req.Header.Set("apikey", s.neonbaseKey)
		req.Header.Set("Content-Type", "application/vnd.noqeri.stash")
		req.Header.Set("x-upsert", "true")
		_, _ = (&http.Client{Timeout: 10 * time.Second}).Do(req)
	}
	// Upsert metadata row into Neonbase PostgreSQL REST API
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
	archiveKey := fmt.Sprintf("%s/%s/%s-%s.stash", ns, name, name, ver)
	blobPath := filepath.Join(s.dataDir, "blobs", strings.ReplaceAll(archiveKey, "/", "_"))
	data, err := os.ReadFile(blobPath)
	return data, fmt.Sprintf("%s-%s.stash", name, ver), err
}
