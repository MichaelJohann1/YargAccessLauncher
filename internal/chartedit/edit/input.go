package edit

import (
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// Controllers: guitars, drum kits and gamepads (XInput) and MIDI keyboards and drum kits. Only play
// mode uses them; they never add notes.

// Devices.
const (
	DevGamepad = iota
	DevGuitar
	DevDrumKit
	DevMidi
)

// XInput buttons, as their bits in the gamepad state.
const (
	BtnUp    = 0x0001
	BtnDown  = 0x0002
	BtnLeft  = 0x0004
	BtnRight = 0x0008
	BtnStart = 0x0010
	BtnBack  = 0x0020
	BtnLB    = 0x0100
	BtnRB    = 0x0200
	BtnA     = 0x1000
	BtnB     = 0x2000
	BtnX     = 0x4000
	BtnY     = 0x8000
)

// Input is one button or MIDI note going down or up.
type Input struct {
	Dev    int
	Button int // XInput button bit (PlayStation pads read through HID give the same bits)
	Note   int // MIDI note
	Vel    int // MIDI velocity
	Down   bool
}

const (
	ctlNone = iota
	ctlFret
	ctlStrum
	ctlLane
)

// control is what an input does on the current part: a fret (lane 1..5), a strum, or a lane (drum
// pad or pro keys key). tom: 1 tom, 0 cymbal, -1 not said.
type control struct{ kind, lane, tom int }

// fretButtons is a guitar's (and a gamepad's) fret buttons: green, red, yellow, blue, orange.
var fretButtons = map[int]int{BtnA: 1, BtnB: 2, BtnY: 3, BtnX: 4, BtnLB: 5}

// padButtons is a drum kit's (and a gamepad's) pads.
var padButtons = map[int]int{BtnLB: song.PadKick, BtnB: song.PadRed, BtnY: song.PadYellow, BtnX: song.PadBlue,
	BtnA: song.PadGreen, BtnRB: song.PadFive}

func (e *Editor) controlOf(in Input) control {
	none := control{kind: ctlNone}
	switch {
	case e.isFive() && (in.Dev == DevGuitar || in.Dev == DevGamepad):
		if in.Button == BtnUp || in.Button == BtnDown {
			return control{kind: ctlStrum}
		}
		if f, ok := fretButtons[in.Button]; ok {
			return control{kind: ctlFret, lane: f, tom: -1}
		}
	case e.part == "drums" && (in.Dev == DevDrumKit || in.Dev == DevGamepad):
		if p, ok := padButtons[in.Button]; ok {
			if p == song.PadFive && e.drumKind() != chartfile.FIVE {
				return none
			}
			return control{kind: ctlLane, lane: p, tom: -1}
		}
	case e.part == "drums" && in.Dev == DevMidi:
		if p, tom, ok := gmDrum(in.Note, e.drumKind()); ok {
			return control{kind: ctlLane, lane: p, tom: tom}
		}
	case e.part == "prokeys" && in.Dev == DevMidi:
		// Each key plays its own pitch: pro keys' range is C3 to C5 (MIDI 48 to 72); keys outside it
		// play nothing.
		if l := in.Note - 48; l >= 0 && l <= 24 {
			return control{kind: ctlLane, lane: l, tom: -1}
		}
	}
	return none
}

// gmDrum maps a General MIDI drum note to a pad: the kick, snare, hi-hat, toms, crash and ride.
func gmDrum(note int, kind string) (pad, tom int, ok bool) {
	five := kind == chartfile.FIVE
	switch note {
	case 35, 36:
		return song.PadKick, -1, true
	case 37, 38, 39, 40:
		return song.PadRed, -1, true
	case 42, 44, 46, 22, 26:
		return song.PadYellow, 0, true
	case 48, 50:
		if five {
			return song.PadBlue, -1, true
		}
		return song.PadYellow, 1, true
	case 45, 47:
		return song.PadBlue, 1, true
	case 41, 43, 58:
		if five {
			return song.PadFive, -1, true
		}
		return song.PadGreen, 1, true
	case 51, 53, 59:
		if five {
			return song.PadGreen, -1, true // five-lane orange
		}
		return song.PadBlue, 0, true
	case 49, 52, 55, 57:
		if five {
			return song.PadGreen, -1, true
		}
		return song.PadGreen, 0, true
	}
	return 0, -1, false
}

// Input handles a controller button or MIDI note. Controllers play the chart only in play mode;
// elsewhere a fret, pad or key just plays its sound and adds nothing.
func (e *Editor) Input(in Input) {
	c := e.controlOf(in)
	if c.kind == ctlNone || e.ltap != nil {
		return
	}
	switch {
	case e.pm != nil:
		switch {
		case c.kind == ctlFret && in.Down:
			e.fretDown(c.lane)
		case c.kind == ctlFret:
			e.fretUp(c.lane)
		case c.kind == ctlStrum && in.Down:
			e.strum()
		case c.kind == ctlLane && in.Down:
			e.playLane(playLane(e.part, c.lane))
		}
	case e.host.Playing():
	case in.Down && (c.kind == ctlLane || c.kind == ctlFret):
		e.host.Hit(e.laneSound(note{Lane: c.lane, Tom: c.tom == 1}))
	}
}
