package main

import "testing"

func TestRecipeDurations(t *testing.T) {
	tests := []struct {
		text string
		want []int
	}{
		{"Auf 180°C vorheizen und 10–12 Minuten backen.", []int{600}},
		{"1 Stunde und 30 Minuten ruhen lassen, dann für 45 Sek. mixen.", []int{5400, 45}},
		{"Chill for 1½ hours; bake for 20 min.", []int{5400, 1200}},
		{"20min", []int{1200}},
		{"10 – 12 Minuten köcheln", []int{600}},
		{"Use 250 g flour and 1 small egg.", nil},
	}
	for _, test := range tests {
		got := recipeDurations(test.text)
		if len(got) != len(test.want) {
			t.Fatalf("%q: got %v, want %v", test.text, got, test.want)
		}
		for i, seconds := range test.want {
			if got[i].Seconds != seconds {
				t.Errorf("%q: got %v, want %v", test.text, got, test.want)
			}
		}
	}
}

func TestPreferredUnits(t *testing.T) {
	for header, want := range map[string]string{
		"en-US,en;q=0.9": "us", "de-DE,en-US;q=0.7": "metric",
		"de-DE;q=0.2,en-US;q=0.8": "us", "en-GB": "metric", "": "metric",
	} {
		if got := preferredUnits(header); got != want {
			t.Errorf("%q: got %s, want %s", header, got, want)
		}
	}
}

func TestInlineDurationParts(t *testing.T) {
	got := durationParts("Bake 10 minutes. Then rest 1 hour and 30 minutes, covered.")
	want := []durationPart{
		{Text: "Bake "}, {Text: "10 minutes", Seconds: 600}, {Text: ". Then rest "},
		{Text: "1 hour and 30 minutes", Seconds: 5400}, {Text: ", covered."},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("part %d: got %v, want %v", i, got[i], want[i])
		}
	}
}
