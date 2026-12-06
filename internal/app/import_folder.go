package app

import (
	"context"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const importScanInterval = 10 * time.Second

type folderImportStatus struct {
	Revision uint64 `json:"revision"`
	Active   bool   `json:"active"`
}

func (a app) folderImportStatus() folderImportStatus {
	if a.folderImport == nil {
		return folderImportStatus{}
	}
	// One watcher runs at a time. Each start and finish advances the revision.
	revision := a.folderImport.Load()
	return folderImportStatus{Revision: revision, Active: revision%2 == 1}
}

func (a app) importStatus(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(a.folderImportStatus())
}

type importFileState struct {
	info     fs.FileInfo
	imported bool
}

func (a app) watchImportFolder(ctx context.Context, dir string) {
	ticker := time.NewTicker(importScanInterval)
	defer ticker.Stop()
	var previous map[string]importFileState
	for ctx.Err() == nil {
		previous = a.scanImportFolder(ctx, dir, previous)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a app) scanImportFolder(ctx context.Context, dir string, previous map[string]importFileState) map[string]importFileState {
	root, err := os.OpenRoot(dir)
	if err != nil {
		log.Printf("Open Mela import folder %q: %v", dir, err)
		return previous
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		log.Printf("Read Mela import folder %q: %v", dir, err)
		return previous
	}
	current := make(map[string]importFileState)
	for _, entry := range entries {
		if ctx.Err() != nil {
			break
		}
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(name), ".melarecipes") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		state := previous[name]
		if !sameImportFile(info, state.info) {
			// Give files being copied into the folder time to settle.
			current[name] = importFileState{info: info}
			continue
		}
		if !state.imported {
			err := a.importFolderArchive(ctx, root, name, info)
			if err != nil {
				current[name] = state
				continue
			}
			state.imported = true
		}
		if latest, err := root.Lstat(name); err == nil && sameImportFile(latest, info) {
			if err := root.Remove(name); err != nil {
				log.Printf("Remove imported Mela archive %q: %v", name, err)
				current[name] = state
			}
		} else if err != nil && !os.IsNotExist(err) {
			log.Printf("Check imported Mela archive %q: %v", name, err)
			current[name] = state
		}
	}
	return current
}

func (a app) importFolderArchive(ctx context.Context, root *os.Root, name string, expected fs.FileInfo) error {
	file, err := root.Open(name)
	if err != nil {
		logMelaImportError("folder", name, err)
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		logMelaImportError("folder", name, err)
		return err
	}
	if !sameImportFile(info, expected) {
		logMelaImportError("folder", name, fs.ErrInvalid)
		return fs.ErrInvalid
	}
	if a.folderImport != nil {
		a.folderImport.Add(1)
		defer a.folderImport.Add(1)
	}
	_, err = a.importMela(ctx, "folder", name, file, info.Size(), importDestination{}, importOverwrite)
	return err
}

func sameImportFile(info, previous fs.FileInfo) bool {
	return previous != nil && info.Mode().IsRegular() && os.SameFile(info, previous) &&
		info.Size() == previous.Size() && info.ModTime().Equal(previous.ModTime())
}
