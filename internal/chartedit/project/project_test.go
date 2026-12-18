package project

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/library"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// TestImportLocalSng imports a real .sng from this PC's songs: every audio and art file comes
// through unchanged, and the notes read the same.
func TestImportLocalSng(t *testing.T) {
	home, _ := os.UserHomeDir()
	files, _ := filepath.Glob(filepath.Join(home, "AppData", "Local", "YARC", "Songs", "*", "*.sng"))
	if len(files) == 0 {
		files, _ = filepath.Glob(filepath.Join(home, "AppData", "Local", "YARC", "Songs", "*.sng"))
	}
	if len(files) == 0 {
		t.Skip("no local .sng")
	}
	Root = filepath.Join(t.TempDir(), "Chart Projects")
	StateDir = filepath.Join(t.TempDir(), "state")
	orig, _ := sng.Open(files[0])
	imp, err := Import(library.Entry{Path: files[0], Sng: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := sng.Open(imp)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range orig.Names {
		if chartFiles[n] {
			continue
		}
		a, _ := orig.Read(n)
		b, err := got.Read(n)
		if err != nil || string(a) != string(b) {
			t.Errorf("%s differs after import", n)
		}
	}
	for k, v := range orig.Metadata {
		if got.Metadata[k] != v {
			t.Errorf("metadata %s: %q, want %q", k, got.Metadata[k], v)
		}
	}
	t.Logf("%s: %v", filepath.Base(files[0]), got.Names)
}

func TestProjects(t *testing.T) {
	Root = filepath.Join(t.TempDir(), "Chart Projects")
	StateDir = filepath.Join(t.TempDir(), "state")
	audio := filepath.Join(t.TempDir(), "My Song.ogg")
	os.WriteFile(audio, []byte("OggS song"), 0o644)
	stem := filepath.Join(filepath.Dir(audio), "Guitar.ogg")
	os.WriteFile(stem, []byte("OggS guitar"), 0o644)
	file, err := Create(NewOptions{Audio: audio, Stems: []string{stem}, Name: "Song: One", Artist: "Band", Charter: "Me", BPM: 150, Num: 3, Den: 4})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(file) != "Band - Song One.sng" {
		t.Errorf("file %q", filepath.Base(file))
	}
	if ents, _ := os.ReadDir(Root); len(ents) != 1 {
		t.Errorf("Chart Projects holds %d entries, want only the .sng", len(ents))
	}
	pkg, err := sng.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := pkg.Read("guitar.ogg"); string(b) != "OggS guitar" {
		t.Errorf("stem %q", b)
	}
	if b, _ := pkg.Read("song.ogg"); string(b) != "OggS song" {
		t.Errorf("song audio %q", b)
	}
	if pkg.Metadata["charter"] != "Me" || pkg.Metadata["name"] != "Song: One" {
		t.Errorf("metadata %v", pkg.Metadata)
	}
	// The editor opens it as YARG would.
	l, err := library.Open(library.Entry{Path: file, Sng: true})
	if err != nil || l.Song.Tempos[0].US != 400000 || l.Song.Sigs[0].Num != 3 || len(l.Audio) != 2 {
		t.Fatalf("open: %v", err)
	}
	s := l.Song
	s.Five["bass"] = &song.FiveTrack{Diffs: [4]*song.FiveDiff{song.Expert: {Gems: []song.Gem{{Tick: 0, Len: 60, Lane: 1}}, Force: map[int]song.Force{}}}}
	UpdateIni(s, 12.5)
	if s.Ini.Get("diff_bass") != "0" || s.Ini.Get("song_length") != "12500" || s.Ini.Has("diff_guitar") {
		t.Errorf("ini: %s", s.Ini.Bytes())
	}
	if err := Save(file, s); err != nil {
		t.Fatal(err)
	}
	if pkg, _ = sng.Open(file); pkg.Metadata["diff_bass"] != "0" || len(pkg.Names) != 3 {
		t.Errorf("saved: %v %v", pkg.Metadata, pkg.Names)
	}
	if b, _ := pkg.Read("guitar.ogg"); string(b) != "OggS guitar" {
		t.Errorf("stem after saving %q", b)
	}
	bass := filepath.Join(filepath.Dir(audio), "Bass.ogg")
	os.WriteFile(bass, []byte("OggS bass"), 0o644)
	if names, err := AddFiles(file, []string{bass, stem}); err != nil || len(names) != 2 {
		t.Fatalf("add: %v %v", names, err)
	}
	if pkg, _ = sng.Open(file); len(pkg.Names) != 4 || pkg.Metadata["diff_bass"] != "0" {
		t.Errorf("after adding: %v %v", pkg.Names, pkg.Metadata)
	}
	list := List()
	if len(list) != 1 || list[0].Name != "Song: One" || len(list[0].Parts) != 1 || list[0].Parts[0] != "bass" {
		t.Fatalf("list: %+v", list)
	}
	WriteState(file, State{Cursor: 960, Part: "bass"})
	copyFile, err := Duplicate(file)
	if err != nil || filepath.Base(copyFile) != "Band - Song One copy.sng" || ReadState(copyFile).Cursor != 960 {
		t.Fatalf("duplicate: %v %s", err, copyFile)
	}
	renamed, err := Rename(copyFile, "Other")
	if err != nil || filepath.Base(renamed) != "Band - Other.sng" || ReadState(renamed).Part != "bass" {
		t.Fatalf("rename: %v %s", err, renamed)
	}
	if m, _ := sng.ReadMetadata(renamed); m["name"] != "Other" {
		t.Errorf("renamed metadata %v", m)
	}
	if again, _ := Create(NewOptions{Audio: audio, Name: "Song: One", Artist: "Band"}); filepath.Base(again) != "Band - Song One (2).sng" {
		t.Errorf("second file %q", filepath.Base(again))
	}
	if len(List()) != 3 {
		t.Errorf("%d projects", len(List()))
	}
	// Edit as project from a song folder: its audio, stems and art come along; song.ini becomes
	// the metadata.
	src := t.TempDir()
	s2 := song.New()
	s2.Ini.Set("name", "Folder Song")
	s2.Ini.Set("artist", "X")
	s2.SaveFolder(src)
	os.WriteFile(filepath.Join(src, "Drums.ogg"), []byte("OggS drums"), 0o644)
	os.WriteFile(filepath.Join(src, "album.png"), []byte("PNG"), 0o644)
	imp, err := Import(library.Entry{Path: src, Name: "Folder Song"})
	if err != nil {
		t.Fatal(err)
	}
	if pkg, _ = sng.Open(imp); pkg.Metadata["name"] != "Folder Song" || len(pkg.Names) != 3 {
		t.Errorf("import: %v %v", pkg.Metadata, pkg.Names)
	}
	if _, ok := pkg.Files["song.ini"]; ok {
		t.Error("song.ini packed as a file")
	}
}
