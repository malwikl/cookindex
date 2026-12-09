package app

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testMelaArchive(t *testing.T, recipes ...string) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for i, content := range recipes {
		member, err := writer.Create(fmt.Sprintf("%d.melarecipe", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(member, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestCollectionImportModes(t *testing.T) {
	old := testMelaArchive(t, `{"id":"a","title":"Old A","categories":["Soup"],"images":["eQ=="]}`, `{"id":"b","title":"Old B","images":["eA=="]}`)
	new := testMelaArchive(t, `{"id":"a","title":"New A","categories":["Dessert"],"images":["eg=="]}`, `{"id":"c","title":"New C","categories":["Dessert"]}`)
	for _, mode := range []importMode{importDelta, importOverwrite, importReplace} {
		t.Run(string(mode), func(t *testing.T) {
			a := testRecipeDB(t, false)
			ctx := t.Context()
			run := func(data []byte, target importDestination, mode importMode) int {
				t.Helper()
				count, err := a.importMela(ctx, "test", "recipe-box.melarecipes", bytes.NewReader(data), int64(len(data)), target, mode)
				if err != nil {
					t.Fatal(err)
				}
				return count
			}
			target := importDestination{id: melaCollection}
			run(old, target, importDelta)
			run(old, importDestination{name: "Other"}, importDelta)
			keyA, keyB := archiveRecipeKey("a", 1), archiveRecipeKey("b", 1)
			if _, err := a.db.Exec(`INSERT INTO cookbook_recipes (cookbook, recipe) VALUES (1, ?), (1, ?)`, keyA, keyB); err != nil {
				t.Fatal(err)
			}
			wantTitle, wantPhoto, wantCount, wantKept := "New A", "z", 2, 1
			switch mode {
			case importDelta:
				wantTitle, wantPhoto, wantCount = "Old A", "y", 1
			case importReplace:
				wantKept = 0
			}
			if count := run(new, target, mode); count != wantCount {
				t.Fatalf("import wrote %d recipes, want %d", count, wantCount)
			}
			var title, category, photo string
			if err := a.db.QueryRow(`SELECT json_extract(r.data, '$.title'), json_extract(r.data, '$.categories[0]'), p.data
				FROM recipes r JOIN photos p ON p.recipe = r.key WHERE r.key = ?`, keyA).Scan(&title, &category, &photo); err != nil ||
				title != wantTitle || category != "Soup" || photo != wantPhoto {
				t.Fatalf("matching recipe: %q, %q, %q (%v)", title, category, photo, err)
			}
			var elsewhere, rows, photos, memberships, stable int
			err := a.db.QueryRow(`SELECT
				(SELECT count(*) FROM recipes WHERE collection <> 3),
				(SELECT count(*) FROM recipes WHERE key = ?),
				(SELECT count(*) FROM photos WHERE recipe = ?),
				(SELECT count(*) FROM cookbook_recipes WHERE recipe = ?),
				(SELECT count(*) FROM cookbook_recipes WHERE recipe = ?)`, keyB, keyB, keyB, keyA).
				Scan(&elsewhere, &rows, &photos, &memberships, &stable)
			if err != nil || elsewhere != 2 || rows != wantKept || photos != wantKept || memberships != wantKept || stable != 1 {
				t.Fatalf("other collection: %d; missing recipe, photo, membership: %d, %d, %d; stable membership: %d (%v)",
					elsewhere, rows, photos, memberships, stable, err)
			}
			w := httptest.NewRecorder()
			a.browse(w, httptest.NewRequest(http.MethodGet, "/?collection=3&category=Soup", nil))
			body := w.Body.String()
			if w.Code != http.StatusOK || !strings.Contains(body, `class="popup destinations"`) ||
				!strings.Contains(body, wantTitle) || strings.Contains(body, "New C") {
				t.Fatalf("collection navigation or category filter not rendered: %d", w.Code)
			}
		})
	}
}

func TestCollectionMigrationKeepsExistingKeysAndEarlierEdits(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key := archiveRecipeKey("edited", 1)
	if _, err := db.Exec(`CREATE TABLE recipes (key TEXT PRIMARY KEY, data BLOB NOT NULL, photos INTEGER NOT NULL, origin TEXT NOT NULL);
		INSERT INTO recipes VALUES ('manual', '{"title":"Manual"}', 0, 'own'),
			('link', '{"title":"Link"}', 0, 'link'), ('mela', '{"title":"Archive"}', 0, 'mela'),
			(?, '{"id":"edited","title":"Edited"}', 0, 'own');`, key); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := initializeDB(db); err != nil {
			t.Fatal(err)
		}
	}
	for key, expected := range map[string]int{"manual": ownCollection, "link": linkCollection, "mela": melaCollection, key: ownCollection} {
		var id int
		if err := db.QueryRow("SELECT collection FROM recipes WHERE key = ?", key).Scan(&id); err != nil || id != expected {
			t.Fatalf("%q collection: %d (%v)", key, id, err)
		}
	}
	a := app{db: db}
	data := testMelaArchive(t, `{"id":"edited","title":"Old version"}`)
	if count, err := a.importMela(t.Context(), "test", "archive.melarecipes", bytes.NewReader(data), int64(len(data)),
		importDestination{id: melaCollection}, importOverwrite); err != nil || count != 0 {
		t.Fatalf("reimport of migrated edit wrote %d recipes (%v)", count, err)
	}
}
