package app

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"html/template"
	"image/jpeg"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gen2brain/h265/heic"
	"github.com/malwikl/authkit"
	"github.com/malwikl/uikittest/ui"
	_ "modernc.org/sqlite"
)

//go:embed web/index.html
var markup string

//go:embed web/about.html
var aboutTemplate string

//go:embed web/cooking.html
var cookingTemplate string

//go:embed web/settings.html
var settingsTemplate string

//go:embed web/settings.js
var settingsJS string

//go:embed web/account.js
var accountJS string

//go:embed web/offline_content.html
var offlineTemplate string

// Set by the Go linker in Docker and release builds.
var (
	buildVersion = "dev"
	buildNumber  = ""
	buildTime    = ""
)

type buildInfo struct {
	Version, Number, Time string
}

//go:embed web/style.css
var css string

//go:embed web/shared-pages.css
var sharedPagesCSS string

//go:embed web/toolbar.css
var toolbarCSS string

//go:embed web/tokens.css
var tokensCSS string

//go:embed web/epilogue.woff2
var epilogue []byte

//go:embed web/cook.js
var cookJS string

//go:embed web/timer.js
var timerJS string

//go:embed web/menu.js
var menuJS string

//go:embed web/editor.js
var editorJS string

//go:embed web/browse.js
var browseJS string

const maxUpload = 512 << 20
const maxRecipe = 32 << 20
const maxExpanded = 1 << 30

type recipe struct {
	Title        string   `json:"title"`
	Text         string   `json:"text"`
	Ingredients  string   `json:"ingredients"`
	Instructions string   `json:"instructions"`
	Notes        string   `json:"notes"`
	Nutrition    string   `json:"nutrition"`
	Yield        string   `json:"yield"`
	PrepTime     string   `json:"prepTime"`
	CookTime     string   `json:"cookTime"`
	TotalTime    string   `json:"totalTime"`
	Link         string   `json:"link"`
	Language     string   `json:"language"`
	Date         float64  `json:"date"`
	Favorite     bool     `json:"favorite"`
	WantToCook   bool     `json:"wantToCook"`
	Categories   []string `json:"categories"`
}

type entry struct {
	recipe
	Key    string
	Photos int
	Origin string
}

type page struct {
	Entries                                  []entry
	Selected                                 *entry
	Categories                               []string
	Collections                              []collection
	CollectionID                             int64
	Query, Category, Filter, Error, Imported string
	Lang, LanguageChoice, Theme, UnitChoice  string
	Material                                 string
	Cooking, Grouped, CanGroup, Offline      bool
	AuthEnabled                              bool
	Adapt                                    adaptation
	Groups                                   []categoryGroup
	LinkImport                               *linkImportPage
	ArchiveReview                            *archiveReviewPage
	FolderImport                             *folderImportStatus
	About                                    *buildInfo
	Origin                                   string
	CookbookID                               string
	Cookbooks                                *cookbookPage
	Cookbook                                 *cookbook
	ReturnURL                                string
}

type app struct {
	db           *sql.DB
	authEnabled  bool
	folderImport *atomic.Uint64
	uploads      *archiveUploads
}

var views = template.Must(template.New("layout").Funcs(template.FuncMap{
	"importURLField":     importURLField,
	"browseSearchField":  browseSearchField,
	"collectionField":    collectionField,
	"recipeActionView":   recipeActionViewFor,
	"batchSizeField":     batchSizeField,
	"viewLink":           viewLink,
	"categoryLink":       categoryLink,
	"settingsLink":       settingsLink,
	"languageField":      languageField,
	"fontSizeField":      fontSizeField,
	"groupingField":      groupingField,
	"themeField":         themeField,
	"frameworkCard":      frameworkCard,
	"settingsDownload":   settingsDownload,
	"settingsPlainLink":  settingsPlainLink,
	"recipeLink":         recipeLink,
	"cookButton":         cookButton,
	"closeRecipeLink":    closeRecipeLink,
	"archiveField":       archiveField,
	"archiveButton":      archiveButton,
	"sections":           recipeSections,
	"categoryLines":      func(categories []string) string { return strings.Join(categories, "\n") },
	"editorPhoto":        editorPhoto,
	"ingredientSections": ingredientSections,
	"step":               formatStep,
	"instructions":       instructionSections,
	"durationParts":      durationParts,
	"instructionText":    func(text, lang string) struct{ Text, Lang string } { return struct{ Text, Lang string }{text, lang} },
	"source":             sourceName,
	"ingredient":         formatIngredient,
	"t":                  translate,
	"added":              addedDate,
	"photoNumbers": func(n int) []int {
		numbers := make([]int, n)
		for i := range numbers {
			numbers[i] = i + 1
		}
		return numbers
	},
}).Parse(markup + importTemplate + aboutTemplate + cookbookTemplate + archiveReviewTemplate))

var sharedRenderer = func() *ui.Renderer {
	funcs := template.FuncMap{
		"t": translate, "editorPhoto": editorPhoto,
		"importURLField": importURLField,
		"fontSizeField":  fontSizeField, "compactLayoutField": compactLayoutField, "archiveField": archiveField, "archiveButton": archiveButton, "settingsDownload": settingsDownload,
		"categoryLines": func(categories []string) string { return strings.Join(categories, "\n") },
		"sections":      recipeSections, "ingredientSections": ingredientSections,
		"ingredient": formatIngredient, "instructions": instructionSections,
		"step": formatStep, "durationParts": durationParts,
		"cookingFullscreen": func(lang string) struct{ Enter, Exit, Unavailable, Shortcuts string } {
			return struct{ Enter, Exit, Unavailable, Shortcuts string }{
				Enter: translate(lang, "Enter fullscreen"), Exit: translate(lang, "Exit fullscreen"),
				Unavailable: translate(lang, "Fullscreen unavailable"), Shortcuts: "F V",
			}
		},
		"instructionText": func(text, lang string) struct{ Text, Lang string } { return struct{ Text, Lang string }{text, lang} },
	}
	icons := strings.SplitN(markup, `{{define "categories"}}`, 2)[0]
	content := template.Must(template.New("cookindex-content").Funcs(funcs).Parse(icons + importTemplate + aboutTemplate + cookbookTemplate + archiveReviewTemplate + cookingTemplate + settingsTemplate + offlineTemplate + `{{define "shared-timer"}}{{template "timer" .Data}}{{end}}{{define "about-content"}}{{template "about" .Data}}{{end}}{{define "cookbooks-content"}}{{template "cookbooks" .Data}}{{end}}{{define "archive-content"}}{{template "archive-review" .Data}}{{end}}{{define "import-content"}}{{template "link-import" .Data}}{{end}}`))
	for _, name := range []string{"timer", "scroll-indicators", "ingredient-text", "timed-text", "instruction-list"} {
		if _, err := content.AddParseTree(name, views.Lookup(name).Tree); err != nil {
			panic(err)
		}
	}
	renderer, err := ui.NewRendererWithFuncs(content, funcs)
	if err != nil {
		panic(err)
	}
	return renderer
}()

func importURLField(lang, value string) ui.FieldView {
	return ui.FieldView{
		ID: "import-link",
		Field: ui.Field{Name: "link", Label: translate(lang, "Recipe website URL"),
			Kind: "url", Value: value, Required: true, RequiredLabel: translate(lang, "Required"), MaxLength: 4096},
	}
}

func browseSearchField(lang, value string) ui.FieldView {
	return ui.FieldView{
		ID: "query",
		Field: ui.Field{Name: "q", Label: translate(lang, "Search recipes"), Kind: "search",
			Value: value, Placeholder: translate(lang, "Title, ingredient, category…"), HideLabel: true},
	}
}

func collectionField(lang string, collections []collection, selected int64) ui.FieldView {
	options := []ui.Option{{Value: "", Label: translate(lang, "All collections")}}
	for _, c := range collections {
		options = append(options, ui.Option{Value: strconv.FormatInt(c.ID, 10), Label: c.Label(lang)})
	}
	value := ""
	if selected > 0 {
		value = strconv.FormatInt(selected, 10)
	}
	return ui.FieldView{
		ID: "collection-select",
		Field: ui.Field{Name: "collection", Label: translate(lang, "Collection"),
			Kind: "select", Value: value, Options: options, HideLabel: true},
	}
}

type recipeActionView struct {
	page
	ControlID string
}

func recipeActionViewFor(p page, id string) recipeActionView {
	return recipeActionView{page: p, ControlID: id}
}

func batchSizeField(lang, id string, sizes []batchSize) ui.FieldView {
	options := make([]ui.Option, 0, len(sizes))
	for _, size := range sizes {
		options = append(options, ui.Option{Value: size.Value, Label: size.Label, Selected: size.Active})
	}
	return ui.FieldView{
		ID: "batch-size-" + id,
		Field: ui.Field{Name: "scale", Label: translate(lang, "Batch size"),
			Kind: "select", Options: options},
	}
}

func viewLink(lang, label, url string, current bool) ui.Link {
	return ui.Link{Label: translate(lang, label), URL: url, Current: current}
}

func categoryLink(label, url string, current bool) ui.Link {
	return ui.Link{Label: label, URL: url, Current: current}
}

func settingsLink(lang, label, url, icon string) ui.Link {
	return ui.Link{Label: translate(lang, label), URL: url, Icon: icon, Class: "option-row"}
}

func settingsDownload(lang, label, url string) ui.Link {
	link := settingsLink(lang, label, url, "download")
	link.Download = true
	return link
}

func settingsPlainLink(label, url string) ui.Link {
	return ui.Link{Label: label, URL: url, Class: "option-row"}
}

func recipeLink(lang, key, action string) ui.Link {
	label, icon := "Edit recipe", "edit"
	if action == "export" {
		label, icon = "Export recipe", "download"
	}
	label = translate(lang, label)
	return ui.Link{
		Label: label, AriaLabel: label, Title: label, Icon: icon,
		URL: "/recipes/" + key + "/" + action, Class: "button", HideLabel: true,
		Download: action == "export",
	}
}

func cookButton(lang string) ui.Button {
	return ui.Button{Label: translate(lang, "Start cooking"), Icon: "play", Type: "submit",
		Class: "button primary", KeyShortcuts: "K C", HideLabel: true}
}

func closeRecipeLink(p page) ui.Link {
	url := p.ListURL()
	if p.Offline {
		url = "/offline"
	}
	label := translate(p.Lang, "Close recipe")
	return ui.Link{Label: label, AriaLabel: label, Title: label, KeyShortcuts: "Escape",
		URL: url, Icon: "close", Class: "button close-recipe", HideLabel: true, Back: true}
}

func archiveField(lang, id string) ui.FieldView {
	return ui.FieldView{
		ID: id,
		Field: ui.Field{Name: "archive", Label: translate(lang, "Mela archive"),
			Kind: "file", Accept: ".melarecipes", Required: true, RequiredLabel: translate(lang, "Required")},
	}
}

func archiveButton(lang string, menu bool) ui.Button {
	if menu {
		return ui.Button{Label: translate(lang, "Review archive import"), Icon: "upload", Class: "option-row primary", Type: "submit"}
	}
	return ui.Button{Label: translate(lang, "Upload Mela archive"), Class: "button", Type: "submit"}
}

func languageField(lang, value string) ui.FieldView {
	return ui.FieldView{
		ID: "language-choice",
		Field: ui.Field{Name: "lang", Label: translate(lang, "Language"), Kind: "select", Value: value,
			Options: []ui.Option{{Value: "auto", Label: "AUTO"}, {Value: "de", Label: "DE"}, {Value: "en", Label: "EN"}}},
	}
}

func fontSizeField(lang string) ui.FieldView {
	options := make([]ui.Option, 0, 9)
	for size := 80; size <= 160; size += 10 {
		value := strconv.Itoa(size)
		options = append(options, ui.Option{Value: value, Label: value + "%"})
	}
	return ui.FieldView{
		ID: "font-scale",
		Field: ui.Field{Name: "font-scale", Label: translate(lang, "Text size"),
			Kind: "select", Value: "100", KeyShortcuts: "+ - 0", Options: options},
	}
}

func compactLayoutField(lang string) ui.FieldView {
	return ui.FieldView{ID: "compact-layout", Field: ui.Field{
		Name: "compact-layout", Label: translate(lang, "Compact mode"), Kind: "switch",
		Hint: translate(lang, "Use tighter spacing without reducing touch targets."),
	}}
}

func groupingField(lang string, checked bool) ui.FieldView {
	return ui.FieldView{
		ID: "grouping-choice",
		Field: ui.Field{Name: "grouping", Label: translate(lang, "Group by category"),
			Kind: "switch", Checked: checked},
	}
}

func themeField(lang string) ui.FieldView {
	return ui.FieldView{
		ID:    "theme-choice",
		Field: ui.Field{Name: "theme", Label: translate(lang, "Dark mode"), Kind: "switch"},
	}
}

func frameworkCard(card recipeCard) ui.Card {
	result := ui.Card{
		URL: card.URL, Title: card.Recipe.Title, Language: card.Recipe.Language,
		Description: card.Description,
		Current:     card.Active, Priority: card.Lead,
	}
	// Gallery cards are previews, not a second taxonomy browser. Keep the
	// complete categories on the detail page and in the existing navigation.
	seen := make(map[string]bool)
	for _, category := range card.Recipe.Categories {
		category = strings.TrimSpace(category)
		key := strings.ToLower(category)
		if category == "" || seen[key] {
			continue
		}
		seen[key] = true
		result.Tags = append(result.Tags, category)
		if len(result.Tags) == 3 {
			break
		}
	}
	if card.Recipe.Photos > 0 {
		result.Image = "/photos/" + card.Recipe.Key + "/1"
	}
	for _, value := range []string{card.Recipe.TotalTime, card.Recipe.Yield, card.Source} {
		if value != "" {
			result.Meta = append(result.Meta, value)
		}
	}
	return result
}

func renderAbout(w http.ResponseWriter, p page) {
	renderSharedPage(w, p, "Help & About", "about-content")
}

func renderSharedPage(w http.ResponseWriter, p page, titleKey, content string) {
	title := translate(p.Lang, titleKey)
	back := "/"
	if p.Cooking && p.Selected != nil {
		back = p.RecipeURL(p.Selected.Key)
		if p.Offline {
			back = "/recipes/" + p.Selected.Key
		}
	}
	scripts := []string{"/editor.js", "/menu.js", "/settings.js", "/timer.js"}
	if p.Cooking {
		scripts = append(scripts, "/cook.js")
	}
	if content == "account-content" {
		scripts = append(scripts, "/account.js")
	}
	section := "collection"
	if content == "account-content" {
		section = "settings"
		back = "/settings"
	}
	var toolbarMenus []ui.Menu
	var toolbarLinks []ui.Link
	var refresh *ui.Refresh
	mainPage := false
	toolbarName := "shared-timer"
	if p.Cooking {
		toolbarName = "cooking-actions"
	}
	if p.Cookbooks != nil {
		toolbarName = "cookbook-toolbar"
		scripts = append(scripts, "/cookbooks.js")
		section = "cookbooks"
		label := translate(p.Lang, "New cookbook")
		toolbarLinks = []ui.Link{{URL: "/cookbooks?new=1", Label: label, AriaLabel: label, Title: label, Icon: "add", Class: "control", HideLabel: true, OpensForm: true}}
		if p.Cookbooks.Current == nil && !p.Cookbooks.New {
			back = ""
			mainPage = true
			refresh = &ui.Refresh{
				Label: translate(p.Lang, "Refresh"), Pull: translate(p.Lang, "Pull to refresh"),
				Release: translate(p.Lang, "Release to refresh"), Busy: translate(p.Lang, "Refreshing…"),
				Error: translate(p.Lang, "Could not refresh. Try again."),
			}
		} else {
			back = "/cookbooks"
		}
	}
	var tabs []ui.Link
	if !p.Cooking {
		tabs = tabsWithSettingsReturn(p.Lang, section, back)
	}
	err := sharedRenderer.Render(w, cookIndexPage(ui.Page{
		MoreTranslucent: p.materialValue() == "0", Opaque: p.materialValue() == "2",
		Language: p.Lang, Theme: p.Theme, ThemeColor: "#fffdf9", DarkThemeColor: "#191816", LanguageChoice: p.LanguageChoice,
		App: "CookIndex", Title: title, Heading: title,
		Back: back, Depth: 1, Section: section, Narrow: !p.Cooking, Main: mainPage,
		Tabs:        tabs,
		ViewActions: &ui.ViewActions{Menus: toolbarMenus, Links: toolbarLinks, Template: toolbarName},
		Labels:      shellLabels(p.Lang), Refresh: refresh,
		Content: content, Data: p, Offline: p.Offline,
		Scripts: scripts, Stylesheets: []string{"/shared-pages.css", "/toolbar.css"},
	}, p.AuthEnabled))
	if err != nil {
		log.Printf("render %s: %v", content, err)
	}
}

func sharedDestinations(lang string) []ui.Link {
	return []ui.Link{
		{Label: translate(lang, "Recipe collection"), URL: "/", Icon: "cooking-pot"},
		{Label: translate(lang, "Cookbooks"), URL: "/cookbooks", Icon: "book"},
		{Label: translate(lang, "Help & About"), URL: "/about", Icon: "settings"},
	}
}

func shellLabels(lang string) ui.Labels {
	return ui.Labels{
		Skip: translate(lang, "Skip to content"), Destinations: translate(lang, "Destinations"),
		Back: translate(lang, "Back"), More: translate(lang, "More"), Search: translate(lang, "Search"),
		ClearSearch: translate(lang, "Clear search"), Navigation: translate(lang, "Main navigation"),
	}
}

func sharedTabs(lang, section string) []ui.Link {
	return []ui.Link{
		{ID: "recipes", Label: translate(lang, "Recipes"), URL: "/", Icon: "cooking-pot", Active: section == "collection", Current: section == "collection"},
		{ID: "cookbooks", Label: translate(lang, "Cookbooks"), URL: "/cookbooks", Icon: "book", Active: section == "cookbooks", Current: section == "cookbooks"},
		{ID: "settings", Label: translate(lang, "Settings"), URL: "/settings", Icon: "settings", Active: section == "settings", Current: section == "settings", FullNavigation: true},
	}
}

func tabsWithSettingsReturn(lang, section, back string) []ui.Link {
	tabs := sharedTabs(lang, section)
	query := make(url.Values)
	if back = settingsReturnURL(back); back != "/" {
		query.Set("return", back)
	}
	tabs[2].URL = urlWithQuery("/settings", query)
	return tabs
}

func settingsReturnURL(raw string) string {
	parsed, err := url.ParseRequestURI(raw)
	if err != nil || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") ||
		strings.HasPrefix(parsed.Path, "//") || strings.Contains(parsed.Path, `\`) || parsed.IsAbs() || parsed.Host != "" {
		return "/"
	}
	return parsed.RequestURI()
}

func clearReturnGrouping(raw string) string {
	parsed, err := url.ParseRequestURI(settingsReturnURL(raw))
	if err != nil {
		return "/"
	}
	query := parsed.Query()
	query.Del("group")
	parsed.RawQuery = query.Encode()
	return parsed.RequestURI()
}

func settingsActions(lang, back string) []ui.Link {
	return []ui.Link{
		{Label: translate(lang, "Help & About"), URL: "/about", FullNavigation: true},
		{Label: translate(lang, "Licenses"), URL: "https://github.com/malwikl/cookindex/blob/main/THIRD_PARTY_NOTICES.md"},
		{Label: translate(lang, "Release version") + ": " + buildVersion, URL: (page{}).ReleaseURL()},
	}
}

type settingsPageData struct {
	Lang, ReturnURL string
	Preferences     []ui.FieldView
	Groups          []ui.SettingsGroup
}

func settingsData(p page) settingsPageData {
	field := func(id, name, label, value string, options []ui.Option) ui.FieldView {
		return ui.FieldView{ID: id, Field: ui.Field{Name: name, Label: translate(p.Lang, label), Kind: "select", Value: value, Options: options}}
	}
	data := settingsPageData{
		Lang: p.Lang, ReturnURL: settingsReturnURL(p.ReturnURL),
		Preferences: []ui.FieldView{
			field("settings-theme", "theme", "Dark mode", p.Theme, []ui.Option{
				{Value: "auto", Label: translate(p.Lang, "Automatic")},
				{Value: "light", Label: translate(p.Lang, "Light")},
				{Value: "dark", Label: translate(p.Lang, "Dark")},
			}),
			languageField(p.Lang, p.LanguageChoice),
		},
		Groups: []ui.SettingsGroup{{Rows: []ui.SettingsRow{
			{Label: translate(p.Lang, "Help & About"), URL: "/about", Icon: "settings"},
			{Label: translate(p.Lang, "Offline"), URL: "/offline"},
			{Label: translate(p.Lang, "Licenses"), URL: "https://github.com/malwikl/cookindex/blob/main/THIRD_PARTY_NOTICES.md"},
			{Label: translate(p.Lang, "Release version"), Value: p.Version(), URL: p.ReleaseURL()},
		}}},
	}
	materialURL := "/settings/material"
	if data.ReturnURL != "/" {
		materialURL = urlWithQuery(materialURL, url.Values{"return": {data.ReturnURL}})
	}
	data.Groups = append(data.Groups, ui.SettingsGroup{
		Title: translate(p.Lang, "Appearance"),
		Rows: []ui.SettingsRow{{Slider: &ui.Slider{
			ID: "material", Label: translate(p.Lang, "Translucency"), URL: materialURL,
			Value: p.materialValue(), Min: "0", Max: "2", Step: "1",
			Stops: []ui.Option{
				{Value: "0", Label: translate(p.Lang, "More translucent")},
				{Value: "1", Label: translate(p.Lang, "Balanced")},
				{Value: "2", Label: translate(p.Lang, "Reduced")},
			},
		}}},
	})
	if p.AuthEnabled {
		data.Groups[0].Rows = append([]ui.SettingsRow{{Label: translate(p.Lang, "Account and access"), URL: "/settings/account", Icon: "settings"}}, data.Groups[0].Rows...)
	}
	return data
}

func cookIndexPage(config ui.Page, authEnabled bool) ui.Page {
	config.Accent = "cookindex"
	config.Favicon = faviconPath
	config.TouchIcon = touchIconPath
	if authEnabled {
		// The iOS Home Screen chrome is independent of offline support.
		if config.Meta == nil {
			config.Meta = make(map[string]string, 2)
		}
		config.Meta["apple-mobile-web-app-capable"] = "yes"
		config.Meta["apple-mobile-web-app-status-bar-style"] = "black-translucent"
	} else {
		config.Manifest = "/manifest.webmanifest"
	}
	return config
}

func renderSettings(w http.ResponseWriter, p page) {
	title := translate(p.Lang, "Settings")
	err := sharedRenderer.Render(w, cookIndexPage(ui.Page{
		MoreTranslucent: p.materialValue() == "0", Opaque: p.materialValue() == "2",
		Language: p.Lang, Theme: p.Theme, ThemeColor: "#fffdf9", DarkThemeColor: "#191816", LanguageChoice: p.LanguageChoice,
		App: "CookIndex", Title: title, Depth: 0, Section: "settings", Narrow: true, Main: true,
		Tabs:    settingsTabs(p),
		Labels:  shellLabels(p.Lang),
		Content: "settings-content", ViewActions: &ui.ViewActions{Template: "shared-timer"}, Data: settingsData(p),
		Scripts: []string{"/menu.js", "/settings.js", "/timer.js"}, Stylesheets: []string{"/shared-pages.css", "/toolbar.css"},
	}, p.AuthEnabled))
	if err != nil {
		log.Printf("render settings: %v", err)
	}
}

func settingsTabs(p page) []ui.Link {
	tabs := sharedTabs(p.Lang, "settings")
	tabs[0].URL = settingsReturnURL(p.ReturnURL)
	return tabs
}

func libraryDestinations(p page) []ui.NavigationGroup {
	if p.Offline || p.Selected != nil {
		return []ui.NavigationGroup{{Title: translate(p.Lang, "Recipe collection"), Links: sharedDestinations(p.Lang)}}
	}
	var groups []ui.NavigationGroup
	add := func(group *ui.NavigationGroup, label, target string, current bool) {
		group.Links = append(group.Links, ui.Link{Label: label, URL: target, Current: current, FullNavigation: true})
	}
	views := ui.NavigationGroup{Title: translate(p.Lang, "Recipe collection")}
	add(&views, translate(p.Lang, "All recipes"), "/", p.CookbookID == "" && p.Category == "" && p.Filter == "" && p.Query == "")
	add(&views, translate(p.Lang, "Recent"), p.CollectionViewURL("recent"), p.Filter == "recent")
	add(&views, translate(p.Lang, "Favorites"), p.CollectionViewURL("favorites"), p.Filter == "favorites")
	add(&views, translate(p.Lang, "Want to cook"), p.CollectionViewURL("want"), p.Filter == "want")
	groups = append(groups, views)
	categories := ui.NavigationGroup{Title: translate(p.Lang, "Categories")}
	for _, category := range p.Categories {
		add(&categories, category, p.CategoryURL(category), p.Category == category)
	}
	add(&categories, translate(p.Lang, "Uncategorized"), p.FilterURL("uncategorized"), p.Filter == "uncategorized")
	groups = append(groups, categories)
	return groups
}

func libraryCollectionSelection(p page) *ui.Selection {
	// Import destinations are bookkeeping, not library navigation.
	return nil
}

func libraryTitle(p page) (string, string) {
	if p.Offline {
		return translate(p.Lang, "Offline recipes"), ""
	}
	title := ""
	switch {
	case p.Category != "":
		title = p.Category
	case p.Filter == "recent":
		title = translate(p.Lang, "Recent")
	case p.Filter == "want":
		title = translate(p.Lang, "Want to cook")
	case p.Filter == "favorites":
		title = translate(p.Lang, "Favorites")
	case p.Filter == "uncategorized":
		title = translate(p.Lang, "Uncategorized")
	case p.Cookbook != nil:
		return p.Cookbook.Name, ""
	default:
		title = translate(p.Lang, "All recipes")
	}
	return title, ""
}

func libraryAddMenu(p page) []ui.Menu {
	if p.Offline {
		return nil
	}
	return []ui.Menu{{Label: translate(p.Lang, "Add"), Icon: "add", Class: "add-menu", Links: []ui.Link{
		{Label: translate(p.Lang, "Create new recipe"), URL: "/recipes/new", FullNavigation: true, OpensForm: true},
		{Label: translate(p.Lang, "Import from link"), URL: "/import/link", FullNavigation: true},
		{Label: translate(p.Lang, "Import archive"), URL: "/import/archive", FullNavigation: true},
	}}}
}

func libraryListActions(p page) *ui.ViewActions {
	return &ui.ViewActions{
		Menus: libraryAddMenu(p), Search: librarySearch(p),
		Template: "recipe-list-actions",
	}
}

func libraryDetailActions(p page) *ui.ViewActions {
	actions := &ui.ViewActions{Template: "recipe-detail-actions"}
	actions.Links = append(actions.Links, ui.Link{
		Label: translate(p.Lang, "Start cooking"), AriaLabel: translate(p.Lang, "Start cooking"),
		Title: translate(p.Lang, "Start cooking"), Icon: "play", Class: "control",
		URL:       urlWithQuery("/cook/"+p.Selected.Key, p.CookParams()),
		HideLabel: true, FullNavigation: true, KeyShortcuts: "K C", Priority: true,
	})
	if !p.Offline {
		edit := recipeLink(p.Lang, p.Selected.Key, "edit")
		edit.Class, edit.FullNavigation = "control", true
		actions.Links = append(actions.Links, edit)
	}
	return actions
}

func librarySearch(p page) *ui.Search {
	if p.Offline {
		return nil
	}
	params := p.browseParams()
	params.Del("q")
	fields := make(map[string]string, len(params))
	for key := range params {
		fields[key] = params.Get(key)
	}
	return &ui.Search{
		URL: "/", Query: p.Query, ClearURL: urlWithQuery("/", params),
		Label: translate(p.Lang, "Search recipes"), Fields: fields,
	}
}

// libraryRenderer composes the existing recipe workflow with the shared shell.
// The library's application-specific controls remain separate from ui's
// reserved component templates.
var libraryRenderer = func() *ui.Renderer {
	funcs := template.FuncMap{
		"t": translate, "sections": recipeSections, "ingredientSections": ingredientSections,
		"editorPhoto":       editorPhoto,
		"categoryLines":     func(categories []string) string { return strings.Join(categories, "\n") },
		"browseSearchField": browseSearchField,
		"collectionField":   collectionField,
		"recipeActionView":  recipeActionViewFor,
		"batchSizeField":    batchSizeField,
		"viewLink":          viewLink,
		"categoryLink":      categoryLink,
		"settingsLink":      settingsLink,
		"languageField":     languageField,
		"fontSizeField":     fontSizeField,
		"groupingField":     groupingField,
		"themeField":        themeField,
		"frameworkCard":     frameworkCard,
		"settingsDownload":  settingsDownload,
		"settingsPlainLink": settingsPlainLink,
		"recipeLink":        recipeLink,
		"cookButton":        cookButton,
		"closeRecipeLink":   closeRecipeLink,
		"archiveField":      archiveField,
		"archiveButton":     archiveButton,
		"ingredient":        formatIngredient, "instructions": instructionSections, "step": formatStep,
		"durationParts": durationParts, "source": sourceName, "added": addedDate,
		"instructionText": func(text, lang string) struct{ Text, Lang string } { return struct{ Text, Lang string }{text, lang} },
		"photoNumbers": func(n int) []int {
			numbers := make([]int, n)
			for i := range numbers {
				numbers[i] = i + 1
			}
			return numbers
		},
	}
	start := strings.Index(markup, `  <span class="list-count" hidden>`)
	if start < 0 {
		panic("library template start not found")
	}
	end := strings.Index(markup[start:], "\n  </main>\n{{end}}\n</div>")
	if end < 0 {
		panic("library template end not found")
	}
	body := markup[start : start+end+len("\n  </main>")]
	body = strings.ReplaceAll(body, `{{template "settings" .}}`, `{{template "legacy-settings" .}}`)
	body = strings.Replace(body, `<main class="library `, `<div class="library `, 1)
	body = strings.TrimSuffix(body, `</main>`) + `</div>`
	content := template.Must(template.New("library-app").Funcs(funcs).Parse(
		`{{define "library-timer"}}{{template "timer" .Data}}{{end}}{{define "library-content"}}{{$ := .Data}}{{with .Data}}{{$lang := .Lang}}<div class="legacy-content" id="app-screen">{{with .FolderImport}}<div class="notice" data-folder-import="{{.Revision}}" data-collection-url="{{$.ListURL}}" {{if not .Active}}hidden{{end}}><div class="import-progress"><label for="folder-import-progress">{{t $lang "Import progress"}}</label><progress id="folder-import-progress" max="100"></progress><span role="status">{{t $lang "Importing recipes…"}}</span></div></div>{{end}}{{if not (and .FolderImport .FolderImport.Active)}}<div data-recipe-screen>` + body + `</div>{{end}}</div>{{end}}{{end}}`))
	for _, name := range []string{"action-icon", "categories", "scroll-indicators", "timer", "browse-fields", "recipe-actions", "adapt", "recipe-card", "ingredient-text", "timed-text", "instruction-list", "options", "recipe-form", "new-recipe-sheet", "import-photo"} {
		if _, err := content.AddParseTree(name, views.Lookup(name).Tree); err != nil {
			panic(err)
		}
	}
	if _, err := content.AddParseTree("library-body", content.Lookup("library-content").Tree.Copy()); err != nil {
		panic(err)
	}
	template.Must(content.Parse(`{{define "library-content"}}{{template "library-body" .}}{{template "new-recipe-sheet" .Data}}{{end}}`))
	settingsStart := strings.Index(markup, `{{define "settings"}}`)
	settingsEnd := strings.Index(markup, `{{define "options"}}`)
	settingsMarkup := strings.Replace(markup[settingsStart:settingsEnd], `{{define "settings"}}`, `{{define "legacy-settings"}}`, 1)
	template.Must(content.Parse(settingsMarkup))
	template.Must(content.Parse(`{{define "recipe-list-actions"}}{{template "timer" .Data}}{{end}}
{{define "recipe-detail-actions"}}{{if and (not .Data.Offline) .Data.Selected.Ingredients}}{{template "adapt" (recipeActionView .Data "toolbar")}}{{end}}{{template "timer" .Data}}{{end}}`))
	renderer, err := ui.NewRendererWithFuncs(content, funcs)
	if err != nil {
		panic(err)
	}
	return renderer
}()

func renderLibrary(w http.ResponseWriter, p page) {
	scripts := []string{"/settings.js", "/menu.js", "/timer.js", "/browse.js", "/cook.js", "/editor.js"}
	if !p.AuthEnabled {
		scripts = append(scripts, "/app.js")
	}
	title := ""
	if p.Selected != nil {
		title = p.Selected.Title
	}
	back := p.ListURL()
	if p.Selected != nil {
		back = p.RecipeURL(p.Selected.Key)
	}
	if p.Offline {
		back = "/offline"
	}
	heading, subtitle := libraryTitle(p)
	tabs := tabsWithSettingsReturn(p.Lang, "collection", back)
	if p.Cookbook != nil {
		tabs = tabsWithSettingsReturn(p.Lang, "cookbooks", back)
	}
	parent := ""
	labels := shellLabels(p.Lang)
	actions := libraryListActions(p)
	destinations, selection := libraryDestinations(p), libraryCollectionSelection(p)
	if p.Selected != nil {
		parent = p.ListURL()
		if p.Offline {
			parent = "/offline"
		}
		heading, subtitle = p.Selected.Title, ""
		labels.Back = translate(p.Lang, "Back to collection")
		actions = libraryDetailActions(p)
		destinations, selection = nil, nil
	}
	err := libraryRenderer.Render(w, cookIndexPage(ui.Page{
		MoreTranslucent: p.materialValue() == "0", Opaque: p.materialValue() == "2",
		Language: p.Lang, Theme: p.Theme, ThemeColor: "#fffdf9", DarkThemeColor: "#191816", LanguageChoice: p.LanguageChoice,
		App: "CookIndex", Title: heading, TitleSubtitle: subtitle, CompactTitle: true, Main: p.Selected == nil, Back: parent,
		DestinationGroups: destinations, DestinationSelection: selection, Tabs: tabs,
		ViewActions: actions,
		Labels:      labels,
		Section:     "collection", Content: "library-content", Data: p,
		Offline: p.Offline, BodyData: map[string]string{"recipe-title": title}, Scripts: scripts,
		Stylesheets: []string{"/shared-pages.css", "/library.css", "/toolbar.css"},
	}, p.AuthEnabled))
	if err != nil {
		log.Printf("render library: %v", err)
	}
}

func Run() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	path := flag.String("db", "recipes.db", "SQLite database path")
	importPath := flag.String("import", "", "import a Mela archive and exit")
	importCollection := flag.String("import-collection", "", "target collection name for -import")
	importStrategy := flag.String("import-mode", "", "mode for -import: replace, overwrite, or delta (default overwrite)")
	importDir := flag.String("import-dir", os.Getenv("COOKINDEX_IMPORT_DIR"), "watch a directory for Mela archives")
	flag.Parse()

	db, err := sql.Open("sqlite", *path)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	err = initializeDB(db)
	if err != nil {
		log.Fatal(err)
	}
	a := app{db: db, uploads: new(archiveUploads)}
	if *importDir != "" {
		a.folderImport = new(atomic.Uint64)
	}
	if *importPath != "" {
		target := importDestination{name: strings.TrimSpace(*importCollection)}
		mode := importOverwrite
		if *importStrategy != "" {
			mode = importMode(*importStrategy)
		}
		if !mode.valid() || len([]rune(target.name)) > 100 || *importCollection != "" && target.name == "" {
			log.Fatal("Invalid import collection or mode")
		}
		if target.name == "" && mode == importReplace {
			log.Fatal("Replacing recipes requires -import-collection")
		}
		file, err := os.Open(*importPath)
		if err != nil {
			log.Fatal(err)
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			log.Fatal(err)
		}
		_, err = a.importMela(context.Background(), "cli", filepath.Base(*importPath), file, info.Size(), target, mode)
		if err != nil {
			log.Fatal(err)
		}
		return
	}

	mode := authkit.Mode(strings.ToLower(strings.TrimSpace(os.Getenv("COOKINDEX_AUTH_MODE"))))
	if mode == "" {
		mode = authkit.ModeNone
	}
	secureCookies, _ := strconv.ParseBool(os.Getenv("COOKINDEX_AUTH_SECURE_COOKIES"))
	origins := splitList(os.Getenv("COOKINDEX_AUTH_ORIGINS"))
	if len(origins) == 0 {
		origins = []string{"http://localhost:8080", "http://127.0.0.1:8080"}
	}
	var authStore authkit.Store
	if mode != authkit.ModeNone {
		store, err := authkit.NewSQLiteStore(db)
		if err != nil {
			log.Fatal(err)
		}
		authStore = store
	}
	const homeURL = "/"
	authConfig := authkit.Config{
		Mode: mode, DisplayName: "CookIndex", ReturnURL: homeURL, RPID: strings.TrimSpace(os.Getenv("COOKINDEX_AUTH_RP_ID")),
		Origins: origins, BootstrapCode: os.Getenv("COOKINDEX_AUTH_BOOTSTRAP_CODE"), SecureCookies: secureCookies,
		OIDCIssuer: os.Getenv("COOKINDEX_OPENIDCONNECT_ISSUER"), OIDCClientID: os.Getenv("COOKINDEX_OPENIDCONNECT_CLIENT_ID"),
		OIDCSecret: os.Getenv("COOKINDEX_OPENIDCONNECT_CLIENT_SECRET"), OIDCRedirect: os.Getenv("COOKINDEX_OPENIDCONNECT_REDIRECT_URL"),
	}
	oidcAccess := strings.ToLower(strings.TrimSpace(os.Getenv("COOKINDEX_OPENIDCONNECT_ACCESS")))
	oidcGroupList := strings.TrimSpace(os.Getenv("COOKINDEX_OPENIDCONNECT_REQUIRED_GROUPS"))
	oidcGroups := splitList(oidcGroupList)
	if mode == authkit.ModeOpenIDConnect && oidcGroupList != "" && len(oidcGroups) == 0 {
		log.Fatal("COOKINDEX_OPENIDCONNECT_REQUIRED_GROUPS must contain at least one group name when set")
	}
	authConfig.OIDCAccess = oidcAccess
	authConfig.OIDCRequiredGroups = oidcGroups
	provider, err := authkit.New(authConfig, authStore)
	if err != nil {
		log.Fatal(err)
	}
	a.authEnabled = mode != authkit.ModeNone

	mux := http.NewServeMux()
	mux.Handle("GET /ui/", http.StripPrefix("/ui/", ui.Assets()))
	mux.HandleFunc("GET /shared-pages.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = io.WriteString(w, sharedPagesCSS)
	})
	mux.HandleFunc("GET /toolbar.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = io.WriteString(w, toolbarCSS)
	})
	mux.HandleFunc("GET /library.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		tokens := strings.Replace(tokensCSS, ":root {", ".legacy-content {", 1)
		legacy := strings.ReplaceAll(css, `@import url("./tokens.css");`, "")
		legacy = strings.ReplaceAll(legacy, `@import url("/bootstrap.css") layer(framework);`, "")
		_, _ = io.WriteString(w, tokens+"\n.legacy-content { --content-gutter: clamp(1rem, 2vw, 2rem); }\nhtml[data-theme=dark] .legacy-content { color-scheme: dark; }\n@media (prefers-color-scheme: dark) { html[data-theme=auto] .legacy-content { color-scheme: dark; } }\n@scope (.legacy-content) {\n"+legacy+"\n.options-panel :is(.language-option, .grouping-option, .theme-toggle) .field { display: contents; }\n.options-panel :is(.language-option, .grouping-option, .theme-toggle) :is(.hint, .field-error):empty { display: none; }\n}")
	})
	if mode != authkit.ModeNone {
		authUI := map[string]http.Handler{
			"en": authkit.UIHandler(authkit.UIConfig{ApplicationName: "CookIndex", ReturnURL: homeURL, ReturnLabel: "Back to recipes"}),
			"de": authkit.UIHandler(authkit.UIConfig{ApplicationName: "CookIndex", ReturnURL: homeURL, ReturnLabel: "Zur Rezeptsammlung"}),
		}
		mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
			request := r.Clone(r.Context())
			lang := language(r)
			request.Header.Set("Accept-Language", lang)
			w.Header().Add("Vary", "Cookie")
			authUI[lang].ServeHTTP(w, request)
		})
		mux.Handle("/auth/", provider.Handler())
	}
	a.registerPWA(mux)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("GET /{$}", a.browse)
	mux.HandleFunc("GET /cookbooks", a.cookbooks)
	mux.HandleFunc("POST /cookbooks", a.changeCookbooks)
	mux.HandleFunc("POST /settings/material", saveMaterial)
	mux.HandleFunc("GET /settings", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if grouping := query.Get("grouping"); (grouping == "on" || grouping == "off") && query.Get("return") != "" {
			// A saved preference must not be overridden by an old explicit
			// grouping parameter when returning to the collection.
			query.Set("return", clearReturnGrouping(query.Get("return")))
			r.URL.RawQuery = query.Encode()
		}
		if applyPreferences(w, r) {
			return
		}
		p := page{AuthEnabled: a.authEnabled, Grouped: preference(r, "grouping", "on") == "on", ReturnURL: settingsReturnURL(r.URL.Query().Get("return"))}
		settings(w, r, &p)
		renderSettings(w, p)
	})
	mux.HandleFunc("GET /import/archive", func(w http.ResponseWriter, r *http.Request) {
		p := page{AuthEnabled: a.authEnabled}
		settings(w, r, &p)
		renderSharedPage(w, p, "Import archive", "archive-upload-content")
	})
	mux.HandleFunc("GET /settings.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = io.WriteString(w, settingsJS)
	})
	mux.HandleFunc("GET /settings/account", a.account)
	mux.HandleFunc("GET /account.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = io.WriteString(w, accountJS)
	})
	mux.HandleFunc("GET /cookbooks.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = io.WriteString(w, cookbookInteractionsJS)
	})
	mux.HandleFunc("GET /about", func(w http.ResponseWriter, r *http.Request) {
		if applyPreferences(w, r) {
			return
		}
		p := page{About: &buildInfo{Version: buildVersion, Number: buildNumber, Time: buildTime}}
		settings(w, r, &p)
		renderAbout(w, p)
	})
	mux.HandleFunc("GET /recipes/new", a.newRecipe)
	mux.HandleFunc("GET /recipes/{key}", a.browse)
	mux.HandleFunc("GET /recipes/{key}/edit", a.editRecipe)
	mux.HandleFunc("POST /recipes/{key}/edit", a.editRecipe)
	mux.HandleFunc("GET /recipes/{key}/delete", a.deleteRecipe)
	mux.HandleFunc("POST /recipes/{key}/delete", a.deleteRecipe)
	mux.HandleFunc("GET /recipes/{key}/export", a.exportRecipe)
	mux.HandleFunc("GET /export", a.exportCollection)
	mux.HandleFunc("GET /editor.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, editorJS)
	})
	mux.HandleFunc("GET /cook/{key}", a.browse)
	mux.HandleFunc("GET /photos/{key}/{position}", a.photo)
	mux.HandleFunc("POST /import", a.upload)
	mux.HandleFunc("GET /import/review", a.reviewArchive)
	mux.HandleFunc("POST /import/review", a.confirmArchive)
	mux.HandleFunc("GET /import/status", a.importStatus)
	mux.HandleFunc("GET /import/link", a.linkImport)
	mux.HandleFunc("GET /import/link/photo/{id}", a.draftPhoto)
	mux.HandleFunc("POST /import/link", a.linkExtract)
	mux.HandleFunc("POST /import/link/save", a.linkSave)
	mux.HandleFunc("GET /timer.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, timerJS)
	})
	mux.HandleFunc("GET /menu.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, menuJS)
	})
	mux.HandleFunc("GET /browse.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, browseJS)
	})
	mux.HandleFunc("GET /cook.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, cookJS)
	})
	mux.HandleFunc("GET /tokens.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, tokensCSS)
	})
	mux.HandleFunc("GET /epilogue.woff2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "font/woff2")
		w.Write(epilogue)
	})
	mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, css)
	})
	protection := http.NewCrossOriginProtection()
	var handler http.Handler = mux
	if mode != authkit.ModeNone {
		gate := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" || r.URL.Path == faviconPath || r.URL.Path == touchIconPath ||
				r.URL.Path == "/app-192.png" || r.URL.Path == "/app-512.png" ||
				r.URL.Path == "/auth" || strings.HasPrefix(r.URL.Path, "/auth/") {
				mux.ServeHTTP(w, r)
				return
			}
			provider.Require(mux).ServeHTTP(w, r)
		})
		handler = gate
	}
	server := http.Server{Addr: *addr, Handler: protection.Handler(handler), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	importDone := make(chan struct{})
	go func() {
		defer close(importDone)
		if *importDir != "" {
			a.watchImportFolder(ctx, *importDir)
		}
	}()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("Shut down HTTP server: %v", err)
			_ = server.Close()
		}
	}()
	log.Printf("Listening on http://%s", *addr)
	serveErr := server.ListenAndServe()
	stop()
	<-shutdownDone
	<-importDone
	if !errors.Is(serveErr, http.ErrServerClosed) {
		log.Print(serveErr)
		_ = db.Close()
		os.Exit(1)
	}
}

func splitList(value string) []string {
	var values []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			values = append(values, part)
		}
	}
	return values
}

func (a app) browse(w http.ResponseWriter, r *http.Request) {
	if applyPreferences(w, r) {
		return
	}
	q := r.URL.Query()
	p := page{Query: q.Get("q"), Category: q.Get("category"), Filter: q.Get("filter"), Imported: q.Get("imported"), Cooking: strings.HasPrefix(r.URL.Path, "/cook/"), AuthEnabled: a.authEnabled}
	// Old collection/origin bookmarks now open the unified recipe library.
	p.CookbookID = q.Get("cookbook")
	settings(w, r, &p)
	p.Offline = q.Get("offline-copy") == "1" && r.PathValue("key") != ""
	if a.folderImport != nil {
		status := a.folderImportStatus()
		if status.Active {
			w.Header().Set("Cache-Control", "no-store")
			if p.Offline {
				http.Error(w, translate(p.Lang, "Importing recipes…"), http.StatusServiceUnavailable)
				return
			}
			p.FolderImport = &status
			renderLibrary(w, p)
			return
		}
		if !p.Offline {
			p.FolderImport = &status
		}
	}
	p.Adapt, p.UnitChoice = recipeAdaptation(q, p.Lang, r.Header.Get("Accept-Language"))
	load := a.load
	if p.Offline {
		load = a.loadOfflineRecipe
	}
	if err := load(r.Context(), &p, r.PathValue("key")); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		log.Print(err)
		http.Error(w, translate(p.Lang, "Could not read the recipe collection"), http.StatusInternalServerError)
		return
	}
	if r.PathValue("key") != "" && p.Selected == nil {
		http.Error(w, translate(p.Lang, "Recipe not found"), http.StatusNotFound)
		return
	}
	if p.Selected != nil && p.Selected.Origin == "link" && p.UnitChoice == "" {
		p.Adapt.Units = ""
	}
	if p.Cooking && p.Selected != nil {
		renderSharedPage(w, p, p.Selected.Title, "cooking-content")
		return
	}
	renderLibrary(w, p)
}

func (a app) loadOfflineRecipe(ctx context.Context, p *page, key string) error {
	var data []byte
	selected := entry{Key: key}
	err := a.db.QueryRowContext(ctx, "SELECT data, origin FROM recipes WHERE key = ?", key).Scan(&data, &selected.Origin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &selected.recipe); err != nil {
		return err
	}
	p.Selected = &selected
	return nil
}

func (a app) load(ctx context.Context, p *page, key string) error {
	var err error
	p.Collections, err = a.collections(ctx)
	if err != nil {
		return err
	}
	if p.CollectionID > 0 {
		var found bool
		for _, c := range p.Collections {
			found = found || c.ID == p.CollectionID
		}
		if !found {
			return sql.ErrNoRows
		}
	}
	var membership map[string]int64
	if p.CookbookID != "" {
		book, members, err := a.readCookbook(ctx, p.CookbookID)
		if err != nil {
			return err
		}
		p.Cookbook, membership = &book, members
	}
	rows, err := a.db.QueryContext(ctx, "SELECT key, data, photos, origin, collection FROM recipes")
	if err != nil {
		return err
	}
	defer rows.Close()
	categories := make(map[string]bool)
	terms := strings.Fields(strings.ToLower(p.Query))
	for rows.Next() {
		var e entry
		var data []byte
		var collectionID int64
		if err := rows.Scan(&e.Key, &data, &e.Photos, &e.Origin, &collectionID); err != nil {
			return err
		}
		if err := json.Unmarshal(data, &e.recipe); err != nil {
			return err
		}
		if e.Key == key {
			p.Selected = &e
		}
		if p.Cookbook != nil {
			if _, ok := membership[e.Key]; !ok {
				continue
			}
		}
		if p.Origin != "" && e.Origin != p.Origin {
			continue
		}
		matchesCategory := p.Category == ""
		uncategorized := true
		for _, category := range e.Categories {
			if strings.TrimSpace(category) == "" {
				continue
			}
			uncategorized = false
			categories[category] = true
			matchesCategory = matchesCategory || p.Category == category
		}
		if p.CollectionID > 0 && p.CollectionID != collectionID {
			continue
		}
		if !matchesCategory || (p.Filter == "uncategorized" && !uncategorized) || (p.Filter == "favorites" && !e.Favorite) || (p.Filter == "want" && !e.WantToCook) {
			continue
		}
		searchable := strings.ToLower(strings.Join([]string{e.Title, e.Text, e.Ingredients, e.Instructions, e.Notes, e.Nutrition, strings.Join(e.Categories, " ")}, "\n"))
		matches := true
		for _, term := range terms {
			if !strings.Contains(searchable, term) {
				matches = false
				break
			}
		}
		if matches {
			p.Entries = append(p.Entries, e)
		}
	}
	for category := range categories {
		p.Categories = append(p.Categories, category)
	}
	sort.Strings(p.Categories)
	sort.Slice(p.Entries, func(i, j int) bool {
		if p.Filter == "recent" && p.Entries[i].Date != p.Entries[j].Date {
			return p.Entries[i].Date > p.Entries[j].Date
		}
		left, right := strings.ToLower(p.Entries[i].Title), strings.ToLower(p.Entries[j].Title)
		if left == right {
			return p.Entries[i].Key < p.Entries[j].Key
		}
		return left < right
	})
	if p.Cookbook != nil {
		p.CanGroup = true
		sections := map[int64]int{0: 0}
		p.Groups = []categoryGroup{{Name: translate(p.Lang, "Unsectioned")}}
		for _, section := range p.Cookbook.Sections {
			sections[section.ID] = len(p.Groups)
			p.Groups = append(p.Groups, categoryGroup{Name: section.Name})
		}
		for _, e := range p.Entries {
			index := sections[membership[e.Key]]
			p.Groups[index].Recipes = append(p.Groups[index].Recipes, e)
		}
	} else if p.Grouped && len(p.Entries) > 1 && p.Category == "" && p.Filter != "recent" && p.Filter != "uncategorized" {
		p.Groups = groupRecipes(p.Entries, p.Categories, translate(p.Lang, "Uncategorized"))
		for _, group := range p.Groups {
			if len(group.Recipes) < len(p.Entries) {
				p.CanGroup = len(p.Groups) > 1
				break
			}
		}
	}
	return rows.Err()
}

func (a app) photo(w http.ResponseWriter, r *http.Request) {
	var data []byte
	err := a.db.QueryRowContext(r.Context(), "SELECT data FROM photos WHERE recipe = ? AND position = ?", r.PathValue("key"), r.PathValue("position")).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Print(err)
		http.Error(w, translate(language(r), "Could not read the photo"), http.StatusInternalServerError)
		return
	}
	kind := http.DetectContentType(data)
	if !strings.HasPrefix(kind, "image/") {
		if len(data) >= 12 && string(data[4:8]) == "ftyp" && strings.Contains(" heic heix mif1 msf1 ", " "+string(data[8:12])+" ") {
			kind = "image/heic"
			// Preserve the imported bytes while serving a browser-compatible preview.
			if image, err := heic.Decode(bytes.NewReader(data), heic.Options{AutoRotate: true, FrameSizeLimit: 20_000_000}); err == nil {
				var encoded bytes.Buffer
				if jpeg.Encode(&encoded, image, &jpeg.Options{Quality: 88}) == nil {
					kind, data = "image/jpeg", encoded.Bytes()
				}
			}
		} else {
			http.NotFound(w, r)
			return
		}
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(data)
}

func (a app) uploadError(w http.ResponseWriter, r *http.Request, message string) {
	p := page{Error: message, AuthEnabled: a.authEnabled}
	settings(w, r, &p)
	p.Error = translate(p.Lang, message)
	if err := a.load(r.Context(), &p, ""); err != nil {
		log.Print(err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	renderLibrary(w, p)
}
