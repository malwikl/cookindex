package app

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var captionBullet = regexp.MustCompile(`^(?:[•●▪◦‣]|[-*][ \t]+)[ \t]*`)

func captionIngredient(line string) bool {
	return !numberedStep.MatchString(line) && (startsWithAmount(line) || captionBullet.MatchString(line))
}

func parseRecipeCaption(result *recipe) {
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(result.Text), "\r\n", "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	result.Title = "Instagram Reel"
	if first := lines[0]; first != "" && utf8.RuneCountInString(first) <= 120 &&
		!captionIngredient(first) && !numberedStep.MatchString(first) {
		result.Title = first
	}

	var ingredients, instructions []string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if numberedStep.MatchString(line) {
			instructions = append(instructions, line)
			continue
		}
		if len(instructions) > 0 {
			if line == "" || strings.HasPrefix(line, "#") {
				break
			}
			instructions = append(instructions, line)
			continue
		}
		if captionIngredient(line) {
			ingredients = append(ingredients, captionBullet.ReplaceAllString(line, ""))
			continue
		}
		if len(ingredients) == 0 || i+1 == len(lines) {
			continue
		}
		if markedIngredientHeading(line) == "" && !sectionHeading.MatchString(line) {
			continue
		}
		if next := lines[i+1]; captionIngredient(next) {
			ingredients = append(ingredients, line)
		} else if lines[i-1] == "" && strings.HasSuffix(next, ".") {
			// A separate headed prose block after the ingredient list.
			instructions = append(instructions, next)
			i++
		}
	}
	result.Ingredients = strings.Join(ingredients, "\n")
	result.Instructions = strings.Join(instructions, "\n")
}
