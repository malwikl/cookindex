package app

import (
	"crypto/rand"
	_ "embed"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/archive_review.html
var archiveReviewTemplate string

type archiveUpload struct {
	mu    sync.Mutex
	timer *time.Timer
	path  string
	name  string
	size  int64
	keys  map[string]bool
}

type archiveUploads struct {
	mu    sync.Mutex
	files map[string]*archiveUpload
}

func (u *archiveUploads) hold(file *archiveUpload) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.files) >= 8 {
		return ""
	}
	if u.files == nil {
		u.files = make(map[string]*archiveUpload)
	}
	token := rand.Text()
	u.files[token] = file
	file.timer = time.AfterFunc(30*time.Minute, func() {
		file.mu.Lock()
		defer file.mu.Unlock()
		u.discard(token, file)
	})
	return token
}

func (u *archiveUploads) lookup(token string) *archiveUpload {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.files[token]
}

// The caller holds the upload's lock.
func (u *archiveUploads) discard(token string, file *archiveUpload) {
	if file.path == "" {
		return
	}
	file.timer.Stop()
	if err := os.Remove(file.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Print(err)
	}
	file.path = ""
	u.mu.Lock()
	delete(u.files, token)
	u.mu.Unlock()
}

type archiveReviewPage struct {
	Token, Filename, NewName, Message         string
	Total, Matched, Added, Missing, Protected int
	Target                                    *collection
	Ready, Suggested, NoMatch                 bool
}

func (a app) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	reader, err := r.MultipartReader()
	if err != nil {
		a.uploadError(w, r, "Choose a .melarecipes archive first.")
		return
	}
	for {
		part, err := reader.NextPart()
		if err != nil {
			a.uploadError(w, r, "Could not read the upload. Choose a Mela archive under 512 MiB.")
			return
		}
		if part.FormName() != "archive" || part.FileName() == "" {
			part.Close()
			continue
		}
		token, err := a.stageArchive(part.FileName(), part)
		if err != nil {
			logMelaImportError("ui", part.FileName(), err)
			a.uploadError(w, r, "Import failed. Check the archive and try again.")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, urlWithQuery("/import/review", url.Values{"token": {token}}), http.StatusSeeOther)
		return
	}
}

func (a app) stageArchive(name string, input io.Reader) (string, error) {
	file, err := os.CreateTemp("", "cookindex-upload-*.melarecipes")
	if err != nil {
		return "", err
	}
	defer file.Close()
	held := false
	defer func() {
		if !held {
			_ = os.Remove(file.Name())
		}
	}()
	size, err := io.Copy(file, io.LimitReader(input, maxUpload+1))
	if err != nil {
		return "", err
	}
	archive, err := openMelaArchive(file, size)
	if err != nil {
		return "", err
	}
	keys, err := inspectMela(archive)
	if err != nil {
		return "", err
	}
	token := a.uploads.hold(&archiveUpload{path: file.Name(), name: name, size: size, keys: keys})
	if token == "" {
		return "", errors.New("too many pending uploads")
	}
	held = true
	return token, nil
}

func (a app) reviewArchive(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	a.showArchiveReview(w, r, q.Get("token"), q.Get("target"), q.Get("name"), "", http.StatusOK)
}

func (a app) showArchiveReview(w http.ResponseWriter, r *http.Request, token, target, name, message string, status int) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	upload := a.uploads.lookup(token)
	if upload == nil {
		http.Error(w, translate(language(r), "This archive upload has expired."), http.StatusNotFound)
		return
	}
	review := archiveReviewPage{Token: token, Filename: upload.name, Total: len(upload.keys), Message: message}
	p := page{ArchiveReview: &review}
	settings(w, r, &p)
	ctx := r.Context()
	var err error
	p.Collections, err = a.collections(ctx)
	if err == nil && target == "" {
		var suggested int64
		suggested, err = a.suggestCollection(ctx, upload.name, upload.keys)
		if suggested != 0 {
			target = strconv.FormatInt(suggested, 10)
			review.Suggested = true
		} else {
			review.NoMatch = true
		}
	}
	if err != nil {
		archiveReviewError(w, r, err)
		return
	}
	var id int64
	switch target {
	case "", "choose":
	case "new":
		review.NewName = strings.TrimSpace(name)
		review.Ready = validCollectionName(review.NewName)
		if !review.Ready {
			review.Message = "Enter a collection name (1–100 characters)."
		}
		for _, c := range p.Collections {
			if strings.EqualFold(c.Name, review.NewName) || strings.EqualFold(c.Label(p.Lang), review.NewName) {
				review.Ready = false
				review.Message = "This collection already exists. Select it from the list."
				break
			}
		}
	default:
		id, _ = strconv.ParseInt(target, 10, 64)
		for _, c := range p.Collections {
			if c.ID == id {
				review.Target = &c
				review.Ready = true
				break
			}
		}
		if !review.Ready {
			review.Message = "Choose a collection."
		}
	}
	if review.Ready {
		plan, err := planMela(ctx, a.db, id, upload.keys)
		if err != nil {
			archiveReviewError(w, r, err)
			return
		}
		review.Matched, review.Added, review.Missing, review.Protected = len(plan.matches), plan.added, len(plan.missing), len(plan.protected)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	renderSharedPage(w, p, "Review archive import", "archive-content")
}

func validCollectionName(name string) bool {
	n := len([]rune(name))
	return n > 0 && n <= 100
}

func (a app) confirmArchive(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, translate(language(r), "Invalid import request."), http.StatusBadRequest)
		return
	}
	values := r.PostForm
	token := values.Get("token")
	upload := a.uploads.lookup(token)
	if upload == nil {
		http.Error(w, translate(language(r), "This archive upload has expired."), http.StatusNotFound)
		return
	}
	upload.mu.Lock()
	defer upload.mu.Unlock()
	if upload.path == "" {
		http.Error(w, translate(language(r), "This archive upload has expired."), http.StatusNotFound)
		return
	}
	if values.Get("action") == "cancel" {
		a.uploads.discard(token, upload)
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	mode := importMode(values.Get("mode"))
	target := importDestination{name: strings.TrimSpace(values.Get("name"))}
	revision, revisionErr := strconv.ParseInt(values.Get("revision"), 10, 64)
	target.revision = &revision
	selected := values.Get("target")
	if selected != "new" {
		target.id, _ = strconv.ParseInt(selected, 10, 64)
	}
	if revisionErr != nil || revision < 0 || !mode.valid() ||
		(selected == "new" && (!validCollectionName(target.name) || mode != importDelta)) ||
		(selected != "new" && target.id <= 0) {
		http.Error(w, translate(language(r), "Invalid import request."), http.StatusBadRequest)
		return
	}
	file, err := os.Open(upload.path)
	if err != nil {
		archiveReviewError(w, r, err)
		return
	}
	defer file.Close()
	archive, err := openMelaArchive(file, upload.size)
	if err != nil {
		archiveReviewError(w, r, err)
		return
	}
	id, count, err := a.applyMela(r.Context(), archive, upload.keys, upload.name, target, mode)
	if errors.Is(err, errImportChanged) {
		a.showArchiveReview(w, r, token, selected, target.name, "The collection changed. Review the import again.", http.StatusConflict)
		return
	}
	if err != nil {
		logMelaImportError("ui", upload.name, err)
		archiveReviewError(w, r, err)
		return
	}
	logMelaImport("ui", upload.name, id, mode, count)
	file.Close()
	a.uploads.discard(token, upload)
	q := url.Values{"collection": {strconv.FormatInt(id, 10)}, "imported": {strconv.Itoa(count)}}
	http.Redirect(w, r, urlWithQuery("/", q), http.StatusSeeOther)
}

func archiveReviewError(w http.ResponseWriter, r *http.Request, err error) {
	log.Print(err)
	http.Error(w, translate(language(r), "Import failed. Check the archive and try again."), http.StatusInternalServerError)
}
