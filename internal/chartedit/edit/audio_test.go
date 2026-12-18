package edit

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/library"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// audioEditor is the test chart with two stems of 2 seconds at 1000 frames a second.
func audioEditor(h *fakeHost) *Editor {
	e := New(testSong(), "Test", false, h, nil)
	e.SetAudio([]Track{
		{Name: "song.ogg", Samples: make([]int16, 4000)},
		{Name: "guitar.ogg", Samples: make([]int16, 4000)},
	}, project.Edits{}, 1000)
	return e
}

func firstGem(e *Editor) int { return e.Song.Five["guitar"].Diffs[song.Expert].Gems[0].Tick }

func TestCountInKeyUndo(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := audioEditor(h)
	id, length := e.AudioID(), e.AudioLength
	e.loopA, e.loopB = e.Song.Res*2, e.Song.Res*3
	h.choices = []int{0}
	e.Key('K', Ctrl)
	if !strings.HasPrefix(h.last(), "Added 1 bar of count-in, 2.0 seconds") {
		t.Fatalf("said %q", h.last())
	}
	bar := e.Song.Res * 4
	if firstGem(e) != bar {
		t.Errorf("first note at %d, want %d", firstGem(e), bar)
	}
	if e.AudioLength < length+1.9 {
		t.Errorf("length %.2f, was %.2f", e.AudioLength, length)
	}
	if p0, p1 := e.TrackPads(0), e.TrackPads(1); len(p0) != 1 || len(p0[0].Clicks) != 4 || len(p1) != 1 || len(p1[0].Clicks) != 0 {
		t.Errorf("pads %+v / %+v", p0, p1)
	}
	if e.loopA != e.Song.Res*2+bar || e.loopB != e.Song.Res*3+bar {
		t.Errorf("loop %d to %d did not move with the chart", e.loopA, e.loopB)
	}
	e.Key('Z', Ctrl)
	if firstGem(e) != 0 || e.AudioID() != id || len(e.audio.pads) != 0 || e.AudioLength != length || e.loopA != e.Song.Res*2 {
		t.Errorf("undo left note %d, id %d (want %d), length %.2f, loop %d", firstGem(e), e.AudioID(), id, e.AudioLength, e.loopA)
	}
	e.Key('Z', Ctrl|Shift)
	if firstGem(e) != bar || len(e.audio.pads) != 1 || e.loopA != e.Song.Res*2+bar {
		t.Error("redo did not bring the count-in back")
	}
}

func TestRemoveCountIn(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := audioEditor(h)
	bar := e.Song.Res * 4
	h.choices = []int{1}
	e.Key('K', Ctrl)
	e.loopA, e.loopB = bar*2, bar*3
	length := e.AudioLength
	h.choices = []int{2}
	e.Key('K', Ctrl)
	if !strings.HasPrefix(h.last(), "Removed the count-in, 4.0 seconds") || firstGem(e) != 0 || len(e.audio.pads) != 0 {
		t.Fatalf("said %q, first note %d", h.last(), firstGem(e))
	}
	if e.loopA != 0 || e.loopB != bar || e.AudioLength > length-3.9 {
		t.Errorf("loop %d to %d, length %.2f (was %.2f)", e.loopA, e.loopB, e.AudioLength, length)
	}
	e.Key('Z', Ctrl)
	if firstGem(e) != bar*2 || len(e.audio.pads) != 1 || e.loopA != bar*2 {
		t.Errorf("undo: first note %d, loop %d", firstGem(e), e.loopA)
	}
	// A note put in the count-in stops it being removed.
	g := e.Song.Five["guitar"].Diffs[song.Expert]
	g.Gems = append([]song.Gem{{Tick: bar}}, g.Gems...)
	h.choices = []int{2}
	e.Key('K', Ctrl)
	if !strings.HasPrefix(h.last(), "Notes are in the count-in, the first at measure 2") || len(e.audio.pads) != 1 {
		t.Errorf("notes in the count-in: %q", h.last())
	}
}

func TestCountInDetails(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := audioEditor(h)
	h.fill = func(f []Field) {
		for i := range f {
			if strings.HasPrefix(f[i].Label, "Add a count-in") {
				f[i].Value = "2"
			}
		}
	}
	e.Key(KeyReturn, Alt)
	if firstGem(e) != e.Song.Res*8 {
		t.Fatalf("first note at %d after a 2 bar count-in; said %q", firstGem(e), h.said)
	}
	h.fill = func(f []Field) {
		for i := range f {
			if strings.HasPrefix(f[i].Label, "Count-in") {
				f[i].Value = "0"
			}
		}
	}
	e.Key(KeyReturn, Alt)
	if !strings.HasPrefix(h.last(), "Removed the count-in") || firstGem(e) != 0 {
		t.Errorf("0 bars: %q", h.last())
	}
}

func TestDeleteStem(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := audioEditor(h)
	e.Key(KeyDelete, Ctrl|Shift)
	if !strings.HasPrefix(h.last(), "Mix is the whole song") {
		t.Errorf("on Mix: %q", h.last())
	}
	e.track = 2
	e.Key(KeyDelete, Ctrl|Shift)
	if !strings.HasPrefix(h.last(), "Deleted ") || len(e.Stems) != 1 || e.Stems[0] != "song.ogg" || e.track != 0 {
		t.Errorf("delete: %q, stems %v, track %d", h.last(), e.Stems, e.track)
	}
	e.Key(KeyDelete, Ctrl|Shift)
	if h.last() != "The song's only audio can't be deleted" {
		t.Errorf("last stem: %q", h.last())
	}
	e.Key('Z', Ctrl)
	if len(e.Stems) != 2 || len(e.AudioTracks()) != 2 {
		t.Errorf("undo: stems %v", e.Stems)
	}
}

func TestApplyImportKeepsParts(t *testing.T) {
	h := &fakeHost{choice: -1}
	e := audioEditor(h)
	in := song.New()
	in.Res = e.Song.Res
	in.Ini.Set("name", "Score")
	in.Vocals["vocals"] = &song.VocalTrack{}
	e.applyImport(ScoreImport{Song: in, Summary: "Imported"})
	if e.Song.Five["guitar"] == nil || e.Song.Drums == nil {
		t.Error("the chart's own parts were dropped")
	}
	if len(e.AudioTracks()) != 2 || !strings.Contains(strings.Join(h.said, "|"), "The audio stayed") {
		t.Errorf("audio %d tracks; said %q", len(e.AudioTracks()), h.said)
	}
	e.Key('Z', Ctrl)
	if e.Song.Vocals["vocals"] != nil {
		t.Error("undo kept the imported vocals")
	}
}

func TestSaveStems(t *testing.T) {
	oldRoot, oldState := project.Root, project.StateDir
	project.Root = filepath.Join(t.TempDir(), "Chart Projects")
	project.StateDir = filepath.Join(t.TempDir(), "state")
	defer func() { project.Root, project.StateDir = oldRoot, oldState }()
	file, err := project.CreateFrom(testSong(), []sng.Packed{
		{Name: "song.ogg", Data: []byte("OggS song")}, {Name: "guitar.ogg", Data: []byte("OggS guitar")},
		{Name: "album.png", Data: []byte("png")},
	}, 2, "guitar")
	if err != nil {
		t.Fatal(err)
	}
	h := &fakeHost{choice: -1}
	e := audioEditor(h)
	e.File = file
	names := func() []string {
		pkg, err := sng.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		n := append([]string(nil), pkg.Names...)
		sort.Strings(n)
		return n
	}
	edits := func() project.Edits {
		pkg, _ := sng.Open(file)
		b, _ := pkg.Read(library.EditsFile)
		return library.ParseEdits(b)
	}
	if err := e.saveSong(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(), " "); got != "album.png guitar.ogg notes.mid song.ogg" {
		t.Errorf("unchanged save: %s", got)
	}
	e.track = 2
	e.Key(KeyDelete, Ctrl|Shift)
	e.addCountIn(1)
	if err := e.saveSong(); err != nil {
		t.Fatal(err)
	}
	// The audio files stay as they were; the edits are written beside them.
	if got := strings.Join(names(), " "); got != "album.png audio-edits.json guitar.ogg notes.mid song.ogg" {
		t.Errorf("after delete and count-in: %s", got)
	}
	if ed := edits(); len(ed.CountIn) != 1 || strings.Join(ed.Removed, " ") != "guitar.ogg" {
		t.Errorf("edits %+v", ed)
	}
	pkg, _ := sng.Open(file)
	if b, _ := pkg.Read("song.ogg"); string(b) != "OggS song" {
		t.Errorf("song.ogg changed: %q", b)
	}
	e.Key('Z', Ctrl)
	e.Key('Z', Ctrl)
	if err := e.saveSong(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(), " "); got != "album.png guitar.ogg notes.mid song.ogg" {
		t.Errorf("after undoing both: %s", got)
	}
}
