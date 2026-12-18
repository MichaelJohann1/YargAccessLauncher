package bass

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func gameDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "AppData", "Local", "YARC", "YARG Installs", "yarg-access-stable", "installation")
}

// TestLiveStreamPosition plays silence (volume 0) at half speed and checks Position follows the song
// time, not the time heard.
func TestLiveStreamPosition(t *testing.T) {
	if os.Getenv("YARGACCESS_LIVE") == "" {
		t.Skip("set YARGACCESS_LIVE=1")
	}
	frame := 0
	src := func(out []float32) int {
		for i := range out {
			out[i] = 0
		}
		frame += len(out) / 2
		return len(out) / 2
	}
	for _, speed := range []float64{1, 0.5} {
		frame = 0
		s, err := PlayStream(gameDir(), src, 10, speed, 0)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(1500 * time.Millisecond)
		pos := s.Position()
		StopStream()
		want := 10 + 1.5*speed
		t.Logf("speed %.1f: position %.3f, want about %.3f, source rendered %.3f s", speed, pos, want, float64(frame)/Rate)
		if pos < want-0.25 || pos > want+0.25 {
			t.Errorf("speed %.1f: position %.3f, want about %.3f", speed, pos, want)
		}
	}
}
