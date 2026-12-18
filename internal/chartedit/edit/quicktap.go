package edit

import (
	"math"
	"time"
)

// Backslash taps the tempo: no mode to open and nothing said. Taps more
// than 2 seconds apart start again. From the fourth tap the tempo where the cursor is (the tempo
// change at or before it) is set from the taps, as one undo step per run of taps.

const tapGap = 2 * time.Second

func (e *Editor) quickTap() {
	now := e.clock()
	if n := len(e.qtaps); n > 0 && now.Sub(e.qtaps[n-1]) > tapGap {
		e.qtaps, e.qtapSet = nil, false
	}
	e.qtaps = append(e.qtaps, now)
	n := len(e.qtaps)
	if n == 1 {
		return
	}
	secs := make([]float64, n)
	for i, t := range e.qtaps {
		secs[i] = t.Sub(e.qtaps[0]).Seconds()
	}
	beat, _ := fitTaps(secs)
	if beat < 0.15 || beat > 3 { // 20 to 400 BPM
		e.qtaps = e.qtaps[n-1:]
		return
	}
	us := int(math.Round(beat * 1e6))
	if n < 4 {
		return
	}
	at := 0
	for _, t := range e.Song.Tempos {
		if t.Tick <= e.cursor {
			at = t.Tick
		}
	}
	if !e.qtapSet {
		e.qtapSet = true
		e.change("tapped tempo", func() { e.setTempo(at, us) })
		return
	}
	e.setTempo(at, us) // the same undo step as the first
	e.dirty = true
	e.changed()
}

func (e *Editor) clock() time.Time {
	if e.now != nil {
		return e.now()
	}
	return time.Now()
}
