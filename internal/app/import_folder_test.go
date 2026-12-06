package app

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestImportFolderCreatesCollectionAndDeletesOnlySuccessfulArchives(t *testing.T) {
	a := testRecipeDB(t, true)
	a.folderImport = new(atomic.Uint64)
	if _, err := a.db.Exec(`INSERT INTO recipes (key, data, photos, origin)
		VALUES ('saved-link', '{"Title":"Saved link"}', 0, 'link')`); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	valid := filepath.Join(dir, "collection.MELARECIPES")
	invalid := filepath.Join(dir, "invalid.melarecipes")
	temporary := filepath.Join(dir, "copy.part")
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	member, err := archive.Create("new.melarecipe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(member, `{"id":"folder-id","title":"New recipe","images":["cGhvdG8="]}`); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	for path, contents := range map[string][]byte{
		valid: data.Bytes(), invalid: []byte("broken archive"), temporary: data.Bytes(),
	} {
		if err := os.WriteFile(path, contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
	previous := a.scanImportFolder(t.Context(), dir, nil)
	if _, err := os.Stat(valid); err != nil {
		t.Fatalf("archive disappeared before the second scan: %v", err)
	}
	a.scanImportFolder(t.Context(), dir, previous)
	if status := a.folderImportStatus(); status.Active || status.Revision != 4 {
		t.Fatalf("expected both import attempts to finish, got %+v", status)
	}
	if _, err := os.Stat(valid); !os.IsNotExist(err) {
		t.Fatalf("successful archive still exists or could not be checked: %v", err)
	}
	for _, path := range []string{invalid, temporary} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected %s to remain: %v", path, err)
		}
	}
	var mela, links, oldRecipes, importedPhotos, oldPhotos int
	err = a.db.QueryRow(`SELECT count(CASE WHEN origin = 'mela' AND json_extract(data, '$.title') = 'New recipe' THEN 1 END),
		count(CASE WHEN key = 'saved-link' THEN 1 END),
		count(CASE WHEN key = 'old-mela' THEN 1 END),
		(SELECT count(*) FROM photos WHERE recipe <> 'old-mela'),
		(SELECT count(*) FROM photos WHERE recipe = 'old-mela')
		FROM recipes`).Scan(&mela, &links, &oldRecipes, &importedPhotos, &oldPhotos)
	if err != nil || mela != 1 || links != 1 || oldRecipes != 1 || importedPhotos != 1 || oldPhotos != 1 {
		t.Fatalf("unexpected collection: %d new recipes, %d links, %d old recipes, %d imported photos, %d old photos (%v)",
			mela, links, oldRecipes, importedPhotos, oldPhotos, err)
	}
	var title, collection string
	if err := a.db.QueryRow(`SELECT json_extract(data, '$.title'), name FROM recipes
		JOIN collections ON collections.id = recipes.collection WHERE archive_key = ?`, archiveRecipeKey("folder-id", 1)).Scan(&title, &collection); err != nil || title != "New recipe" || collection != "collection" {
		t.Fatalf("unexpected automatic collection: %q, recipe: %q (%v)", collection, title, err)
	}
	updated := testMelaArchive(t, `{"id":"folder-id","title":"Updated recipe"}`)
	if err := os.WriteFile(valid, updated, 0600); err != nil {
		t.Fatal(err)
	}
	previous = a.scanImportFolder(t.Context(), dir, nil)
	a.scanImportFolder(t.Context(), dir, previous)
	if err := a.db.QueryRow(`SELECT json_extract(data, '$.title'), name FROM recipes
		JOIN collections ON collections.id = recipes.collection WHERE archive_key = ?`, archiveRecipeKey("folder-id", 1)).Scan(&title, &collection); err != nil || title != "Updated recipe" || collection != "collection" {
		t.Fatalf("automatic refresh did not overwrite: %q, recipe: %q (%v)", collection, title, err)
	}
}

func TestBrowseShowsFolderImportProgress(t *testing.T) {
	a := app{folderImport: new(atomic.Uint64)}
	a.folderImport.Add(1)

	w := httptest.NewRecorder()
	a.browse(w, httptest.NewRequest(http.MethodGet, "/", nil))
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, "Importing recipes…") ||
		!strings.Contains(body, `data-folder-import="1"`) || strings.Contains(body, `data-recipe-screen`) {
		t.Fatalf("expected the import progress screen, got status %d", w.Code)
	}

	w = httptest.NewRecorder()
	a.importStatus(w, httptest.NewRequest(http.MethodGet, "/import/status", nil))
	if w.Header().Get("Cache-Control") != "no-store" ||
		strings.TrimSpace(w.Body.String()) != `{"revision":1,"active":true}` {
		t.Fatalf("unexpected import status response: %q", w.Body.String())
	}
}
