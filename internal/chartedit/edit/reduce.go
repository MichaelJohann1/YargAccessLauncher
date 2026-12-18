package edit

import (
	"fmt"
	"sort"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// Auto-reduce: Hard, Medium and Easy made from Expert, the way charters thin a part by hand.
//   - Fewer notes: chords closer together than a difficulty's gap are thinned (Hard keeps eighth
//     notes and eighth triplets, Medium eighths, Easy quarters), keeping the chord on the stronger
//     beat.
//   - Smaller chords: five-fret Hard and Medium up to two notes, Easy single notes; pro keys Hard up
//     to three, Medium two, Easy one; drums Hard two hands and the kick, Medium two notes, Easy one.
//   - Fewer frets: Medium green to blue, Easy green to yellow, keeping the shape of the line.
//   - Five-fret: forced hopos and taps stay on Hard only. Drums: the Expert+ kick goes; ghosts and
//     accents stay on Hard only.

// reduceGap is the smallest gap between chords on Hard, Medium and Easy, in beats.
var reduceGap = map[int]float64{song.Hard: 1.0 / 3, song.Medium: 0.5, song.Easy: 1}

// strength is how strong a tick's place in the beat is: 4 on a beat, 3 on an eighth, 2 on a
// triplet, 1 on a sixteenth, 0 off the grid.
func strength(tick, res int) int {
	switch {
	case tick%res == 0:
		return 4
	case tick%(res/2) == 0:
		return 3
	case tick%(res/3) == 0:
		return 2
	case tick%(res/4) == 0:
		return 1
	}
	return 0
}

// thin keeps the chord ticks that are at least gap apart, a stronger one replacing a weaker one
// just before it.
func thin(ticks []int, gap, res int) []int {
	var out []int
	for _, t := range ticks {
		n := len(out)
		if n == 0 || t-out[n-1] >= gap {
			out = append(out, t)
			continue
		}
		if strength(t, res) > strength(out[n-1], res) && (n == 1 || t-out[n-2] >= gap) {
			out[n-1] = t
		}
	}
	return out
}

// dropRepeats thins repeated chords, as charters turn a chugging line into fewer notes: on Medium a
// chord off the beat that repeats the one before goes; on Easy a repeat goes unless it is on the
// first or third beat of its measure. A change of chord always stays.
func (e *Editor) dropRepeats(ticks []int, at map[int][]note, d int) []int {
	if d == song.Hard {
		return ticks
	}
	res := e.Song.Res
	same := func(a, b []note) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i].Lane != b[i].Lane {
				return false
			}
		}
		return true
	}
	var out []int
	for _, t := range ticks {
		if n := len(out); n > 0 && same(at[t], at[out[n-1]]) {
			b := e.bars[barAt(e.bars, t)]
			strong := t%res == 0
			if d == song.Easy {
				strong = (t-b.Tick)%(2*res) == 0
			}
			if !strong {
				continue
			}
		}
		out = append(out, t)
	}
	return out
}

// chords groups sorted notes by tick.
func chords(ns []note) (ticks []int, at map[int][]note) {
	at = map[int][]note{}
	for _, n := range ns {
		if len(at[n.Tick]) == 0 {
			ticks = append(ticks, n.Tick)
		}
		at[n.Tick] = append(at[n.Tick], n)
	}
	return ticks, at
}

// reduced is the notes of Expert made into difficulty d, and the forcing (five-fret).
func (e *Editor) reduced(d int) ([]note, map[int]song.Force) {
	ns, force := e.getNotesOf(song.Expert)
	if e.part == "drums" {
		var kept []note
		for _, n := range ns {
			if n.Lane != song.PadKick2 {
				kept = append(kept, n)
			}
		}
		ns = kept
	}
	ticks, at := chords(ns)
	res := e.Song.Res
	ticks = thin(ticks, int(reduceGap[d]*float64(res)+0.5), res)
	ticks = e.dropRepeats(ticks, at, d)
	var out []note
	outForce := map[int]song.Force{}
	prevTop, prevNew := -1, -1
	for _, t := range ticks {
		c := at[t]
		switch e.part {
		case "drums":
			c = reduceDrums(c, d)
		case "prokeys":
			c = reduceKeys(c, d)
		default:
			c, prevTop, prevNew = reduceFrets(c, d, prevTop, prevNew)
			if f := force[t]; d == song.Hard && f != song.Natural {
				outForce[t] = f
			}
		}
		out = append(out, c...)
	}
	return out, outForce
}

// reduceFrets makes one five-fret chord smaller and moves it into the difficulty's frets. prevTop
// and prevNew are the last chord's highest Expert fret and where it went, so a rising or falling
// line stays rising or falling.
func reduceFrets(c []note, d, prevTop, prevNew int) ([]note, int, int) {
	sort.Slice(c, func(i, j int) bool { return c[i].Lane < c[j].Lane })
	if c[0].Lane == 0 { // an open note stays open
		return c[:1], prevTop, prevNew
	}
	size := map[int]int{song.Hard: 2, song.Medium: 2, song.Easy: 1}[d]
	if len(c) > size {
		if size == 1 {
			c = []note{c[len(c)-1]} // the top note carries the line
		} else {
			c = []note{c[0], c[len(c)-1]}
		}
	}
	top := map[int]int{song.Hard: 5, song.Medium: 4, song.Easy: 3}[d]
	hi := c[len(c)-1].Lane
	lane := func(l int) int { // squeeze 1..5 into 1..top
		return 1 + (l-1)*(top-1)/4
	}
	if hi <= top {
		return c, hi, hi
	}
	out := make([]note, len(c))
	copy(out, c)
	newHi := lane(hi)
	// Keep the direction from the last chord: a higher Expert note should not land lower.
	if prevTop >= 0 && hi > prevTop && newHi <= prevNew && prevNew < top {
		newHi = prevNew + 1
	}
	if prevTop >= 0 && hi < prevTop && newHi >= prevNew && prevNew > 1 {
		newHi = prevNew - 1
	}
	shift := hi - newHi
	for i := range out {
		out[i].Lane = max(1, out[i].Lane-shift)
	}
	if len(out) == 2 && out[0].Lane == out[1].Lane {
		if out[1].Lane < top {
			out[1].Lane++
		} else {
			out[0].Lane--
		}
	}
	return out, hi, newHi
}

// drumOrder is which hand pads stay when a drum chord is made smaller: the snare, then cymbals,
// then toms.
func drumRank(n note) int {
	switch {
	case n.Lane == song.PadRed:
		return 0
	case !n.Tom:
		return 1
	}
	return 2
}

func reduceDrums(c []note, d int) []note {
	var kick *note
	var hands []note
	for i := range c {
		if c[i].Lane == song.PadKick {
			kick = &c[i]
		} else {
			hands = append(hands, c[i])
		}
	}
	sort.SliceStable(hands, func(i, j int) bool { return drumRank(hands[i]) < drumRank(hands[j]) })
	maxHands := map[int]int{song.Hard: 2, song.Medium: 2, song.Easy: 1}[d]
	if len(hands) > maxHands {
		hands = hands[:maxHands]
	}
	switch d {
	case song.Medium: // two notes at most: the kick goes under two hands
		if len(hands) == 2 {
			kick = nil
		}
	case song.Easy: // one note: a hand before the kick
		if len(hands) > 0 {
			kick = nil
		}
	}
	var out []note
	if kick != nil {
		out = append(out, *kick)
	}
	for _, h := range hands {
		if d != song.Hard {
			h.Dyn = song.DynNormal
		}
		out = append(out, h)
	}
	return out
}

func reduceKeys(c []note, d int) []note {
	sort.Slice(c, func(i, j int) bool { return c[i].Lane < c[j].Lane })
	size := map[int]int{song.Hard: 3, song.Medium: 2, song.Easy: 1}[d]
	switch {
	case len(c) <= size:
		return c
	case size == 1:
		return []note{c[len(c)-1]}
	case size == 2:
		return []note{c[0], c[len(c)-1]}
	}
	return []note{c[0], c[len(c)/2], c[len(c)-1]}
}

// reducible says whether a part has Expert notes to reduce.
func (e *Editor) reducible() bool {
	if e.isVocal() {
		return false
	}
	ns, _ := e.getNotesOf(song.Expert)
	return len(ns) > 0
}

// autoReduce makes Hard, Medium and Easy from Expert, for this part or every part, replacing them
// or only filling the empty ones.
func (e *Editor) autoReduce() {
	if e.isVocal() {
		e.say("Vocals have one difficulty")
		return
	}
	part := partName(e.part)
	i := e.host.Choose("Make easier difficulties",
		"Makes Hard, Medium and Easy from the Expert notes: each one has fewer notes, smaller chords and, on Medium and Easy, fewer frets. Expert is not changed. Undo takes it all back.", []string{
			capitalize(part) + " only: make the difficulties that have no notes yet",
			capitalize(part) + " only: replace Hard, Medium and Easy",
			"Every part with Expert notes: make the difficulties that have no notes yet",
			"Every part with Expert notes: replace Hard, Medium and Easy",
		})
	if i < 0 {
		return
	}
	every, replace := i >= 2, i%2 == 1
	parts := []string{e.part}
	if every {
		parts = nil
		for _, p := range Parts {
			if !isVocalPart(p.Key) {
				parts = append(parts, p.Key)
			}
		}
	}
	keep, wasDirty := e.part, e.dirty
	made := 0
	defer func() {
		if made == 0 { // nothing changed: no undo step
			e.undo, e.dirty = e.undo[:len(e.undo)-1], wasDirty
		}
	}()
	var report, kept []string
	e.change("easier difficulties", func() {
		for _, p := range parts {
			e.part = p
			if !e.reducible() {
				continue
			}
			x, _ := e.getNotesOf(song.Expert)
			var did, had []string
			for d := song.Hard; d >= song.Easy; d-- {
				if old, _ := e.getNotesOf(d); len(old) > 0 && !replace {
					had = append(had, song.DiffNames[d])
					continue
				}
				ns, force := e.reduced(d)
				e.putNotesOf(d, ns, force)
				if p == "prokeys" {
					e.copyKeysPhrases(d)
				}
				made++
				did = append(did, fmt.Sprintf("%s %d", capitalize(song.DiffNames[d]), chordCount(ns)))
			}
			if len(did) > 0 {
				report = append(report, fmt.Sprintf("%s, from %d Expert chords: %s", capitalize(partName(p)), chordCount(x), strings.Join(did, ", ")))
			}
			if len(had) > 0 {
				kept = append(kept, fmt.Sprintf("%s %s", partName(p), strings.Replace(orWords(had), " or ", " and ", 1)))
			}
		}
		e.part = keep
	})
	if made == 0 {
		if len(kept) > 0 {
			e.say("Nothing made: " + strings.Join(kept, "; ") + " already have notes. Choose a Replace item to make them again")
			return
		}
		e.say("Nothing made: chart Expert first; the easier difficulties are made from it")
		return
	}
	text := "Made " + strings.Join(report, ". ")
	if len(kept) > 0 {
		text += ". Kept as they were, because they already had notes: " + strings.Join(kept, "; ")
	}
	e.say(text + ". D moves between difficulties to hear them")
}

// chordCount is how many chords (notes at different times) there are.
func chordCount(ns []note) int {
	seen := map[int]bool{}
	for _, n := range ns {
		seen[n.Tick] = true
	}
	return len(seen)
}

// copyKeysPhrases gives a pro keys difficulty Expert's star power and solos (each pro keys
// difficulty is its own track).
func (e *Editor) copyKeysPhrases(d int) {
	x := e.keysTrack(song.Expert, false)
	t := e.keysTrack(d, true)
	if x == nil {
		return
	}
	var spans []song.Span
	for _, s := range t.Spans {
		if s.Note != song.NoteStar && s.Note != song.NoteKeysSolo {
			spans = append(spans, s)
		}
	}
	for _, s := range x.Spans {
		if s.Note == song.NoteStar || s.Note == song.NoteKeysSolo {
			spans = append(spans, s)
		}
	}
	t.Spans = spans
}
