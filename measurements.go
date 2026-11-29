package main

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

type adaptation struct {
	Scale float64
	Units string
	Lang  string
}

type measure struct {
	family, system string
	base           float64
}

var units = map[string]measure{
	"mg": {"mass", "metric", .001}, "g": {"mass", "metric", 1}, "gr": {"mass", "metric", 1},
	"gramm": {"mass", "metric", 1}, "gram": {"mass", "metric", 1}, "grams": {"mass", "metric", 1},
	"kg": {"mass", "metric", 1000}, "oz": {"mass", "us", 28.349523125},
	"lb": {"mass", "us", 453.59237}, "lbs": {"mass", "us", 453.59237},
	"ml": {"volume", "metric", 1}, "cl": {"volume", "metric", 10},
	"dl": {"volume", "metric", 100}, "l": {"volume", "metric", 1000},
	"tl": {"volume", "metric", 5}, "el": {"volume", "metric", 15},
	"tsp": {"volume", "us", 4.92892159375}, "teaspoon": {"volume", "us", 4.92892159375}, "teaspoons": {"volume", "us", 4.92892159375},
	"tbsp": {"volume", "us", 14.78676478125}, "tablespoon": {"volume", "us", 14.78676478125}, "tablespoons": {"volume", "us", 14.78676478125},
	"fl oz": {"volume", "us", 29.5735295625},
	"cup":   {"volume", "us", 236.5882365}, "cups": {"volume", "us", 236.5882365},
	"pint": {"volume", "us", 473.176473}, "pints": {"volume", "us", 473.176473},
	"qt": {"volume", "us", 946.352946}, "quart": {"volume", "us", 946.352946}, "quarts": {"volume", "us", 946.352946},
	"gal": {"volume", "us", 3785.411784}, "gallon": {"volume", "us", 3785.411784}, "gallons": {"volume", "us", 3785.411784},
}

const quantity = `(?:[0-9]+(?:[.,/][0-9]+)?(?:[ \t]+[0-9]+/[0-9]+|[½⅓⅔¼¾⅛⅜⅝⅞])?|[½⅓⅔¼¾⅛⅜⅝⅞])`

var ingredientAmount = regexp.MustCompile(`(?i)^((?:[\p{So}•*]\x{FE0F}?[ \t]*|-[ \t]+)*)((?:ca\.|about|approx\.)[ \t]+)?(` + quantity + `)(?:([ \t]*(?:[-–−]|bis|to)[ \t]*)(` + quantity + `))?(?:[ \t]*(fl[ \t]+oz|tablespoons?|teaspoons?|gallons?|quarts?|pints?|cups?|tbsp\.?|tsp\.?|lbs?|kg|mg|ml|cl|dl|gr|gal|qt|oz|gramm|grams?|tl\.?|el\.?|g|l))?([ \t]+|$)`)

var fractions = map[rune]float64{'½': .5, '⅓': 1.0 / 3, '⅔': 2.0 / 3, '¼': .25, '¾': .75, '⅛': .125, '⅜': .375, '⅝': .625, '⅞': .875}

func parseQuantity(text string) (float64, bool) {
	if last := []rune(text); len(last) > 0 && fractions[last[len(last)-1]] > 0 {
		value := fractions[last[len(last)-1]]
		if len(last) == 1 {
			return value, true
		}
		whole, err := strconv.ParseFloat(string(last[:len(last)-1]), 64)
		return whole + value, err == nil
	}
	var total float64
	for _, part := range strings.Fields(text) {
		num, denominator, fraction := strings.Cut(part, "/")
		value, err := strconv.ParseFloat(strings.ReplaceAll(num, ",", "."), 64)
		if err != nil {
			return 0, false
		}
		if fraction {
			divisor, err := strconv.ParseFloat(denominator, 64)
			if err != nil || divisor == 0 {
				return 0, false
			}
			value /= divisor
		}
		total += value
	}
	return total, !math.IsInf(total, 0)
}

type ingredientLine struct {
	Prefix, Amount, Name string
}

func formatIngredient(line string, a adaptation) ingredientLine {
	match := ingredientAmount.FindStringSubmatch(line)
	if match == nil {
		return ingredientLine{Name: line}
	}
	end := len(match[0]) - len(match[7])
	result := ingredientLine{Prefix: match[1], Amount: line[len(match[1]):end], Name: line[end:]}
	unit := match[6]
	m := units[strings.Join(strings.Fields(strings.TrimSuffix(strings.ToLower(unit), ".")), " ")]
	convert := m.family != "" && a.Units != "" && a.Units != m.system
	if a.Scale == 1 && !convert {
		return result
	}
	first, ok := parseQuantity(match[3])
	if !ok {
		return result
	}
	var last float64
	if match[5] != "" {
		last, ok = parseQuantity(match[5])
		if !ok {
			return result
		}
	}
	factor := a.Scale
	digits := 4
	if convert {
		digits = 2
		unit, factor = convertedUnit(m, a.Units, math.Max(first, last)*a.Scale*m.base)
		factor *= a.Scale * m.base
	}
	result.Amount = match[2] + formatQuantity(first*factor, a.Lang, digits)
	if match[5] != "" {
		result.Amount += match[4] + formatQuantity(last*factor, a.Lang, digits)
	}
	if unit != "" {
		result.Amount += " " + unit
	}
	return result
}

func convertedUnit(m measure, system string, amount float64) (string, float64) {
	var unit string
	switch {
	case m.family == "mass" && system == "metric":
		unit = "g"
		if amount >= 1000 {
			unit = "kg"
		}
	case m.family == "mass":
		unit = "oz"
		if amount >= units["lb"].base {
			unit = "lb"
		}
	case system == "metric":
		unit = "ml"
		if amount >= 1000 {
			unit = "l"
		}
	default:
		unit = "tsp"
		switch {
		case amount >= units["cup"].base:
			unit = "cup"
		case amount >= units["fl oz"].base:
			unit = "fl oz"
		case amount >= units["tbsp"].base:
			unit = "tbsp"
		}
	}
	return unit, 1 / units[unit].base
}

func formatQuantity(value float64, lang string, digits int) string {
	if value > 0 && value < .01 {
		digits = 4
	}
	number := strings.TrimRight(strings.TrimRight(strconv.FormatFloat(value, 'f', digits, 64), "0"), ".")
	if lang == "de" {
		number = strings.ReplaceAll(number, ".", ",")
	}
	return number
}
