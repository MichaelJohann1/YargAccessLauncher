package edit

import (
	"fmt"
	"sort"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// Note input: the number row picks the duration, N turns note input on, and a note key
// enters its note at the cursor and moves on by the duration. Shift with a note key adds it to the
// chord just entered. R repeats that chord, H holds it one step longer, Backspace takes it back. With
// note input off the note keys only play their note.

// noteKey is a note key and what it plays: a fret, a pad, or a semitone (0 C to 11 B) on pro keys and
// vocals.
type noteKey struct {
	key   int
	value int
}

var fretKeys = []noteKey{{'A', 1}, {'S', 2}, {'D', 3}, {'F', 4}, {'G', 5}, {'O', 0}}

var padKeys = []noteKey{{'A', song.PadKick}, {'S', song.PadRed}, {'D', song.PadYellow}, {'F', song.PadBlue},
	{'G', song.PadGreen}, {'J', song.PadFive}, {'Z', song.PadKick2}}

var letterKeys = []noteKey{{'C', 0}, {'D', 2}, {'E', 4}, {'F', 5}, {'G', 7}, {'A', 9}, {'B', 11}}

func (e *Editor) noteKeys() []noteKey {
	switch {
	case e.part == "drums":
		return padKeys
	case e.pitchPart():
		return letterKeys
	}
	return fretKeys
}

// valueName is what a note key plays, in words.
func (e *Editor) valueName(v int) string {
	switch {
	case e.part == "drums":
		return padName(v, e.lastTom[v], e.drumKind())
	case e.pitchPart():
		return pitchNames[v]
	}
	return FretNames[v]
}

// entryKeys is the duration keys, note input and the note keys for the part.
func (e *Editor) entryKeys() []binding {
	var out []binding
	for i, d := range lengthDigits {
		out = append(out, binding{d, 0, lengthKeyNames[i], keyLengths[i].Name + ": the duration, how far the cursor moves and how long new pro keys and vocal notes are", func(e *Editor) { e.setDuration(i) }, true})
	}
	out = append(out,
		binding{KeyPeriod, 0, "Period", "dotted duration on or off: half as long again", (*Editor).toggleDot, true},
		binding{'N', 0, "N", "note input on or off: when on, a note key enters its note at the cursor and moves on by the duration; when off, note keys only play their note. Escape also ends it", (*Editor).toggleNoteInput, true},
	)
	for _, k := range e.noteKeys() {
		name := e.valueName(k.value)
		letter := string(rune(k.key))
		out = append(out,
			binding{k.key, 0, letter, name + ": in note input, enters it and moves on; otherwise plays it", func(e *Editor) { e.noteKey(k.value, false) }, true},
			binding{k.key, Shift, "Shift " + letter, name + ": in note input, adds it to the chord just entered", func(e *Editor) { e.noteKey(k.value, true) }, true})
	}
	return append(out,
		binding{'R', 0, "R", "in note input, repeat the chord just entered and move on", (*Editor).repeatChord, false},
		binding{'H', 0, "H", "in note input, hold the chord just entered one step longer and move on", (*Editor).holdChord, false},
		binding{KeyBack, 0, "Backspace", "in note input, take back the chord just entered", (*Editor).backChord, false},
	)
}

func (e *Editor) setDuration(i int) {
	e.keyLen, e.keyDot = i, false
	e.say(keyLengths[i].Name)
}

func (e *Editor) toggleDot() {
	e.keyDot = !e.keyDot
	if e.keyDot {
		e.say("dotted " + keyLengths[e.keyLen].Name)
	} else {
		e.say(keyLengths[e.keyLen].Name)
	}
}

func (e *Editor) toggleNoteInput() {
	if e.ReadOnly {
		e.say("Read only")
		return
	}
	e.noteInput = !e.noteInput
	e.lastTick = -1
	if e.noteInput {
		e.say("Note input, " + keyLengths[e.keyLen].Name)
	} else {
		e.say("Note input off")
	}
}

// nearest is the lane or pitch with semitone semi closest to ref, from lo to hi.
func nearest(semi, ref, lo, hi int) int {
	best := -1
	for p := lo; p <= hi; p++ {
		if ((p%12)+12)%12 != semi {
			continue
		}
		if best < 0 || abs(p-ref) < abs(best-ref) {
			best = p
		}
	}
	return best
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// laneOf turns a note key's value into a lane and moves the part's note cursor to it.
func (e *Editor) laneOf(v int) int {
	switch {
	case e.part == "prokeys":
		e.pitch = nearest(v, e.pitch, 0, 24)
		return e.pitch
	case e.isVocal():
		e.vpitch = nearest(v, e.vpitch, song.VocalLow, song.VocalHigh)
		return e.vpitch
	}
	return v
}

// laneName is a lane in words for the part.
func (e *Editor) laneName(l int) string {
	switch {
	case e.part == "prokeys":
		return PitchName(48 + l)
	case e.isVocal():
		return PitchName(l)
	case e.part == "drums":
		return padName(l, e.lastTom[l], e.drumKind())
	}
	return FretNames[l]
}

// noteKey plays a note key: in note input it enters the note (chord adds it to the chord just entered),
// otherwise it only plays it.
func (e *Editor) noteKey(v int, chord bool) {
	if e.part == "drums" && v == song.PadFive && e.drumKind() != chartfile.FIVE {
		e.say("J is for five-lane drums. Control Shift D sets the drum type")
		return
	}
	lane := e.laneOf(v)
	n := note{Lane: lane, Tom: e.lastTom[lane]}
	if !e.noteInput || e.ReadOnly {
		e.say(e.laneName(lane))
		e.host.Hit(e.laneSound(n))
		return
	}
	tick := e.cursor
	if chord && e.lastTick >= 0 {
		tick = e.lastTick
	}
	n.Tick = tick
	if e.pitchPart() {
		n.Len = e.keyLenTicks()
	}
	ns, force := e.getNotes()
	var out []note
	for _, o := range ns {
		if o.Tick == tick {
			switch {
			case !chord && e.isVocal():
				n.Lyric, n.Meta, n.Vel = o.Lyric, o.Meta, o.Vel
				continue
			case !chord:
				continue
			case o.Lane == lane, e.isVocal():
				continue
			case e.isFive() && (lane == 0 || o.Lane == 0):
				continue // open replaces frets, a fret replaces open
			}
		}
		out = append(out, o)
	}
	out = append(out, n)
	e.change("entered "+e.laneName(lane), func() { e.putNotes(out, force) })
	e.sub = -1
	e.lastTick = tick
	if !chord {
		e.cursor = tick + e.gridStep()
	}
	e.justEntered = true
	e.sayChord(tick)
}

// sayChord says the notes at tick, plays them, and says what is still held.
func (e *Editor) sayChord(tick int) {
	ns, _ := e.getNotes()
	var lanes []int
	for _, n := range ns {
		if n.Tick == tick {
			lanes = append(lanes, n.Lane)
		}
	}
	sort.Ints(lanes)
	names := make([]string, len(lanes))
	for i, l := range lanes {
		names[i] = e.laneName(l)
	}
	e.say(joinWords([]string{strings.Join(names, " "), e.heldAt(tick)}))
	if i := e.itemAt(tick); i >= 0 {
		e.audition(e.items[i].Time, e.items[i].Plays)
	}
}

// chordAt is the notes starting at tick.
func chordAt(ns []note, tick int) []note {
	var out []note
	for _, n := range ns {
		if n.Tick == tick {
			out = append(out, n)
		}
	}
	return out
}

func (e *Editor) inputCheck() bool {
	if !e.noteInput {
		e.say("Note input is off. N turns it on")
		return false
	}
	if e.lastTick < 0 {
		e.say("Nothing entered yet")
		return false
	}
	return true
}

// repeatChord enters the chord just entered again at the cursor and moves on.
func (e *Editor) repeatChord() {
	if !e.inputCheck() {
		return
	}
	ns, force := e.getNotes()
	src := chordAt(ns, e.lastTick)
	if len(src) == 0 {
		e.say("Nothing entered yet")
		return
	}
	tick := e.cursor
	var out []note
	for _, n := range ns {
		if n.Tick != tick {
			out = append(out, n)
		}
	}
	for _, n := range src {
		n.Tick = tick
		if e.pitchPart() {
			n.Len = e.keyLenTicks()
		} else {
			n.Len = 0
		}
		if e.isVocal() {
			n.Lyric = ""
		}
		out = append(out, n)
	}
	e.change("repeated chord", func() { e.putNotes(out, force) })
	e.lastTick = tick
	e.cursor = tick + e.gridStep()
	e.justEntered = true
	e.sayChord(tick)
}

// holdChord makes the chord just entered last to one duration past the cursor and moves on.
func (e *Editor) holdChord() {
	if !e.inputCheck() {
		return
	}
	if e.part == "drums" {
		e.say("Drums have no held notes")
		return
	}
	ns, force := e.getNotes()
	end := e.cursor + e.gridStep()
	held := false
	for i := range ns {
		if ns[i].Tick == e.lastTick {
			ns[i].Len = end - e.lastTick
			held = true
		}
	}
	if !held {
		e.say("Nothing entered yet")
		return
	}
	e.change("held chord", func() { e.putNotes(ns, force) })
	e.cursor = end
	b := e.bars[barAt(e.bars, e.lastTick)]
	e.say("held " + lengthText(end-e.lastTick, b.BeatLen))
}

// backChord takes back the chord just entered and moves the cursor there.
func (e *Editor) backChord() {
	if !e.inputCheck() {
		return
	}
	ns, force := e.getNotes()
	var out []note
	prev := -1
	for _, n := range ns {
		if n.Tick == e.lastTick {
			continue
		}
		if n.Tick < e.lastTick {
			prev = max(prev, n.Tick)
		}
		out = append(out, n)
	}
	tick := e.lastTick
	e.change("took back chord", func() { e.putNotes(out, force) })
	e.cursor, e.lastTick = tick, prev
	e.lastBar = -1
	e.say("Removed, " + e.positionText(tick, false))
}

// adjustLast changes the pitch of the note just entered by d semitones; false when the last key
// did not enter a note on pro keys or vocals.
func (e *Editor) adjustLast(d int) bool {
	if !e.afterEntry || !e.noteInput || e.lastTick < 0 || !e.pitchPart() {
		return false
	}
	ns, force := e.getNotes()
	from := e.pitch
	lo, hi := 0, 24
	if e.isVocal() {
		from, lo, hi = e.vpitch, song.VocalLow, song.VocalHigh
	}
	to := from + d
	if to < lo || to > hi {
		e.say("Out of range, " + e.laneName(from))
		e.justEntered = true
		return true
	}
	found := false
	for i := range ns {
		if ns[i].Tick == e.lastTick && ns[i].Lane == from {
			ns[i].Lane = to
			found = true
		}
	}
	if !found {
		return false
	}
	e.change(fmt.Sprintf("changed to %s", e.laneName(to)), func() { e.putNotes(ns, force) })
	if e.isVocal() {
		e.vpitch = to
	} else {
		e.pitch = to
	}
	e.justEntered = true
	e.sayChord(e.lastTick)
	return true
}
