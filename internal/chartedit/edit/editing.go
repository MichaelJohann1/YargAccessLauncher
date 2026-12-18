package edit

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// Field is one line of the song details form.
type Field struct{ Label, Value string }

// snapshot is the song before a change, for undo.
type snapshot struct {
	mid, ini []byte
	label    string
	cursor   int
	audio    audioState
}

func (e *Editor) snap(label string) snapshot {
	return snapshot{e.Song.MIDI(), e.Song.Ini.Bytes(), label, e.cursor, e.audio}
}

func (e *Editor) restore(s snapshot) {
	if n, err := song.ReadMidi(s.mid, song.ReadIni(s.ini)); err == nil {
		e.Song = n
	}
	if s.audio.id != e.audio.id {
		e.host.Stop()
		_, was := e.padSeconds()
		e.setAudio(s.audio)
		if _, now := e.padSeconds(); now != was {
			e.shiftMarks(now - was) // the loop and selection follow the chart when a count-in comes or goes
		}
	}
	e.cursor = s.cursor
	e.changed()
}

// change runs one edit as an undo step: label says what it did ("added green").
func (e *Editor) change(label string, fn func()) {
	before := e.snap(label)
	fn()
	e.undo = append(e.undo, before)
	if len(e.undo) > 200 {
		e.undo = e.undo[1:]
	}
	e.redo = nil
	e.dirty = true
	e.changed()
}

// changed rebuilds what depends on the song after an edit.
func (e *Editor) changed() {
	e.rebuild()
	e.buildItems()
}

func (e *Editor) doUndo() {
	if len(e.undo) == 0 {
		e.say("Nothing to undo")
		return
	}
	s := e.undo[len(e.undo)-1]
	e.undo = e.undo[:len(e.undo)-1]
	cur := e.snap(s.label)
	e.redo = append(e.redo, cur)
	e.restore(s)
	e.dirty = true
	e.say("Undo: " + s.label)
}

func (e *Editor) doRedo() {
	if len(e.redo) == 0 {
		e.say("Nothing to redo")
		return
	}
	s := e.redo[len(e.redo)-1]
	e.redo = e.redo[:len(e.redo)-1]
	e.undo = append(e.undo, e.snap(s.label))
	e.restore(s)
	e.dirty = true
	e.say("Redo: " + s.label)
}

// Dirty says whether there are unsaved changes.
func (e *Editor) Dirty() bool { return e.dirty }

// Save writes the project's .sng (the chart, song.ini's entries, the audio kept) and the editor's
// state.
func (e *Editor) Save() bool {
	if e.File == "" {
		return false
	}
	project.UpdateIni(e.Song, e.AudioLength)
	if err := e.saveSong(); err != nil {
		e.say("Could not save: " + err.Error())
		return false
	}
	e.saveState()
	e.dirty = false
	e.host.Saved(e.File)
	return true
}

func (e *Editor) saveState() {
	if e.File == "" {
		return
	}
	st := project.ReadState(e.File)
	st.Cursor, st.Grid, st.Part, st.Diff, st.Edited = e.cursor, e.keyLen, e.part, e.diff, time.Now()
	if st.Created.IsZero() {
		st.Created = st.Edited
	}
	project.WriteState(e.File, st)
}

// LoadState puts the cursor, grid, part and difficulty where the project was left.
func (e *Editor) LoadState() {
	if e.File == "" {
		return
	}
	st := project.ReadState(e.File)
	if st.Part != "" {
		e.part = st.Part
	}
	if st.Diff >= 0 && st.Diff < 4 {
		e.diff = st.Diff
		if !e.isVocal() {
			e.want = st.Diff
		}
	}
	if st.Grid >= 0 && st.Grid < len(keyLengths) {
		e.keyLen = st.Grid
	}
	e.cursor = max(0, st.Cursor)
	e.buildItems()
}

func (e *Editor) save() {
	if e.Save() {
		e.say("Saved")
	}
}

// CloseRequest asks to save unsaved changes; it reports whether the editor may close.
func (e *Editor) CloseRequest() bool {
	if !e.dirty || e.ReadOnly {
		e.saveState()
		return true
	}
	switch e.host.AskSave() {
	case SaveYes:
		return e.Save()
	case SaveNo:
		return true
	}
	return false
}

// Answers to AskSave.
const (
	SaveYes = iota
	SaveNo
	SaveCancel
)

func (e *Editor) details() {
	ini := e.Song.Ini
	preview := ""
	if ms, err := strconv.Atoi(strings.TrimSpace(ini.Get("preview_start_time"))); err == nil && ms > 0 {
		preview = strconv.FormatFloat(float64(ms)/1000, 'f', -1, 64)
	}
	fields := []Field{{"Song name", ini.Get("name")}, {"Artist", ini.Get("artist")}, {"Album", ini.Get("album")},
		{"Year", ini.Get("year")}, {"Genre", ini.Get("genre")}, {"Charter", ini.Get("charter")},
		{"Preview start, seconds", preview}, {"Audio delay, milliseconds", ini.Get("delay")}}
	countIn := -1
	if len(e.audio.tracks) > 0 {
		countIn = len(fields)
		label := "Add a count-in, bars (1 or 2; blank for none)"
		if len(e.audio.pads) > 0 {
			label = "Count-in: 1 or 2 adds bars, 0 removes it, blank leaves it"
		}
		fields = append(fields, Field{label, ""})
	}
	rate := len(fields)
	ratings := project.Ratings(e.Song)
	for _, r := range ratings {
		fields = append(fields, Field{strings.ToUpper(r.Name[:1]) + r.Name[1:] + " skill rating, 0 to 6", strings.TrimSpace(ini.Get(r.Ini))})
	}
	if !e.host.EditFields("Song details", fields) {
		e.say("Cancelled")
		return
	}
	bars := 0
	if countIn >= 0 {
		v := strings.TrimSpace(fields[countIn].Value)
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 2 {
			bars = n
		} else if v == "0" && len(e.audio.pads) > 0 {
			bars = -1
		} else if v != "" {
			e.say("A count-in is 1 or 2 bars. Nothing changed")
			return
		}
	}
	defer func() {
		if bars > 0 {
			e.addCountIn(bars)
		} else if bars < 0 {
			e.removeCountIn()
		}
	}()
	var bad []string
	e.change("song details", func() {
		for i, key := range []string{"name", "artist", "album", "year", "genre", "charter"} {
			ini.Set(key, strings.TrimSpace(fields[i].Value))
		}
		if f, err := strconv.ParseFloat(strings.TrimSpace(fields[6].Value), 64); err == nil && f >= 0 {
			ini.Set("preview_start_time", strconv.Itoa(int(f*1000)))
		} else if strings.TrimSpace(fields[6].Value) == "" {
			ini.Delete("preview_start_time")
		}
		if d, err := strconv.Atoi(strings.TrimSpace(fields[7].Value)); err == nil {
			ini.Set("delay", strconv.Itoa(d))
		}
		for i, r := range ratings {
			v := strings.TrimSpace(fields[rate+i].Value)
			if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= 6 {
				ini.Set(r.Ini, strconv.Itoa(n))
			} else if v != "" {
				bad = append(bad, r.Name)
			}
		}
	})
	if len(bad) > 0 {
		e.say("Song details changed. Ratings are 0 to 6; not changed for " + joinWords(bad))
		return
	}
	e.say("Song details changed")
}

// Delay is the song.ini audio delay in seconds.
func (e *Editor) Delay() float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(e.Song.Ini.Get("delay")), 64)
	if err != nil {
		return 0
	}
	return float64(int64(f)) / 1000
}

func (e *Editor) nudgeOffset(ms int) {
	cur := int(math.Round(e.Delay() * 1000))
	e.change("audio offset", func() { e.Song.Ini.Set("delay", strconv.Itoa(cur+ms)) })
	word := "earlier"
	if ms < 0 {
		word = "later"
	}
	e.say(fmt.Sprintf("Chart %s, offset %d milliseconds", word, cur+ms))
}

// tempoAt is the index of the tempo change in effect at tick.
func (e *Editor) tempoAt(tick int) int {
	i := 0
	for k, t := range e.Song.Tempos {
		if t.Tick <= tick {
			i = k
		}
	}
	return i
}

func (e *Editor) nudgeTempo(bpm float64) {
	i := e.tempoAt(e.cursor)
	t := e.Song.Tempos[i]
	if t.Tick != e.cursor {
		e.say("No tempo change here. Backslash taps one")
		return
	}
	nb := math.Round((60e6/float64(t.US)+bpm)*100) / 100
	if nb < 10 || nb > 1000 {
		return
	}
	e.change("tempo", func() { e.Song.Tempos[i].US = int(math.Round(60e6 / nb)) })
	e.say("Tempo " + bpmText(e.Song.Tempos[i].US))
}

// setTempo puts a tempo change at tick (replacing one there).
func (e *Editor) setTempo(tick, us int) {
	for i, t := range e.Song.Tempos {
		if t.Tick == tick {
			e.Song.Tempos[i].US = us
			return
		}
	}
	e.Song.Tempos = append(e.Song.Tempos, song.Tempo{Tick: tick, US: us})
	sort.SliceStable(e.Song.Tempos, func(i, j int) bool { return e.Song.Tempos[i].Tick < e.Song.Tempos[j].Tick })
}

func (e *Editor) timeSignature() {
	bi := barAt(e.bars, e.cursor)
	tick := e.bars[bi].Tick
	e.host.Ask("Time signature", fmt.Sprintf("Time signature from measure %d, like 4/4 or 6/8:", bi+1), "", func(text string) {
		f := strings.FieldsFunc(text, func(r rune) bool { return r == '/' || r == ' ' })
		if len(f) != 2 {
			e.say("Type it like 4/4")
			return
		}
		num, err1 := strconv.Atoi(f[0])
		den, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil || num < 1 || num > 32 || den < 1 || den > 32 || den&(den-1) != 0 {
			e.say("Type it like 4/4. The bottom number is 1, 2, 4, 8, 16 or 32")
			return
		}
		e.change("time signature", func() {
			for i, g := range e.Song.Sigs {
				if g.Tick == tick {
					e.Song.Sigs[i].Num, e.Song.Sigs[i].Den = num, den
					return
				}
			}
			e.Song.Sigs = append(e.Song.Sigs, song.Sig{Tick: tick, Num: num, Den: den})
			sort.SliceStable(e.Song.Sigs, func(i, j int) bool { return e.Song.Sigs[i].Tick < e.Song.Sigs[j].Tick })
		})
		e.lastBar = -1
		e.say(fmt.Sprintf("%d %d time from measure %d", num, den, bi+1))
	})
}

// removeMarker removes the tempo and time signature changes at the cursor (not the first ones).
func (e *Editor) removeMarker() {
	var what []string
	for _, t := range e.Song.Tempos {
		if t.Tick == e.cursor && t.Tick > 0 {
			what = append(what, "tempo change")
		}
	}
	for _, g := range e.Song.Sigs {
		if g.Tick == e.cursor && g.Tick > 0 {
			what = append(what, "time signature")
		}
	}
	if len(what) == 0 {
		e.say("No tempo or time signature change here")
		return
	}
	label := strings.Join(what, " and ")
	e.change("removed "+label, func() {
		var ts []song.Tempo
		for _, t := range e.Song.Tempos {
			if t.Tick != e.cursor || t.Tick == 0 {
				ts = append(ts, t)
			}
		}
		e.Song.Tempos = ts
		var gs []song.Sig
		for _, g := range e.Song.Sigs {
			if g.Tick != e.cursor || g.Tick == 0 {
				gs = append(gs, g)
			}
		}
		e.Song.Sigs = gs
	})
	e.say("Removed " + label)
}

// markersAt says the tempo and time signature changes at tick, for moving onto them.
func (e *Editor) markersAt(tick int) string {
	var out []string
	for _, t := range e.Song.Tempos {
		if t.Tick == tick && tick > 0 {
			out = append(out, "tempo "+bpmText(t.US))
		}
	}
	for _, g := range e.Song.Sigs {
		if g.Tick == tick && tick > 0 {
			out = append(out, fmt.Sprintf("%d %d time", g.Num, g.Den))
		}
	}
	return strings.Join(out, ", ")
}

// --- tap tempo ---

// fitTaps is the beat length and the first beat's audio time from tap times, by least squares.
func fitTaps(taps []float64) (beat, first float64) {
	n := float64(len(taps))
	var sx, sy, sxx, sxy float64
	for i, t := range taps {
		x := float64(i)
		sx += x
		sy += t
		sxx += x * x
		sxy += x * t
	}
	beat = (n*sxy - sx*sy) / (n*sxx - sx*sx)
	first = (sy - beat*sx) / n
	return beat, first
}
