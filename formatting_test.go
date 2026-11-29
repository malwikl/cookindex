package main

import (
	"reflect"
	"testing"
)

func TestIngredientSections(t *testing.T) {
	for _, tc := range []struct {
		text        string
		headings    []string
		ingredients []string
	}{
		{"# Boden:\n200 g Kekse\n# Guss:\nMilch", []string{"Boden:", "Guss:"}, []string{"200 g Kekse", "Milch"}},
		{"Für die Streusel\n150 g Mehl\nFür den Muffinteig\n250 g Mehl\n🍋Für die Glasur (optional)\n1 Zitrone", []string{"Für die Streusel", "Für den Muffinteig", "🍋Für die Glasur (optional)"}, []string{"150 g Mehl", "250 g Mehl", "1 Zitrone"}},
		{"| Kuchen |\nMehl\n🔖 Boden\nButter\nGlaze:\nSugar\n(Dressing)\nVinegar", []string{"Kuchen", "Boden", "Glaze:", "Dressing"}, []string{"Mehl", "Butter", "Sugar", "Vinegar"}},
		{"Vorteig\n100 g Mehl\nMehlkochstück\n125 g Milch\nHauptteig\nVorteig + Mehlkochstück\n10 g Salz", []string{"Vorteig", "Mehlkochstück", "Hauptteig"}, []string{"100 g Mehl", "125 g Milch", "Vorteig + Mehlkochstück", "10 g Salz"}},
		{"# Brühstück\nAltbrot\n# Hauptteig\nBrühstück\nSalz", []string{"Brühstück", "Hauptteig"}, []string{"Altbrot", "Brühstück", "Salz"}},
		{"Crispy Rice\u2063\n2 cups rice\u2063\n\u2063\nChicken\u2063\n1 chicken thigh\nSalt & pepper\n\u2063\nSalad\n1 cucumber", []string{"Crispy Rice", "Chicken", "Salad"}, []string{"2 cups rice", "1 chicken thigh", "Salt & pepper", "1 cucumber"}},
		{"# Poolish-Vorteig:\nMehl\n# Hauptteig:\nPoolish\ngesamter Vorteig\nSalz", []string{"Poolish-Vorteig:", "Hauptteig:"}, []string{"Mehl", "Poolish", "gesamter Vorteig", "Salz"}},
		{"Velvet Layer\n100 g Mehl\nSilk Layer\n50 g Butter", []string{"Velvet Layer", "Silk Layer"}, []string{"100 g Mehl", "50 g Butter"}},
		{"Salz\ngezupfte Petersilie\n250 g Butter\n#dressing #salat", nil, []string{"Salz", "gezupfte Petersilie", "250 g Butter", "#dressing #salat"}},
	} {
		var headings, items []string
		for _, group := range ingredientSections(tc.text) {
			if group.Heading != "" {
				headings = append(headings, group.Heading)
			}
			items = append(items, group.Lines...)
		}
		if !reflect.DeepEqual(headings, tc.headings) || !reflect.DeepEqual(items, tc.ingredients) {
			t.Errorf("%q: got headings %q and items %q, want %q and %q", tc.text, headings, items, tc.headings, tc.ingredients)
		}
	}
}
