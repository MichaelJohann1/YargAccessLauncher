package project

import (
	"encoding/binary"
	"errors"
	"path/filepath"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/library"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// TestCountInEdits keeps the project's audio as it was and puts the count-in, and a deleted stem,
// only into the copy for YARG; taking the count-in off gives the chart back.
func TestCountInEdits(t *testing.T) {
	keep, keepState := Root, StateDir
	defer func() { Root, StateDir = keep, keepState }()
	Root, StateDir = t.TempDir(), filepath.Join(t.TempDir(), "state")
	file := filepath.Join(Root, "A - Song.sng")
	s := song.New() // 120 BPM, 4/4, 480 ticks a beat: a bar is 2 seconds
	s.Tempos = append(s.Tempos, song.Tempo{Tick: 1920, US: 400000})
	s.Events = []song.Event{{Tick: 960, Status: 0xFF, Meta: 0x01, Data: []byte("[section intro]")}}
	s.Ini.Set("preview_start_time", "5000")
	s.Ini.Set("name", "Song")
	audio := []sng.Packed{{Name: "song.ogg", Data: []byte("x")}, {Name: "guitar.ogg", Data: []byte("y")},
		{Name: "drums.ogg", Data: []byte("z")}, {Name: "album.png", Data: []byte("art")}}
	if err := write(file, s, audio); err != nil {
		t.Fatal(err)
	}
	shifted, ticks, pad, err := CountIn(s, 1, 0)
	if err != nil || ticks != 1920 || pad.Seconds != 2 || pad.Ticks != 1920 || len(pad.Clicks) != 4 {
		t.Fatalf("count-in %d %+v %v", ticks, pad, err)
	}
	if len(shifted.Tempos) != 2 || shifted.Tempos[1] != (song.Tempo{Tick: 3840, US: 400000}) || shifted.Events[0].Tick != 2880 {
		t.Errorf("shifted %v %v", shifted.Tempos, shifted.Events)
	}
	if shifted.Ini.Get("preview_start_time") != "7000" {
		t.Errorf("preview %q", shifted.Ini.Get("preview_start_time"))
	}
	if err := SaveEdits(file, shifted, Edits{CountIn: []Pad{pad}, Removed: []string{"drums.ogg"}}, nil); err != nil {
		t.Fatal(err)
	}
	pkg, _ := sng.Open(file)
	for _, n := range []string{"song.ogg", "guitar.ogg", "drums.ogg", "album.png", library.EditsFile} {
		if _, err := pkg.Read(n); err != nil {
			t.Errorf("the project lost %s", n)
		}
	}
	if b, _ := pkg.Read("song.ogg"); string(b) != "x" {
		t.Error("the project's audio changed")
	}

	const rate = 8000
	decode := func(name string, b []byte) ([]int16, error) { return make([]int16, 2*rate), nil } // one silent second
	songs := t.TempDir()
	target, _, err := Publish(file, songs, false, decode, rate)
	if err != nil {
		t.Fatal(err)
	}
	cp, err := sng.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"song.ogg", "guitar.ogg", "drums.ogg", "drums.wav", library.EditsFile} {
		if _, err := cp.Read(n); err == nil {
			t.Errorf("the copy has %s", n)
		}
	}
	if _, err := cp.Read("album.png"); err != nil {
		t.Error("the copy lost the art")
	}
	for _, n := range []string{"song.wav", "guitar.wav"} {
		b, err := cp.Read(n)
		if err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		if frames := (len(b) - 44) / 4; frames != 3*rate {
			t.Errorf("%s has %d frames", n, frames)
		}
		peak := func(from, to int) (p int) {
			for i := from; i < to; i++ {
				v := int(int16(binary.LittleEndian.Uint16(b[44+i*4:])))
				p = max(p, v, -v)
			}
			return
		}
		// Clicks on beats 0, 0.5, 1 and 1.5 s in the song stem only, silence from 2 s.
		if c := peak(0, 160); (c > 0) != (n == "song.wav") {
			t.Errorf("%s first beat peak %d", n, c)
		}
		if c := peak(4000, 4160); (c > 0) != (n == "song.wav") {
			t.Errorf("%s second beat peak %d", n, c)
		}
		if c := peak(16000, 24000); c != 0 {
			t.Errorf("%s song part not silent: %d", n, c)
		}
	}

	back, err := RemoveCountIn(shifted, pad.Ticks, pad.Seconds)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Tempos) != 2 || back.Tempos[0] != (song.Tempo{Tick: 0, US: 500000}) || back.Tempos[1] != (song.Tempo{Tick: 1920, US: 400000}) || back.Events[0].Tick != 960 {
		t.Errorf("back %v %v", back.Tempos, back.Events)
	}
	if back.Ini.Get("preview_start_time") != "5000" {
		t.Errorf("preview back %q", back.Ini.Get("preview_start_time"))
	}
	g := &song.FiveTrack{}
	for d := range g.Diffs {
		g.Diffs[d] = &song.FiveDiff{Force: map[int]song.Force{}}
	}
	g.Diffs[song.Expert].Gems = []song.Gem{{Tick: 480, Len: 60, Lane: 1}}
	shifted.Five["guitar"] = g
	var nb *song.NotesBefore
	if _, err := RemoveCountIn(shifted, pad.Ticks, pad.Seconds); !errors.As(err, &nb) || nb.Tick != 480 {
		t.Errorf("a note in the count-in: %v", err)
	}
}
