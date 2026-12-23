package bass

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLiveDecodeMogg splits YARG's calibration music (a stereo Ogg Vorbis) into a left-channel stem
// and a right-channel stem, and checks they are as long as the whole song decoded.
func TestLiveDecodeMogg(t *testing.T) {
	if os.Getenv("YARGACCESS_LIVE") == "" {
		t.Skip("set YARGACCESS_LIVE=1")
	}
	ogg, err := os.ReadFile(filepath.Join(gameDir(), "YARG_Data", "StreamingAssets", "calibration_music.ogg"))
	if err != nil {
		t.Skip(err)
	}
	whole, err := DecodeSong(gameDir(), [][]byte{ogg})
	if err != nil {
		t.Fatal(err)
	}
	stems, err := DecodeMogg(gameDir(), ogg, []StemMix{
		{Channels: []int{0}, Left: []float64{1}, Right: []float64{0}},
		{Channels: []int{1}, Left: []float64{0}, Right: []float64{1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("whole %d frames, stems %d and %d", whole.Frames(), stems[0].Frames(), stems[1].Frames())
	for _, s := range stems {
		if d := s.Frames() - whole.Frames(); d < -2 || d > 2 {
			t.Errorf("stem %d frames, song %d", s.Frames(), whole.Frames())
		}
	}
	var leftInRight, loud int
	for i := 0; i < len(stems[0].Samples); i += 2 {
		if stems[0].Samples[i+1] != 0 {
			leftInRight++
		}
		if stems[0].Samples[i] > 1000 || stems[0].Samples[i] < -1000 {
			loud++
		}
	}
	if leftInRight > 0 || loud == 0 {
		t.Errorf("left stem: %d samples on the right, %d loud on the left", leftInRight, loud)
	}
}
