package app

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCookbookSectionsAndReimport(t *testing.T) {
	a := testRecipeDB(t, true)
	post := func(action, book, section, name, key string) {
		t.Helper()
		w := httptest.NewRecorder()
		r := linkForm("/cookbooks", url.Values{
			"action": {action}, "book": {book}, "section": {section}, "name": {name}, "recipe": {key},
		})
		a.changeCookbooks(w, r)
		if w.Code != http.StatusSeeOther {
			t.Fatalf("%s returned %d: %s", action, w.Code, w.Body)
		}
	}
	get := func(path string, handler http.HandlerFunc) string {
		t.Helper()
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s returned %d: %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	importMela := func(filename string) string {
		t.Helper()
		var archive bytes.Buffer
		writer := zip.NewWriter(&archive)
		member, err := writer.Create(filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(member, `{"id":"stable-id","title":"Tomato Soup"}`); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := a.importMela(t.Context(), "test", "recipes.melarecipes", bytes.NewReader(archive.Bytes()),
			int64(archive.Len()), importDestination{id: melaCollection}, importReplace); err != nil {
			t.Fatal(err)
		}
		var key string
		if err := a.db.QueryRow("SELECT key FROM recipes WHERE origin = 'mela'").Scan(&key); err != nil {
			t.Fatal(err)
		}
		return key
	}

	key := importMela("original.melarecipe")
	post("create", "", "", "Weeknight meals", "")
	post("create", "", "", "Favorites", "")
	post("add-section", "1", "", "Soups", "")
	post("add-section", "1", "", "Starters", "")
	post("up", "1", "2", "", "")
	post("place", "1", "1", "", key)
	post("place", "2", "0", "", key)
	if got := importMela("renamed.melarecipe"); got != key {
		t.Fatalf("reimport changed key from %q to %q", key, got)
	}
	manager := get("/cookbooks?book=1", a.cookbooks)
	if !strings.Contains(manager, "Tomato Soup") || !strings.Contains(manager, `value="1" selected`) {
		t.Fatal("management page did not render the saved membership")
	}
	initial := get("/?cookbook=1&q=tomato&origin=mela", a.browse)
	if !strings.Contains(initial, "Tomato Soup") || !strings.Contains(initial, "<h3>Starters</h3>") ||
		strings.Index(initial, "<h3>Starters</h3>") > strings.Index(initial, "<h3>Soups</h3>") {
		t.Fatal("cookbook did not show the filtered recipe and reordered sections")
	}
	if filtered := get("/?cookbook=1&q=tomato&origin=own&collection=999", a.browse); !strings.Contains(filtered, "Tomato Soup") {
		t.Fatal("obsolete origin and collection parameters hid a library recipe")
	}
	post("place", "1", "2", "", key)
	post("delete-section", "1", "2", "", "")
	_, members, err := a.readCookbook(t.Context(), "1")
	if section, present := members[key]; err != nil || !present || section != 0 {
		t.Fatalf("expected unsectioned membership, got %v (%v)", members, err)
	}
	post("delete", "1", "", "", "")
	if remaining := get("/?cookbook=2", a.browse); !strings.Contains(remaining, "Tomato Soup") {
		t.Fatal("deleting a cookbook lost the recipe from another cookbook")
	}
}
