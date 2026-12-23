package song

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// testChartText is a .chart with one Expert guitar track; notes are "tick fret length" lines.
func testChartText(res int, song string, notes ...[3]int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[Song]\n{\n  Resolution = %d\n%s}\n[SyncTrack]\n{\n  0 = TS 4\n  0 = B 120000\n}\n[ExpertSingle]\n{\n", res, song)
	for _, n := range notes {
		fmt.Fprintf(&b, "  %d = N %d %d\n", n[0], n[1], n[2])
	}
	b.WriteString("}\n")
	return b.String()
}

// convertChart reads a .chart as YARG does and again after the editor saves it as MIDI (with the
// song.ini the editor saves).
func convertChart(t *testing.T, text string, ini *Ini) (orig, saved []*chartfile.Note) {
	t.Helper()
	a := chartfile.ReadChart(text, ini.Map())
	s := ReadChart(text, ini)
	b, err := chartfile.ReadMidi(s.MIDI(), ini.Map())
	if err != nil {
		t.Fatal(err)
	}
	return a.Notes("guitar", "expert"), b.Notes("guitar", "expert")
}

func sameKinds(t *testing.T, orig, saved []*chartfile.Note) {
	t.Helper()
	if len(orig) != len(saved) {
		t.Fatalf("%d notes, %d after saving", len(orig), len(saved))
	}
	for i := range orig {
		if orig[i].Kind != saved[i].Kind {
			t.Errorf("note at tick %d: %s in the .chart, %s after saving", orig[i].Tick, orig[i].Kind, saved[i].Kind)
		}
	}
}

// At 480 a .chart's HOPO distance is 162 ticks and a MIDI's 161: a note exactly 162 after the last
// stays a HOPO.
func TestChartHopoDistance(t *testing.T) {
	orig, saved := convertChart(t, testChartText(480, "", [3]int{0, 0, 0}, [3]int{162, 1, 0}, [3]int{480, 2, 0}), &Ini{})
	if orig[1].Kind != chartfile.HOPO {
		t.Fatalf("setup: note 2 is %s in the .chart", orig[1].Kind)
	}
	sameKinds(t, orig, saved)
}

// A MIDI plays a single note after a chord holding its fret as a strum; a .chart as a HOPO.
func TestChartChordHopo(t *testing.T) {
	orig, saved := convertChart(t, testChartText(192, "", [3]int{0, 0, 0}, [3]int{0, 1, 0}, [3]int{48, 1, 0}, [3]int{96, 2, 0}), &Ini{})
	if orig[1].Kind != chartfile.HOPO {
		t.Fatalf("setup: note 2 is %s in the .chart", orig[1].Kind)
	}
	sameKinds(t, orig, saved)
}

// hopofreq 5 is a whole beat.
func TestChartHopofreq(t *testing.T) {
	ini := &Ini{}
	ini.Set("hopofreq", "5")
	if got := ChartHopoThreshold(192, ini); got != 193 {
		t.Errorf("threshold %d, want 193", got)
	}
	orig, saved := convertChart(t, testChartText(192, "", [3]int{0, 0, 0}, [3]int{190, 1, 0}), ini)
	if orig[1].Kind != chartfile.HOPO {
		t.Fatalf("setup: note 2 is %s in the .chart", orig[1].Kind)
	}
	sameKinds(t, orig, saved)
}

// Forced notes (N 5) keep their flip after saving.
func TestChartForcedNotes(t *testing.T) {
	text := testChartText(192, "", [3]int{0, 0, 0}, [3]int{48, 1, 0}, [3]int{48, 5, 0}, [3]int{192, 2, 0}, [3]int{192, 5, 0}, [3]int{240, 3, 0}, [3]int{240, 6, 0})
	orig, saved := convertChart(t, text, &Ini{})
	want := []string{chartfile.STRUM, chartfile.STRUM, chartfile.HOPO, chartfile.TAP}
	for i, k := range want {
		if orig[i].Kind != k {
			t.Fatalf("setup: note %d is %s in the .chart, want %s", i+1, orig[i].Kind, k)
		}
	}
	sameKinds(t, orig, saved)
}

// A .chart keeps short sustains; the MIDI must too, without giving the other notes one.
func TestChartShortSustain(t *testing.T) {
	ini := &Ini{}
	orig, saved := convertChart(t, testChartText(192, "", [3]int{0, 0, 30}, [3]int{192, 1, 0}), ini)
	if ini.Get("sustain_cutoff_threshold") != "2" {
		t.Errorf("sustain_cutoff_threshold %q, want 2", ini.Get("sustain_cutoff_threshold"))
	}
	if saved[1].EndTick != 192 {
		t.Errorf("a note without a sustain ends at %d after saving, want 192", saved[1].EndTick)
	}
	for _, v := range []string{"0", "-1"} {
		ini := &Ini{}
		ini.Set("sustain_cutoff_threshold", v)
		if _, saved := convertChart(t, testChartText(192, "", [3]int{0, 0, 30}, [3]int{192, 1, 0}), ini); saved[0].EndTick != 30 || saved[1].EndTick != 192 {
			t.Errorf("cutoff %s: notes end at %d and %d, want 30 and 192", v, saved[0].EndTick, saved[1].EndTick)
		}
	}
	if orig[0].EndTick != 30 || saved[0].EndTick != 30 {
		t.Errorf("sustain ends at %d in the .chart, %d after saving, want 30", orig[0].EndTick, saved[0].EndTick)
	}
	ini = &Ini{}
	ini.Set("sustain_cutoff_threshold", "40")
	ReadChart(testChartText(192, "", [3]int{0, 0, 30}), ini)
	if ini.Get("sustain_cutoff_threshold") != "40" {
		t.Errorf("song.ini's own cutoff changed to %q", ini.Get("sustain_cutoff_threshold"))
	}
}

// Reading the same song.ini twice gives the same result (the reader only adds missing keys).
func TestChartReadTwice(t *testing.T) {
	text := testChartText(480, "", [3]int{0, 0, 0}, [3]int{162, 1, 0})
	ini := &Ini{}
	first := ReadChart(text, ini).MIDI()
	if string(ReadChart(text, ini).MIDI()) != string(first) {
		t.Error("second read saves a different MIDI")
	}
}

// Easy has a cymbal where Expert has a tom, and the other way round: Expert decides for both.
func TestChartTomDisagreement(t *testing.T) {
	s := ReadChart("[SyncTrack]\n{\n0 = B 120000\n}\n"+
		"[EasyDrums]\n{\n0 = N 2 0\n0 = N 66 0\n96 = N 2 0\n}\n"+
		"[ExpertDrums]\n{\n0 = N 2 0\n96 = N 2 0\n96 = N 66 0\n}\n", &Ini{})
	for _, d := range []int{0, Expert} {
		if h := s.Drums.Diffs[d]; !h[0].Tom || h[1].Tom {
			t.Errorf("difficulty %d: %+v, want a tom then a cymbal", d, h)
		}
	}
}

func TestChartDrumsNotPro(t *testing.T) {
	drums := "[SyncTrack]\n{\n0 = B 120000\n}\n[ExpertDrums]\n{\n0 = N 2 0\n96 = N 3 0\n}\n"
	ini := &Ini{}
	ReadChart(drums, ini)
	if ini.Get("pro_drums") != "False" {
		t.Errorf("pro_drums %q, want False", ini.Get("pro_drums"))
	}
	ini = &Ini{}
	ReadChart(strings.Replace(drums, "96 = N 3 0", "96 = N 3 0\n96 = N 67 0", 1), ini)
	if ini.Get("pro_drums") != "True" {
		t.Errorf("pro_drums %q with cymbals, want True", ini.Get("pro_drums"))
	}
}

func TestChartSongDetails(t *testing.T) {
	song := "  Name = \"Song A\"\n  Artist = \"Band\"\n  Charter = \"Someone\"\n  Year = \", 2005\"\n  Offset = 0.25\n  PreviewStart = 12.5\n  Difficulty = 3\n"
	ini := &Ini{}
	ini.Set("artist", "Other band")
	ReadChart(testChartText(192, song, [3]int{0, 0, 0}), ini)
	want := map[string]string{"name": "Song A", "artist": "Other band", "charter": "Someone", "year": "2005",
		"delay": "250", "preview_start_time": "12500", "diff_band": "3"}
	for k, v := range want {
		if ini.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, ini.Get(k), v)
		}
	}
}

func TestDecodeChartUTF16(t *testing.T) {
	text := testChartText(480, "  Name = \"Café ♫\"\n", [3]int{0, 0, 0}, [3]int{162, 1, 0})
	for _, big := range []bool{false, true} {
		b := []byte{0xFF, 0xFE}
		if big {
			b = []byte{0xFE, 0xFF}
		}
		for _, u := range utf16.Encode([]rune(text)) {
			if big {
				b = append(b, byte(u>>8), byte(u))
			} else {
				b = append(b, byte(u), byte(u>>8))
			}
		}
		if got := chartfile.DecodeChart(b); got != text {
			t.Fatalf("big endian %v: decoded text differs", big)
		}
	}
	ini := &Ini{}
	s := ReadChart(text, ini)
	if s.Res != 480 || ini.Get("name") != "Café ♫" {
		t.Errorf("resolution %d, name %q", s.Res, ini.Get("name"))
	}
}

// .chart lyrics become PART VOCALS lyrics and phrases with no sung notes.
func TestChartLyrics(t *testing.T) {
	text := testChartText(192, "", [3]int{0, 0, 0}, [3]int{1920, 1, 0}) + `[Events]
{
  0 = E "phrase_start"
  0 = E "lyric Hel-"
  96 = E "lyric lo"
  384 = E "phrase_end"
  768 = E "phrase_start"
  768 = E "lyric world"
  1152 = E "phrase_start"
  1152 = E "lyric a-"
  1200 = E "lyric gain"
  1500 = E "section Verse"
}
`
	s := ReadChart(text, &Ini{})
	back, err := ReadMidi(s.MIDI(), &Ini{})
	if err != nil {
		t.Fatal(err)
	}
	v := back.Vocals["vocals"]
	if v == nil {
		t.Fatal("no PART VOCALS")
	}
	if len(v.Notes) != 0 {
		t.Errorf("%d sung notes, want none", len(v.Notes))
	}
	var lyrics []string
	for _, e := range v.Events {
		if isLyricEvent(e) {
			lyrics = append(lyrics, fmt.Sprintf("%d %s", e.Tick, e.Data))
		}
	}
	if got := strings.Join(lyrics, ", "); got != "0 Hel-, 96 lo, 768 world, 1152 a-, 1200 gain" {
		t.Errorf("lyrics %s", got)
	}
	var phrases []string
	for _, p := range v.SpansOf(NotePhrase) {
		phrases = append(phrases, fmt.Sprintf("%d-%d", p.Start, p.End))
	}
	// The last line has no end: it runs to a beat after the last event (1920 + 192 + 1).
	if got := strings.Join(phrases, " "); got != "0-384 768-1152 1152-2113" {
		t.Errorf("phrases %s", got)
	}
	if len(back.Events) == 0 || !strings.Contains(string(back.Events[0].Data), "section Verse") {
		t.Error("section lost")
	}
	if ReadChart(testChartText(192, "", [3]int{0, 0, 0}), &Ini{}).Vocals["vocals"] != nil {
		t.Error("PART VOCALS made for a chart without lyrics")
	}
}
