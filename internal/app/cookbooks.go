package app

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
)

//go:embed web/cookbooks.html
var cookbookTemplate string

//go:embed web/cookbooks.js
var cookbookInteractionsJS string

type cookbookSection struct {
	ID   int64
	Name string
}

type cookbook struct {
	ID          int64
	Name        string
	RecipeCount int
	Sections    []cookbookSection
}

type cookbookPage struct {
	Name, Error string
	Books       []cookbook
	New         bool
	Current     *cookbook
	Members     map[string]int64
	Recipes     []entry
}

func (a app) readCookbook(ctx context.Context, id string) (cookbook, map[string]int64, error) {
	var book cookbook
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return book, nil, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, "SELECT id, name FROM cookbooks WHERE id = ?", id).Scan(&book.ID, &book.Name); err != nil {
		return book, nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, name, NULL, NULL, position FROM cookbook_sections WHERE cookbook = ?
		UNION ALL SELECT NULL, NULL, recipe, COALESCE(section, 0), 0 FROM cookbook_recipes WHERE cookbook = ?
		ORDER BY 5`, id, id)
	if err != nil {
		return book, nil, err
	}
	defer rows.Close()
	members := make(map[string]int64)
	for rows.Next() {
		var section, destination sql.NullInt64
		var name, recipe sql.NullString
		var position int64
		if err := rows.Scan(&section, &name, &recipe, &destination, &position); err != nil {
			return book, nil, err
		}
		if recipe.Valid {
			members[recipe.String] = destination.Int64
		} else {
			book.Sections = append(book.Sections, cookbookSection{ID: section.Int64, Name: name.String})
		}
	}
	return book, members, rows.Err()
}

func (a app) cookbooks(w http.ResponseWriter, r *http.Request) {
	if applyPreferences(w, r) {
		return
	}
	p := page{Cookbooks: &cookbookPage{New: r.URL.Query().Get("new") == "1"}}
	settings(w, r, &p)
	if err := a.loadCookbooks(r.Context(), &p, r.URL.Query().Get("book")); err != nil {
		cookbookError(w, r, p.Lang, err)
		return
	}
	renderSharedPage(w, p, "Cookbooks", "cookbooks-content")
}

func (a app) loadCookbooks(ctx context.Context, p *page, id string) error {
	rows, err := a.db.QueryContext(ctx, `SELECT c.id, c.name, COUNT(cr.recipe)
		FROM cookbooks c LEFT JOIN cookbook_recipes cr ON cr.cookbook = c.id
		GROUP BY c.id, c.name ORDER BY c.position, c.name COLLATE NOCASE, c.id`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var book cookbook
		if err := rows.Scan(&book.ID, &book.Name, &book.RecipeCount); err != nil {
			rows.Close()
			return err
		}
		p.Cookbooks.Books = append(p.Cookbooks.Books, book)
	}
	err = rows.Err()
	rows.Close()
	if err != nil || id == "" {
		return err
	}
	book, members, err := a.readCookbook(ctx, id)
	if err != nil {
		return err
	}
	p.Cookbooks.Current, p.Cookbooks.Members = &book, members
	if err := a.load(ctx, p, ""); err != nil {
		return err
	}
	for _, recipe := range p.Entries {
		if _, ok := members[recipe.Key]; ok {
			p.Cookbooks.Recipes = append(p.Cookbooks.Recipes, recipe)
		}
	}
	return nil
}

var errCookbookForm = errors.New("invalid cookbook form")

func cookbookError(w http.ResponseWriter, r *http.Request, lang string, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		http.NotFound(w, r)
	case errors.Is(err, errCookbookForm):
		http.Error(w, translate(lang, "Invalid cookbook request"), http.StatusBadRequest)
	default:
		log.Print(err)
		http.Error(w, translate(lang, "Could not read the recipe collection"), http.StatusInternalServerError)
	}
}

func (a app) changeCookbooks(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	p := page{}
	settings(w, r, &p)
	if err := r.ParseForm(); err != nil {
		cookbookError(w, r, p.Lang, errCookbookForm)
		return
	}
	id, err := a.updateCookbooks(r)
	if err != nil {
		if r.PostForm.Get("action") == "create" {
			status, message := http.StatusInternalServerError, "Could not save cookbook. Try again."
			if errors.Is(err, errCookbookForm) {
				status, message = http.StatusBadRequest, "Enter a cookbook name of 1–100 characters."
			} else {
				log.Print(err)
			}
			p.Cookbooks = &cookbookPage{New: true, Name: r.PostForm.Get("name"), Error: translate(p.Lang, message)}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(status)
			renderSharedPage(w, p, "Cookbooks", "cookbooks-content")
			return
		}
		cookbookError(w, r, p.Lang, err)
		return
	}
	if r.PostForm.Get("action") == "reorder" && r.Header.Get("Accept") == "application/json" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	target := "/cookbooks"
	if id != 0 {
		target += "?book=" + strconv.FormatInt(id, 10)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (a app) updateCookbooks(r *http.Request) (int64, error) {
	ctx := r.Context()
	action := r.PostForm.Get("action")
	name := strings.TrimSpace(r.PostForm.Get("name"))
	switch action {
	case "create", "rename", "add-section", "rename-section":
		if name == "" || len([]rune(name)) > 100 {
			return 0, errCookbookForm
		}
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var id int64
	if action == "reorder" {
		ids := strings.Split(r.PostForm.Get("order"), ",")
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM cookbooks").Scan(&count); err != nil {
			return 0, err
		}
		if len(ids) != count || count == 0 {
			return 0, errCookbookForm
		}
		seen := make(map[int64]bool, count)
		for position, value := range ids {
			bookID, err := strconv.ParseInt(value, 10, 64)
			if err != nil || bookID <= 0 || seen[bookID] {
				return 0, errCookbookForm
			}
			seen[bookID] = true
			result, err := tx.ExecContext(ctx, "UPDATE cookbooks SET position = ? WHERE id = ?", position+1, bookID)
			if err != nil {
				return 0, err
			}
			if affected, err := result.RowsAffected(); err != nil || affected != 1 {
				return 0, errCookbookForm
			}
		}
		return 0, tx.Commit()
	}
	if action == "create" {
		result, err := tx.ExecContext(ctx, "INSERT INTO cookbooks (name, position) SELECT ?, COALESCE(MAX(position), 0) + 1 FROM cookbooks", name)
		if err != nil {
			return 0, err
		}
		id, err = result.LastInsertId()
		if err != nil {
			return 0, err
		}
		return id, tx.Commit()
	}
	if err := tx.QueryRowContext(ctx, "SELECT id FROM cookbooks WHERE id = ?", r.PostForm.Get("book")).Scan(&id); err != nil {
		return 0, err
	}
	section := r.PostForm.Get("section")
	key := r.PostForm.Get("recipe")
	switch action {
	case "rename":
		_, err = tx.ExecContext(ctx, "UPDATE cookbooks SET name = ? WHERE id = ?", name, id)
	case "delete":
		for _, query := range []string{"DELETE FROM cookbook_recipes WHERE cookbook = ?", "DELETE FROM cookbook_sections WHERE cookbook = ?", "DELETE FROM cookbooks WHERE id = ?"} {
			if _, err := tx.ExecContext(ctx, query, id); err != nil {
				return 0, err
			}
		}
		id = 0
	case "add-section":
		_, err = tx.ExecContext(ctx, `INSERT INTO cookbook_sections (cookbook, name, position)
			SELECT ?, ?, COALESCE(MAX(position), 0) + 1 FROM cookbook_sections WHERE cookbook = ?`, id, name, id)
	case "rename-section":
		_, err = tx.ExecContext(ctx, "UPDATE cookbook_sections SET name = ? WHERE cookbook = ? AND id = ?", name, id, section)
	case "delete-section":
		_, err = tx.ExecContext(ctx, "UPDATE cookbook_recipes SET section = NULL WHERE cookbook = ? AND section = ?", id, section)
		if err == nil {
			_, err = tx.ExecContext(ctx, "DELETE FROM cookbook_sections WHERE cookbook = ? AND id = ?", id, section)
		}
	case "up", "down":
		err = moveCookbookSection(ctx, tx, id, section, action)
	case "place":
		var destination sql.NullInt64
		if section != "0" {
			if err := tx.QueryRowContext(ctx, "SELECT id FROM cookbook_sections WHERE cookbook = ? AND id = ?", id, section).Scan(&destination); err != nil {
				return 0, err
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO cookbook_recipes (cookbook, recipe, section)
			SELECT ?, key, ? FROM recipes WHERE key = ?
			ON CONFLICT (cookbook, recipe) DO UPDATE SET section = excluded.section`, id, destination, key)
	case "remove":
		_, err = tx.ExecContext(ctx, "DELETE FROM cookbook_recipes WHERE cookbook = ? AND recipe = ?", id, key)
	default:
		return 0, errCookbookForm
	}
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func moveCookbookSection(ctx context.Context, tx *sql.Tx, id int64, section, direction string) error {
	var position, adjacentID, adjacentPosition int64
	if err := tx.QueryRowContext(ctx, "SELECT position FROM cookbook_sections WHERE cookbook = ? AND id = ?", id, section).Scan(&position); err != nil {
		return err
	}
	query := "SELECT id, position FROM cookbook_sections WHERE cookbook = ? AND position > ? ORDER BY position LIMIT 1"
	if direction == "up" {
		query = "SELECT id, position FROM cookbook_sections WHERE cookbook = ? AND position < ? ORDER BY position DESC LIMIT 1"
	}
	err := tx.QueryRowContext(ctx, query, id, position).Scan(&adjacentID, &adjacentPosition)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE cookbook_sections SET position = CASE WHEN id = ? THEN ? ELSE ? END
		WHERE cookbook = ? AND id IN (?, ?)`, section, adjacentPosition, position, id, section, adjacentID)
	return err
}
