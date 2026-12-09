package app

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCookbookOrderMigration(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE cookbooks (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL);
		INSERT INTO cookbooks (name) VALUES ('Zulu'), ('Alpha');`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := initializeDB(db); err != nil {
			t.Fatal(err)
		}
	}
	var first string
	if err := db.QueryRow("SELECT name FROM cookbooks ORDER BY position LIMIT 1").Scan(&first); err != nil || first != "Alpha" {
		t.Fatalf("migration did not preserve alphabetical order: %q, %v", first, err)
	}
}

func TestCookbookReorderIsAtomicAndPersistent(t *testing.T) {
	a := testRecipeDB(t, true)
	post := func(values url.Values) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := linkForm("/cookbooks", values)
		r.Header.Set("Accept", "application/json")
		a.changeCookbooks(w, r)
		return w
	}
	for _, name := range []string{"One", "Two", "Three"} {
		if w := post(url.Values{"action": {"create"}, "name": {name}}); w.Code != http.StatusSeeOther {
			t.Fatalf("create: %d %s", w.Code, w.Body)
		}
	}
	for _, invalid := range []string{"1,1,3", "1,2", "1,2,99", "1,2,nope"} {
		w := post(url.Values{"action": {"reorder"}, "order": {invalid}})
		if w.Code != http.StatusBadRequest {
			t.Errorf("%q: got %d", invalid, w.Code)
		}
	}
	var position int
	if err := a.db.QueryRow("SELECT position FROM cookbooks WHERE id = 1").Scan(&position); err != nil || position != 1 {
		t.Fatalf("invalid requests changed order: %d, %v", position, err)
	}
	if w := post(url.Values{"action": {"reorder"}, "order": {"3,1,2"}}); w.Code != http.StatusNoContent {
		t.Fatalf("reorder: %d %s", w.Code, w.Body)
	}
	w := httptest.NewRecorder()
	a.cookbooks(w, httptest.NewRequest(http.MethodGet, "/cookbooks", nil))
	body := w.Body.String()
	if w.Code != http.StatusOK || strings.Index(body, `data-row-id="3"`) > strings.Index(body, `data-row-id="1"`) ||
		strings.Index(body, `data-row-id="1"`) > strings.Index(body, `data-row-id="2"`) {
		t.Fatal("GET did not preserve custom cookbook order")
	}
	if err := initializeDB(a.db); err != nil {
		t.Fatal(err)
	}
	if err := a.db.QueryRow("SELECT position FROM cookbooks WHERE id = 3").Scan(&position); err != nil || position != 1 {
		t.Fatalf("reinitialization lost custom order: %d, %v", position, err)
	}
}
