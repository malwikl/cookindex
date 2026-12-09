package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestCreationSheetEntryPoints(t *testing.T) {
	a := testRecipeDB(t, true)
	for _, test := range []struct {
		path    string
		handler http.HandlerFunc
		wants   []string
	}{
		{"/cookbooks", a.cookbooks, []string{`id="sheet" class="ui-sheet" data-ui-sheet`, `data-sheet`, `id="cookbook-create-title"`, `data-editable data-full-navigation`}},
		{"/cookbooks?new=1", a.cookbooks, []string{`class="sheet-fallback"`, `id="cookbook-create-title"`}},
		{"/", a.browse, []string{`id="sheet" class="ui-sheet" data-ui-sheet`, `href="/recipes/new"`, `id="recipe-form-title"`, `name="draft"`}},
		{"/recipes/new", a.newRecipe, []string{`class="sheet-fallback"`, `id="recipe-form-title"`, `data-editable data-full-navigation`, `enctype="multipart/form-data"`}},
	} {
		t.Run(test.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			test.handler(w, httptest.NewRequest(http.MethodGet, test.path, nil))
			if w.Code != http.StatusOK {
				t.Fatalf("%d: %s", w.Code, w.Body)
			}
			for _, want := range test.wants {
				if !strings.Contains(w.Body.String(), want) {
					t.Errorf("missing %q", want)
				}
			}
		})
	}
}

func TestCookbookCreateErrorsRetainSheetInput(t *testing.T) {
	a := testRecipeDB(t, true)
	name := strings.Repeat("x", 101)
	w := httptest.NewRecorder()
	a.changeCookbooks(w, linkForm("/cookbooks", url.Values{"action": {"create"}, "name": {name}}))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `value="`+name+`"`) ||
		!strings.Contains(w.Body.String(), `data-error-summary`) || !strings.Contains(w.Body.String(), `sheet-fallback`) {
		t.Fatalf("validation did not retain sheet and input: %d %s", w.Code, w.Body)
	}
	if err := a.db.Close(); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	a.changeCookbooks(w, linkForm("/cookbooks", url.Values{"action": {"create"}, "name": {"Kept after failure"}}))
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), `value="Kept after failure"`) {
		t.Fatalf("save failure lost input: %d %s", w.Code, w.Body)
	}
}

func TestNewRecipeSheetDraftSavesOnlyOnce(t *testing.T) {
	a := testRecipeDB(t, true)
	w := httptest.NewRecorder()
	a.browse(w, httptest.NewRequest(http.MethodGet, "/", nil))
	match := regexp.MustCompile(`name="draft" value="([^"]+)"`).FindStringSubmatch(w.Body.String())
	if len(match) != 2 {
		t.Fatal("creation sheet has no signed draft")
	}
	form := url.Values{"draft": {match[1]}, "title": {"Sheet soup"}, "ingredients": {"1 carrot"}, "instructions": {"Chop and cook."}}
	var target string
	for range 2 {
		w = httptest.NewRecorder()
		a.linkSave(w, linkForm("/import/link/save", form))
		if w.Code != http.StatusSeeOther {
			t.Fatalf("%d: %s", w.Code, w.Body)
		}
		if target != "" && target != w.Header().Get("Location") {
			t.Fatal("duplicate save created a different recipe")
		}
		target = w.Header().Get("Location")
	}
	var count int
	if err := a.db.QueryRow("SELECT COUNT(*) FROM recipes WHERE origin = 'own'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("expected one manual recipe, got %d (%v)", count, err)
	}
}
