package app

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestInstagramReelExtraction(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is needed to parse Reel metadata")
	}
	t.Setenv("RECIPE_SCRAPERS_PYTHON", python)
	markup, err := os.ReadFile("testdata/instagram-reel.html")
	if err != nil {
		t.Fatal(err)
	}
	const link = "https://www.instagram.com/reel/example/"
	const caption = "Lemon & Dill Yogurt\n\nWhat you’ll need:\n½ cup yogurt\n1 tsp dill\n\nFrom bowl to table:\nStir together and serve."
	got, image, message := scrapeRecipe(t.Context(), markup, link, "")
	if message != "" || got.Link != link || got.Title != "Lemon & Dill Yogurt" ||
		got.Text != caption || got.Ingredients != "½ cup yogurt\n1 tsp dill" ||
		got.Instructions != "Stir together and serve." || image != "https://example.com/reel-cover.jpg" {
		t.Fatalf("Reel extraction returned %+v, image %q, message %q", got, image, message)
	}

	markup = []byte(`<meta property="og:description" content="24 likes - example on March 29, 2026: &quot;Shakshuka&#10;Zutaten Für 2 Personen 🛒&#10;• 1 große Zwiebel&#10;Gewürze:&#10;• 1 TL Kreuzkümmel&#10;Zum Garnieren:&#10;• Frische Petersilie&quot;.">`)
	got, _, message = scrapeRecipe(t.Context(), markup, link, "")
	if message != "" || got.Title != "Shakshuka" || got.Instructions != "" {
		t.Fatalf("German Reel extraction returned %+v, message %q", got, message)
	}
	groups := ingredientSections(got.Ingredients)
	if len(groups) != 3 ||
		groups[0].Heading != "" || strings.Join(groups[0].Lines, "\n") != "1 große Zwiebel" ||
		groups[1].Heading != "Gewürze:" || strings.Join(groups[1].Lines, "\n") != "1 TL Kreuzkümmel" ||
		groups[2].Heading != "Zum Garnieren:" || strings.Join(groups[2].Lines, "\n") != "Frische Petersilie" {
		t.Fatalf("existing ingredient parser returned %+v", groups)
	}

	_, _, message = scrapeRecipe(t.Context(), []byte("<title>Log in to Instagram</title>"), link, "")
	if message != missingRecipeMessage {
		t.Fatalf("page without caption metadata returned %q", message)
	}
}

func TestPublicInstagramReelExtraction(t *testing.T) {
	link := os.Getenv("MYRECIPES_INSTAGRAM_REEL_URL")
	if link == "" {
		t.Skip("set MYRECIPES_INSTAGRAM_REEL_URL to a public Reel with a caption")
	}
	markup, finalLink, charset, err := fetchRecipeHTML(t.Context(), link, recipeClient)
	if err != nil {
		t.Fatalf("could not fetch public Reel HTML: %v", err)
	}
	got, image, message := scrapeRecipe(t.Context(), markup, finalLink, charset)
	if message != "" || got.Text == "" {
		t.Fatalf("public Reel extraction did not return a caption (message %q)", message)
	}
	t.Logf("Title: %s\nCaption: %s\nIngredients: %q\nInstructions: %q\nCover image found: %t",
		got.Title, got.Text, got.Ingredients, got.Instructions, image != "")
}
