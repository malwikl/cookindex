package ui

// ViewActions is the complete action configuration owned by one view.
// When supplied, it replaces (never merges with) the legacy Page toolbar
// fields. An empty value deliberately renders no view actions or search.
// Global destinations, Back, and tabs remain shell navigation.
type ViewActions struct {
	Links               []Link
	Menus, LeadingMenus []Menu
	Search              *Search
	// Template names an optional application action template receiving Page.
	Template string
}

func (p Page) withViewActions() Page {
	if p.ViewActions == nil {
		// Preserve legacy main-page-only search behavior.
		if !p.Main {
			p.Search = nil
		}
		return p
	}
	view := p.ViewActions
	p.Actions = nil
	p.ToolbarLinks = view.Links
	p.ToolbarMenus = view.Menus
	p.LeadingMenus = view.LeadingMenus
	p.Search = view.Search
	p.Toolbar = view.Template
	return p
}
