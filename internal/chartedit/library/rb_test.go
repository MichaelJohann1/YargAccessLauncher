package library

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/rbcon"
)

// testMidi is a small MIDI: a tempo track and PART GUITAR with one green note.
func testMidi() []byte {
	track := func(b []byte) []byte {
		h := []byte("MTrk\x00\x00\x00\x00")
		binary.BigEndian.PutUint32(h[4:], uint32(len(b)))
		return append(h, b...)
	}
	out := []byte("MThd\x00\x00\x00\x06\x00\x01\x00\x02\x01\xe0")
	out = append(out, track([]byte("\x00\xff\x51\x03\x07\xa1\x20\x00\xff\x2f\x00"))...)
	out = append(out, track([]byte("\x00\xff\x03\x0bPART GUITAR\x00\x90\x60\x64\x83\x60\x80\x60\x00\x00\xff\x2f\x00"))...)
	return out
}

func mogg(version uint32) []byte {
	m := make([]byte, 12)
	binary.LittleEndian.PutUint32(m, version)
	binary.LittleEndian.PutUint32(m[4:], 8)
	copy(m[8:], "OggS")
	return m
}

const dta = `(packed
  (name "Packed Song") (artist "Band A") (author "Charter A")
  (song (name "songs/packed/packed") (tracks ((guitar (0 1)))) (pans (-1 1)) (vols (0 0)) (cores (1 1)))
  (rank (guitar 200) (band 200)))
(locked
  (name "Locked Song") (artist "Band B")
  (song (name "songs/locked/locked") (tracks ((guitar (0 1)))) (pans (-1 1)) (vols (0 0)) (cores (1 1)))
  (rank (guitar 200)))
`

func TestRockBandSongs(t *testing.T) {
	root := t.TempDir()
	con := rbcon.WriteCON([]rbcon.File{
		{Name: "songs/songs.dta", Data: []byte(dta)},
		{Name: "songs/packed/packed.mid", Data: testMidi()},
		{Name: "songs/packed/packed.mogg", Data: mogg(10)},
		{Name: "songs/locked/locked.mid", Data: testMidi()},
		{Name: "songs/locked/locked.mogg", Data: mogg(13)},
	})
	os.WriteFile(filepath.Join(root, "pack_rb3con"), con, 0o644)
	// An extracted song, and an updates folder that is left out.
	ex := filepath.Join(root, "extracted", "songs")
	os.MkdirAll(filepath.Join(ex, "loose"), 0o755)
	os.WriteFile(filepath.Join(ex, "songs.dta"), []byte(`(loose (name "Loose Song") (artist "Band C")
  (song (name "songs/loose/loose") (tracks ((drum (0 1)))) (pans (-1 1)) (vols (0 0)) (cores (-1 -1))))
;Song authored by Comment Charter
`), 0o644)
	os.WriteFile(filepath.Join(ex, "loose", "loose.mid"), testMidi(), 0o644)
	os.MkdirAll(filepath.Join(root, "songs_updates"), 0o755)
	os.WriteFile(filepath.Join(root, "songs_updates", "songs.dta"), []byte(dta), 0o644)

	entries := Scan([]string{root})
	if len(entries) != 3 {
		t.Fatalf("%d entries: %+v", len(entries), entries)
	}
	byName := map[string]Entry{}
	for _, e := range entries {
		byName[e.Name] = e
	}
	p, ok := byName["Packed Song"]
	if !ok || p.RB == nil || p.RB.CON == "" || p.Charter != "Charter A" || p.PartsText() != "guitar" {
		t.Fatalf("packed entry %+v", p)
	}
	if p.Folder() != root {
		t.Errorf("packed folder %q", p.Folder())
	}
	l, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(l.Mogg.Ogg) != "OggS" || l.Mogg.Encrypted || l.Mogg.NoAudio() != "" {
		t.Errorf("packed audio %+v", l.Mogg)
	}
	if l.Song.Ini.Get("diff_guitar") != "2" || l.Song.Ini.Get("diff_band") != "1" || l.Song.Ini.Get("charter") != "Charter A" {
		t.Errorf("packed ini %v", l.Song.Ini.Map())
	}
	if len(l.Mogg.Stems) != 1 || l.Mogg.Stems[0].Name != "guitar" {
		t.Errorf("packed stems %+v", l.Mogg.Stems)
	}
	if got := string(l.Song.MIDI()[:4]); got != "MThd" {
		t.Errorf("MIDI %q", got)
	}

	lk, err := Open(byName["Locked Song"])
	if err != nil {
		t.Fatal(err)
	}
	if lk.Mogg.Ogg != nil || !lk.Mogg.Encrypted || lk.Mogg.NoAudio() == "" {
		t.Errorf("locked audio %+v", lk.Mogg)
	}

	lo := byName["Loose Song"]
	if lo.RB == nil || lo.RB.CON != "" || lo.Charter != "Comment Charter" || lo.Path != filepath.Join(ex, "loose") {
		t.Fatalf("loose entry %+v", lo)
	}
	ll, err := Open(lo)
	if err != nil {
		t.Fatal(err)
	}
	if ll.Mogg.Ogg != nil || ll.Mogg.Encrypted || ll.Mogg.NoAudio() == "" {
		t.Errorf("loose has no mogg: %+v", ll.Mogg)
	}
}
