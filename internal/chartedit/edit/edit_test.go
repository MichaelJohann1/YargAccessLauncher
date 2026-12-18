package edit

import (
	"reflect"
	"strings"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

type fakeHost struct {
	said      []string
	playing   bool
	pos       float64
	played    []PlayRequest
	auditions int
	answer    string
	closed    bool
	choice    int
	choices   []int // answered in turn before choice
	mixes     int
	devices   []string
	fill      func([]Field)
	settings  func([]Setting)
	hits      int
}

func (h *fakeHost) Say(t string)                                       { h.said = append(h.said, t) }
func (h *fakeHost) Audition(at float64, p []*cuesynth.Play, s float64) { h.auditions++ }
func (h *fakeHost) Play(r PlayRequest)                                 { h.playing = true; h.played = append(h.played, r) }
func (h *fakeHost) Stop()                                              { h.playing = false }
func (h *fakeHost) Playing() bool                                      { return h.playing }
func (h *fakeHost) Position() float64                                  { return h.pos }
func (h *fakeHost) Ask(title, prompt, value string, done func(string)) { done(h.answer) }
func (h *fakeHost) AskLong(title, prompt string, done func(string))    { done(h.answer) }
func (h *fakeHost) ShowText(title, text string)                        { h.said = append(h.said, text) }
func (h *fakeHost) Close()                                             { h.closed = true }
func (h *fakeHost) last() string                                       { return h.said[len(h.said)-1] }
func (h *fakeHost) MixChanged()                                        { h.mixes++ }

func testSong() *song.Song {
	s := song.New()
	s.Events = []song.Event{}
	g := &song.FiveTrack{}
	for d := range g.Diffs {
		g.Diffs[d] = &song.FiveDiff{Force: map[int]song.Force{}}
	}
	ex := g.Diffs[song.Expert]
	// Measure 1 beat 1: green red chord; beat 2: yellow (natural HOPO? no, a beat apart: strum);
	// beat 2 and a half: blue held 1 and a half beats; measure 2 beat 1: open.
	ex.Gems = []song.Gem{{Tick: 0, Len: 60, Lane: 1}, {Tick: 0, Len: 60, Lane: 2}, {Tick: 480, Len: 60, Lane: 3},
		{Tick: 720, Len: 720, Lane: 4}, {Tick: 1920, Len: 60, Lane: 0}}
	g.Diffs[song.Hard].Gems = []song.Gem{{Tick: 0, Len: 60, Lane: 1}}
	s.Five["guitar"] = g
	s.Drums = &song.DrumTrack{}
	s.Drums.Diffs[song.Expert] = []song.DrumHit{{Tick: 0, Len: 60, Pad: song.PadKick}, {Tick: 0, Len: 60, Pad: song.PadYellow},
		{Tick: 480, Len: 60, Pad: song.PadBlue, Tom: true, Dyn: song.DynGhost}}
	s.Ini.Set("pro_drums", "True")
	s.Events = append(s.Events, song.Event{Tick: 1920, Status: 0xFF, Meta: 1, Data: []byte("[section Verse 1]")})
	return s
}

func TestMovingAndSpeech(t *testing.T) {
	h := &fakeHost{}
	e := New(testSong(), "Test", true, h, nil)
	e.Start()
	if !strings.Contains(h.last(), "Expert guitar, 4 notes") || !strings.Contains(h.last(), "measure 1, beat 1") {
		t.Fatalf("start: %q", h.last())
	}
	e.lastBar = 0
	want := []string{
		"beat 2, yellow",
		"beat 2 50%, blue, sustain 1 beat 50%",
		"Verse 1, measure 2, beat 1, open",
	}
	for _, w := range want {
		e.Key(KeyRight, 0)
		if h.last() != w {
			t.Errorf("Right: %q, want %q", h.last(), w)
		}
	}
	e.Key(KeyRight, 0)
	if h.last() != "No more notes" {
		t.Errorf("past the end: %q", h.last())
	}
	e.Key(KeyHome, 0)
	if h.last() != "Start, measure 1, beat 1, green red" {
		t.Errorf("Home: %q", h.last())
	}
	e.Key(KeyUp, Shift)
	e.Key(KeyUp, Shift)
	if h.last() != "red" {
		t.Errorf("Up Up: %q", h.last())
	}
	e.Key(KeyUp, Shift)
	if h.last() != "Highest" {
		t.Errorf("Up past the top: %q", h.last())
	}
	// Sixteenth grid: two steps is an eighth.
	e.Key(KeyRight, Ctrl)
	e.Key(KeyRight, Ctrl)
	if h.last() != "beat 1 50%" {
		t.Errorf("grid: %q", h.last())
	}
	e.Key('9', 0)
	if h.last() != "eighth triplet" {
		t.Errorf("coarser grid: %q", h.last())
	}
	e.Key(KeyPageDown, 0)
	if h.last() != "Verse 1, measure 2, beat 1, open" {
		t.Errorf("PageDown: %q", h.last())
	}
	e.Key(KeyPageUp, Ctrl)
	if h.last() != "measure 1, beat 4" {
		t.Errorf("Ctrl PageUp: %q", h.last())
	}
	h.answer = "2"
	e.Key('G', Ctrl)
	if !strings.HasPrefix(h.last(), "Verse 1, measure 2, beat 1") {
		t.Errorf("go to measure: %q", h.last())
	}
	e.Key('J', Ctrl|Shift)
	if h.last() != "measure 2, beat 1, 2 seconds, tempo 120, 4 4 time" {
		t.Errorf("full position: %q", h.last())
	}
}

func TestPartsAndPlayback(t *testing.T) {
	h := &fakeHost{}
	e := New(testSong(), "Test", true, h, nil)
	e.Key('D', Alt)
	if h.last() != "Hard guitar, 1 note" {
		t.Errorf("D: %q", h.last())
	}
	e.Key('T', 0)
	if h.last() != "Expert drums, 2 notes" {
		t.Errorf("T: %q", h.last())
	}
	e.Key(KeyEnd, 0)
	e.Key(KeyHome, 0)
	if h.last() != "Start, measure 1, beat 1, kick, yellow cymbal" {
		t.Errorf("drums Home: %q", h.last())
	}
	e.Key(KeyRight, 0)
	if h.last() != "beat 2, ghost blue tom" {
		t.Errorf("drums Right: %q", h.last())
	}
	e.Key(KeySpace, 0)
	if !h.playing || len(h.played) != 1 || h.played[0].From != 0.5 {
		t.Fatalf("play: %+v", h.played)
	}
	h.pos = 1.0
	e.Key(KeySpace, Shift)
	if h.playing || e.Cursor() != 960 {
		t.Errorf("stop here: cursor %d", e.Cursor())
	}
	e.Key(KeyLBracket, 0)
	if h.last() != "Speed 90 percent" {
		t.Errorf("speed: %q", h.last())
	}
	e.Key('M', 0)
	if h.last() != "Metronome on" {
		t.Errorf("metronome: %q", h.last())
	}
	e.Key(KeyF12, 0)
	e.Key(KeySpace, 0)
	if !strings.HasPrefix(h.last(), "Space: play") || h.playing {
		t.Errorf("key help: %q", h.last())
	}
	e.Key(KeyF12, 0)
	e.Key(KeyEscape, 0)
	if !h.closed {
		t.Error("Escape did not close")
	}
	if !strings.Contains(e.HelpText(), "Control Shift J") {
		t.Error("help misses a key")
	}
}

func (h *fakeHost) EditFields(title string, f []Field) bool {
	if h.fill == nil {
		return false
	}
	h.fill(f)
	return true
}
func (h *fakeHost) EditSettings(title string, s []Setting) bool {
	if h.settings == nil {
		return false
	}
	h.settings(s)
	return true
}
func (h *fakeHost) AskSave() int     { return SaveNo }
func (h *fakeHost) Saved(dir string) {}
func (h *fakeHost) Choose(t, p string, items []string) int {
	h.said = append(h.said, strings.Join(items, "; "))
	if len(h.choices) > 0 {
		c := h.choices[0]
		h.choices = h.choices[1:]
		return c
	}
	return h.choice
}
func (h *fakeHost) Controllers() []string  { return h.devices }
func (h *fakeHost) Hit(p []*cuesynth.Play) { h.hits++ }

func TestTempoTools(t *testing.T) {
	beat, first := fitTaps([]float64{0.51, 1.0, 1.49, 2.01, 2.5})
	if beat < 0.49 || beat > 0.51 || first < 0.49 || first > 0.53 {
		t.Errorf("fit: %.3f %.3f", beat, first)
	}
	h := &fakeHost{}
	s := song.New()
	e := New(s, "New", false, h, nil)
	e.SetAudioLength(30)
	e.setTempo(0, 500000)
	e.Song.Ini.Set("delay", "300")
	e.changed()
	e.Key(KeyPageUp, Alt|Shift)
	if h.last() != "Tempo 121" {
		t.Errorf("nudge: %q", h.last())
	}
	e.Key(KeyPageDown, 0)
	e.Key(KeyPageUp, Alt)
	if !strings.HasPrefix(h.last(), "No tempo change here") {
		t.Errorf("nudge off a marker: %q", h.last())
	}
	h.answer = "3/4"
	e.Key('T', Ctrl|Shift)
	if len(e.Song.Sigs) != 2 || e.Song.Sigs[1].Tick != 1920 || e.Song.Sigs[1].Num != 3 {
		t.Errorf("signature: %+v", e.Song.Sigs)
	}
	e.Key(KeyComma, Alt)
	if e.Song.Ini.Get("delay") != "305" {
		t.Errorf("offset: %s", e.Song.Ini.Get("delay"))
	}
	e.Key('Z', Ctrl)
	if e.Song.Ini.Get("delay") != "300" || h.last() != "Undo: audio offset" {
		t.Errorf("undo: %s %q", e.Song.Ini.Get("delay"), h.last())
	}
	e.Key('Z', Ctrl|Shift)
	if e.Song.Ini.Get("delay") != "305" {
		t.Errorf("redo: %s", e.Song.Ini.Get("delay"))
	}
	e.Key(KeyDelete, Shift)
	if len(e.Song.Sigs) != 1 {
		t.Errorf("remove marker: %+v %q", e.Song.Sigs, h.last())
	}
	if !e.Dirty() {
		t.Error("not dirty")
	}
}

func TestFiveFretEditing(t *testing.T) {
	h := &fakeHost{}
	e := New(song.New(), "New", false, h, nil)
	e.SetAudioLength(30)
	if e.part != "guitar" || e.diff != song.Expert {
		t.Fatalf("starts on %s %d", e.part, e.diff)
	}
	putFret(e, 1)
	putFret(e, 2)
	if h.last() != "green red" {
		t.Errorf("chord: %q", h.last())
	}
	putFret(e, 0)
	if h.last() != "open" {
		t.Errorf("open replaces frets: %q", h.last())
	}
	putFret(e, 3)
	if h.last() != "yellow" {
		t.Errorf("fret replaces open: %q", h.last())
	}
	e.Key(KeyRBracket, Ctrl) // past the sustain cutoff: half a beat
	e.Key(KeyRBracket, Ctrl)
	e.Key(KeyRBracket, Ctrl)
	if h.last() != "Sustain 1 beat" {
		t.Errorf("sustain: %q", h.last())
	}
	e.Key(KeyLBracket, Ctrl|Shift)
	if h.last() != "No sustain" {
		t.Errorf("no sustain: %q", h.last())
	}
	// A sixteenth later: a natural HOPO.
	e.Key(KeyRight, Ctrl)
	putFret(e, 4)
	if h.last() != "blue, hopo" {
		t.Errorf("natural hopo: %q", h.last())
	}
	e.Key('H', Alt)
	e.Key('H', Alt)
	if h.last() != "forced strum" {
		t.Errorf("force: %q", h.last())
	}
	e.Key('H', Alt)
	if h.last() != "tap" || !strings.Contains(e.items[1].Desc, "tap") {
		t.Errorf("tap: %q %q", h.last(), e.items[1].Desc)
	}
	// Select both, star power, copy, paste a measure later.
	e.Key(KeyHome, 0)
	e.Key(KeyRight, Shift)
	e.Key(KeySpace, Ctrl|Shift)
	if !strings.HasPrefix(h.last(), "2 notes in 2 chords") {
		t.Errorf("selection: %q", h.last())
	}
	e.Key('S', Alt)
	if h.last() != "Star power over 2 chords" {
		t.Errorf("star power: %q", h.last())
	}
	e.Key('C', Ctrl)
	e.Key(KeyEscape, 0)
	if h.last() != "Selection cleared" || h.closed {
		t.Errorf("Escape: %q", h.last())
	}
	e.Key(KeyPageDown, 0)
	e.Key('V', Ctrl)
	if len(e.items) != 4 || !strings.HasPrefix(h.last(), "Pasted 2 notes") {
		t.Errorf("paste: %d %q", len(e.items), h.last())
	}
	e.Key('Z', Ctrl)
	if len(e.items) != 2 {
		t.Errorf("undo paste: %d", len(e.items))
	}
	// Moving and deleting.
	e.Key(KeyHome, 0)
	e.Key(KeyRight, Alt) // onto the blue: one chord
	if len(e.items) != 1 || e.items[0].Tick != 120 {
		t.Errorf("move: %+v", e.items)
	}
	e.Key('Z', Ctrl)
	e.Key(KeyDelete, 0)
	if len(e.items) != 1 {
		t.Errorf("delete: %d %q", len(e.items), h.last())
	}
	// Copy to Hard, then the check finds Easy and Medium empty.
	h.choice = 0
	e.Key('D', Ctrl)
	if n, _ := e.getNotesOf(song.Hard); len(n) != 1 {
		t.Errorf("copy difficulty: %d", len(n))
	}
	h.choice = -1
	e.Key(KeyF7, 0)
	if !strings.Contains(h.last(), "Easy guitar has no notes") {
		t.Errorf("check: %q", h.last())
	}
	// Saved MIDI reads back with the tap and star power.
	back, err := song.ReadMidi(e.Song.MIDI(), e.Song.Ini)
	if err != nil || len(back.Five["guitar"].Diffs[song.Expert].Gems) != 1 {
		t.Fatalf("read back: %v", err)
	}
}

func TestDrumEditing(t *testing.T) {
	h := &fakeHost{}
	e := New(song.New(), "New", false, h, nil)
	e.SetAudioLength(30)
	for i := 0; i < 20 && e.part != "drums"; i++ {
		e.Key('T', 0)
	}
	if e.part != "drums" {
		t.Fatalf("part %s", e.part)
	}
	putPad(e, song.PadKick)
	putPad(e, song.PadYellow)
	if h.last() != "kick, yellow" {
		t.Errorf("four-lane: %q", h.last())
	}
	e.Key('C', Alt)
	if !strings.HasPrefix(h.last(), "Only pro drums") {
		t.Errorf("C on four-lane: %q", h.last())
	}
	e.Key('D', Ctrl|Shift)
	if !strings.HasPrefix(h.last(), "pro drums") || e.items[0].Desc != "kick, yellow tom" {
		t.Errorf("to pro: %q %q", h.last(), e.items[0].Desc)
	}
	e.Key('C', Alt)
	if h.last() != "yellow cymbal" {
		t.Errorf("C: %q", h.last())
	}
	putPad(e, song.PadBlue)
	if h.last() != "kick, yellow cymbal, blue tom" {
		t.Errorf("blue: %q", h.last())
	}
	e.Key('V', 0)
	if h.last() != "2 pads ghost" {
		t.Errorf("V: %q", h.last())
	}
	e.Key('V', 0)
	e.Key(KeyDown, Shift) // the highest pad: blue
	e.Key('V', 0)
	if h.last() != "normal" {
		t.Errorf("V on blue: %q", h.last())
	}
	putPad(e, song.PadKick2)
	e.Key('F', Alt)
	if h.last() != "Drum fill over 1 chord" {
		t.Errorf("fill: %q", h.last())
	}
	e.Key('R', Alt)
	back, err := song.ReadMidi(e.Song.MIDI(), e.Song.Ini)
	if err != nil {
		t.Fatal(err)
	}
	got := back.Drums.Diffs[song.Expert]
	want := []song.DrumHit{{Pad: song.PadKick}, {Pad: song.PadYellow, Dyn: song.DynAccent}, {Pad: song.PadBlue, Tom: true}, {Pad: song.PadKick2}}
	if len(got) != len(want) {
		t.Fatalf("read back: %+v", got)
	}
	for i := range want {
		if got[i].Pad != want[i].Pad || got[i].Dyn != want[i].Dyn || got[i].Tom != want[i].Tom {
			t.Errorf("hit %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	fills, rolls := 0, 0
	for _, s := range back.Drums.Spans {
		switch {
		case s.Note >= song.NoteFill1 && s.Note <= song.NoteFill5:
			fills++
		case s.Note == song.NoteTremolo:
			rolls++
		}
	}
	if fills != 5 || rolls != 1 {
		t.Errorf("fills %d rolls %d: %+v", fills, rolls, back.Drums.Spans)
	}
	e.Key('D', Ctrl|Shift)
	putPad(e, song.PadFive) // five-lane green
	if !strings.Contains(h.last(), "blue, orange") && !strings.Contains(h.last(), "green") {
		t.Errorf("five-lane: %q", h.last())
	}
	e.Key('D', Ctrl|Shift)
	if !strings.HasPrefix(h.last(), "This chart has five-lane green") {
		t.Errorf("five to four with green: %q", h.last())
	}
}

func TestProKeysEditing(t *testing.T) {
	h := &fakeHost{}
	e := New(song.New(), "New", false, h, nil)
	e.SetAudioLength(30)
	for i := 0; i < 20 && e.part != "prokeys"; i++ {
		e.Key('T', 0)
	}
	if e.part != "prokeys" {
		t.Fatalf("part %s", e.part)
	}
	e.Key(KeyUp, Alt)
	if h.last() != PitchName(48+13) {
		t.Errorf("pitch up: %q", h.last())
	}
	e.Key(KeyDown, Alt|Shift)
	e.Key('8', 0)
	if h.last() != "eighth" {
		t.Errorf("length: %q", h.last())
	}
	e.Key('I', Shift)
	if e.cursor != 240 || len(e.items) != 1 || !strings.HasPrefix(e.items[0].Desc, PitchName(49)) {
		t.Errorf("insert: cursor %d %+v", e.cursor, e.items)
	}
	// Alt Up and Down pick the pitch, I inserts it: a C major chord, and the high C to push the range.
	putKey(e, 0)
	putKey(e, 4)
	putKey(e, 7)
	e.Key(KeyPeriod, 0)
	if h.last() != "dotted eighth" || e.keyLenTicks() != 360 {
		t.Errorf("dotted: %q %d", h.last(), e.keyLenTicks())
	}
	e.Key(KeyPeriod, 0)
	if len(e.items) != 2 || len(e.items[1].Subs) != 3 {
		t.Fatalf("piano chord: %+v", e.items)
	}
	putKey(e, 7) // again removes it
	if len(e.items[1].Subs) != 2 {
		t.Errorf("piano toggle: %+v", e.items[1])
	}
	e.Key(KeyRight, Ctrl)
	putKey(e, 24) // C5
	// Range shifts: C3 to E4 covers the first notes, the C5 needs the top range.
	tr := e.Song.Keys[song.Expert]
	var shifts []song.Span
	for _, s := range tr.Spans {
		if isRangeShift(s.Note) {
			shifts = append(shifts, s)
		}
	}
	if len(shifts) != 2 || shifts[0].Note != 0 || shifts[1].Note != 9 || shifts[1].Start != 480 {
		t.Errorf("ranges: %+v", shifts)
	}
	e.Key('R', Ctrl|Alt)
	if !strings.HasPrefix(h.last(), "Range") {
		t.Errorf("range: %q", h.last())
	}
	// Transpose the chord at measure 1 beat 1 and a half up an octave.
	e.Key(KeyHome, 0)
	e.Key(KeyRight, 0)
	e.Key(KeyUp, Ctrl|Alt|Shift)
	if e.items[1].Subs[0].Lane != 12 {
		t.Errorf("transpose: %+v", e.items[1].Subs)
	}
	e.Key('R', Alt)
	if h.last() != "Trill over 1 chord" {
		t.Errorf("trill: %q", h.last())
	}
	if !strings.Contains(e.HelpText(), "Control Alt Up Arrow") || !strings.Contains(e.HelpText(), "Alt Page Up") {
		t.Error("pro keys help")
	}
	back, err := song.ReadMidi(e.Song.MIDI(), e.Song.Ini)
	if err != nil || len(back.Keys[song.Expert].Notes) != 4 {
		t.Fatalf("read back: %v %+v", err, back.Keys[song.Expert])
	}
}

func TestVocalEditing(t *testing.T) {
	h := &fakeHost{}
	e := New(song.New(), "New", false, h, nil)
	e.SetAudioLength(30)
	for i := 0; i < 20 && e.part != "vocals"; i++ {
		e.Key('T', 0)
	}
	if e.part != "vocals" || h.last() != "Vocals, 0 notes" {
		t.Fatalf("part %s: %q", e.part, h.last())
	}
	e.Key(KeyUp, Alt|Shift) // pitch cursor C5
	e.Key(KeyDown, Alt)     // B4
	if h.last() != "B4" {
		t.Errorf("pitch cursor: %q", h.last())
	}
	e.Key('I', 0)
	if h.last() != "no lyric, B4, 25%" {
		t.Errorf("insert: %q", h.last())
	}
	h.answer = "Hel-"
	e.Key(KeyReturn, 0)
	if h.last() != "Hel, B4, 25%" {
		t.Errorf("lyric: %q", h.last())
	}
	e.Key(KeyUp, Alt)
	if h.last() != "C5" || e.items[0].Desc != "Hel, C5, 25%" {
		t.Errorf("pitch: %q %q", h.last(), e.items[0].Desc)
	}
	e.Key('U', 0)
	if e.items[0].Desc != "Hel, unpitched, 25%" {
		t.Errorf("unpitched: %q", e.items[0].Desc)
	}
	e.Key(KeyDown, Alt) // a pitch makes it sung again
	if e.items[0].Desc != "Hel, B4, 25%" {
		t.Errorf("sung again: %q", e.items[0].Desc)
	}
	// Lyric tap: two lines, the second note held for a beat.
	e.Key(KeyEnd, 0)
	e.Key(KeyPageDown, 0)
	h.answer = "lo world\nsec-ond"
	e.Key('L', Ctrl)
	if !h.playing || !strings.Contains(h.last(), "4 syllables") {
		t.Fatalf("lyric tap: %q", h.last())
	}
	for _, p := range [][2]float64{{2.0, 2.2}, {2.5, 3.0}, {4.0, 4.2}, {4.5, 4.7}} {
		h.pos = p[0]
		e.Key(KeySpace, 0)
		h.pos = p[1]
		e.KeyUp(KeySpace)
	}
	e.Key(KeyReturn, 0)
	if len(e.items) != 5 || !strings.HasPrefix(h.last(), "4 syllables in 2 lines") {
		t.Fatalf("tapped: %d %q", len(e.items), h.last())
	}
	if e.items[2].Desc != "world, B4, 1 beat" || !strings.HasPrefix(e.items[1].Desc, "new line, lo") || !strings.HasPrefix(e.items[3].Desc, "new line, sec") {
		t.Errorf("tapped notes: %q / %q / %q", e.items[1].Desc, e.items[2].Desc, e.items[3].Desc)
	}
	// The first note is outside every line.
	h.choice = -1
	e.Key(KeyF7, 0)
	if !strings.Contains(h.last(), "A note outside every line, measure 1, beat 1") {
		t.Errorf("check: %q", h.last())
	}
	h.answer = "2"
	e.Key('B', Ctrl)
	if h.last() != "2 lines" {
		t.Errorf("auto lines: %q", h.last())
	}
	// Harmony 2: star power goes on harmony 1; copy and paste between vocal parts.
	e.Key(KeyHome, 0)
	e.Key('C', Ctrl)
	e.Key('T', 0)
	e.Key('T', 0)
	if e.part != "harm2" {
		t.Fatalf("part %s", e.part)
	}
	e.Key('V', Ctrl)
	e.Key('S', Alt)
	if h.last() != "Harmony star power goes on harmony 1" {
		t.Errorf("harm2 star: %q", h.last())
	}
	back, err := song.ReadMidi(e.Song.MIDI(), e.Song.Ini)
	if err != nil {
		t.Fatal(err)
	}
	v := back.Vocals["vocals"]
	if len(v.Notes) != 5 || v.Notes[0].Lyric != "Hel-" || v.Notes[0].Pitch != 71 || v.Notes[3].Lyric != "sec-" {
		t.Errorf("read back: %+v", v.Notes)
	}
	if h2 := back.Vocals["harm2"]; h2 == nil || len(h2.Notes) != 1 || h2.Notes[0].Lyric != "Hel-" {
		t.Errorf("harm2: %+v", h2)
	}
	if !strings.Contains(e.HelpText(), "lyric tap") || !strings.Contains(e.HelpText(), "Alt Page Up") {
		t.Error("vocal help")
	}
}

func TestSplitLyrics(t *testing.T) {
	got := splitLyrics("Hel-lo there\r\n\r\nsec-ond  line-\n")
	want := []syllable{{"Hel-", false}, {"lo", false}, {"there", true}, {"sec-", false}, {"ond", false}, {"line-", true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestPlayMode(t *testing.T) {
	h := &fakeHost{}
	{
		ro := New(testSong(), "Test", true, h, nil)
		ro.Key('P', 0)
		if ro.pm != nil || h.last() != "Read only" {
			t.Fatalf("play mode in a read only chart: %q", h.last())
		}
	}
	e := New(testSong(), "Test", false, h, nil)
	// Expert guitar: chords at 0 s (green red), 0.5 s (yellow), 0.75 s (blue), 2 s (open).
	h.choice = -1
	e.Key('P', Shift)
	if !h.playing || h.played[0].From != 0 || !strings.HasPrefix(h.last(), "Play mode, Play What You Hear. Hold frets") {
		t.Fatalf("start: %+v %q", h.played, h.last())
	}
	h.pos = 0.03
	e.Key('1', 0)
	e.Key('2', 0)
	e.Key(KeyUp, 0) // strum the chord
	e.KeyUp(KeyUp)
	e.KeyUp('1')
	e.KeyUp('2')
	h.pos = 0.48
	e.Key('3', 0)
	e.Key(KeyDown, 0)
	e.Key(KeyDown, 0) // held: not a second strum
	e.KeyUp(KeyDown)
	h.pos = 0.6
	e.Key(KeyUp, 0) // nothing there: an overstrum
	e.KeyUp(KeyUp)
	e.KeyUp('3')
	h.pos = 1.0 // blue went by
	e.Tick()
	h.pos = 2.05
	e.Key(KeyDown, 0) // no fret held: the open note	h.pos = 2.3
	pm := e.pm
	e.Key(KeyEscape, 0)
	// No score is said (user, 2026-12-16); the judging still plays hit and miss sounds.
	if pm.hits != 3 || pm.misses != 1 || pm.overhits != 1 || !strings.HasPrefix(h.last(), "Stopped, ") {
		t.Errorf("judged %d %d %d: %q", pm.hits, pm.misses, pm.overhits, h.last())
	}
	if e.pm != nil || h.playing {
		t.Error("play mode still on")
	}
	// From the cursor, ended by the song: every chord missed.
	e.Key(KeyEnd, 0)
	e.Key('P', 0)
	h.pos = 10
	e.PlaybackEnded()
	if e.pm != nil || h.last() != "End of song" {
		t.Errorf("ended: %q", h.last())
	}
}

func TestFretsMatch(t *testing.T) {
	cases := []struct {
		held  []int
		lanes []int
		want  bool
	}{
		{[]int{1, 3}, []int{3}, true},    // anchoring a lower fret
		{[]int{3, 4}, []int{3}, false},   // a higher fret held
		{[]int{1, 2}, []int{1, 2}, true}, // the chord
		{[]int{1, 2, 3}, []int{1, 2}, false},
		{nil, []int{0}, true}, // open
		{[]int{1}, []int{0}, false},
	}
	for _, c := range cases {
		held := map[int]bool{}
		for _, f := range c.held {
			held[f] = true
		}
		if fretsMatch(held, c.lanes) != c.want {
			t.Errorf("%v on %v: want %v", c.held, c.lanes, c.want)
		}
	}
}

func TestPlayModeHopo(t *testing.T) {
	h := &fakeHost{choice: -1}
	s := song.New()
	g := &song.FiveTrack{}
	for d := range g.Diffs {
		g.Diffs[d] = &song.FiveDiff{Force: map[int]song.Force{}}
	}
	// Green then red a sixteenth later: the red is a natural hopo.
	g.Diffs[song.Expert].Gems = []song.Gem{{Tick: 0, Len: 0, Lane: 1}, {Tick: 120, Len: 0, Lane: 2}}
	s.Five["guitar"] = g
	e := New(s, "Test", false, h, nil)
	e.Key('P', Shift)
	h.pos = 0.0
	e.Key('1', 0)
	e.Key(KeyUp, 0)
	h.pos = 0.125
	e.Key('2', 0) // hammer on, no strum
	h.pos = 0.15
	e.Key(KeyDown, 0) // a strum right after is let go
	if e.pm.hits != 2 || e.pm.misses+e.pm.overhits != 0 {
		t.Errorf("hopo: %d hits", e.pm.hits)
	}
	e.Key(KeyEscape, 0)
}

func TestAllKeysText(t *testing.T) {
	text := AllKeysText()
	for _, want := range []string{"Notes on drums", "Control Shift D", "Notes on pro keys", "Control P", "Notes on vocals and harmonies", "Control L", "Tempo map", "Shift P"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q", want)
		}
	}
	t.Log(text)
}

func TestControllers(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := New(testSong(), "Test", false, h, nil)
	// Play mode with a guitar: green and red held, strum.
	e.Key('P', Shift)
	h.pos = 0.02
	e.Input(Input{Dev: DevGuitar, Button: BtnA, Down: true})
	e.Input(Input{Dev: DevGuitar, Button: BtnB, Down: true})
	e.Input(Input{Dev: DevGuitar, Button: BtnDown, Down: true})
	e.Input(Input{Dev: DevGuitar, Button: BtnA})
	e.Input(Input{Dev: DevGuitar, Button: BtnB})
	h.pos = 0.5
	e.Input(Input{Dev: DevGamepad, Button: BtnY, Down: true})
	e.Input(Input{Dev: DevGamepad, Button: BtnUp, Down: true})
	if e.pm.hits != 2 {
		t.Errorf("guitar play: %d hits", e.pm.hits)
	}
	e.Key(KeyEscape, 0)

	// Outside play mode controllers only play their sounds: no notes are added.
	h = &fakeHost{choice: -1}
	e = New(song.New(), "New", false, h, nil)
	e.SetAudioLength(30)
	e.Input(Input{Dev: DevGuitar, Button: BtnA, Down: true})
	e.Input(Input{Dev: DevGuitar, Button: BtnDown, Down: true})
	e.Input(Input{Dev: DevGamepad, Button: BtnA, Down: true})
	e.Input(Input{Dev: DevGamepad, Button: BtnUp, Down: true})
	e.Input(Input{Dev: DevGamepad, Button: BtnA})
	for i := 0; i < 20 && e.part != "drums"; i++ {
		e.Key('T', 0)
	}
	e.Input(Input{Dev: DevMidi, Note: 36, Vel: 100, Down: true})
	e.Input(Input{Dev: DevMidi, Note: 36})
	if len(e.items) != 0 || e.cursor != 0 {
		t.Errorf("controllers added notes: %d items, cursor %d", len(e.items), e.cursor)
	}
}

func TestSkillRatings(t *testing.T) {
	h := &fakeHost{}
	e := New(song.New(), "New", false, h, nil)
	putFret(e, 1) // guitar has notes
	for i := 0; i < 20 && e.part != "drums"; i++ {
		e.Key('T', 0)
	}
	putPad(e, song.PadRed) // so do drums
	var labels []string
	h.fill = func(f []Field) {
		for i := range f {
			labels = append(labels, f[i].Label)
		}
		f[8].Value = "4"
		f[9].Value = "9"
	}
	e.Key(KeyReturn, Alt)
	if len(labels) != 10 || labels[8] != "Guitar skill rating, 0 to 6" || labels[9] != "Drums skill rating, 0 to 6" {
		t.Fatalf("fields: %q", labels)
	}
	if e.Song.Ini.Get("diff_guitar") != "4" || e.Song.Ini.Has("diff_drums") {
		t.Errorf("ratings: guitar %q drums %q", e.Song.Ini.Get("diff_guitar"), e.Song.Ini.Get("diff_drums"))
	}
	if h.last() != "Song details changed. Ratings are 0 to 6; not changed for drums" {
		t.Errorf("said %q", h.last())
	}
}

func TestBeatWording(t *testing.T) {
	b := bar{0, 1920, 480, 4}
	for _, c := range []struct {
		tick int
		want string
	}{{0, "beat 1"}, {120, "beat 1 25%"}, {240, "beat 1 50%"}, {160, "beat 1 33%"}, {320, "beat 1 67%"},
		{540, "beat 2 13%"}, {479, "beat 1 99%"}} {
		if got := beatText(b, c.tick); got != c.want {
			t.Errorf("tick %d: %q, want %q", c.tick, got, c.want)
		}
	}
	for _, c := range []struct {
		ticks int
		want  string
	}{{480, "1 beat"}, {960, "2 beats"}, {720, "1 beat 50%"}, {120, "25%"}, {1, "1%"}} {
		if got := lengthText(c.ticks, 480); got != c.want {
			t.Errorf("length %d: %q, want %q", c.ticks, got, c.want)
		}
	}
}

func TestHeldUnder(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := New(song.New(), "New", false, h, nil)
	e.SetAudioLength(30)
	e.Key('N', 0)
	e.Key('A', 0) // green at 0
	e.Key('H', 0)
	e.Key('H', 0)
	e.Key('H', 0) // held to 480
	if !strings.HasPrefix(h.last(), "held 1 beat") || e.cursor != 480 {
		t.Errorf("hold: %q cursor %d", h.last(), e.cursor)
	}
	e.Key(KeyEscape, 0)
	e.Key(KeyHome, 0)
	e.Key(KeyRight, Ctrl)
	putFret(e, 2)
	if !strings.HasPrefix(h.last(), "red") || !strings.HasSuffix(h.last(), "green held") {
		t.Errorf("red under green: %q", h.last())
	}
	e.Key(KeyRight, Ctrl)
	if h.last() != "beat 1 50%, green held" {
		t.Errorf("empty under green: %q", h.last())
	}
}

// putFret adds a fret at the cursor, or removes it when it is there.
func putFret(e *Editor, f int) { e.toggleFret(f) }

// putPad adds a pad at the cursor, or removes it.
func putPad(e *Editor, pad int) { e.toggleDrum(pad) }

// putKey picks a pro keys pitch and inserts it (again removes it).
func putKey(e *Editor, lane int) {
	e.pitch = lane
	e.Key('I', 0)
}

func TestNoteCursor(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := New(song.New(), "New", false, h, nil)
	e.SetAudioLength(30)
	e.Key(KeyMinus, 0)
	if h.last() != "sixty-fourth" || e.gridStep() != 30 {
		t.Errorf("minus: %q %d", h.last(), e.gridStep())
	}
	e.Key(KeyEquals, 0)
	if h.last() != "half triplet" || e.gridStep() != 640 {
		t.Errorf("equals: %q %d", h.last(), e.gridStep())
	}
	e.Key('6', 0)
	if h.last() != "sixteenth" {
		t.Errorf("number row grid: %q", h.last())
	}
}

func TestNoteInput(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := New(song.New(), "New", false, h, nil)
	e.SetAudioLength(30)
	e.Key('A', 0) // off: only plays
	if h.last() != "green" || len(e.items) != 0 {
		t.Fatalf("off: %q %d", h.last(), len(e.items))
	}
	e.Key('8', 0) // eighth
	e.Key('N', 0)
	e.Key('A', 0)
	e.Key('D', Shift)
	if h.last() != "green yellow" || e.cursor != 240 {
		t.Errorf("chord: %q cursor %d", h.last(), e.cursor)
	}
	e.Key('R', 0)
	e.Key('R', 0)
	if len(e.items) != 3 || e.cursor != 720 {
		t.Errorf("repeat: %d items cursor %d", len(e.items), e.cursor)
	}
	e.Key(KeyBack, 0)
	if len(e.items) != 2 || e.cursor != 480 {
		t.Errorf("back: %d items cursor %d", len(e.items), e.cursor)
	}
	e.Key('O', 0)
	if !strings.HasPrefix(h.last(), "open") {
		t.Errorf("open: %q", h.last())
	}
	// Drums: letters are pads.
	for i := 0; i < 20 && e.part != "drums"; i++ {
		e.Key('T', 0)
	}
	e.Key(KeyHome, 0)
	e.Key('A', 0)
	e.Key('S', Shift)
	if h.last() != "kick red" {
		t.Errorf("drums: %q", h.last())
	}
	// Pro keys: A to G in the octave nearest the last note; Alt Up then sharpens it.
	for i := 0; i < 20 && e.part != "prokeys"; i++ {
		e.Key('T', 0)
	}
	e.Key(KeyHome, 0)
	e.Key('C', 0) // pitch cursor C4 (lane 12): C4
	e.Key('B', 0) // nearest B: B3
	if h.last() != "B3" {
		t.Errorf("nearest: %q", h.last())
	}
	e.Key(KeyUp, Alt)
	if h.last() != "C4" {
		t.Errorf("adjust: %q", h.last())
	}
	ns, _ := e.getNotes()
	if len(ns) != 2 || ns[0].Lane != 12 || ns[1].Lane != 12 || ns[1].Len != 240 {
		t.Errorf("keys: %+v", ns)
	}
	e.Key(KeyEscape, 0)
	if e.noteInput {
		t.Error("Escape did not end note input")
	}
}

// TestMidiKeysInOrder: a MIDI keyboard's keys play their own pitch on pro keys, C3 to C5
// (MIDI 48 to 72); the rest play nothing.
func TestMidiKeysInOrder(t *testing.T) {
	e := New(song.New(), "New", false, &fakeHost{}, nil)
	e.part = "prokeys"
	for note := 0; note < 128; note++ {
		c := e.controlOf(Input{Dev: DevMidi, Note: note, Down: true})
		switch {
		case note >= 48 && note <= 72:
			if c.kind != ctlLane || c.lane != note-48 {
				t.Fatalf("note %d: lane %d, want %d", note, c.lane, note-48)
			}
		case c.kind != ctlNone:
			t.Fatalf("note %d is out of range but plays lane %d", note, c.lane)
		}
	}
}
