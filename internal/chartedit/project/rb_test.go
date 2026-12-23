package project

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/library"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/rbcon"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// TestImportRockBand makes a project from a song in a CON: its notes.mid, a song.ini from songs.dta,
// a WAV for each stem the decoder gives, and its album art.
func TestImportRockBand(t *testing.T) {
	Root = filepath.Join(t.TempDir(), "Chart Projects")
	StateDir = filepath.Join(t.TempDir(), "state")
	track := func(b []byte) []byte {
		h := []byte("MTrk\x00\x00\x00\x00")
		binary.BigEndian.PutUint32(h[4:], uint32(len(b)))
		return append(h, b...)
	}
	mid := []byte("MThd\x00\x00\x00\x06\x00\x01\x00\x03\x01\xe0")
	mid = append(mid, track([]byte("\x00\xff\x51\x03\x07\xa1\x20\x00\xff\x2f\x00"))...)
	mid = append(mid, track([]byte("\x00\xff\x03\x0bPART GUITAR\x00\x90\x60\x64\x83\x60\x80\x60\x00\x00\xff\x2f\x00"))...)
	odd := track([]byte("\x00\xff\x03\x0aPART OTHER\x00\x90\x10\x64\x10\x80\x10\x00\x00\xff\x2f\x00"))
	mid = append(mid, odd...)
	mogg := make([]byte, 12)
	binary.LittleEndian.PutUint32(mogg, 10)
	binary.LittleEndian.PutUint32(mogg[4:], 8)
	copy(mogg[8:], "OggS")
	art := make([]byte, 40)
	art[1] = 4
	binary.LittleEndian.PutUint32(art[2:], 8)
	binary.LittleEndian.PutUint16(art[7:], 4)
	binary.LittleEndian.PutUint16(art[9:], 4)
	con := rbcon.WriteCON([]rbcon.File{
		{Name: "songs/songs.dta", Data: []byte(`(tune (name "Tune") (artist "Band") (author "Me") (year_released 2001)
  (song (name "songs/tune/tune") (tracks ((guitar (0 1)) (drum (2 3)))) (pans (-1 1 -1 1 0)) (vols (0 0 0 0 0)) (cores (1 1 -1 -1 -1)))
  (rank (guitar 300) (drum 300)) (preview 1000 31000))`)},
		{Name: "songs/tune/tune.mid", Data: mid},
		{Name: "songs/tune/tune.mogg", Data: mogg},
		{Name: "songs/tune/gen/tune_keep.png_xbox", Data: art},
	})
	path := filepath.Join(t.TempDir(), "tune")
	os.WriteFile(path, con, 0o644)
	entries := library.Scan([]string{filepath.Dir(path)})
	if len(entries) != 1 {
		t.Fatalf("%d entries", len(entries))
	}
	var asked []string
	decode := func(m *library.Mogg) ([][]int16, []string, error) {
		var out [][]int16
		var names []string
		for _, st := range m.Stems {
			asked = append(asked, st.Name)
			out = append(out, []int16{1, 2, 3, 4})
			names = append(names, st.Name+".wav")
		}
		return out, names, nil
	}
	file, note, err := ImportWith(entries[0], decode, 44100)
	if err != nil || note != "" {
		t.Fatal(err, note)
	}
	if filepath.Join(asked...) != filepath.Join("drums", "guitar", "song") {
		t.Errorf("stems %v", asked)
	}
	pkg, err := sng.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"notes.mid", "drums.wav", "guitar.wav", "song.wav", "album.png"} {
		if _, ok := pkg.Files[n]; !ok {
			t.Errorf("no %s in %v", n, pkg.Names)
		}
	}
	for k, v := range map[string]string{"name": "Tune", "artist": "Band", "charter": "Me", "year": "2001",
		"diff_guitar": "4", "diff_drums": "4", "preview_start_time": "1000"} {
		if pkg.Metadata[k] != v {
			t.Errorf("%s = %q, want %q", k, pkg.Metadata[k], v)
		}
	}
	got, _ := pkg.Read("notes.mid")
	if !contains(got, odd) {
		t.Error("the track the editor doesn't read changed")
	}

	// An encrypted mogg: the project has no audio and says why.
	binary.LittleEndian.PutUint32(mogg, 11)
	os.WriteFile(path, rbcon.WriteCON([]rbcon.File{
		{Name: "songs/songs.dta", Data: []byte(`(tune (name "Tune") (artist "Band") (song (name "songs/tune/tune") (tracks ((guitar (0 1)))) (pans (-1 1)) (vols (0 0)) (cores (1 1))))`)},
		{Name: "songs/tune/tune.mid", Data: mid},
		{Name: "songs/tune/tune.mogg", Data: mogg},
	}), 0o644)
	file, note, err = ImportWith(library.Scan([]string{filepath.Dir(path)})[0], decode, 44100)
	if err != nil || note == "" {
		t.Fatalf("encrypted: %v %q", err, note)
	}
	pkg, _ = sng.Open(file)
	for _, n := range pkg.Names {
		if filepath.Ext(n) == ".wav" {
			t.Errorf("encrypted song has %s", n)
		}
	}
}

func contains(b, sub []byte) bool {
	for i := 0; i+len(sub) <= len(b); i++ {
		if string(b[i:i+len(sub)]) == string(sub) {
			return true
		}
	}
	return false
}
