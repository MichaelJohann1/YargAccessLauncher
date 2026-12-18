package edit

import (
	"fmt"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// Drum editing. The note keys enter pads in note input; in play mode the number keys
// 1 to 6 are the pads in highway order: kick, red, yellow, blue, then green
// (four-lane) or orange and green (five-lane). Shift+1 is the Expert+ double kick.

// drumKeysText says which number key is which pad on the chart's drum type.
func (e *Editor) drumKeysText() string {
	switch e.drumKind() {
	case chartfile.FIVE:
		return "1 kick, 2 red, 3 yellow, 4 blue, 5 orange, 6 green"
	case chartfile.PRO:
		return "1 kick, 2 red, 3 yellow, 4 blue, 5 green; yellow, blue and green are cymbals or toms as charted"
	}
	return "1 kick, 2 red, 3 yellow, 4 blue, 5 green"
}

// drumTypes in the order Control Shift D steps through them.
var drumTypes = []struct{ kind, name string }{
	{chartfile.FOUR, "four-lane drums"}, {chartfile.PRO, "pro drums"}, {chartfile.FIVE, "five-lane drums"},
}

func drumTypeName(kind string) string {
	for _, t := range drumTypes {
		if t.kind == kind {
			return t.name
		}
	}
	return kind
}

// toggleDrum adds or removes a pad at the cursor.
func (e *Editor) toggleDrum(pad int) {
	kind := e.drumKind()
	if pad == song.PadFive && kind != chartfile.FIVE {
		e.say("6 is for five-lane drums. Control Shift D sets the drum type")
		return
	}
	ns, force := e.getNotes()
	has := false
	for _, n := range ns {
		if n.Tick == e.cursor && n.Lane == pad {
			has = true
		}
	}
	tom := false
	if kind == chartfile.PRO && pad >= song.PadYellow && pad <= song.PadGreen {
		tom = e.lastTom[pad]
	}
	name := padName(pad, tom, kind)
	label := "added " + name
	if has {
		label = "removed " + padName(pad, false, chartfile.FOUR)
	}
	e.change(label, func() {
		var out []note
		for _, n := range ns {
			if n.Tick != e.cursor || n.Lane != pad {
				out = append(out, n)
			}
		}
		if !has {
			out = append(out, note{Tick: e.cursor, Lane: pad, Tom: tom})
		}
		e.putNotes(out, force)
	})
	e.sub = -1
	if has {
		e.sayHere("Removed " + padName(pad, false, chartfile.FOUR) + ",")
		return
	}
	e.sayHere("")
}

// drumTargets is the notes C and V change: the pad picked with Up / Down, else every pad that ok
// accepts in the selected chords or the chord at the cursor. It returns their indexes in ns.
func (e *Editor) drumTargets(ns []note, ok func(note) bool) []int {
	var out []int
	if lane := e.subLane(); lane >= 0 {
		for i, n := range ns {
			if n.Tick == e.cursor && n.Lane == lane && ok(n) {
				out = append(out, i)
			}
		}
		return out
	}
	set := map[int]bool{}
	for _, t := range e.targetTicks() {
		set[t] = true
	}
	for i, n := range ns {
		if set[n.Tick] && ok(n) {
			out = append(out, i)
		}
	}
	return out
}

// toggleCymbal switches yellow, blue and green between cymbal and tom (pro drums).
func (e *Editor) toggleCymbal() {
	if e.drumKind() != chartfile.PRO {
		e.say("Only pro drums have cymbals and toms. Control Shift D sets the drum type")
		return
	}
	ns, force := e.getNotes()
	idx := e.drumTargets(ns, func(n note) bool { return n.Lane >= song.PadYellow && n.Lane <= song.PadGreen })
	if len(idx) == 0 {
		e.say("No yellow, blue or green here")
		return
	}
	tom := !ns[idx[0]].Tom
	word := "cymbal"
	if tom {
		word = "tom"
	}
	e.change(word, func() {
		for _, i := range idx {
			ns[i].Tom = tom
			e.lastTom[ns[i].Lane] = tom
		}
		e.putNotes(ns, force)
	})
	if len(idx) == 1 {
		e.say(padName(ns[idx[0]].Lane, tom, chartfile.PRO))
		if i := e.itemAt(ns[idx[0]].Tick); i >= 0 {
			e.audition(e.items[i].Time, e.items[i].Plays)
		}
		return
	}
	e.say(fmt.Sprintf("%d pads %s", len(idx), word))
}

var dynNames = []string{"normal", "ghost", "accent"}

// cycleDynamic steps pads through normal, ghost and accent. The kick has none.
func (e *Editor) cycleDynamic() {
	ns, force := e.getNotes()
	idx := e.drumTargets(ns, func(n note) bool { return n.Lane != song.PadKick && n.Lane != song.PadKick2 })
	if len(idx) == 0 {
		e.say("No pad here; the kick has no ghost or accent")
		return
	}
	dyn := (ns[idx[0]].Dyn + 1) % 3
	e.change(dynNames[dyn], func() {
		for _, i := range idx {
			ns[i].Dyn = dyn
		}
		e.putNotes(ns, force)
	})
	if len(idx) == 1 {
		i := e.itemAt(ns[idx[0]].Tick)
		e.say(dynNames[dyn])
		if i >= 0 {
			e.audition(e.items[i].Time, e.items[i].Plays)
		}
		return
	}
	e.say(fmt.Sprintf("%d pads %s", len(idx), dynNames[dyn]))
}

// setDrumType steps the drum part through four-lane, pro and five-lane.
func (e *Editor) setDrumType() {
	kind := e.drumKind()
	i := 0
	for k, t := range drumTypes {
		if t.kind == kind {
			i = k
		}
	}
	next := drumTypes[(i+1)%len(drumTypes)].kind
	if kind == chartfile.FIVE {
		for d := 0; d < 4; d++ {
			ns, _ := e.getNotesOf(d)
			for _, n := range ns {
				if n.Lane == song.PadFive {
					e.say("This chart has five-lane green notes. Delete them before changing the drum type")
					return
				}
			}
		}
	}
	e.change(drumTypeName(next), func() {
		ini := e.Song.Ini
		ini.Delete("five_lane_drums")
		ini.Delete("pro_drums")
		switch next {
		case chartfile.PRO:
			ini.Set("pro_drums", "True")
		case chartfile.FIVE:
			ini.Set("five_lane_drums", "True")
		}
		// Yellow, blue and green become toms in pro drums, as they sounded before; other types drop the
		// tom markers (YARG takes them as a sign of pro drums).
		for d := 0; d < 4; d++ {
			ns, force := e.getNotesOf(d)
			for i := range ns {
				ns[i].Tom = next == chartfile.PRO && ns[i].Lane >= song.PadYellow && ns[i].Lane <= song.PadGreen
			}
			e.putNotesOf(d, ns, force)
		}
	})
	text := drumTypeName(next)
	if next == chartfile.PRO {
		text += ". C switches cymbal and tom"
	}
	e.say(text)
}

// drumPhrase is F (fill), R (roll) and Shift R (special roll).
func (e *Editor) drumPhrase(name string, notes []int) {
	if e.part != "drums" {
		e.say("Only drums have " + name + "s")
		return
	}
	vel := 100
	if notes[0] >= song.NoteTremolo && e.diff == song.Hard {
		vel = 45 // lanes with velocity 41 to 50 also apply to Hard
	}
	e.togglePhrase(name, notes, vel)
}
