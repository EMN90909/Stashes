package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/EMN90909/noqeri-registry/internal/stashes"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	dataDir := os.Getenv("STASHES_DATA_DIR")
	if dataDir == "" {
		dataDir = filepath.Join(".", "data")
	}
	store, err := stashes.NewStore(dataDir)
	if err != nil {
		log.Fatalf("stashes store init failed: %v", err)
	}
	_ = store.SyncFromNqonFile("stashes.nqon")
	webDir := os.Getenv("STASHES_WEB_DIR")
	if webDir == "" {
		webDir = "web"
	}
	srv := stashes.NewServer(store, os.DirFS(webDir))
	log.Printf("Stashes registry listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, srv))
}
