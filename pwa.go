package main

import (
	"embed"
	"net/http"
)

//go:embed web/pwa/*
var pwaAssets embed.FS

func (a app) registerPWA(mux *http.ServeMux) {
	for _, asset := range []struct{ path, name, kind string }{
		{"/app.js", "app.js", "text/javascript; charset=utf-8"},
		{"/sw.js", "sw.js", "text/javascript; charset=utf-8"},
		{"/manifest.webmanifest", "manifest.webmanifest", "application/manifest+json"},
		{"/offline", "offline.html", "text/html; charset=utf-8"},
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
