package project

import "testing"

// TestPadSamples puts two pads in front: the later pad's length moves the first pad's clicks on.
func TestPadSamples(t *testing.T) {
	in := []int16{7, 7}
	if got := PadSamples(in, nil, 1000); &got[0] != &in[0] {
		t.Error("no pads should give the samples back")
	}
	pads := []Pad{
		{Seconds: 1, Clicks: []Click{{At: 0, Accent: true}}},
		{Seconds: 0.5, Clicks: []Click{{At: 0, Accent: true}}},
	}
	out := PadSamples(in, pads, 8000)
	if len(out) != (12000+1)*2 {
		t.Fatalf("len %d", len(out))
	}
	if out[24000] != 7 {
		t.Error("the samples are not after the pads")
	}
	if out[1*2] == 0 && out[2*2] == 0 {
		t.Error("the second pad's click is missing at the start")
	}
	if out[4001*2] == 0 && out[4002*2] == 0 {
		t.Error("the first pad's click is not after the second pad")
	}
	if ClickStem([]string{"guitar.ogg", "Song.opus"}) != 1 || ClickStem([]string{"guitar.ogg"}) != 0 || ClickStem(nil) != -1 {
		t.Error("ClickStem")
	}
}
