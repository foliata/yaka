package main

import (
	"encoding/json"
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
	ver := fs.String("version", "", "new semver X.Y.Z")
	entryFile := fs.String("entry-file", "", "release notes text file (line 1 = title, rest = items)")
	dry := fs.Bool("dry", false, "print planned changes without writing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(*ver) || *entryFile == "" {
		return fmt.Errorf("用法: go run ./cmd/yaka bump --version X.Y.Z --entry-file <txt> [--dry]")
	}
	versionsPath := filepath.Join("data", "versions.json")
	vf, err := readVersionsJSON(versionsPath)
	if err != nil {
		return err
	}
	if compareSemver(*ver, vf.Current) <= 0 {
		return fmt.Errorf("版本号必须递增: %s <= %s", *ver, vf.Current)
	}
	rawNotes, err := os.ReadFile(*entryFile)
	if err != nil {
		return err
	}
	var lines []string
	for _, l := range strings.Split(strings.ReplaceAll(string(rawNotes), "\r\n", "\n"), "\n") {
		if s := strings.TrimSpace(l); s != "" {
			lines = append(lines, s)
		}
	}
	if len(lines) < 2 {
		return fmt.Errorf("条目文件需要标题和至少一条更新内容")
	}
	prev := vf.Current
	vf.Current = *ver
	vf.Versions = append([]study.Version{{
		Version: *ver,
		Label:   "Beta v" + *ver,
		Title:   lines[0],
		Date:    time.Now().Format("2006-01-02"),
		Items:   lines[1:],
	}}, vf.Versions...)

	if !*dry {
		if err := writeJSONPretty(versionsPath, vf); err != nil {
			return err
		}
		for _, mf := range []string{"package.json", "mygo.json"} {
			if err := updateManifestVersion(mf, *ver); err != nil {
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
		if err := syncDeployJSON(lib, versionsPath, filepath.Join("data", "deploy.json")); err != nil {
			return err
		}
	}
	for _, f := range []string{versionsPath, "package.json", "mygo.json", "data/library.yaka", "data/deploy.json"} {
		fmt.Printf("%s %s → %s\n", f, prev, *ver)
	}
	return nil
}

func updateManifestVersion(path, ver string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	doc["version"] = ver
	return writeJSONPretty(path, doc)
}
