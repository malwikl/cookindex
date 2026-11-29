package main

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type recipeSection struct {
	Heading string
	Lines   []string
	Start   int
}

var sectionHeading = regexp.MustCompile(`^#{1,6}[ \t]+(.+)$`)
var numberedStep = regexp.MustCompile(`^([1-9][0-9]?)[.)][ \t]+(.+)$`)

func recipeSections(value string) []recipeSection {
	return splitRecipeSections(value, false)
}

func ingredientSections(value string) []recipeSection {
	return splitRecipeSections(value, true)
}

func splitRecipeSections(value string, ingredients bool) []recipeSection {
	var lines []string
	var blockStart []bool
	newBlock := true
	for _, line := range strings.Split(strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if ingredients {
			line = strings.TrimSpace(strings.Trim(line, "\u2063\u200b"))
		}
		if line == "" {
			newBlock = true
			continue
		}
		lines = append(lines, line)
		blockStart = append(blockStart, newBlock)
		newBlock = false
	}
	var inferred map[int]string
	if ingredients {
		inferred = ingredientHeadings(lines, blockStart)
	}
	var sections []recipeSection
	section := recipeSection{Start: 1}
	seen := make(map[string]bool)
	for i, line := range lines {
		var heading string
		if marked := sectionHeading.FindStringSubmatch(line); marked != nil {
			heading = marked[1]
		} else if ingredients {
			heading = inferred[i]
			if seen[headingKey(heading)] {
				heading = ""
			}
		}
		if heading == "" {
			section.Lines = append(section.Lines, line)
			continue
		}
		if section.Heading != "" || len(section.Lines) > 0 {
			sections = append(sections, section)
		}
		seen[headingKey(heading)] = true
		section = recipeSection{Heading: heading, Start: section.Start + len(section.Lines)}
	}
	if section.Heading != "" || len(section.Lines) > 0 {
		sections = append(sections, section)
	}
	return sections
}

func headingKey(line string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimRight(line, ":")))
}

func ingredientHeadings(lines []string, blockStart []bool) map[int]string {
	headings := make(map[int]string)
	styles := make(map[int]string)
	counts := make(map[string]int)
	anchored := make(map[string]bool)
	paragraphHeading := false
	measured := make([]bool, len(lines))
	for i, line := range lines {
		measured[i] = startsWithAmount(line)
	}
	for i, line := range lines {
		if i+1 == len(lines) || measured[i] || sectionHeading.MatchString(line) {
			continue
		}
		if heading := markedIngredientHeading(line); heading != "" {
			headings[i] = heading
			continue
		}
		style := plainHeadingStyle(line)
		if style == "" {
			continue
		}
		nextMeasured := measured[i+1] ||
			(i+2 < len(lines) && strings.Contains(lines[i+1], " + ") && measured[i+2])
		if !nextMeasured {
			continue
		}
		if blockStart[i] && i > 0 {
			headings[i] = line
			paragraphHeading = true
		}
		styles[i] = style
		counts[style]++
		firstRune, _ := utf8.DecodeRuneInString(lines[0])
		anchored[style] = anchored[style] || blockStart[i] || (i == 1 && unicode.IsSymbol(firstRune))
	}
	for i, style := range styles {
		// Prefer headings at a paragraph boundary. Inside a continuous list,
		// infer a heading only when the recipe repeats the same presentation.
		minimum := 2
		if style == "single" {
			minimum = 3
		}
		if (i == 0 && paragraphHeading) || (anchored[style] && counts[style] >= minimum) {
			headings[i] = lines[i]
		}
	}
	return headings
}

func startsWithAmount(line string) bool {
	line = strings.Join(strings.Fields(line), " ")
	if ingredientAmount.MatchString(line) {
		return true
	}
	first, _ := utf8.DecodeRuneInString(strings.TrimLeftFunc(line, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsSymbol(r) || unicode.IsPunct(r) || r == '\ufe0f'
	}))
	return unicode.IsNumber(first)
}

func markedIngredientHeading(line string) string {
	if strings.HasPrefix(line, "🔖") {
		return strings.TrimSpace(strings.TrimPrefix(line, "🔖"))
	}
	for _, pair := range [][2]string{{"|", "|"}, {"**", "**"}, {"__", "__"}, {"[", "]"}, {"(", ")"}} {
		inside, prefix := strings.CutPrefix(line, pair[0])
		if !prefix {
			continue
		}
		inside, suffix := strings.CutSuffix(inside, pair[1])
		inside = strings.TrimSpace(inside)
		if suffix && plainHeadingStyle(inside) != "" {
			return inside
		}
	}
	if len([]rune(line)) <= 70 && strings.HasSuffix(line, ":") {
		return line
	}
	if plainHeadingStyle(line) != "" && strings.ToUpper(line) == line && strings.ToLower(line) != line {
		return line
	}
	return ""
}

func plainHeadingStyle(line string) string {
	if before, _, ok := strings.Cut(line, " ("); ok && strings.HasSuffix(line, ")") {
		line = before
	}
	line = strings.TrimLeftFunc(line, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsSymbol(r) || r == '\ufe0f'
	})
	words := strings.Fields(line)
	if len(words) == 0 || len(words) > 6 || len([]rune(line)) > 55 {
		return ""
	}
	first, _ := utf8.DecodeRuneInString(words[0])
	last, _ := utf8.DecodeRuneInString(words[len(words)-1])
	if !unicode.IsUpper(first) || !unicode.IsUpper(last) {
		return ""
	}
	for _, r := range line {
		if !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsSpace(r) && r != '-' {
			return ""
		}
	}
	if len(words) == 1 {
		return "single"
	}
	for _, word := range words {
		first, _ := utf8.DecodeRuneInString(word)
		if !unicode.IsUpper(first) {
			return "prefix:" + strings.ToLower(words[0])
		}
	}
	return "title"
}

type instruction struct {
	Text   string
	Number int
}

func formatStep(line string) instruction {
	if match := numberedStep.FindStringSubmatch(line); match != nil {
		number, _ := strconv.Atoi(match[1])
		return instruction{Text: match[2], Number: number}
	}
	return instruction{Text: line}
}

type categoryGroup struct {
	Name    string
	Recipes []entry
}

func groupRecipes(entries []entry, categories []string, uncategorized string) []categoryGroup {
	byCategory := make(map[string][]entry)
	for _, recipe := range entries {
		seen := make(map[string]bool)
		for _, category := range recipe.Categories {
			if strings.TrimSpace(category) != "" && !seen[category] {
				byCategory[category] = append(byCategory[category], recipe)
				seen[category] = true
			}
		}
		if len(seen) == 0 {
			byCategory[""] = append(byCategory[""], recipe)
		}
	}
	var groups []categoryGroup
	for _, category := range categories {
		if recipes := byCategory[category]; len(recipes) > 0 {
			groups = append(groups, categoryGroup{Name: category, Recipes: recipes})
		}
	}
	if recipes := byCategory[""]; len(recipes) > 0 {
		groups = append(groups, categoryGroup{Name: uncategorized, Recipes: recipes})
	}
	return groups
}
