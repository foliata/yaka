package main

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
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

func runCmd(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if len(env) > 0 {
		cmd.Env = env
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func cmdAndroidPrepare(args []string) error {
	fs := flag.NewFlagSet("android-prepare", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := runCmd("", nil, "go", "run", "./cmd/site"); err != nil {
		return err
	}
	out := "android-www"
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	if err := copyAndroidDist("dist", out); err != nil {
		return err
	}
	vf, err := readVersionsJSON(filepath.Join("data", "versions.json"))
	if err == nil && vf.Current != "" {
		bgPath := filepath.Join("android", "app", "build.gradle")
		if raw, err := os.ReadFile(bgPath); err == nil {
			parts := parseSemver(vf.Current)
			code := parts[0]*10000 + parts[1]*100 + parts[2]
			bg := regexp.MustCompile(`versionCode\s+\d+`).ReplaceAllString(string(raw), fmt.Sprintf("versionCode %d", code))
			bg = regexp.MustCompile(`versionName\s+"[^"]*"`).ReplaceAllString(bg, fmt.Sprintf(`versionName "%s"`, vf.Current))
			if err := os.WriteFile(bgPath, []byte(bg), 0o644); err != nil {
				return err
			}
			fmt.Printf("android version stamp: %s code %d\n", vf.Current, code)
		}
	}
	return nil
}

func copyAndroidDist(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		base := filepath.Base(p)
		if d.IsDir() {
			if base == "sources" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if base == "sw.js" || (strings.HasSuffix(base, ".html") && base != "index.html") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, 0o644)
	})
}

func cmdAndroidRelease(args []string) error {
	fs := flag.NewFlagSet("android-release", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	sign := map[string]string{}
	if pass := os.Getenv("RUZH_STORE_PASS"); pass != "" {
		sign["RUZH_STORE_PASS"] = pass
		sign["RUZH_KEY_PASS"] = envDefault("RUZH_KEY_PASS", pass)
		sign["RUZH_ALIAS"] = envDefault("RUZH_ALIAS", "ruzhcards")
		if b64 := os.Getenv("RUZH_KEYSTORE_B64"); b64 != "" {
			raw, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				return err
			}
			ks := filepath.Join(os.TempDir(), "ruzhcards-release.keystore")
			if err := os.WriteFile(ks, raw, 0o600); err != nil {
				return err
			}
			sign["RUZH_KEYSTORE"] = ks
		} else if ks := os.Getenv("RUZH_KEYSTORE"); ks != "" {
			sign["RUZH_KEYSTORE"] = ks
		}
	} else if raw, err := os.ReadFile("D:/Tools/ruzhcards-signing.txt"); err == nil {
		for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok && strings.HasPrefix(k, "RUZH_") {
				sign[k] = strings.TrimSpace(v)
			}
		}
	}
	ks := sign["RUZH_KEYSTORE"]
	if ks == "" {
		ks = "D:/Tools/ruzhcards-release.keystore"
	}
	if _, err := os.Stat(ks); err != nil || sign["RUZH_STORE_PASS"] == "" {
		fmt.Fprintln(os.Stderr, "[android-release] 缺少签名材料，跳过正式 APK 构建")
		os.Exit(2)
	}
	env := append(os.Environ(),
		"JAVA_HOME="+envDefault("JAVA_HOME", "D:/Tools/jdk-21"),
		"ANDROID_HOME="+envDefault("ANDROID_HOME", "D:/Tools/android-sdk"),
		"GRADLE_USER_HOME="+envDefault("GRADLE_USER_HOME", "D:/Tools/gradle-home"),
		"RUZH_KEYSTORE="+ks,
		"RUZH_STORE_PASS="+sign["RUZH_STORE_PASS"],
		"RUZH_KEY_PASS="+envDefaultMap(sign, "RUZH_KEY_PASS", sign["RUZH_STORE_PASS"]),
		"RUZH_ALIAS="+envDefaultMap(sign, "RUZH_ALIAS", "ruzhcards"),
	)
	if err := cmdAndroidPrepare(nil); err != nil {
		return err
	}
	if err := runCmd("", env, "npx", "cap", "sync", "android"); err != nil {
		return err
	}
	gradle := "./gradlew"
	if os.PathSeparator == '\\' {
		gradle = `.\\gradlew.bat`
	}
	if err := runCmd("android", env, gradle, "assembleRelease", "--console=plain"); err != nil {
		return err
	}
	relDir := filepath.Join("android", "app", "build", "outputs", "apk", "release")
	apk := filepath.Join(relDir, "app-release.apk")
	rawAPK, err := os.ReadFile(apk)
	if err != nil {
		return fmt.Errorf("未生成 app-release.apk: %w", err)
	}
	vf, _ := readVersionsJSON(filepath.Join("data", "versions.json"))
	ver := vf.Current
	if ver == "" {
		ver = "unknown"
	}
	stable := filepath.Join(relDir, "Yaka-Android.apk")
	versioned := filepath.Join(relDir, "Yaka-Android-"+ver+".apk")
	if err := os.WriteFile(stable, rawAPK, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(versioned, rawAPK, 0o644); err != nil {
		return err
	}
	sum := sha256.Sum256(rawAPK)
	fmt.Printf("[android-release] APK v%s %.1fMB sha256 %s\n", ver, float64(len(rawAPK))/(1024*1024), hex.EncodeToString(sum[:]))
	if err := exec.Command("gh", "release", "view", "v"+ver, "--repo", "foliata/yaka").Run(); err == nil {
		return runCmd("", env, "gh", "release", "upload", "v"+ver, stable, versioned, "--repo", "foliata/yaka", "--clobber")
	}
	return nil
}

func envDefault(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}

func envDefaultMap(m map[string]string, k, fallback string) string {
	if v := m[k]; v != "" {
		return v
	}
	return fallback
}

// cmdPublish is the pure-Go replacement for scripts/gh-publish.mjs.
func cmdPublish(args []string) error {
	fset := flag.NewFlagSet("publish", flag.ContinueOnError)
	dry := fset.Bool("dry", false, "show diff without pushing")
	if err := fset.Parse(args); err != nil {
		return err
	}
	msg := "release: update"
	if fset.NArg() > 0 {
		msg = fset.Arg(0)
	}
	const owner, repo, branch = "foliata", "yaka", "main"
	allowDirs := []string{".agents", "web", "cmd", "internal", "scenes", "data", "sources", "tests", "docs", ".github"}
	topFileRe := regexp.MustCompile(`(?i)^[^/]+\.(html|css|js|json|webmanifest|ico|svg|md|go|mod|sum)$`)
	topSkipRe := regexp.MustCompile(`(?i)^(preview-|account-demo|version-popup-demo|俄汉记忆卡-单文件版|Yaka-单文件版|sweep)`)
	skipRe := regexp.MustCompile(`\.WebView2|\.lnk$|^data/window\.txt$|^package-lock\.json$|\.log$`)

	allowed := func(rel string) bool {
		if strings.HasPrefix(rel, ".agents/") {
			return rel == ".agents/design-system.json"
		}
		if skipRe.MatchString(rel) {
			return false
		}
		if !strings.Contains(rel, "/") {
			return (topFileRe.MatchString(rel) || rel == ".gitignore" || rel == ".gitattributes") && !topSkipRe.MatchString(rel)
		}
		top, _, _ := strings.Cut(rel, "/")
		return slices.Contains(allowDirs, top)
	}

	type localFile struct {
		rel string
		buf []byte
		sha string
	}
	var locals []localFile
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(p)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if !strings.Contains(rel, "/") && !slices.Contains(allowDirs, rel) {
				return filepath.SkipDir
			}
			if skipRe.MatchString(rel + "/") {
				return filepath.SkipDir
			}
			return nil
		}
		if !allowed(rel) {
			return nil
		}
		buf, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		h := sha1.New()
		fmt.Fprintf(h, "blob %d\x00", len(buf))
		h.Write(buf)
		locals = append(locals, localFile{rel: rel, buf: buf, sha: hex.EncodeToString(h.Sum(nil))})
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Printf("本地文件 %d 个\n", len(locals))

	var ref struct {
		Object struct{ SHA string } `json:"object"`
	}
	if err := ghAPI([]string{"api", fmt.Sprintf("repos/%s/%s/git/ref/heads/%s", owner, repo, branch)}, nil, &ref); err != nil {
		return err
	}
	var headCommit struct {
		Tree struct{ SHA string } `json:"tree"`
	}
	if err := ghAPI([]string{"api", fmt.Sprintf("repos/%s/%s/git/commits/%s", owner, repo, ref.Object.SHA)}, nil, &headCommit); err != nil {
		return err
	}
	var remoteTree struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			SHA  string `json:"sha"`
		} `json:"tree"`
	}
	if err := ghAPI([]string{"api", fmt.Sprintf("repos/%s/%s/git/trees/%s?recursive=1", owner, repo, headCommit.Tree.SHA)}, nil, &remoteTree); err != nil {
		return err
	}
	remote := map[string]string{}
	for _, it := range remoteTree.Tree {
		if it.Type == "blob" {
			remote[it.Path] = it.SHA
		}
	}

	var toUpload []localFile
	for _, f := range locals {
		if remote[f.rel] != f.sha {
			toUpload = append(toUpload, f)
		}
	}
	var toDelete []string
	for p := range remote {
		if _, err := os.Stat(filepath.FromSlash(p)); os.IsNotExist(err) {
			toDelete = append(toDelete, p)
		}
	}
	slices.Sort(toDelete)
	fmt.Printf("待上传 %d 个，待删除 %d 个\n", len(toUpload), len(toDelete))
	for _, f := range toUpload {
		fmt.Println("  +", f.rel)
	}
	for _, p := range toDelete {
		fmt.Println("  -", p)
	}
	if *dry || (len(toUpload) == 0 && len(toDelete) == 0) {
		return nil
	}
	var treeEntries []map[string]any
	for _, f := range toUpload {
		var blob struct{ SHA string }
		if err := ghAPI([]string{"api", "--method", "POST", fmt.Sprintf("repos/%s/%s/git/blobs", owner, repo), "--input", "-"},
			map[string]string{"content": base64.StdEncoding.EncodeToString(f.buf), "encoding": "base64"}, &blob); err != nil {
			return err
		}
		treeEntries = append(treeEntries, map[string]any{"path": f.rel, "mode": "100644", "type": "blob", "sha": blob.SHA})
	}
	for _, p := range toDelete {
		treeEntries = append(treeEntries, map[string]any{"path": p, "mode": "100644", "type": "blob", "sha": nil})
	}
	var newTree struct{ SHA string }
	if err := ghAPI([]string{"api", "--method", "POST", fmt.Sprintf("repos/%s/%s/git/trees", owner, repo), "--input", "-"},
		map[string]any{"base_tree": headCommit.Tree.SHA, "tree": treeEntries}, &newTree); err != nil {
		return err
	}
	var commit struct{ SHA string }
	if err := ghAPI([]string{"api", "--method", "POST", fmt.Sprintf("repos/%s/%s/git/commits", owner, repo), "--input", "-"},
		map[string]any{"message": msg, "tree": newTree.SHA, "parents": []string{ref.Object.SHA}}, &commit); err != nil {
		return err
	}
	if err := ghAPI([]string{"api", "--method", "PATCH", fmt.Sprintf("repos/%s/%s/git/refs/heads/%s", owner, repo, branch), "--input", "-"},
		map[string]any{"sha": commit.SHA, "force": false}, nil); err != nil {
		return err
	}
	fmt.Printf("已推送 commit %s\nhttps://github.com/%s/%s/commit/%s\n", commit.SHA, owner, repo, commit.SHA)
	return nil
}

func ghAPI(args []string, input any, out any) error {
	var body []byte
	if input != nil {
		var err error
		body, err = json.Marshal(input)
		if err != nil {
			return err
		}
	}
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		cmd := exec.Command("gh", args...)
		if body != nil {
			cmd.Stdin = bytes.NewReader(body)
		}
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			lastErr = fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
			if attempt < 3 {
				time.Sleep(5 * time.Second)
				continue
			}
			return lastErr
		}
		if out != nil && len(bytes.TrimSpace(stdout.Bytes())) > 0 {
			return json.Unmarshal(stdout.Bytes(), out)
		}
		return nil
	}
	return lastErr
}

func cmdAutoPublish(args []string) error {
	fs := flag.NewFlagSet("auto-publish", flag.ContinueOnError)
	checkOnly := fs.Bool("check", false, "only report publish readiness")
	dry := fs.Bool("dry", false, "build and verify without pushing")
	minVer := fs.Int("min-versions", 1, "minimum pending versions before publishing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	vf, err := readVersionsJSON(filepath.Join("data", "versions.json"))
	if err != nil {
		return err
	}
	var df deployFile
	if raw, err := os.ReadFile(filepath.Join("data", "deploy.json")); err == nil {
		_ = json.Unmarshal(raw, &df)
	}
	pending := 0
	for _, v := range vf.Versions {
		if compareSemver(v.Version, df.Web) > 0 {
			pending++
		}
	}
	needs := compareSemver(vf.Current, df.Web) > 0 && pending >= *minVer
	fmt.Printf("检查：local=%s web=%s 待发版本=%d/%d\n", vf.Current, df.Web, pending, *minVer)
	if *checkOnly || !needs {
		return nil
	}
	if err := cmdVersions(nil); err != nil {
		return err
	}
	if err := runCmd("", nil, "go", "run", "./cmd/site"); err != nil {
		return err
	}
	if err := runCmd("", nil, "go", "test", "-count=1", "./..."); err != nil {
		return err
	}
	if *dry {
		fmt.Println("dry-run-ok", vf.Current)
		return nil
	}
	if err := cmdPublish([]string{"release: Beta v" + vf.Current + "（自动发布）"}); err != nil {
		return err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	for i := 0; i < 20; i++ {
		time.Sleep(15 * time.Second)
		if resp, err := client.Get("https://foliata.github.io/yaka/data/versions.js"); err == nil {
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if strings.Contains(string(b), `"current": "`+vf.Current+`"`) {
				break
			}
		}
	}
	df.Web = vf.Current
	df.WebAt = time.Now().Format("2006-01-02")
	if err := writeJSONPretty(filepath.Join("data", "deploy.json"), df); err != nil {
		return err
	}
	return cmdPublish([]string{"chore(release): 双端状态对齐 v" + vf.Current})
}

// cmdScenes replaces scenes/build.mjs (icon + favicon generation and scene orchestration).
func cmdScenes(args []string) error {
	out := filepath.Join("web", "public", "icons", "scenes")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	type job struct {
		name, scene string
		w, spp      int
		ratio, exp  float64
		tile        int
	}
	const cover = 480.0 / 224.0
	jobs := []job{
		{"emblem", "emblem", 1024, 700, 1, 1, 240},
		{"neva", "neva", 1200, 300, cover, 1.05, 240},
		{"moscow", "moscow", 1200, 220, cover, 2.1, 240},
		{"birches", "birches", 1080, 44, cover, 0.8, 32},
	}
	for _, j := range jobs {
		if len(args) > 0 && !slices.Contains(args, j.name) {
			continue
		}
		ext := ".webp"
		if j.name == "emblem" {
			ext = ".png"
		}
		env := append(os.Environ(),
			"TILE="+strconv.Itoa(j.tile),
			"SIGMA=.12",
			"BLOOM="+map[bool]string{true: "0", false: "1"}[j.name == "emblem"],
		)
		if err := runCmd("", env, "node", filepath.Join("scenes", "render.cjs"),
			j.scene, strconv.Itoa(j.w), strconv.Itoa(j.spp), filepath.Join(out, j.name+ext),
			fmt.Sprintf("%g", j.ratio), fmt.Sprintf("%g", j.exp)); err != nil {
			return err
		}
		if j.name == "emblem" {
			if err := buildIconsFromEmblem(filepath.Join(out, "emblem.png")); err != nil {
				return err
			}
		}
	}
	return nil
}

func buildIconsFromEmblem(source string) error {
	ff := func(filter, target string) error {
		return runCmd("", nil, "ffmpeg", "-y", "-loglevel", "error", "-i", source, "-vf", filter, "-frames:v", "1", "-update", "1", target)
	}
	scale := func(n int) string { return fmt.Sprintf("scale=%d:%d:flags=lanczos", n, n) }
	maskable := fmt.Sprintf("scale=%d:-1:flags=lanczos,split[a][b];[b]drawbox=t=fill:color=0x5f0d12@1:replace=1,scale=512:512[c];[c][a]overlay=(W-w)/2:(H-h)/2", 410)
	if err := ff(scale(512), filepath.Join("web", "public", "icons", "icon-512.png")); err != nil {
		return err
	}
	if err := ff(scale(192), filepath.Join("web", "public", "icons", "icon-192.png")); err != nil {
		return err
	}
	if err := ff(maskable, filepath.Join("web", "public", "icons", "icon-maskable.png")); err != nil {
		return err
	}
	icoSizes := []int{16, 32, 48, 256}
	pngs := make([][]byte, len(icoSizes))
	for i, n := range icoSizes {
		tmp := filepath.Join(filepath.Dir(source), fmt.Sprintf("tmp-%d.png", n))
		if err := ff(scale(n), tmp); err != nil {
			return err
		}
		data, err := os.ReadFile(tmp)
		_ = os.Remove(tmp)
		if err != nil {
			return err
		}
		pngs[i] = data
	}
	head := make([]byte, 6+16*len(icoSizes))
	binary.LittleEndian.PutUint16(head[2:], 1)
	binary.LittleEndian.PutUint16(head[4:], uint16(len(icoSizes)))
	at := uint32(len(head))
	for i, n := range icoSizes {
		o := 6 + 16*i
		head[o] = byte(n)
		head[o+1] = byte(n)
		binary.LittleEndian.PutUint16(head[o+4:], 1)
		binary.LittleEndian.PutUint16(head[o+6:], 32)
		binary.LittleEndian.PutUint32(head[o+8:], uint32(len(pngs[i])))
		binary.LittleEndian.PutUint32(head[o+12:], at)
		at += uint32(len(pngs[i]))
	}
	var ico bytes.Buffer
	ico.Write(head)
	for _, d := range pngs {
		ico.Write(d)
	}
	if err := os.WriteFile(filepath.Join("web", "public", "favicon.ico"), ico.Bytes(), 0o644); err != nil {
		return err
	}
	tmp112 := filepath.Join(filepath.Dir(source), "tmp-112.png")
	if err := ff(scale(112), tmp112); err != nil {
		return err
	}
	small, err := os.ReadFile(tmp112)
	_ = os.Remove(tmp112)
	if err != nil {
		return err
	}
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><image width="64" height="64" href="data:image/png;base64,%s"/></svg>`, base64.StdEncoding.EncodeToString(small))
	if err := os.WriteFile(filepath.Join("web", "public", "favicon.svg"), []byte(svg), 0o644); err != nil {
		return err
	}
	return os.Remove(source)
}
