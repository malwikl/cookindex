package app

import (
	"context"
	"database/sql"
	"net/url"
)

const (
	ownCollection  = 1
	linkCollection = 2
	melaCollection = 3
)

type collection struct {
	ID       int64
	Name     string
	Revision int64
}

func (c collection) Label(lang string) string {
	if c.ID <= melaCollection {
		return translate(lang, c.Name)
	}
	return c.Name
}

func (a app) collections(ctx context.Context) ([]collection, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT id, name, revision FROM collections
		ORDER BY id > 3, CASE WHEN id <= 3 THEN id END, name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var collections []collection
	for rows.Next() {
		var c collection
		if err := rows.Scan(&c.ID, &c.Name, &c.Revision); err != nil {
			return nil, err
		}
		collections = append(collections, c)
	}
	return collections, rows.Err()
}

func ensureCollection(ctx context.Context, tx *sql.Tx, name string) (int64, error) {
	if _, err := tx.ExecContext(ctx, "INSERT INTO collections (name) VALUES (?) ON CONFLICT(name) DO NOTHING", name); err != nil {
		return 0, err
	}
	var id int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM collections WHERE name = ?", name).Scan(&id)
	return id, err
}

func (p page) CollectionParams() url.Values {
	q := p.browseParams()
	q.Del("collection")
	return q
}
