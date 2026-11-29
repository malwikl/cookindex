package main

import "testing"

func TestIngredientAdaptation(t *testing.T) {
	cases := []struct {
		line, units, lang string
		scale             float64
		amount, rest      string
	}{
		{"200 g Lotuskekse", "", "de", 1, "200 g", " Lotuskekse"},
		{"200 g Lotuskekse", "us", "de", 2, "14,11 oz", " Lotuskekse"},
		{"1½ cups flour", "metric", "en", 1, "354.88 ml", " flour"},
		{"1 1/2 cups flour", "metric", "en", 1, "354.88 ml", " flour"},
		{"2–3 EL Öl", "us", "de", 1, "1,01–1,52 fl oz", " Öl"},
		{"🥗 3 Eier", "metric", "de", .5, "1,5", " Eier"},
		{"1 lb apples", "metric", "en", 1, "453.59 g", " apples"},
		{"1 TL Zimt", "", "de", .125, "0,125 TL", " Zimt"},
		{"1 Ei", "", "en", .125, "0.125", " Ei"},
		{"½ Tasse Wasser", "", "de", 2, "1", " Tasse Wasser"},
		{"20 Gramm Salz", "us", "en", 1, "0.71 oz", " Salz"},
		{"Salz nach Geschmack", "us", "de", 2, "", "Salz nach Geschmack"},
	}
	for _, c := range cases {
		t.Run(c.line, func(t *testing.T) {
			got := formatIngredient(c.line, adaptation{Scale: c.scale, Units: c.units, Lang: c.lang})
			if got.Amount != c.amount || got.Name != c.rest {
				t.Fatalf("got amount %q and rest %q, want %q and %q", got.Amount, got.Name, c.amount, c.rest)
			}
		})
	}
}
