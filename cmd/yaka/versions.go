package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/foliata/yaka/internal/study"
)

func cmdVersions(args []string) error {
	fs := flag.NewFlagSet("versions", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	versionsPath := filepath.Join("data", "versions.json")
	deployPath := filepath.Join("data", "deploy.json")
	vf, err := readVersionsJSON(versionsPath)
	if err != nil {
		return err
	}
	if len(vf.Versions) == 0 || vf.Versions[0].Version != vf.Current {
		return fmt.Errorf("当前版本 %q 与最新记录不一致", vf.Current)
	}
	lib, err := loadLibraryCurrent()
	if err != nil {
		return err
	}
	if err := syncDeployJSON(lib, versionsPath, deployPath); err != nil {
		return err
	}
	fmt.Printf("versions %d current %s\n", len(vf.Versions), vf.Current)
	return nil
}

func cmdBump(args []string) error {
	fs := flag.NewFlagSet("bump", flag.ContinueOnError)
	ver := fs.String("version", "", "new version YYYY.MM.DD or YYYY.MM.DD.N")
	entryFile := fs.String("entry-file", "", "release notes text file (line 1 = title, rest = items)")
	dry := fs.Bool("dry", false, "print planned changes without writing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !validVersion(*ver) || *entryFile == "" {
		return fmt.Errorf("用法: go run ./cmd/yaka bump --version YYYY.MM.DD[.N] --entry-file <txt> [--dry]")
	}
	vf, err := readVersionsJSON(filepath.Join("data", "versions.json"))
	if err != nil {
		return err
	}
	if compareSemver(*ver, vf.Current) <= 0 {
		return fmt.Errorf("版本号必须递增: %s <= %s", *ver, vf.Current)
	}
	title, items, err := readNotes(*entryFile)
	if err != nil {
		return err
	}
	if !*dry {
		if err := applyVersion(*ver, title, items); err != nil {
			return err
		}
	}
	for _, f := range []string{"data/versions.json", "package.json", "mygo.json", "data/library.yaka", "data/deploy.json"} {
		fmt.Printf("%s %s → %s\n", f, vf.Current, *ver)
	}
	return nil
}

// readNotes reads release notes: the title on the first line, then one item per line.
func readNotes(path string) (title string, items []string, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", nil, err
	}
	var lines []string
	for _, l := range strings.Split(string(raw), "\n") {
		if s := strings.TrimSpace(l); s != "" {
			lines = append(lines, s)
		}
	}
	if len(lines) < 2 {
		return "", nil, fmt.Errorf("%s 需要标题和至少一条更新内容", path)
	}
	return lines[0], lines[1:], nil
}

// applyVersion records a release in every file that carries the version.
func applyVersion(ver, title string, items []string) error {
	versionsPath := filepath.Join("data", "versions.json")
	deployPath := filepath.Join("data", "deploy.json")
	vf, err := readVersionsJSON(versionsPath)
	if err != nil {
		return err
	}
	vf.Current = ver
	vf.Versions = append([]study.Version{{
		Version: ver,
		Label:   "Beta v" + ver,
		Title:   title,
		Date:    time.Now().In(beijing).Format("2006-01-02"),
		Items:   items,
	}}, vf.Versions...)
	if err := writeJSONPretty(versionsPath, vf); err != nil {
		return err
	}
	for _, mf := range []string{"package.json", "mygo.json"} {
		if err := updateManifestVersion(mf, ver); err != nil {
			return err
		}
	}
	// Re-stamp versions inside library.yaka and refresh deploy.json.
	lib, err := loadLibraryCurrent()
	if err != nil {
		return err
	}
	lib.Current = vf.Current
	lib.Versions = vf.Versions
	blob, err := lib.EncodeBinary()
	if err != nil {
		return err
	}
	if err := atomicWriteFile(filepath.Join("data", "library.yaka"), blob, 0o644); err != nil {
		return err
	}
	return syncDeployJSON(lib, versionsPath, deployPath)
}

var manifestVersion = regexp.MustCompile(`"version": "[^"]*"`)

// updateManifestVersion touches only the version, so the rest of the file keeps its order.
func updateManifestVersion(path, ver string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if n := len(manifestVersion.FindAll(raw, -1)); n != 1 {
		return fmt.Errorf("%s 应只有一个 version 字段，找到 %d 个", path, n)
	}
	return atomicWriteFile(path, manifestVersion.ReplaceAll(raw, []byte(`"version": "`+ver+`"`)), 0o644)
}
