package sound_test

import (
	"testing"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/bass"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
)

// TestLevelsLive: a playing mix hears a volume change on its next buffer, with no restart.
func TestLevelsLive(t *testing.T) {
	stem := &bass.PCM{Samples: make([]int16, 2*bass.Rate)}
	for i := range stem.Samples {
		stem.Samples[i] = 16384 // half scale
	}
	lv := sound.NewLevels(2)
	m := &sound.Mix{Stems: []*bass.PCM{stem, stem}, Levels: lv, Song: true}
	src := m.Source(0, 1)
	buf := make([]float32, 200)
	src(buf)
	if buf[0] < 0.79 || buf[0] > 0.81 { // two stems at 0.5, song 0.8
		t.Fatalf("full: %v", buf[0])
	}
	lv.Set(1, 0.8, []float64{1, 0}) // mute the second stem while playing
	src(buf)
	if buf[0] < 0.79 || buf[len(buf)-2] > 0.41 { // it fades out over one buffer, so it doesn't click
		t.Errorf("fade: %v to %v", buf[0], buf[len(buf)-2])
	}
	src(buf)
	if buf[0] < 0.39 || buf[0] > 0.41 {
		t.Errorf("after mute: %v", buf[0])
	}
}
