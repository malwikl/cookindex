package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

//go:embed recipe_scraper.py
var recipeScraper string

//go:embed web/import.html
var importTemplate string

const maxLinkForm = 256 << 10
const (
	publicLinkMessage     = "Enter a public HTTP or HTTPS recipe link."
	unreadableMessage     = "Could not read the website. Check the link or try another recipe website."
	missingRecipeMessage  = "Could not find a recipe on this page."
	missingPythonMessage  = "Website import needs Python and recipe-scrapers. See the setup instructions."
	requiredRecipeMessage = "Enter a title, at least one ingredient, and at least one instruction."
	invalidDraftMessage   = "This draft is no longer available. Import the link again."
	saveRecipeMessage     = "Could not save the recipe. Try again."
)

type linkImportPage struct {
	Link, Message, Token, Key           string
	PhotoID                             string
	OmitPhoto, CanDelete, ConfirmDelete bool
	Manual                              bool
	PhotoCount                          int
	PhotoPositions                      []int
	Recipe                              recipe
}

type linkDraft struct {
	ID, Link, Language string
	HasPhoto, Manual   bool
}

// Sign draft identity and source so the form can keep edits without staging any database rows.
var draftSigningKey = []byte(rand.Text())
var languageTag = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)

func draftSignature(payload string) []byte {
	mac := hmac.New(sha256.New, draftSigningKey)
	mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func (d linkDraft) token() string {
	data, _ := json.Marshal(d)
	payload := base64.RawURLEncoding.EncodeToString(data)
	return payload + "." + base64.RawURLEncoding.EncodeToString(draftSignature(payload))
}

func readDraft(token string) (linkDraft, bool) {
	var draft linkDraft
	payload, signature, ok := strings.Cut(token, ".")
	if !ok || len(token) > 16<<10 {
		return draft, false
	}
	sig, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil || !hmac.Equal(sig, draftSignature(payload)) {
		return draft, false
	}
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(data, &draft) != nil || draft.ID == "" {
		return draft, false
	}
	return draft, true
}

func scrapeRecipe(ctx context.Context, html []byte, link, charset string) (recipe, string, string) {
	var result struct {
		recipe
		ImageURL    string
		ReelCaption bool
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	python := os.Getenv("RECIPE_SCRAPERS_PYTHON")
	if python == "" {
		python = "python3"
	}
	cmd := exec.CommandContext(ctx, python, "-I", "-c", recipeScraper, link, charset)
	cmd.Stdin = bytes.NewReader(html)
	data, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) || (errors.As(err, &exit) && exit.ExitCode() == 2) {
			return recipe{}, "", missingPythonMessage
		}
		return recipe{}, "", missingRecipeMessage
	}
	if json.Unmarshal(data, &result) != nil {
		return recipe{}, "", missingRecipeMessage
	}
	if result.ReelCaption {
		parseRecipeCaption(&result.recipe)
	}
	if strings.TrimSpace(result.Title) == "" && strings.TrimSpace(result.Ingredients) == "" && strings.TrimSpace(result.Instructions) == "" {
		return recipe{}, "", missingRecipeMessage
	}
	result.Language = strings.ReplaceAll(strings.TrimSpace(result.Language), "_", "-")
	if !languageTag.MatchString(result.Language) {
		result.Language = ""
	}
	result.Link = link
	return result.recipe, result.ImageURL, ""
}

func renderLinkImport(w http.ResponseWriter, r *http.Request, form linkImportPage, status int) {
	p := page{LinkImport: &form}
	settings(w, r, &p)
	form.Message = translate(p.Lang, form.Message)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	title := "Import from link"
	switch {
	case form.ConfirmDelete:
		title = "Delete recipe"
	case form.Key != "":
		title = "Edit recipe"
	case form.Manual:
		title = "New recipe"
	case form.Token != "":
		title = "Review recipe"
	}
	renderSharedPage(w, p, title, "import-content")
}

func (a app) linkImport(w http.ResponseWriter, r *http.Request) {
	if !applyPreferences(w, r) {
		renderLinkImport(w, r, linkImportPage{}, http.StatusOK)
	}
}

func (a app) newRecipe(w http.ResponseWriter, r *http.Request) {
	renderLinkImport(w, r, newRecipeDraft(), http.StatusOK)
}

func newRecipeDraft() linkImportPage {
	draft := linkDraft{ID: rand.Text(), Manual: true}
	return linkImportPage{Token: draft.token(), Manual: true}
}

func (p page) NewRecipePage() page {
	form := newRecipeDraft()
	return page{Lang: p.Lang, LinkImport: &form}
}

func (a app) linkExtract(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxLinkForm)
	if err := r.ParseForm(); err != nil {
		renderLinkImport(w, r, linkImportPage{Message: publicLinkMessage}, http.StatusBadRequest)
		return
	}
	form := linkImportPage{Link: strings.TrimSpace(r.PostForm.Get("link"))}
	html, finalLink, charset, err := fetchRecipeHTML(r.Context(), form.Link, recipeClient)
	if err != nil {
		form.Message = unreadableMessage
		if errors.Is(err, errPublicURL) {
			form.Message = publicLinkMessage
		}
		renderLinkImport(w, r, form, http.StatusBadRequest)
		return
	}
	var imageURL string
	form.Recipe, imageURL, form.Message = scrapeRecipe(r.Context(), html, finalLink, charset)
	if form.Message != "" {
		renderLinkImport(w, r, form, http.StatusUnprocessableEntity)
		return
	}
	draft := linkDraft{ID: rand.Text(), Link: finalLink, Language: form.Recipe.Language}
	if image := fetchDraftPhoto(r.Context(), finalLink, imageURL); len(image) != 0 {
		draft.HasPhoto = true
		form.PhotoID = draft.ID
		draftPhotos.store(draft.ID, image)
	}
	form.Token = draft.token()
	renderLinkImport(w, r, form, http.StatusOK)
}

func (a app) linkSave(w http.ResponseWriter, r *http.Request) {
	if err := parseLinkSaveForm(w, r); err != nil {
		renderLinkImport(w, r, linkImportPage{Message: invalidDraftMessage}, http.StatusBadRequest)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	token := r.PostForm.Get("draft")
	draft, ok := readDraft(token)
	if !ok {
		renderLinkImport(w, r, linkImportPage{Message: invalidDraftMessage}, http.StatusBadRequest)
		return
	}
	result := recipe{
		Link: draft.Link, Language: draft.Language,
		Date: float64(time.Now().Unix() - 978307200), // Mela dates use the Apple reference epoch.
	}
	result.applyEdits(r.PostForm)
	form := linkImportPage{Recipe: result, Token: token, OmitPhoto: r.PostForm.Has("omit_photo"), Manual: draft.Manual}
	if draft.HasPhoto {
		form.PhotoID = draft.ID
	}
	key := "link-" + draft.ID
	origin := "link"
	if draft.Manual {
		key = "own-" + draft.ID
		origin = "own"
	}
	if a.linkAlreadySaved(r.Context(), key) {
		http.Redirect(w, r, "/recipes/"+key, http.StatusSeeOther)
		return
	}
	if result.Title == "" || !hasRecipeLines(ingredientSections(result.Ingredients)) || !hasRecipeLines(recipeSections(result.Instructions)) {
		form.Message = requiredRecipeMessage
		renderLinkImport(w, r, form, http.StatusUnprocessableEntity)
		return
	}
	photo, message := selectedImportPhoto(r, form)
	if message != "" {
		if a.linkAlreadySaved(r.Context(), key) {
			http.Redirect(w, r, "/recipes/"+key, http.StatusSeeOther)
			return
		}
		form.Message = message
		renderLinkImport(w, r, form, http.StatusUnprocessableEntity)
		return
	}
	err := a.insertRecipe(r.Context(), key, origin, result, photo)
	if err != nil {
		log.Print(err)
		form.Message = saveRecipeMessage
		renderLinkImport(w, r, form, http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/recipes/"+key, http.StatusSeeOther)
}

func hasRecipeLines(sections []recipeSection) bool {
	for _, section := range sections {
		if len(section.Lines) > 0 {
			return true
		}
	}
	return false
}

func (a app) linkAlreadySaved(ctx context.Context, key string) bool {
	var exists bool
	err := a.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM recipes WHERE key = ?)", key).Scan(&exists)
	return err == nil && exists
}

func (a app) insertLinkRecipe(ctx context.Context, key string, result recipe, photo []byte) error {
	return a.insertRecipe(ctx, key, "link", result, photo)
}

func (a app) insertRecipe(ctx context.Context, key, origin string, result recipe, photo []byte) error {
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	photos := 0
	if len(photo) != 0 {
		photos = 1
	}
	destination := linkCollection
	if origin == "own" {
		destination = ownCollection
	}
	insert, err := tx.ExecContext(ctx, `INSERT INTO recipes (key, data, photos, origin, collection)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT(key) DO NOTHING`, key, data, photos, origin, destination)
	if err != nil {
		return err
	}
	inserted, err := insert.RowsAffected()
	if err != nil {
		return err
	}
	if inserted == 1 && photos == 1 {
		if _, err := tx.ExecContext(ctx, "INSERT INTO photos VALUES (?, 1, ?)", key, photo); err != nil {
			return err
		}
	}
	return tx.Commit()
}
