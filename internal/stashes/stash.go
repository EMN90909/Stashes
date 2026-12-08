package stashes

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	MaxStashBytes = 20 * 1024 * 1024
	MaxStashFiles = 512
)

type StashPackResult struct {
	Archive   []byte
	Integrity string
	Bytes     int64
	Files     int
	Entry     string
}

func ValidatePublicRepoURL(raw string) (provider string, cleanURL string, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", "", fmt.Errorf("invalid repository URL: %w", err)
	}
	if u.Scheme != "https" {
		if u.Scheme == "file" && os.Getenv("STASHES_ALLOW_LOCAL_REPO") == "1" {
			return "github", u.String(), nil
		}
		return "", "", errors.New("repository URL must use https://")
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "github.com":
		provider = "github"
	case "gitlab.com":
		provider = "gitlab"
	case "bitbucket.org":
		provider = "bitbucket"
	default:
		return "", "", fmt.Errorf("unsupported repository host %q (allowed: github.com, gitlab.com, bitbucket.org)", host)
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", errors.New("repository URL must include owner and repository name")
	}
	return provider, "https://" + host + "/" + parts[0] + "/" + strings.TrimSuffix(parts[1], ".git"), nil
}

func ImportPublicRepoToStash(repoURL, pkgName, version, license, description string) (*StashPackResult, string, error) {
	provider, cleanURL, err := ValidatePublicRepoURL(repoURL)
	if err != nil {
		return nil, "", err
	}
	tmpDir, err := os.MkdirTemp("", "stashes-import-*")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(tmpDir)

	cloneDir := filepath.Join(tmpDir, "repo")
	cmd := exec.Command("git", "clone", "--depth=1", "--quiet", cleanURL, cloneDir)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, provider, fmt.Errorf("git clone failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	res, err := PackDirectoryToStash(cloneDir, pkgName, version, license, description)
	return res, provider, err
}

func PackDirectoryToStash(root, pkgName, version, license, description string) (*StashPackResult, error) {
	type fileItem struct {
		rel  string
		data []byte
	}
	var items []fileItem
	var entry string
	var manifest []byte
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".git" || name == "stashes" || name == "nodules" || name == "node_modules" || name == "target" || name == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if rel == "src/main.noqeri" || rel == "src/lib.noqeri" || (entry == "" && strings.HasSuffix(rel, ".noqeri")) {
			if entry == "" || rel == "src/main.noqeri" {
				entry = rel
			}
		}
		if rel == "project.nqon" { manifest = append([]byte(nil), data...) }
		items = append(items, fileItem{rel: rel, data: data})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if entry == "" {
		entry = "src/main.noqeri"
	}
	hasManifest := false
	for _, it := range items {
		if it.rel == "project.nqon" || it.rel == "package.noqeri" {
			hasManifest = true
			break
		}
	}
	if !hasManifest {
		manifest := fmt.Sprintf("name = %q\nversion = %q\nlicense = %q\ndescription = %q\nentry = %q\n",
			pkgName, version, license, description, entry)
		items = append(items, fileItem{rel: "project.nqon", data: []byte(manifest)})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].rel < items[j].rel })
	if len(items) == 0 || len(items) > MaxStashFiles {
		return nil, fmt.Errorf("invalid file count in stash: %d", len(items))
	}

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	gw.Header.Name = pkgName + "-" + version + ".stash"
	tw := tar.NewWriter(gw)
	for _, it := range items {
		hdr := &tar.Header{
			Name: it.rel,
			Mode: 0644,
			Size: int64(len(it.data)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, err
		}
		if _, err := tw.Write(it.data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	archive := buf.Bytes()
	if len(archive) > MaxStashBytes {
		return nil, errors.New("stash archive exceeds 16 MiB limit")
	}
	sum := sha256.Sum256(archive)
	return &StashPackResult{
		Archive:   archive,
		Integrity: "sha256:" + hex.EncodeToString(sum[:]),
		Bytes:     int64(len(archive)),
		Files:     len(items),
		Entry:     entry,
	}, nil
}

func validateProjectNqon(data []byte, pkgName, version, entry string, items []fileItem) error {
 text := string(data)
 if !regexp.MustCompile(`(?m)^\\s*name\\s*=\\s*"[^"]+"`).MatchString(text) || !regexp.MustCompile(`(?m)^\\s*version\\s*=\\s*"[^"]+"`).MatchString(text) { return errors.New("project.nqon must declare name and version") }
 if !regexp.MustCompile(`(?m)^\\s*entry\\s*=\\s*"[^"]+\\.noqeri"`).MatchString(text) { return errors.New("project.nqon must declare a .noqeri entry") }
 if entry == "" { return errors.New("Noqeri source entry is missing") }
 return nil
}

func VerifyStashBytes(archive []byte) (int, string, error) {
	if len(archive) == 0 || len(archive) > MaxStashBytes {
		return 0, "", errors.New("invalid stash archive size")
	}
	gr, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return 0, "", fmt.Errorf("invalid stash gzip stream: %w", err)
	}
	defer gr.Close()
	tr := tar.NewReader(io.LimitReader(gr, MaxStashBytes*2))
	files := 0
	hasManifest := false
	hasNoqeriSource := false
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, "", fmt.Errorf("invalid stash tar entry: %w", err)
		}
		if strings.Contains(hdr.Name, "..") || strings.HasPrefix(hdr.Name, "/") {
			return 0, "", errors.New("unsafe path in stash archive")
		}
		if hdr.Name == "project.nqon" { hasManifest = true }
		if strings.HasSuffix(hdr.Name, ".noqeri") { hasNoqeriSource = true }
		files++
		if files > MaxStashFiles {
			return 0, "", errors.New("too many files in stash")
		}
	}
	if files == 0 { return 0, "", errors.New("empty stash archive") }
	if !hasManifest { return 0, "", errors.New("stash must contain project.nqon") }
	if !hasNoqeriSource { return 0, "", errors.New("stash must contain Noqeri source (.noqeri)") }
	sum := sha256.Sum256(archive)
	return files, "sha256:" + hex.EncodeToString(sum[:]), nil
}
