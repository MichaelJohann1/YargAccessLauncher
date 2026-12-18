package edit

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// note is one fret, pad or key of the current part, in a form every part shares: five-fret lanes
// 0..5 (open, green..orange), drum pads, pro keys 0..24.
type note struct {
	Tick, Len, Lane int
	Dyn             int    // drums
	Tom             bool   // drums
	Lyric           string // vocals
	Vel             int    // vocals: the velocity read
	Meta            byte   // vocals: the lyric's event type
}

func sortNotes(ns []note) {
	sort.SliceStable(ns, func(i, j int) bool {
		if ns[i].Tick != ns[j].Tick {
			return ns[i].Tick < ns[j].Tick
		}
		return ns[i].Lane < ns[j].Lane
	})
}

// dedupe keeps the last of each tick and lane (so moved or pasted notes win).
func dedupe(ns []note) []note {
	seen := map[[2]int]int{}
	var out []note
	for _, n := range ns {
		k := [2]int{n.Tick, n.Lane}
		if i, ok := seen[k]; ok {
			out[i] = n
			continue
		}
		seen[k] = len(out)
		out = append(out, n)
	}
	sortNotes(out)
	return out
}

func (e *Editor) isFive() bool { return e.part != "drums" && e.part != "prokeys" && !e.isVocal() }

// isVocal says whether the part is vocals or a harmony.
func (e *Editor) isVocal() bool { return isVocalPart(e.part) }

func isVocalPart(p string) bool { return p == "vocals" || p == "harm1" || p == "harm2" || p == "harm3" }

// vocalTrack is the current vocal part's track, made when create is set.
func (e *Editor) vocalTrack(create bool) *song.VocalTrack {
	if e.Song.Vocals == nil {
		e.Song.Vocals = map[string]*song.VocalTrack{}
	}
	t := e.Song.Vocals[e.part]
	if t == nil && create {
		t = &song.VocalTrack{}
		e.Song.Vocals[e.part] = t
	}
	return t
}

// fiveTrack is the current five-fret part, made when create is set.
func (e *Editor) fiveTrack(create bool) *song.FiveTrack {
	t := e.Song.Five[e.part]
	if t == nil && create {
		t = &song.FiveTrack{}
		e.Song.Five[e.part] = t
	}
	if t != nil {
		for d := range t.Diffs {
			if t.Diffs[d] == nil {
				t.Diffs[d] = &song.FiveDiff{Force: map[int]song.Force{}}
			}
			if t.Diffs[d].Force == nil {
				t.Diffs[d].Force = map[int]song.Force{}
			}
		}
	}
	return t
}

func (e *Editor) drumTrack(create bool) *song.DrumTrack {
	if e.Song.Drums == nil && create {
		e.Song.Drums = &song.DrumTrack{}
	}
	return e.Song.Drums
}

func (e *Editor) keysTrack(d int, create bool) *song.KeysTrack {
	if e.Song.Keys[d] == nil && create {
		e.Song.Keys[d] = &song.KeysTrack{}
	}
	return e.Song.Keys[d]
}

// getNotes is a difficulty's notes of the current part, and its forcing (five-fret only).
func (e *Editor) getNotesOf(d int) ([]note, map[int]song.Force) {
	var out []note
	force := map[int]song.Force{}
	switch {
	case e.isVocal():
		if t := e.vocalTrack(false); t != nil {
			for _, v := range t.Notes {
				out = append(out, note{Tick: v.Tick, Len: v.Len, Lane: v.Pitch, Lyric: v.Lyric, Vel: v.Vel, Meta: v.LyricMeta})
			}
		}
	case e.part == "drums":
		if t := e.drumTrack(false); t != nil {
			for _, h := range t.Diffs[d] {
				out = append(out, note{Tick: h.Tick, Len: h.Len, Lane: h.Pad, Dyn: h.Dyn, Tom: h.Tom})
			}
		}
	case e.part == "prokeys":
		if t := e.keysTrack(d, false); t != nil {
			for _, g := range t.Notes {
				out = append(out, note{Tick: g.Tick, Len: g.Len, Lane: g.Lane})
			}
		}
	default:
		if t := e.fiveTrack(false); t != nil {
			for _, g := range t.Diffs[d].Gems {
				out = append(out, note{Tick: g.Tick, Len: g.Len, Lane: g.Lane})
			}
			for k, v := range t.Diffs[d].Force {
				force[k] = v
			}
		}
	}
	sortNotes(out)
	return out, force
}

func (e *Editor) getNotes() ([]note, map[int]song.Force) { return e.getNotesOf(e.diff) }

// putNotesOf replaces a difficulty's notes (and forcing, dropping it where no chord is left).
func (e *Editor) putNotesOf(d int, ns []note, force map[int]song.Force) {
	ns = dedupe(ns)
	if e.isVocal() {
		t := e.vocalTrack(true)
		t.Notes = nil
		for _, n := range ns {
			t.Notes = append(t.Notes, song.VNote{Tick: n.Tick, Len: n.Len, Pitch: n.Lane, Lyric: n.Lyric, Vel: n.Vel, LyricMeta: n.Meta})
		}
		return
	}
	switch e.part {
	case "drums":
		t := e.drumTrack(true)
		t.Diffs[d] = nil
		for _, n := range ns {
			t.Diffs[d] = append(t.Diffs[d], song.DrumHit{Tick: n.Tick, Len: n.Len, Pad: n.Lane, Dyn: n.Dyn, Tom: n.Tom})
		}
	case "prokeys":
		t := e.keysTrack(d, true)
		t.Notes = nil
		for _, n := range ns {
			t.Notes = append(t.Notes, song.Gem{Tick: n.Tick, Len: n.Len, Lane: n.Lane})
		}
		e.fixRanges(d)
	default:
		t := e.fiveTrack(true)
		fd := t.Diffs[d]
		fd.Gems = nil
		ticks := map[int]bool{}
		for _, n := range ns {
			fd.Gems = append(fd.Gems, song.Gem{Tick: n.Tick, Len: n.Len, Lane: n.Lane})
			ticks[n.Tick] = true
		}
		fd.Force = map[int]song.Force{}
		for k, v := range force {
			if ticks[k] && v != song.Natural {
				fd.Force[k] = v
			}
		}
	}
}

func (e *Editor) putNotes(ns []note, force map[int]song.Force) { e.putNotesOf(e.diff, ns, force) }

// spans is the current part's phrase spans (star power, solos, fills, ...): the five-fret or drums
// track's, or this difficulty's pro keys track's.
func (e *Editor) spans(create bool) *[]song.Span {
	if e.isVocal() {
		if t := e.vocalTrack(create); t != nil {
			return &t.Spans
		}
		return nil
	}
	switch e.part {
	case "drums":
		if t := e.drumTrack(create); t != nil {
			return &t.Spans
		}
	case "prokeys":
		if t := e.keysTrack(e.diff, create); t != nil {
			return &t.Spans
		}
	default:
		if t := e.fiveTrack(create); t != nil {
			return &t.Spans
		}
	}
	return nil
}

// cutoff is the shortest length YARG keeps as a sustain.
func (e *Editor) cutoff() int {
	if v, err := strconv.Atoi(strings.TrimSpace(e.Song.Ini.Get("sustain_cutoff_threshold"))); err == nil && v >= 0 {
		return v
	}
	return e.Song.Res / 3
}

func (e *Editor) lanesAt(ns []note, tick int) []int {
	var out []int
	for _, n := range ns {
		if n.Tick == tick {
			out = append(out, n.Lane)
		}
	}
	return out
}

// subLane is the lane picked with Up / Down at the cursor, or -1.
func (e *Editor) subLane() int {
	i := e.itemAt(e.cursor)
	if i < 0 || e.sub < 0 || e.sub >= len(e.items[i].Subs) {
		return -1
	}
	return e.items[i].Subs[e.sub].Lane
}

// sayHere says the note at the cursor after an edit and plays it.
func (e *Editor) sayHere(prefix string) {
	i := e.itemAt(e.cursor)
	if i < 0 {
		e.say(joinWords([]string{prefix, "empty", e.heldAt(e.cursor)}))
		return
	}
	e.say(joinWords([]string{prefix, e.items[i].Desc}))
	e.audition(e.items[i].Time, e.items[i].Plays)
}

// --- five-fret editing ---

// toggleFret adds or removes a fret at the cursor. Open replaces the chord's frets, and a fret
// replaces an open note.
func (e *Editor) toggleFret(lane int) {
	ns, force := e.getNotes()
	at := e.lanesAt(ns, e.cursor)
	length := 0
	for _, n := range ns {
		if n.Tick == e.cursor {
			length = max(length, n.Len)
		}
	}
	has := containsInt(at, lane)
	label := "added " + FretNames[lane]
	if has {
		label = "removed " + FretNames[lane]
	}
	e.change(label, func() {
		var out []note
		for _, n := range ns {
			keep := n.Tick != e.cursor ||
				!has && !(lane == 0 || n.Lane == 0) ||
				has && n.Lane != lane
			if keep {
				out = append(out, n)
			}
		}
		if !has {
			out = append(out, note{Tick: e.cursor, Len: length, Lane: lane})
		}
		e.putNotes(out, force)
	})
	e.sub = -1
	if has {
		e.sayHere("Removed " + FretNames[lane] + ",")
		return
	}
	e.sayHere("")
}

// sustain changes the length of the chord (or the picked note) at the cursor by steps of the grid;
// steps 0 removes the sustain.
func (e *Editor) sustain(steps int) {
	ns, force := e.getNotes()
	lane := e.subLane()
	cur := -1
	for _, n := range ns {
		if n.Tick == e.cursor && (lane < 0 || n.Lane == lane) {
			cur = max(cur, n.Len)
		}
	}
	if cur < 0 {
		e.say("No note here")
		return
	}
	cut, step := e.cutoff(), e.gridStep()
	if cur < cut {
		cur = 0
	}
	nl := 0
	if steps != 0 {
		nl = cur + steps*step
		if steps > 0 && nl < cut {
			nl = (cut + step - 1) / step * step
		}
		if nl < cut {
			nl = 0
		}
	}
	e.change("sustain", func() {
		for i := range ns {
			if ns[i].Tick == e.cursor && (lane < 0 || ns[i].Lane == lane) {
				ns[i].Len = nl
			}
		}
		e.putNotes(ns, force)
	})
	b := e.bars[barAt(e.bars, e.cursor)]
	if nl == 0 {
		e.say("No sustain")
	} else {
		e.say("Sustain " + lengthText(nl, b.BeatLen))
	}
}

var forceNames = map[song.Force]string{song.Natural: "natural", song.ForceHopo: "forced hopo", song.ForceStrum: "forced strum", song.ForceTap: "tap"}

// cycleForce steps the chord at the cursor (or every selected chord) through natural, forced HOPO,
// forced strum and tap.
func (e *Editor) cycleForce() {
	ns, force := e.getNotes()
	ticks := e.targetTicks()
	if len(ticks) == 0 {
		e.say("No note here")
		return
	}
	next := (force[ticks[0]] + 1) % 4
	e.change(forceNames[next], func() {
		for _, t := range ticks {
			force[t] = next
		}
		e.putNotes(ns, force)
	})
	text := forceNames[next]
	if next == song.Natural {
		if i := e.itemAt(e.cursor); i >= 0 {
			if strings.Contains(e.items[i].Desc, "hopo") {
				text += ", hopo"
			} else {
				text += ", strum"
			}
		}
	}
	if len(ticks) > 1 {
		text = fmt.Sprintf("%d chords %s", len(ticks), text)
	}
	e.say(text)
}

// deleteHere deletes the selection, else the picked note, else the chord at the cursor.
func (e *Editor) deleteHere() {
	if len(e.sel) == 0 && e.deleteMark() {
		return
	}
	ns, force := e.getNotes()
	if len(e.sel) > 0 {
		n := e.countIn(ns, e.sel)
		e.change(fmt.Sprintf("deleted %d notes", n), func() {
			var out []note
			for _, x := range ns {
				if !e.sel[x.Tick] {
					out = append(out, x)
				}
			}
			e.putNotes(out, force)
		})
		e.sel = map[int]bool{}
		e.say(fmt.Sprintf("Deleted %d notes", n))
		return
	}
	i := e.itemAt(e.cursor)
	if i < 0 {
		e.say("No note here")
		return
	}
	lane, name := e.subLane(), e.items[i].Desc
	if lane >= 0 {
		name = e.items[i].Subs[e.sub].Name
	}
	e.change("deleted "+name, func() {
		var out []note
		for _, x := range ns {
			if x.Tick != e.cursor || lane >= 0 && x.Lane != lane {
				out = append(out, x)
			}
		}
		e.putNotes(out, force)
	})
	e.sub = -1
	e.say("Deleted " + name)
}

// --- selection ---

func (e *Editor) countIn(ns []note, sel map[int]bool) int {
	c := 0
	for _, n := range ns {
		if sel[n.Tick] {
			c++
		}
	}
	return c
}

// targetTicks is the selected chords' ticks, or the chord at the cursor.
func (e *Editor) targetTicks() []int {
	var out []int
	if len(e.sel) > 0 {
		for t := range e.sel {
			out = append(out, t)
		}
		sort.Ints(out)
		return out
	}
	if e.itemAt(e.cursor) >= 0 {
		return []int{e.cursor}
	}
	return nil
}

func (e *Editor) toggleSelect() {
	if e.host.Playing() {
		e.stopHere()
		return
	}
	if e.itemAt(e.cursor) < 0 {
		e.say("No note here")
		return
	}
	if e.sel[e.cursor] {
		delete(e.sel, e.cursor)
		e.say("Unselected")
	} else {
		e.sel[e.cursor] = true
		e.say("Selected")
	}
}

func (e *Editor) extendSelect(dir int) {
	if i := e.itemAt(e.cursor); i >= 0 {
		e.sel[e.cursor] = true
	}
	var t int
	if dir > 0 {
		i := sort.Search(len(e.items), func(i int) bool { return e.items[i].Tick > e.cursor })
		if i >= len(e.items) {
			e.say("No more notes")
			return
		}
		t = e.items[i].Tick
	} else {
		i := sort.Search(len(e.items), func(i int) bool { return e.items[i].Tick >= e.cursor }) - 1
		if i < 0 {
			e.say("No earlier notes")
			return
		}
		t = e.items[i].Tick
	}
	e.sel[t] = true
	e.moveTo(t, "selected")
}

func (e *Editor) selectAll() {
	e.sel = map[int]bool{}
	for _, it := range e.items {
		e.sel[it.Tick] = true
	}
	e.say(fmt.Sprintf("Selected all %d", len(e.items)))
}

func (e *Editor) saySelection() {
	ticks := e.targetTicks()
	if len(e.sel) == 0 {
		e.say("Nothing selected")
		return
	}
	ns, _ := e.getNotes()
	e.lastBar = -1
	from := e.positionText(ticks[0], true)
	e.lastBar = -1
	to := e.positionText(ticks[len(ticks)-1], true)
	e.say(fmt.Sprintf("%d notes in %d chords, %s to %s", e.countIn(ns, e.sel), len(ticks), from, to))
}

func (e *Editor) clearSelection() bool {
	if len(e.sel) == 0 {
		return false
	}
	e.sel = map[int]bool{}
	e.say("Selection cleared")
	return true
}

// moveSelection moves the selected chords (or the chord at the cursor) by grid steps.
func (e *Editor) moveSelection(dir int) {
	ticks := e.targetTicks()
	if len(ticks) == 0 {
		e.say("No note here")
		return
	}
	d := dir * e.gridStep()
	if ticks[0]+d < 0 {
		e.say("Start")
		return
	}
	set := map[int]bool{}
	for _, t := range ticks {
		set[t] = true
	}
	ns, force := e.getNotes()
	e.change("moved", func() {
		var still, moved []note
		for _, n := range ns {
			if set[n.Tick] {
				n.Tick += d
				moved = append(moved, n)
			} else {
				still = append(still, n)
			}
		}
		nf := map[int]song.Force{}
		for k, v := range force {
			if !set[k] {
				nf[k] = v
			}
		}
		for k, v := range force {
			if set[k] {
				nf[k+d] = v
			}
		}
		e.putNotes(append(still, moved...), nf)
	})
	if len(e.sel) > 0 {
		ns := map[int]bool{}
		for t := range e.sel {
			ns[t+d] = true
		}
		e.sel = ns
	}
	e.cursor += d
	e.lastBar = -1
	word := "Later"
	if dir < 0 {
		word = "Earlier"
	}
	e.say(word + ", " + e.positionText(e.cursor, true))
}

// clip is the copied notes, with ticks from the first one.
type clip struct {
	part  string
	notes []note
	force map[int]song.Force
}

func (e *Editor) copySel(cut bool) {
	ticks := e.targetTicks()
	if len(ticks) == 0 {
		e.say("Nothing to copy")
		return
	}
	set := map[int]bool{}
	for _, t := range ticks {
		set[t] = true
	}
	ns, force := e.getNotes()
	c := &clip{part: e.kind(), force: map[int]song.Force{}}
	for _, n := range ns {
		if set[n.Tick] {
			n.Tick -= ticks[0]
			c.notes = append(c.notes, n)
		}
	}
	for k, v := range force {
		if set[k] {
			c.force[k-ticks[0]] = v
		}
	}
	e.clipboard = c
	if !cut {
		e.say(fmt.Sprintf("Copied %d notes", len(c.notes)))
		return
	}
	e.change(fmt.Sprintf("cut %d notes", len(c.notes)), func() {
		var out []note
		for _, n := range ns {
			if !set[n.Tick] {
				out = append(out, n)
			}
		}
		e.putNotes(out, force)
	})
	e.sel = map[int]bool{}
	e.say(fmt.Sprintf("Cut %d notes", len(c.notes)))
}

// kind is the current part's kind of notes, for pasting: five-fret, drums or pro keys.
func (e *Editor) kind() string {
	if e.isFive() {
		return "five"
	}
	if e.isVocal() {
		return "vocals"
	}
	return e.part
}

func (e *Editor) paste() {
	c := e.clipboard
	if c == nil || len(c.notes) == 0 {
		e.say("Nothing copied")
		return
	}
	if c.part != e.kind() {
		e.say("The copied notes are for another kind of part")
		return
	}
	ns, force := e.getNotes()
	e.change(fmt.Sprintf("pasted %d notes", len(c.notes)), func() {
		for _, n := range c.notes {
			n.Tick += e.cursor
			ns = append(ns, n)
		}
		for k, v := range c.force {
			force[k+e.cursor] = v
		}
		e.putNotes(ns, force)
	})
	e.sayHere(fmt.Sprintf("Pasted %d notes,", len(c.notes)))
}

// --- phrases and sections ---

// selRange is the selection's (or the cursor chord's) first tick and the end of its last chord.
func (e *Editor) selRange() (int, int, bool) {
	ticks := e.targetTicks()
	if len(ticks) == 0 {
		return 0, 0, false
	}
	ns, _ := e.getNotes()
	last := ticks[len(ticks)-1]
	end, next := last+1, -1
	for _, n := range ns {
		if n.Tick == last {
			end = max(end, n.Tick+n.Len)
		}
		if n.Tick > last && next < 0 {
			next = n.Tick
		}
	}
	if next >= 0 && end > next {
		end = next // the sustain's end, but never over the next chord
	}
	return ticks[0], end, true
}

// togglePhrase adds a phrase on the MIDI notes over the selection, or removes the ones that overlap
// it. vel is the phrase notes' velocity.
func (e *Editor) togglePhrase(name string, notes []int, vel int) {
	a, b, ok := e.selRange()
	if !ok {
		e.say("Select notes first, or put the cursor on a note")
		return
	}
	sp := e.spans(false)
	overlap := false
	if sp != nil {
		for _, s := range *sp {
			if s.Note == notes[0] && s.Start < b && s.End > a {
				overlap = true
			}
		}
	}
	if overlap {
		e.change("removed "+name, func() {
			sp := e.spans(true)
			var out []song.Span
			for _, s := range *sp {
				if containsInt(notes, s.Note) && s.Start < b && s.End > a {
					continue
				}
				out = append(out, s)
			}
			*sp = out
		})
		e.say("Removed " + name)
		return
	}
	e.change(name, func() {
		sp := e.spans(true)
		for _, n := range notes {
			*sp = append(*sp, song.Span{Start: a, End: b, Note: n, Vel: vel})
		}
	})
	ns, _ := e.getNotes()
	set := map[int]bool{}
	for _, n := range ns {
		if n.Tick >= a && n.Tick < b {
			set[n.Tick] = true
		}
	}
	word := "chords"
	if len(set) == 1 {
		word = "chord"
	}
	e.say(fmt.Sprintf("%s over %d %s", strings.ToUpper(name[:1])+name[1:], len(set), word))
}

// copyDifficulty copies this difficulty's notes to another one, replacing what it had.
func (e *Editor) copyDifficulty() {
	if e.isVocal() {
		e.say("Vocals have one difficulty")
		return
	}
	var names []string
	var diffs []int
	for d := 3; d >= 0; d-- {
		if d != e.diff {
			names = append(names, strings.Title(song.DiffNames[d]))
			diffs = append(diffs, d)
		}
	}
	i := e.host.Choose("Copy difficulty", fmt.Sprintf("Copy %s %s to:", song.DiffNames[e.diff], partName(e.part)), names)
	if i < 0 {
		return
	}
	to := diffs[i]
	ns, force := e.getNotes()
	e.change("copied to "+song.DiffNames[to], func() { e.putNotesOf(to, ns, force) })
	e.say(fmt.Sprintf("Copied %d notes to %s. D moves there", len(ns), song.DiffNames[to]))
}
