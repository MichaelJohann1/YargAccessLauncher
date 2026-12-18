package edit

import (
	"math"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

// gridSnap is the grid position nearest to a tick.
func (e *Editor) gridSnap(tick int) int {
	b := e.bars[barAt(e.bars, tick)]
	step := e.gridStep()
	return b.Tick + int(math.Round(float64(tick-b.Tick)/float64(step)))*step
}

// laneSound is the sound of one note, played at once.
func (e *Editor) laneSound(n note) []*cuesynth.Play {
	if e.voice == nil {
		return nil
	}
	switch {
	case e.part == "drums":
		return e.voice.DrumHit(drumHit(song.DrumHit{Pad: n.Lane, Tom: n.Tom, Dyn: n.Dyn}, e.drumKind()), e.drumKind(), 0)
	case e.part == "prokeys":
		return e.voice.Key(n.Lane, 0, 0.3)
	case e.isFive():
		return e.voice.Fret(n.Lane, sound.Strum, 0, 0)
	case e.isVocal():
		return e.voice.Sing(n.Lane, 0, 0.4, false)
	}
	return nil
}

// KeyUp ends a held key in play mode or lyric tap.
func (e *Editor) KeyUp(key int) {
	switch {
	case e.pm != nil:
		e.playModeKeyUp(key)
	case e.ltap != nil:
		e.lyricTapUp(key)
	}
}
