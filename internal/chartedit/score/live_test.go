package score

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// TestImportLive downloads the instrument sounds (once) and imports the sample score into a
// temporary project folder. Run with SCORE_LIVE=1.
func TestImportLive(t *testing.T) {
	if os.Getenv("SCORE_LIVE") == "" {
		t.Skip("set SCORE_LIVE=1")
	}
	start := time.Now()
	sf, err := LoadSoundFont(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sounds loaded in %v", time.Since(start))
	dir := t.TempDir()
	keep := project.Root
	project.Root = dir
	defer func() { project.Root = keep }()
	in := filepath.Join(dir, "Little Song.musicxml")
	os.WriteFile(in, []byte(sampleXML), 0o644)
	start = time.Now()
	file, summary, err := Import(in, sf, func(s string) { t.Log(s) })
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("imported in %v: %s", time.Since(start), summary)
	pkg, err := sng.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range pkg.ReadAll() {
		t.Logf("%s %d bytes", f.Name, len(f.Data))
	}
}
