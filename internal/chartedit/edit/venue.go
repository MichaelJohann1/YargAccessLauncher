package edit

import (
	"fmt"
	"sort"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// Animations, camera cuts and lighting made from the notes, in the MIDI form YARG.Core reads
// (MidIOHelper, checked 2026-12-14):
//   - PART DRUMS notes 24-51: one animation per hit (kick 24, snare 26-29, hi-hat 30/31, ride 42/43,
//     crashes 34-39 and 44/45, toms 46-51), left or right hand, hard or soft.
//   - Five-fret notes 40-59: left hand positions 1-20 (59 is not used: with open notes it is Easy's
//     open note).
//   - Text [idle], [play] and [play_solo] on each part: the player resting, playing or soloing.
//   - VENUE text: camera cuts [coop_g_near] and so on, directed cuts [directed_guitar] on solos, and
//     lighting [lighting (chorus)].

// Drum animation notes: left hard, right hard, left soft, right soft.
type drumLimb struct {
	name                   string
	pos                    int // left to right around the kit
	lh, rh, lhSoft, rhSoft int
	defaultLeft            bool
}

var (
	animSnare = drumLimb{"snare", 1, 26, 27, 28, 29, true}
	animHat   = drumLimb{"hihat", 0, 30, 31, 30, 31, false}
	animRide  = drumLimb{"ride", 5, 43, 42, 43, 42, false}
	animCrash = drumLimb{"crash", 2, 34, 36, 35, 37, false}
	animTom1  = drumLimb{"tom1", 3, 46, 47, 46, 47, false}
	animTom2  = drumLimb{"tom2", 4, 48, 49, 48, 49, false}
	animFloor = drumLimb{"floor", 6, 50, 51, 50, 51, false}
)

const animKick = 24

// drumLimbOf is what a hit strikes on the kit.
func drumLimbOf(n note, kind string) drumLimb {
	switch {
	case n.Lane == song.PadRed:
		return animSnare
	case kind == chartfile.FIVE:
		switch n.Lane {
		case song.PadYellow:
			return animHat
		case song.PadBlue:
			return animTom2
		case song.PadGreen: // orange cymbal
			return animCrash
		}
		return animFloor
	case kind == chartfile.PRO:
		switch {
		case n.Lane == song.PadYellow && !n.Tom:
			return animHat
		case n.Lane == song.PadYellow:
			return animTom1
		case n.Lane == song.PadBlue && !n.Tom:
			return animRide
		case n.Lane == song.PadBlue:
			return animTom2
		case !n.Tom:
			return animCrash
		}
		return animFloor
	}
	switch n.Lane { // four-lane: no cymbal or tom said
	case song.PadYellow:
		return animHat
	case song.PadBlue:
		return animTom2
	}
	return animCrash
}

// drumAnimations is the animation notes for the Expert drums.
func drumAnimations(hits []song.DrumHit, kind string, res int) []song.Span {
	var out []song.Span
	add := func(t, n int) { out = append(out, song.Span{Start: t, End: t + max(1, res/8), Note: n, Vel: 100}) }
	ns := make([]note, 0, len(hits))
	for _, h := range hits {
		ns = append(ns, note{Tick: h.Tick, Lane: h.Pad, Dyn: h.Dyn, Tom: h.Tom})
	}
	sortNotes(ns)
	ticks, at := chords(ns)
	lastHand, lastLeft := -1<<30, false
	for _, t := range ticks {
		var hands []note
		for _, n := range at[t] {
			if n.Lane == song.PadKick || n.Lane == song.PadKick2 {
				add(t, animKick)
			} else {
				hands = append(hands, n)
			}
		}
		if len(hands) == 0 {
			continue
		}
		strike := func(n note, left bool) {
			l := drumLimbOf(n, kind)
			soft := n.Dyn == song.DynGhost
			switch {
			case left && soft:
				add(t, l.lhSoft)
			case left:
				add(t, l.lh)
			case soft:
				add(t, l.rhSoft)
			default:
				add(t, l.rh)
			}
		}
		if len(hands) == 1 {
			l := drumLimbOf(hands[0], kind)
			left := l.defaultLeft
			if t-lastHand <= res/4 { // a fast run: hands take turns
				left = !lastLeft
			}
			strike(hands[0], left)
			lastHand, lastLeft = t, left
			continue
		}
		// Two hands (more are left to the two that matter most): the snare in the left hand,
		// otherwise the hand nearer each drum.
		sort.SliceStable(hands, func(i, j int) bool { return drumRank(hands[i]) < drumRank(hands[j]) })
		hands = hands[:2]
		a, b := drumLimbOf(hands[0], kind), drumLimbOf(hands[1], kind)
		leftFirst := a.name == "snare" || b.name != "snare" && a.pos < b.pos
		strike(hands[0], leftFirst)
		strike(hands[1], !leftFirst)
		lastHand, lastLeft = t, !leftFirst
	}
	return out
}

// handPositions is the left hand positions for an Expert five-fret part: one per measure from the
// frets played there, higher up the neck in solos.
func handPositions(gems []song.Gem, bars []bar, solos []song.Span) []song.Span {
	var out []song.Span
	last := 0
	inSolo := func(t int) bool {
		for _, s := range solos {
			if t >= s.Start && t < s.End {
				return true
			}
		}
		return false
	}
	byBar := map[int][]song.Gem{}
	var order []int
	for _, g := range gems {
		b := barAt(bars, g.Tick)
		if len(byBar[b]) == 0 {
			order = append(order, b)
		}
		byBar[b] = append(byBar[b], g)
	}
	for _, b := range order {
		gs := byBar[b]
		low := map[int]int{} // chord tick -> lowest fret
		for _, g := range gs {
			if l, ok := low[g.Tick]; g.Lane > 0 && (!ok || g.Lane < l) {
				low[g.Tick] = g.Lane
			}
		}
		pos := 1
		if len(low) > 0 {
			sum := 0
			for _, l := range low {
				sum += l
			}
			avg := float64(sum) / float64(len(low))
			pos = 2 + int((avg-1)*3+0.5)
			if inSolo(gs[0].Tick) {
				pos += 4
			}
		}
		pos = min(19, max(1, pos))
		if pos != last {
			out = append(out, song.Span{Start: gs[0].Tick, End: gs[0].Tick + 60, Note: 39 + pos, Vel: 100})
			last = pos
		}
	}
	return out
}

var stateWords = map[string]bool{"idle": true, "idle_realtime": true, "idle_intense": true, "play": true,
	"play_solo": true, "intense": true, "mellow": true}

// playerStates is [idle], [play] and [play_solo] for a part whose notes are at ticks: playing from a
// beat before each stretch of notes, idle a beat after it (a rest of two measures or more ends a
// stretch).
func playerStates(ticks []int, solos []song.Span, res int) []song.Event {
	if len(ticks) == 0 {
		return nil
	}
	sort.Ints(ticks)
	type mark struct {
		tick int
		text string
	}
	marks := []mark{{0, "idle"}}
	rest := 8 * res
	start := ticks[0]
	for i, t := range ticks {
		if i+1 < len(ticks) && ticks[i+1]-t < rest {
			continue
		}
		marks = append(marks, mark{max(0, start-res), "play"}, mark{t + res, "idle"})
		if i+1 < len(ticks) {
			start = ticks[i+1]
		}
	}
	for _, s := range solos {
		marks = append(marks, mark{s.Start, "play_solo"}, mark{s.End, "play"})
	}
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].tick < marks[j].tick })
	var out []song.Event
	cur := ""
	for _, m := range marks {
		if m.text == cur {
			continue
		}
		ev := song.TextEvent(m.tick, "["+m.text+"]")
		if n := len(out); n > 0 && out[n-1].Tick == m.tick {
			out[n-1] = ev // a later state at the same tick wins
		} else {
			out = append(out, ev)
		}
		cur = m.text
	}
	return out
}

// withoutStates drops a track's [idle] / [play] events.
func withoutStates(evs []song.Event) ([]song.Event, bool) {
	var out []song.Event
	had := false
	for _, e := range evs {
		if e.IsText() && stateWords[e.Text()] {
			had = true
			continue
		}
		out = append(out, e)
	}
	return out, had
}

// withoutNotes drops spans on notes lo..hi.
func withoutNotes(spans []song.Span, lo, hi int) ([]song.Span, bool) {
	var out []song.Span
	had := false
	for _, s := range spans {
		if s.Note >= lo && s.Note <= hi {
			had = true
			continue
		}
		out = append(out, s)
	}
	return out, had
}

// player is one band member for the camera: its letter in camera cut names and when it plays.
type player struct {
	letter string
	ticks  []int
	solos  []song.Span
}

func (p *player) plays(a, b int) int {
	i := sort.SearchInts(p.ticks, a)
	j := sort.SearchInts(p.ticks, b)
	return j - i
}

func chordTicksOf(ticks []int) []int {
	sort.Ints(ticks)
	return uniq(ticks)
}

func uniq(a []int) []int {
	var out []int
	for i, x := range a {
		if i == 0 || x != a[i-1] {
			out = append(out, x)
		}
	}
	return out
}

// players is who is in the band for the camera, from the parts with Expert notes.
func (e *Editor) players() []*player {
	s := e.Song
	g, b, k := &player{letter: "g"}, &player{letter: "b"}, &player{letter: "k"}
	d, v := &player{letter: "d"}, &player{letter: "v"}
	for key, t := range s.Five {
		if t == nil || t.Diffs[song.Expert] == nil {
			continue
		}
		p := g
		switch key {
		case "bass", "rhythm":
			p = b
		case "keys":
			p = k
		}
		for _, x := range t.Diffs[song.Expert].Gems {
			p.ticks = append(p.ticks, x.Tick)
		}
		p.solos = append(p.solos, t.SpansOf(song.NoteSolo)...)
	}
	if s.Drums != nil {
		for _, h := range s.Drums.Diffs[song.Expert] {
			d.ticks = append(d.ticks, h.Tick)
		}
		d.solos = s.Drums.SpansOf(song.NoteSolo)
	}
	if x := s.Keys[song.Expert]; x != nil {
		for _, n := range x.Notes {
			k.ticks = append(k.ticks, n.Tick)
		}
		k.solos = append(k.solos, x.SpansOf(song.NoteKeysSolo)...)
	}
	if t := s.Vocals["vocals"]; t != nil {
		for _, n := range t.Notes {
			v.ticks = append(v.ticks, n.Tick)
		}
	}
	var out []*player
	for _, p := range []*player{g, b, d, k, v} {
		if len(p.ticks) > 0 {
			p.ticks = chordTicksOf(p.ticks)
			out = append(out, p)
		}
	}
	return out
}

// lightingFor is the lighting for a section by its name.
func lightingFor(name string, i int) string {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "intro"):
		return "intro"
	case strings.Contains(n, "pre"):
		return "loop_warm"
	case strings.Contains(n, "chorus"):
		return "chorus"
	case strings.Contains(n, "verse"):
		return "verse"
	case strings.Contains(n, "solo"):
		return "sweep"
	case strings.Contains(n, "bridge"):
		return "harmony"
	case strings.Contains(n, "breakdown"):
		return "stomp"
	case strings.Contains(n, "outro"), strings.Contains(n, "ending"):
		return "silhouettes"
	}
	if i%2 == 0 {
		return "loop_warm"
	}
	return "loop_cool"
}

// venueEvents is the camera cuts and lighting for the song.
func (e *Editor) venueEvents(players []*player) (cuts, lights []song.Event) {
	sections := e.Song.Sections()
	if len(sections) == 0 {
		lights = append(lights, song.TextEvent(0, "[lighting (loop_warm)]"))
	}
	for i, s := range sections {
		lights = append(lights, song.TextEvent(s.Tick, fmt.Sprintf("[lighting (%s)]", lightingFor(s.Name, i))))
	}
	if len(players) == 0 {
		return
	}
	first, last := 1<<62, 0
	for _, p := range players {
		first, last = min(first, p.ticks[0]), max(last, p.ticks[len(p.ticks)-1])
	}
	cuts = append(cuts, song.TextEvent(0, "[coop_all_far]"))
	// Directed cuts on solos; plain cuts stay out of them.
	type solo struct {
		start, end int
		text       string
	}
	var solos []solo
	directed := map[string]string{"g": "[directed_guitar]", "b": "[directed_bass]", "d": "[directed_drums]", "k": "[coop_k_closeup_hand]"}
	for _, p := range players {
		for _, s := range p.solos {
			solos = append(solos, solo{s.Start, s.End, directed[p.letter]})
		}
	}
	inSolo := func(t int) bool {
		for _, s := range solos {
			if t >= s.start && t < s.end {
				return true
			}
		}
		return false
	}
	for _, s := range solos {
		cuts = append(cuts, song.TextEvent(s.start, s.text))
	}
	sectionAt := map[int]bool{}
	for _, s := range sections {
		sectionAt[barAt(e.bars, s.Tick)] = true
	}
	shots := []string{"near", "behind", "closeup"}
	n := 0
	for b := barAt(e.bars, first); b < len(e.bars) && e.bars[b].Tick <= last; {
		t := e.bars[b].Tick
		// Busy music cuts every two measures, quiet music every four; a section always cuts.
		span := 4
		end := t
		if b+2 < len(e.bars) {
			end = e.bars[b+2].Tick
		}
		count := 0
		for _, p := range players {
			count += p.plays(t, end)
		}
		if count >= 24 {
			span = 2
		}
		if !inSolo(t) {
			var active []*player
			for _, p := range players {
				if p.plays(t, end) > 0 {
					active = append(active, p)
				}
			}
			text := "[coop_all_near]"
			if n%4 == 3 || len(active) == 0 {
				text = []string{"[coop_all_far]", "[coop_all_behind]", "[coop_all_near]"}[n/4%3]
			} else {
				p := active[n%len(active)]
				shot := shots[n/len(active)%len(shots)]
				switch {
				case p.letter == "v" && shot == "closeup":
					text = "[coop_v_closeup]"
				case shot == "closeup" && count >= 24:
					text = "[coop_" + p.letter + "_closeup_hand]"
				case shot == "closeup":
					text = "[coop_" + p.letter + "_closeup_head]"
				default:
					text = "[coop_" + p.letter + "_" + shot + "]"
				}
			}
			cuts = append(cuts, song.TextEvent(t, text))
			n++
		}
		next := b + span
		for k := b + 1; k < b+span && k < len(e.bars); k++ {
			if sectionAt[k] {
				next = k
				break
			}
		}
		b = next
	}
	cuts = append(cuts, song.TextEvent(last, "[coop_all_far]"))
	return cuts, lights
}

// isVenueText says whether a VENUE event is a camera cut or lighting this generator makes.
func isVenueText(e song.Event) bool {
	if !e.IsText() {
		return false
	}
	t := e.Text()
	return strings.HasPrefix(t, "coop_") || strings.HasPrefix(t, "directed_") || strings.HasPrefix(t, "lighting")
}

// generateVenue makes the animations, player states, camera cuts and lighting.
func (e *Editor) generateVenue() {
	i := e.host.Choose("Animations and camera", "Make animations, camera cuts and lighting from the Expert notes:", []string{
		"Only where there are none yet",
		"Replace all of them",
	})
	if i < 0 {
		return
	}
	replace, wasDirty := i == 1, e.dirty
	s := e.Song
	res := s.Res
	var drums, hands, states, cuts, lights int
	e.change("animations and camera", func() {
		// Drums.
		if t := s.Drums; t != nil && len(t.Diffs[song.Expert]) > 0 {
			spans, had := withoutNotes(t.Spans, 24, 51)
			if replace || !had {
				a := drumAnimations(t.Diffs[song.Expert], e.drumKind(), res)
				t.Spans = append(spans, a...)
				drums += len(a)
			}
			evs, hadStates := withoutStates(t.Events)
			if replace || !hadStates {
				var ticks []int
				for _, h := range t.Diffs[song.Expert] {
					ticks = append(ticks, h.Tick)
				}
				st := playerStates(chordTicksOf(ticks), t.SpansOf(song.NoteSolo), res)
				t.Events = append(evs, st...)
				states += len(st)
			}
		}
		// Five-fret parts: hand positions (not keys) and player states.
		for key, t := range s.Five {
			if t == nil || t.Diffs[song.Expert] == nil || len(t.Diffs[song.Expert].Gems) == 0 {
				continue
			}
			gems := t.Diffs[song.Expert].Gems
			solos := t.SpansOf(song.NoteSolo)
			if key != "keys" {
				spans, had := withoutNotes(t.Spans, 40, 59)
				if replace || !had {
					h := handPositions(gems, e.bars, solos)
					t.Spans = append(spans, h...)
					hands += len(h)
				}
			}
			evs, hadStates := withoutStates(t.Events)
			if replace || !hadStates {
				var ticks []int
				for _, g := range gems {
					ticks = append(ticks, g.Tick)
				}
				st := playerStates(chordTicksOf(ticks), solos, res)
				t.Events = append(evs, st...)
				states += len(st)
			}
		}
		// The VENUE track.
		idx := -1
		for k, o := range s.Other {
			if o.Name == "VENUE" {
				idx = k
			}
		}
		var spans []song.Span
		var evs []song.Event
		had := false
		if idx >= 0 {
			var all []song.Event
			spans, all = song.TrackSpans(s.Other[idx])
			for _, ev := range all {
				if isVenueText(ev) {
					had = true
					continue
				}
				evs = append(evs, ev)
			}
		}
		if replace || !had {
			c, l := e.venueEvents(e.players())
			cuts, lights = len(c), len(l)
			tr := song.BuildTrack("VENUE", spans, append(append(evs, c...), l...))
			if idx >= 0 {
				s.Other[idx] = tr
			} else {
				s.Other = append(s.Other, tr)
			}
		}
	})
	if drums+hands+states+cuts+lights == 0 {
		e.undo, e.dirty = e.undo[:len(e.undo)-1], wasDirty
		e.say("Nothing made: every part already has them. Choose Replace all of them to make them again")
		return
	}
	e.say(fmt.Sprintf("Made %d drum animations, %d hand positions, %d player states, %d camera cuts and %d lighting changes",
		drums, hands, states, cuts, lights))
}
