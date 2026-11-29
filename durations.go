package main

import (
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type recipeDuration struct {
	Label      string
	Seconds    int
	Start, End int
}

type instructionView struct {
	Lang     string
	Sections []recipeSection
}

func instructionSections(sections []recipeSection, lang string) instructionView {
	return instructionView{Lang: lang, Sections: sections}
}

var durationPattern = regexp.MustCompile(`(?i)(` + quantity + `)(?:[\p{Zs}\t]*(?:[-–—−]|bis|to)[\p{Zs}\t]*` + quantity + `)?[\p{Zs}\t]*(sekunden?|seconds?|secs?|sek|minuten?|minutes?|mins?|stunden?|hours?|hrs?|std|tage?|days?|[smhd])\b\.?`)

func recipeDurations(text string) []recipeDuration {
	var durations []recipeDuration
	lastEnd := -1
	lastUnit := 0
	for _, match := range durationPattern.FindAllStringSubmatchIndex(text, -1) {
		before, _ := utf8.DecodeLastRuneInString(text[:match[0]])
		if unicode.IsLetter(before) {
			continue
		}
		value, ok := parseQuantity(text[match[2]:match[3]])
		if !ok {
			continue
		}
		unit := strings.ToLower(text[match[4]:match[5]])
		multiplier := 1
		switch unit[0] {
		case 'm':
			multiplier = 60
		case 'h':
			multiplier = 3600
		case 'd', 't':
			multiplier = 86400
		case 's':
			if strings.HasPrefix(unit, "st") {
				multiplier = 3600
			}
		}
		seconds := math.Round(value * float64(multiplier))
		if seconds < 1 || seconds > 30*86400 {
			continue
		}
		start, end := match[0], match[1]
		if end > match[5] && len(unit) > 4 {
			end = match[5]
		}
		gap := ""
		if lastEnd >= 0 {
			gap = strings.ToLower(strings.TrimSpace(text[lastEnd:match[0]]))
		}
		if lastEnd >= 0 && multiplier < lastUnit && (gap == "" || gap == "und" || gap == "and") {
			current := &durations[len(durations)-1]
			if current.Seconds+int(seconds) <= 30*86400 {
				current.End = end
				current.Label = text[current.Start:end]
				current.Seconds += int(seconds)
			} else {
				durations = append(durations, recipeDuration{Label: text[start:end], Seconds: int(seconds), Start: start, End: end})
			}
		} else {
			durations = append(durations, recipeDuration{Label: text[start:end], Seconds: int(seconds), Start: start, End: end})
		}
		lastEnd, lastUnit = end, multiplier
	}
	return durations
}

type durationPart struct {
	Text    string
	Seconds int
}

func durationParts(text string) []durationPart {
	var parts []durationPart
	offset := 0
	for _, duration := range recipeDurations(text) {
		if duration.Start > offset {
			parts = append(parts, durationPart{Text: text[offset:duration.Start]})
		}
		parts = append(parts, durationPart{Text: duration.Label, Seconds: duration.Seconds})
		offset = duration.End
	}
	if offset < len(text) {
		parts = append(parts, durationPart{Text: text[offset:]})
	}
	return parts
}
