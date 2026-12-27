package main

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
)

// The alpha preview shares its origin, and so its localStorage, with the real site.
// Prefixed keys keep a test build away from the learner's progress.
const alphaScript = `<script>
try {
  const real = window.localStorage, key = name => 'yaka-alpha:' + name;
  Object.defineProperty(window, 'localStorage', {value: {
    getItem: name => real.getItem(key(name)),
    setItem: (name, value) => real.setItem(key(name), value),
    removeItem: name => real.removeItem(key(name)),
  }});
} catch (error) { console.error(error); }
// The app names its window at startup; the tab should keep naming the build.
Object.defineProperty(document, 'title', {value: document.title});
</script>
`

// alphaLauncher names the build in the page title, separates its storage and hides it from search.
func alphaLauncher(page, label string) (string, error) {
	const title = "<title>Yaka · 大学俄语</title>\n"
	if strings.Count(page, title) != 1 {
		return "", fmt.Errorf("web/launcher.tmpl: 找不到页面标题，无法标记 alpha")
	}
	return strings.Replace(page, title, "<title>Yaka alpha · "+html.EscapeString(label)+"</title>\n"+
		"<meta name=\"robots\" content=\"noindex\">\n"+alphaScript, 1), nil
}

// alphaManifest gives the preview its own identity, so installing it leaves the real app alone.
func alphaManifest(manifest []byte) ([]byte, error) {
	var m map[string]any
	if err := json.Unmarshal(manifest, &m); err != nil {
		return nil, err
	}
	m["id"], m["name"], m["short_name"] = "/yaka-alpha/", "Yaka alpha", "Yaka alpha"
	return json.MarshalIndent(m, "", "  ")
}
