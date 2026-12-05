package app

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestScrapeRecipeFixtures(t *testing.T) {
	if os.Getenv("RECIPE_SCRAPERS_PYTHON") == "" {
		t.Skip("set RECIPE_SCRAPERS_PYTHON to the recipe-scrapers virtual environment")
	}
	for _, fixture := range []struct {
		name, title, description, ingredient, steps, yield, prep, cook, total, lang string
	}{
		{"en", "Lemon Yogurt", "A quick lemon yogurt.", "½ cup yogurt\n1 tsp lemon zest", "Stir the yogurt.\nAdd the lemon zest.", "2 bowls", "5 min", "", "5 min", "en-US"},
		{"de", "Kräuterrührei", "Rührei mit frischen Kräutern.", "2 Eier\n1,5 EL Öl", "Das Öl erhitzen.\nDie Eier verrühren und braten.", "2 Portionen", "5 min", "5 min", "10 min", "de-DE"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			html, err := os.ReadFile("testdata/recipe-" + fixture.name + ".html")
			if err != nil {
				t.Fatal(err)
			}
			const link = "https://unlisted-recipe.example/dinner"
			got, _, message := scrapeRecipe(t.Context(), html, link, "")
			if message != "" || got.Title != fixture.title || got.Text != fixture.description || got.Ingredients != fixture.ingredient ||
				got.Instructions != fixture.steps || got.Yield != fixture.yield || got.PrepTime != fixture.prep ||
				got.CookTime != fixture.cook || got.TotalTime != fixture.total || got.Language != fixture.lang || got.Link != link {
				t.Fatalf("got %+v, message %q", got, message)
			}
		})
	}
	_, _, message := scrapeRecipe(t.Context(), []byte("<html><title>Access denied</title></html>"), "https://unlisted-recipe.example/", "")
	if message != missingRecipeMessage {
		t.Fatalf("got %q for a page without a recipe", message)
	}
}

func TestMissingScraperDependency(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is needed to exercise a Python environment without site packages")
	}
	wrapper := filepath.Join(t.TempDir(), "python-without-site")
	if err := os.WriteFile(wrapper, []byte(fmt.Sprintf("#!/bin/sh\nexec %q -S \"$@\"\n", python)), 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{wrapper, filepath.Join(t.TempDir(), "missing-python")} {
		t.Setenv("RECIPE_SCRAPERS_PYTHON", path)
		_, _, message := scrapeRecipe(t.Context(), []byte("<html></html>"), "https://example.com", "")
		if message != missingPythonMessage {
			t.Fatalf("got %q with %s", message, path)
		}
	}
}

type recipeRoundTripFunc func(*http.Request) (*http.Response, error)

func (f recipeRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestFetchRecipeHTML(t *testing.T) {
	for _, test := range []struct {
		name, kind, body, location string
		status                     int
		publicError                bool
	}{
		{name: "blocked", status: 403, kind: "text/html"},
		{name: "non-HTML", status: 200, kind: "application/pdf"},
		{name: "empty HTML", status: 200, kind: "text/html"},
		{name: "oversized HTML", status: 200, kind: "text/html", body: strings.Repeat("x", maxLinkHTML+1)},
		{name: "private redirect", status: 302, location: "http://127.0.0.1/recipe", publicError: true},
		{name: "mapped private redirect", status: 302, location: "http://[::ffff:10.0.0.1]/recipe", publicError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{
				CheckRedirect: checkRecipeRedirect,
				Transport: recipeRoundTripFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					header := make(http.Header)
					header.Set("Content-Type", test.kind)
					header.Set("Location", test.location)
					return &http.Response{Request: r, StatusCode: test.status, Header: header, Body: io.NopCloser(strings.NewReader(test.body))}, nil
				}),
			}
			_, _, _, err := fetchRecipeHTML(t.Context(), "https://example.com/recipe", client)
			if err == nil || errors.Is(err, errPublicURL) != test.publicError || calls != 1 {
				t.Fatalf("got %v over %d requests", err, calls)
			}
		})
	}
	if conn, err := dialRecipeHost(t.Context(), "tcp", "127.0.0.1:80"); !errors.Is(err, errPublicURL) {
		if conn != nil {
			conn.Close()
		}
		t.Fatalf("private IP reached dialer: %v", err)
	}
}

func testRecipeDB(t *testing.T, legacy bool) app {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if legacy {
		_, err = db.Exec(`
			CREATE TABLE recipes (key TEXT PRIMARY KEY, data BLOB NOT NULL, photos INTEGER NOT NULL);
			CREATE TABLE photos (recipe TEXT NOT NULL, position INTEGER NOT NULL, data BLOB NOT NULL, PRIMARY KEY (recipe, position));
			INSERT INTO recipes VALUES ('old-mela', '{"Title":"Old recipe"}', 1);
			INSERT INTO photos VALUES ('old-mela', 1, 'old photo');`)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := initializeDB(db); err != nil {
		t.Fatal(err)
	}
	return app{db: db, uploads: new(archiveUploads)}
}

func linkForm(path string, values url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func TestLinkSaveAndArchiveRefresh(t *testing.T) {
	a := testRecipeDB(t, true)
	draft := linkDraft{ID: "repeat", Link: "https://example.com/recipe", Language: "de"}
	values := url.Values{
		"draft": {draft.token()}, "title": {"  Kräuterrührei  "}, "ingredients": {"## Zutaten"},
		"instructions": {"Braten."}, "description": {"Frisch."},
	}
	const destination = "/recipes/link-repeat"
	w := httptest.NewRecorder()
	r := linkForm("/import/link/save", values)
	r.Header.Set("Accept-Language", "de")
	a.linkSave(w, r)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "Zubereitungsschritt ein.") || !strings.Contains(w.Body.String(), "Frisch.") {
		t.Fatalf("validation status %d, body %s", w.Code, w.Body.String())
	}
	assertCollection := func(wantMela, wantLink, wantPhotos int) {
		t.Helper()
		var mela, link, photos int
		err := a.db.QueryRow(`SELECT count(CASE WHEN origin='mela' THEN 1 END), count(CASE WHEN origin='link' THEN 1 END),
			(SELECT count(*) FROM photos) FROM recipes`).Scan(&mela, &link, &photos)
		if err != nil || mela != wantMela || link != wantLink || photos != wantPhotos {
			t.Fatalf("collection has %d Mela, %d link, %d photos (%v)", mela, link, photos, err)
		}
	}
	assertCollection(1, 0, 1)
	values.Set("ingredients", "1,5 EL Öl")
	for _, title := range []string{"Kräuterrührei", "Duplicate"} {
		values.Set("title", title)
		w = httptest.NewRecorder()
		a.linkSave(w, linkForm("/import/link/save", values))
		if w.Code != 303 || w.Header().Get("Location") != destination {
			t.Fatalf("save returned %d, location %q", w.Code, w.Header().Get("Location"))
		}
	}
	assertCollection(1, 1, 1)

	refresh := func(recipeJSON ...string) int {
		t.Helper()
		var data bytes.Buffer
		archive := zip.NewWriter(&data)
		for i, content := range recipeJSON {
			writer, err := archive.Create(fmt.Sprintf("%d.melarecipe", i))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(writer, content); err != nil {
				t.Fatal(err)
			}
		}
		if err := archive.Close(); err != nil {
			t.Fatal(err)
		}
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		file, err := form.CreateFormFile("archive", "recipes.melarecipes")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := data.WriteTo(file); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/import", &body)
		r.Header.Set("Content-Type", form.FormDataContentType())
		w := httptest.NewRecorder()
		a.upload(w, r)
		if w.Code == http.StatusSeeOther {
			assertCollection(1, 1, 1)
			location, err := url.Parse(w.Header().Get("Location"))
			if err != nil {
				t.Fatal(err)
			}
			params := location.Query()
			params.Set("target", "3")
			w = httptest.NewRecorder()
			a.reviewArchive(w, httptest.NewRequest(http.MethodGet, "/import/review?"+params.Encode(), nil))
			revision := regexp.MustCompile(`name="revision" value="(\d+)"`).FindStringSubmatch(w.Body.String())
			if len(revision) != 2 || !strings.Contains(w.Body.String(), "0 update · 1 add · 1 remove") {
				t.Fatalf("invalid review: %d %s", w.Code, w.Body)
			}
			params.Set("mode", "replace")
			params.Set("revision", revision[1])
			if _, err := a.db.Exec("UPDATE recipes SET data = data WHERE collection = 3"); err != nil {
				t.Fatal(err)
			}
			w = httptest.NewRecorder()
			a.confirmArchive(w, linkForm("/import/review", params))
			if w.Code != http.StatusConflict {
				t.Fatalf("stale confirmation got %d: %s", w.Code, w.Body)
			}
			assertCollection(1, 1, 1)
			revision = regexp.MustCompile(`name="revision" value="(\d+)"`).FindStringSubmatch(w.Body.String())
			if len(revision) != 2 {
				t.Fatalf("missing updated revision: %s", w.Body)
			}
			params.Set("revision", revision[1])
			w = httptest.NewRecorder()
			a.confirmArchive(w, linkForm("/import/review", params))
		}
		return w.Code
	}
	if status := refresh(`{"Title":"New Mela recipe","images":["cGhvdG8=","cGhvdG8="]}`); status != 303 {
		t.Fatalf("valid archive returned %d", status)
	}
	assertCollection(1, 1, 2)
	if status := refresh(`{"Title":"Would replace"}`, `{"Title":"Broken photo","images":["%%%"]}`); status != 400 {
		t.Fatalf("invalid archive returned %d", status)
	}
	assertCollection(1, 1, 2)
	var p page
	if err := a.load(t.Context(), &p, "link-repeat"); err != nil || p.Selected == nil {
		t.Fatalf("could not load saved link: %v", err)
	}
	saved := p.Selected
	if saved.Title != "Kräuterrührei" || saved.Ingredients != "1,5 EL Öl" || saved.Link != draft.Link || saved.Language != "de" {
		t.Fatalf("saved recipe changed: %+v", saved)
	}
	for _, entry := range p.Entries {
		if entry.Origin == "mela" && entry.Title != "New Mela recipe" {
			t.Fatalf("Mela archive rollback left %+v", entry)
		}
	}
}

func TestPublicLinkImport(t *testing.T) {
	link := os.Getenv("MYRECIPES_SMOKE_URL")
	if link == "" {
		t.Skip("set MYRECIPES_SMOKE_URL to run the public website smoke test")
	}
	a := testRecipeDB(t, false)
	w := httptest.NewRecorder()
	a.linkExtract(w, linkForm("/import/link", url.Values{"link": {link}}))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Review recipe") {
		t.Fatalf("extract returned %d: %s", w.Code, w.Body.String())
	}
	review := w.Body.String()
	field := func(pattern string) string {
		t.Helper()
		match := regexp.MustCompile(pattern).FindStringSubmatch(review)
		if match == nil || strings.TrimSpace(match[1]) == "" {
			t.Fatalf("review form is missing %s", pattern)
		}
		return html.UnescapeString(match[1])
	}
	var count int
	if err := a.db.QueryRow("SELECT count(*) FROM recipes").Scan(&count); err != nil || count != 0 {
		t.Fatalf("extracting a draft saved a recipe: %d rows (%v)", count, err)
	}
	values := url.Values{
		"draft":        {field(`name="draft" value="([^"]+)"`)},
		"title":        {field(`name="title"[^>]*value="([^"]+)"`) + " (reviewed)"},
		"ingredients":  {field(`(?s)<textarea name="ingredients"[^>]*>(.*?)</textarea>`)},
		"instructions": {field(`(?s)<textarea name="instructions"[^>]*>(.*?)</textarea>`)},
	}
	w = httptest.NewRecorder()
	a.linkSave(w, linkForm("/import/link/save", values))
	if w.Code != 303 {
		t.Fatalf("save returned %d", w.Code)
	}
	location := w.Header().Get("Location")
	r := httptest.NewRequest(http.MethodGet, location, nil)
	r.SetPathValue("key", strings.TrimPrefix(location, "/recipes/"))
	w = httptest.NewRecorder()
	a.browse(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "(reviewed)") || !strings.Contains(w.Body.String(), "Close recipe") {
		t.Fatalf("saved recipe did not open (status %d)", w.Code)
	}
}
