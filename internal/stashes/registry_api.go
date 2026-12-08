package stashes

import (
	"net/http"
	"strings"
)

func (s *Server) handleRegistryIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error":"method not allowed"})
		return
	}
	type version struct {
		Version string `json:"version"`
		Download string `json:"download"`
		ArchiveIntegrity string `json:"archiveIntegrity"`
		Entry string `json:"entry"`
		Yanked bool `json:"yanked"`
	}
	type indexPackage struct {
		Namespace string `json:"namespace"`
		Name string `json:"name"`
		Versions []version `json:"versions"`
	}
	packages := s.store.List("", "", "name")
	out := make([]indexPackage, 0, len(packages))
	for _, pkg := range packages {
		item := indexPackage{Namespace:pkg.Namespace,Name:pkg.Name}
		for _, rel := range pkg.Releases {
			item.Versions = append(item.Versions, version{
				Version:rel.Version,
				Download:"/v1/packages/"+pkg.Namespace+"/"+pkg.Name+"/"+rel.Version+"/download",
				ArchiveIntegrity:rel.ArchiveIntegrity,
				Entry:rel.Entry,
				Yanked:rel.Yanked,
			})
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"protocol":"stashes-v1","packageFormat":"stash-1","packages":out})
}

func (s *Server) handleRegistryPackage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error":"method not allowed"})
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/v1/packages/"), "/"), "/")
	if len(parts) != 3 && len(parts) != 4 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error":"invalid package path"})
		return
	}
	ns, name, ver := parts[0], parts[1], parts[2]
	if len(parts) == 4 && parts[3] != "download" { writeJSON(w, http.StatusNotFound, map[string]string{"error":"invalid package path"}); return }
	pkg, ok := s.store.Get(ns, name)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error":"package not found"})
		return
	}
	resolved, ok := s.store.ResolveVersion(ns, name, ver)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error":"release not found"})
		return
	}
	for _, rel := range pkg.Releases {
		if rel.Version != resolved || rel.Yanked { continue }
		if strings.HasSuffix(r.URL.Path, "/download") {
			data, filename, err := s.store.ReadBlob(ns, name, ver)
			if err != nil { writeJSON(w, http.StatusNotFound, map[string]string{"error":"archive not found"}); return }
			w.Header().Set("Content-Type","application/vnd.noqeri.stash")
			w.Header().Set("Content-Disposition","attachment; filename="+filename)
			w.WriteHeader(http.StatusOK)
			if r.Method != http.MethodHead { _, _ = w.Write(data) }
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"namespace":ns,"name":name,"version":rel.Version,"entry":rel.Entry,
			"archiveIntegrity":rel.ArchiveIntegrity,"archiveBytes":rel.Bytes,"files":rel.Files,"yanked":rel.Yanked,
		})
		return
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error":"release not found"})
}
