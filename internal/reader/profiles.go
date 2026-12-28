package reader

import (
	"bytes"
	cryptorand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/foliata/yaka/internal/study"
)

const (
	profilesKey      = "yaka-profiles-v1"
	defaultProfileID = "default"
)

type profile struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"createdAt,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
}

type profileIndex struct {
	Format   string    `json:"format"`
	Version  int       `json:"version"`
	ActiveID string    `json:"activeId"`
	Profiles []profile `json:"profiles"`
}

func defaultProfiles() profileIndex {
	now := time.Now().UnixMilli()
	return profileIndex{
		Format:   "yaka-profiles",
		Version:  1,
		ActiveID: defaultProfileID,
		Profiles: []profile{{ID: defaultProfileID, Name: "默认账号", CreatedAt: now, UpdatedAt: now}},
	}
}

func profileStateKey(id string) string      { return "yaka-profile-" + id + "-study-v2" }
func profileEarlyKey(id string) string      { return "yaka-profile-" + id + "-early-v1" }
func profileUnreadableKey(id string) string { return profileStateKey(id) + "-unreadable" }
func profilesForID(idx profileIndex, id string) int {
	return slices.IndexFunc(idx.Profiles, func(p profile) bool { return p.ID == id })
}

func saveProfileIndex(idx profileIndex) error {
	b, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	return save(profilesKey, b)
}

// ensureProfiles loads the local account index. On a first run it creates the
// default account and moves the single-user data into that account before the
// index is written, so a failed migration can be retried from the old keys.
func (a *App) ensureProfiles() error {
	raw, err := load(profilesKey)
	if err != nil {
		return err
	}
	if len(raw) > 0 {
		var idx profileIndex
		if err := json.Unmarshal(raw, &idx); err != nil {
			return err
		}
		if idx.Format != "yaka-profiles" || idx.Version != 1 || len(idx.Profiles) == 0 || profilesForID(idx, idx.ActiveID) < 0 {
			return errors.New("unknown profiles format")
		}
		a.profiles = idx
		return nil
	}
	p, err := a.migrateDefaultProfile()
	if err != nil {
		return err
	}
	idx := profileIndex{Format: "yaka-profiles", Version: 1, ActiveID: defaultProfileID, Profiles: []profile{p}}
	if err := saveProfileIndex(idx); err != nil {
		return err
	}
	a.profiles = idx
	return nil
}

func (a *App) migrateDefaultProfile() (profile, error) {
	legacyRaw, err := load(stateKey)
	if err != nil {
		return profile{}, err
	}
	legacyBad, err := load(stateKey + "-unreadable")
	if err != nil {
		return profile{}, err
	}
	now := time.Now().UnixMilli()
	p := profile{ID: defaultProfileID, Name: "默认账号", CreatedAt: now, UpdatedAt: now}
	var data []byte
	if len(legacyRaw) > 0 {
		var h history
		if json.Unmarshal(legacyRaw, &h) == nil && h.Version == 2 && h.Format == "yaka-backup" {
			changed := false
			if h.Prefs == nil {
				h.Prefs = previousPrefs()
				changed = true
			}
			if h.Gaps == nil {
				h.Gaps = previousGaps()
				if h.Gaps == nil {
					h.Gaps = map[string][]int{}
				}
				changed = true
			}
			if h.SeenVersion == "" {
				h.SeenVersion = a.seenVersion("", true)
				changed = true
			}
			h.defaults()
			if _, err := a.base.WithDecks(h.Decks, h.Deleted); err != nil {
				return profile{}, err
			}
			if changed {
				if data, err = json.Marshal(h); err != nil {
					return profile{}, err
				}
			} else {
				data = legacyRaw
			}
		} else {
			// Keep unreadable bytes intact so recovery can still export them.
			data = legacyRaw
		}
	} else {
		h, err := a.legacyHistory()
		if err != nil {
			return profile{}, err
		}
		if data, err = json.Marshal(h); err != nil {
			return profile{}, err
		}
	}
	dest := profileStateKey(defaultProfileID)
	if err := save(dest, data); err != nil {
		return profile{}, err
	}
	if data != nil {
		got, err := load(dest)
		if err != nil {
			return profile{}, err
		}
		if len(got) == 0 {
			return profile{}, errors.New("账号数据校验失败")
		}
	}
	if len(legacyBad) > 0 {
		if err := save(profileUnreadableKey(defaultProfileID), legacyBad); err != nil {
			return profile{}, err
		}
	}
	return p, nil
}

// legacyHistory rebuilds the old single-user record from unprefixed keys.
func (a *App) legacyHistory() (history, error) {
	var h history
	h.Prefs = previousPrefs()
	var old previous
	for key, target := range map[string]any{
		progressKey:          &h.Progress,
		positionKey:          &h.Last,
		"yaka-decks-v0.3":    &old.Decks,
		"yaka-deleted-v1":    &old.Deleted,
		"yaka-progress-v0.2": &old.Progress,
		"yaka-schedule-v0.3": &old.Schedule,
		"yaka-plan-v1":       &old.Plan,
	} {
		if err := readJSON(key, target); err != nil {
			switch key {
			case positionKey:
				h.Last = position{}
			case "yaka-plan-v1":
				old.Plan = plan{}
			case "yaka-schedule-v0.3":
				old.Schedule = nil
			default:
				return history{}, err
			}
		}
	}
	if len(old.Decks) == 0 {
		var d study.Deck
		if readJSON("yaka-beta-v0.1", &d) == nil && len(d.Cards) > 0 {
			d.ID = "lesson4"
			old.Decks = []study.Deck{d}
		}
	}
	old.migrate(&h)
	if mode, _ := load("yaka-open-mode-v1"); string(mode) == "book" {
		b, _ := load("yaka-book-default-v1")
		fmt.Sscanf(string(b), "b%d", &h.DefaultBook)
	}
	if h.Gaps == nil {
		h.Gaps = previousGaps()
		if h.Gaps == nil {
			h.Gaps = map[string][]int{}
		}
	}
	h.SeenVersion = a.seenVersion("", false)
	h.defaults()
	lib, err := a.base.WithDecks(h.Decks, h.Deleted)
	if err != nil {
		return history{}, err
	}
	if lib.ByPath[h.Last.Path] == nil {
		h.Last = previousPosition(lib)
	}
	return h, nil
}

// profileHistory reads one account without borrowing unprefixed old keys.
func (a *App) profileHistory(id string) (history, *study.Library, []byte, error) {
	raw, err := load(profileStateKey(id))
	if err != nil {
		return history{}, nil, nil, err
	}
	var h history
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &h); err != nil {
			return history{}, nil, raw, err
		}
		if h.Version != 2 || h.Format != "yaka-backup" {
			return history{}, nil, raw, errors.New("unknown format")
		}
	} else {
		h.Prefs = &prefs{}
	}
	if h.Prefs == nil {
		h.Prefs = &prefs{}
	}
	if h.Gaps == nil {
		h.Gaps = map[string][]int{}
	}
	if h.SeenVersion == "" {
		h.SeenVersion = a.base.Current
	}
	h.defaults()
	lib, err := a.base.WithDecks(h.Decks, h.Deleted)
	if err != nil {
		return history{}, nil, nil, err
	}
	return h, lib, raw, nil
}

func (a *App) freshHistory() history {
	var h history
	h.Prefs = &prefs{}
	h.Gaps = map[string][]int{}
	h.SeenVersion = a.base.Current
	h.defaults()
	return h
}

func (a *App) resetProfileRuntime() {
	a.current = position{}
	a.session = nil
	a.quiz = false
	a.answers = nil
	a.undo = nil
	a.stayed = false
	a.revealed = false
	a.reference = 0
	a.filter = ""
	a.word = -1
	a.jumping = false
	a.jump = ""
	a.gapMode = false
	a.focus = false
	a.focusMode = 0
	a.sessionMode = 0
	a.opened = map[int]bool{}
	a.editor = editor{}
	a.search = searchState{}
	a.sheet = ""
	a.sheetOpen = false
	a.bookID = 0
	a.rails = rails{}
	a.source = nil
	a.message = ""
	a.readOnly = false
	a.revision++
	a.orderKey = ""
	a.orderCache = nil
	a.seed = rand.Uint64()
	a.previousRoute = ""
	a.practice = practiceOptions{}
	a.resume()
	a.practice.init(a)
	a.router.Replace("/")
}

func (a *App) profileNameError(name, excludeID string) string {
	n := utf8.RuneCountInString(name)
	if n < 1 || n > 24 {
		return "账号名称需要 1–24 个字符"
	}
	for _, p := range a.profiles.Profiles {
		if p.ID != excludeID && strings.EqualFold(strings.TrimSpace(p.Name), name) {
			return "已经有同名账号了"
		}
	}
	return ""
}

func newProfileID(idx profileIndex) (string, error) {
	for attempt := 0; attempt < 20; attempt++ {
		b := make([]byte, 6)
		if _, err := cryptorand.Read(b); err != nil {
			return "", err
		}
		id := "p-" + hex.EncodeToString(b)
		if profilesForID(idx, id) < 0 {
			return id, nil
		}
	}
	return "", errors.New("无法生成账号编号")
}

func (a *App) switchProfile(id string) bool {
	if id == a.profiles.ActiveID {
		a.profileError = ""
		return true
	}
	if profilesForID(a.profiles, id) < 0 {
		a.profileError = "找不到这个账号"
		return false
	}
	h, lib, raw, err := a.profileHistory(id)
	if err != nil {
		a.profileError = "无法读取这个账号：" + err.Error()
		return false
	}
	idx := a.profiles
	idx.ActiveID = id
	if err := saveProfileIndex(idx); err != nil {
		a.profileError = "保存账号索引失败：" + err.Error()
		return false
	}
	a.profiles = idx
	a.history = h
	a.library = lib
	a.saved = raw
	a.resetProfileRuntime()
	a.profileError = ""
	a.profileRenaming = ""
	a.profileDeleting = ""
	return true
}

func (a *App) createProfile(name string) bool {
	name = strings.TrimSpace(name)
	if msg := a.profileNameError(name, ""); msg != "" {
		a.profileError = msg
		return false
	}
	id, err := newProfileID(a.profiles)
	if err != nil {
		a.profileError = err.Error()
		return false
	}
	h := a.freshHistory()
	lib, err := a.base.WithDecks(h.Decks, h.Deleted)
	if err != nil {
		a.profileError = err.Error()
		return false
	}
	data, err := json.Marshal(h)
	if err != nil {
		a.profileError = err.Error()
		return false
	}
	key := profileStateKey(id)
	if err := save(key, data); err != nil {
		a.profileError = "保存新账号失败：" + err.Error()
		return false
	}
	if got, err := load(key); err != nil || !bytes.Equal(got, data) {
		remove(key)
		a.profileError = "新账号数据校验失败"
		return false
	}
	now := time.Now().UnixMilli()
	idx := a.profiles
	idx.Profiles = append(slices.Clone(idx.Profiles), profile{ID: id, Name: name, CreatedAt: now, UpdatedAt: now})
	idx.ActiveID = id
	if err := saveProfileIndex(idx); err != nil {
		remove(key)
		a.profileError = "保存账号索引失败：" + err.Error()
		return false
	}
	a.profiles = idx
	a.history = h
	a.library = lib
	a.saved = data
	a.profileNew = ""
	a.resetProfileRuntime()
	a.profileError = ""
	a.profileRenaming = ""
	a.profileDeleting = ""
	return true
}

func (a *App) renameProfile(id, name string) bool {
	name = strings.TrimSpace(name)
	if msg := a.profileNameError(name, id); msg != "" {
		a.profileError = msg
		return false
	}
	at := profilesForID(a.profiles, id)
	if at < 0 {
		a.profileError = "找不到这个账号"
		return false
	}
	idx := a.profiles
	profiles := slices.Clone(idx.Profiles)
	profiles[at].Name = name
	profiles[at].UpdatedAt = time.Now().UnixMilli()
	idx.Profiles = profiles
	if err := saveProfileIndex(idx); err != nil {
		a.profileError = "保存账号索引失败：" + err.Error()
		return false
	}
	a.profiles = idx
	a.profileRenaming = ""
	a.profileError = ""
	return true
}

func removeProfileData(id string) error {
	if err := removePrefix("yaka-profile-" + id + "-"); err != nil {
		return err
	}
	if id == defaultProfileID {
		for _, key := range []string{
			stateKey, stateKey + "-unreadable", progressKey, positionKey,
			"yaka-decks-v0.3", "yaka-deleted-v1", "yaka-progress-v0.2", "yaka-schedule-v0.3",
			"yaka-plan-v1", "yaka-beta-v0.1", "yaka-open-mode-v1", "yaka-book-default-v1",
			"yaka-ui-v0.2", "yaka-settings-v1", "yaka-translations-pos-v1", "yaka-gap-v1",
			"yaka-version-muted-v1", "yaka-version-seen-v1", "yaka-last-v1",
		} {
			if err := remove(key); err != nil {
				return err
			}
		}
	}
	return nil
}

func (a *App) deleteProfile(id string) bool {
	idx := a.profiles
	if len(idx.Profiles) <= 1 {
		a.profileError = "至少需要保留一个账号"
		return false
	}
	at := profilesForID(idx, id)
	if at < 0 {
		a.profileError = "找不到这个账号"
		return false
	}
	deletingCurrent := idx.ActiveID == id
	var next profile
	var h history
	var lib *study.Library
	var raw []byte
	if deletingCurrent {
		for _, p := range idx.Profiles {
			if p.ID != id {
				next = p
				break
			}
		}
		var err error
		h, lib, raw, err = a.profileHistory(next.ID)
		if err != nil {
			a.profileError = "无法读取要切换到的账号：" + err.Error()
			return false
		}
	}
	newIdx := idx
	newIdx.Profiles = slices.Delete(slices.Clone(idx.Profiles), at, at+1)
	if deletingCurrent {
		newIdx.ActiveID = next.ID
	}
	if err := saveProfileIndex(newIdx); err != nil {
		a.profileError = "保存账号索引失败：" + err.Error()
		return false
	}
	a.profiles = newIdx
	cleanupErr := removeProfileData(id)
	if deletingCurrent {
		a.history = h
		a.library = lib
		a.saved = raw
		a.resetProfileRuntime()
	}
	a.profileDeleting = ""
	a.profileRenaming = ""
	if cleanupErr != nil {
		a.profileError = "账号已删除，但清理本机数据失败：" + cleanupErr.Error()
	} else {
		a.profileError = ""
	}
	return true
}

func (a *App) profilesPage(c *ui.Context) {
	a.header(c, "本机账号")
	ui.Scroll(c).Grow(1).Gap(10).Padding(0, 0, 24).Children(func() {
		ui.Text(c, "账号只保存在这台设备上，不会上传；每个账号的进度、设置和自建卡组互相独立。").FontSize(mutedSize).TextColor(theme.TextMuted).LineHeight(1.5)
		if a.profileError != "" {
			ui.Text(c, a.profileError).TextColor(theme.Accent)
		}
		for _, p := range a.profiles.Profiles {
			item := p
			ui.Column(c.Key("profile-"+item.ID)).Gap(4).Padding(6, 0, 10, 0).Children(func() {
				if a.profileRenaming == item.ID {
					plain(ui.TextInput(c, &a.profileRenameText)).Label("账号名称").Placeholder("1–24 个字符").Height(actionHeight)
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if quiet(c, "取消").Clicked() {
							a.profileRenaming = ""
							a.profileError = ""
						}
						if primary(c, "保存名称").Clicked() {
							a.renameProfile(item.ID, a.profileRenameText)
						}
					})
					return
				}
				if a.profileDeleting == item.ID {
					ui.Textf(c, "删除「%s」会清除它的进度、设置、自建卡组和练习记录，无法恢复。", item.Name).FontSize(mutedSize).TextColor(theme.Accent).LineHeight(1.5)
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if quiet(c, "取消").Clicked() {
							a.profileDeleting = ""
							a.profileError = ""
						}
						if quiet(c, "确认删除").Clicked() {
							a.deleteProfile(item.ID)
						}
					})
					return
				}
				ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
					detail := ""
					if item.ID == a.profiles.ActiveID {
						detail = "当前"
					}
					if row(c, item.Name, detail) && item.ID != a.profiles.ActiveID {
						a.switchProfile(item.ID)
					}
					if quiet(c, "重命名").Clicked() {
						a.profileRenaming = item.ID
						a.profileRenameText = item.Name
						a.profileDeleting = ""
						a.profileError = ""
					}
					del := quiet(c, "删除").Disabled(len(a.profiles.Profiles) <= 1)
					if len(a.profiles.Profiles) <= 1 {
						del.Opacity(0.35)
					}
					if del.Clicked() {
						a.profileDeleting = item.ID
						a.profileRenaming = ""
						a.profileError = ""
					}
				})
			})
		}
		ui.Box(c).Height(4)
		ui.Text(c, "添加账号").FontWeight(600)
		plain(ui.TextInput(c, &a.profileNew)).Label("新账号名称").Placeholder("账号名称（1–24 个字符）").Height(actionHeight)
		if primary(c, "新建账号").Clicked() {
			a.createProfile(a.profileNew)
		}
	})
}
