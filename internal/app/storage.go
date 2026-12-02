package app

import "database/sql"

func initializeDB(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`
		CREATE TABLE IF NOT EXISTS recipes (
			key TEXT PRIMARY KEY, data BLOB NOT NULL, photos INTEGER NOT NULL,
			origin TEXT NOT NULL DEFAULT 'mela'
		);
		CREATE TABLE IF NOT EXISTS photos (
			recipe TEXT NOT NULL, position INTEGER NOT NULL, data BLOB NOT NULL,
			PRIMARY KEY (recipe, position)
		);
		CREATE TABLE IF NOT EXISTS cookbooks (
			id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS cookbook_sections (
			id INTEGER PRIMARY KEY AUTOINCREMENT, cookbook INTEGER NOT NULL,
			name TEXT NOT NULL, position INTEGER NOT NULL
		);
		CREATE TABLE IF NOT EXISTS cookbook_recipes (
			cookbook INTEGER NOT NULL, recipe TEXT NOT NULL, section INTEGER,
			PRIMARY KEY (cookbook, recipe)
		);
	`)
	if err != nil {
		return err
	}
	var hasOrigin bool
	err = tx.QueryRow("SELECT EXISTS (SELECT 1 FROM pragma_table_info('recipes') WHERE name = 'origin')").Scan(&hasOrigin)
	if err != nil {
		return err
	}
	if !hasOrigin {
		if _, err := tx.Exec("ALTER TABLE recipes ADD COLUMN origin TEXT NOT NULL DEFAULT 'mela'"); err != nil {
			return err
		}
	}
	return tx.Commit()
}
