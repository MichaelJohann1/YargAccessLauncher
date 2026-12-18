package project

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPublish(t *testing.T) {
	keep := StateDir
	defer func() { StateDir = keep }()
	base := t.TempDir()
	StateDir = filepath.Join(base, "state")
	songs := filepath.Join(base, "Chorus")
	a := filepath.Join(base, "A - Song.sng")
	os.WriteFile(a, []byte("one"), 0o644)

	target, isNew, err := Publish(a, songs, false, nil, 0)
	if err != nil || !isNew || target != filepath.Join(songs, "A - Song.sng") {
		t.Fatalf("first copy: %q %v %v", target, isNew, err)
	}
	// Saving again replaces the copy without a second one.
	os.WriteFile(a, []byte("two"), 0o644)
	if _, isNew, err = Publish(a, songs, false, nil, 0); err != nil || isNew {
		t.Fatalf("second copy: %v %v", isNew, err)
	}
	if b, _ := os.ReadFile(target); string(b) != "two" {
		t.Errorf("copy holds %q", b)
	}
	// A chart already there under that name is not replaced without asking.
	other := filepath.Join(base, "x", "B - Song.sng")
	os.MkdirAll(filepath.Dir(other), 0o755)
	os.WriteFile(other, []byte("mine"), 0o644)
	os.WriteFile(filepath.Join(songs, "B - Song.sng"), []byte("theirs"), 0o644)
	if _, _, err = Publish(other, songs, false, nil, 0); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("name taken: %v", err)
	}
	// Unless the user says to replace it; then it is this project's copy and later saves need no asking.
	if _, isNew, err = Publish(other, songs, true, nil, 0); err != nil || isNew {
		t.Fatalf("replace: %v %v", isNew, err)
	}
	if b, _ := os.ReadFile(filepath.Join(songs, "B - Song.sng")); string(b) != "mine" {
		t.Errorf("replaced copy holds %q", b)
	}
	if _, _, err = Publish(other, songs, false, nil, 0); err != nil {
		t.Fatalf("save after replace: %v", err)
	}
	// A renamed project's next copy replaces its old one.
	renamed := filepath.Join(base, "A - New.sng")
	os.Rename(a, renamed)
	movePublished(a, renamed)
	if _, _, err = Publish(renamed, songs, false, nil, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("old copy still there")
	}
	entries, _ := os.ReadDir(songs)
	if len(entries) != 2 {
		t.Errorf("songs folder has %d files", len(entries))
	}
}
