package app

import (
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var releaseVersion = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(alpha|beta|rc)\.[1-9][0-9]*)?$`)

func (p page) Version() string { return buildVersion }

func (p page) ReleaseURL() string {
	const releases = "https://github.com/malwikl/cookindex/releases"
	if releaseVersion.MatchString(buildVersion) {
		return releases + "/tag/v" + strings.TrimPrefix(buildVersion, "v")
	}
	return releases
}

func (p page) OriginURL(origin string) string {
	q := p.browseParams()
	if origin == "" {
		q.Del("origin")
	} else {
		q.Set("origin", origin)
	}
	return urlWithQuery("/", q)
}

func (p page) browseParams() url.Values {
	q := make(url.Values)
	for key, value := range map[string]string{"q": p.Query, "category": p.Category, "filter": p.Filter, "origin": p.Origin, "cookbook": p.CookbookID} {
		if value != "" {
			q.Set(key, value)
		}
	}
	if p.CollectionID > 0 {
		q.Set("collection", strconv.FormatInt(p.CollectionID, 10))
	}
	if p.Grouped {
		q.Set("group", "on")
	}
	return q
}

func urlWithQuery(path string, q url.Values) string {
	if len(q) != 0 {
		return path + "?" + q.Encode()
	}
	return path
}

func (p page) ListURL() string {
	return urlWithQuery("/", p.browseParams())
}

func (p page) RecipeURL(key string) string {
	q := p.browseParams()
	if p.Selected != nil && p.Selected.Key == key {
		p.addAdaptation(q)
	}
	return urlWithQuery("/recipes/"+key, q)
}

func (p page) CookParams() url.Values {
	q := p.browseParams()
	p.addAdaptation(q)
	return q
}

func (p page) CategoryURL(category string) string {
	q := p.browseParams()
	q.Del("filter")
	if category == "" {
		q.Del("category")
	} else {
		q.Set("category", category)
	}
	return urlWithQuery("/", q)
}

func (p page) FilterURL(filter string) string {
	q := p.browseParams()
	q.Del("category")
	q.Set("filter", filter)
	return urlWithQuery("/", q)
}

func (p page) CollectionViewURL(view string) string {
	query := make(url.Values)
	if p.CollectionID > 0 {
		query.Set("collection", strconv.FormatInt(p.CollectionID, 10))
	}
	if p.Origin != "" {
		query.Set("origin", p.Origin)
	}
	if p.CookbookID != "" {
		query.Set("cookbook", p.CookbookID)
	}
	if p.Query != "" {
		query.Set("q", p.Query)
	}
	switch view {
	case "recent", "want", "favorites":
		query.Set("filter", view)
	}
	return urlWithQuery("/", query)
}

func (p page) GroupingURL() string {
	query := p.browseParams()
	query.Del("group")
	query.Set("grouping", "on")
	if p.Grouped {
		query.Set("grouping", "off")
	}
	if p.Selected == nil {
		return urlWithQuery("/", query)
	}
	p.addAdaptation(query)
	return urlWithQuery("/recipes/"+p.Selected.Key, query)
}

type batchSize struct {
	Label, Value string
	Active       bool
}

func (p page) BatchSizes() []batchSize {
	choices := []struct {
		scale float64
		label string
	}{
		{.125, "⅛×"}, {.25, "¼×"}, {.5, "½×"}, {.75, "¾×"}, {1, "1×"}, {1.25, "1¼×"},
		{1.5, "1½×"}, {2, "2×"}, {3, "3×"}, {4, "4×"}, {5, "5×"}, {6, "6×"},
		{7, "7×"}, {8, "8×"}, {9, "9×"}, {10, "10×"},
	}
	sizes := make([]batchSize, 0, len(choices)+1)
	found := false
	for _, choice := range choices {
		active := p.Adapt.Scale == choice.scale
		found = found || active
		sizes = append(sizes, batchSize{Label: choice.label, Value: strconv.FormatFloat(choice.scale, 'f', -1, 64), Active: active})
	}
	if !found {
		value := strconv.FormatFloat(p.Adapt.Scale, 'f', -1, 64)
		sizes = append(sizes, batchSize{Label: value + "×", Value: value, Active: true})
	}
	return sizes
}

func (p page) addAdaptation(q url.Values) {
	if p.Adapt.Scale != 1 {
		q.Set("scale", strconv.FormatFloat(p.Adapt.Scale, 'f', -1, 64))
	}
	if p.UnitChoice != "" {
		q.Set("units", p.UnitChoice)
	}
}

func recipeAdaptation(q url.Values, lang, locale string) (adaptation, string) {
	a := adaptation{Scale: 1, Lang: lang, Units: preferredUnits(locale)}
	choice := q.Get("units")
	if choice != "metric" && choice != "us" {
		choice = q.Get("current_units")
	}
	scale, err := strconv.ParseFloat(q.Get("scale"), 64)
	if err == nil && !math.IsNaN(scale) && scale >= .125 && scale <= 10 {
		a.Scale = scale
	}
	if choice == "metric" || choice == "us" {
		a.Units = choice
	} else {
		choice = ""
	}
	return a, choice
}

func preferredUnits(header string) string {
	best := 0.0
	system := "metric"
	for _, item := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(item), ";")
		if tag == "" || tag == "*" {
			continue
		}
		quality := 1.0
		if key, value, ok := strings.Cut(strings.TrimSpace(params), "="); ok && strings.TrimSpace(key) == "q" {
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || parsed > 1 {
				continue
			}
			quality = parsed
		}
		if !(quality > best) {
			continue
		}
		best = quality
		system = "metric"
		for _, part := range strings.Split(strings.TrimSpace(tag), "-")[1:] {
			if strings.EqualFold(part, "US") {
				system = "us"
				break
			}
		}
	}
	return system
}

type recipeCard struct {
	Recipe                       entry
	Lang, URL, Source, SourceURL string
	Description                  string
	Categories                   []string
	Active, Lead                 bool
}

func (p page) Card(e entry) recipeCard {
	card := recipeCard{
		Recipe: e, Lang: p.Lang, URL: p.RecipeURL(e.Key), Description: cardDescription(e.Text),
		Active: p.Selected != nil && p.Selected.Key == e.Key,
	}
	source := strings.TrimSpace(e.Link)
	card.Source = sourceName(source)
	if u, err := url.Parse(source); err == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") {
		card.SourceURL = source
	}
	seen := make(map[string]bool)
	for _, category := range e.Categories {
		category = strings.TrimSpace(category)
		key := strings.ToLower(category)
		if category == "" || seen[key] {
			continue
		}
		seen[key] = true
		card.Categories = append(card.Categories, category)
		if len(card.Categories) == 3 {
			break
		}
	}
	if p.Selected == nil && len(p.Entries) > 0 {
		first := p.Entries[0]
		if p.CanGroup {
			for _, group := range p.Groups {
				if len(group.Recipes) > 0 {
					first = group.Recipes[0]
					break
				}
			}
		}
		card.Lead = e.Key == first.Key
	}
	return card
}

func sourceName(link string) string {
	parsed, err := url.Parse(link)
	if err == nil && parsed.Hostname() != "" {
		return strings.TrimPrefix(parsed.Hostname(), "www.")
	}
	return link
}

func cardDescription(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	const limit = 94
	characters := []rune(value)
	if len(characters) <= limit {
		return value
	}
	excerpt := string(characters[:limit])
	if lastSpace := strings.LastIndex(excerpt, " "); lastSpace > 0 {
		excerpt = excerpt[:lastSpace]
	}
	return excerpt + "…"
}
