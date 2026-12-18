package edit

import (
	"fmt"
	"sort"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// Pro keys editing: a pitch cursor (lanes 0 to 24, C3 to C5), insert with a set length, transpose,
// the number row piano, and range shifts placed from the notes.

// keyLengths are the durations the number row picks, in number row order: the step for moving and
// entering, and the length of new pro keys and vocal notes.
var keyLengths = []Grid{{"whole", 1}, {"half", 2}, {"thirty-second", 32}, {"quarter", 4}, {"quarter triplet", 6},
	{"sixteenth", 16}, {"sixteenth triplet", 24}, {"eighth", 8}, {"eighth triplet", 12}, {"thirty-second triplet", 48},
	{"sixty-fourth", 64}, {"half triplet", 3}}

// lengthDigits are the number row in keyboard order, 1 to 9, 0, Minus and Equals.
var lengthDigits = []int{'1', '2', '3', '4', '5', '6', '7', '8', '9', '0', KeyMinus, KeyEquals}

// lengthKeyNames are the duration keys' names.
var lengthKeyNames = []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "Minus", "Equals"}

// pianoRow is the number row piano on pro keys in play mode: 1 to 0, minus and equals are
// C to B of the pitch cursor's octave. Values are semitones.
var pianoRow = map[int]int{'1': 0, '2': 1, '3': 2, '4': 3, '5': 4, '6': 5, '7': 6, '8': 7, '9': 8, '0': 9,
	KeyMinus: 10, KeyEquals: 11}

// pianoLane is the pro keys lane a number row key plays in the pitch cursor's octave; false for other
// keys and for notes above C5.
func (e *Editor) pianoLane(key int) (int, bool) {
	n, ok := pianoRow[key]
	if !ok {
		return 0, false
	}
	l := e.pitch/12*12 + n
	return l, l <= 24
}

// octaveKey moves the pro keys pitch cursor an octave on Left or Right Bracket in play
// mode; false for other keys.
func (e *Editor) octaveKey(key int) bool {
	d := 0
	switch key {
	case KeyLBracket:
		d = -1
	case KeyRBracket:
		d = 1
	default:
		return false
	}
	o := e.pitch/12 + d
	if o < 0 || o > 2 {
		if d > 0 {
			e.say(fmt.Sprintf("Highest octave, %d", e.pitch/12+3))
		} else {
			e.say(fmt.Sprintf("Lowest octave, %d", e.pitch/12+3))
		}
		return true
	}
	e.pitch = min(24, o*12+e.pitch%12)
	if o == 2 {
		e.say("Octave 5, only C5")
	} else {
		e.say(fmt.Sprintf("Octave %d", o+3))
	}
	return true
}

func (e *Editor) keyLenTicks() int {
	t := e.Song.Res * 4 / keyLengths[e.keyLen].Div
	if e.keyDot {
		t = t * 3 / 2
	}
	return max(1, t)
}

func (e *Editor) pitchSound(lane int) {
	at := e.tmap.Time(e.cursor)
	e.audition(at, e.keyPlays(lane, at, at+0.4))
}

func (e *Editor) movePitch(d int) {
	if e.adjustLast(d) {
		return
	}
	p := e.pitch + d
	if p < 0 || p > 24 {
		if d > 0 {
			e.say("Highest, " + PitchName(48+e.pitch))
		} else {
			e.say("Lowest, " + PitchName(48+e.pitch))
		}
		return
	}
	e.pitch = p
	e.say(PitchName(48 + p))
	e.pitchSound(p)
}

// insertKey adds a note at the cursor with the pitch cursor's pitch; advance moves the cursor past it.
func (e *Editor) insertKey(advance bool) {
	e.addKey(e.pitch, !advance)
	if advance {
		e.cursor += e.keyLenTicks()
		e.lastBar = -1
		e.say(e.positionText(e.cursor, false))
	}
}

// addKey puts a key at the cursor with the current length; toggle removes it when it is there.
func (e *Editor) addKey(lane int, toggle bool) {
	ns, force := e.getNotes()
	has := false
	for _, n := range ns {
		if n.Tick == e.cursor && n.Lane == lane {
			has = true
		}
	}
	name := PitchName(48 + lane)
	if has && toggle {
		e.change("removed "+name, func() {
			var out []note
			for _, n := range ns {
				if n.Tick != e.cursor || n.Lane != lane {
					out = append(out, n)
				}
			}
			e.putNotes(out, force)
		})
		e.sub = -1
		e.sayHere("Removed " + name + ",")
		return
	}
	e.change("added "+name, func() {
		e.putNotes(append(ns, note{Tick: e.cursor, Len: e.keyLenTicks(), Lane: lane}), force)
	})
	e.sub = -1
	i := e.itemAt(e.cursor)
	e.say(name)
	if i >= 0 {
		e.audition(e.items[i].Time, e.keyPlays(lane, e.items[i].Time, e.tmap.Time(e.cursor+e.keyLenTicks())))
	}
}

// transpose moves the picked note, the chord or the selection by semitones.
func (e *Editor) transpose(d int) {
	ns, force := e.getNotes()
	lane := e.subLane()
	set := map[int]bool{}
	for _, t := range e.targetTicks() {
		set[t] = true
	}
	lo, hi, base := 0, 24, 48
	if e.isVocal() {
		lo, hi, base = song.VocalLow, song.VocalHigh, 0
	}
	var idx []int
	for i, n := range ns {
		if n.Lane > hi {
			continue // vocal percussion
		}
		if lane >= 0 && n.Tick == e.cursor && n.Lane == lane || lane < 0 && set[n.Tick] {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		e.say("No note here")
		return
	}
	for _, i := range idx {
		if l := ns[i].Lane + d; l < lo || l > hi {
			e.say(fmt.Sprintf("That goes past %s to %s", PitchName(base+lo), PitchName(base+hi)))
			return
		}
	}
	e.change("transposed", func() {
		for _, i := range idx {
			ns[i].Lane += d
		}
		e.putNotes(ns, force)
	})
	if lane >= 0 && !e.isVocal() {
		e.pitch = lane + d
		e.say(PitchName(48 + lane + d))
		e.pitchSound(lane + d)
		return
	}
	if len(e.sel) > 0 {
		e.say(fmt.Sprintf("%d notes moved %+d", len(idx), d))
		return
	}
	e.sayHere("")
}

// rangeTops is the highest lane each range shift shows (ten white keys from its bottom note).
var rangeTops = map[int]int{0: 16, 2: 17, 4: 19, 5: 21, 7: 23, 9: 24}

var rangeStarts = []int{0, 2, 4, 5, 7, 9}

func isRangeShift(note int) bool { _, ok := rangeTops[note]; return ok }

// fixRanges keeps a difficulty's range shifts when every note is in its range, and otherwise places
// new ones: each stays as long as the notes fit, then moves to the range that fits the longest run
// of chords ahead.
func (e *Editor) fixRanges(d int) {
	t := e.keysTrack(d, false)
	if t == nil {
		return
	}
	var shifts []song.Span
	var other []song.Span
	for _, s := range t.Spans {
		if isRangeShift(s.Note) {
			shifts = append(shifts, s)
		} else {
			other = append(other, s)
		}
	}
	sort.SliceStable(shifts, func(i, j int) bool { return shifts[i].Start < shifts[j].Start })
	var ticks []int
	chords := map[int][]int{}
	for _, g := range t.Notes {
		if len(chords[g.Tick]) == 0 {
			ticks = append(ticks, g.Tick)
		}
		chords[g.Tick] = append(chords[g.Tick], g.Lane)
	}
	fits := func(r int, lanes []int) bool {
		for _, l := range lanes {
			if l < r || l > rangeTops[r] {
				return false
			}
		}
		return true
	}
	ok := len(shifts) > 0 || len(ticks) == 0
	for _, tk := range ticks {
		r, have := 0, false
		for _, s := range shifts {
			if s.Start <= tk {
				r, have = s.Note, true
			}
		}
		if !have || !fits(r, chords[tk]) {
			ok = false
			break
		}
	}
	if ok {
		return
	}
	shifts = nil
	cur := -1
	for i, tk := range ticks {
		if cur >= 0 && fits(cur, chords[tk]) {
			continue
		}
		best, run := 0, -1
		for _, r := range rangeStarts {
			n := 0
			for _, t2 := range ticks[i:] {
				if !fits(r, chords[t2]) {
					break
				}
				n++
			}
			if n > run {
				best, run = r, n
			}
		}
		if run == 0 {
			// Wider than any range: the one that shows the most of the chord.
			most := -1
			for _, r := range rangeStarts {
				c := 0
				for _, l := range chords[tk] {
					if l >= r && l <= rangeTops[r] {
						c++
					}
				}
				if c > most {
					best, most = r, c
				}
			}
		}
		cur = best
		shifts = append(shifts, song.Span{Start: tk, End: tk + max(1, e.Song.Res/16), Note: best, Vel: 100})
	}
	t.Spans = append(other, shifts...)
}

// rangeAt says the range shift in effect at the cursor.
func (e *Editor) rangeAt() {
	t := e.keysTrack(e.diff, false)
	start, r := -1, 0
	if t != nil {
		for _, s := range t.Spans {
			if isRangeShift(s.Note) && s.Start <= e.cursor && s.Start >= start {
				start, r = s.Start, s.Note
			}
		}
	}
	if start < 0 {
		e.say("No range shift yet")
		return
	}
	e.say(fmt.Sprintf("Range %s to %s", PitchName(48+r), PitchName(48+rangeTops[r])))
}
