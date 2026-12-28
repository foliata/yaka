//go:build !js

package reader

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

func profileEnv(t *testing.T) (*study.Library, string) {
	t.Helper()
	dir := t.TempDir()
	old := configDir
	configDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { configDir = old })
	lib, err := study.Load(os.DirFS("../../data"))
	if err != nil {
		t.Fatal(err)
	}
	return lib, dir
}

func launchProfile(t *testing.T, lib *study.Library, w, h int) (*App, *ui.Tester, func(...string)) {
	t.Helper()
	app, err := New(lib, os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	app.SeenRails = true
	view := ui.NewTester(app.View, w, h)
	click := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			if err := view.Click(label); err != nil {
				t.Fatalf("%s: %v %q", label, err, view.Texts())
			}
		}
	}
	return app, view, click
}

func TestProfileMigratesLegacySingleUser(t *testing.T) {
	lib, _ := profileEnv(t)
	legacy := history{
		Format: "yaka-backup", Version: 2,
		Prefs:       &prefs{Mode: both, Trans: flipped, Scope: scopeNew, Shuffle: true},
		Gaps:        map[string][]int{"p:word\x01词": {1}},
		Progress:    map[string]record{"w:word": {Grade: 3, Seen: 4, Due: 999}},
		SeenVersion: lib.Current,
	}
	legacy.defaults()
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := save(stateKey, raw); err != nil {
		t.Fatal(err)
	}
	if err := save(stateKey+"-unreadable", []byte("old-bad")); err != nil {
		t.Fatal(err)
	}
	a, _, _ := launchProfile(t, lib, 390, 844)
	if a.profiles.ActiveID != defaultProfileID || len(a.profiles.Profiles) != 1 || a.profiles.Profiles[0].Name != "默认账号" {
		t.Fatal(a.profiles)
	}
	got, err := load(profileStateKey(defaultProfileID))
	if err != nil || string(got) != string(raw) {
		t.Fatalf("default profile did not keep legacy bytes: %v", err)
	}
	if a.Progress["w:word"].Grade != 3 || *a.Prefs != (prefs{Mode: both, Trans: flipped, Scope: scopeNew, Shuffle: true}) || len(a.Gaps["p:word\x01词"]) != 1 {
		t.Fatalf("legacy data lost: %+v %+v %+v", a.Progress, *a.Prefs, a.Gaps)
	}
	if bad, err := load(profileUnreadableKey(defaultProfileID)); err != nil || string(bad) != "old-bad" {
		t.Fatal(string(bad), err)
	}
	// Old keys are never imported again after the learner clears progress.
	h := a.history
	h.Progress = map[string]record{}
	if !a.persist(h) {
		t.Fatal(a.message)
	}
	b, _, _ := launchProfile(t, lib, 390, 844)
	if len(b.Progress) != 0 || len(b.profiles.Profiles) != 1 {
		t.Fatal(b.Progress, b.profiles)
	}
	if legacyRaw, err := load(stateKey); err != nil || string(legacyRaw) != string(raw) {
		t.Fatal("legacy backup should remain read-only", err)
	}
}

func TestProfileLegacyKeysOnlyMigration(t *testing.T) {
	lib, _ := profileEnv(t)
	if err := save(progressKey, []byte(`{"w:x":{"g":3,"seen":2,"due":999}}`)); err != nil {
		t.Fatal(err)
	}
	if err := save("yaka-settings-v1", []byte(`{"displayMode":"both","scope":"new","shuffle":true}`)); err != nil {
		t.Fatal(err)
	}
	a, _, _ := launchProfile(t, lib, 390, 844)
	if a.Progress["w:x"].Grade != 3 || *a.Prefs != (prefs{Mode: both, Scope: scopeNew, Shuffle: true}) {
		t.Fatal(a.Progress, *a.Prefs)
	}
	if _, err := load(profileStateKey(defaultProfileID)); err != nil {
		t.Fatal(err)
	}
	if raw, _ := load(profilesKey); len(raw) == 0 {
		t.Fatal("profiles index missing")
	}
}

func TestProfileCreateSwitchIsolationAndRestart(t *testing.T) {
	lib, _ := profileEnv(t)
	a, _, _ := launchProfile(t, lib, 390, 844)
	if len(a.profiles.Profiles) != 1 || a.profiles.Profiles[0].ID != defaultProfileID {
		t.Fatal(a.profiles)
	}
	l := a.library.ByPath["/book/1/words/1"]
	a.start(l, 0)
	a.rate(l, 0, 3)
	defaultID := l.Cards[0].ID
	if a.Progress[defaultID].Grade != 3 {
		t.Fatalf("default account did not record grade: %+v", a.Progress)
	}
	if !a.createProfile("小明") {
		t.Fatal(a.profileError)
	}
	if a.profiles.ActiveID == defaultProfileID || len(a.profiles.Profiles) != 2 {
		t.Fatal(a.profiles)
	}
	if len(a.Progress) != 0 || a.current != (position{}) || a.router.Path() != "/" || a.undo != nil || a.session != nil {
		t.Fatalf("new account inherited runtime state: %+v %v %v", a.current, a.router.Path(), a.undo)
	}
	xiaomingID := a.profiles.ActiveID
	lb := a.library.ByPath["/book/3/phrases/1"]
	a.start(lb, 0)
	a.rate(lb, 0, 2)
	bID := lb.Cards[0].ID
	if a.Progress[bID].Grade != 2 {
		t.Fatal(a.Progress)
	}
	if !a.switchProfile(defaultProfileID) {
		t.Fatal(a.profileError)
	}
	if a.Progress[defaultID].Grade != 3 || a.Progress[bID].Grade != 0 {
		t.Fatal("switch back restored the wrong progress", a.Progress)
	}
	if !a.switchProfile(xiaomingID) {
		t.Fatal(a.profileError)
	}
	if a.Progress[bID].Grade != 2 || len(a.Progress) != 1 {
		t.Fatal("second account progress lost", a.Progress)
	}
	restarted, _, _ := launchProfile(t, lib, 390, 844)
	if restarted.profiles.ActiveID != xiaomingID || restarted.Progress[bID].Grade != 2 {
		t.Fatal(restarted.profiles, restarted.Progress)
	}
}

func TestProfileRenameDeleteAndValidation(t *testing.T) {
	lib, _ := profileEnv(t)
	a, _, _ := launchProfile(t, lib, 390, 844)
	if a.createProfile("") || a.createProfile("   ") || a.createProfile(strings.Repeat("名", 25)) {
		t.Fatal("invalid names accepted")
	}
	if !a.createProfile("小明") {
		t.Fatal(a.profileError)
	}
	xiaomingID := a.profiles.ActiveID
	if a.createProfile("小明") || a.createProfile(" 小明 ") {
		t.Fatal("duplicate name accepted")
	}
	if !a.renameProfile(xiaomingID, "小明同学") {
		t.Fatal(a.profileError)
	}
	if at := profilesForID(a.profiles, xiaomingID); at < 0 || a.profiles.Profiles[at].Name != "小明同学" {
		t.Fatal(a.profiles)
	}
	if a.renameProfile(xiaomingID, "默认账号") {
		t.Fatal("rename to an existing name accepted")
	}
	if !a.deleteProfile(defaultProfileID) {
		t.Fatal(a.profileError)
	}
	if profilesForID(a.profiles, defaultProfileID) >= 0 || a.profiles.ActiveID != xiaomingID {
		t.Fatal(a.profiles)
	}
	if b, _ := load(profileStateKey(defaultProfileID)); len(b) != 0 {
		t.Fatal("deleted account data remained")
	}
	if a.deleteProfile(xiaomingID) {
		t.Fatal("deleting the only account must fail")
	}
	if !a.createProfile("第三个") {
		t.Fatal(a.profileError)
	}
	thirdID := a.profiles.ActiveID
	if !a.deleteProfile(thirdID) {
		t.Fatal(a.profileError)
	}
	if a.profiles.ActiveID == thirdID || profilesForID(a.profiles, thirdID) >= 0 {
		t.Fatal(a.profiles)
	}
	if b, _ := load(profileStateKey(thirdID)); len(b) != 0 {
		t.Fatal("active deleted account data remained")
	}
}

func TestProfileCorruptTargetStaysCurrent(t *testing.T) {
	lib, _ := profileEnv(t)
	a, _, _ := launchProfile(t, lib, 390, 844)
	if !a.createProfile("坏账号") {
		t.Fatal(a.profileError)
	}
	badID := a.profiles.ActiveID
	if !a.switchProfile(defaultProfileID) {
		t.Fatal(a.profileError)
	}
	if err := save(profileStateKey(badID), []byte("broken")); err != nil {
		t.Fatal(err)
	}
	before := a.profiles.ActiveID
	if a.switchProfile(badID) || a.profiles.ActiveID != before {
		t.Fatal("switched to a corrupt account")
	}
	if a.profileError == "" {
		t.Fatal("expected an error message")
	}
}

func TestProfileBackupAndImportOnlyCurrent(t *testing.T) {
	lib, _ := profileEnv(t)
	a, _, _ := launchProfile(t, lib, 390, 844)
	l := a.library.ByPath["/book/1/words/1"]
	a.start(l, 0)
	a.rate(l, 0, 3)
	aid := l.Cards[0].ID
	if !a.createProfile("B") {
		t.Fatal(a.profileError)
	}
	lb := a.library.ByPath["/book/3/phrases/1"]
	a.start(lb, 0)
	a.rate(lb, 0, 2)
	bid := lb.Cards[0].ID
	raw, err := json.Marshal(a.history)
	if err != nil {
		t.Fatal(err)
	}
	restored, backup, err := decodeImport(string(raw), "", "", history{})
	if err != nil || !backup {
		t.Fatal(err)
	}
	if !a.confirmImport(restored, false) {
		t.Fatal(a.message)
	}
	if a.Progress[aid].Grade != 0 || a.Progress[bid].Grade != 2 {
		t.Fatal(a.Progress)
	}
	if !a.switchProfile(defaultProfileID) {
		t.Fatal(a.profileError)
	}
	if a.Progress[aid].Grade != 3 || a.Progress[bid].Grade != 0 {
		t.Fatal("import into B changed A", a.Progress)
	}
}

func TestProfileUIEntryAndCreate(t *testing.T) {
	lib, _ := profileEnv(t)
	a, view, click := launchProfile(t, lib, 390, 844)
	click("更多", "设置")
	if !view.HasText("本机账号") {
		t.Fatal(view.Texts())
	}
	click("本机账号")
	if !view.HasText("默认账号") || !view.HasText("当前") || !view.HasText("添加账号") {
		t.Fatal(view.Texts())
	}
	if err := view.Click("新账号名称"); err != nil {
		t.Fatal(err)
	}
	view.Type("新用户")
	click("新建账号")
	if a.profiles.ActiveID == defaultProfileID || len(a.profiles.Profiles) != 2 {
		t.Fatal(a.profiles)
	}
	if a.router.Path() != "/" {
		t.Fatal("creating an account should return home", a.router.Path())
	}
	click("更多", "设置", "本机账号")
	if !view.HasText("新用户") || !view.HasText("当前") {
		t.Fatal(view.Texts())
	}
}

func TestProfileResetClearsTemporaryState(t *testing.T) {
	lib, _ := profileEnv(t)
	a, _, _ := launchProfile(t, lib, 390, 844)
	l := a.library.ByPath["/book/3/phrases/1"]
	a.start(l, 0)
	a.revealed = true
	a.gapMode = true
	a.filter = "длин"
	a.undo = &undoGrade{path: l.Path}
	a.opened[0] = true
	a.answers = map[string]int{"x": 1}
	if !a.createProfile("另一个") {
		t.Fatal(a.profileError)
	}
	if a.revealed || a.gapMode || a.filter != "" || a.undo != nil || len(a.opened) != 0 || len(a.answers) != 0 {
		t.Fatal(a.revealed, a.gapMode, a.filter, a.undo, a.opened, a.answers)
	}
}
