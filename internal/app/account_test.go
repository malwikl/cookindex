package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAccountPage(t *testing.T) {
	for _, lang := range []string{"en", "de"} {
		t.Run(lang, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/settings/account", nil)
			r.Header.Set("Accept-Language", lang)
			w := httptest.NewRecorder()
			(app{authEnabled: true}).account(w, r)
			if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status %d, headers %v", w.Code, w.Header())
			}
			for _, want := range []string{`data-account`, `data-account-admin hidden`, `data-account-users`, `data-account-invite`, `src="/account.js"`, `href="/settings"`, `href="/auth"`} {
				if !strings.Contains(w.Body.String(), want) {
					t.Errorf("missing %q", want)
				}
			}
			if lang == "de" && !strings.Contains(w.Body.String(), "Passkey hinzufügen") {
				t.Error("missing German account labels")
			}
		})
	}
}

func TestAccountDisabled(t *testing.T) {
	w := httptest.NewRecorder()
	(app{}).account(w, httptest.NewRequest("GET", "/settings/account", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d", w.Code)
	}
	for _, group := range settingsData(page{Lang: "en"}).Groups {
		for _, row := range group.Rows {
			if row.URL == "/settings/account" {
				t.Error("account navigation visible when authentication is disabled")
			}
		}
	}
}
