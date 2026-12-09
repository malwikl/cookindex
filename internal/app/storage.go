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
			id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, position INTEGER NOT NULL DEFAULT 0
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
	var hasBookPosition bool
	if err := tx.QueryRow("SELECT EXISTS (SELECT 1 FROM pragma_table_info('cookbooks') WHERE name = 'position')").Scan(&hasBookPosition); err != nil {
		return err
	}
	if !hasBookPosition {
		if _, err := tx.Exec(`ALTER TABLE cookbooks ADD COLUMN position INTEGER NOT NULL DEFAULT 0;
			WITH ordered AS (SELECT id, ROW_NUMBER() OVER (ORDER BY name COLLATE NOCASE, id) AS p FROM cookbooks)
			UPDATE cookbooks SET position = (SELECT p FROM ordered WHERE ordered.id = cookbooks.id);`); err != nil {
			return err
		}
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
	if _, err := tx.Exec(`
		CREATE TABLE IF NOT EXISTS collections (
			id INTEGER PRIMARY KEY, name TEXT NOT NULL COLLATE NOCASE UNIQUE,
			revision INTEGER NOT NULL DEFAULT 0
		);
		INSERT OR IGNORE INTO collections (id, name) VALUES
			(1, 'Own recipes'), (2, 'Link imports'), (3, 'Mela archive');
		CREATE TABLE IF NOT EXISTS collection_archives (
			name TEXT NOT NULL, collection INTEGER NOT NULL REFERENCES collections(id),
			signature TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (name, collection, signature)
		);
	`); err != nil {
		return err
	}
	var hasCollection bool
	if err := tx.QueryRow("SELECT EXISTS (SELECT 1 FROM pragma_table_info('recipes') WHERE name = 'collection')").Scan(&hasCollection); err != nil {
		return err
	}
	if !hasCollection {
		if _, err := tx.Exec(`
			ALTER TABLE recipes ADD COLUMN collection INTEGER NOT NULL DEFAULT 3;
			ALTER TABLE recipes ADD COLUMN archive_key TEXT;
			UPDATE recipes SET collection = CASE origin WHEN 'own' THEN 1 WHEN 'link' THEN 2 ELSE 3 END,
				archive_key = CASE WHEN origin = 'mela' THEN key END;
		`); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS recipe_collection_archive ON recipes (collection, archive_key);
		CREATE TRIGGER IF NOT EXISTS recipe_collection_insert AFTER INSERT ON recipes BEGIN
			UPDATE collections SET revision = revision + 1 WHERE id = NEW.collection;
		END;
		CREATE TRIGGER IF NOT EXISTS recipe_collection_update AFTER UPDATE ON recipes BEGIN
			UPDATE collections SET revision = revision + 1 WHERE id IN (OLD.collection, NEW.collection);
		END;
		CREATE TRIGGER IF NOT EXISTS recipe_collection_delete AFTER DELETE ON recipes BEGIN
			UPDATE collections SET revision = revision + 1 WHERE id = OLD.collection;
		END;
	`); err != nil {
		return err
	}
	return tx.Commit()
}
