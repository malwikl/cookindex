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

type cookbookSection struct {
	ID   int64
	Name string
}

type cookbook struct {
	ID       int64
	Name     string
	Sections []cookbookSection
}

type cookbookPage struct {
	Books   []cookbook
	Current *cookbook
	Members map[string]int64
	Recipes []entry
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
	p := page{Cookbooks: &cookbookPage{}}
	settings(w, r, &p)
	if err := a.loadCookbooks(r.Context(), &p, r.URL.Query().Get("book")); err != nil {
		cookbookError(w, r, p.Lang, err)
		return
	}
	render(w, p)
}

func (a app) loadCookbooks(ctx context.Context, p *page, id string) error {
	rows, err := a.db.QueryContext(ctx, "SELECT id, name FROM cookbooks ORDER BY name COLLATE NOCASE, id")
	if err != nil {
		return err
	}
	for rows.Next() {
		var book cookbook
		if err := rows.Scan(&book.ID, &book.Name); err != nil {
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
		cookbookError(w, r, p.Lang, err)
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
	if action == "create" {
		result, err := tx.ExecContext(ctx, "INSERT INTO cookbooks (name) VALUES (?)", name)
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
