package main

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"strings"
	"unicode"
)

func melaRecipe(ctx context.Context, tx *sql.Tx, key string) ([]byte, string, error) {
	var stored []byte
	if err := tx.QueryRowContext(ctx, "SELECT data FROM recipes WHERE key = ?", key).Scan(&stored); err != nil {
		return nil, "", err
	}
	var result recipe
	if err := json.Unmarshal(stored, &result); err != nil {
		return nil, "", err
	}
	if result.Categories == nil {
		result.Categories = []string{}
	}
	canonical, err := updateRecipeJSON(stored, result)
	if err != nil {
		return nil, "", err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(canonical, &fields); err != nil {
		return nil, "", err
	}
	var id string
	_ = json.Unmarshal(fields["id"], &id)
	for name, value := range fields {
		if strings.EqualFold(name, "id") {
			if id == "" {
				_ = json.Unmarshal(value, &id)
			}
			delete(fields, name)
		}
		if strings.EqualFold(name, "images") {
			delete(fields, name)
		}
	}
	if strings.TrimSpace(id) == "" {
		id = key
	}
	fields["id"], _ = json.Marshal(id)

	rows, err := tx.QueryContext(ctx, "SELECT data FROM photos WHERE recipe = ? ORDER BY position", key)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	images := make([][]byte, 0)
	for rows.Next() {
		var image []byte
		if err := rows.Scan(&image); err != nil {
			return nil, "", err
		}
		images = append(images, image)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	fields["images"], _ = json.Marshal(images)
	data, err := json.Marshal(fields)
	return data, result.Title, err
}

func melaFilename(title string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, title)
	if characters := []rune(name); len(characters) > 80 {
		name = string(characters[:80])
	}
	name = strings.Trim(name, " .")
	if name == "" {
		name = "Recipe"
	}
	return name + ".melarecipe"
}

func melaDownload(w http.ResponseWriter, kind, filename string) {
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func exportError(w http.ResponseWriter, r *http.Request, err error) {
	log.Print(err)
	http.Error(w, translate(language(r), "Could not export recipes."), http.StatusInternalServerError)
}

func (a app) exportRecipe(w http.ResponseWriter, r *http.Request) {
	tx, err := a.db.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		exportError(w, r, err)
		return
	}
	defer tx.Rollback()
	data, title, err := melaRecipe(r.Context(), tx, r.PathValue("key"))
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		exportError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		exportError(w, r, err)
		return
	}
	melaDownload(w, "application/json", melaFilename(title))
	w.Write(data)
}

func (a app) makeMelaArchive(ctx context.Context, output io.Writer) error {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, "SELECT key FROM recipes ORDER BY key")
	if err != nil {
		return err
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return err
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	archive := zip.NewWriter(output)
	for _, key := range keys {
		data, _, err := melaRecipe(ctx, tx, key)
		if err != nil {
			return err
		}
		member, err := archive.Create(key + ".melarecipe")
		if err != nil {
			return err
		}
		if _, err := member.Write(data); err != nil {
			return err
		}
	}
	if err := archive.Close(); err != nil {
		return err
	}
	return tx.Commit()
}

func (a app) exportCollection(w http.ResponseWriter, r *http.Request) {
	file, err := os.CreateTemp("", "myrecipes-*.melarecipes")
	if err != nil {
		exportError(w, r, err)
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := a.makeMelaArchive(r.Context(), file); err != nil {
		exportError(w, r, err)
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		exportError(w, r, err)
		return
	}
	melaDownload(w, "application/zip", "My Recipes.melarecipes")
	io.Copy(w, file)
}
