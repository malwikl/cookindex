package app

import (
	"embed"
	"log"
	"net/http"

	"github.com/malwikl/cookindex/internal/ui"
)

//go:embed web/pwa/*
var pwaAssets embed.FS

func (a app) registerPWA(mux *http.ServeMux) {
	mux.HandleFunc("GET /offline", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		p := page{Lang: "en", Material: preference(r, "material", "0", "1", "2")}
		w.Header().Add("Vary", "Cookie")
		err := sharedRenderer.Render(w, ui.Page{
			MoreTranslucent: p.materialValue() == "0", Opaque: p.materialValue() == "2",
			Language: "en", Theme: preference(r, "theme", "light", "dark"), App: "CookIndex", Title: "Offline recipes",
			Section: "collection", Main: true, Narrow: true, OfflineHome: true,
			Tabs:    sharedTabs("en", "collection"),
			Content: "offline-content", ViewActions: &ui.ViewActions{Template: "shared-timer"}, Data: page{Lang: "en"},
			Manifest: "/manifest.webmanifest", TouchIcon: "/app-192.png",
			Scripts:     []string{"/app.js", "/timer.js", "/settings.js"},
			Stylesheets: []string{"/shared-pages.css", "/toolbar.css"},
		})
		if err != nil {
			log.Printf("render offline home: %v", err)
		}
	})
	for _, asset := range []struct{ path, name, kind string }{
		{"/app.js", "app.js", "text/javascript; charset=utf-8"},
		{"/sw.js", "sw.js", "text/javascript; charset=utf-8"},
		{"/manifest.webmanifest", "manifest.webmanifest", "application/manifest+json"},
		{"/app-192.png", "app-192.png", "image/png"},
		{"/app-512.png", "app-512.png", "image/png"},
		{"/bootstrap.css", "bootstrap.min.css", "text/css; charset=utf-8"},
	} {
		mux.HandleFunc("GET "+asset.path, func(w http.ResponseWriter, r *http.Request) {
			data, err := pwaAssets.ReadFile("web/pwa/" + asset.name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", asset.kind)
			w.Header().Set("Cache-Control", "no-cache")
			w.Write(data)
		})
	}
}
