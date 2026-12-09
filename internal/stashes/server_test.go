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

func newTestServer(t *testing.T) (*Store, *httptest.Server) {
	t.Helper()
	dataDir := t.TempDir()
	store, err := NewStore(dataDir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	webDir := filepath.Join("..", "..", "web")
	srv := NewServer(store, os.DirFS(webDir))
	return store, httptest.NewServer(srv)
}

func makeTempGitRepo(t *testing.T, name string) string {
	t.Helper()
	repoDir := filepath.Join(t.TempDir(), name)
	_ = os.MkdirAll(filepath.Join(repoDir, "src"), 0755)
	_ = os.WriteFile(filepath.Join(repoDir, "src", "main.noqeri"), []byte("print(\""+name+" ready\")\n"), 0644)
	if err := os.WriteFile(filepath.Join(repoDir, "project.nqon"), []byte("name = \""+name+"\"\nversion = \"1.0.0\"\nentry = \"src/main.noqeri\"\n"), 0644); err != nil { t.Fatal(err) }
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
	return repoDir
}

func TestNoPlaceholderSeedsOnEmptyDB(t *testing.T) {
	store, ts := newTestServer(t)
	defer ts.Close()
	if got := len(store.List("", "", "")); got != 0 {
		t.Fatalf("expected 0 placeholder packages on fresh DB, got %d", got)
	}
}

func TestNqonImportTernVeenerAndVersionLatest(t *testing.T) {
	t.Setenv("STASHES_ALLOW_LOCAL_REPO", "1")
	store, ts := newTestServer(t)
	defer ts.Close()

	ternRepo := makeTempGitRepo(t, "tern")
	veenerRepo := makeTempGitRepo(t, "Veener")

	nqonPath := filepath.Join(t.TempDir(), "stashes.nqon")
	nqonContent := `name = stashes
version = >
packages {
    tern = {
        version = ">"
        repository = "file://` + ternRepo + `"
        license = "MIT OR Apache-2.0"
        description = "Tern library"
        category = "Libraries"
    }
    veener = {
        version = ">"
        repository = "file://` + veenerRepo + `"
        license = "MIT OR Apache-2.0"
        description = "Veener library"
        category = "Web & Network"
    }
}
`
	if err := os.WriteFile(nqonPath, []byte(nqonContent), 0644); err != nil {
		t.Fatal(err)
	}
	if err := store.SyncFromNqonFile(nqonPath); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Get("noqeri", "tern"); !ok {
		t.Fatal("expected tern imported from stashes.nqon")
	}
	if _, ok := store.Get("noqeri", "veener"); !ok {
		t.Fatal("expected veener imported from stashes.nqon")
	}

	// Publish a newer version of tern (1.2.0) and verify version = ">" resolves to 1.2.0
	pack, err := PackDirectoryToStash(ternRepo, "noqeri/tern", "1.2.0", "MIT OR Apache-2.0", "Tern v1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Publish(PublishInput{
		Namespace: "noqeri", Name: "tern", Version: "1.2.0",
		License: "MIT OR Apache-2.0", Description: "Tern v1.2.0",
		Category: "Libraries", Provider: "github", Actor: "emn", Pack: pack,
	}); err != nil {
		t.Fatal(err)
	}
	resolved, ok := store.ResolveVersion("noqeri", "tern", ">")
	if !ok || resolved != "1.2.0" {
		t.Fatalf("expected version '>' to resolve to 1.2.0, got %q (ok=%v)", resolved, ok)
	}

	// Download using version = ">" via HTTP
	dl, err := http.Get(ts.URL + "/api/v1/packages/noqeri/tern/%3E/download")
	if err != nil {
		t.Fatal(err)
	}
	defer dl.Body.Close()
	if dl.StatusCode != http.StatusOK {
		t.Fatalf("download latest status=%d", dl.StatusCode)
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(dl.Body)
	if files, _, err := VerifyStashBytes(buf.Bytes()); err != nil || files == 0 {
		t.Fatalf("VerifyStashBytes failed: %v", err)
	}
}

func TestProviderValidation(t *testing.T) {
	for _, okURL := range []string{
		"https://github.com/EMN90909/tern",
		"https://github.com/EMN90909/Veener",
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
	t.Setenv("STASHES_ENABLE_DEV_AUTH", "1")
	t.Setenv("RENDER", "")
	t.Setenv("STASHES_ALLOW_LOCAL_REPO", "1")
	_, ts := newTestServer(t)
	defer ts.Close()

	unauth, err := http.Post(ts.URL+"/api/v1/publish", "application/json", bytes.NewBufferString(`{"name":"demo","license":"MIT","description":"desc","repository_url":"https://github.com/a/b"}`))
	if err != nil {
		t.Fatal(err)
	}
	unauth.Body.Close()
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", unauth.StatusCode)
	}

	repoDir := makeTempGitRepo(t, "stashed-demo")
	loginResp, err := http.Post(ts.URL+"/api/v1/auth/github-dev", "application/json", bytes.NewBufferString(`{"username":"emn90909"}`))
	if err != nil {
		t.Fatal(err)
	}
	cookies := loginResp.Cookies()
	loginResp.Body.Close()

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
		t.Fatalf("expected 201 Created, got %d", pubResp.StatusCode)
	}
}

func TestDevAuthDisabledByDefault(t *testing.T) {
    t.Setenv("STASHES_ENABLE_DEV_AUTH", "")
    _, ts := newTestServer(t)
    defer ts.Close()
    for _, route := range []string{"/auth/github", "/auth/github/callback", "/api/v1/auth/github-dev"} {
        resp, err := http.Post(ts.URL+route, "application/json", bytes.NewBufferString("{}"))
        if err != nil { t.Fatal(err) }
        resp.Body.Close()
        if resp.StatusCode != http.StatusNotFound { t.Fatalf("%s: expected 404, got %d", route, resp.StatusCode) }
    }
}
