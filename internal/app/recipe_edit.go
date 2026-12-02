package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (result *recipe) applyEdits(fields url.Values) {
	value := func(name string) string {
		return strings.TrimSpace(strings.ReplaceAll(fields.Get(name), "\r\n", "\n"))
	}
	result.Title = value("title")
	result.Text = value("description")
	result.Ingredients = value("ingredients")
	result.Instructions = value("instructions")
	result.Yield = value("yield")
	result.PrepTime = value("prep")
	result.CookTime = value("cook")
	result.TotalTime = value("total")
}

// Overlay known fields using Mela's field names and keep any extra archive metadata.
func updateRecipeJSON(original []byte, result recipe) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(original, &fields); err != nil {
		return nil, err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	var updated map[string]json.RawMessage
	if err := json.Unmarshal(data, &updated); err != nil {
		return nil, err
	}
	for name, value := range updated {
		for existing := range fields {
			if existing != name && strings.EqualFold(existing, name) {
				delete(fields, existing)
			}
		}
		fields[name] = value
	}
	return json.Marshal(fields)
}

func (a app) editRecipe(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	var data []byte
	var origin string
	var photoCount int
	err := a.db.QueryRowContext(r.Context(), "SELECT data, origin, photos FROM recipes WHERE key = ?", key).Scan(&data, &origin, &photoCount)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	form := linkImportPage{Key: key, PhotoCount: photoCount, CanDelete: origin == "link" || origin == "own"}
	for position := 1; position <= max(1, photoCount); position++ {
		form.PhotoPositions = append(form.PhotoPositions, position)
	}
	if err == nil {
		err = json.Unmarshal(data, &form.Recipe)
	}
	if err != nil {
		log.Print(err)
		http.Error(w, translate(language(r), "Could not read the recipe collection"), http.StatusInternalServerError)
		return
	}
	if r.Method == http.MethodGet {
		renderLinkImport(w, r, form, http.StatusOK)
		return
	}
	if err := parseRecipeForm(w, r, 32<<20); err != nil {
		form.Message = saveRecipeMessage
		renderLinkImport(w, r, form, http.StatusBadRequest)
		return
	}

	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	edited := &form.Recipe
	edited.applyEdits(r.PostForm)
	edited.Link = strings.TrimSpace(r.PostForm.Get("source"))
	edited.Notes = strings.TrimSpace(r.PostForm.Get("notes"))
	edited.Nutrition = strings.TrimSpace(r.PostForm.Get("nutrition"))
	edited.Favorite = r.PostForm.Has("favorite")
	edited.WantToCook = r.PostForm.Has("want")
	edited.Categories = nil
	for _, line := range strings.Split(r.PostForm.Get("categories"), "\n") {
		if category := strings.TrimSpace(line); category != "" {
			edited.Categories = append(edited.Categories, category)
		}
	}
	if edited.Title == "" {
		form.Message = "Enter a recipe title."
		renderLinkImport(w, r, form, http.StatusUnprocessableEntity)
		return
	}

	photos, err := editedRecipePhotos(r, form.PhotoPositions)
	if err != nil {
		form.Message = invalidPhotoMessage
		renderLinkImport(w, r, form, http.StatusUnprocessableEntity)
		return
	}
	updated, err := updateRecipeJSON(data, *edited)
	if err == nil {
		err = a.saveRecipeEdit(r.Context(), key, data, updated, photoCount, photos)
	}
	if errors.Is(err, sql.ErrNoRows) {
		form.Message = "The recipe changed while saving. Reopen the editor and try again."
		renderLinkImport(w, r, form, http.StatusConflict)
		return
	}
	if err != nil {
		log.Print(err)
		form.Message = saveRecipeMessage
		renderLinkImport(w, r, form, http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/recipes/"+key, http.StatusSeeOther)
}

func editedRecipePhotos(r *http.Request, positions []int) (map[int][]byte, error) {
	replacements := make(map[int][]byte)
	if r.MultipartForm == nil {
		return replacements, nil
	}
	for _, position := range positions {
		files := r.MultipartForm.File["photo-"+strconv.Itoa(position)]
		if len(files) == 0 {
			continue
		}
		if len(files) != 1 || files[0].Size > maxImportPhoto {
			return nil, errors.New("invalid photo upload")
		}
		file, err := files[0].Open()
		if err != nil {
			return nil, err
		}
		data, err := readImportPhoto(file)
		file.Close()
		if err != nil {
			return nil, err
		}
		replacements[position] = data
	}
	return replacements, nil
}

func (a app) saveRecipeEdit(ctx context.Context, key string, original, updated []byte, photoCount int, photos map[int][]byte) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	count := photoCount
	if len(photos) != 0 && count == 0 {
		count = 1
	}
	result, err := tx.ExecContext(ctx, `UPDATE recipes SET data = ?, photos = ?,
		origin = CASE WHEN origin = 'mela' THEN 'own' ELSE origin END
		WHERE key = ? AND CAST(data AS BLOB) = ? AND photos = ?`, updated, count, key, original, photoCount)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	for position, data := range photos {
		if _, err := tx.ExecContext(ctx, `INSERT INTO photos (recipe, position, data) VALUES (?, ?, ?)
			ON CONFLICT(recipe, position) DO UPDATE SET data = excluded.data`, key, position, data); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (a app) deleteRecipe(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	form := linkImportPage{Key: key, ConfirmDelete: true}
	var data []byte
	err := a.db.QueryRowContext(r.Context(), `SELECT data FROM recipes
		WHERE key = ? AND origin IN ('link', 'own')`, key).Scan(&data)
	if err == nil {
		err = json.Unmarshal(data, &form.Recipe)
	}
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err == nil && r.Method == http.MethodGet {
		renderLinkImport(w, r, form, http.StatusOK)
		return
	}
	if err == nil {
		err = a.removeRecipe(r.Context(), key)
	}
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Print(err)
		form.Message = "Could not delete the recipe."
		renderLinkImport(w, r, form, http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a app) removeRecipe(ctx context.Context, key string) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "DELETE FROM recipes WHERE key = ? AND origin IN ('link', 'own')", key)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM photos WHERE recipe = ?", key); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM cookbook_recipes WHERE recipe = ?", key); err != nil {
		return err
	}
	return tx.Commit()
}
