package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/foliata/yaka/internal/study"
)

type korpusLock struct {
	Repository       string   `json:"repository"`
	Revision         string   `json:"revision"`
	Exporter         string   `json:"exporter"`
	Output           string   `json:"output"`
	OwnedByRuZhCards []string `json:"ownedByRuZhCards"`
	SearchRevision   string   `json:"searchRevision"`
	Inventory        struct {
		LessonCards      map[string]int `json:"lessonCards"`
		PhraseSourceKeys int            `json:"phraseSourceKeys"`
	} `json:"inventory"`
}

func cmdSyncKorpus(args []string) error {
	fs := flag.NewFlagSet("sync-korpus", flag.ContinueOnError)
	korpusDir := fs.String("korpus", "", "path to korpus checkout (default $KORPUS_DIR or ../korpus)")
	searchOnly := fs.Bool("search-only", false, "only refresh search indices")
	if err := fs.Parse(args); err != nil {
		return err
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	kdir := *korpusDir
	if kdir == "" {
		kdir = os.Getenv("KORPUS_DIR")
	}
	if kdir == "" {
		kdir = filepath.Join(root, "..", "korpus")
	}
	kdir, err = filepath.Abs(kdir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(kdir, "content", "lexicon", "lexemes.jsonl")); err != nil {
		return fmt.Errorf("找不到 korpus 目录 %s（需含 content/lexicon/lexemes.jsonl）", kdir)
	}

	revOut, err := exec.Command("git", "-C", kdir, "rev-parse", "HEAD").Output()
	if err != nil {
		return fmt.Errorf("git rev-parse HEAD in korpus: %w", err)
	}
	revision := strings.TrimSpace(string(revOut))

	stage, err := os.MkdirTemp(root, ".korpus-sync-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	cmd := exec.Command("go", "-C", "rulint", "run", "./cmd/rulint", "export-ru-zh-cards", stage)
	cmd.Dir = kdir
	cmd.Env = append(os.Environ(), "KORPUS="+kdir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("korpus export failed: %w", err)
	}

	dirtyOut, _ := exec.Command("git", "-C", kdir, "status", "--porcelain", "--", "content", "mappings", "rulint").Output()
	if len(bytes.TrimSpace(dirtyOut)) > 0 {
		return fmt.Errorf("请使用已提交的 Korpus 版本同步，确保锁文件对应实际数据")
	}

	stripped, err := stripCapitalStressDir(stage)
	if err != nil {
		return err
	}
	fmt.Printf("去掉词首大写重音 %d 处\n", stripped)

	// Build usage-forms.js inside stage from korpus lexicon + staged phrase decks.
	if err := buildUsageFormsJS(kdir, stage); err != nil {
		return fmt.Errorf("build usage-forms: %w", err)
	}

	// Inject versions.js into stage from data/versions.json so LoadLegacyJS has full versions.
	vf, err := readVersionsJSON(filepath.Join("data", "versions.json"))
	if err != nil {
		return err
	}
	vBytes, err := json.Marshal(vf)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stage, "versions.js"), append([]byte("window.RU_ZH_VERSIONS = "), append(vBytes, ';', '\n')...), 0o644); err != nil {
		return err
	}

	// Read inventory from stage before packing.
	invLessonCards, phraseSourceKeys, err := inspectStageInventory(stage)
	if err != nil {
		return err
	}

	lib, err := study.LoadLegacyJS(os.DirFS(stage))
	if err != nil {
		return fmt.Errorf("load staged korpus export: %w", err)
	}
	blob, err := lib.EncodeBinary()
	if err != nil {
		return fmt.Errorf("encode library.yaka: %w", err)
	}
	if err := atomicWriteFile(filepath.Join("data", "library.yaka"), blob, 0o644); err != nil {
		return err
	}

	// Update korpus.lock.json
	lockPath := "korpus.lock.json"
	var lock korpusLock
	if raw, err := os.ReadFile(lockPath); err == nil {
		_ = json.Unmarshal(raw, &lock)
	}
	if !*searchOnly {
		lock.Revision = revision
		lock.Inventory.LessonCards = invLessonCards
		lock.Inventory.PhraseSourceKeys = phraseSourceKeys
	}
	lock.SearchRevision = revision
	lock.OwnedByRuZhCards = []string{"data/versions.json", "data/deploy.json"}
	if err := writeJSONPretty(lockPath, lock); err != nil {
		return err
	}
	if err := syncDeployJSON(lib, filepath.Join("data", "versions.json"), filepath.Join("data", "deploy.json")); err != nil {
		return err
	}
	fmt.Printf("korpus sync complete: rev %s → data/library.yaka (%.2f MB)\n", revision[:7], float64(len(blob))/(1024*1024))
	return nil
}

// stripCapitalStressDir removes U+0301 on an initial capital Russian letter
// (e.g. Э́то -> Это), leaving ALL-CAPS acronyms like ЮНЕ́СКО untouched.
func stripCapitalStressDir(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".js") || name == "korpus-search.js" {
			continue
		}
		path := filepath.Join(dir, name)
		raw, err := os.ReadFile(path)
		if err != nil {
			return total, err
		}
		next, n := stripCapitalStressText(string(raw))
		if n > 0 {
			if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
				return total, err
			}
			total += n
		}
	}
	return total, nil
}

func isCyrillicUpper(r rune) bool { return (r >= 'А' && r <= 'Я') || r == 'Ё' }
func isCyrillicAny(r rune) bool {
	return (r >= 'А' && r <= 'я') || r == 'Ё' || r == 'ё' || r == '\u0301'
}

func stripCapitalStressText(s string) (string, int) {
	if !strings.ContainsRune(s, '\u0301') {
		return s, 0
	}
	rs := []rune(s)
	var out []rune
	changed := 0
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\u0301' && i > 0 && isCyrillicUpper(rs[i-1]) {
			prevWord := i >= 2 && isCyrillicAny(rs[i-2])
			nextUpper := i+1 < len(rs) && isCyrillicUpper(rs[i+1])
			if !prevWord && !nextUpper {
				if out == nil {
					out = make([]rune, 0, len(rs))
					out = append(out, rs[:i]...)
				}
				changed++
				continue
			}
		}
		if out != nil {
			out = append(out, rs[i])
		}
	}
	if out == nil {
		return s, 0
	}
	return string(out), changed
}

func inspectStageInventory(stage string) (map[string]int, int, error) {
	entries, err := os.ReadDir(stage)
	if err != nil {
		return nil, 0, err
	}
	lessonRe := regexp.MustCompile(`^(deck|b1lesson\d+|b2lesson\d+|lesson\d+)\.js$`)
	lessonCards := map[string]int{}
	for _, e := range entries {
		name := e.Name()
		if !lessonRe.MatchString(name) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(stage, name))
		if err != nil {
			return nil, 0, err
		}
		var deck struct {
			Cards []json.RawMessage `json:"cards"`
		}
		if deck, err = parseLegacyJSON[struct {
			Cards []json.RawMessage `json:"cards"`
		}](raw); err != nil {
			return nil, 0, fmt.Errorf("%s: %w", name, err)
		}
		if len(deck.Cards) == 0 {
			return nil, 0, fmt.Errorf("空卡组 %s", name)
		}
		lessonCards[name] = len(deck.Cards)
	}
	psRaw, err := os.ReadFile(filepath.Join(stage, "phrase-sources.js"))
	if err != nil {
		return nil, 0, err
	}
	ps, err := parseLegacyJSON[map[string]json.RawMessage](psRaw)
	if err != nil {
		return nil, 0, err
	}
	return lessonCards, len(ps), nil
}

// buildUsageFormsJS builds usage-forms.js inside stage directly from korpus
// lexicon/lexemes.jsonl + shared/lemmas.tsv + participles.js.
func buildUsageFormsJS(korpusDir, stageDir string) error {
	wordRe := regexp.MustCompile(`(?:[А-Яа-яЁёA-Za-z0-9]|\[[А-Яа-яЁё]\])+(?:[-–—](?:[А-Яа-яЁёA-Za-z0-9]|\[[А-Яа-яЁё]\])+)*`)
	deckRe := regexp.MustCompile(`^(lesson\d+|b1lesson\d+|b2lesson\d+|deck)\.js$`)
	bracketRe := regexp.MustCompile(`\[([^\]]+)\]`)
	spaceRe := regexp.MustCompile(`\s+`)

	norm := func(s string) string {
		s = bracketRe.ReplaceAllString(s, "$1")
		s = strings.ReplaceAll(s, "\u0300", "")
		s = strings.ReplaceAll(s, "\u0301", "")
		s = strings.ToLower(s)
		s = strings.ReplaceAll(s, "ё", "е")
		s = spaceRe.ReplaceAllString(strings.TrimSpace(s), " ")
		return s
	}

	needed := map[string]bool{}
	phraseCards := 0
	entries, err := os.ReadDir(stageDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !deckRe.MatchString(e.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(stageDir, e.Name()))
		if err != nil {
			continue
		}
		deck, err := parseLegacyJSON[struct {
			Cards []struct {
				Ru string `json:"ru"`
			} `json:"cards"`
		}](raw)
		if err != nil {
			continue
		}
		phraseCards += len(deck.Cards)
		for _, c := range deck.Cards {
			for _, tok := range wordRe.FindAllString(c.Ru, -1) {
				k := norm(tok)
				if k != "" && hasCyrillicLower(k) {
					needed[k] = true
				}
			}
		}
	}

	posKeep := map[string]bool{"NOUN": true, "ADJ": true, "VERB": true, "PRON": true, "NUM": true, "PROPN": true, "DET": true}
	type lexItem struct {
		ID, Ru, Pos, Aspect, Partner, Zh, Gov string
		Forms                                 map[string]string
	}
	var lex []*lexItem
	lemmaNorm := map[string][]*lexItem{}

	f, err := os.Open(filepath.Join(korpusDir, "content", "lexicon", "lexemes.jsonl"))
	if err != nil {
		return err
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var rec struct {
			ID      string                `json:"id"`
			Ru      string                `json:"ru"`
			Pos     string                `json:"pos"`
			Aspect  string                `json:"aspect"`
			Partner string                `json:"partner"`
			Gov     json.RawMessage       `json:"gov"`
			Senses  []struct{ Zh string } `json:"senses"`
			Forms   map[string]any        `json:"forms"`
		}
		if err := json.Unmarshal(line, &rec); err != nil {
			continue
		}
		if !posKeep[rec.Pos] || rec.Ru == "" {
			continue
		}
		zh := ""
		for _, s := range rec.Senses {
			if s.Zh != "" {
				zh = s.Zh
				break
			}
		}
		fm := make(map[string]string, len(rec.Forms))
		for k, v := range rec.Forms {
			if s, ok := v.(string); ok {
				fm[k] = s
			}
		}
		it := &lexItem{ID: rec.ID, Ru: rec.Ru, Pos: rec.Pos, Aspect: rec.Aspect, Partner: rec.Partner, Zh: zh, Forms: fm}
		if rec.Pos == "VERB" {
			it.Gov = govFromJSON(rec.Gov)
		}
		lex = append(lex, it)
		k := norm(it.Ru)
		lemmaNorm[k] = append(lemmaNorm[k], it)
	}
	_ = f.Close()
	if err := sc.Err(); err != nil {
		return err
	}

	govTable := map[string]string{}
	if gf, err := os.Open(filepath.Join(korpusDir, "rulint", "government.tsv")); err == nil {
		gsc := bufio.NewScanner(gf)
		gsc.Buffer(make([]byte, 0, 1<<20), 16<<20)
		for gsc.Scan() {
			line := strings.TrimSpace(gsc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Split(gsc.Text(), "	")
			if len(fields) < 3 {
				continue
			}
			key, value := norm(fields[0]), cleanGovText(fields[2])
			if key != "" && value != "" {
				govTable[key] = value
			}
		}
		_ = gf.Close()
	}
	for _, x := range lex {
		if x.Pos == "VERB" && x.Gov == "" {
			x.Gov = govTable[norm(x.Ru)]
		}
	}
	verbGov := map[string]string{}
	for _, x := range lex {
		if x.Pos == "VERB" && x.Gov != "" {
			verbGov[norm(x.Ru)] = x.Gov
		}
	}

	// Fill missing verb partner from reverse links.
	byPartner := map[string][]*lexItem{}
	for _, y := range lex {
		if y.Pos == "VERB" && y.Partner != "" {
			p := norm(y.Partner)
			byPartner[p] = append(byPartner[p], y)
		}
	}
	for _, x := range lex {
		if x.Pos != "VERB" || x.Partner != "" {
			continue
		}
		mine := norm(x.Ru)
		var found *lexItem
		for _, y := range byPartner[mine] {
			if y.Aspect != "" && x.Aspect != "" && y.Aspect == x.Aspect {
				continue
			}
			if found == nil || (y.Aspect != "" && x.Aspect != "" && y.Aspect != x.Aspect) {
				found = y
			}
		}
		if found != nil {
			x.Partner = found.Ru
		}
	}

	type usageOut struct {
		Lemma   string `json:"lemma"`
		Pos     string `json:"pos"`
		Aspect  string `json:"aspect,omitempty"`
		Partner string `json:"partner,omitempty"`
		Zh      string `json:"zh,omitempty"`
		Gov     string `json:"gov,omitempty"`
	}
	truncateZh := func(s string) string {
		rs := []rune(s)
		if len(rs) > 36 {
			return string(rs[:35]) + "…"
		}
		return s
	}
	aspectOverrides := map[string]string{"полистать": "листа́ть"}
	forms := map[string][]usageOut{}
	addForm := func(key string, x *lexItem) {
		if !needed[key] {
			return
		}
		e := usageOut{Lemma: x.Ru, Pos: x.Pos}
		if x.Pos == "VERB" {
			e.Aspect = x.Aspect
			if ov := aspectOverrides[norm(x.Ru)]; ov != "" {
				e.Partner = ov
			} else if x.Partner != "" {
				e.Partner = x.Partner
			}
		}
		if x.Zh != "" {
			e.Zh = truncateZh(x.Zh)
		}
		if x.Pos == "VERB" && x.Gov != "" {
			e.Gov = x.Gov
		}
		list := forms[key]
		for i, y := range list {
			if y.Lemma == e.Lemma && y.Pos == e.Pos {
				if list[i].Gov == "" && e.Gov != "" {
					list[i].Gov = e.Gov
					forms[key] = list
				}
				return
			}
		}
		forms[key] = append(list, e)
	}
	for _, x := range lex {
		addForm(norm(x.Ru), x)
		for _, v := range x.Forms {
			for _, part := range strings.Split(v, "/") {
				if k := norm(part); k != "" {
					addForm(k, x)
				}
			}
		}
	}
	for key, list := range forms {
		for i := range list {
			if (list[i].Pos == "VERB" || list[i].Pos == "PRTF") && list[i].Gov == "" {
				list[i].Gov = verbGov[norm(list[i].Lemma)]
			}
		}
		forms[key] = list
	}

	// Fallback from shared/lemmas.tsv
	if lf, err := os.Open(filepath.Join(korpusDir, "content", "shared", "lemmas.tsv")); err == nil {
		lsc := bufio.NewScanner(lf)
		for lsc.Scan() {
			line := strings.TrimSpace(lsc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			form, lemma, ok := strings.Cut(line, "\t")
			if !ok {
				continue
			}
			k := norm(form)
			if !needed[k] || len(forms[k]) > 0 {
				continue
			}
			if target := lemmaNorm[norm(lemma)]; len(target) > 0 {
				addForm(k, target[0])
			}
		}
		_ = lf.Close()
	}

	// Participle forms used by phrase cards, exported by korpus with their source verb.
	partRaw, err := os.ReadFile(filepath.Join(stageDir, "participles.js"))
	if err != nil {
		return fmt.Errorf("read participles.js: %w", err)
	}
	parts, err := parseLegacyJSON[map[string][]usageOut](partRaw)
	if err != nil {
		return fmt.Errorf("parse participles.js: %w", err)
	}
	partKeys := make([]string, 0, len(parts))
	for k := range parts {
		partKeys = append(partKeys, k)
	}
	slices.Sort(partKeys)
	participlesAdded := 0
	for _, key := range partKeys {
		k := norm(key)
		if !needed[k] {
			continue
		}
		for _, e := range parts[key] {
			if e.Pos == "" {
				e.Pos = "PRTF"
			}
			if e.Gov != "" {
				e.Gov = cleanGovText(e.Gov)
			}
			if e.Pos == "PRTF" && e.Gov == "" {
				e.Gov = verbGov[norm(e.Lemma)]
			}
			e.Zh = truncateZh(e.Zh)
			dup := false
			for _, y := range forms[k] {
				if y.Lemma == e.Lemma && y.Pos == e.Pos {
					dup = true
					break
				}
			}
			if !dup {
				forms[k] = append(forms[k], e)
				participlesAdded++
			}
		}
	}

	extra := map[string]usageOut{
		"волге":     {Lemma: "Во́лга", Pos: "PROPN", Zh: "伏尔加河"},
		"петру":     {Lemma: "Пётр", Pos: "PROPN", Zh: "彼得（人名）"},
		"саша":      {Lemma: "Са́ша", Pos: "PROPN", Zh: "萨沙（人名）"},
		"миша":      {Lemma: "Ми́ша", Pos: "PROPN", Zh: "米沙（人名）"},
		"кому-чему": {Lemma: "кто-что", Pos: "PRON", Zh: "谁；什么（代词模板）"},
		"кого-что":  {Lemma: "кто-что", Pos: "PRON", Zh: "谁；什么（代词模板）"},
		"кем-чем":   {Lemma: "кто-что", Pos: "PRON", Zh: "谁；什么（代词模板）"},
		"весь":      {Lemma: "ве́сь", Pos: "PRON", Zh: "整个，全部"},
		"всеми":     {Lemma: "ве́сь", Pos: "PRON", Zh: "整个，全部"},
		"всех":      {Lemma: "ве́сь", Pos: "PRON", Zh: "整个，全部"},
		"таким":     {Lemma: "тако́й", Pos: "PRON", Zh: "这样的，那样的"},
		"дневном":   {Lemma: "дневно́й", Pos: "ADJ", Zh: "白天的，一日的"},
	}
	for k, e := range extra {
		if needed[k] && len(forms[k]) == 0 {
			forms[k] = []usageOut{e}
		}
	}

	payload := map[string]any{
		"meta": map[string]any{
			"generatedAt": time.Now().Format("2006-01-02"),
			"source":      "korpus " + filepath.Base(korpusDir),
			"forms":       len(forms),
			"phraseCards": phraseCards,
		},
		"forms": forms,
	}
	var buf bytes.Buffer
	buf.WriteString("// Built from korpus by cmd/yaka sync-korpus\nwindow.RU_ZH_USAGE_FORMS = ")
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return err
	}
	b := bytes.TrimRight(buf.Bytes(), "\n")
	b = append(b, ';', '\n')
	if err := os.WriteFile(filepath.Join(stageDir, "usage-forms.js"), b, 0o644); err != nil {
		return err
	}
	keys := make([]string, 0, len(forms))
	for k := range forms {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	fmt.Printf("usage-forms: %d forms for %d phrase cards (%d participle entries)\n", len(keys), phraseCards, participlesAdded)
	return nil
}

func cleanGovText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "̀", ""), "́", "")
	return strings.TrimSpace(s)
}

func govFromJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		out := make([]string, 0, len(list))
		for _, v := range list {
			if v = cleanGovText(v); v != "" {
				out = append(out, v)
			}
		}
		return strings.Join(out, "; ")
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return cleanGovText(one)
	}
	return ""
}

func hasCyrillicLower(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Cyrillic) && unicode.IsLower(r) {
			return true
		}
	}
	return false
}
