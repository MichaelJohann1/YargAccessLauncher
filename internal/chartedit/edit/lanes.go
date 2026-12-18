package edit

import (
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// drumPads are the pads on drums, in highway order.
func (e *Editor) drumPads() []int {
	pads := []int{song.PadKick, song.PadKick2, song.PadRed, song.PadYellow, song.PadBlue, song.PadGreen}
	if e.drumKind() == chartfile.FIVE {
		pads = append(pads, song.PadFive)
	}
	return pads
}
