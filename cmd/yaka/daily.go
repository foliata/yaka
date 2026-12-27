package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	repoSlug = "foliata/yaka"
	liveSite = "https://foliata.github.io/yaka/"
)

// nextNotes holds handwritten notes for the coming release, in the format of bump --entry-file.
var nextNotes = filepath.Join("data", "next-release.txt")

// beijing dates every release, wherever the command runs.
var beijing = time.FixedZone("CST", 8*60*60)

var versionRe = regexp.MustCompile(`^(\d{4}\.\d{2}\.\d{2})(\.[1-9])?$`)

// validVersion accepts YYYY.MM.DD, and YYYY.MM.DD.N for another release on the same day.
func validVersion(v string) bool {
	m := versionRe.FindStringSubmatch(v)
	if m == nil {
		return false
	}
	_, err := time.Parse("2006.01.02", m[1])
	return err == nil
}

// nextVersion names a release made now, after current.
func nextVersion(current string, now time.Time) (string, error) {
	day := now.In(beijing).Format("2006.01.02")
	if compareSemver(day, current) > 0 {
		return day, nil
	}
	have, today := parseSemver(current), parseSemver(day)
	next := day + "." + strconv.Itoa(have[3]+1)
	if !slices.Equal(have[:3], today[:3]) || !validVersion(next) {
		return "", fmt.Errorf("无法在 %s 之后为 %s 编版本号", current, day)
	}
	return next, nil
}

var commitPrefix = regexp.MustCompile(`^([a-z]+)(?:\([^)]*\))?!?:\s*`)

// notesFromCommits lists what a learner may notice. Upkeep is summed up in one line.
func notesFromCommits(subjects []string) (title string, items []string) {
	upkeep := strings.Fields("build chore ci docs refactor release style test")
	for _, s := range subjects {
		if m := commitPrefix.FindStringSubmatch(s); m != nil {
			if slices.Contains(upkeep, m[1]) {
				continue
			}
			s = s[len(m[0]):]
		}
		if s != "" && !slices.Contains(items, s) {
			items = append(items, s)
		}
	}
	if len(items) == 0 {
		items = []string{"内部维护，功能没有变化。"}
	}
	return "日常更新", items
}

func gitOutput(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}

// cmdDailyRelease prepares the day's stable release from main. It reports the version and
// commit to deploy through GITHUB_OUTPUT, or nothing when main has not moved since the last tag.
// A version without a tag never finished going out, so it is deployed again instead of bumped.
func cmdDailyRelease(args []string) error {
	fset := flag.NewFlagSet("daily-release", flag.ContinueOnError)
	dry := fset.Bool("dry", false, "print the plan without changing anything")
	if err := fset.Parse(args); err != nil {
		return err
	}
	if !*dry && os.Getenv("GITHUB_ACTIONS") != "true" {
		return fmt.Errorf("正式发版只在 GitHub Actions 里运行，本地请加 --dry")
	}
	vf, err := readVersionsJSON(filepath.Join("data", "versions.json"))
	if err != nil {
		return err
	}
	tag := "v" + vf.Current
	found, err := gitOutput("tag", "--list", tag)
	if err != nil {
		return err
	}
	if found == "" {
		fmt.Printf("%s 还没有发布完成，部署当前 main\n", tag)
		if *dry {
			return nil
		}
		if err := checkRelease(); err != nil {
			return err
		}
		return reportRelease(vf.Current)
	}
	log, err := gitOutput("log", "--no-merges", "--reverse", "--format=%s", tag+"..HEAD")
	if err != nil {
		return err
	}
	if log == "" {
		fmt.Printf("%s 之后没有新提交，今天不发版\n", tag)
		return nil
	}
	version, err := nextVersion(vf.Current, time.Now())
	if err != nil {
		return err
	}
	title, items := notesFromCommits(strings.Split(log, "\n"))
	_, err = os.Stat(nextNotes)
	handwritten := err == nil
	if handwritten {
		if title, items, err = readNotes(nextNotes); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	notes := title + "\n\n- " + strings.Join(items, "\n- ")
	fmt.Printf("%s → v%s\n%s\n", tag, version, notes)
	if *dry {
		return nil
	}

	if err := applyVersion(version, title, items); err != nil {
		return err
	}
	if handwritten {
		if err := os.Remove(nextNotes); err != nil {
			return err
		}
	}
	if err := checkRelease(); err != nil {
		return err
	}
	branch := fmt.Sprintf("release/v%s-%s-%s", version, os.Getenv("GITHUB_RUN_ID"), os.Getenv("GITHUB_RUN_ATTEMPT"))
	message := "release: v" + version
	for _, step := range [][]string{
		{"switch", "-c", branch},
		{"commit", "-am", message},
		{"push", "origin", branch},
	} {
		if err := runCmd("", nil, "git", step...); err != nil {
			return err
		}
	}
	commit, err := gitOutput("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if err := runCmd("", nil, "gh", "pr", "create", "--repo", repoSlug, "--base", "main", "--head", branch, "--title", message, "--body", notes); err != nil {
		return err
	}
	// A merge commit keeps the tested commit on main. GitHub needs a moment to find a new PR mergeable.
	for attempt := 1; ; attempt++ {
		err := runCmd("", nil, "gh", "pr", "merge", branch, "--repo", repoSlug, "--merge", "--delete-branch", "--match-head-commit", commit)
		if err == nil {
			break
		}
		if attempt == 5 {
			return fmt.Errorf("合并发版 PR: %w", err)
		}
		time.Sleep(10 * time.Second)
	}
	return reportRelease(version)
}

// checkRelease builds dist/ and tests the tree it came from.
func checkRelease() error {
	if err := runCmd("", nil, "go", "run", "./cmd/site"); err != nil {
		return err
	}
	return runCmd("", nil, "go", "test", "-count=1", "./...")
}

func reportRelease(version string) error {
	commit, err := gitOutput("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(os.Getenv("GITHUB_OUTPUT"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(f, "version=%s\ncommit=%s\n", version, commit); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// cmdDailyFinish waits for the live site to serve the release, then tags it and starts the
// desktop builds. A tag pushed with the workflow's own token would not start them.
func cmdDailyFinish(args []string) error {
	fset := flag.NewFlagSet("daily-finish", flag.ContinueOnError)
	version := fset.String("version", "", "released version")
	commit := fset.String("commit", "", "deployed commit")
	if err := fset.Parse(args); err != nil {
		return err
	}
	if !validVersion(*version) || *commit == "" {
		return fmt.Errorf("用法: go run ./cmd/yaka daily-finish --version YYYY.MM.DD --commit <sha>")
	}
	if err := waitLive(*version, 15*time.Minute); err != nil {
		return err
	}
	tag := "v" + *version
	if err := runCmd("", nil, "gh", "api", "repos/"+repoSlug+"/git/refs", "-f", "ref=refs/tags/"+tag, "-f", "sha="+*commit, "--silent"); err != nil {
		return err
	}
	return runCmd("", nil, "gh", "workflow", "run", "macos-build.yml", "--repo", repoSlug, "--ref", tag)
}

func waitLive(version string, limit time.Duration) error {
	client := &http.Client{Timeout: 10 * time.Second}
	want := fmt.Sprintf(`"current": %q`, version)
	for deadline := time.Now().Add(limit); ; time.Sleep(10 * time.Second) {
		resp, err := client.Get(fmt.Sprintf("%sdata/versions.js?t=%d", liveSite, time.Now().Unix()))
		if err == nil {
			body, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if readErr == nil && resp.StatusCode == http.StatusOK && strings.Contains(string(body), want) {
				fmt.Println(liveSite, "→", version)
				return nil
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s 在 %s 内没有更新到 %s", liveSite, limit, version)
		}
	}
}
