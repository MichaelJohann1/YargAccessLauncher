package edit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

func TestTrackList(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := New(testSong(), "Test", false, h, nil)
	e.HasAudio = true
	e.Key(KeyDown, 0)
	if h.last() != "Only track. Mix, 100 percent" {
		t.Errorf("one track: %q", h.last())
	}
	e.Stems = []string{"song.ogg", "guitar.ogg", "drums_1.ogg"}
	e.Key(KeyUp, 0)
	if h.last() != "Top. Mix, 100 percent" {
		t.Errorf("top: %q", h.last())
	}
	e.Key(KeyDown, 0) // song.ogg
	e.Key(KeyDown, 0) // guitar
	if h.last() != "Guitar, 100 percent" {
		t.Fatalf("track: %q", h.last())
	}
	e.Key(KeyDown, Ctrl)
	e.Key(KeyDown, Ctrl)
	if h.last() != "Guitar 80 percent" || e.Mixing().Stems["guitar.ogg"] != 0.8 || h.mixes != 2 {
		t.Errorf("guitar volume: %q, %d mixes", h.last(), h.mixes)
	}
	e.Key(KeyF6, 0)
	if m := e.Mixing(); h.last() != "Guitar soloed" || m.Stems["song.ogg"] != 0 || m.Stems["drums_1.ogg"] != 0 {
		t.Errorf("solo: %q %v", h.last(), m.Stems)
	}
	e.Key(KeyDown, 0) // drums 1
	e.Key(KeyF5, 0)
	if h.last() != "Drums 1 muted" {
		t.Errorf("mute: %q", h.last())
	}
	e.Key(KeyDown, 0)
	if h.last() != "Bottom. Drums 1, 100 percent, muted" {
		t.Errorf("bottom: %q", h.last())
	}
	for i := 0; i < 3; i++ {
		e.Key(KeyUp, 0)
	}
	if h.last() != "Mix, 100 percent" {
		t.Errorf("song track: %q", h.last())
	}
	e.Key(KeyF6, 0) // unsolo every stem
	if m := e.Mixing(); m.Stems["song.ogg"] != 1 || m.Stems["drums_1.ogg"] != 0 {
		t.Errorf("unsolo: %v", m.Stems)
	}
	e.Key(KeyF5, 0)
	if h.last() != "Mix muted" || e.Mixing().Song != 0 {
		t.Errorf("song mute: %q", h.last())
	}
	e.Key(KeyUp, Ctrl|Shift)
	if h.last() != "Cues 100 percent" || e.Mixing().Cue != 1 { // never past 100
		t.Errorf("cue volume: %q", h.last())
	}
	e.Key(KeyDown, Ctrl|Shift)
	if h.last() != "Cues 90 percent" {
		t.Errorf("cue volume down: %q", h.last())
	}
}

// TestHomeWhilePlaying: Home while the song plays goes on playing from the start.
func TestHomeWhilePlaying(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := New(testSong(), "Test", false, h, nil)
	e.SetAudioLength(30)
	e.Key(KeyPageDown, 0)
	e.Key(KeySpace, 0)
	e.Key(KeyHome, 0)
	if !h.playing || len(h.played) != 2 || h.played[1].From != 0 {
		t.Errorf("home: playing %v, %+v", h.playing, h.played)
	}
}

func TestPasteLyrics(t *testing.T) {
	if got := lyricSyllables("Hel-lo my dar-ling"); strings.Join(got, "|") != "Hel-|lo|my|dar-|ling" {
		t.Errorf("syllables %q", got)
	}
	h := &fakeHost{choice: -1}
	e := New(testSong(), "Test", false, h, nil)
	e.part = "vocals"
	e.buildItems()
	for i := 0; i < 3; i++ {
		e.Key('I', Shift)
	}
	e.cursor = 0
	h.answer = "Hel-lo world again"
	e.Key(KeyReturn, Shift)
	if h.last() != "Put 3 syllables on 3 notes. 1 syllables left over: add more notes and paste the rest" {
		t.Fatalf("paste: %q", h.last())
	}
	ns, _ := e.getNotes()
	var got []string
	for _, n := range ns {
		got = append(got, n.Lyric)
	}
	if strings.Join(got, "|") != "Hel-|lo|world" {
		t.Errorf("lyrics %q", got)
	}
}

func TestStageList(t *testing.T) {
	if got := cameraText("coop_gv_near"); got != "Camera: guitarist and singer, close" {
		t.Errorf("camera %q", got)
	}
	if got := cameraText("coop_all_far"); got != "Camera: whole band, far" {
		t.Errorf("camera %q", got)
	}
	if got := venueText("lighting (blackout_fast)"); got != "Lighting: blackout fast" {
		t.Errorf("lighting %q", got)
	}
	h := &fakeHost{choice: 0}
	e := New(testSong(), "Test", false, h, nil)
	e.Key('L', Ctrl|Shift)
	if !strings.HasPrefix(h.last(), "No camera, lighting or band events") {
		t.Errorf("empty: %q", h.last())
	}
	e.Key('A', Ctrl|Shift) // make them
	evs, drums, _ := e.stageEvents()
	if len(evs) == 0 || drums != 3 {
		t.Fatalf("%d events, %d drum animations", len(evs), drums)
	}
	h.choice = len(evs) - 1
	e.Key('L', Ctrl|Shift)
	if e.cursor != evs[len(evs)-1].tick {
		t.Errorf("Enter went to %d, want %d", e.cursor, evs[len(evs)-1].tick)
	}
}

// TestStageAdd adds events by hand, then hears them in playback and turns that off.
func TestStageAdd(t *testing.T) {
	old := project.StateDir
	project.StateDir = filepath.Join(t.TempDir(), "state")
	defer func() { project.StateDir = old }()
	h := &fakeHost{choice: -1}
	e := New(testSong(), "Test", false, h, nil)
	names, lists := stageMenu()
	light := -1
	for i, n := range names {
		if n == "Lighting" {
			light = i
		}
	}
	blackout := -1
	for k, c := range lists[light] {
		if c.text == "lighting (blackout_fast)" {
			blackout = k
		}
	}
	e.cursor = e.Song.Res * 4 // measure 2
	h.choices = []int{light + 1, blackout}
	e.Key('A', Ctrl|Shift)
	if h.last() != "Added Lighting: blackout fast" {
		t.Fatalf("said %q", h.last())
	}
	// Spotlight on the guitarist, held one measure.
	h.choices = []int{len(names) - 1, 2}
	e.Key('A', Ctrl|Shift)
	if h.last() != "Added Spotlight: guitarist, for one measure" {
		t.Fatalf("said %q", h.last())
	}
	// Band member: the first one plays a solo.
	who, _ := e.bandTracks()
	h.choices = []int{len(names) + 1, 0, 2}
	e.Key('A', Ctrl|Shift)
	if h.last() != "Added: "+who[0]+" plays a solo" {
		t.Fatalf("said %q", h.last())
	}
	evs, _, _ := e.stageEvents()
	if len(evs) != 3 {
		t.Fatalf("events %+v", evs)
	}
	// Playback speaks the three together at measure 2.
	e.cursor = 0
	e.Key(KeySpace, 0)
	h.pos = e.tmap.Time(e.Song.Res*4) + 0.01
	e.Tick()
	if !strings.Contains(h.last(), "Lighting: blackout fast") || !strings.Contains(h.last(), "Spotlight on the guitarist") {
		t.Fatalf("playback said %q", h.last())
	}
	e.Key(KeySpace, 0)
	// Off in the F3 settings.
	h.settings = func(s []Setting) { s[setStageSpeech].Index = 0 }
	e.Key(KeyF3, 0)
	if h.last() != "Settings saved" || !project.ReadPrefs().QuietStage {
		t.Fatalf("settings said %q", h.last())
	}
	h.pos = 0
	e.Key(KeySpace, 0)
	h.pos = e.tmap.Time(e.Song.Res*4) + 0.01
	before := len(h.said)
	e.Tick()
	if len(h.said) != before {
		t.Errorf("spoke while off: %q", h.last())
	}
}

// TestVenueAllLocal checks every local chart's VENUE text is described.
func TestVenueAllLocal(t *testing.T) {
	home, _ := os.UserHomeDir()
	files, _ := filepath.Glob(filepath.Join(home, "AppData", "Local", "YARC", "Songs", "*", "*.sng"))
	for _, p := range files {
		f, err := sng.Open(p)
		if err != nil {
			continue
		}
		mid, _ := f.Read("notes.mid")
		s, err := song.ReadMidi(mid, &song.Ini{})
		if err != nil {
			continue
		}
		e := New(s, "Test", true, &fakeHost{choice: -1}, nil)
		evs, _, _ := e.stageEvents()
		cams, lights := 0, 0
		for _, ev := range evs {
			switch {
			case strings.HasPrefix(ev.text, "Camera"):
				cams++
			case strings.HasPrefix(ev.text, "Lighting"):
				lights++
			}
		}
		missing := map[string]bool{}
		for _, o := range s.Other {
			if o.Name == "VENUE" {
				_, all := song.TrackSpans(o)
				for _, ev := range all {
					if ev.IsText() && venueText(ev.Text()) == "" {
						missing[ev.Text()] = true
					}
				}
			}
		}
		t.Logf("%s: %d events, %d camera, %d lighting, not described %v", filepath.Base(p), len(evs), cams, lights, missing)
	}
}

// TestStageListLocal lists a real chart's stage events (an official one has a full venue).
func TestStageListLocal(t *testing.T) {
	home, _ := os.UserHomeDir()
	files, _ := filepath.Glob(filepath.Join(home, "AppData", "Local", "YARC", "Songs", "*", "*Killer Queen*.sng"))
	if len(files) == 0 {
		t.Skip("no local Harmonix .sng")
	}
	f, err := sng.Open(files[0])
	if err != nil {
		t.Fatal(err)
	}
	mid, _ := f.Read("notes.mid")
	ini := &song.Ini{}
	for k, v := range f.Metadata {
		ini.Set(k, v)
	}
	s, err := song.ReadMidi(mid, ini)
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, "Test", true, &fakeHost{choice: -1}, nil)
	evs, drums, hands := e.stageEvents()
	t.Logf("%s: %d events, %d drum animations, %d hand positions", filepath.Base(files[0]), len(evs), drums, hands)
	unknown := 0
	for i, ev := range evs {
		if i < 25 {
			t.Logf("  %s: %s", e.positionText(ev.tick, true), ev.text)
		}
	}
	kinds := map[string]int{}
	for _, ev := range evs {
		k, _, _ := strings.Cut(ev.text, ":")
		if strings.Contains(ev.text, "rests") || strings.Contains(ev.text, "plays") {
			k = "band state"
		}
		kinds[k]++
	}
	t.Logf("kinds: %v", kinds)
	var names []string
	for _, o := range s.Other {
		names = append(names, o.Name)
	}
	t.Logf("other tracks: %v", names)
	// VENUE text this list doesn't describe.
	for _, o := range s.Other {
		if o.Name == "VENUE" {
			spans, all := song.TrackSpans(o)
			t.Logf("VENUE: %d notes, %d other events", len(spans), len(all))
			for _, ev := range all {
				if ev.IsText() && venueText(ev.Text()) == "" {
					if unknown < 10 {
						t.Logf("  not described: %q", ev.Text())
					}
					unknown++
				}
			}
		}
	}
	t.Logf("%d VENUE texts not described", unknown)
}

// TestMarks covers N's section list, Shift Apostrophe and Semicolon, and Delete on sections and
// stage events.
func TestMarks(t *testing.T) {
	old := project.StateDir
	project.StateDir = filepath.Join(t.TempDir(), "state")
	defer func() { project.StateDir = old }()
	h := &fakeHost{choice: -1}
	e := New(testSong(), "Test", false, h, nil)
	bar := e.Song.Res * 4
	// Sections: Verse at measure 2, then Verse again at measure 4 is numbered 2.
	e.cursor = bar
	h.choices = []int{1}
	e.Key('N', Ctrl)
	e.cursor = bar * 3
	h.choices = []int{1}
	e.Key('N', Ctrl)
	if h.last() != "Section Verse 2" {
		t.Fatalf("second verse: %q", h.last())
	}
	// Two stage events at measure 3.
	names, _ := stageMenu()
	e.cursor = bar * 2
	h.choices = []int{3, 0} // lighting, verse
	e.Key('A', Ctrl|Shift)
	h.choices = []int{len(names) - 1, 0} // spotlight on the bassist
	e.Key('A', Ctrl|Shift)
	e.cursor = 0
	e.Key(KeyQuote, Shift)
	if e.cursor != bar*2 || !strings.HasPrefix(h.last(), "Spotlight on the bassist. Lighting: verse") {
		t.Fatalf("stage move: %d %q", e.cursor, h.last())
	}
	h.choices = []int{0} // the spotlight
	e.Key(KeyDelete, 0)
	if h.last() != "Deleted Spotlight on the bassist" {
		t.Fatalf("delete stage: %q", h.last())
	}
	if evs, _, _ := e.stageEvents(); len(evs) != 1 {
		t.Fatalf("left %+v", evs)
	}
	e.Key(KeyQuote, 0) // next section: Verse 2
	e.Key(KeyDelete, 0)
	if h.last() != "Removed section Verse 2" || len(e.Song.Sections()) != 1 {
		t.Fatalf("delete section: %q", h.last())
	}
	e.Key(KeySemi, Shift)
	if e.cursor != bar*2 {
		t.Errorf("previous stage event: %d", e.cursor)
	}
	// Read only: Alt Up doesn't move a pitch.
	r := New(testSong(), "Test", true, h, nil)
	r.part = "prokeys"
	r.Key(KeyUp, Alt)
	if h.last() != "Read only" {
		t.Errorf("read only alt up: %q", h.last())
	}
}

// TestQuickTap taps Backslash at 120 BPM: nothing is said, the tempo is set from the fourth tap, as
// one undo step.
func TestQuickTap(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := New(testSong(), "Test", false, h, nil)
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	e.now = func() time.Time { return clock }
	undo, said := len(e.undo), len(h.said)
	for i := 0; i < 6; i++ {
		e.Key(KeyBackslash, 0)
		clock = clock.Add(500 * time.Millisecond)
	}
	if len(h.said) != said {
		t.Errorf("tapping said %q", h.said[said:])
	}
	if e.Song.Tempos[0].US != 500000 || len(e.undo) != undo+1 {
		t.Fatalf("tempo %d us, undo %d", e.Song.Tempos[0].US, len(e.undo)-undo)
	}
	// After a pause a new run starts: four taps at 100 BPM set it again.
	clock = clock.Add(3 * time.Second)
	for i := 0; i < 4; i++ {
		e.Key(KeyBackslash, 0)
		clock = clock.Add(600 * time.Millisecond)
	}
	if e.Song.Tempos[0].US != 600000 {
		t.Errorf("new run: %d us", e.Song.Tempos[0].US)
	}
}

// TestPlaySettings switches play mode to Listen and Repeat and changes the timing window.
func TestPlaySettings(t *testing.T) {
	old := project.StateDir
	project.StateDir = filepath.Join(t.TempDir(), "state")
	defer func() { project.StateDir = old }()
	h := &fakeHost{choice: -1}
	e := New(testSong(), "Test", false, h, nil)
	h.settings = func(s []Setting) {
		if s[setStyle].Index != 1 || s[setCueRepeats].Index != 1 || s[setLead].Index != 3 || s[setDrumLead].Index != 1 {
			t.Errorf("defaults: %+v", s)
		}
		s[setStyle].Index, s[setCallLength].Index, s[setCueRepeats].Index = 0, 2, 0
		s[setLead].Index, s[setDrumLead].Index = 1, 1
		s[setWindow].Text = "120"
		s[setMetronome].Index = 1
	}
	e.Key(KeyF3, 0)
	p := project.ReadPrefs()
	if h.last() != "Settings saved" || p.PlayStyle != "repeat" || p.CallLength != 4 || p.CueRepeats != "off" || p.WindowMs != 120 ||
		p.LeadMs != 200 || p.DrumLeadMs != 0 || !p.Metronome {
		t.Fatalf("saved %q: %+v", h.last(), p)
	}
	if !e.metronome {
		t.Errorf("metronome not on")
	}
	h.settings = func(s []Setting) { s[setWindow].Text = "10" }
	e.Key(KeyF3, 0)
	if !strings.HasPrefix(h.last(), "Saved, except the timing window") {
		t.Errorf("bad window: %q", h.last())
	}
	if e2 := New(testSong(), "Test", false, h, nil); !e2.metronome {
		t.Errorf("prefs not kept for the next chart")
	}
	e.Key('P', Shift)
	if e.pm == nil || !strings.HasPrefix(h.last(), "Play mode, Listen and Repeat") || e.pm.window != 0.12 {
		t.Fatalf("start: %q", h.last())
	}
	e.Key(KeyEscape, 0)
}

func TestSpaceListenRepeat(t *testing.T) {
	space := func(style string) []float64 {
		if err := project.WritePrefs(project.Prefs{PlayStyle: style, CallLength: 1}); err != nil {
			t.Fatal(err)
		}
		h := &fakeHost{}
		e := New(testSong(), "Test", false, h, sound.NewVoice())
		e.Key(KeySpace, 0)
		if len(h.played) != 1 {
			t.Fatalf("%s: %d plays", style, len(h.played))
		}
		var at []float64
		for _, p := range h.played[0].Plays {
			at = append(at, p.Start)
		}
		return at
	}
	hear, repeat := space("hear"), space("repeat")
	if len(hear) == 0 || len(repeat) == 0 || fmt.Sprint(hear) == fmt.Sprint(repeat) {
		t.Fatalf("Space plays the same with both styles:\nhear %v\nrepeat %v", hear, repeat)
	}
	t.Logf("hear %v\nrepeat %v", hear, repeat)
}

// TestStemsFollowParts: a stem's track edits its part, T moves to the part's stem, and in play mode a
// miss mutes the part's stems until the next hit.
func TestStemsFollowParts(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := New(testSong(), "Test", false, h, nil)
	e.HasAudio = true
	e.Stems = []string{"song.ogg", "guitar.ogg", "drums_1.ogg", "drums_2.ogg", "keys.ogg"}
	e.setPart("guitar")
	e.Key(KeyDown, 0) // backing: no part
	e.Key(KeyDown, 0) // guitar
	if e.part != "guitar" || h.last() != "Guitar, 100 percent" {
		t.Fatalf("guitar track: %s %q", e.part, h.last())
	}
	e.Key(KeyDown, 0)
	if e.part != "drums" || !strings.HasPrefix(h.last(), "Drums 1, 100 percent. ") {
		t.Fatalf("drums track: %s %q", e.part, h.last())
	}
	e.Key(KeyDown, 0) // drums 2: still drums
	if e.part != "drums" || h.last() != "Drums 2, 100 percent" {
		t.Errorf("drums 2: %s %q", e.part, h.last())
	}
	e.Key('T', 0) // pro keys: the keys stem
	if e.part != "prokeys" || e.focusStem() != "keys.ogg" {
		t.Errorf("T: %s on %q", e.part, e.focusStem())
	}
	e.Key('T', Shift) // drums
	if e.part != "drums" || e.focusStem() != "drums_1.ogg" {
		t.Errorf("Shift T: %s on %q", e.part, e.focusStem())
	}
	e.setPart("bass")
	e.trackToPart()
	if e.track != 0 {
		t.Errorf("no bass stem: track %d", e.track)
	}

	e.setPart("drums")
	e.pm = &playMode{}
	mixes := h.mixes
	e.judged(false)
	if m := e.Mixing(); m.Stems["drums_1.ogg"] != 0 || m.Stems["drums_2.ogg"] != 0 || m.Stems["guitar.ogg"] != 1 || h.mixes != mixes+1 {
		t.Errorf("miss: %v, %d mixes", m.Stems, h.mixes-mixes)
	}
	e.judged(false) // still cut: no new mix
	e.judged(true)
	if m := e.Mixing(); m.Stems["drums_1.ogg"] != 1 || h.mixes != mixes+2 {
		t.Errorf("hit: %v, %d mixes", m.Stems, h.mixes-mixes)
	}
	e.judged(false)
	e.playModeResults()
	if e.Mixing().Stems["drums_2.ogg"] != 1 {
		t.Error("stems stay muted after play mode")
	}
}

func TestCalibration(t *testing.T) {
	var clicks, presses []float64
	for i := 0; i < 20; i++ {
		c := 1 + float64(i)*0.6
		clicks = append(clicks, c)
		if i >= 2 {
			presses = append(presses, c+0.08+float64(i%3-1)*0.01)
		}
	}
	presses = append(presses, 0.5, 5.5) // before the clicks and between two: strays
	ms, n := Calibration(clicks, presses)
	if ms != 80 || n != 16 {
		t.Errorf("calibration %d ms from %d presses", ms, n)
	}
}

// TestPlayModeCalibration: a press 100 ms after the note is a hit once 100 ms is calibrated.
func TestPlayModeCalibration(t *testing.T) {
	defer project.WritePrefs(project.Prefs{})
	for _, cal := range []int{0, 100} {
		project.WritePrefs(project.Prefs{CalibrationMs: cal})
		h := &fakeHost{choice: -1}
		e := New(testSong(), "Test", false, h, nil)
		e.setPart("drums")
		e.pm = &playMode{held: map[int]bool{}, missAt: map[int]int{}, window: 0.07, lag: float64(project.ReadPrefs().CalibrationMs) / 1000}
		e.pm.chords = []pmChord{{tick: 0, time: 1, lanes: []int{0}, got: map[int]bool{}}}
		h.pos = 1.1
		e.playLane(0)
		if hit := e.pm.hits == 1; hit != (cal == 100) {
			t.Errorf("calibration %d: hits %d", cal, e.pm.hits)
		}
	}
}

// TestPartKeepsDifficulty: the difficulty picked with Alt D stays when T moves to another part, also
// through vocals and through a part with no notes on that difficulty.
func TestPartKeepsDifficulty(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := New(testSong(), "Test", false, h, nil)
	e.setPart("guitar")
	for e.diff != song.Easy {
		e.cycleDiff(1)
	}
	for _, p := range []string{"bass", "vocals", "drums", "guitar"} {
		e.setPart(p)
		want := song.Easy
		if p == "vocals" {
			want = song.Expert
		}
		if e.diff != want {
			t.Errorf("%s: difficulty %d, want %d", p, e.diff, want)
		}
	}
}
