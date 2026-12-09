package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOfflineRecipeViews(t *testing.T) {
	a := testRecipeDB(t, false)
	for key, data := range map[string]string{
		"link-example": `{"title":"Offline toast","ingredients":"200 g bread","instructions":"Toast for 5 minutes."}`,
		"other":        `{"title":"Unrelated recipe"}`,
	} {
		if _, err := a.db.Exec("INSERT INTO recipes (key, data, photos) VALUES (?, ?, 0)", key, data); err != nil {
			t.Fatal(err)
		}
	}

	mux := http.NewServeMux()
	a.registerPWA(mux)
	mux.HandleFunc("GET /recipes/{key}", a.browse)
	mux.HandleFunc("GET /cook/{key}", a.browse)

	for _, view := range []string{"/recipes/", "/cook/"} {
		result := httptest.NewRecorder()
		mux.ServeHTTP(result, httptest.NewRequest("GET", view+"link-example?offline-copy=1&scale=2", nil))
		body := result.Body.String()
		if result.Code != 200 || !strings.Contains(body, "Offline toast") ||
			!strings.Contains(body, "400 g") || !strings.Contains(body, "data-timer-seconds") {
			t.Errorf("%s snapshot is missing the adapted recipe or duration", view)
		}
		for _, text := range []string{"Unrelated recipe", "Adapt recipe", "Export recipe", "Import from link"} {
			if strings.Contains(body, text) {
				t.Errorf("%s snapshot includes %q", view, text)
			}
		}
	}

	for _, path := range []string{"/sw.js", "/offline", "/bootstrap.css", "/manifest.webmanifest", "/app-192.png", "/app-512.png"} {
		result := httptest.NewRecorder()
		mux.ServeHTTP(result, httptest.NewRequest("GET", path, nil))
		if result.Code != 200 || result.Body.Len() == 0 {
			t.Errorf("%s did not return its embedded asset", path)
		}
		if path == "/offline" {
			for _, want := range []string{`data-offline-home`, `data-offline-heading`, `data-offline-list`, `data-clear-offline`, `/ui/app.css`, `class="tabs"`} {
				if !strings.Contains(result.Body.String(), want) {
					t.Errorf("offline home missing %q", want)
				}
			}
		}
	}
}
