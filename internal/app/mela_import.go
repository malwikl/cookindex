package app

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"path/filepath"
	"sort"
	"strings"
)

type importMode string

const (
	importReplace   importMode = "replace"
	importOverwrite importMode = "overwrite"
	importDelta     importMode = "delta"
)

func (m importMode) valid() bool {
	return m == importReplace || m == importOverwrite || m == importDelta
}

type archiveRecipe struct {
	key    string
	data   map[string]json.RawMessage
	photos [][]byte
}

func openMelaArchive(source io.ReaderAt, size int64) (*zip.Reader, error) {
	if size > maxUpload {
		return nil, errors.New("archive exceeds 512 MiB")
	}
	archive, err := zip.NewReader(source, size)
	if err != nil {
		return nil, errors.New("choose a valid Mela .melarecipes archive")
	}
	return archive, nil
}

func archiveRecipeKey(id string, occurrence int) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d", id, occurrence)))
	return hex.EncodeToString(digest[:16])
}

func readMelaArchive(archive *zip.Reader, visit func(archiveRecipe) error) error {
	var expanded uint64
	seen := make(map[string]int)
	for _, member := range archive.File {
		if member.FileInfo().IsDir() || strings.HasPrefix(member.Name, "__MACOSX/") || !strings.HasSuffix(strings.ToLower(member.Name), ".melarecipe") {
			continue
		}
		if member.UncompressedSize64 > maxRecipe || expanded+member.UncompressedSize64 > maxExpanded {
			return errors.New("expanded archive exceeds the import limits")
		}
		expanded += member.UncompressedSize64
		reader, err := member.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(reader, maxRecipe+1))
		reader.Close()
		if err != nil || len(data) > maxRecipe {
			return fmt.Errorf("could not read %q", member.Name)
		}
		var incoming archiveRecipe
		var header struct {
			ID, Title string
			Images    []string
		}
		if json.Unmarshal(data, &incoming.data) != nil || json.Unmarshal(data, &header) != nil || strings.TrimSpace(header.Title) == "" {
			return fmt.Errorf("invalid recipe %q", member.Name)
		}
		id := header.ID
		if id == "" {
			id = member.Name
		}
		seen[id]++
		incoming.key = archiveRecipeKey(id, seen[id])
		for name := range incoming.data {
			if strings.EqualFold(name, "images") {
				delete(incoming.data, name)
			}
		}
		for _, encoded := range header.Images {
			if encoded == "" {
				continue
			}
			photo, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				return fmt.Errorf("invalid photo in %q", member.Name)
			}
			incoming.photos = append(incoming.photos, photo)
		}
		if err := visit(incoming); err != nil {
			return err
		}
	}
	if len(seen) == 0 {
		return errors.New("the archive contains no .melarecipe files")
	}
	return nil
}

func inspectMela(archive *zip.Reader) (map[string]bool, error) {
	keys := make(map[string]bool)
	err := readMelaArchive(archive, func(recipe archiveRecipe) error {
		keys[recipe.key] = true
		return nil
	})
	return keys, err
}

type archivePlan struct {
	matches   map[string]string
	missing   []string
	protected map[string]bool
	added     int
}

type archiveQuery interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func recipeArchiveKey(key, saved, origin string) string {
	if saved == "" && origin != "mela" {
		// CookIndex exports a local or link recipe without a Mela ID using its key.
		return archiveRecipeKey(key, 1)
	}
	return saved
}

func planMela(ctx context.Context, db archiveQuery, id int64, keys map[string]bool) (archivePlan, error) {
	plan := archivePlan{matches: make(map[string]string), protected: make(map[string]bool), added: len(keys)}
	if id == 0 {
		return plan, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT key, COALESCE(archive_key, ''), origin, collection FROM recipes
		WHERE collection = ? OR (? = 3 AND collection = 1 AND origin = 'own')
		ORDER BY archive_key IS NULL, key`, id, id)
	if err != nil {
		return plan, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, saved, origin string
		var collectionID int64
		if err := rows.Scan(&key, &saved, &origin, &collectionID); err != nil {
			return plan, err
		}
		if collectionID != id {
			// Earlier versions kept edited Mela recipes outside the refresh.
			if keys[key] && plan.matches[key] == "" {
				plan.protected[key] = true
			}
			continue
		}
		identity := recipeArchiveKey(key, saved, origin)
		if keys[identity] && plan.matches[identity] == "" {
			plan.matches[identity] = key
			delete(plan.protected, identity)
		} else {
			plan.missing = append(plan.missing, key)
		}
	}
	plan.added -= len(plan.matches) + len(plan.protected)
	return plan, rows.Err()
}

func (a app) suggestCollection(ctx context.Context, name string, keys map[string]bool) (int64, error) {
	signature := archiveSignature(keys)
	rows, err := a.db.QueryContext(ctx, `SELECT recipes.key, COALESCE(archive_key, ''), origin, recipes.collection,
		COALESCE((SELECT MAX(CASE WHEN signature = ? THEN 2 ELSE 1 END) FROM collection_archives
			WHERE collection = recipes.collection AND name = ? AND signature IN ('', ?)), 0)
		FROM recipes`, signature, archiveName(name), signature)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	candidates := make(map[int64]int)
	for rows.Next() {
		var key, saved, origin string
		var id int64
		var rank int
		if err := rows.Scan(&key, &saved, &origin, &id, &rank); err != nil {
			return 0, err
		}
		if keys[recipeArchiveKey(key, saved, origin)] {
			candidates[id] = rank
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var suggested int64
	best := -1
	for id, rank := range candidates {
		if rank > best {
			best, suggested = rank, id
		} else if rank == best {
			suggested = 0
		}
	}
	return suggested, nil
}

func archiveName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func archiveSignature(keys map[string]bool) string {
	sorted := make([]string, 0, len(keys))
	for key := range keys {
		sorted = append(sorted, key)
	}
	sort.Strings(sorted)
	digest := sha256.Sum256([]byte(strings.Join(sorted, "")))
	return hex.EncodeToString(digest[:])
}

func automaticCollectionName(name string) string {
	base := strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
	if base == "" {
		return "Imported recipes"
	}
	if characters := []rune(base); len(characters) > 90 {
		return string(characters[:90])
	}
	return base
}

type importDestination struct {
	id        int64
	name      string
	revision  *int64
	automatic bool
}

var errImportChanged = errors.New("import destination changed")

func (a app) applyMela(ctx context.Context, archive *zip.Reader, keys map[string]bool, name string, target importDestination, mode importMode) (int64, int, error) {
	if !mode.valid() {
		return 0, 0, errors.New("invalid archive import mode")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	id := target.id
	if id == 0 {
		switch {
		case target.automatic || target.revision != nil:
			id, err = createImportCollection(ctx, tx, target)
		default:
			id, err = ensureCollection(ctx, tx, target.name)
		}
		if err != nil {
			return 0, 0, err
		}
	} else if target.revision != nil {
		var revision int64
		err := tx.QueryRowContext(ctx, "SELECT revision FROM collections WHERE id = ?", id).Scan(&revision)
		if errors.Is(err, sql.ErrNoRows) || err == nil && revision != *target.revision {
			return 0, 0, errImportChanged
		}
		if err != nil {
			return 0, 0, err
		}
	}
	plan, err := planMela(ctx, tx, id, keys)
	if err != nil {
		return 0, 0, err
	}
	count, visited := 0, 0
	err = readMelaArchive(archive, func(incoming archiveRecipe) error {
		visited++
		if !keys[incoming.key] {
			return errImportChanged
		}
		key := plan.matches[incoming.key]
		if plan.protected[incoming.key] || key != "" && mode == importDelta {
			return nil
		}
		if err := saveArchiveRecipe(ctx, tx, id, key, incoming); err != nil {
			return err
		}
		count++
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	if visited != len(keys) {
		return 0, 0, errImportChanged
	}
	if mode == importReplace {
		for _, key := range plan.missing {
			for _, statement := range []string{
				"DELETE FROM photos WHERE recipe = ?", "DELETE FROM cookbook_recipes WHERE recipe = ?", "DELETE FROM recipes WHERE key = ?",
			} {
				if _, err := tx.ExecContext(ctx, statement, key); err != nil {
					return 0, 0, err
				}
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO collection_archives (name, collection) VALUES (?, ?)
		ON CONFLICT DO NOTHING`, archiveName(name), id); err != nil {
		return 0, 0, err
	}
	if target.automatic && target.id == 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO collection_archives (name, collection, signature) VALUES (?, ?, ?)
			ON CONFLICT DO NOTHING`, archiveName(name), id, archiveSignature(keys)); err != nil {
			return 0, 0, err
		}
	}
	return id, count, tx.Commit()
}

func createImportCollection(ctx context.Context, tx *sql.Tx, target importDestination) (int64, error) {
	name := target.name
	for suffix := 2; ; suffix++ {
		result, err := tx.ExecContext(ctx, "INSERT INTO collections (name) VALUES (?) ON CONFLICT(name) DO NOTHING", name)
		if err != nil {
			return 0, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		if n != 0 {
			return result.LastInsertId()
		}
		if !target.automatic {
			return 0, errImportChanged
		}
		name = fmt.Sprintf("%s (%d)", target.name, suffix)
	}
}

func saveArchiveRecipe(ctx context.Context, tx *sql.Tx, id int64, key string, incoming archiveRecipe) error {
	if key != "" {
		var existing map[string]json.RawMessage
		var data []byte
		if err := tx.QueryRowContext(ctx, "SELECT data FROM recipes WHERE key = ?", key).Scan(&data); err != nil {
			return err
		}
		if err := json.Unmarshal(data, &existing); err != nil {
			return err
		}
		for name := range incoming.data {
			if strings.EqualFold(name, "categories") {
				delete(incoming.data, name)
			}
		}
		for name, categories := range existing {
			if strings.EqualFold(name, "categories") {
				incoming.data[name] = categories
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM photos WHERE recipe = ?", key); err != nil {
			return err
		}
	}
	metadata, err := json.Marshal(incoming.data)
	if err != nil {
		return err
	}
	if key == "" {
		key = incoming.key
		if id != melaCollection {
			key = fmt.Sprintf("collection-%d-%s", id, key)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO recipes (key, data, photos, origin, collection, archive_key)
			VALUES (?, ?, ?, 'mela', ?, ?)`, key, metadata, len(incoming.photos), id, incoming.key)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE recipes SET data = ?, photos = ?, archive_key = ? WHERE key = ?`,
			metadata, len(incoming.photos), incoming.key, key)
	}
	if err != nil {
		return err
	}
	for position, photo := range incoming.photos {
		if _, err := tx.ExecContext(ctx, "INSERT INTO photos VALUES (?, ?, ?)", key, position+1, photo); err != nil {
			return err
		}
	}
	return nil
}

func (a app) importMela(ctx context.Context, source, name string, file io.ReaderAt, size int64, target importDestination, mode importMode) (int, error) {
	archive, err := openMelaArchive(file, size)
	if err == nil {
		var keys map[string]bool
		keys, err = inspectMela(archive)
		if err == nil && target.id == 0 && target.name == "" {
			target.id, err = a.suggestCollection(ctx, name, keys)
			target.name = automaticCollectionName(name)
			target.automatic = true
		}
		if err == nil {
			var id int64
			var count int
			id, count, err = a.applyMela(ctx, archive, keys, name, target, mode)
			if err == nil {
				logMelaImport(source, name, id, mode, count)
				return count, nil
			}
		}
	}
	logMelaImportError(source, name, err)
	return 0, err
}

func logMelaImport(source, name string, id int64, mode importMode, count int) {
	log.Printf("Mela import source=%s archive=%q status=success collection=%d mode=%s recipes=%d", source, name, id, mode, count)
}

func logMelaImportError(source, archive string, err error) {
	log.Printf("Mela import source=%s archive=%q status=failed error=%q", source, archive, err.Error())
}
