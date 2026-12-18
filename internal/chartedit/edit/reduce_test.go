package edit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// checkReduced checks a part's lower difficulties against the reduce rules: the gap between chords,
// the chord size and the highest fret or pad count.
func checkReduced(t *testing.T, name string, e *Editor) {
	t.Helper()
	res := e.Song.Res
	for d := song.Easy; d <= song.Hard; d++ {
		ns, _ := e.getNotesOf(d)
		ticks, at := chords(ns)
		gap := int(reduceGap[d]*float64(res) + 0.5)
		for i, tk := range ticks {
			if i > 0 && tk-ticks[i-1] < gap {
				t.Errorf("%s %s %s: chords %d and %d closer than %d", name, e.part, song.DiffNames[d], ticks[i-1], tk, gap)
				return
			}
			c := at[tk]
			size := map[string][3]int{"drums": {1, 2, 3}, "prokeys": {1, 2, 3}}[e.part]
			if e.isFive() {
				size = [3]int{1, 2, 2}
			}
			if len(c) > size[d] {
				t.Errorf("%s %s %s: %d notes at %d", name, e.part, song.DiffNames[d], len(c), tk)
				return
			}
			for _, n := range c {
				if e.isFive() && n.Lane > [3]int{3, 4, 5}[d] {
					t.Errorf("%s %s %s: fret %d at %d", name, e.part, song.DiffNames[d], n.Lane, tk)
					return
				}
				if e.part == "drums" && n.Lane == song.PadKick2 {
					t.Errorf("%s: Expert+ kick on %s", name, song.DiffNames[d])
					return
				}
			}
		}
	}
}

func TestAutoReduce(t *testing.T) {
	h := &fakeHost{}
	s := song.New()
	g := &song.FiveTrack{}
	for d := range g.Diffs {
		g.Diffs[d] = &song.FiveDiff{Force: map[int]song.Force{}}
	}
	// Sixteenths climbing green to orange, a three-note chord, then quarters.
	ex := g.Diffs[song.Expert]
	for i := 0; i < 16; i++ {
		ex.Gems = append(ex.Gems, song.Gem{Tick: i * 120, Lane: 1 + i%5})
	}
	ex.Gems = append(ex.Gems, song.Gem{Tick: 1920, Lane: 1}, song.Gem{Tick: 1920, Lane: 3}, song.Gem{Tick: 1920, Lane: 5})
	ex.Force[240] = song.ForceHopo
	s.Five["guitar"] = g
	s.Drums = &song.DrumTrack{}
	for i := 0; i < 16; i++ {
		s.Drums.Diffs[song.Expert] = append(s.Drums.Diffs[song.Expert],
			song.DrumHit{Tick: i * 120, Pad: song.PadYellow}, song.DrumHit{Tick: i * 120, Pad: song.PadKick2})
		if i%4 == 2 {
			s.Drums.Diffs[song.Expert] = append(s.Drums.Diffs[song.Expert], song.DrumHit{Tick: i * 120, Pad: song.PadRed, Dyn: song.DynAccent})
		}
	}
	s.Keys[song.Expert] = &song.KeysTrack{Notes: []song.Gem{{Tick: 0, Lane: 0}, {Tick: 0, Lane: 4}, {Tick: 0, Lane: 7}, {Tick: 0, Lane: 12}}}
	s.Keys[song.Expert].Spans = []song.Span{{Start: 0, End: 480, Note: song.NoteStar, Vel: 100}}
	e := New(s, "Test", false, h, nil)
	h.choice = 2 // every part, only the empty difficulties
	e.Key('R', Ctrl|Shift)
	if !strings.HasPrefix(h.last(), "Made Guitar, from 17 Expert chords: Hard 9, Medium 9, Easy 5. Drums") {
		t.Fatalf("said %q", h.last())
	}
	for _, p := range []string{"guitar", "drums", "prokeys"} {
		e.part = p
		checkReduced(t, "test", e)
	}
	e.part = "guitar"
	if ns, f := e.getNotesOf(song.Hard); len(ns) == 0 || f[240] != song.ForceHopo {
		t.Errorf("Hard: %d notes, force %v", len(ns), f)
	}
	if ns, _ := e.getNotesOf(song.Easy); len(ns) != 5 { // beats 1-4 and the chord's top note
		t.Errorf("Easy guitar: %d notes", len(ns))
	}
	if sp := s.Keys[song.Easy].SpansOf(song.NoteStar); len(sp) != 1 {
		t.Errorf("Easy pro keys star power: %v", sp)
	}
	// Again: nothing is empty, so nothing is made and nothing is added to undo.
	undo := len(e.undo)
	e.Key('R', Ctrl|Shift)
	if !strings.HasPrefix(h.last(), "Nothing made: guitar hard, medium and easy") || len(e.undo) != undo {
		t.Errorf("again: %q, undo %d -> %d", h.last(), undo, len(e.undo))
	}
	e.Key('Z', Ctrl)
	if ns, _ := e.getNotesOf(song.Hard); len(ns) != 0 {
		t.Errorf("undo left %d Hard notes", len(ns))
	}
}

func TestGenerateVenue(t *testing.T) {
	h := &fakeHost{choice: 0}
	s := testSong()
	s.Five["guitar"].Spans = append(s.Five["guitar"].Spans, song.Span{Start: 480, End: 960, Note: song.NoteSolo, Vel: 100})
	e := New(s, "Test", false, h, nil)
	e.Key('A', Ctrl|Shift)
	if !strings.HasPrefix(h.last(), "Made 3 drum animations, 2 hand positions") {
		t.Fatalf("said %q", h.last())
	}
	// Saved and read back: what YARG reads.
	back, err := song.ReadMidi(e.Song.MIDI(), e.Song.Ini)
	if err != nil {
		t.Fatal(err)
	}
	anims := map[int]bool{}
	for _, sp := range back.Drums.Spans {
		if sp.Note >= 24 && sp.Note <= 51 {
			anims[sp.Note] = true
		}
	}
	// Kick, the yellow cymbal (hi-hat) and the snare-less blue tom.
	for _, n := range []int{24, 31, 49} {
		if !anims[n] {
			t.Errorf("no drum animation %d: %v", n, anims)
		}
	}
	var venue []string
	for _, o := range back.Other {
		if o.Name == "VENUE" {
			_, evs := song.TrackSpans(o)
			for _, ev := range evs {
				venue = append(venue, ev.Text())
			}
		}
	}
	joined := strings.Join(venue, " ")
	for _, want := range []string{"coop_all_far", "directed_guitar", "lighting (verse)"} {
		if !strings.Contains(joined, want) {
			t.Errorf("venue has no %s: %v", want, venue)
		}
	}
	var states []string
	for _, ev := range back.Five["guitar"].Events {
		if ev.IsText() && stateWords[ev.Text()] {
			states = append(states, ev.Text())
		}
	}
	if strings.Join(states, " ") != "play play_solo play idle" {
		t.Errorf("guitar states: %v", states)
	}
	// Only where there are none: nothing left to make.
	e.Key('A', Ctrl|Shift)
	if !strings.HasPrefix(h.last(), "Nothing made") {
		t.Errorf("again: %q", h.last())
	}
}

// TestReduceAndVenueLocalCharts runs both on every local chart: the reduced difficulties keep the
// rules and the saved file still reads.
func TestReduceAndVenueLocalCharts(t *testing.T) {
	home, _ := os.UserHomeDir()
	root := filepath.Join(home, "AppData", "Local", "YARC", "Songs")
	n := 0
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		var mid, iniData []byte
		name := filepath.Base(filepath.Dir(p))
		switch lower := strings.ToLower(d.Name()); {
		case lower == "notes.mid":
			mid, _ = os.ReadFile(p)
			iniData, _ = os.ReadFile(filepath.Join(filepath.Dir(p), "song.ini"))
		case strings.HasSuffix(lower, ".sng"):
			f, err := sng.Open(p)
			if err != nil {
				return nil
			}
			mid, _ = f.Read("notes.mid")
			var b strings.Builder
			for k, v := range f.Metadata {
				b.WriteString(k + " = " + v + "\n")
			}
			iniData = []byte("[song]\n" + b.String())
			name = d.Name()
		}
		if mid == nil {
			return nil
		}
		s, err := song.ReadMidi(mid, song.ReadIni(iniData))
		if err != nil {
			return nil
		}
		h := &fakeHost{choice: 3}
		e := New(s, "Test", false, h, nil)
		counts := func() (out [4]int) {
			for d := range out {
				ns, _ := e.getNotesOf(d)
				_, at := chords(ns)
				out[d] = len(at)
			}
			return
		}
		e.part = "guitar"
		before := counts()
		e.Key('R', Ctrl|Shift)
		e.part = "guitar"
		if before[song.Expert] > 0 {
			t.Logf("%s guitar chords E/M/H/X: charted %v, made %v", name, before, counts())
		}
		h.choice = 1
		e.Key('A', Ctrl|Shift)
		for _, part := range Parts {
			if isVocalPart(part.Key) {
				continue
			}
			e.part = part.Key
			if e.reducible() {
				checkReduced(t, name, e)
			}
		}
		if _, err := chartfile.ReadMidi(e.Song.MIDI(), e.Song.Ini.Map()); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		n++
		return nil
	})
	t.Logf("%d charts", n)
}
