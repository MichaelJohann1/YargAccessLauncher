package score

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/edit"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// A soprano with lyrics over a piano, two bars of 3/4 at 90 BPM with a rehearsal mark, a tie and a
// chord.
const sampleXML = `<?xml version="1.0" encoding="UTF-8"?>
<score-partwise version="4.0">
  <work><work-title>Little Song</work-title></work>
  <identification><creator type="composer">A. Composer</creator></identification>
  <part-list>
    <score-part id="P1"><part-name>Soprano</part-name>
      <score-instrument id="P1-I1"><instrument-name>Soprano</instrument-name><instrument-sound>voice.soprano</instrument-sound></score-instrument>
    </score-part>
    <score-part id="P2"><part-name>Piano</part-name>
      <score-instrument id="P2-I1"><instrument-name>Piano</instrument-name><instrument-sound>keyboard.piano</instrument-sound></score-instrument>
      <midi-instrument id="P2-I1"><midi-channel>2</midi-channel><midi-program>1</midi-program></midi-instrument>
    </score-part>
  </part-list>
  <part id="P1">
    <measure number="1">
      <attributes><divisions>2</divisions><time><beats>3</beats><beat-type>4</beat-type></time></attributes>
      <direction><direction-type><rehearsal>A</rehearsal></direction-type><sound tempo="90"/></direction>
      <note><pitch><step>C</step><octave>5</octave></pitch><duration>2</duration><voice>1</voice><lyric number="1"><syllabic>begin</syllabic><text>Hel</text></lyric></note>
      <note><pitch><step>D</step><octave>5</octave></pitch><duration>2</duration><voice>1</voice><lyric number="1"><syllabic>end</syllabic><text>lo</text></lyric></note>
      <note><pitch><step>E</step><octave>5</octave></pitch><duration>2</duration><voice>1</voice><tie type="start"/><lyric number="1"><syllabic>single</syllabic><text>world</text></lyric></note>
    </measure>
    <measure number="2">
      <note><pitch><step>E</step><octave>5</octave></pitch><duration>2</duration><voice>1</voice><tie type="stop"/></note>
      <note><rest/><duration>4</duration><voice>1</voice></note>
    </measure>
  </part>
  <part id="P2">
    <measure number="1">
      <attributes><divisions>1</divisions><time><beats>3</beats><beat-type>4</beat-type></time></attributes>
      <note><pitch><step>C</step><octave>4</octave></pitch><duration>3</duration><voice>1</voice></note>
      <note><chord/><pitch><step>E</step><octave>4</octave></pitch><duration>3</duration><voice>1</voice></note>
      <note><chord/><pitch><step>G</step><octave>4</octave></pitch><duration>3</duration><voice>1</voice></note>
    </measure>
    <measure number="2">
      <note><pitch><step>G</step><octave>3</octave></pitch><duration>1</duration><voice>1</voice></note>
      <note><pitch><step>B</step><octave>3</octave></pitch><duration>1</duration><voice>1</voice></note>
      <note><pitch><step>D</step><octave>4</octave></pitch><duration>1</duration><voice>1</voice></note>
    </measure>
  </part>
</score-partwise>`

func TestMusicXML(t *testing.T) {
	sc, err := ReadMusicXML([]byte(sampleXML))
	if err != nil {
		t.Fatal(err)
	}
	if sc.Title != "Little Song" || sc.Composer != "A. Composer" {
		t.Errorf("title %q composer %q", sc.Title, sc.Composer)
	}
	if len(sc.Tempos) != 1 || sc.Tempos[0].US != 666667 {
		t.Errorf("tempos %+v", sc.Tempos)
	}
	if len(sc.Sigs) != 1 || sc.Sigs[0].Num != 3 || sc.Sigs[0].Den != 4 {
		t.Errorf("sigs %+v", sc.Sigs)
	}
	if len(sc.Marks) != 1 || sc.Marks[0].Text != "A" || sc.Marks[0].Tick != 0 {
		t.Errorf("marks %+v", sc.Marks)
	}
	if len(sc.Parts) != 2 {
		t.Fatalf("%d parts", len(sc.Parts))
	}
	sop := sc.Parts[0].Notes
	var lyr []string
	for _, n := range sop {
		lyr = append(lyr, n.Lyric)
	}
	if strings.Join(lyr, " ") != "Hel- lo world" {
		t.Errorf("lyrics %q", lyr)
	}
	if len(sop) != 3 || sop[2].Tick != 960 || sop[2].Len != 960 || sop[2].Pitch != 76 {
		t.Errorf("tied note %+v", sop)
	}
	pno := sc.Parts[1]
	if pno.Program != 0 || len(pno.Notes) != 6 || pno.Notes[0].Len != 1440 || pno.Notes[3].Tick != 1440 {
		t.Errorf("piano %+v", pno)
	}

	pl := Arrange(sc)
	if len(pl.Keys) != 1 || pl.Keys[0].Name != "Piano" || len(pl.Voices) != 1 || pl.Voices[0].Name != "Soprano" {
		t.Fatalf("plan %+v", pl)
	}
	s := Chart(sc, pl)
	edit.FillEasier(s)
	if s.Ini.Get("name") != "Little Song" || s.Ini.Get("artist") != "A. Composer" {
		t.Errorf("ini %q %q", s.Ini.Get("name"), s.Ini.Get("artist"))
	}
	var sections []string
	for _, e := range s.Events {
		sections = append(sections, string(e.Data))
	}
	if strings.Join(sections, ",") != "[section a]" {
		t.Errorf("events %q", sections)
	}
	for d := song.Easy; d <= song.Expert; d++ {
		k := s.Keys[d]
		if k == nil || len(k.Notes) == 0 {
			t.Errorf("pro keys %s empty", song.DiffNames[d])
			continue
		}
		for _, g := range k.Notes {
			if g.Lane < 0 || g.Lane > 24 {
				t.Errorf("pro keys %s lane %d out of range", song.DiffNames[d], g.Lane)
			}
		}
		if f := s.Five["keys"].Diffs[d]; len(f.Gems) == 0 {
			t.Errorf("keys %s empty", song.DiffNames[d])
		}
	}
	if n := len(s.Keys[song.Expert].Notes); n != 6 {
		t.Errorf("expert pro keys %d notes, want 6", n)
	}
	v := s.Vocals["vocals"]
	if v == nil || len(v.Notes) != 3 || v.Notes[0].Lyric != "Hel-" || v.Notes[2].Pitch != 76 {
		t.Fatalf("vocals %+v", v)
	}
	phr := 0
	for _, sp := range v.Spans {
		if sp.Note == song.NotePhrase {
			phr++
		}
	}
	if phr != 1 {
		t.Errorf("%d phrases, want 1", phr)
	}
	if got := Summary(sc, pl); got != "Pro keys and keys from Piano. Vocals from Soprano. 1 sections" {
		t.Errorf("summary %q", got)
	}
}

// smf is a type 1 MIDI file at 96 ticks a beat from tracks of raw events (delta time already in).
func smf(tracks ...[]byte) []byte {
	var b bytes.Buffer
	b.WriteString("MThd")
	binary.Write(&b, binary.BigEndian, []uint32{6})
	binary.Write(&b, binary.BigEndian, []uint16{1, uint16(len(tracks)), 96})
	for _, tr := range tracks {
		tr = append(tr, 0, 0xFF, 0x2F, 0)
		b.WriteString("MTrk")
		binary.Write(&b, binary.BigEndian, uint32(len(tr)))
		b.Write(tr)
	}
	return b.Bytes()
}

func meta(kind byte, text string) []byte {
	return append([]byte{0, 0xFF, kind, byte(len(text))}, text...)
}

func TestMIDI(t *testing.T) {
	tempo := append([]byte{0, 0xFF, 0x51, 3, 0x07, 0xA1, 0x20}, meta(0x06, "Verse")...) // 120 BPM
	var voice []byte
	voice = append(voice, meta(0x03, "Voice")...)
	voice = append(voice, 0, 0xC0, 53)
	// Half a beat sung, half a beat rest, each note a beat after the last.
	for i, syl := range []string{"Hap", "py ", "day "} {
		m := meta(0x05, syl)
		if i > 0 {
			m[0] = 48
		}
		voice = append(voice, m...)
		voice = append(voice, 0, 0x90, byte(67+i), 100, 48, 0x80, byte(67+i), 0)
	}
	var piano []byte
	piano = append(piano, meta(0x03, "Piano")...)
	piano = append(piano, 0, 0x91, 48, 80, 0, 0x91, 52, 80, 96, 0x81, 48, 0, 0, 0x81, 52, 0)
	sc, err := ReadMIDI(smf(tempo, voice, piano))
	if err != nil {
		t.Fatal(err)
	}
	if sc.Tempos[0].US != 500000 || len(sc.Marks) != 1 || sc.Marks[0].Text != "Verse" {
		t.Errorf("tempos %+v marks %+v", sc.Tempos, sc.Marks)
	}
	if len(sc.Parts) != 2 {
		t.Fatalf("%d parts", len(sc.Parts))
	}
	v := sc.Parts[0]
	if v.Name != "Voice" || v.Program != 53 || len(v.Notes) != 3 {
		t.Fatalf("voice %+v", v)
	}
	if v.Notes[0].Lyric != "Hap-" || v.Notes[1].Lyric != "py" || v.Notes[2].Lyric != "day" {
		t.Errorf("lyrics %+v", v.Notes)
	}
	if v.Notes[1].Tick != 480 || v.Notes[0].Len != 240 { // 48 ticks of 96 is half a beat: 240 of 480
		t.Errorf("ticks %+v", v.Notes)
	}
	p := sc.Parts[1]
	if p.Name != "Piano" || len(p.Notes) != 2 || p.Notes[0].Len != 480 {
		t.Errorf("piano %+v", p)
	}
	pl := Arrange(sc)
	if len(pl.Keys) != 1 || len(pl.Voices) != 1 {
		t.Errorf("plan keys %d voices %d", len(pl.Keys), len(pl.Voices))
	}
}

func TestProKeysRange(t *testing.T) {
	// A run from far below to far above the pro keys range: every note must land in it.
	var ns []Note
	for i := range 40 {
		ns = append(ns, Note{Tick: i * 240, Len: 200, Pitch: 21 + i*2, Vel: 80})
	}
	s := song.New()
	bars := barStarts(s, 40*240)
	for _, g := range proKeys(ns, bars) {
		if g.Lane < 0 || g.Lane > 24 {
			t.Fatalf("lane %d", g.Lane)
		}
	}
	for _, v := range vocalNotes(ns) {
		if v.Pitch < song.VocalLow || v.Pitch > song.VocalHigh {
			t.Fatalf("vocal pitch %d", v.Pitch)
		}
	}
}

func TestWAV(t *testing.T) {
	b := wav([]float32{0, 1, -1}, []float32{0.5, 0, 0}, 1)
	if string(b[:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " || len(b) != 44+12 {
		t.Fatalf("header %q len %d", b[:16], len(b))
	}
	if int16(binary.LittleEndian.Uint16(b[48:])) != 32767 || int16(binary.LittleEndian.Uint16(b[52:])) != -32767 {
		t.Errorf("samples %v", b[44:])
	}
}

func TestBuiltInSounds(t *testing.T) {
	// 120 BPM at 480 ticks a beat: a beat is half a second.
	tm := &chartfile.TempoMap{Resolution: 480}
	tm.Finish()
	lines := []Line{
		{Program: pianoProgram, Notes: []Note{{Tick: 0, Len: 480, Pitch: 60, Vel: 90}}},
		{Program: choirProgram, Notes: []Note{{Tick: 960, Len: 480, Pitch: 67, Vel: 90}}},
		{Program: 40, Notes: []Note{{Tick: 1920, Len: 240, Pitch: 72}}},
		{Drums: true, Notes: []Note{{Tick: 2880, Len: 60, Pitch: 36}, {Tick: 2880, Len: 60, Pitch: 42}}},
	}
	b, err := Render(nil, tm, lines, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 44+4*SampleRate*4 {
		t.Fatalf("length %d", len(b))
	}
	loud := func(from, to float64) (peak int) {
		for i := int(from * SampleRate); i < int(to*SampleRate); i++ {
			peak = max(peak, abs(int(int16(binary.LittleEndian.Uint16(b[44+i*4:])))))
		}
		return
	}
	// Each sound starts on its beat, and nothing plays before the first one ends.
	for _, at := range []float64{0, 1, 2, 3} {
		if p := loud(at, at+0.2); p < 2000 {
			t.Errorf("quiet at %.1f s: peak %d", at, p)
		}
	}
	if p := loud(0.9, 0.99); p > 200 {
		t.Errorf("sound before the choir note: peak %d", p)
	}
}

// TestPluckPitch: the built-in guitar and bass ring at the note's pitch, die away and stop when let go.
func TestPluckPitch(t *testing.T) {
	for _, c := range []struct{ pitch, prog int }{{57, 25}, {76, 27}, {52, 30}, {28, 33}, {40, 34}} {
		out := make([]float32, SampleRate*2)
		pluck(out, c.pitch, SampleRate, 1, plucks[c.prog-24], newNoise())
		want := SampleRate / pitchHz(c.pitch)
		// The lag with the strongest self-match between half and one and a half periods.
		seg := out[SampleRate/10 : SampleRate/10+4096]
		best, bestLag := -1.0, 0
		for lag := int(want / 2); lag <= int(want*1.5) && lag < len(seg); lag++ {
			sum := 0.0
			for i := 0; i+lag < len(seg); i++ {
				sum += float64(seg[i] * seg[i+lag])
			}
			sum /= float64(len(seg) - lag)
			if sum > best {
				best, bestLag = sum, lag
			}
		}
		if d := float64(bestLag)/want - 1; d > 0.02 || d < -0.02 {
			t.Errorf("program %d pitch %d: period %d samples, want %.1f", c.prog, c.pitch, bestLag, want)
		}
		if rms(out[SampleRate*9/10:SampleRate]) >= rms(out[SampleRate/20:SampleRate/10]) {
			t.Errorf("program %d: no fade while held", c.prog)
		}
		if r := rms(out[SampleRate*13/10 : SampleRate*14/10]); r > 0.001 {
			t.Errorf("program %d: still %.4f after letting go", c.prog, r)
		}
	}
	if guessProgram(&Part{Name: "Electric Bass", Program: -1}) != 33 || guessProgram(&Part{Name: "Guitar", Program: -1}) != 25 ||
		guessProgram(&Part{Name: "Bass Drum", Program: -1}) != -1 || guessProgram(&Part{Name: "Flute", Program: -1}) != -1 {
		t.Error("guessProgram")
	}
}

func rms(a []float32) float64 {
	s := 0.0
	for _, v := range a {
		s += float64(v * v)
	}
	return math.Sqrt(s / float64(max(1, len(a))))
}

// The choir's note is always its loudest harmonic, so it never sounds higher or harsher than the note.
func TestChoirSoft(t *testing.T) {
	for p := 36; p <= 84; p++ {
		w := choirWeights(pitchHz(p))
		for k := 1; k < len(w); k++ {
			if w[k] > 0.5*w[0] {
				t.Errorf("pitch %d: harmonic %d is %.2f of the note", p, k+1, w[k]/w[0])
			}
		}
	}
}
