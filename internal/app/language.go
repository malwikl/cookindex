package app

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

var german = map[string]string{
	"All collections":           "Alle Sammlungen",
	"Own recipes":               "Eigene Rezepte",
	"Link imports":              "Link-Importe",
	"Checking archive…":         "Archiv wird geprüft…",
	"Review archive import":     "Archivimport prüfen",
	"%d recipes in the archive": "%d Rezepte im Archiv",
	"Suggested collection":      "Vorgeschlagene Sammlung",
	"%d already present · %d new · %d missing from the archive": "%d bereits vorhanden · %d neu · %d fehlen im Archiv",
	"New collection":                                           "Neue Sammlung",
	"%d recipes to add":                                        "%d Rezepte hinzufügen",
	"%d earlier edits in Own recipes are kept.":                "%d zuvor bearbeitete Rezepte bleiben in „Eigene Rezepte“ erhalten.",
	"Import mode":                                              "Importmodus",
	"Replace the collection":                                   "Alle Rezepte der Sammlung ersetzen",
	"%d update · %d add · %d remove":                           "%d aktualisieren · %d hinzufügen · %d entfernen",
	"Overwrite existing recipes":                               "Bestehende überschreiben",
	"%d update · %d add · %d keep":                             "%d aktualisieren · %d hinzufügen · %d behalten",
	"Delta import: add only new recipes":                       "Delta-Import: nur neue hinzufügen",
	"Import recipes":                                           "Rezepte importieren",
	"Choose another collection":                                "Andere Sammlung wählen",
	"Choose a collection.":                                     "Sammlung auswählen.",
	"Name for a new collection":                                "Name für eine neue Sammlung",
	"Continue":                                                 "Weiter",
	"Enter a collection name (1–100 characters).":              "Gib einen Sammlungsnamen ein (1–100 Zeichen).",
	"This collection already exists. Select it from the list.": "Diese Sammlung gibt es bereits. Wähle sie aus der Liste.",
	"The collection changed. Review the import again.":         "Die Sammlung hat sich geändert. Prüfe den Import erneut.",
	"This archive upload has expired.":                         "Dieser Archiv-Upload ist abgelaufen.",
	"Invalid import request.":                                  "Ungültige Importanfrage.",
	"No clear collection match was found.":                     "Keine passende Sammlung eindeutig erkannt.",

	"Cooking mode":          "Kochmodus",
	"Recipe":                "Rezept",
	"Recipes":               "Rezepte",
	"Recipe origin":         "Rezeptherkunft",
	"All origins":           "Alle Herkünfte",
	"Created manually":      "Manuell erstellt",
	"Imported from link":    "Per Link importiert",
	"Imported from archive": "Aus Archiv importiert",
	"Cookbooks":             "Kochbücher",
	"Manage cookbook":       "Kochbuch verwalten",
	"New cookbook":          "Neues Kochbuch",
	"%d recipe":             "%d Rezept",
	"Actions for %s":        "Aktionen für %s",
	"Delete cookbook %s? Recipes will be kept.": "Kochbuch %s löschen? Rezepte bleiben erhalten.",
	"Cookbook name":   "Name des Kochbuchs",
	"Delete cookbook": "Kochbuch löschen",
	"Delete":          "Löschen",
	"Dense layout":    "Kompakte Liste",
	"Compact mode":    "Kompakter Modus",
	"Use tighter spacing and show recipe photos beside the text on phones.": "Weniger Abstand und Rezeptfotos auf Smartphones neben dem Text.",
	"Done":                                "Fertig",
	"Reorder %s":                          "Reihenfolge von %s ändern",
	"Appearance":                          "Darstellung",
	"Translucency":                        "Transparenz",
	"More translucent":                    "Transparenter",
	"Balanced":                            "Ausgewogen",
	"Reduced":                             "Reduziert",
	"Reorder cookbooks":                   "Kochbücher umsortieren",
	"Order saved":                         "Reihenfolge gespeichert",
	"Could not save order. Try again.":    "Reihenfolge konnte nicht gespeichert werden. Versuche es erneut.",
	"Could not save cookbook. Try again.": "Das Kochbuch konnte nicht gespeichert werden. Versuche es erneut.",
	"Enter a cookbook name of 1–100 characters.": "Gib einen Kochbuchnamen mit 1–100 Zeichen ein.",
	"Refresh":                       "Aktualisieren",
	"Pull to refresh":               "Zum Aktualisieren ziehen",
	"Release to refresh":            "Zum Aktualisieren loslassen",
	"Refreshing…":                   "Wird aktualisiert…",
	"Could not refresh. Try again.": "Aktualisierung fehlgeschlagen. Versuche es erneut.",
	"Delete “%s”?":                  "„%s“ löschen?",
	"Its sections and organization will be removed. Recipes stay in your library.": "Die Abschnitte und die Organisation werden entfernt. Die Rezepte bleiben in deiner Sammlung.",
	"Create":                   "Erstellen",
	"Required":                 "Pflichtfeld",
	"Rename":                   "Umbenennen",
	"Sections":                 "Abschnitte",
	"Section":                  "Abschnitt",
	"Section name":             "Name des Abschnitts",
	"New section":              "Neuer Abschnitt",
	"Move section up":          "Abschnitt nach oben verschieben",
	"Move section down":        "Abschnitt nach unten verschieben",
	"Delete section":           "Abschnitt löschen",
	"Unsectioned":              "Ohne Abschnitt",
	"Add or move recipe":       "Rezept hinzufügen oder verschieben",
	"Move recipe":              "Rezept verschieben",
	"Remove from cookbook":     "Aus Kochbuch entfernen",
	"Invalid cookbook request": "Ungültige Kochbuchanfrage",
	"Close the recipe or menu, or dismiss the timer alarm.": "Rezept oder Menü schließen oder den Timeralarm beenden.",
	"Open or close the cooking timer.":                      "Den Kochtimer öffnen oder schließen.",
	"Start the timer from the timer form.":                  "Den Timer über das Timerformular starten.",
	"Cancel setup, stop the timer, or dismiss the alarm.":   "Einstellung abbrechen, Timer stoppen oder den Alarm beenden.",
	"Use Up and Down to scroll the focused panel.":          "Mit Pfeil hoch und runter im fokussierten Feld scrollen.",
	"Text size":                    "Schriftgröße",
	"Settings":                     "Einstellungen",
	"Destinations":                 "Navigation",
	"More":                         "Mehr",
	"Clear search":                 "Suche löschen",
	"Skip to content":              "Zum Inhalt springen",
	"Main navigation":              "Hauptnavigation",
	"Back":                         "Zurück",
	"Preferences":                  "Einstellungen",
	"Filter and group":             "Filtern und gruppieren",
	"Add":                          "Hinzufügen",
	"Light":                        "Hell",
	"Dark":                         "Dunkel",
	"On":                           "Ein",
	"Off":                          "Aus",
	"Account and access":           "Konto und Zugänge",
	"Add passkey":                  "Passkey hinzufügen",
	"Sign out":                     "Abmelden",
	"Users":                        "Benutzer",
	"Create invitation":            "Einladung erstellen",
	"Invitation link":              "Einladungslink",
	"Expiry (days)":                "Gültigkeit (Tage)",
	"Active invitations":           "Aktive Einladungen",
	"Name":                         "Name",
	"Group by category":            "Nach Kategorien gruppieren",
	"Collection view":              "Sammlungsansicht",
	"All":                          "Alle",
	"Grouped":                      "Gruppiert",
	"Offline":                      "Offline",
	"Delete recipe":                "Rezept löschen",
	"Confirm deletion":             "Löschen bestätigen",
	"Permanently delete %s?":       "%s endgültig löschen?",
	"Could not delete the recipe.": "Das Rezept konnte nicht gelöscht werden.",
	"Replace photo %d":             "Foto %d ersetzen",
	"Add recipe photo":             "Rezeptfoto hinzufügen",
	"Added":                        "Hinzugefügt am",
	"Categories and settings":      "Kategorien und Einstellungen",
	"Recipe actions":               "Rezeptaktionen",
	"Offline recipes":              "Offline-Rezepte",
	"Install app":                  "App installieren",
	"Clear offline copies":         "Offline-Kopien löschen",
	"Stop":                         "Stoppen",
	"Stop alarm":                   "Alarm stoppen",
	"Timer":                        "Timer",
	"Set timer for %s":             "Timer für %s einstellen",
	"Timer finished":               "Timer abgelaufen",
	"Hours":                        "Stunden",
	"Minutes":                      "Minuten",
	"Seconds":                      "Sekunden",
	"Start":                        "Starten",
	"Cancel":                       "Abbrechen",
	"Dismiss":                      "Schließen",
	"Browse your recipes, adjust quantities, and cook step by step.": "Rezepte durchsuchen, Mengen anpassen und Schritt für Schritt kochen.",
	"Batch size": "Rezeptmenge",
	"Recipe shortcuts: Up and Down to switch recipes, Enter to open, Escape to close.": "Tastatur: Mit Pfeil hoch und runter das Rezept wechseln, mit Eingabe öffnen, mit Escape schließen.",
	"Show categories":       "Kategorien anzeigen",
	"Hide categories":       "Kategorien ausblenden",
	"Categories":            "Kategorien",
	"Recent":                "Neueste",
	"Show flat list":        "Als Liste anzeigen",
	"Close recipe":          "Rezept schließen",
	"Adapt recipe":          "Rezept anpassen",
	"Ingredient multiplier": "Zutatenfaktor",
	"Units":                 "Einheiten",
	"Original":              "Original",
	"Metric":                "Metrisch",
	"US customary":          "US-Maße",
	"Apply":                 "Anwenden",
	"Source":                "Quelle",
	"Uncategorized":         "Ohne Kategorie",
	"Dark mode":             "Dunkelmodus",
	"Automatic":             "Automatisch",
	"CookIndex":             "CookIndex",

	"Help & About":       "Hilfe & Info",
	"Back to collection": "Zurück zur Sammlung",
	"CookIndex is a self-hosted recipe collection. Import a Mela archive, paste a recipe link, or create a recipe yourself. Find recipes in your collection, adjust portions, and follow the instructions with a timer in cooking mode.": "CookIndex ist eine Rezeptsammlung, die du selbst betreibst. Importiere ein Mela-Archiv, füge einen Rezeptlink ein oder erstelle ein eigenes Rezept. Finde Rezepte in deiner Sammlung, passe die Portionen an und folge den Schritten im Kochmodus mit Timer.",
	"Keyboard shortcuts":                           "Tastenkürzel",
	"Browse recipes or move through an open menu.": "Durch Rezepte oder ein geöffnetes Menü navigieren.",
	"Start cooking the selected recipe.":           "Kochmodus für das ausgewählte Rezept starten.",
	"Home key":                                     "Pos1",
	"End key":                                      "Ende",
	"Go to the previous or next cooking step, or jump to the first or last step.":                                                                        "Zum vorherigen oder nächsten Kochschritt wechseln oder zum ersten oder letzten Schritt springen.",
	"Toggle fullscreen in cooking mode.":                                                                                                                 "Vollbild im Kochmodus ein- oder ausschalten.",
	"Open or close the cooking timer. Press Enter in the timer form to start it.":                                                                        "Timer im Kochmodus öffnen oder schließen. Mit Enter im Timerformular den Timer starten.",
	"Use the arrow keys to switch timer fields or adjust their values.":                                                                                  "Mit den Pfeiltasten wechselst du zwischen den Timerfeldern oder änderst ihre Werte.",
	"X exits cooking. With the timer open, X cancels setup, stops the timer, or dismisses its alarm. Esc closes a view or menu, or dismisses the alarm.": "X beendet den Kochmodus. Bei geöffnetem Timer bricht X die Eingabe ab, stoppt den Timer oder quittiert den Alarm. Esc schließt eine Ansicht oder ein Menü oder quittiert den Alarm.",
	"Increase, decrease, or reset the text size.":                                                                                                        "Schriftgröße erhöhen, verringern oder zurücksetzen.",
	"Build information":     "Build-Informationen",
	"Release version":       "Release-Version",
	"Build number":          "Build-Nummer",
	"Build time (UTC)":      "Build-Zeitpunkt (UTC)",
	"Not available":         "Nicht verfügbar",
	"Project documentation": "Projektdokumentation",

	"Licenses":                     "Lizenzen",
	"Language":                     "Sprache",
	"Exit cooking":                 "Kochmodus verlassen",
	"Enter fullscreen":             "Vollbild öffnen",
	"Exit fullscreen":              "Vollbild verlassen",
	"Fullscreen unavailable":       "Vollbild nicht verfügbar",
	"Ingredients":                  "Zutaten",
	"No ingredients listed.":       "Keine Zutaten angegeben.",
	"Instructions":                 "Zubereitung",
	"No instructions listed.":      "Keine Zubereitungsschritte angegeben.",
	"Previous":                     "Zurück",
	"Next":                         "Weiter",
	"Step {current} of {total}":    "Schritt {current} von {total}",
	"Section {current} of {total}": "Abschnitt {current} von {total}",
	"Page {current} of {total}":    "Seite {current} von {total}",
	"Import archive":               "Archiv importieren",
	"Create new recipe":            "Neues Rezept erstellen",
	"New recipe":                   "Neues Rezept",
	"Upload Mela archive":          "Mela-Archiv hochladen",
	"Import progress":              "Importfortschritt",
	"Uploading archive…":           "Archiv wird hochgeladen …",
	"Importing recipes…":           "Rezepte werden importiert …",
	"Reading recipe…":              "Rezept wird gelesen …",
	"Import could not be completed. Try again.": "Der Import konnte nicht abgeschlossen werden. Versuche es erneut.",
	"Mela archive": "Mela-Archiv",
	"Importing replaces Mela recipes and their photos. Your own recipes and recipes imported from links are kept.": "Der Import ersetzt Mela-Rezepte und ihre Fotos. Eigene und über Links importierte Rezepte bleiben erhalten.",
	"Replace Mela recipes":         "Mela-Rezepte ersetzen",
	"Imported %s recipes.":         "%s Rezepte importiert.",
	"Recipe collection":            "Rezeptsammlung",
	"Search recipes":               "Rezepte suchen",
	"Title, ingredient, category…": "Titel, Zutat, Kategorie …",
	"Search":                       "Suchen",
	"Category":                     "Kategorie",
	"All categories":               "Alle Kategorien",
	"Collection":                   "Sammlung",
	"All recipes":                  "Alle Rezepte",
	"Favorites":                    "Favoriten",
	"Favorite":                     "Favorit",
	"Want to cook":                 "Möchte ich kochen",
	"Clear filters":                "Filter zurücksetzen",
	"%d recipes":                   "%d Rezepte",
	"1 recipe":                     "1 Rezept",
	"No recipes found.":            "Keine Rezepte gefunden.",
	"Try a different search or clear the filters.":             "Ändere deine Suche oder setze die Filter zurück.",
	"Create a recipe or upload a Mela archive to get started.": "Erstelle ein Rezept oder lade ein Mela-Archiv hoch.",
	"All results":                          "Zurück zur Sammlung",
	"Recipe photos":                        "Rezeptfotos",
	"photo %d":                             "Foto %d",
	"Start cooking":                        "Kochmodus starten",
	"Yield":                                "Menge",
	"Prep":                                 "Vorbereitung",
	"Prep.":                                "Vorber.",
	"Cook":                                 "Garzeit",
	"Total":                                "Gesamtzeit",
	"Notes":                                "Notizen",
	"Nutrition":                            "Nährwerte",
	"Original recipe":                      "Originalrezept",
	"Added %s":                             "Hinzugefügt am %s",
	"Could not read the recipe collection": "Die Rezeptsammlung konnte nicht geladen werden",
	"Recipe not found":                     "Rezept nicht gefunden",
	"Could not read the photo":             "Das Foto konnte nicht geladen werden",
	"Could not read the upload. Choose a Mela archive under 512 MiB.": "Der Upload konnte nicht gelesen werden. Wähle ein Mela-Archiv unter 512 MiB.",
	"Choose a .melarecipes archive first.":                            "Wähle zuerst ein .melarecipes-Archiv.",
	"Import failed. Check the archive and try again.":                 "Der Import ist fehlgeschlagen. Prüfe das Archiv und versuche es erneut.",
	"Import from link":                 "Rezept importieren",
	"Recipe website URL":               "URL der Rezeptseite",
	"Review recipe":                    "Rezept prüfen",
	"Recipe title":                     "Rezepttitel",
	"Description":                      "Beschreibung",
	"One ingredient or step per line.": "Eine Zutat oder ein Schritt pro Zeile.",
	"Read recipe":                      "Rezept laden",
	"Save recipe":                      "Rezept speichern",
	publicLinkMessage:                  "Gib einen öffentlichen Rezeptlink mit HTTP oder HTTPS ein.",
	unreadableMessage:                  "Die Webseite konnte nicht geladen werden. Prüfe den Link oder versuche es mit einer anderen Rezeptseite.",
	missingRecipeMessage:               "Auf dieser Seite wurde kein Rezept gefunden.",
	missingPythonMessage:               "Der Linkimport benötigt Python und recipe-scrapers. Siehe die Installationsanleitung.",
	requiredRecipeMessage:              "Gib einen Titel, mindestens eine Zutat und mindestens einen Zubereitungsschritt ein.",
	invalidDraftMessage:                "Dieser Entwurf ist nicht mehr verfügbar. Importiere den Link erneut.",
	saveRecipeMessage:                  "Das Rezept konnte nicht gespeichert werden. Versuche es erneut.",
	"Edit recipe":                      "Rezept bearbeiten",
	"Export recipe":                    "Rezept exportieren",
	"Export all recipes":               "Alle Rezepte exportieren",
	"Could not export recipes.":        "Die Rezepte konnten nicht exportiert werden.",
	"Enter a recipe title.":            "Gib einen Rezepttitel ein.",
	"The recipe changed while saving. Reopen the editor and try again.": "Das Rezept wurde während des Speicherns geändert. Öffne den Editor erneut und versuche es noch einmal.",
	"One category per line.": "Eine Kategorie pro Zeile.",
	"Start a group heading with ##, or put the cursor on the line and use Toggle group heading.": "Beginne eine Gruppenüberschrift mit ## oder setze den Cursor in die Zeile und wähle Gruppenüberschrift umschalten.",
	"Toggle group heading": "Gruppenüberschrift umschalten",
	"Recipe photo":         "Rezeptfoto",
	"Recipe photo preview": "Vorschau des Rezeptfotos",
	"Choose a JPEG, PNG, GIF, or WebP image up to 4 MiB, or drop it here.": "Wähle ein JPEG-, PNG-, GIF- oder WebP-Bild bis 4 MiB oder ziehe es hierher.",
	"Skip website photo": "Webseitenfoto weglassen",
	invalidPhotoMessage:  "Wähle ein JPEG-, PNG-, GIF- oder WebP-Bild bis 4 MiB.",
	expiredPhotoMessage:  "Die Bildvorschau ist abgelaufen. Lade ein Bild hoch oder speichere das Rezept ohne Foto.",
}

func translate(lang, message string) string {
	if lang == "de" && german[message] != "" {
		return german[message]
	}
	return message
}

func preference(r *http.Request, name string, values ...string) string {
	if cookie, err := r.Cookie(name); err == nil {
		for _, value := range values {
			if cookie.Value == value {
				return value
			}
		}
	}
	return "auto"
}

func browserLanguage(header string) string {
	selected, best := "en", 0.0
	for _, item := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(item), ";")
		base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
		if base != "en" && base != "de" {
			continue
		}
		quality := 1.0
		if key, value, ok := strings.Cut(strings.TrimSpace(params), "="); ok && strings.TrimSpace(key) == "q" {
			number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || number > 1 {
				continue
			}
			quality = number
		}
		if quality > best {
			selected, best = base, quality
		}
	}
	return selected
}

func language(r *http.Request) string {
	if choice := preference(r, "language", "de", "en"); choice != "auto" {
		return choice
	}
	return browserLanguage(r.Header.Get("Accept-Language"))
}

func settings(w http.ResponseWriter, r *http.Request, p *page) {
	p.Lang = language(r)
	p.LanguageChoice = preference(r, "language", "de", "en")
	p.Theme = preference(r, "theme", "light", "dark")
	p.Material = preference(r, "material", "0", "1", "2")
	w.Header().Set("Content-Language", p.Lang)
	w.Header().Add("Vary", "Accept-Language")
	w.Header().Add("Vary", "Cookie")
}

func (p page) materialValue() string {
	if p.Material == "1" || p.Material == "2" {
		return p.Material
	}
	return "0"
}

func saveMaterial(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form", http.StatusBadRequest)
		return
	}
	value := r.PostForm.Get("value")
	if value != "0" && value != "1" && value != "2" {
		http.Error(w, "Invalid material preference", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: "material", Value: value, Path: "/", MaxAge: 365 * 24 * 60 * 60,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	query := make(url.Values)
	if back := settingsReturnURL(r.URL.Query().Get("return")); back != "/" {
		query.Set("return", back)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, urlWithQuery("/settings", query), http.StatusSeeOther)
}

func applyPreferences(w http.ResponseWriter, r *http.Request) bool {
	q := r.URL.Query()
	changed := false
	for _, entry := range []struct {
		param, cookie string
		values        []string
		reset         string
	}{
		{"theme", "theme", []string{"auto", "light", "dark"}, "auto"},
		{"lang", "language", []string{"auto", "de", "en"}, "auto"},
		{"grouping", "grouping", []string{"on", "off"}, "off"},
	} {
		value := q.Get(entry.param)
		if !slices.Contains(entry.values, value) {
			continue
		}
		age := 365 * 24 * 60 * 60
		if value == entry.reset {
			age = -1
		}
		http.SetCookie(w, &http.Cookie{
			Name: entry.cookie, Value: value, Path: "/", MaxAge: age,
			HttpOnly: true, SameSite: http.SameSiteLaxMode,
		})
		q.Del(entry.param)
		if entry.param == "grouping" {
			q.Del("group")
		}
		changed = true
	}
	if !changed {
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, urlWithQuery(r.URL.EscapedPath(), q), http.StatusSeeOther)
	return true
}

func addedDate(lang string, date float64) string {
	value := time.Unix(978307200+int64(date), 0).UTC()
	if lang == "de" {
		return value.Format("02.01.2006")
	}
	return value.Format("2 Jan 2006")
}
