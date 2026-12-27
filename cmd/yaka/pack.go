package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/foliata/yaka/internal/study"
)

type versionsFile struct {
	Current  string          `json:"current"`
	Versions []study.Version `json:"versions"`
}

type deployCounts struct {
	Words        int                      `json:"words"`
	Grammar      int                      `json:"grammar"`
	Translations int                      `json:"translations"`
	Books        map[string]bookCountInfo `json:"books"`
}

type bookCountInfo struct {
	Lessons int `json:"lessons"`
	Cards   int `json:"cards"`
}

type deployFile struct {
	App    string       `json:"app"`
	Web    string       `json:"web"`
	AppAt  string       `json:"appAt"`
	WebAt  string       `json:"webAt"`
	Counts deployCounts `json:"counts"`
}

func cmdPack(args []string) error {
	fs := flag.NewFlagSet("pack", flag.ContinueOnError)
	srcDir := fs.String("src", "data", "directory containing legacy data/*.js exports")
	outFile := fs.String("out", "data/library.yaka", "output binary library path")
	if err := fs.Parse(args); err != nil {
		return err
	}

	// Ensure data/versions.json exists (migrate from versions.js if needed).
	versionsJSONPath := filepath.Join("data", "versions.json")
	if _, err := os.Stat(versionsJSONPath); os.IsNotExist(err) {
		if raw, err := os.ReadFile(filepath.Join(*srcDir, "versions.js")); err == nil {
			if vf, err := parseLegacyJSON[versionsFile](raw); err == nil {
				if err := writeJSONPretty(versionsJSONPath, vf); err != nil {
					return err
				}
				fmt.Println("migrated", versionsJSONPath)
			}
		}
	}

	// Ensure data/deploy.json exists (migrate web/webAt from deploy.js if needed).
	deployJSONPath := filepath.Join("data", "deploy.json")
	if _, err := os.Stat(deployJSONPath); os.IsNotExist(err) {
		if raw, err := os.ReadFile(filepath.Join(*srcDir, "deploy.js")); err == nil {
			if df, err := parseLegacyJSON[deployFile](raw); err == nil {
				if err := writeJSONPretty(deployJSONPath, df); err != nil {
					return err
				}
				fmt.Println("migrated", deployJSONPath)
			}
		}
	}

	lib, err := study.LoadLegacyJS(os.DirFS(*srcDir))
	if err != nil {
		return fmt.Errorf("load legacy exports from %s: %w", *srcDir, err)
	}
	// Overlay latest data/versions.json if present so versions.json is always source of truth.
	if vf, err := readVersionsJSON(versionsJSONPath); err == nil {
		lib.Current = vf.Current
		lib.Versions = vf.Versions
	}

	blob, err := lib.EncodeBinary()
	if err != nil {
		return fmt.Errorf("encode binary: %w", err)
	}
	if err := atomicWriteFile(*outFile, blob, 0o644); err != nil {
		return err
	}

	// Verify round-trip immediately.
	decoded, err := study.DecodeBinary(blob)
	if err != nil {
		return fmt.Errorf("verify decode: %w", err)
	}
	decoded.EnsureIndex()
	if len(decoded.Lessons) != len(lib.Lessons) {
		return fmt.Errorf("verify mismatch: %d lessons vs %d", len(decoded.Lessons), len(lib.Lessons))
	}

	if err := syncDeployJSON(decoded, versionsJSONPath, deployJSONPath); err != nil {
		return err
	}
	fmt.Printf("packed %s: %d bytes (%.2f MB), %d lessons, version %s\n",
		*outFile, len(blob), float64(len(blob))/(1024*1024), len(decoded.Lessons), decoded.Current)
	return nil
}

func parseLegacyJSON[T any](raw []byte) (T, error) {
	var zero T
	i := bytes.IndexByte(raw, '{')
	j := bytes.LastIndexByte(raw, '}')
	if i < 0 || j <= i {
		return zero, fmt.Errorf("no JSON object found")
	}
	var out T
	if err := json.Unmarshal(raw[i:j+1], &out); err != nil {
		return zero, err
	}
	return out, nil
}

func readVersionsJSON(path string) (versionsFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return versionsFile{}, err
	}
	var vf versionsFile
	if err := json.Unmarshal(raw, &vf); err != nil {
		return versionsFile{}, err
	}
	return vf, nil
}

func computeDeployCounts(lib *study.Library) deployCounts {
	counts := deployCounts{Books: make(map[string]bookCountInfo, 3)}
	for bi := 0; bi < 3; bi++ {
		book := lib.Books[bi]
		words := 0
		for _, l := range book.Lessons["words"] {
			words += len(l.Cards)
		}
		grammar := 0
		for _, l := range book.Lessons["grammar"] {
			grammar += len(l.Cards)
		}
		translations := 0
		for _, l := range book.Lessons["translation"] {
			translations += len(l.Cards)
		}
		counts.Words += words
		counts.Grammar += grammar
		counts.Translations += translations
		lessons := max(len(book.Lessons["words"]), len(book.Lessons["grammar"]))
		counts.Books[fmt.Sprintf("b%d", bi+1)] = bookCountInfo{
			Lessons: lessons,
			Cards:   words + grammar + translations,
		}
	}
	return counts
}

func syncDeployJSON(lib *study.Library, versionsPath, deployPath string) error {
	vf, err := readVersionsJSON(versionsPath)
	if err != nil {
		return err
	}
	if len(vf.Versions) == 0 || vf.Versions[0].Version != vf.Current {
		return fmt.Errorf("当前版本 %q 与最新记录不一致", vf.Current)
	}
	var df deployFile
	if raw, err := os.ReadFile(deployPath); err == nil {
		_ = json.Unmarshal(raw, &df)
	}
	// The daily release ships site and apps together.
	df.App, df.Web = vf.Current, vf.Current
	df.AppAt, df.WebAt = vf.Versions[0].Date, vf.Versions[0].Date
	df.Counts = computeDeployCounts(lib)
	return writeJSONPretty(deployPath, df)
}

func writeJSONPretty(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return atomicWriteFile(path, buf.Bytes(), 0o644)
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, perm); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// loadLibraryCurrent loads data/library.yaka (or falls back to data/*.js if packing).
func loadLibraryCurrent() (*study.Library, error) {
	return study.Load(os.DirFS("data"))
}

// compareSemver compares dotted numeric versions. Old semver releases (2.22.1) sort before
// dated ones (2026.12.27), whose fourth part counts further releases on the same day.
func compareSemver(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	return slices.Compare(pa, pb)
}

func parseSemver(v string) []int {
	out := make([]int, 4)
	n := 0
	for i := 0; i < len(v) && n < 4; i++ {
		if v[i] == '.' {
			n++
			continue
		}
		if v[i] >= '0' && v[i] <= '9' {
			out[n] = out[n]*10 + int(v[i]-'0')
		}
	}
	return out
}
