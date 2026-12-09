package chartfile

import (
	"math"
	"testing"
)

// scaleNotes fills from..to seconds with one-second notes walking up a major scale on tonic.
func scaleNotes(from, to float64, tonic int) []pitch {
	steps := []int{0, 2, 4, 5, 7, 9, 11, 0, 4, 7}
	var out []pitch
	for t, i := from, 0; t < to; t, i = t+1, i+1 {
		out = append(out, pitch{t, 0.9, (tonic + steps[i%len(steps)]) % 12})
	}
	return out
}

func barMap(seconds int) *TempoMap {
	// 120 BPM at 480 ticks a beat: a 4/4 bar is 1920 ticks and two seconds.
	m := &TempoMap{Resolution: 480}
	m.Finish()
	for t := 0; t <= seconds/2; t++ {
		m.Bars = append(m.Bars, t*1920)
	}
	return m
}

func TestKeySegmentsOneKey(t *testing.T) {
	notes := scaleNotes(0, 120, 0)
	got := keySegments(notes, barMap(120), &Key{0, false})
	if len(got) != 1 || got[0].Tonic != 0 || got[0].Minor {
		t.Fatalf("one key expected, got %+v", got)
	}
}

func TestKeySegmentsChange(t *testing.T) {
	// C major for a minute, then up a whole tone to D major.
	notes := append(scaleNotes(0, 60, 0), scaleNotes(60, 120, 2)...)
	m := barMap(120)
	if math.Abs(m.Time(1920)-2) > 1e-6 {
		t.Skipf("the test tempo map is not 120 BPM (bar = %v s)", m.Time(1920))
	}
	got := keySegments(notes, m, &Key{0, false})
	if len(got) != 2 {
		t.Fatalf("two keys expected, got %+v", got)
	}
	if got[0].Tonic != 0 || got[0].Minor || got[1].Tonic != 2 || got[1].Minor {
		t.Fatalf("C major then D major expected, got %+v", got)
	}
	if math.Abs(got[1].Start-60) > 4 {
		t.Fatalf("the change should be near 60 s, got %v", got[1].Start)
	}
}

func TestKeySegmentsNoKey(t *testing.T) {
	if got := keySegments(scaleNotes(0, 120, 0), barMap(120), nil); got != nil {
		t.Fatalf("nil expected without a key, got %+v", got)
	}
}
