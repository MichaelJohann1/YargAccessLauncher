package sound_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/bass"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/edit"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/library"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

type nullHost struct{}

func (nullHost) Say(string)                                  {}
func (nullHost) Audition(float64, []*cuesynth.Play, float64) {}
func (nullHost) Play(edit.PlayRequest)                       {}
func (nullHost) Stop()                                       {}
func (nullHost) Playing() bool                               { return false }
func (nullHost) Position() float64                           { return 0 }
func (nullHost) Ask(string, string, string, func(string))    {}
func (nullHost) AskLong(string, string, func(string))        {}
func (nullHost) ShowText(string, string)                     {}
func (nullHost) EditFields(string, []edit.Field) bool        { return false }
func (nullHost) EditSettings(string, []edit.Setting) bool    { return false }
func (nullHost) AskSave() int                                { return edit.SaveNo }
func (nullHost) Saved(string)                                {}
func (nullHost) Close()                                      {}
func (nullHost) Choose(string, string, []string) int         { return -1 }
func (nullHost) Hit([]*cuesynth.Play)                        {}
func (nullHost) Controllers() []string                       { return nil }
func (nullHost) MixChanged()                                 {}

func rms(b []float32) float64 {
	s := 0.0
	for _, v := range b {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(b)))
}

// TestLiveMix opens the first local chart, decodes its audio and renders ten seconds of song and
// chart sounds into memory (nothing is played).
func TestLiveMix(t *testing.T) {
	if os.Getenv("YARGACCESS_LIVE") == "" {
		t.Skip("set YARGACCESS_LIVE=1")
	}
	home, _ := os.UserHomeDir()
	game := filepath.Join(home, "AppData", "Local", "YARC", "YARG Installs", "yarg-access-stable", "installation")
	entries := library.Scan([]string{filepath.Join(home, "AppData", "Local", "YARC", "Songs")})
	if len(entries) == 0 {
		t.Skip("no charts")
	}
	start := time.Now()
	l, err := library.Open(entries[0])
	if err != nil {
		t.Fatal(err)
	}
	pcm, err := bass.DecodeSong(game, l.Audio)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %d audio files, %.1f s decoded in %v", entries[0].Name, len(l.Audio), float64(pcm.Frames())/bass.Rate, time.Since(start))
	v := sound.NewVoice()
	e := edit.New(l.Song, entries[0].Name, true, nullHost{}, v)
	items := e.Items()
	if len(items) == 0 {
		t.Fatal("no notes")
	}
	from := items[0].Time
	var plays []*cuesynth.Play
	for _, it := range items {
		plays = append(plays, it.Plays...)
	}
	mix := &sound.Mix{PCM: pcm, Song: true, SongVol: 0.8, Track: cuesynth.NewCueTrack(plays, from+10)}
	src := mix.Source(from, from+10)
	out := make([]float32, 2*bass.Rate*10)
	n := src(out)
	if n < bass.Rate*9 {
		t.Fatalf("rendered %d frames", n)
	}
	cues := (&sound.Mix{Track: mix.Track}).Source(from, from+10)
	only := make([]float32, len(out))
	cues(only)
	t.Logf("mix level %.3f, cues alone %.3f, %d notes", rms(out), rms(only), len(items))
	if rms(only) < 0.001 || rms(out) <= rms(only) {
		t.Error("silent mix")
	}
}

// TestPlayCues schedules every local chart's parts as play mode does (nothing is played).
func TestPlayCues(t *testing.T) {
	home, _ := os.UserHomeDir()
	entries := library.Scan([]string{filepath.Join(home, "AppData", "Local", "YARC", "Songs")})
	if len(entries) == 0 {
		t.Skip("no charts")
	}
	v := sound.NewVoice()
	n := 0
	for _, en := range entries[:min(len(entries), 6)] {
		l, err := library.Open(en)
		if err != nil {
			continue
		}
		view, err := chartfile.ReadMidi(l.Song.MIDI(), l.Song.Ini.Map())
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range view.Parts() {
			plays := v.PlayCues(view, p.Name, p.Difficulties[len(p.Difficulties)-1], sound.PlayOptions{}).Plays
			if len(plays) == 0 {
				t.Errorf("%s %s: no cues", en.Name, p.Name)
			}
			// Listen and Repeat, as the mod: some notes kept, the rest heard as calls, with groups.
			for _, size := range []int{1, 2, 4} {
				lr := v.PlayCues(view, p.Name, p.Difficulties[len(p.Difficulties)-1], sound.PlayOptions{ListenRepeat: true, CallLength: size})
				if len(lr.Kept) == 0 || len(lr.Groups) == 0 || len(lr.Plays) == 0 {
					t.Errorf("%s %s: Listen and Repeat %d bars: %d kept, %d groups", en.Name, p.Name, size, len(lr.Kept), len(lr.Groups))
				}
			}
			n++
		}
	}
	t.Logf("%d parts scheduled", n)
}
