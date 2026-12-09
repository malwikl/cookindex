package app

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecipePreviewHasBoundedUniqueCategories(t *testing.T) {
	card := frameworkCard(recipeCard{Recipe: entry{recipe: recipe{
		Title: "Soup", Yield: "4 portions", TotalTime: "30 min",
		Categories: []string{" Dinner ", "dinner", "", "Vegetarian", "Quick", "Soup"},
	}}})
	if got := strings.Join(card.Tags, "|"); got != "Dinner|Vegetarian|Quick" {
		t.Fatalf("preview categories = %q", got)
	}
	if got := strings.Join(card.Meta, "|"); got != "30 min|4 portions" {
		t.Fatalf("preview metadata = %q", got)
	}
}

func TestRecipePresentationUsesSharedMasterDetail(t *testing.T) {
	item := entry{Key: "soup", recipe: recipe{
		Title: "Soup", Ingredients: "1 carrot", Instructions: "Chop the carrot.",
	}}
	for _, selected := range []bool{false, true} {
		p := page{Lang: "en", Entries: []entry{item}}
		p.Adapt.Scale = 1
		if selected {
			p.Selected = &p.Entries[0]
		}
		w := httptest.NewRecorder()
		renderLibrary(w, p)
		body := w.Body.String()
		for _, want := range []string{"library ui-master-detail", "collection ui-master", `data-ui-scroll-key="recipe-collection"`, "/ui/list.css"} {
			if !strings.Contains(body, want) {
				t.Errorf("selected=%v: missing %q", selected, want)
			}
		}
		if selected {
			for _, want := range []string{"data-detail-open", "detail ui-detail", `data-ui-scroll-key="recipe-soup"`, "data-ui-back"} {
				if !strings.Contains(body, want) {
					t.Errorf("detail missing %q", want)
				}
			}
		}
	}
}

func TestRecipeActionsBelongToShellNotReadingContent(t *testing.T) {
	item := entry{Key: "soup", recipe: recipe{
		Title: "Soup", Ingredients: "1 carrot", Instructions: "Chop the carrot.",
	}}
	p := page{Lang: "en", Query: "carrot", Entries: []entry{item}, Selected: &item}
	p.Adapt.Scale = 1
	w := httptest.NewRecorder()
	renderLibrary(w, p)
	body := w.Body.String()
	headerEnd := strings.Index(body, "</header>")
	if headerEnd < 0 {
		t.Fatal("missing shell header")
	}
	header := body[:headerEnd]
	for _, want := range []string{
		`aria-label="Back to collection"`, `aria-label="Start cooking"`,
		`aria-label="Edit recipe"`, `aria-label="Adapt recipe"`,
		`id="batch-size-toolbar"`, `href="/?q=carrot"`,
	} {
		if !strings.Contains(header, want) {
			t.Errorf("header missing %q", want)
		}
	}
	content := body[headerEnd:]
	for _, unwanted := range []string{`class="recipe-actions"`, `class="recipe-sticky"`, `close-recipe`} {
		if strings.Contains(content, unwanted) {
			t.Errorf("reading content still contains %q", unwanted)
		}
	}
}

func TestCategoryFiltersBelongToListViewOnly(t *testing.T) {
	item := entry{Key: "soup", recipe: recipe{Title: "Soup", Categories: []string{"Dinner"}}}
	for _, selected := range []bool{false, true} {
		p := page{Lang: "en", Categories: []string{"Dinner"}, Entries: []entry{item}}
		p.Adapt.Scale = 1
		if selected {
			p.Selected = &item
		}
		w := httptest.NewRecorder()
		renderLibrary(w, p)
		body := w.Body.String()
		header := body[:strings.Index(body, "</header>")]
		hasCategories := strings.Contains(header, "category=Dinner")
		if hasCategories == selected {
			t.Errorf("selected=%v: category filters leaked or disappeared", selected)
		}
		if selected && strings.Contains(header, `class="search-field"`) {
			t.Error("detail inherited collection search")
		}
	}
}
