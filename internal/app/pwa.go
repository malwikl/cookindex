package app

import (
	"embed"
	"log"
	"net/http"

	"github.com/malwikl/uikittest/ui"
)

//go:embed web/pwa/*
var pwaAssets embed.FS

const (
	faviconPath   = "/favicon.ico"
	touchIconPath = "/apple-touch-icon.png"
)

func (a app) registerPWA(mux *http.ServeMux) {
	registerPWAAsset(mux, faviconPath, "favicon.ico", "image/vnd.microsoft.icon")
	registerPWAAsset(mux, touchIconPath, "apple-touch-icon.png", "image/png")
	registerPWAAsset(mux, "/app-192.png", "app-192.png", "image/png")
	registerPWAAsset(mux, "/app-512.png", "app-512.png", "image/png")
	if a.authEnabled {
		return
	}

	mux.HandleFunc("GET /offline", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		p := page{Lang: "en", Material: preference(r, "material", "0", "1", "2")}
		w.Header().Add("Vary", "Cookie")
		err := sharedRenderer.Render(w, cookIndexPage(ui.Page{
			MoreTranslucent: p.materialValue() == "0", Opaque: p.materialValue() == "2",
			Language: "en", Theme: preference(r, "theme", "light", "dark"), App: "CookIndex", Title: "Offline recipes",
			Section: "collection", Main: true, Narrow: true, OfflineHome: true,
			Tabs:    sharedTabs("en", "collection"),
			Content: "offline-content", ViewActions: &ui.ViewActions{Template: "shared-timer"}, Data: page{Lang: "en"},
			Scripts:     []string{"/app.js", "/timer.js", "/settings.js"},
			Stylesheets: []string{"/shared-pages.css", "/toolbar.css"},
		}, false))
		if err != nil {
			log.Printf("render offline home: %v", err)
		}
	})
	for _, asset := range []struct{ path, name, kind string }{
		{"/app.js", "app.js", "text/javascript; charset=utf-8"},
		{"/sw.js", "sw.js", "text/javascript; charset=utf-8"},
		{"/manifest.webmanifest", "manifest.webmanifest", "application/manifest+json"},
		{"/bootstrap.css", "bootstrap.min.css", "text/css; charset=utf-8"},
	} {
		registerPWAAsset(mux, asset.path, asset.name, asset.kind)
	}
}

func registerPWAAsset(mux *http.ServeMux, path, name, kind string) {
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		data, err := pwaAssets.ReadFile("web/pwa/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(data)
	})
}
