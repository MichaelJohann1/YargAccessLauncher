package song

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// sample is a small song with every kind of thing the editor writes.
func sample() *Song {
	s := New()
	s.Tempos = append(s.Tempos, Tempo{1920 * 2, 400000})
	s.Sigs = append(s.Sigs, Sig{1920 * 4, 3, 4})
	s.Events = []Event{textEvent(0, "[music_start]"), textEvent(1920, "[section intro]"), textEvent(1920*8, "[end]")}
	g := &FiveTrack{}
	for d := 0; d < 4; d++ {
		g.Diffs[d] = &FiveDiff{Force: map[int]Force{}}
	}
	ex := g.Diffs[Expert]
	ex.Gems = []Gem{{0, 60, 1}, {0, 60, 2}, {240, 60, 3}, {480, 960, 0}, {1920, 60, 4}, {2040, 60, 5}, {2160, 60, 4}, {2400, 300, 2}}
	ex.Force[240] = ForceHopo
	ex.Force[1920] = ForceTap
	ex.Force[2040] = ForceTap
	ex.Force[2160] = ForceTap
	ex.Force[2400] = ForceStrum
	hd := g.Diffs[Hard]
	hd.Gems = []Gem{{0, 60, 1}, {1920, 60, 3}, {2040, 60, 2}}
	hd.Force[1920] = ForceTap // 1920 taps on both; 2040 only on Expert: SysEx
	g.Spans = []Span{{0, 1920, NoteStar, 100, 0}, {1920, 2400, NoteSolo, 100, 0}}
	s.Five["guitar"] = g
	dr := &DrumTrack{}
	dr.Diffs[Expert] = []DrumHit{{0, 60, PadKick, 0, false}, {0, 60, PadYellow, 0, false}, {240, 60, PadYellow, DynGhost, true},
		{480, 60, PadKick2, 0, false}, {480, 60, PadBlue, DynAccent, false}, {720, 60, PadGreen, 0, true}, {960, 60, PadRed, 0, false}}
	dr.Diffs[Easy] = []DrumHit{{0, 60, PadKick, 0, false}, {240, 60, PadYellow, 0, true}}
	dr.Spans = []Span{{1920, 3840, 120, 100, 0}, {1920, 3840, 121, 100, 0}, {0, 960, 126, 45, 0}}
	s.Drums = dr
	k := &KeysTrack{Notes: []Gem{{0, 480, 0}, {0, 480, 4}, {480, 120, 24}}}
	k.Spans = []Span{{0, 10, 0, 100, 0}, {480, 960, 126, 100, 0}}
	s.Keys[Expert] = k
	s.Other = []RawTrack{{Name: "PART VOCALS", Events: []Event{nameEvent("PART VOCALS"), textEvent(0, "Hel-"),
		{Tick: 0, Status: 0x90, Data: []byte{60, 100}}, {Tick: 240, Status: 0x80, Data: []byte{60, 0}}}}}
	s.Ini.Set("name", "Test Song")
	s.Ini.Set("artist", "Tester")
	return s
}

// strip clears what a write fills in (names, the source's BEAT track) for comparing two reads.
func strip(s *Song) {
	s.HadBeat = false
	for _, t := range s.Five {
		t.Name = ""
	}
	if s.Drums != nil {
		s.Drums.Name = ""
	}
	for _, k := range s.Keys {
		if k != nil {
			k.Name = ""
		}
	}
	s.TempoExtras = nil
}

func TestRoundTripSample(t *testing.T) {
	a := sample()
	data := a.MIDI()
	b, err := ReadMidi(data, a.Ini)
	if err != nil {
		t.Fatal(err)
	}
	if !b.HadBeat {
		t.Error("no BEAT track written")
	}
	c, err := ReadMidi(b.MIDI(), b.Ini)
	if err != nil {
		t.Fatal(err)
	}
	strip(a)
	strip(b)
	strip(c)
	if !reflect.DeepEqual(b, c) {
		t.Fatalf("second round trip changed the song")
	}
	if !reflect.DeepEqual(a.Five["guitar"].Diffs, b.Five["guitar"].Diffs) {
		t.Errorf("guitar changed:\n%+v\n%+v", a.Five["guitar"].Diffs[Expert], b.Five["guitar"].Diffs[Expert])
	}
	for d := 0; d < 4; d++ {
		SortHits(a.Drums.Diffs[d])
		if len(a.Drums.Diffs[d]) == 0 && len(b.Drums.Diffs[d]) == 0 {
			continue
		}
		if !reflect.DeepEqual(a.Drums.Diffs[d], b.Drums.Diffs[d]) {
			t.Errorf("drums %s changed:\n%+v\n%+v", DiffNames[d], a.Drums.Diffs[d], b.Drums.Diffs[d])
		}
	}
	if !reflect.DeepEqual(a.Keys[Expert].Notes, b.Keys[Expert].Notes) {
		t.Errorf("pro keys changed")
	}
	if !reflect.DeepEqual(a.Tempos, b.Tempos) || !reflect.DeepEqual(a.Sigs, b.Sigs) {
		t.Errorf("tempo map changed: %v %v", b.Tempos, b.Sigs)
	}
	if v := b.Vocals["vocals"]; v == nil || len(v.Notes) != 1 || v.Notes[0] != (VNote{Tick: 0, Len: 240, Pitch: 60, Lyric: "Hel-", Vel: 100, LyricMeta: 1}) {
		t.Errorf("vocals not kept: %+v", b.Vocals)
	}

	// What YARG plays, through the preview's YARG-matching reader.
	ch, err := chartfile.ReadMidi(data, a.Ini.Map())
	if err != nil {
		t.Fatal(err)
	}
	notes := ch.Notes("guitar", "expert")
	kinds := map[int]string{}
	for _, n := range notes {
		kinds[n.Tick] = n.Kind
	}
	want := map[int]string{0: "strum", 240: "hopo", 480: "strum", 1920: "tap", 2040: "tap", 2160: "tap", 2400: "strum"}
	for tk, k := range want {
		if kinds[tk] != k {
			t.Errorf("tick %d: %s, want %s", tk, kinds[tk], k)
		}
	}
	if notes[2].Frets[0] != 0 {
		t.Errorf("open note read as %v", notes[2].Frets)
	}
	hard := ch.Notes("guitar", "hard")
	if hard[1].Kind != "tap" || hard[2].Kind == "tap" {
		t.Errorf("hard taps wrong: %s %s", hard[1].Kind, hard[2].Kind)
	}
	if !notes[0].Star || notes[4].Star {
		t.Errorf("star power wrong")
	}
	if ch.DrumMode != chartfile.PRO {
		t.Errorf("drum mode %s", ch.DrumMode)
	}
	dn := ch.DrumNotes("expert")
	if c := dn[1].Hits[0]; c.Lane != 2 || c.Cymbal || c.Volume != 0.45 {
		t.Errorf("ghost tom read as %+v", c)
	}
	if c := dn[0].Hits[1]; !c.Cymbal {
		t.Errorf("yellow cymbal read as a tom")
	}
}

// songFolders is YARG's song folders on this machine (none on a build machine).
func songFiles(t *testing.T) map[string]map[string][]byte {
	out := map[string]map[string][]byte{}
	home, _ := os.UserHomeDir()
	root := filepath.Join(home, "AppData", "Local", "YARC", "Songs")
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := strings.ToLower(d.Name())
		switch {
		case strings.HasSuffix(name, ".sng"):
			f, err := sng.Open(p)
			if err != nil {
				return nil
			}
			files := map[string][]byte{}
			for _, n := range []string{"notes.mid", "song.ini"} {
				if b, err := f.Read(n); err == nil {
					files[n] = b
				}
			}
			if len(f.Metadata) > 0 && files["song.ini"] == nil {
				var b strings.Builder
				for k, v := range f.Metadata {
					b.WriteString(k + " = " + v + "\n")
				}
				files["song.ini"] = []byte(b.String())
			}
			out[p] = files
		case name == "notes.mid":
			files := map[string][]byte{"notes.mid": nil}
			files["notes.mid"], _ = os.ReadFile(p)
			files["song.ini"], _ = os.ReadFile(filepath.Join(filepath.Dir(p), "song.ini"))
			out[p] = files
		}
		return nil
	})
	return out
}

// TestRoundTripLocalCharts loads every local notes.mid, saves it and checks that YARG would read
// the same notes, kinds, star power, cymbals and dynamics from the saved file.
func TestRoundTripLocalCharts(t *testing.T) {
	charts := songFiles(t)
	n := 0
	for path, files := range charts {
		mid := files["notes.mid"]
		if mid == nil {
			continue
		}
		ini := ReadIni(files["song.ini"])
		s, err := ReadMidi(mid, ini)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		saved := s.MIDI()
		a, err1 := chartfile.ReadMidi(mid, ini.Map())
		b, err2 := chartfile.ReadMidi(saved, ini.Map())
		if err1 != nil || err2 != nil {
			t.Errorf("%s: %v %v", path, err1, err2)
			continue
		}
		compareCharts(t, filepath.Base(path), a, b, true)
		compareVocals(t, filepath.Base(path), mid, saved)
		again, err := ReadMidi(saved, ini)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(again.MIDI(), saved) {
			t.Errorf("%s: a second save differs from the first", path)
		}
		n++
	}
	t.Logf("%d local charts round-tripped", n)
}

// compareCharts checks YARG would play two charts the same. lengths: compare five-fret sustains.
// Cymbal flags are ignored on plain four-lane drums, which have none.
// sharedPhrases handles a .chart whose easier difficulties have their own star power or fills.
// MIDI has one set for every difficulty, so those can't survive the conversion: clear removes the
// flags so the rest of the notes are still compared. It always returns true. A MIDI round trip
// (lengths) and Expert are left alone.
func sharedPhrases(t *testing.T, name, d string, lengths bool, clear func()) bool {
	t.Helper()
	if !lengths && d != "expert" {
		t.Logf("%s: %s star power or fills not compared, MIDI has one set for all difficulties", name, d)
		clear()
	}
	return true
}

func compareCharts(t *testing.T, name string, a, b *chartfile.Chart, lengths bool) {
	t.Helper()
	if !reflect.DeepEqual(a.PartsMap(), b.PartsMap()) {
		t.Errorf("%s: parts %v, saved %v", name, a.PartsMap(), b.PartsMap())
		return
	}
	if a.DrumMode != b.DrumMode {
		t.Errorf("%s: drum mode %s, saved %s", name, a.DrumMode, b.DrumMode)
	}
	if !reflect.DeepEqual(a.Tempo.Tempos, b.Tempo.Tempos) || !reflect.DeepEqual(a.Tempo.Signatures, b.Tempo.Signatures) {
		t.Errorf("%s: tempo map changed", name)
	}
	for _, p := range a.Parts() {
		for _, d := range p.Difficulties {
			switch p.Name {
			case "drums":
				x, y := a.DrumNotes(d), b.DrumNotes(d)
				if a.DrumMode == chartfile.FOUR {
					for _, n := range append(append([]*chartfile.DrumNote{}, x...), y...) {
						for i := range n.Hits {
							n.Hits[i].Cymbal = false
						}
					}
				}
				if !reflect.DeepEqual(x, y) && sharedPhrases(t, name, d, lengths, func() {
					for _, n := range append(append([]*chartfile.DrumNote{}, x...), y...) {
						n.Star, n.StarStart, n.StarEnd, n.Activator = false, false, false, false
						for i := range n.Hits { // the tom markers are shared too
							n.Hits[i].Cymbal = false
						}
					}
				}) && !reflect.DeepEqual(x, y) {
					t.Errorf("%s: drums %s differ (%d / %d notes)", name, d, len(x), len(y))
					for i := range min(len(x), len(y)) {
						if !reflect.DeepEqual(x[i], y[i]) {
							t.Logf("first: %+v\n saved: %+v", *x[i], *y[i])
							break
						}
					}
				}
			case "prokeys":
				if x, y := a.ProkeysNotes(d), b.ProkeysNotes(d); !reflect.DeepEqual(x, y) {
					t.Errorf("%s: pro keys %s differ", name, d)
				}
			default:
				x, y := a.Notes(p.Name, d), b.Notes(p.Name, d)
				if !lengths {
					for _, n := range append(append([]*chartfile.Note{}, x...), y...) {
						n.EndTick, n.End, n.Safe = n.Tick, n.Time, n.Time
					}
				}
				if !reflect.DeepEqual(x, y) && sharedPhrases(t, name, d, lengths, func() {
					for _, n := range append(append([]*chartfile.Note{}, x...), y...) {
						n.Star, n.StarStart, n.StarEnd = false, false, false
					}
				}) && !reflect.DeepEqual(x, y) {
					t.Errorf("%s: %s %s differ (%d / %d notes)", name, p.Name, d, len(x), len(y))
					for i := range min(len(x), len(y)) {
						if !reflect.DeepEqual(x[i], y[i]) {
							t.Logf("first: %+v\n saved: %+v", *x[i], *y[i])
							break
						}
					}
				}
			}
		}
	}
}

func TestSaveFolder(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "song.ini"), []byte("[song]\nName = Old\nartist = Someone\nicon = x\n"), 0o644)
	s, err := LoadFolder(dir)
	if err != nil || s.Ini.Get("name") != "Old" {
		t.Fatal(err, s.Ini.Get("name"))
	}
	s.Ini.Set("name", "New")
	s.Ini.Set("charter", "Me")
	s.Five["bass"] = &FiveTrack{Diffs: [4]*FiveDiff{Expert: {Gems: []Gem{{0, 60, 1}}, Force: map[int]Force{}}}}
	if err := s.SaveFolder(dir); err != nil {
		t.Fatal(err)
	}
	ini, _ := os.ReadFile(filepath.Join(dir, "song.ini"))
	if string(ini) != "[song]\r\nName = New\r\nartist = Someone\r\nicon = x\r\ncharter = Me\r\n" {
		t.Errorf("song.ini: %q", ini)
	}
	b, err := LoadFolder(dir)
	if err != nil || b.Five["bass"] == nil || len(b.Five["bass"].Diffs[Expert].Gems) != 1 || b.Five["bass"].Name != "PART BASS" {
		t.Fatalf("bass not saved: %v", err)
	}
}

// TestChartConversion reads every local notes.chart, saves it as MIDI and checks YARG would play the
// MIDI the same as the .chart.
func TestChartConversion(t *testing.T) {
	n := 0
	home, _ := os.UserHomeDir()
	root := filepath.Join(home, "AppData", "Local", "YARC", "Songs")
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(p), ".sng") {
			return nil
		}
		f, err := sng.Open(p)
		if err != nil {
			return nil
		}
		text, err := f.Read("notes.chart")
		if err != nil {
			return nil
		}
		ini := &Ini{}
		for k, v := range f.Metadata {
			ini.Set(k, v)
		}
		// Load, as the preview does, so a byte order mark is stripped before the Resolution is read.
		a, err := chartfile.Load(map[string][]byte{"notes.chart": text}, ini.Map())
		if err != nil {
			t.Fatal(err)
		}
		s := ReadChart(chartfile.DecodeChart(text), ini)
		b, err := chartfile.ReadMidi(s.MIDI(), ini.Map())
		if err != nil {
			t.Fatal(err)
		}
		// A .chart sustain can run past the next note on the same fret; MIDI can't, so lengths may differ.
		compareCharts(t, filepath.Base(p), a, b, false)
		n++
		return nil
	})
	t.Logf("%d local .chart files converted", n)
}

// compareVocals checks every vocal track keeps the same notes (pitch, start, end, velocity) and the
// same text events at the same ticks.
func compareVocals(t *testing.T, name string, before, after []byte) {
	t.Helper()
	tracks := func(data []byte) map[string][]string {
		_, raw, err := readSMF(data)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string][]string{}
		for _, tr := range raw {
			key := vocalKey(strings.ToUpper(strings.TrimSpace(tr.Name)))
			if key == "" {
				continue
			}
			spans, rest := pairNotes(body(tr))
			var items []string
			for _, s := range spans {
				items = append(items, fmt.Sprintf("n %d %d %d %d", s.Start, s.End, s.Note, s.Vel))
			}
			for _, e := range rest {
				if e.isText() {
					items = append(items, fmt.Sprintf("t %d %d %q", e.Tick, e.Meta, e.Data))
				}
			}
			sort.Strings(items)
			out[key] = items
		}
		return out
	}
	a, b := tracks(before), tracks(after)
	if !reflect.DeepEqual(a, b) {
		for k := range a {
			if !reflect.DeepEqual(a[k], b[k]) {
				t.Errorf("%s: %s changed (%d / %d events)", name, k, len(a[k]), len(b[k]))
				for i := range min(len(a[k]), len(b[k])) {
					if a[k][i] != b[k][i] {
						t.Logf("first: %s, saved: %s", a[k][i], b[k][i])
						break
					}
				}
			}
		}
	}
	if len(a) > 0 {
		t.Logf("%s: %d vocal tracks kept", name, len(a))
	}
}
