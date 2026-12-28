package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStripCapitalStressText(t *testing.T) {
	cases := []struct {
		in      string
		out     string
		changed int
	}{
		{"Э́то ма́ма", "Это ма́ма", 1},
		{"Приве́т, Э́то ЮНЕ́СКО.", "Приве́т, Это ЮНЕ́СКО.", 1},
		{"У́чим уро́к", "Учим уро́к", 1},
		{"без стресса", "без стресса", 0},
		{"А́ а́", "А а́", 1},
	}
	for _, tc := range cases {
		got, n := stripCapitalStressText(tc.in)
		if got != tc.out || n != tc.changed {
			t.Errorf("stripCapitalStressText(%q) = %q, %d; want %q, %d", tc.in, got, n, tc.out, tc.changed)
		}
	}
}

func TestParseLegacyJSON(t *testing.T) {
	raw := []byte("// Built from korpus\nwindow.RU_ZH_THING = {\"a\":1,\"b\":[2,3]};\n")
	got, err := parseLegacyJSON[struct {
		A int   `json:"a"`
		B []int `json:"b"`
	}](raw)
	if err != nil || got.A != 1 || len(got.B) != 2 || got.B[1] != 3 {
		t.Fatalf("parseLegacyJSON = %+v, %v", got, err)
	}
	if _, err := parseLegacyJSON[map[string]any]([]byte("no json here")); err == nil {
		t.Fatal("want error for missing JSON object")
	}
}

func TestCompareSemver(t *testing.T) {
	if compareSemver("2.10.0", "2.9.9") <= 0 {
		t.Fatal("2.10.0 must sort after 2.9.9")
	}
	if compareSemver("2.22.1", "2.22.1") != 0 {
		t.Fatal("equal versions must compare equal")
	}
	if compareSemver("1.2.3", "1.2.4") >= 0 {
		t.Fatal("1.2.3 must sort before 1.2.4")
	}
	order := []string{"2.9.99", "2.22.1", "2026.12.27", "2026.12.27.1", "2026.12.27.2", "2026.12.28", "2027.01.01"}
	for i := 1; i < len(order); i++ {
		if compareSemver(order[i-1], order[i]) >= 0 || androidVersionCode(order[i-1]) >= androidVersionCode(order[i]) {
			t.Errorf("%s must sort before %s", order[i-1], order[i])
		}
	}
	if code := androidVersionCode("2099.12.31.9"); code > 2100000000 {
		t.Errorf("version code %d exceeds Android's limit", code)
	}
}

func TestBuildUsageFormsJS(t *testing.T) {
	root := t.TempDir()
	korpusDir := filepath.Join(root, "korpus")
	stageDir := filepath.Join(root, "stage")
	if err := os.MkdirAll(filepath.Join(korpusDir, "content", "lexicon"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(korpusDir, "content", "shared"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	lex := strings.Join([]string{
		`{"id":"ru.мама","ru":"ма́ма","pos":"NOUN","senses":[{"zh":"妈妈"}],"forms":{"sg.gen":"ма́мы"}}`,
		`{"id":"ru.читать","ru":"чита́ть","pos":"VERB","aspect":"ipf","partner":"прочита́ть","senses":[{"zh":"读"}],"forms":{"1sg":"чита́ю","3sg":"чита́ет"}}`,
		`{"id":"never","ru":"никто́","pos":"NOUN","senses":[{"zh":"没有人"}]}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(korpusDir, "content", "lexicon", "lexemes.jsonl"), []byte(lex), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(korpusDir, "content", "shared", "lemmas.tsv"), []byte("мамы\tма́ма\tc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deck := "window.RU_ZH_B1_LESSON1 = {\"cards\":[{\"ru\":\"м[а]ма и м[а]мы чит[а]ет называемый\",\"zh\":\"妈妈和妈妈们在读所谓的\"}]};\n"
	if err := os.WriteFile(filepath.Join(stageDir, "b1lesson1.js"), []byte(deck), 0o644); err != nil {
		t.Fatal(err)
	}
	parts := `window.RU_ZH_PARTICIPLES = {"называемый":[{"lemma":"называ́ть","pos":"PRTF","aspect":"ipf","partner":"назва́ть","zh":"起名，命名","part":"part.pass.pres"}],"неиспользуемый":[{"lemma":"использова́ть","pos":"PRTF","aspect":"ipf","zh":"使用"}]};`
	if err := os.WriteFile(filepath.Join(stageDir, "participles.js"), []byte(parts), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := buildUsageFormsJS(korpusDir, stageDir); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(stageDir, "usage-forms.js"))
	if err != nil {
		t.Fatal(err)
	}
	_, payload, ok := strings.Cut(string(raw), "window.RU_ZH_USAGE_FORMS = ")
	if !ok {
		t.Fatal("usage-forms.js missing assignment")
	}
	var out struct {
		Meta  map[string]any `json:"meta"`
		Forms map[string][]struct {
			Lemma   string `json:"lemma"`
			Pos     string `json:"pos"`
			Aspect  string `json:"aspect"`
			Partner string `json:"partner"`
			Zh      string `json:"zh"`
		} `json:"forms"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimSpace(payload), ";")), &out); err != nil {
		t.Fatal(err)
	}
	if out.Meta["phraseCards"] != float64(1) {
		t.Fatalf("phraseCards = %v", out.Meta["phraseCards"])
	}
	if got := out.Forms["мама"]; len(got) != 1 || got[0].Lemma != "ма́ма" || got[0].Zh != "妈妈" {
		t.Fatalf("мама form = %+v", got)
	}
	if got := out.Forms["мамы"]; len(got) != 1 || got[0].Lemma != "ма́ма" {
		t.Fatalf("inflected form = %+v", got)
	}
	if got := out.Forms["читает"]; len(got) != 1 || got[0].Pos != "VERB" || got[0].Partner != "прочита́ть" {
		t.Fatalf("verb form = %+v", got)
	}
	if _, ok := out.Forms["никто"]; ok {
		t.Fatal("unreferenced lexeme leaked into usage forms")
	}
	if got := out.Forms["называемый"]; len(got) != 1 || got[0].Pos != "PRTF" || got[0].Lemma != "называ́ть" || got[0].Aspect != "ipf" || got[0].Partner != "назва́ть" {
		t.Fatalf("participle form = %+v", got)
	}
	if _, ok := out.Forms["неиспользуемый"]; ok {
		t.Fatal("unreferenced participle leaked into usage forms")
	}
}

func TestBuildUsageFormsJSGovernment(t *testing.T) {
	root := t.TempDir()
	korpusDir := filepath.Join(root, "korpus")
	stageDir := filepath.Join(root, "stage")
	for _, d := range []string{
		filepath.Join(korpusDir, "content", "lexicon"),
		filepath.Join(korpusDir, "content", "shared"),
		filepath.Join(korpusDir, "rulint"),
		stageDir,
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	lex := strings.Join([]string{
		`{"id":"посоветовать.VERB","ru":"посове́товать","pos":"VERB","aspect":"pf","partner":"сове́товать","senses":[{"zh":"建议"}]}`,
		`{"id":"советовать.VERB","ru":"сове́товать","pos":"VERB","aspect":"ipf","partner":"посове́товать","senses":[{"zh":"建议"}]}`,
		`{"id":"рекомендовать.VERB","ru":"рекомендова́ть","pos":"VERB","aspect":"pf","gov":["кого́-что"],"senses":[{"zh":"推荐"}]}`,
		`{"id":"блюдо.NOUN","ru":"блю́до","pos":"NOUN","gov":["у кого"],"senses":[{"zh":"菜肴"}]}`,
		`{"id":"называть.VERB","ru":"называ́ть","pos":"VERB","aspect":"ipf","gov":["кого́-что"],"senses":[{"zh":"称作"}]}`,
		`{"id":"заряжать.VERB","ru":"заряжа́ть","pos":"VERB","aspect":"ipf","senses":[{"zh":"充电"}],"forms":{"3sg":"заряжа́ет"}}`,
		`{"id":"заряжать.VERB.2","ru":"заряжа́ть","pos":"VERB","aspect":"ipf","gov":["что"],"senses":[{"zh":"充电"}]}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(korpusDir, "content", "lexicon", "lexemes.jsonl"), []byte(lex), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(korpusDir, "content", "shared", "lemmas.tsv"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	gov := "# verb, cases, pattern\nпосоветовать\tacc dat ins\tкому что\nсоветовать\tacc dat ins\tкому что\n"
	if err := os.WriteFile(filepath.Join(korpusDir, "rulint", "government.tsv"), []byte(gov), 0o644); err != nil {
		t.Fatal(err)
	}
	deck := `window.RU_ZH_B1_LESSON1 = {"cards":[{"ru":"посоветовать советовать рекомендовать блюдо заряжает называемый","zh":"测试"}]};` + "\n"
	if err := os.WriteFile(filepath.Join(stageDir, "b1lesson1.js"), []byte(deck), 0o644); err != nil {
		t.Fatal(err)
	}
	parts := `window.RU_ZH_PARTICIPLES = {"называемый":[{"lemma":"называ́ть","pos":"PRTF","aspect":"ipf","zh":"称作"}]};`
	if err := os.WriteFile(filepath.Join(stageDir, "participles.js"), []byte(parts), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := buildUsageFormsJS(korpusDir, stageDir); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(stageDir, "usage-forms.js"))
	if err != nil {
		t.Fatal(err)
	}
	_, payload, ok := strings.Cut(string(raw), "window.RU_ZH_USAGE_FORMS = ")
	if !ok {
		t.Fatal("missing assignment")
	}
	var out struct {
		Forms map[string][]struct {
			Lemma string `json:"lemma"`
			Pos   string `json:"pos"`
			Gov   string `json:"gov"`
		} `json:"forms"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimSpace(payload), ";")), &out); err != nil {
		t.Fatal(err)
	}
	for form, want := range map[string]string{
		"посоветовать":  "кому что",
		"советовать":    "кому что",
		"рекомендовать": "кого-что",
		"называемый":    "кого-что",
		"заряжает":      "что",
	} {
		list := out.Forms[form]
		if len(list) == 0 || list[0].Gov != want {
			t.Errorf("%s gov = %+v, want %q", form, list, want)
		}
	}
	if list := out.Forms["блюдо"]; len(list) == 0 || list[0].Gov != "" {
		t.Errorf("noun gov should stay empty: %+v", list)
	}
}

func TestInspectStageInventory(t *testing.T) {
	stage := t.TempDir()
	files := map[string]string{
		"deck.js":             `window.RU_ZH_DECK = {"cards":[{"ru":"а","zh":"啊"},{"ru":"б","zh":"波"}]};`,
		"lesson12.js":         `window.RU_ZH_LESSON12 = {"cards":[{"ru":"в","zh":"维"}]};`,
		"b1lesson1.js":        `window.RU_ZH_B1_LESSON1 = {"cards":[{"ru":"г","zh":"格"}]};`,
		"b2lesson1.js":        `window.RU_ZH_B2_LESSON1 = {"cards":[{"ru":"д","zh":"德"},{"ru":"е","zh":"耶"}]};`,
		"phrase-sources.js":   `window.RU_PHRASE_SOURCES_EXTRA = {"x":[{}],"y":[{}],"z":[]};`,
		"not-a-deck-file.txt": "ignored",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(stage, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, keys, err := inspectStageInventory(stage)
	if err != nil {
		t.Fatal(err)
	}
	if keys != 3 {
		t.Fatalf("phraseSourceKeys = %d, want 3", keys)
	}
	want := map[string]int{"deck.js": 2, "lesson12.js": 1, "b1lesson1.js": 1, "b2lesson1.js": 2}
	if len(got) != len(want) {
		t.Fatalf("inventory = %v, want %v", got, want)
	}
	for name, n := range want {
		if got[name] != n {
			t.Errorf("inventory[%s] = %d, want %d", name, got[name], n)
		}
	}
}
