package app

import "net/http"

func (a app) account(w http.ResponseWriter, r *http.Request) {
	if !a.authEnabled {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Add("Vary", "Cookie")
	p := page{AuthEnabled: true}
	settings(w, r, &p)
	renderSharedPage(w, p, "Account and access", "account-content")
}
