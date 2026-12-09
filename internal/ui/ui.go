// Package ui renders a reusable server-side app shell and controls.
package ui

import (
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"regexp"
)

//go:embed templates/*.html assets/*
var files embed.FS

var pages = template.Must(template.ParseFS(files, "templates/*.html"))
var assets, _ = fs.Sub(files, "assets")

// Assets serves the files the shell expects under /ui/ after stripping that prefix.
func Assets() http.Handler { return http.FileServer(http.FS(assets)) }

type Link struct {
	ID                                                 string
	Badge                                              *Badge
	Key                                                string
	OverflowPriority                                   int
	NeverOverflow, Back                                bool
	Label, URL, Icon                                   string
	Class                                              string
	AriaLabel, Title, KeyShortcuts                     string
	Active, Current, Priority, OpensForm, ClearsSearch bool
	Download, HideLabel, FullNavigation                bool
}

type Badge struct {
	Count     int
	Attention bool
	Label     string
}

func (b Badge) Visible() bool { return b.Attention || b.Count > 0 }
func (b Badge) Text() string {
	if b.Attention {
		return "!"
	}
	if b.Count > 99 {
		return "99+"
	}
	return fmt.Sprint(b.Count)
}
func (b Badge) Description() string {
	if b.Label != "" {
		return b.Label
	}
	if b.Attention {
		return "Needs attention"
	}
	return fmt.Sprintf("%d unread items", b.Count)
}

type Dialog struct {
	ID, Kind, Trigger, Title, Message string
	Actions                           []DialogAction
	Form                              *Form
}
type DialogAction struct {
	Label, Value, URL, Role string
	Hidden                  map[string]string
}

func (d Dialog) Style() string {
	switch d.Kind {
	case "sheet":
		return "ui-sheet"
	case "actions":
		return "ui-action-sheet"
	default:
		return "ui-confirmation"
	}
}

type NavigationGroup struct {
	Title string
	Links []Link
}

// LinkGroup groups related destinations within a navigation menu.
type LinkGroup struct {
	Label string
	Links []Link
}

// Menu presents application actions in a toolbar popup.
type Menu struct {
	Label, Icon, Class string
	Links              []Link
}

type Command struct {
	Label, URL, Value string
}

// Button describes a native button that may be used inside an application form.
type Button struct {
	Label, Icon, Class, Type, Name, Value, KeyShortcuts string
	HideLabel, Disabled                                 bool
}

type Search struct {
	// Targets explicitly opts into fragment updates; selectors are separated by semicolons.
	Targets, CountSelector      string
	URL, Query, ClearURL, Label string
	Fields                      map[string]string
}

// Refresh opts a page into document pull-to-refresh. Empty labels use English.
// Applications can handle ui:refresh and respondWith a promise instead of reloading.
type Refresh struct {
	Label, Pull, Release, Busy, Error string
}

func (r Refresh) Text(key string) string {
	values := map[string]string{"label": r.Label, "pull": r.Pull, "release": r.Release, "busy": r.Busy, "error": r.Error}
	defaults := map[string]string{"label": "Refresh", "pull": "Pull to refresh", "release": "Release to refresh", "busy": "Refreshing…", "error": "Could not refresh. Try again."}
	if values[key] != "" {
		return values[key]
	}
	return defaults[key]
}

type Field struct {
	Name, Label, Value, Error, Hint       string
	RequiredLabel                         string
	Placeholder, Accept                   string
	KeyShortcuts                          string
	Kind, Autocomplete, InputMode         string
	Min, Max, Step                        string
	MaxLength                             int
	Required, ReadOnly, Disabled, Checked bool
	Options                               []Option
	// ChoiceStyle "checkmark" presents native radios as selectable list rows.
	ChoiceStyle string
	// HideLabel visually hides a label/legend without removing its accessible name.
	HideLabel bool
}

type Option struct {
	Value, Label       string
	Selected, Disabled bool
}

type FieldGroup struct {
	Title, Help string
	Fields      []Field
}

type Form struct {
	Title, URL, CancelURL, Submit, Error string
	ID, Description                      string
	Fields                               []Field
	Groups                               []FieldGroup
	Hidden                               map[string]string
	SubmitDisabled                       bool
	Untracked                            bool
	Method, Encoding                     string
}

// FieldView scopes IDs to a form, including repeated option controls.
type FieldView struct {
	Field
	ID string
}

func (f Form) Field(field Field) FieldView {
	return FieldView{Field: field, ID: f.ID + "-" + field.Name}
}

func (f Form) Errors() []FieldView {
	var result []FieldView
	fields := append([]Field(nil), f.Fields...)
	for _, group := range f.Groups {
		fields = append(fields, group.Fields...)
	}
	for _, field := range fields {
		if field.Error != "" {
			result = append(result, f.Field(field))
		}
	}
	return result
}

type SettingsRow struct {
	Label, Description, Value, URL, Icon string
	Toggle                               *Toggle
	Slider                               *Slider
	Select                               *Selection
}

// Selection is a native, independently saved preference.
type Selection struct {
	ID, Label, URL, Value string
	Name, Submit          string
	Fields                map[string]string
	Options               []Option
}

// AccentOptions lists the theme-aware palettes supported by the framework.
func AccentOptions() []Option {
	return []Option{
		{Value: "blue", Label: "Blue"}, {Value: "green", Label: "Green"},
		{Value: "purple", Label: "Purple"}, {Value: "orange", Label: "Orange"},
		{Value: "pink", Label: "Pink"},
	}
}

func ValidAccent(value string) bool {
	for _, option := range AccentOptions() {
		if option.Value == value {
			return true
		}
	}
	return false
}

type Slider struct {
	ID, Label, URL, Value, Min, Max, Step string
	Hint                                  string
	Stops                                 []Option
}

func (s Slider) ValueLabel() string {
	for _, stop := range s.Stops {
		if stop.Value == s.Value {
			return stop.Label
		}
	}
	return s.Value
}

type SettingsGroup struct {
	Title, Footer string
	// FallbackFooter replaces Footer when JavaScript is unavailable.
	FallbackFooter string
	Rows           []SettingsRow
}

type Row struct {
	ID                                   string
	Title, Subtitle, URL, Icon, Feedback string
	Commands                             []Command
	Current                              bool
}

// Card is a linked list item with optional imagery, metadata and tags.
type Card struct {
	URL, Title, Language, Image, Description string
	Meta, Tags                               []string
	Current, Priority                        bool
}

type Detail struct {
	Title, Subtitle, Body, Icon string
	EditURL                     string
}

type Toggle struct {
	ID, Label, URL string
	On             bool
}

type Page struct {
	ViewActions *ViewActions
	Dialogs     []Dialog
	// Language and Labels configure shell text; applications own translation.
	Language                           string
	Labels                             Labels
	Theme, LanguageChoice, RecipeTitle string
	// Section and Depth describe navigation without interpreting application URLs.
	Section string
	Depth   int
	// Content is the name of an application template registered with NewRenderer.
	Content, Toolbar                               string
	Data                                           any
	Scripts                                        []string
	Stylesheets                                    []string
	App, Title, Heading, Back, Manifest, TouchIcon string
	// TitleSubtitle is optional context shared by the expanded and compact titles.
	TitleSubtitle                         string
	Script                                string
	Background                            string
	Tabs, Destinations, Segments, Actions []Link
	DestinationGroups                     []NavigationGroup
	DestinationSelection                  *Selection
	LeadingMenus, ToolbarMenus            []Menu
	ToolbarLinks                          []Link
	Search                                *Search
	Refresh                               *Refresh
	Rows                                  []Row
	Detail                                *Detail
	Form                                  *Form
	Settings                              []SettingsGroup
	Forms                                 []Form
	Opaque                                bool
	Offline, OfflineHome                  bool
	MoreTranslucent                       bool
	HideTabLabels                         bool
	Compact                               bool
	Accent                                string
	Empty, Notice                         string
	SegmentLabel                          string
	EmptyLink                             *Link
	NoticeCommand                         *Command
	Main, OpenForm                        bool
	// Narrow constrains title/content; the shared header rail is independent.
	Narrow bool
	// CompactTitle starts with a centered toolbar title instead of a large title.
	CompactTitle bool
}

type Labels struct {
	Skip, Destinations, Back, More, Search, ClearSearch, Navigation, Section string
}

func (p Page) Text(key string) string {
	values := map[string]string{
		"skip": p.Labels.Skip, "destinations": p.Labels.Destinations,
		"back": p.Labels.Back, "more": p.Labels.More, "search": p.Labels.Search,
		"clear": p.Labels.ClearSearch, "navigation": p.Labels.Navigation, "section": p.Labels.Section,
	}
	defaults := map[string]string{"skip": "Skip to content", "destinations": "Destinations", "back": "Back", "more": "More", "search": "Search", "clear": "Clear search", "navigation": "Main navigation", "section": "Back to section"}
	if values[key] != "" {
		return values[key]
	}
	return defaults[key]
}

// Renderer composes application templates with the shared shell and components.
// Construct once at startup. Templates receive Page; application data is in .Data.
type Renderer struct{ templates *template.Template }

func NewRenderer(application *template.Template) (*Renderer, error) {
	return NewRendererWithFuncs(application, nil)
}

// NewRendererWithFuncs makes application template functions available during rendering.
func NewRendererWithFuncs(application *template.Template, funcs template.FuncMap) (*Renderer, error) {
	t, err := pages.Clone()
	if err != nil {
		return nil, err
	}
	t.Funcs(funcs)
	if application != nil {
		for _, part := range application.Templates() {
			if part.Tree == nil {
				continue
			}
			if t.Lookup(part.Name()) != nil {
				return nil, fmt.Errorf("ui: reserved template %q", part.Name())
			}
			if _, err := t.AddParseTree(part.Name(), part.Tree); err != nil {
				return nil, err
			}
		}
	}
	// New consumers get an empty application slot, not the legacy Page layout.
	if _, err := t.Parse(`{{define "content"}}{{end}}`); err != nil {
		return nil, err
	}
	// Go templates require literal template names. Resolve the application slot
	// through a renderer-local helper while preserving html/template escaping.
	return &Renderer{templates: t}, nil
}

// RenderTemplate renders an individual control or application fragment without a shell.
func (r *Renderer) RenderTemplate(w io.Writer, name string, data any) error {
	t, err := r.templates.Clone()
	if err != nil {
		return err
	}
	return t.ExecuteTemplate(w, name, data)
}

func (r *Renderer) Render(w http.ResponseWriter, p Page) error {
	p = p.withViewActions()
	t, err := r.templates.Clone()
	if err != nil {
		return err
	}
	if p.Content != "" {
		if t.Lookup(p.Content) == nil {
			return fmt.Errorf("ui: unknown content template %q", p.Content)
		}
		if !regexp.MustCompile(`^[A-Za-z0-9_./-]+$`).MatchString(p.Content) {
			return fmt.Errorf("ui: invalid template name")
		}
		if _, err := t.Parse(`{{define "content"}}{{template "` + p.Content + `" .}}{{end}}`); err != nil {
			return err
		}
	}
	if p.Toolbar != "" {
		if t.Lookup(p.Toolbar) == nil {
			return fmt.Errorf("ui: unknown toolbar template %q", p.Toolbar)
		}
		if !regexp.MustCompile(`^[A-Za-z0-9_./-]+$`).MatchString(p.Toolbar) {
			return fmt.Errorf("ui: invalid toolbar template name")
		}
		if _, err := t.Parse(`{{define "toolbar-extra"}}{{template "` + p.Toolbar + `" .}}{{end}}`); err != nil {
			return err
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return t.ExecuteTemplate(w, "page", p)
}

func Render(w http.ResponseWriter, p Page) error {
	return (&Renderer{templates: pages}).Render(w, p)
}
