package stashes

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	dataDir := t.TempDir()
	store, err := NewStore(dataDir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	webDir := filepath.Join("..", "..", "web")
	srv := NewServer(store, os.DirFS(webDir))
	return httptest.NewServer(srv)
}

func TestStashesBrowseAndDownload(t *testing.T) {
	ts := newTestServer(t)
	defer ts.Close()

	for _, path := range []string{"/", "/publish", "/health", "/api/v1/packages", "/v1/search?q=nqon"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status=%d", path, resp.StatusCode)
		}
	}

	dl, err := http.Get(ts.URL + "/api/v1/packages/noqeri/nqon/0.4.0/download")
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	defer dl.Body.Close()
	if dl.StatusCode != http.StatusOK {
		t.Fatalf("download status=%d", dl.StatusCode)
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(dl.Body)
	files, _, err := VerifyStashBytes(buf.Bytes())
	if err != nil || files == 0 {
		t.Fatalf("VerifyStashBytes failed: files=%d err=%v", files, err)
	}
}

func TestProviderValidation(t *testing.T) {
	for _, okURL := range []string{
		"https://github.com/EMN90909/NQON",
		"https://gitlab.com/example/my-lib",
		"https://bitbucket.org/example/my-lib",
	} {
		p, _, err := ValidatePublicRepoURL(okURL)
		if err != nil || p == "" {
			t.Fatalf("expected valid URL %s, got err=%v", okURL, err)
		}
	}
	if _, _, err := ValidatePublicRepoURL("https://evil.example.com/a/b"); err == nil {
		t.Fatal("expected error for unsupported host")
	}
}

func TestPublishRequiresGitHubAndImportsRepo(t *testing.T) {
	t.Setenv("STASHES_ALLOW_LOCAL_REPO", "1")
	ts := newTestServer(t)
	defer ts.Close()

	// 1. Unauthenticated publish must fail 401
	unauth, err := http.Post(ts.URL+"/api/v1/publish", "application/json", bytes.NewBufferString(`{"name":"demo","license":"MIT","description":"desc","repository_url":"https://github.com/a/b"}`))
	if err != nil {
		t.Fatal(err)
	}
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", unauth.StatusCode)
	}

	// 2. Create a local git repo to simulate GitHub/GitLab/Bitbucket public repo import
	repoDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(repoDir, "src"), 0755)
	_ = os.WriteFile(filepath.Join(repoDir, "src", "main.noqeri"), []byte("print(\"from stash\")\n"), 0644)
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "test@noqeri.dev"},
		{"config", "user.name", "Test"},
		{"add", "."},
		{"commit", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repoDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v (%s)", args, err, string(out))
		}
	}

	// 3. Sign in with GitHub dev endpoint
	loginResp, err := http.Post(ts.URL+"/api/v1/auth/github-dev", "application/json", bytes.NewBufferString(`{"username":"emn90909"}`))
	if err != nil {
		t.Fatal(err)
	}
	cookies := loginResp.Cookies()
	loginResp.Body.Close()
	if len(cookies) == 0 {
		t.Fatal("expected stashes_session cookie")
	}

	// 4. Publish package from repo URL
	payload, _ := json.Marshal(map[string]string{
		"name":           "stashed-demo",
		"version":        "1.0.0",
		"license":        "MIT",
		"description":    "Demo library imported from Git repo",
		"repository_url": "file://" + repoDir,
		"category":       "Libraries",
	})
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/publish", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	pubResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer pubResp.Body.Close()
	if pubResp.StatusCode != http.StatusCreated {
		var b bytes.Buffer
		_, _ = b.ReadFrom(pubResp.Body)
		t.Fatalf("expected 201 Created, got %d: %s", pubResp.StatusCode, b.String())
	}

	// 5. Verify .stash download works
	dl, err := http.Get(ts.URL + "/api/v1/packages/emn90909/stashed-demo/1.0.0/download")
	if err != nil {
		t.Fatal(err)
	}
	defer dl.Body.Close()
	if dl.StatusCode != http.StatusOK {
		t.Fatalf("download status=%d", dl.StatusCode)
	}
}
