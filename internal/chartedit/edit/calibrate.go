package edit

import (
	"math"
	"sort"
)

// Timing calibration: the launcher plays clicks and the player presses Space on each. How late the
// presses land (the sound card's delay plus the player's) is what play mode takes off each press.

// CalibrationLeadIn is how many clicks only set the beat: presses on them are not counted.
const CalibrationLeadIn = 4

// Calibration is the median of how late each press was after its nearest counted click, in whole
// milliseconds, and how many presses counted. A press more than 250 ms from any click is a stray
// and not counted.
func Calibration(clicks, presses []float64) (ms, counted int) {
	var lates []float64
	for _, p := range presses {
		best := math.Inf(1)
		for i, c := range clicks {
			if i < CalibrationLeadIn {
				continue
			}
			if d := p - c; math.Abs(d) < math.Abs(best) {
				best = d
			}
		}
		if math.Abs(best) <= 0.25 {
			lates = append(lates, best)
		}
	}
	if len(lates) == 0 {
		return 0, 0
	}
	sort.Float64s(lates)
	mid := lates[len(lates)/2]
	if len(lates)%2 == 0 {
		mid = (lates[len(lates)/2-1] + mid) / 2
	}
	return int(math.Round(mid * 1000)), len(lates)
}
