package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAboutUsesUIShell(t *testing.T) {
	w := httptest.NewRecorder()
	renderAbout(w, page{Lang: "en", About: &buildInfo{Version: "<test>"}})
	body := w.Body.String()
	for _, want := range []string{"/ui/app.css", "Help &amp; About", "&lt;test&gt;", `href="/"`} {
		if !strings.Contains(body, want) {
			t.Errorf("about page missing %q", want)
		}
	}
	if strings.Contains(body, "<test>") {
		t.Error("build version was not HTML-escaped")
	}
}

func TestCookbooksUsesUIShell(t *testing.T) {
	w := httptest.NewRecorder()
	renderSharedPage(w, page{Lang: "en", Cookbooks: &cookbookPage{
		Books: []cookbook{{ID: 1, Name: "Family"}},
	}}, "Cookbooks", "cookbooks-content")
	body := w.Body.String()
	for _, want := range []string{"/ui/app.css", "Family", `action="/cookbooks"`,
		`href="/cookbooks?new=1"`, `title="Timer"`, `data-swipeout`,
		`data-swipeout-target`, `data-swipeout-overswipe`, `aria-hidden="true" inert`,
		`data-action="rename"`, `data-action="delete" data-ui-dialog`,
		`class="ui-confirmation"`, `aria-labelledby="delete-cookbook-1-title"`,
		`aria-describedby="delete-cookbook-1-description"`, `data-ui-dialog-close autofocus`,
		`data-pull-to-refresh`, `/ui/dialog.js`, `/ui/refresh.js`} {
		if !strings.Contains(body, want) {
			t.Errorf("cookbooks page missing %q", want)
		}
	}
	if strings.Contains(body, "data-list-density") {
		t.Error("cookbook list should use the Settings compact preference, not an inline toggle")
	}
	if strings.Index(body, "data-reorder-done") > strings.Index(body, "<main") {
		t.Error("Done must be in the action bar, not the list content")
	}
	if !strings.Contains(body, `data-longpress="reorder"`) || !strings.Contains(body, `data-swipeout-side="left"`) {
		t.Error("cookbook list is missing direct long-press reorder or leading swipe actions")
	}
	create := httptest.NewRecorder()
	renderSharedPage(create, page{Lang: "en", Cookbooks: &cookbookPage{New: true}}, "Cookbooks", "cookbooks-content")
	if !strings.Contains(create.Body.String(), `value="create"`) {
		t.Error("new cookbook view does not contain its create action")
	}
}

func TestArchiveReviewUsesUIShell(t *testing.T) {
	w := httptest.NewRecorder()
	renderSharedPage(w, page{Lang: "en", ArchiveReview: &archiveReviewPage{
		Filename: "recipes.melarecipes", Token: "token", Ready: true, NewName: "Imported",
	}}, "Review archive import", "archive-content")
	body := w.Body.String()
	for _, want := range []string{"/ui/app.css", "recipes.melarecipes", `action="/import/review"`, `name="token" value="token"`} {
		if !strings.Contains(body, want) {
			t.Errorf("archive review missing %q", want)
		}
	}
}

func TestCookingUsesUIShell(t *testing.T) {
	w := httptest.NewRecorder()
	p := page{Lang: "en", Cooking: true, Selected: &entry{Key: "abc", recipe: recipe{
		Title: "Soup", Ingredients: "1 carrot", Instructions: "# Prep\n1. Chop carrot\n# Cook\n7. Simmer",
	}}}
	p.Adapt.Scale = 1
	renderSharedPage(w, p, p.Selected.Title, "cooking-content")
	if strings.Contains(w.Body.String(), `<nav class="tabs"`) {
		t.Error("cooking page should not render navigation tabs")
	}
	for _, want := range []string{"/ui/app.css", `id="cook"`, `data-title="compact"`, `class="toolbar-title" aria-hidden="true"><span>Soup</span>`, "carrot", `id="steps"`, "/timer.js"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("cooking page missing %q", want)
		}
	}
	if _, afterControls, found := strings.Cut(w.Body.String(), `id="step-controls"`); !found || !strings.Contains(afterControls, `id="instruction-scroll"`) {
		t.Error("cooking step controls must precede the instruction scroll panel")
	}
	for _, want := range []string{
		`data-section-format="Section {current} of {total}"`,
		`data-page-format="Page {current} of {total}"`,
		"<h3>Prep</h3>", "<h3>Cook</h3>", `<ol class="instruction-list" start="2">`, `<li value="7">Simmer</li>`,
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("cooking instructions missing %q", want)
		}
	}
	for _, pane := range []struct{ class, name string }{{"cook-ingredients", "Ingredients"}, {"cook-instructions", "Instructions"}} {
		if !strings.Contains(w.Body.String(), `class="`+pane.class+`" aria-label="`+pane.name+`"`) {
			t.Errorf("cooking pane %s must have an accessible name", pane.class)
		}
	}
	if strings.Contains(w.Body.String(), `<h2 id="ingredients"`) || strings.Contains(w.Body.String(), `<h2 id="instructions"`) {
		t.Error("cooking panes should render without visible section headings")
	}
	_, actions, found := strings.Cut(w.Body.String(), `class="toolbar-actions"`)
	actions, _, _ = strings.Cut(actions, "</header>")
	if !found || !strings.Contains(actions, "data-ui-fullscreen") {
		t.Error("cooking fullscreen control must be in the toolbar actions")
	}
	if !strings.Contains(w.Body.String(), `class="ingredient ui-check-row"`) {
		t.Error("cooking ingredients must use the framework checklist alignment")
	}
}

func TestOfflineCookingUsesCachedShell(t *testing.T) {
	w := httptest.NewRecorder()
	p := page{Lang: "en", Cooking: true, Offline: true, Selected: &entry{Key: "abc", recipe: recipe{Title: "Soup"}}}
	p.Adapt.Scale = 1
	renderSharedPage(w, p, p.Selected.Title, "cooking-content")
	if strings.Contains(w.Body.String(), `<nav class="tabs"`) {
		t.Error("cooking page should not render navigation tabs")
	}
	for _, want := range []string{`data-offline`, `href="/recipes/abc"`, "/ui/app.css", "/shared-pages.css"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("offline cooking page missing %q", want)
		}
	}
	sw, err := pwaAssets.ReadFile("web/pwa/sw.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, asset := range []string{"/ui/app.css", "/ui/app.js", "/ui/navigation.js", "/ui/icons.svg", "/shared-pages.css", "/library.css", "/settings.js", "/toolbar.css"} {
		if !strings.Contains(string(sw), `"`+asset+`"`) {
			t.Errorf("service worker does not cache %q", asset)
		}
	}
}

func TestLibraryAndDetailUseUIShell(t *testing.T) {
	for _, selected := range []bool{false, true} {
		p := page{Lang: "en", Theme: "auto", Entries: []entry{{Key: "abc", recipe: recipe{Title: "Soup"}}}}
		p.Adapt.Scale = 1
		if selected {
			p.Selected = &p.Entries[0]
		}
		w := httptest.NewRecorder()
		renderLibrary(w, p)
		for _, want := range []string{"/ui/app.css", "/library.css", `id="app-screen"`, "Soup"} {
			if !strings.Contains(w.Body.String(), want) {
				t.Errorf("selected=%v: library missing %q", selected, want)
			}
		}
		if selected && !strings.Contains(w.Body.String(), `data-recipe-title="Soup"`) {
			t.Error("selected recipe missing offline-save title")
		}
		hasSearch := strings.Contains(w.Body.String(), `class="search-field"`)
		if hasSearch == selected {
			t.Errorf("selected=%v: search should belong to the list page only", selected)
		}
	}
}

func TestLinkImportUsesFrameworkField(t *testing.T) {
	w := httptest.NewRecorder()
	renderSharedPage(w, page{Lang: "en", LinkImport: &linkImportPage{Link: "https://example.com/recipe"}},
		"Import from link", "import-content")
	for _, want := range []string{`class="field field-url field-entry"`, `name="link"`, `value="https://example.com/recipe"`, `maxlength="4096"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("link import missing %q", want)
		}
	}
	german := httptest.NewRecorder()
	renderSharedPage(german, page{Lang: "de", LinkImport: &linkImportPage{}}, "Import from link", "import-content")
	if !strings.Contains(german.Body.String(), "(Pflichtfeld)") {
		t.Error("required label is not translated")
	}
}

func TestLibraryNavigationOmitsImportCollections(t *testing.T) {
	p := page{Lang: "en", Query: "soup", CollectionID: 4,
		Collections: []collection{{ID: 4, Name: "Family"}}}
	w := httptest.NewRecorder()
	renderLibrary(w, p)
	for _, want := range []string{
		`class="popup destinations"`, `All recipes`, `Favorites`, `value="soup"`,
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("collection selector missing %q", want)
		}
	}
	if strings.Contains(w.Body.String(), `id="collection-select"`) {
		t.Error("import collections must not appear in library navigation")
	}
}

func TestRecipeBatchControlsUseSingleToolbarField(t *testing.T) {
	p := page{Lang: "en", Selected: &entry{Key: "abc", recipe: recipe{Title: "Soup", Ingredients: "1 carrot"}}}
	p.Adapt.Scale = 2
	w := httptest.NewRecorder()
	renderLibrary(w, p)
	body := w.Body.String()
	for _, want := range []string{`id="batch-size-toolbar"`, `name="scale"`, `value="2" selected`} {
		if !strings.Contains(body, want) {
			t.Errorf("batch selector missing %q", want)
		}
	}
}

func TestCollectionViewLinksUseFrameworkLink(t *testing.T) {
	p := page{Lang: "en", Filter: "recent", Query: "soup", CollectionID: 4}
	w := httptest.NewRecorder()
	renderLibrary(w, p)
	body := w.Body.String()
	for _, want := range []string{
		`filter=recent`, `aria-current="page"`, `<span>Recent</span>`,
		`<span>Want to cook</span>`, `<span>Recent</span>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("collection links missing %q", want)
		}
	}
}

func TestCategoryUsesFrameworkLink(t *testing.T) {
	p := page{Lang: "en", Origin: "own", Category: "Family & Friends", Categories: []string{"Family & Friends"}}
	w := httptest.NewRecorder()
	renderLibrary(w, p)
	for _, want := range []string{
		`origin=own`, `<span>Family &amp; Friends</span>`,
		`category=Family`, `aria-current="page"`,
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("origin/category links missing %q", want)
		}
	}
}

func TestSettingsNavigationUsesFrameworkLinks(t *testing.T) {
	w := httptest.NewRecorder()
	renderSettings(w, page{Lang: "en", AuthEnabled: true})
	body := w.Body.String()
	for _, want := range []string{
		`href="/settings/account"`, `href="/cookbooks"`, `href="/about"`,
		`class="settings-row"`, `/ui/icons.svg#book`, `Cookbooks`,
		`href="/export" download`, `/ui/icons.svg#download`, `Licenses`,
		`https://github.com/malwikl/cookindex/releases`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("settings navigation missing %q", want)
		}
	}
}

func TestLanguagePreferenceUsesFrameworkField(t *testing.T) {
	w := httptest.NewRecorder()
	renderSettings(w, page{Lang: "de", LanguageChoice: "de"})
	for _, want := range []string{`class="field field-select"`, `id="language-choice"`, `name="lang"`, `value="de" selected`, `>Sprache</label>`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("language preference missing %q", want)
		}
	}
}

func TestFontSizePreferenceUsesFrameworkField(t *testing.T) {
	w := httptest.NewRecorder()
	renderSettings(w, page{Lang: "en"})
	for _, want := range []string{`id="font-scale"`, `name="font-scale"`, `aria-keyshortcuts="&#43; - 0"`, `value="100" selected`, `value="160"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("font-size preference missing %q", want)
		}
	}
}

func TestSettingsOmitsGroupingControl(t *testing.T) {
	w := httptest.NewRecorder()
	renderSettings(w, page{Lang: "en", Grouped: true})
	if strings.Contains(w.Body.String(), `name="grouping"`) {
		t.Error("removed grouping control appears in settings")
	}
}

func TestThemeUsesFrameworkSelect(t *testing.T) {
	w := httptest.NewRecorder()
	renderSettings(w, page{Lang: "en", Theme: "dark"})
	for _, want := range []string{`class="field field-select"`, `id="settings-theme"`, `name="theme"`, `>Dark mode</label>`, `value="dark" selected`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("theme switch missing %q", want)
		}
	}
}

func TestRecipeCardShowsRecipeMetadata(t *testing.T) {
	item := entry{Key: "abc", Photos: 1, recipe: recipe{
		Title: "Soup & bread", Language: "en", Text: "Warm meal",
		Yield: "4 portions", PrepTime: "10 min", CookTime: "20 min", TotalTime: "30 min",
		Categories: []string{"Dinner"}, Link: "https://www.example.org/soup",
	}}
	p := page{Lang: "en", Entries: []entry{item}, Selected: &item}
	p.Adapt.Scale = 1
	w := httptest.NewRecorder()
	renderLibrary(w, p)
	for _, want := range []string{
		`class="recipe-card-link" href="/recipes/abc" data-full-navigation aria-current="page"`,
		`src="/photos/abc/1"`, `lang="en">Soup &amp; bread</strong>`,
		`class="card-meta"`, `<dt>Yield</dt><dd>4 portions</dd>`,
		`<dt>Prep.</dt><dd>10 min</dd>`, `<dt>Cook</dt><dd>20 min</dd>`, `<dt>Total</dt><dd>30 min</dd>`,
		`class="card-description">Warm meal`, `class="card-categories"><span>Dinner</span>`,
		`class="card-source" href="https://www.example.org/soup"`, `>example.org</a>`,
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("recipe card missing %q", want)
		}
	}
}

func TestRecipeActionsUseFrameworkLinks(t *testing.T) {
	p := page{Lang: "en", Selected: &entry{Key: "abc", recipe: recipe{Title: "Soup"}}}
	p.Adapt.Scale = 1
	w := httptest.NewRecorder()
	renderLibrary(w, p)
	for _, want := range []string{
		`href="/recipes/abc/edit"`, `aria-label="Edit recipe"`, `/ui/icons.svg#edit`,
		`aria-label="Start cooking"`, `aria-keyshortcuts="K C"`, `/ui/icons.svg#play`,
		`aria-label="Back to collection"`, `data-ui-back`, `/ui/icons.svg#back`,
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("recipe action missing %q", want)
		}
	}
	if strings.Contains(w.Body.String(), `href="/recipes/abc/export"`) {
		t.Error("export should only be offered in settings")
	}
}

func TestRecipeDetailOmitsCategoryButton(t *testing.T) {
	p := page{Lang: "en", Selected: &entry{Key: "abc", recipe: recipe{Title: "Soup"}}, Categories: []string{"Dinner"}}
	p.Adapt.Scale = 1
	w := httptest.NewRecorder()
	renderLibrary(w, p)
	start, end := strings.Index(w.Body.String(), "<header"), strings.Index(w.Body.String(), "</header>")
	if start < 0 || end < start {
		t.Fatal("missing framework header")
	}
	header := w.Body.String()[start:end]
	if strings.Contains(header, `class="popup destinations"`) || strings.Contains(header, `destination-selection`) {
		t.Fatal("recipe details must not show the category/collection button")
	}
	if !strings.Contains(header, `data-ui-back`) {
		t.Fatal("recipe details must retain Back")
	}
}

func TestArchiveInputsUseFrameworkFields(t *testing.T) {
	w := httptest.NewRecorder()
	renderLibrary(w, page{Lang: "en"})
	upload := httptest.NewRecorder()
	renderSharedPage(upload, page{Lang: "en"}, "Import archive", "archive-upload-content")
	body := w.Body.String() + upload.Body.String()
	for _, want := range []string{
		`class="field field-file"`, `id="archive-upload"`, `id="empty-archive"`,
		`name="archive"`, `type="file"`, `accept=".melarecipes"`, `required`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("archive input missing %q", want)
		}
	}
}

func TestLibraryToolbarPlacement(t *testing.T) {
	w := httptest.NewRecorder()
	renderLibrary(w, page{Lang: "en"})
	body := w.Body.String()
	for _, want := range []string{
		`class="popup destinations"`,
		`class="popup toolbar-menu-overflowable add-menu"`, `aria-label="Add"`, `href="/recipes/new"`,
		`href="/import/link"`, `href="/import/archive"`, `title="Timer"`,
		`href="/settings"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("toolbar missing %q", want)
		}
	}
	if strings.Contains(body, `href="/export"`) {
		t.Error("collection export must only appear in settings")
	}
	popup := func(marker string) string {
		start := strings.Index(body, marker)
		if start < 0 {
			t.Errorf("missing popup %q", marker)
			return ""
		}
		end := strings.Index(body[start:], "</details>")
		if end < 0 {
			t.Errorf("unterminated popup %q", marker)
			return ""
		}
		return body[start : start+end]
	}
	categories := popup(`class="popup destinations"`)
	add := popup(`class="popup toolbar-menu-overflowable add-menu"`)
	for _, want := range []string{"All recipes", "Favorites", "Uncategorized", "Recent", "Want to cook"} {
		if !strings.Contains(categories, want) {
			t.Errorf("category menu missing %q", want)
		}
	}
	for _, want := range []string{"/recipes/new", "/import/link", "/import/archive"} {
		if !strings.Contains(add, want) {
			t.Errorf("add menu missing %q", want)
		}
	}
	if strings.Contains(body, `class="popup filter-menu"`) || strings.Contains(body, `class="popup more"`) {
		t.Error("removed filter or more menu is present")
	}
}

func TestSettingsReturnPreservesContext(t *testing.T) {
	p := page{Lang: "en", ReturnURL: "/?origin=own&q=soup"}
	w := httptest.NewRecorder()
	renderSettings(w, p)
	for _, want := range []string{
		`href="/?origin=own&amp;q=soup"`,
		`name="return" value="/?origin=own&amp;q=soup"`,
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("settings return context missing %q", want)
		}
	}
	for _, raw := range []string{"https://example.com/", "//example.com/", "/\\example.com", "/%2f%2fexample.com"} {
		if got := settingsReturnURL(raw); got != "/" {
			t.Errorf("unsafe return %q accepted as %q", raw, got)
		}
	}
	if got := clearReturnGrouping("/?group=on&origin=own&q=soup"); got != "/?origin=own&q=soup" {
		t.Errorf("grouping preference left stale return URL: %q", got)
	}
}

func TestLibraryContextTitle(t *testing.T) {
	collections := []collection{{ID: 4, Name: "Family"}}
	for _, tt := range []struct {
		page            page
		title, subtitle string
	}{
		{page: page{Lang: "en"}, title: "All recipes"},
		{page: page{Lang: "en", CollectionID: 4, Collections: collections}, title: "All recipes"},
		{page: page{Lang: "en", CollectionID: 4, Collections: collections, Filter: "recent"}, title: "Recent"},
		{page: page{Lang: "en", CollectionID: 4, Collections: collections, Category: "Dessert"}, title: "Dessert"},
		{page: page{Lang: "en", Cookbook: &cookbook{Name: "Sunday lunch"}}, title: "Sunday lunch"},
		{page: page{Lang: "en", Filter: "favorites"}, title: "Favorites"},
		{page: page{Lang: "en", Filter: "want"}, title: "Want to cook"},
	} {
		title, subtitle := libraryTitle(tt.page)
		if title != tt.title || subtitle != tt.subtitle {
			t.Errorf("libraryTitle(%+v) = %q, %q; want %q, %q", tt.page, title, subtitle, tt.title, tt.subtitle)
		}
	}
}

func TestSectionTabsAndMoreActions(t *testing.T) {
	for _, section := range []string{"collection", "cookbooks", "settings"} {
		tabs := sharedTabs("en", section)
		if len(tabs) != 3 || tabs[0].Label != "Recipes" || tabs[1].Label != "Cookbooks" || tabs[2].Label != "Settings" {
			t.Fatalf("unexpected tabs: %+v", tabs)
		}
		count := 0
		for _, tab := range tabs {
			if tab.Current {
				count++
			}
		}
		if count != 1 {
			t.Errorf("section %q has %d current tabs", section, count)
		}
	}
	actions := settingsActions("en", "/")
	if len(actions) != 3 || actions[0].Label != "Help & About" || actions[1].Label != "Licenses" || !strings.HasPrefix(actions[2].Label, "Release version:") {
		t.Errorf("unexpected more actions: %+v", actions)
	}
}

func TestGermanShellLabels(t *testing.T) {
	w := httptest.NewRecorder()
	renderLibrary(w, page{Lang: "de"})
	for _, want := range []string{
		`aria-label="Navigation"`, `aria-label="Suchen"`,
		`aria-label="Suche löschen"`, `aria-label="Hauptnavigation"`,
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("German shell missing %q", want)
		}
	}
}

func TestMaterialPreferenceControlsFrameworkNavigation(t *testing.T) {
	for _, choice := range []struct {
		value, class string
	}{
		{"0", "more-translucent"},
		{"1", ""},
		{"2", "opaque"},
	} {
		t.Run(choice.value, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/settings/material?return=%2Fcookbooks", strings.NewReader("value="+choice.value))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			saved := httptest.NewRecorder()
			saveMaterial(saved, request)
			result := saved.Result()
			if result.StatusCode != http.StatusSeeOther || result.Header.Get("Location") != "/settings?return=%2Fcookbooks" {
				t.Fatalf("unexpected save response: %d %q", result.StatusCode, result.Header.Get("Location"))
			}
			cookies := result.Cookies()
			if len(cookies) != 1 {
				t.Fatalf("expected one preference cookie, got %d", len(cookies))
			}
			request = httptest.NewRequest(http.MethodGet, "/settings", nil)
			request.AddCookie(cookies[0])
			p := page{}
			w := httptest.NewRecorder()
			settings(w, request, &p)
			renderSettings(w, p)
			body := w.Body.String()
			for _, want := range []string{
				`id="material" type="range" name="value" value="` + choice.value + `"`,
				`/ui/icons.svg#cooking-pot`,
				`/ui/icons.svg#book`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("settings page missing %q", want)
				}
			}
			for _, class := range []string{"more-translucent", "opaque"} {
				if strings.Contains(body, `class="`+class+`"`) != (class == choice.class) {
					t.Errorf("unexpected framework material class %q", class)
				}
			}
		})
	}
}
