//go:build js && wasm

package reader

import (
	"strings"
	"sync"
	"syscall/js"
	"time"

	"github.com/egoist/mygo"
)

// Pure-Go browser audio engine replacing web/public/tango-audio.js:
// recording-first playback via <audio> with automatic fallback to browser
// speechSynthesis (on missing URL, load/play error, or 4.5s timeout),
// iOS playback audio session, and first-tap silent unlock.

const silentWAV = "data:audio/wav;base64,UklGRiQAAABXQVZFZm10IBAAAAABAAEAESsAACJWAAACABYAAAADAAgAZGF0YQAAAAA="

var (
	audioInitOnce sync.Once
	audioEl       js.Value
	audioSeq      uint64
	audioURL      string
	audioText     string
	audioTimer    *time.Timer
	audioDone     func()
	audioWin      *mygo.Window
	audioVoices   js.Value
	audioFuncs    []js.Func // kept alive for process lifetime
)

func keepAudioFunc(fn func(js.Value, []js.Value) any) js.Func {
	f := js.FuncOf(fn)
	audioFuncs = append(audioFuncs, f)
	return f
}

func initBrowserAudio() {
	audioInitOnce.Do(func() {
		defer func() { _ = recover() }()
		g := js.Global()

		// Ask iOS Safari to play audio even when the physical mute switch is on.
		if nav := g.Get("navigator"); nav.Truthy() {
			if sess := nav.Get("audioSession"); sess.Truthy() {
				func() {
					defer func() { _ = recover() }()
					sess.Set("type", "playback")
				}()
			}
		}

		audioCtor := g.Get("Audio")
		if audioCtor.Truthy() {
			audioEl = audioCtor.New()
			audioEl.Set("preload", "none")

			audioEl.Call("addEventListener", "playing", keepAudioFunc(func(js.Value, []js.Value) any {
				cancelFallbackTimer()
				return nil
			}))
			audioEl.Call("addEventListener", "ended", keepAudioFunc(func(js.Value, []js.Value) any {
				cancelFallbackTimer()
				notifyAudioEnded(audioSeq)
				return nil
			}))
			audioEl.Call("addEventListener", "error", keepAudioFunc(func(js.Value, []js.Value) any {
				cancelFallbackTimer()
				if audioURL != "" {
					audioURL = ""
					speakSynthesis(audioSeq, audioText, "ru-RU")
				}
				return nil
			}))
		}

		loadVoices := func() {
			defer func() { _ = recover() }()
			if synth := g.Get("speechSynthesis"); synth.Truthy() {
				audioVoices = synth.Call("getVoices")
			}
		}
		loadVoices()
		if synth := g.Get("speechSynthesis"); synth.Truthy() && synth.Get("addEventListener").Truthy() {
			synth.Call("addEventListener", "voiceschanged", keepAudioFunc(func(js.Value, []js.Value) any {
				loadVoices()
				return nil
			}))
		}

		// Silent first-tap unlock so iOS/mobile browsers permit subsequent audio.
		var unlock js.Func
		unlock = js.FuncOf(func(js.Value, []js.Value) any {
			defer func() {
				_ = recover()
				g.Call("removeEventListener", "pointerup", unlock, true)
				unlock.Release()
			}()
			speakSynthesis(0, "", "ru-RU")
			if audioEl.Truthy() && audioURL == "" {
				audioEl.Set("src", silentWAV)
				p := audioEl.Call("play")
				if p.Truthy() && p.Get("then").Truthy() {
					var pauseFn, noopFn js.Func
					pauseFn = js.FuncOf(func(js.Value, []js.Value) any {
						defer pauseFn.Release()
						defer noopFn.Release()
						audioEl.Call("pause")
						return nil
					})
					noopFn = js.FuncOf(func(js.Value, []js.Value) any {
						defer pauseFn.Release()
						defer noopFn.Release()
						return nil
					})
					p.Call("then", pauseFn, noopFn)
				}
			}
			return nil
		})
		g.Call("addEventListener", "pointerup", unlock, true)
	})
}

func cancelFallbackTimer() {
	if audioTimer != nil {
		audioTimer.Stop()
		audioTimer = nil
	}
}

func notifyAudioEnded(seq uint64) {
	if seq == 0 || seq != audioSeq || audioDone == nil || audioWin == nil {
		return
	}
	done, w := audioDone, audioWin
	audioDone, audioWin = nil, nil
	w.Update(done)
}

func pickRussianVoice(lang string) js.Value {
	g := js.Global()
	if !audioVoices.Truthy() || audioVoices.Length() == 0 {
		if synth := g.Get("speechSynthesis"); synth.Truthy() {
			audioVoices = synth.Call("getVoices")
		}
	}
	if !audioVoices.Truthy() {
		return js.Undefined()
	}
	want := strings.ToLower(lang)
	base, _, _ := strings.Cut(want, "-")
	var fallback js.Value
	n := audioVoices.Length()
	for i := 0; i < n; i++ {
		v := audioVoices.Index(i)
		vl := strings.ToLower(v.Get("lang").String())
		if vl == want {
			return v
		}
		if !fallback.Truthy() && strings.HasPrefix(vl, base) {
			fallback = v
		}
	}
	return fallback
}

func speakSynthesis(seq uint64, text, lang string) {
	defer func() { _ = recover() }()
	g := js.Global()
	synth := g.Get("speechSynthesis")
	uttCtor := g.Get("SpeechSynthesisUtterance")
	if !synth.Truthy() || !uttCtor.Truthy() {
		return
	}
	if lang == "" {
		lang = "ru-RU"
	}
	u := uttCtor.New(text)
	u.Set("lang", lang)
	if v := pickRussianVoice(lang); v.Truthy() {
		u.Set("voice", v)
	}
	u.Set("rate", 0.9)
	if seq != 0 {
		var endFn js.Func
		endFn = js.FuncOf(func(js.Value, []js.Value) any {
			endFn.Release()
			notifyAudioEnded(seq)
			return nil
		})
		u.Set("onend", endFn)
		u.Set("onerror", endFn)
	}
	synth.Call("cancel")
	synth.Call("speak", u)
}

const canSpeak = true

// speak plays the Wikimedia recording when available, falling back to browser
// speechSynthesis if missing, errored, or stalled past 4.5 seconds.
func speak(text, audio string, done func(), w *mygo.Window) {
	initBrowserAudio()
	cancelFallbackTimer()
	audioSeq++
	seq := audioSeq
	audioText = text
	audioDone = done
	audioWin = w

	if audio != "" && audioEl.Truthy() {
		audioURL = audio
		if audioEl.Get("src").String() != audio {
			audioEl.Set("src", audio)
		}
		func() {
			defer func() { _ = recover() }()
			audioEl.Set("currentTime", 0)
		}()
		p := audioEl.Call("play")
		if p.Truthy() && p.Get("catch").Truthy() {
			var catchFn js.Func
			catchFn = js.FuncOf(func(js.Value, []js.Value) any {
				catchFn.Release()
				if seq == audioSeq && audioURL == audio {
					cancelFallbackTimer()
					audioURL = ""
					speakSynthesis(seq, text, "ru-RU")
				}
				return nil
			})
			p.Call("catch", catchFn)
		}
		audioTimer = time.AfterFunc(4500*time.Millisecond, func() {
			if seq == audioSeq && audioURL == audio {
				audioURL = ""
				func() {
					defer func() { _ = recover() }()
					audioEl.Call("pause")
				}()
				speakSynthesis(seq, text, "ru-RU")
			}
		})
		return
	}

	audioURL = ""
	if audioEl.Truthy() {
		func() {
			defer func() { _ = recover() }()
			audioEl.Call("pause")
		}()
	}
	speakSynthesis(seq, text, "ru-RU")
}
