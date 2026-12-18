package cuesynth

import (
	"math"
	"testing"
)

func peak(s *Sound) float64 {
	p := 0.0
	for _, v := range s.Samples {
		p = math.Max(p, math.Abs(v))
	}
	return p
}

func TestMetronome(t *testing.T) {
	m := NewMetronome()
	if len(m.Beat.Samples) == 0 || len(m.Measure.Samples) == 0 {
		t.Fatal("empty woodblock")
	}
	if peak(m.Measure) <= peak(m.Beat) {
		t.Errorf("the bar's first beat should be louder: %.2f vs %.2f", peak(m.Measure), peak(m.Beat))
	}
	if d := float64(len(m.Beat.Samples)) / RATE; d > 0.1 {
		t.Errorf("woodblock lasts %.3f s", d)
	}
}
