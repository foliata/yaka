package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestNextVersion(t *testing.T) {
	// 20:30 UTC is already the next morning in Beijing.
	now := time.Date(2026, 12, 26, 20, 30, 0, 0, time.UTC)
	for current, want := range map[string]string{
		"2.22.1":       "2026.12.27",
		"2026.12.26.3": "2026.12.27",
		"2026.12.27":   "2026.12.27.1",
		"2026.12.27.1": "2026.12.27.2",
		"2026.12.27.9": "",
		"2026.12.28":   "",
	} {
		got, err := nextVersion(current, now)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("nextVersion(%s) = %q, %v; want %q", current, got, err, want)
		}
	}
}

func TestValidVersion(t *testing.T) {
	for v, want := range map[string]bool{
		"2026.12.27": true, "2026.12.27.1": true, "2027.01.05": true,
		"2.22.1": false, "2026.1.5": false, "2026.13.01": false, "2026.02.30": false, "2026.12.27.0": false, "v2026.12.27": false,
	} {
		if validVersion(v) != want {
			t.Errorf("validVersion(%s) = %v", v, !want)
		}
	}
}

func TestNotesFromCommits(t *testing.T) {
	_, items := notesFromCommits([]string{"chore: tidy", "feat(reader): 新增搭配", "fix!: 修正重音", "fix: 修正重音", "没有前缀的提交"})
	if want := []string{"新增搭配", "修正重音", "没有前缀的提交"}; !slices.Equal(items, want) {
		t.Errorf("items = %q, want %q", items, want)
	}
	if _, items = notesFromCommits([]string{"ci: speed up"}); len(items) != 1 {
		t.Errorf("a release of upkeep alone needs one line, got %q", items)
	}
}

func TestUpdateManifestVersionKeepsOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "package.json")
	if err := os.WriteFile(path, []byte("{\n  \"name\": \"yaka\",\n  \"version\": \"2.22.1\",\n  \"private\": true\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := updateManifestVersion(path, "2026.12.27"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"name\": \"yaka\",\n  \"version\": \"2026.12.27\",\n  \"private\": true\n}\n"; string(got) != want {
		t.Errorf("manifest = %s", got)
	}
}
