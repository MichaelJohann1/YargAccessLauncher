package edit

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// bar is one measure: where it starts, its length, its beat length and beats.
type bar struct{ Tick, Len, BeatLen, Num int }

// buildBars lays out the measures from the time signatures until past last.
func buildBars(s *song.Song, last int) []bar {
	var out []bar
	for k, g := range s.Sigs {
		stop := -1
		if k+1 < len(s.Sigs) {
			stop = s.Sigs[k+1].Tick
		}
		beat := max(1, s.Res*4/max(1, g.Den))
		num := max(1, g.Num)
		for t := g.Tick; ; t += beat * num {
			if stop >= 0 && t >= stop || stop < 0 && t > last {
				break
			}
			out = append(out, bar{t, beat * num, beat, num})
		}
	}
	if len(out) == 0 {
		out = append(out, bar{0, s.Res * 4, s.Res, 4})
	}
	return out
}

// barAt is the index of the measure holding tick.
func barAt(bars []bar, tick int) int {
	i := sort.Search(len(bars), func(i int) bool { return bars[i].Tick > tick }) - 1
	return max(0, i)
}

// beatPercent is part of a beat as the editor says it, rounded to a whole percent: 50 for half a beat.
// It stays under 100 so a tick just before a beat isn't read as the next one.
func beatPercent(rem, beatLen int) int {
	return min(99, int(math.Round(float64(rem)*100/float64(beatLen))))
}

// beatText is a position as the editor reads it: "beat 3", or "beat 3 50%" between beats.
func beatText(b bar, tick int) string {
	off := tick - b.Tick
	beat, rem := off/b.BeatLen+1, off%b.BeatLen
	text := fmt.Sprintf("beat %d", beat)
	if p := beatPercent(rem, b.BeatLen); p > 0 {
		text += fmt.Sprintf(" %d%%", p)
	}
	return text
}

// lengthText is a length as the editor reads it: "2 beats", "1 beat 50%", "25%" for under a beat.
func lengthText(ticks, beatLen int) string {
	whole, rem := ticks/beatLen, ticks%beatLen
	var parts []string
	if whole == 1 {
		parts = append(parts, "1 beat")
	} else if whole > 1 {
		parts = append(parts, fmt.Sprintf("%d beats", whole))
	}
	if p := beatPercent(rem, beatLen); p > 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%d%%", max(1, p)))
	}
	return strings.Join(parts, " ")
}

// FretNames is the five-fret lanes, open first.
var FretNames = []string{"open", "green", "red", "yellow", "blue", "orange"}

var pitchNames = []string{"C", "C sharp", "D", "D sharp", "E", "F", "F sharp", "G", "G sharp", "A", "A sharp", "B"}

// PitchName is a MIDI note's name as charts number octaves (MIDI 60 is C4).
func PitchName(midi int) string {
	return fmt.Sprintf("%s%d", pitchNames[((midi%12)+12)%12], midi/12-1)
}

// padName is a drum pad's name for the drum kind ("four", "pro", "five").
func padName(pad int, tom bool, kind string) string {
	switch pad {
	case song.PadKick:
		return "kick"
	case song.PadKick2:
		return "double kick"
	case song.PadRed:
		return "red"
	case song.PadFive:
		return "green"
	}
	name := []string{"yellow", "blue", "green"}[pad-song.PadYellow]
	if kind == "five" {
		name = []string{"yellow", "blue", "orange"}[pad-song.PadYellow]
	}
	if kind == "pro" {
		if tom {
			name += " tom"
		} else {
			name += " cymbal"
		}
	}
	return name
}

func joinWords(parts []string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}
