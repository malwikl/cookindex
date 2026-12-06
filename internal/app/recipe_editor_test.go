package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestEditMelaRecipeAndExport(t *testing.T) {
	a := testRecipeDB(t, false)
	var original bytes.Buffer
	writer := zip.NewWriter(&original)
	member, err := writer.Create("original.melarecipe")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(member, `{"id":"original-id","title":"Sauerteig-Pizza","ingredients":"200 g Mehl","instructions":"Mischen.","images":["eQ==","eA=="],"custom":{"preserved":true}}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	importNew := func() int {
		t.Helper()
		count, err := a.importMela(t.Context(), "test", "recipes.melarecipes", bytes.NewReader(original.Bytes()),
			int64(original.Len()), importDestination{id: melaCollection}, importDelta)
		if err != nil {
			t.Fatal(err)
		}
		return count
	}
	if importNew() != 1 {
		t.Fatal("original archive recipe was not imported")
	}
	var key string
	if err := a.db.QueryRow("SELECT key FROM recipes").Scan(&key); err != nil {
		t.Fatal(err)
	}
	edit := linkForm("/recipes/"+key+"/edit", url.Values{
		"title": {"Überarbeitete Pizza"}, "ingredients": {"## Teig\n200 g Mehl"}, "instructions": {"## Mischen\nAlles mischen.\n## Backen\n20 Minuten backen."},
		"notes": {"Unverändert lecker."}, "categories": {"Pizza\r\nBrot"}, "favorite": {"on"},
	})
	edit.SetPathValue("key", key)
	w := httptest.NewRecorder()
	a.editRecipe(w, edit)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/recipes/"+key {
		t.Fatalf("edit returned %d, location %q", w.Code, w.Header().Get("Location"))
	}
	if importNew() != 0 {
		t.Fatal("archive reintroduced the original recipe")
	}
	var origin string
	if err := a.db.QueryRow("SELECT origin FROM recipes WHERE key = ?", key).Scan(&origin); err != nil || origin != "own" {
		t.Fatalf("origin is %q (%v)", origin, err)
	}
	newRecipe := recipe{Title: "Website recipe", Ingredients: "Flour", Instructions: "Mix.", Language: "en", Link: "https://example.com/pizza"}
	if err := a.insertLinkRecipe(t.Context(), "link-export", newRecipe, nil); err != nil {
		t.Fatal(err)
	}

	validateMela := func(data []byte) {
		t.Helper()
		var exported struct {
			recipe
			ID     string
			Images [][]byte
			Custom map[string]bool
		}
		if err := json.Unmarshal(data, &exported); err != nil {
			t.Fatal(err)
		}
		if exported.ID != "original-id" || exported.Title != "Überarbeitete Pizza" ||
			exported.Instructions != "## Mischen\nAlles mischen.\n## Backen\n20 Minuten backen." ||
			exported.Ingredients != "## Teig\n200 g Mehl" || !exported.Favorite || len(exported.Categories) != 2 ||
			len(exported.Images) != 2 || string(exported.Images[0]) != "y" || string(exported.Images[1]) != "x" ||
			!exported.Custom["preserved"] {
			t.Fatalf("exported recipe lost data: %+v", exported)
		}
	}
	get := httptest.NewRequest(http.MethodGet, "/recipes/"+key+"/export", nil)
	get.SetPathValue("key", key)
	w = httptest.NewRecorder()
	a.exportRecipe(w, get)
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Disposition"), ".melarecipe") {
		t.Fatalf("single export returned %d: %s", w.Code, w.Body)
	}
	validateMela(w.Body.Bytes())

	w = httptest.NewRecorder()
	a.exportCollection(w, httptest.NewRequest(http.MethodGet, "/export", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Disposition"), ".melarecipes") {
		t.Fatalf("collection export returned %d", w.Code)
	}
	archive, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(archive.File) != 2 {
		t.Fatalf("invalid archive: %v", err)
	}
	for _, file := range archive.File {
		content, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(content)
		content.Close()
		if err != nil {
			t.Fatal(err)
		}
		if file.Name == key+".melarecipe" {
			validateMela(data)
		} else if file.Name != "link-export.melarecipe" || !bytes.Contains(data, []byte(`"id":"link-export"`)) {
			t.Fatalf("unexpected archive member %s: %s", file.Name, data)
		}
	}
}

func TestCookRendersGroupedInstructions(t *testing.T) {
	a := testRecipeDB(t, false)
	result := recipe{Title: "Pizza", Language: "de", Ingredients: "## Teig\n200 g Mehl", Instructions: "## Mischen\nAlles mischen.\n## Backen\n20 Minuten backen."}
	if err := a.insertLinkRecipe(t.Context(), "link-cook", result, nil); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/cook/link-cook", nil)
	r.SetPathValue("key", "link-cook")
	a.browse(w, r)
	for _, text := range []string{`id="steps" lang="de"`, "<h3>Teig</h3>", "<h3>Mischen</h3>", "Alles mischen.", "<h3>Backen</h3>", "20 Minuten", `id="step-controls"`, "</html>"} {
		if !strings.Contains(w.Body.String(), text) {
			t.Errorf("cook response is missing %q", text)
		}
	}
}

func TestLinkImportPhoto(t *testing.T) {
	a := testRecipeDB(t, false)
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                 string
		staged, upload, omit bool
	}{
		{name: "website", staged: true},
		{name: "manual", upload: true},
		{name: "skip", staged: true, omit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			draft := linkDraft{ID: "photo-" + tc.name, Link: "https://example.com/recipe", HasPhoto: tc.staged}
			if tc.staged {
				draftPhotos.store(draft.ID, pngData.Bytes())
				preview := httptest.NewRequest(http.MethodGet, "/import/link/photo/"+draft.ID, nil)
				preview.SetPathValue("id", draft.ID)
				w := httptest.NewRecorder()
				a.draftPhoto(w, preview)
				if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(pngData.Bytes(), w.Body.Bytes()) {
					t.Fatal("website photo preview failed")
				}
			}
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			fields := map[string]string{"draft": draft.token(), "title": "Pizza", "ingredients": "Flour", "instructions": "Mix."}
			if tc.omit {
				fields["omit_photo"] = "on"
			}
			for key, value := range fields {
				if err := form.WriteField(key, value); err != nil {
					t.Fatal(err)
				}
			}
			if tc.upload {
				file, err := form.CreateFormFile("photo", "pizza.png")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := file.Write(pngData.Bytes()); err != nil {
					t.Fatal(err)
				}
			}
			if err := form.Close(); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				w := httptest.NewRecorder()
				r := httptest.NewRequest(http.MethodPost, "/import/link/save", bytes.NewReader(body.Bytes()))
				r.Header.Set("Content-Type", form.FormDataContentType())
				a.linkSave(w, r)
				if w.Code != 303 {
					t.Fatalf("save returned %d: %s", w.Code, w.Body)
				}
			}
			var count int
			var photo []byte
			err := a.db.QueryRow(`SELECT photos, (SELECT data FROM photos WHERE recipe = recipes.key AND position = 1)
				FROM recipes WHERE key = ?`, "link-"+draft.ID).Scan(&count, &photo)
			if err != nil || count > 1 || (count == 1) == tc.omit || (!tc.omit && !bytes.Equal(photo, pngData.Bytes())) {
				t.Fatalf("unexpected saved photo count %d, size %d (%v)", count, len(photo), err)
			}
		})
	}
	if _, err := readImportPhoto(strings.NewReader(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)); err == nil {
		t.Fatal("accepted SVG upload")
	}
	if data := fetchDraftPhoto(t.Context(), "https://example.com", "http://127.0.0.1/private.png"); len(data) != 0 {
		t.Fatal("accepted a private image URL")
	}
}

func TestReplaceRecipePhotosAndDeleteAddedRecipe(t *testing.T) {
	a := testRecipeDB(t, false)
	for _, origin := range []string{"link", "mela"} {
		if _, err := a.db.Exec("INSERT INTO recipes (key, data, photos, origin) VALUES (?, ?, 2, ?)", origin, `{"title":"Recipe"}`, origin); err != nil {
			t.Fatal(err)
		}
		if _, err := a.db.Exec("INSERT INTO photos VALUES (?, 1, ?), (?, 2, ?)", origin, []byte("first"), origin, []byte("second")); err != nil {
			t.Fatal(err)
		}
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	edit := func(contents []byte) int {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		if err := form.WriteField("title", "Edited"); err != nil {
			t.Fatal(err)
		}
		field, err := form.CreateFormFile("photo-2", "photo.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := field.Write(contents); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest("POST", "/recipes/link/edit", &body)
		request.SetPathValue("key", "link")
		request.Header.Set("Content-Type", form.FormDataContentType())
		response := httptest.NewRecorder()
		a.editRecipe(response, request)
		return response.Code
	}

	if code := edit([]byte("invalid")); code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid upload returned %d", code)
	}
	var title string
	if err := a.db.QueryRow("SELECT json_extract(data, '$.title') FROM recipes WHERE key = 'link'").Scan(&title); err != nil || title != "Recipe" {
		t.Fatalf("invalid upload changed recipe: %q, %v", title, err)
	}
	if code := edit(picture.Bytes()); code != http.StatusSeeOther {
		t.Fatalf("valid upload returned %d", code)
	}
	for position, expected := range map[int][]byte{1: []byte("first"), 2: picture.Bytes()} {
		var actual []byte
		if err := a.db.QueryRow("SELECT data FROM photos WHERE recipe = 'link' AND position = ?", position).Scan(&actual); err != nil || !bytes.Equal(actual, expected) {
			t.Fatalf("photo %d was not stored as expected: %v", position, err)
		}
	}

	remove := func(method, key string) int {
		t.Helper()
		request := httptest.NewRequest(method, "/recipes/"+key+"/delete", nil)
		request.SetPathValue("key", key)
		response := httptest.NewRecorder()
		a.deleteRecipe(response, request)
		return response.Code
	}
	if code := remove("GET", "link"); code != http.StatusOK {
		t.Fatalf("confirmation returned %d", code)
	}
	if code := remove("POST", "mela"); code != http.StatusNotFound {
		t.Fatalf("archive deletion returned %d", code)
	}
	if code := remove("POST", "link"); code != http.StatusSeeOther {
		t.Fatalf("deletion returned %d", code)
	}
	var remaining int
	if err := a.db.QueryRow(`SELECT (SELECT COUNT(*) FROM recipes WHERE key = 'link') +
		(SELECT COUNT(*) FROM photos WHERE recipe = 'link')`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("deletion left %d database rows: %v", remaining, err)
	}
}
