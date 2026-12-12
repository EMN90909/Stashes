package stashes

import (
	"encoding/base64"
	"encoding/json"
 "errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var validIdent = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

type Server struct {
	store *Store
	webFS fs.FS
	mux   *http.ServeMux
}

func NewServer(store *Store, webFS fs.FS) *Server {
	s := &Server{store: store, webFS: webFS, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("/health", s.handleHealth)
	s.mux.HandleFunc("/", s.handleIndex)
	s.mux.HandleFunc("/publish", s.handlePublishPage)
	s.mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) { s.serveWebFile(w, "auth.html", "text/html; charset=utf-8") })
	s.mux.HandleFunc("/packages", func(w http.ResponseWriter, r *http.Request) { s.serveWebFile(w, "packages.html", "text/html; charset=utf-8") })
	s.mux.HandleFunc("/assets/", s.handleAssets)
	s.mux.HandleFunc("/auth/github", s.handleGitHubLogin)
	s.mux.HandleFunc("/auth/github/callback", s.handleGitHubCallback)
	s.mux.HandleFunc("/api/v1/auth/github-dev", s.handleGitHubDevLogin)
	s.mux.HandleFunc("/api/v1/auth/signup", s.handleAuthSignUp)
	s.mux.HandleFunc("/api/v1/auth/signin", s.handleAuthSignIn)
	s.mux.HandleFunc("/api/v1/auth/signout", s.handleAuthSignOut)
	s.mux.HandleFunc("/api/v1/auth/logout", s.handleLogout)
	s.mux.HandleFunc("/api/v1/me", s.handleMe)
	s.mux.HandleFunc("/v1/search", s.handleSearch)
	s.mux.HandleFunc("/v1/index", s.handleRegistryIndex)
	s.mux.HandleFunc("/v1/index/", s.handleRegistryIndex)
	s.mux.HandleFunc("/v1/packages/", s.handleRegistryPackage)
	s.mux.HandleFunc("/api/v1/packages", s.handlePackages)
	s.mux.HandleFunc("/api/v1/packages/", s.handlePackageDetailOrDownload)
	s.mux.HandleFunc("/api/v1/me/packages", s.handleUserPackages)
	s.mux.HandleFunc("/api/v1/me/packages/", s.handleUpdatePackage)
	s.mux.HandleFunc("/api/v1/publish", s.handlePublishAPI)
	s.mux.HandleFunc("/v1/publish", s.handlePublishAPI)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) currentUser(r *http.Request) (User, bool) {
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		tok := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if u, ok := s.store.LookupSession(tok); ok && os.Getenv("STASHES_ENABLE_DEV_AUTH") == "1" && os.Getenv("RENDER") != "true" {
			return u, true
		}
	}
	if c, err := r.Cookie("stashes_access"); err == nil && c.Value != "" {
		if u, ok := s.supabaseCurrentUser(c.Value); ok { return u, true }
	}
	if c, err := r.Cookie("stashes_session"); err == nil && c.Value != "" && os.Getenv("STASHES_ENABLE_DEV_AUTH") == "1" && os.Getenv("RENDER") != "true" {
		if u, ok := s.store.LookupSession(c.Value); ok {
			return u, true
		}
	}
	return User{}, false
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "stashes", "format": ".stash", "immutableReleases": s.store.neonDB != nil})
}

func (s *Server) serveWebFile(w http.ResponseWriter, name, contentType string) {
	data, err := fs.ReadFile(s.webFS, name)
	if err != nil {
		http.NotFound(w, &http.Request{})
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	s.serveWebFile(w, "index.html", "text/html; charset=utf-8")
}

func (s *Server) handlePublishPage(w http.ResponseWriter, r *http.Request) {
	s.serveWebFile(w, "publish.html", "text/html; charset=utf-8")
}

func (s *Server) handleAssets(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/assets/")
	ct := "application/octet-stream"
	switch {
	case strings.HasSuffix(name, ".css"):
		ct = "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".js"):
		ct = "application/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".svg"):
		ct = "image/svg+xml"
	case strings.HasSuffix(name, ".noqeri"):
		ct = "text/plain; charset=utf-8"
	}
	data, err := fs.ReadFile(s.webFS, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleGitHubLogin(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("STASHES_ENABLE_DEV_AUTH") != "1" || os.Getenv("RENDER") == "true" {
		http.NotFound(w, r)
		return
	}
	clientID := os.Getenv("GITHUB_CLIENT_ID")
	if clientID != "" {
		redirect := fmt.Sprintf("https://github.com/login/oauth/authorize?client_id=%s&scope=read:user", url.QueryEscape(clientID))
		http.Redirect(w, r, redirect, http.StatusFound)
		return
	}
	// Local/dev GitHub OAuth flow when GITHUB_CLIENT_ID is not configured
	username := r.URL.Query().Get("user")
	if username == "" {
		username = "EMN90909"
	}
	http.Redirect(w, r, "/auth/github/callback?code=dev&user="+url.QueryEscape(username), http.StatusFound)
}

func (s *Server) handleGitHubCallback(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("STASHES_ENABLE_DEV_AUTH") != "1" || os.Getenv("RENDER") == "true" {
		http.NotFound(w, r)
		return
	}
	username := r.URL.Query().Get("user")
	if username == "" {
		username = "EMN90909"
	}
	cleanUser := strings.ToLower(regexp.MustCompile(`[^a-zA-Z0-9-]`).ReplaceAllString(username, "-"))
	u := User{
		GitHubID:  "gh-" + cleanUser,
		Username:  cleanUser,
		AvatarURL: "https://github.com/" + username + ".png",
	}
	tok, err := s.store.CreateSession(u)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session creation failed"})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "stashes_session",
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/publish", http.StatusFound)
}

func (s *Server) handleGitHubDevLogin(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("STASHES_ENABLE_DEV_AUTH") != "1" || os.Getenv("RENDER") == "true" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Username string `json:"username"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
	if strings.TrimSpace(body.Username) == "" {
		body.Username = "EMN90909"
	}
	cleanUser := strings.ToLower(regexp.MustCompile(`[^a-zA-Z0-9-]`).ReplaceAllString(body.Username, "-"))
	u := User{
		GitHubID:  "gh-" + cleanUser,
		Username:  cleanUser,
		AvatarURL: "https://github.com/" + body.Username + ".png",
	}
	tok, err := s.store.CreateSession(u)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "session error"})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "stashes_session",
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "user": u})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost { writeJSON(w, 405, map[string]string{"error":"method not allowed"}); return }
	s.clearAuthCookie(w)
	if c, err := r.Cookie("stashes_session"); err == nil {
		s.store.DeleteSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "stashes_session", Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	if u, ok := s.currentUser(r); ok {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "user": u})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	cat := r.URL.Query().Get("category")
	sortBy := r.URL.Query().Get("sort")
	all := s.store.List(q, cat, sortBy)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 { page = 1 }
	perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if perPage < 1 || perPage > 50 { perPage = 50 }
	start := (page - 1) * perPage
	if start > len(all) { start = len(all) }
	end := start + perPage
	if end > len(all) { end = len(all) }
	pages := (len(all) + perPage - 1) / perPage
	if pages == 0 { pages = 1 }
	writeJSON(w, http.StatusOK, map[string]any{"packages": all[start:end], "count": len(all), "page": page, "per_page": perPage, "total_pages": pages})
}

func (s *Server) handlePackages(w http.ResponseWriter, r *http.Request) {
	s.handleSearch(w, r)
}

func (s *Server) handlePackageDetailOrDownload(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/packages/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 2 {
		pkg, ok := s.store.Get(parts[0], parts[1])
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "package not found"})
			return
		}
		writeJSON(w, http.StatusOK, pkg)
		return
	}
	if len(parts) == 4 && parts[3] == "download" {
		data, filename, err := s.store.ReadBlob(parts[0], parts[1], parts[2])
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": ".stash archive not found"})
			return
		}
		w.Header().Set("Content-Type", "application/vnd.noqeri.stash")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "invalid package path"})
}

func (s *Server) handlePublishAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	user, ok := s.currentUser(r)
 official:=false
 if !ok && strings.HasPrefix(r.Header.Get("Authorization"),"Bearer ") {
    user,ok=s.store.officialPublisher(strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer ")))
    official=ok
 }
 if !ok {
        writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authenticated publisher required"})
		return
	}
	var req struct {
		Namespace     string `json:"namespace"`
		Name          string `json:"name"`
		Version       string `json:"version"`
		License       string `json:"license"`
		Description   string `json:"description"`
		Category      string `json:"category"`
		RepositoryURL string `json:"repository_url"`
		ArchiveBase64 string `json:"archive_base64"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024*1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	rawName := strings.TrimSpace(req.Name)
	ns := strings.TrimSpace(req.Namespace)
	if strings.Contains(rawName, "/") {
		sp := strings.SplitN(rawName, "/", 2)
		ns, rawName = strings.TrimSpace(sp[0]), strings.TrimSpace(sp[1])
	}
	if ns == "" {
		ns = user.Username
	}
	if ns == "" {
		ns = "noqeri"
	}
	ns = strings.ToLower(ns)
	name := strings.ToLower(rawName)
 if official && (ns!="noqeri"||req.ArchiveBase64=="") {writeJSON(w,403,map[string]string{"error":"official token requires a noqeri namespace archive"});return}
	if !validIdent.MatchString(ns) || !validIdent.MatchString(name) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name must be lowercase alphanumeric/hyphen (e.g. my-lib or user/my-lib)"})
		return
	}
	lic := strings.TrimSpace(req.License)
	desc := strings.TrimSpace(req.Description)
	if lic == "" || desc == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name, license, and description are required"})
		return
	}
	ver := strings.TrimSpace(req.Version)
	if ver == "" {
		ver = "0.1.0"
	}

	var pack *StashPackResult
	provider := "cli"
	cleanRepo := strings.TrimSpace(req.RepositoryURL)
	if req.ArchiveBase64 != "" {
		raw, err := base64.StdEncoding.DecodeString(req.ArchiveBase64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid base64 archive"})
			return
		}
		files, integrity, entry, err := inspectStashBytes(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if official {if err:=verifyOfficialManifest(raw,ns+"/"+name,ver);err!=nil{writeJSON(w,400,map[string]string{"error":err.Error()});return}}
        pack = &StashPackResult{Archive: raw, Integrity: integrity, Bytes: int64(len(raw)), Files: files, Entry: entry}
	} else if cleanRepo != "" {
		var err error
		pack, provider, err = ImportPublicRepoToStash(cleanRepo, ns+"/"+name, ver, lic, desc)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	} else {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provide a public GitHub, GitLab, or Bitbucket repository_url (or archive_base64)"})
		return
	}

	pkg, err := s.store.Publish(PublishInput{
		Namespace:     ns,
		Name:          name,
		Version:       ver,
		License:       lic,
		Description:   desc,
		Category:      req.Category,
		RepositoryURL: cleanRepo,
		Provider:      provider,
		Actor:         user.Username,
		OwnerAuthID:   user.AuthID,
		OwnerEmail:    user.Email,
		Pack:          pack,
	})
	if err != nil {
        if errors.Is(err,ErrImmutableRelease){writeJSON(w,409,map[string]string{"error":"immutable release already exists"});return}
        if errors.Is(err,ErrPackageOwner){writeJSON(w,403,map[string]string{"error":"package belongs to another publisher"});return}
        writeJSON(w, http.StatusInternalServerError, map[string]string{"error":"publication failed"})
        return
    }
    writeJSON(w, http.StatusCreated, map[string]any{
		"ok":      true,
		"package": pkg,
		"stash":   fmt.Sprintf("/api/v1/packages/%s/%s/%s/download", ns, name, ver),
	})
}
