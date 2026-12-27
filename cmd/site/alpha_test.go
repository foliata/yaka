package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestAlphaStaysApartFromTheRealSite(t *testing.T) {
	launcher, err := os.ReadFile("../../web/launcher.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	page, err := alphaLauncher(string(launcher), "fix/<b>@abc1234")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page, "<title>Yaka alpha · fix/&lt;b&gt;@abc1234</title>") {
		t.Error("the page title does not name the build")
	}
	// Storage must be separated before any script that could reach it.
	if i := strings.Index(page, "'yaka-alpha:'"); i < 0 || i > strings.Index(page, "wasm_exec.js") {
		t.Error("alpha storage is not separated before the app loads")
	}

	raw, err := os.ReadFile("../../web/public/manifest.webmanifest")
	if err != nil {
		t.Fatal(err)
	}
	if raw, err = alphaManifest(raw); err != nil {
		t.Fatal(err)
	}
	var m struct{ ID, Name string }
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m.ID != "/yaka-alpha/" || m.Name != "Yaka alpha" {
		t.Errorf("alpha manifest = %+v", m)
	}
}
