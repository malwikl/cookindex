package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif"
	_ "image/png"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const maxImportPhoto = 4 << 20
const maxDraftPhotos = 8
const draftPhotoLifetime = 30 * time.Minute

const invalidPhotoMessage = "Choose a JPEG, PNG, GIF, or WebP image up to 4 MiB."
const expiredPhotoMessage = "The photo preview expired. Upload an image or save the recipe without a photo."

type cachedDraftPhoto struct {
	data    []byte
	expires time.Time
}

type draftPhotoCache struct {
	mu     sync.Mutex
	photos map[string]cachedDraftPhoto
}

var draftPhotos = draftPhotoCache{photos: make(map[string]cachedDraftPhoto)}

func (c *draftPhotoCache) store(id string, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	c.purgeExpired(now)
	if len(c.photos) >= maxDraftPhotos {
		var oldestID string
		var oldest time.Time
		for key, photo := range c.photos {
			if oldestID == "" || photo.expires.Before(oldest) {
				oldestID, oldest = key, photo.expires
			}
		}
		delete(c.photos, oldestID)
	}
	c.photos[id] = cachedDraftPhoto{data: data, expires: now.Add(draftPhotoLifetime)}
}

func (c *draftPhotoCache) get(id string) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.purgeExpired(time.Now())
	return c.photos[id].data
}

func (c *draftPhotoCache) purgeExpired(now time.Time) {
	for id, photo := range c.photos {
		if !photo.expires.After(now) {
			delete(c.photos, id)
		}
	}
}

func readImportPhoto(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxImportPhoto+1))
	if err != nil || len(data) == 0 || len(data) > maxImportPhoto {
		return nil, errors.New("invalid image size")
	}
	switch http.DetectContentType(data) {
	case "image/jpeg", "image/png", "image/gif":
		config, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 40_000_000 {
			return nil, errors.New("invalid image dimensions")
		}
	case "image/webp":
		// WebP's RIFF header declares the file size and first image chunk.
		if !validWebPHeader(data) {
			return nil, errors.New("invalid WebP header")
		}
	default:
		return nil, errors.New("unsupported image format")
	}
	return data, nil
}

func validWebPHeader(data []byte) bool {
	if len(data) < 30 {
		return false
	}
	size := int64(data[4]) | int64(data[5])<<8 | int64(data[6])<<16 | int64(data[7])<<24
	if size+8 != int64(len(data)) {
		return false
	}
	switch string(data[12:16]) {
	case "VP8 ", "VP8L", "VP8X":
		return true
	}
	return false
}

func fetchDraftPhoto(ctx context.Context, pageURL, imageURL string) []byte {
	if imageURL == "" {
		return nil
	}
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	link, err := base.Parse(imageURL)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := fetchRecipeResource(ctx, link.String(), "image/jpeg, image/png, image/gif, image/webp", recipeClient)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	photo, _ := readImportPhoto(resp.Body)
	return photo
}

func (a app) draftPhoto(w http.ResponseWriter, r *http.Request) {
	photo := draftPhotos.get(r.PathValue("id"))
	if len(photo) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(photo))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(photo)
}

func parseLinkSaveForm(w http.ResponseWriter, r *http.Request) error {
	return parseRecipeForm(w, r, maxImportPhoto)
}

func parseRecipeForm(w http.ResponseWriter, r *http.Request, maxPhotos int64) error {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if kind != "multipart/form-data" {
		r.Body = http.MaxBytesReader(w, r.Body, maxLinkForm)
		return r.ParseForm()
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxPhotos+maxLinkForm+(32<<10))
	if err := r.ParseMultipartForm(maxLinkForm); err != nil {
		return err
	}
	size := 0
	for name, values := range r.PostForm {
		for _, value := range values {
			size += len(name) + len(value)
		}
	}
	if size > maxLinkForm {
		r.MultipartForm.RemoveAll()
		return errors.New("recipe fields too large")
	}
	return nil
}

type editorPhotoView struct {
	Lang, URL   string
	Found, Omit bool
}

func editorPhoto(form *linkImportPage, lang string) editorPhotoView {
	view := editorPhotoView{Lang: lang, Found: form.PhotoID != "", Omit: form.OmitPhoto}
	if view.Found && len(draftPhotos.get(form.PhotoID)) != 0 {
		view.URL = "/import/link/photo/" + form.PhotoID
	}
	return view
}

func selectedImportPhoto(r *http.Request, form linkImportPage) ([]byte, string) {
	if r.MultipartForm != nil && len(r.MultipartForm.File["photo"]) != 0 {
		files := r.MultipartForm.File["photo"]
		if len(files) != 1 || files[0].Size > maxImportPhoto {
			return nil, invalidPhotoMessage
		}
		if strings.TrimSpace(files[0].Filename) != "" {
			file, err := files[0].Open()
			if err != nil {
				return nil, invalidPhotoMessage
			}
			defer file.Close()
			data, err := readImportPhoto(file)
			if err != nil {
				return nil, invalidPhotoMessage
			}
			return data, ""
		}
	}
	if form.PhotoID != "" && !form.OmitPhoto {
		if data := draftPhotos.get(form.PhotoID); len(data) != 0 {
			return data, ""
		}
		return nil, expiredPhotoMessage
	}
	return nil, ""
}
