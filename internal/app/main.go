package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"image/jpeg"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gen2brain/h265/heic"
	"github.com/malwikl/authkit"
	_ "modernc.org/sqlite"
)

//go:embed web/index.html
var markup string

//go:embed web/about.html
var aboutTemplate string

// Set by the Go linker in Docker and release builds.
var (
	buildVersion = "dev"
	buildNumber  = ""
	buildTime    = ""
)

type buildInfo struct {
	Version, Number, Time string
}

//go:embed web/style.css
var css string

//go:embed web/tokens.css
var tokensCSS string

//go:embed web/epilogue.woff2
var epilogue []byte

//go:embed web/cook.js
var cookJS string

//go:embed web/timer.js
var timerJS string

//go:embed web/menu.js
var menuJS string

//go:embed web/editor.js
var editorJS string

//go:embed web/browse.js
var browseJS string

const maxUpload = 512 << 20
const maxRecipe = 32 << 20
const maxExpanded = 1 << 30

type recipe struct {
	Title        string   `json:"title"`
	Text         string   `json:"text"`
	Ingredients  string   `json:"ingredients"`
	Instructions string   `json:"instructions"`
	Notes        string   `json:"notes"`
	Nutrition    string   `json:"nutrition"`
	Yield        string   `json:"yield"`
	PrepTime     string   `json:"prepTime"`
	CookTime     string   `json:"cookTime"`
	TotalTime    string   `json:"totalTime"`
	Link         string   `json:"link"`
	Language     string   `json:"language"`
	Date         float64  `json:"date"`
	Favorite     bool     `json:"favorite"`
	WantToCook   bool     `json:"wantToCook"`
	Categories   []string `json:"categories"`
}

type entry struct {
	recipe
	Key    string
	Photos int
	Origin string
}

type page struct {
	Entries                                  []entry
	Selected                                 *entry
	Categories                               []string
	Query, Category, Filter, Error, Imported string
	Lang, LanguageChoice, Theme, UnitChoice  string
	Cooking, Grouped, CanGroup, Offline      bool
	AuthEnabled                              bool
	Adapt                                    adaptation
	Groups                                   []categoryGroup
	LinkImport                               *linkImportPage
	FolderImport                             *folderImportStatus
	About                                    *buildInfo
	Origin                                   string
	CookbookID                               string
	Cookbooks                                *cookbookPage
	Cookbook                                 *cookbook
}

type app struct {
	db           *sql.DB
	authEnabled  bool
	folderImport *atomic.Uint64
}

var views = template.Must(template.New("layout").Funcs(template.FuncMap{
	"sections":           recipeSections,
	"categoryLines":      func(categories []string) string { return strings.Join(categories, "\n") },
	"editorPhoto":        editorPhoto,
	"ingredientSections": ingredientSections,
	"step":               formatStep,
	"instructions":       instructionSections,
	"durationParts":      durationParts,
	"instructionText":    func(text, lang string) struct{ Text, Lang string } { return struct{ Text, Lang string }{text, lang} },
	"source":             sourceName,
	"ingredient":         formatIngredient,
	"t":                  translate,
	"added":              addedDate,
	"photoNumbers": func(n int) []int {
		numbers := make([]int, n)
		for i := range numbers {
			numbers[i] = i + 1
		}
		return numbers
	},
}).Parse(markup + importTemplate + aboutTemplate + cookbookTemplate))

func Run() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	path := flag.String("db", "recipes.db", "SQLite database path")
	importPath := flag.String("import", "", "replace Mela recipes from an archive and exit")
	importDir := flag.String("import-dir", os.Getenv("COOKINDEX_IMPORT_DIR"), "watch a directory for Mela archives")
	flag.Parse()

	db, err := sql.Open("sqlite", *path)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	err = initializeDB(db)
	if err != nil {
		log.Fatal(err)
	}
	a := app{db: db}
	if *importDir != "" {
		a.folderImport = new(atomic.Uint64)
	}
	if *importPath != "" {
		file, err := os.Open(*importPath)
		if err != nil {
			log.Fatal(err)
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			log.Fatal(err)
		}
		count, err := a.replace(context.Background(), file, info.Size())
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("Imported %d recipes", count)
		return
	}

	mode := authkit.Mode(strings.ToLower(strings.TrimSpace(os.Getenv("COOKINDEX_AUTH_MODE"))))
	if mode == "" {
		mode = authkit.ModeNone
	}
	secureCookies, _ := strconv.ParseBool(os.Getenv("COOKINDEX_AUTH_SECURE_COOKIES"))
	origins := splitList(os.Getenv("COOKINDEX_AUTH_ORIGINS"))
	if len(origins) == 0 {
		origins = []string{"http://localhost:8080", "http://127.0.0.1:8080"}
	}
	var authStore authkit.Store
	if mode != authkit.ModeNone {
		store, err := authkit.NewSQLiteStore(db)
		if err != nil {
			log.Fatal(err)
		}
		authStore = store
	}
	const homeURL = "/"
	authConfig := authkit.Config{
		Mode: mode, DisplayName: "CookIndex", ReturnURL: homeURL, RPID: strings.TrimSpace(os.Getenv("COOKINDEX_AUTH_RP_ID")),
		Origins: origins, BootstrapCode: os.Getenv("COOKINDEX_AUTH_BOOTSTRAP_CODE"), SecureCookies: secureCookies,
		OIDCIssuer: os.Getenv("COOKINDEX_OPENIDCONNECT_ISSUER"), OIDCClientID: os.Getenv("COOKINDEX_OPENIDCONNECT_CLIENT_ID"),
		OIDCSecret: os.Getenv("COOKINDEX_OPENIDCONNECT_CLIENT_SECRET"), OIDCRedirect: os.Getenv("COOKINDEX_OPENIDCONNECT_REDIRECT_URL"),
	}
	oidcAccess := strings.ToLower(strings.TrimSpace(os.Getenv("COOKINDEX_OPENIDCONNECT_ACCESS")))
	oidcGroupList := strings.TrimSpace(os.Getenv("COOKINDEX_OPENIDCONNECT_REQUIRED_GROUPS"))
	oidcGroups := splitList(oidcGroupList)
	if mode == authkit.ModeOpenIDConnect && oidcGroupList != "" && len(oidcGroups) == 0 {
		log.Fatal("COOKINDEX_OPENIDCONNECT_REQUIRED_GROUPS must contain at least one group name when set")
	}
	authConfig.OIDCAccess = oidcAccess
	authConfig.OIDCRequiredGroups = oidcGroups
	provider, err := authkit.New(authConfig, authStore)
	if err != nil {
		log.Fatal(err)
	}
	a.authEnabled = mode != authkit.ModeNone

	mux := http.NewServeMux()
	if mode != authkit.ModeNone {
		authUI := map[string]http.Handler{
			"en": authkit.UIHandler(authkit.UIConfig{ApplicationName: "CookIndex", ReturnURL: homeURL, ReturnLabel: "Back to recipes"}),
			"de": authkit.UIHandler(authkit.UIConfig{ApplicationName: "CookIndex", ReturnURL: homeURL, ReturnLabel: "Zur Rezeptsammlung"}),
		}
		mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
			request := r.Clone(r.Context())
			lang := language(r)
			request.Header.Set("Accept-Language", lang)
			w.Header().Add("Vary", "Cookie")
			authUI[lang].ServeHTTP(w, request)
		})
		mux.Handle("/auth/", provider.Handler())
	}
	if mode == authkit.ModeNone {
		a.registerPWA(mux)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("GET /{$}", a.browse)
	mux.HandleFunc("GET /cookbooks", a.cookbooks)
	mux.HandleFunc("POST /cookbooks", a.changeCookbooks)
	mux.HandleFunc("GET /about", func(w http.ResponseWriter, r *http.Request) {
		if applyPreferences(w, r) {
			return
		}
		p := page{About: &buildInfo{Version: buildVersion, Number: buildNumber, Time: buildTime}}
		settings(w, r, &p)
		render(w, p)
	})
	mux.HandleFunc("GET /recipes/new", a.newRecipe)
	mux.HandleFunc("GET /recipes/{key}", a.browse)
	mux.HandleFunc("GET /recipes/{key}/edit", a.editRecipe)
	mux.HandleFunc("POST /recipes/{key}/edit", a.editRecipe)
	mux.HandleFunc("GET /recipes/{key}/delete", a.deleteRecipe)
	mux.HandleFunc("POST /recipes/{key}/delete", a.deleteRecipe)
	mux.HandleFunc("GET /recipes/{key}/export", a.exportRecipe)
	mux.HandleFunc("GET /export", a.exportCollection)
	mux.HandleFunc("GET /editor.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, editorJS)
	})
	mux.HandleFunc("GET /cook/{key}", a.browse)
	mux.HandleFunc("GET /photos/{key}/{position}", a.photo)
	mux.HandleFunc("POST /import", a.upload)
	mux.HandleFunc("GET /import/status", a.importStatus)
	mux.HandleFunc("GET /import/link", a.linkImport)
	mux.HandleFunc("GET /import/link/photo/{id}", a.draftPhoto)
	mux.HandleFunc("POST /import/link", a.linkExtract)
	mux.HandleFunc("POST /import/link/save", a.linkSave)
	mux.HandleFunc("GET /timer.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, timerJS)
	})
	mux.HandleFunc("GET /menu.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, menuJS)
	})
	mux.HandleFunc("GET /browse.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, browseJS)
	})
	mux.HandleFunc("GET /cook.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, cookJS)
	})
	mux.HandleFunc("GET /tokens.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, tokensCSS)
	})
	mux.HandleFunc("GET /epilogue.woff2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "font/woff2")
		w.Write(epilogue)
	})
	mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, css)
	})
	protection := http.NewCrossOriginProtection()
	var handler http.Handler = mux
	if mode != authkit.ModeNone {
		gate := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/healthz" || r.URL.Path == "/auth" || strings.HasPrefix(r.URL.Path, "/auth/") {
				mux.ServeHTTP(w, r)
				return
			}
			provider.Require(mux).ServeHTTP(w, r)
		})
		handler = gate
	}
	server := http.Server{Addr: *addr, Handler: protection.Handler(handler), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	importDone := make(chan struct{})
	go func() {
		defer close(importDone)
		if *importDir != "" {
			a.watchImportFolder(ctx, *importDir)
		}
	}()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("Shut down HTTP server: %v", err)
			_ = server.Close()
		}
	}()
	log.Printf("Listening on http://%s", *addr)
	serveErr := server.ListenAndServe()
	stop()
	<-shutdownDone
	<-importDone
	if !errors.Is(serveErr, http.ErrServerClosed) {
		log.Print(serveErr)
		_ = db.Close()
		os.Exit(1)
	}
}

func splitList(value string) []string {
	var values []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			values = append(values, part)
		}
	}
	return values
}

func (a app) replace(ctx context.Context, source io.ReaderAt, size int64) (int, error) {
	if size > maxUpload {
		return 0, errors.New("archive exceeds 512 MiB")
	}
	archive, err := zip.NewReader(source, size)
	if err != nil {
		return 0, errors.New("choose a valid Mela .melarecipes archive")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for _, statement := range []string{
		"DELETE FROM photos WHERE recipe IN (SELECT key FROM recipes WHERE origin = 'mela')",
		"DELETE FROM recipes WHERE origin = 'mela'",
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return 0, err
		}
	}
	var expanded uint64
	count := 0
	seen := make(map[string]int)
	for _, member := range archive.File {
		if member.FileInfo().IsDir() || strings.HasPrefix(member.Name, "__MACOSX/") || !strings.HasSuffix(strings.ToLower(member.Name), ".melarecipe") {
			continue
		}
		if member.UncompressedSize64 > maxRecipe || expanded+member.UncompressedSize64 > maxExpanded {
			return 0, errors.New("expanded archive exceeds the import limits")
		}
		expanded += member.UncompressedSize64
		reader, err := member.Open()
		if err != nil {
			return 0, err
		}
		data, err := io.ReadAll(io.LimitReader(reader, maxRecipe+1))
		reader.Close()
		if err != nil || len(data) > maxRecipe {
			return 0, fmt.Errorf("could not read %q", member.Name)
		}
		var fields map[string]json.RawMessage
		var header struct {
			ID string
			recipe
			Images []string
		}
		if json.Unmarshal(data, &fields) != nil || json.Unmarshal(data, &header) != nil || strings.TrimSpace(header.Title) == "" {
			return 0, fmt.Errorf("invalid recipe %q", member.Name)
		}
		identity := header.ID
		if identity == "" {
			identity = member.Name
		}
		seen[identity]++
		digest := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d", identity, seen[identity])))
		key := hex.EncodeToString(digest[:16])
		for name := range fields {
			if strings.EqualFold(name, "images") {
				delete(fields, name)
			}
		}
		metadata, err := json.Marshal(fields)
		if err != nil {
			return 0, err
		}
		photoCount := 0
		for _, encoded := range header.Images {
			if encoded != "" {
				photoCount++
			}
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO recipes (key, data, photos) VALUES (?, ?, ?)
			ON CONFLICT(key) DO NOTHING`, key, metadata, photoCount)
		if err != nil {
			return 0, err
		}
		inserted, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		position := 0
		for _, encoded := range header.Images {
			if encoded == "" {
				continue
			}
			data, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				return 0, fmt.Errorf("invalid photo in %q", member.Name)
			}
			position++
			if inserted == 1 {
				if _, err := tx.ExecContext(ctx, "INSERT INTO photos VALUES (?, ?, ?)", key, position, data); err != nil {
					return 0, err
				}
			}
		}
		count += int(inserted)
	}
	if len(seen) == 0 {
		return 0, errors.New("the archive contains no .melarecipe files")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cookbook_recipes
		WHERE NOT EXISTS (SELECT 1 FROM recipes WHERE key = cookbook_recipes.recipe)`); err != nil {
		return 0, err
	}
	return count, tx.Commit()
}

func (a app) importMela(ctx context.Context, source, archive string, file io.ReaderAt, size int64) (int, error) {
	count, err := a.replace(ctx, file, size)
	if err != nil {
		logMelaImportError(source, archive, err)
	} else {
		log.Printf("Mela import source=%s archive=%q status=success recipes=%d", source, archive, count)
	}
	return count, err
}

func logMelaImportError(source, archive string, err error) {
	log.Printf("Mela import source=%s archive=%q status=failed error=%q", source, archive, err.Error())
}

func (a app) browse(w http.ResponseWriter, r *http.Request) {
	if applyPreferences(w, r) {
		return
	}
	q := r.URL.Query()
	p := page{Query: q.Get("q"), Category: q.Get("category"), Filter: q.Get("filter"), Imported: q.Get("imported"), Cooking: strings.HasPrefix(r.URL.Path, "/cook/"), Grouped: q.Get("group") == "on" || q.Get("group") == "" && preference(r, "grouping", "on") == "on", AuthEnabled: a.authEnabled}
	switch q.Get("origin") {
	case "own", "link", "mela":
		p.Origin = q.Get("origin")
	}
	p.CookbookID = q.Get("cookbook")
	settings(w, r, &p)
	p.Offline = q.Get("offline-copy") == "1" && r.PathValue("key") != ""
	if a.folderImport != nil {
		status := a.folderImportStatus()
		if status.Active {
			w.Header().Set("Cache-Control", "no-store")
			if p.Offline {
				http.Error(w, translate(p.Lang, "Importing recipes…"), http.StatusServiceUnavailable)
				return
			}
			p.FolderImport = &status
			render(w, p)
			return
		}
		if !p.Offline {
			p.FolderImport = &status
		}
	}
	p.Adapt, p.UnitChoice = recipeAdaptation(q, p.Lang, r.Header.Get("Accept-Language"))
	load := a.load
	if p.Offline {
		load = a.loadOfflineRecipe
	}
	if err := load(r.Context(), &p, r.PathValue("key")); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		log.Print(err)
		http.Error(w, translate(p.Lang, "Could not read the recipe collection"), http.StatusInternalServerError)
		return
	}
	if r.PathValue("key") != "" && p.Selected == nil {
		http.Error(w, translate(p.Lang, "Recipe not found"), http.StatusNotFound)
		return
	}
	if p.Selected != nil && p.Selected.Origin == "link" && p.UnitChoice == "" {
		p.Adapt.Units = ""
	}
	render(w, p)
}

func (a app) loadOfflineRecipe(ctx context.Context, p *page, key string) error {
	var data []byte
	selected := entry{Key: key}
	err := a.db.QueryRowContext(ctx, "SELECT data, origin FROM recipes WHERE key = ?", key).Scan(&data, &selected.Origin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &selected.recipe); err != nil {
		return err
	}
	p.Selected = &selected
	return nil
}

func (a app) load(ctx context.Context, p *page, key string) error {
	var membership map[string]int64
	if p.CookbookID != "" {
		book, members, err := a.readCookbook(ctx, p.CookbookID)
		if err != nil {
			return err
		}
		p.Cookbook, membership = &book, members
	}
	rows, err := a.db.QueryContext(ctx, "SELECT key, data, photos, origin FROM recipes")
	if err != nil {
		return err
	}
	defer rows.Close()
	categories := make(map[string]bool)
	terms := strings.Fields(strings.ToLower(p.Query))
	for rows.Next() {
		var e entry
		var data []byte
		if err := rows.Scan(&e.Key, &data, &e.Photos, &e.Origin); err != nil {
			return err
		}
		if err := json.Unmarshal(data, &e.recipe); err != nil {
			return err
		}
		if e.Key == key {
			p.Selected = &e
		}
		if p.Cookbook != nil {
			if _, ok := membership[e.Key]; !ok {
				continue
			}
		}
		if p.Origin != "" && e.Origin != p.Origin {
			continue
		}
		matchesCategory := p.Category == ""
		uncategorized := true
		for _, category := range e.Categories {
			if strings.TrimSpace(category) == "" {
				continue
			}
			uncategorized = false
			categories[category] = true
			matchesCategory = matchesCategory || p.Category == category
		}
		if !matchesCategory || (p.Filter == "uncategorized" && !uncategorized) || (p.Filter == "favorites" && !e.Favorite) || (p.Filter == "want" && !e.WantToCook) {
			continue
		}
		searchable := strings.ToLower(strings.Join([]string{e.Title, e.Text, e.Ingredients, e.Instructions, e.Notes, e.Nutrition, strings.Join(e.Categories, " ")}, "\n"))
		matches := true
		for _, term := range terms {
			if !strings.Contains(searchable, term) {
				matches = false
				break
			}
		}
		if matches {
			p.Entries = append(p.Entries, e)
		}
	}
	for category := range categories {
		p.Categories = append(p.Categories, category)
	}
	sort.Strings(p.Categories)
	sort.Slice(p.Entries, func(i, j int) bool {
		if p.Filter == "recent" && p.Entries[i].Date != p.Entries[j].Date {
			return p.Entries[i].Date > p.Entries[j].Date
		}
		left, right := strings.ToLower(p.Entries[i].Title), strings.ToLower(p.Entries[j].Title)
		if left == right {
			return p.Entries[i].Key < p.Entries[j].Key
		}
		return left < right
	})
	if p.Cookbook != nil {
		p.CanGroup = true
		sections := map[int64]int{0: 0}
		p.Groups = []categoryGroup{{Name: translate(p.Lang, "Unsectioned")}}
		for _, section := range p.Cookbook.Sections {
			sections[section.ID] = len(p.Groups)
			p.Groups = append(p.Groups, categoryGroup{Name: section.Name})
		}
		for _, e := range p.Entries {
			index := sections[membership[e.Key]]
			p.Groups[index].Recipes = append(p.Groups[index].Recipes, e)
		}
	} else if p.Grouped && len(p.Entries) > 1 && p.Category == "" && p.Filter != "recent" && p.Filter != "uncategorized" {
		p.Groups = groupRecipes(p.Entries, p.Categories, translate(p.Lang, "Uncategorized"))
		for _, group := range p.Groups {
			if len(group.Recipes) < len(p.Entries) {
				p.CanGroup = len(p.Groups) > 1
				break
			}
		}
	}
	return rows.Err()
}

func (a app) photo(w http.ResponseWriter, r *http.Request) {
	var data []byte
	err := a.db.QueryRowContext(r.Context(), "SELECT data FROM photos WHERE recipe = ? AND position = ?", r.PathValue("key"), r.PathValue("position")).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Print(err)
		http.Error(w, translate(language(r), "Could not read the photo"), http.StatusInternalServerError)
		return
	}
	kind := http.DetectContentType(data)
	if !strings.HasPrefix(kind, "image/") {
		if len(data) >= 12 && string(data[4:8]) == "ftyp" && strings.Contains(" heic heix mif1 msf1 ", " "+string(data[8:12])+" ") {
			kind = "image/heic"
			// Preserve the imported bytes while serving a browser-compatible preview.
			if image, err := heic.Decode(bytes.NewReader(data), heic.Options{AutoRotate: true, FrameSizeLimit: 20_000_000}); err == nil {
				var encoded bytes.Buffer
				if jpeg.Encode(&encoded, image, &jpeg.Options{Quality: 88}) == nil {
					kind, data = "image/jpeg", encoded.Bytes()
				}
			}
		} else {
			http.NotFound(w, r)
			return
		}
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(data)
}

func (a app) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		logMelaImportError("ui", "", fmt.Errorf("read upload: %w", err))
		a.uploadError(w, r, "Could not read the upload. Choose a Mela archive under 512 MiB.")
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("archive")
	if err != nil {
		logMelaImportError("ui", "", fmt.Errorf("open uploaded archive: %w", err))
		a.uploadError(w, r, "Choose a .melarecipes archive first.")
		return
	}
	defer file.Close()
	count, err := a.importMela(r.Context(), "ui", header.Filename, file, header.Size)
	if err != nil {
		a.uploadError(w, r, "Import failed. Check the archive and try again.")
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/?imported=%d", count), http.StatusSeeOther)
}

func (a app) uploadError(w http.ResponseWriter, r *http.Request, message string) {
	p := page{Error: message}
	settings(w, r, &p)
	p.Error = translate(p.Lang, message)
	if err := a.load(r.Context(), &p, ""); err != nil {
		log.Print(err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	render(w, p)
}

func render(w http.ResponseWriter, p page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := views.Execute(w, p); err != nil {
		log.Print(err)
	}
}
