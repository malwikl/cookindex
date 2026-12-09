package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestUpstreamSnapshotMatchesManifest(t *testing.T) {
	data, err := os.ReadFile("../../docs/uikittest-version.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Revision string
		Files    map[string]struct{ SHA256 string }
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Revision) != 40 || len(manifest.Files) == 0 {
		t.Fatal("upstream revision or asset manifest is missing")
	}
	for path, entry := range manifest.Files {
		data, err := files.ReadFile(path)
		if strings.HasSuffix(path, ".go") {
			// Synced framework policy is compiled, not embedded as an asset.
			data, err = os.ReadFile(path)
		}
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != entry.SHA256 {
			t.Errorf("%s diverged from synchronized uikittest snapshot; run scripts/sync-uikittest.py", path)
		}
	}
}

func TestCompatibilityShellUsesFrameworkToolbar(t *testing.T) {
	data, err := files.ReadFile("templates/page.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `{{template "toolbar" .}}`) || strings.Contains(string(data), `<div class="toolbar"`) {
		t.Fatal("compatibility shell must delegate header layout to the synchronized framework component")
	}
	if !strings.Contains(string(data), `{{template "header-tabs" .}}`) || strings.Contains(string(data), `<nav class="tabs"`) {
		t.Fatal("compatibility shell must delegate tab placement to the synchronized framework component")
	}
}
