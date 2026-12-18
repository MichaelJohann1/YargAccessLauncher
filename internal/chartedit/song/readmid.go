package song

import (
	"bytes"
	"sort"
	"strings"
)

// normText is a text event as YARG compares it: trimmed, brackets and the spaces inside them removed.
func normText(b []byte) string {
	t := strings.TrimSpace(string(b))
	if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
		t = strings.TrimSpace(t[1 : len(t)-1])
	}
	return t
}

// pairNotes pairs note ons with their offs, as YARG's MidReader: a second on for a note already held
// is ignored, an off with no on is ignored. Spans come in note-off order, the order YARG handles
// them in. rest is every event that isn't a note on or off.
func pairNotes(evs []Event) (spans []Span, rest []Event) {
	type key struct{ note, ch int }
	type held struct{ tick, vel int }
	open := map[key]held{}
	for _, e := range evs {
		switch {
		case e.isNoteOn():
			k := key{int(e.Data[0]), e.channel()}
			if _, ok := open[k]; !ok {
				open[k] = held{e.Tick, int(e.Data[1])}
			}
		case e.isNoteOff():
			k := key{int(e.Data[0]), e.channel()}
			if h, ok := open[k]; ok {
				delete(open, k)
				spans = append(spans, Span{Start: h.tick, End: e.Tick, Note: k.note, Vel: h.vel, Chan: k.ch})
			}
		default:
			rest = append(rest, e)
		}
	}
	return spans, rest
}

// psSysex is a Phase Shift phrase SysEx: 50 53 00 00 <difficulty or FF> <code> <1 start / 0 end> F7.
type psSysex struct {
	tick       int
	diff, code byte
	start      bool
}

func parsePS(e Event) (psSysex, bool) {
	d := e.Data
	if e.Status != 0xF0 || len(d) != 8 || !bytes.Equal(d[:4], []byte{'P', 'S', 0, 0}) {
		return psSysex{}, false
	}
	return psSysex{e.Tick, d[4], d[5], d[6] != 0}, true
}

// psRange is a paired Phase Shift phrase.
type psRange struct {
	start, end int
	diff, code byte
}

// takePS pulls the Phase Shift open (1) and tap (4) phrases out of rest.
func takePS(rest []Event) ([]psRange, []Event) {
	var out []psRange
	var keep []Event
	type key struct{ diff, code byte }
	open := map[key]int{}
	for _, e := range rest {
		p, ok := parsePS(e)
		if !ok || (p.code != 1 && p.code != 4) {
			keep = append(keep, e)
			continue
		}
		k := key{p.diff, p.code}
		if p.start {
			if _, held := open[k]; !held {
				open[k] = p.tick
			}
		} else if s, held := open[k]; held {
			delete(open, k)
			out = append(out, psRange{s, p.tick, p.diff, p.code})
		}
	}
	return out, keep
}

// takeText removes the text events equal to want and says whether there were any.
func takeText(rest []Event, want string) (bool, []Event) {
	found := false
	var keep []Event
	for _, e := range rest {
		if e.isText() && normText(e.Data) == want {
			found = true
			continue
		}
		keep = append(keep, e)
	}
	return found, keep
}

// body is a track's events after its name (YARG skips a track's first event).
func body(t RawTrack) []Event {
	if len(t.Events) > 0 && t.Events[0].Status == 0xFF && t.Events[0].Meta == 0x03 {
		return t.Events[1:]
	}
	return t.Events
}

// lastInclusive is the last tick a marker note covers, as YARG reads forcing and tom markers.
func lastInclusive(s Span) int {
	if s.End > s.Start {
		return s.End - 1
	}
	return s.Start
}

func readFive(t RawTrack) *FiveTrack {
	spans, rest := pairNotes(body(t))
	enhanced, rest := takeText(rest, "ENHANCED_OPENS")
	ps, rest := takePS(rest)
	tr := &FiveTrack{Name: t.Name}
	lane := map[int][2]int{} // MIDI note -> difficulty, lane
	for d := 0; d < 4; d++ {
		tr.Diffs[d] = &FiveDiff{Force: map[int]Force{}}
		for i := 0; i < 5; i++ {
			lane[MidiBase[d]+i] = [2]int{d, i + 1}
		}
		if enhanced {
			lane[MidiBase[d]-1] = [2]int{d, 0}
		}
	}
	isForce := func(n int) bool {
		if n == NoteTap {
			return true
		}
		for d := 0; d < 4; d++ {
			if n == MidiBase[d]+5 || n == MidiBase[d]+6 {
				return true
			}
		}
		return false
	}
	var forcing []Span
	seen := map[[3]int]bool{}
	for _, s := range spans {
		if dl, ok := lane[s.Note]; ok {
			k := [3]int{dl[0], s.Start, dl[1]}
			if !seen[k] {
				seen[k] = true
				tr.Diffs[dl[0]].Gems = append(tr.Diffs[dl[0]].Gems, Gem{Tick: s.Start, Len: s.End - s.Start, Lane: dl[1]})
			}
			continue
		}
		if isForce(s.Note) {
			forcing = append(forcing, s)
			continue
		}
		tr.Spans = append(tr.Spans, s)
	}
	tr.Events = rest
	for d := 0; d < 4; d++ {
		SortGems(tr.Diffs[d].Gems)
	}
	inDiff := func(p psRange, d int) bool { return p.diff == 0xFF || int(p.diff) == d }
	// Open SysEx: every note from start to end - 1 becomes open.
	for _, p := range ps {
		if p.code != 1 {
			continue
		}
		last := p.end
		if last > p.start {
			last--
		}
		for d := 0; d < 4; d++ {
			if !inDiff(p, d) {
				continue
			}
			g := tr.Diffs[d].Gems
			for i := range g {
				if g[i].Tick >= p.start && g[i].Tick <= last {
					g[i].Lane = 0
				}
			}
			tr.Diffs[d].Gems = dedupeGems(g)
		}
	}
	// Tap SysEx first (from start to end), then the markers in note-off order; a tap stays a tap.
	apply := func(d, first, last int, f Force) {
		fd := tr.Diffs[d]
		for _, tick := range ChordTicks(fd.Gems) {
			if tick < first || tick > last || fd.Force[tick] == ForceTap {
				continue
			}
			fd.Force[tick] = f
		}
	}
	for _, p := range ps {
		if p.code == 4 {
			for d := 0; d < 4; d++ {
				if inDiff(p, d) {
					apply(d, p.start, p.end, ForceTap)
				}
			}
		}
	}
	for _, s := range forcing {
		last := lastInclusive(s)
		if s.Note == NoteTap {
			for d := 0; d < 4; d++ {
				apply(d, s.Start, last, ForceTap)
			}
			continue
		}
		for d := 0; d < 4; d++ {
			switch s.Note {
			case MidiBase[d] + 5:
				apply(d, s.Start, last, ForceHopo)
			case MidiBase[d] + 6:
				apply(d, s.Start, last, ForceStrum)
			}
		}
	}
	return tr
}

// dedupeGems sorts gems and keeps the first of each tick and lane.
func dedupeGems(g []Gem) []Gem {
	SortGems(g)
	out := g[:0]
	for i, x := range g {
		if i > 0 && x.Tick == g[i-1].Tick && x.Lane == g[i-1].Lane {
			continue
		}
		out = append(out, x)
	}
	return out
}

func readDrums(t RawTrack) *DrumTrack {
	spans, rest := pairNotes(body(t))
	dynamics, rest := takeText(rest, "ENABLE_CHART_DYNAMICS")
	tr := &DrumTrack{Name: t.Name, Extras: Extras{Events: rest}}
	pad := map[int][2]int{}
	for d := 0; d < 4; d++ {
		for i := 0; i <= 5; i++ {
			pad[MidiBase[d]+i] = [2]int{d, i}
		}
		pad[MidiBase[d]-1] = [2]int{d, PadKick2}
	}
	var toms []Span
	seen := map[[3]int]bool{}
	for _, s := range spans {
		if dp, ok := pad[s.Note]; ok {
			k := [3]int{dp[0], s.Start, dp[1]}
			if seen[k] {
				continue
			}
			seen[k] = true
			h := DrumHit{Tick: s.Start, Len: s.End - s.Start, Pad: dp[1]}
			if dynamics && h.Pad != PadKick && h.Pad != PadKick2 {
				switch s.Vel {
				case 1:
					h.Dyn = DynGhost
				case 127:
					h.Dyn = DynAccent
				}
			}
			tr.Diffs[dp[0]] = append(tr.Diffs[dp[0]], h)
			continue
		}
		if s.Note >= NoteTomFirst && s.Note <= NoteTomFirst+2 {
			toms = append(toms, s)
			continue
		}
		tr.Spans = append(tr.Spans, s)
	}
	for d := 0; d < 4; d++ {
		hits := tr.Diffs[d]
		SortHits(hits)
		for i := range hits {
			for _, s := range toms {
				if hits[i].Pad == s.Note-NoteTomFirst+PadYellow && hits[i].Tick >= s.Start && hits[i].Tick <= lastInclusive(s) {
					hits[i].Tom = true
				}
			}
		}
	}
	return tr
}

func readKeys(t RawTrack) *KeysTrack {
	spans, rest := pairNotes(body(t))
	tr := &KeysTrack{Name: t.Name, Extras: Extras{Events: rest}}
	seen := map[[2]int]bool{}
	for _, s := range spans {
		if s.Note >= 48 && s.Note <= 72 {
			k := [2]int{s.Start, s.Note}
			if !seen[k] {
				seen[k] = true
				tr.Notes = append(tr.Notes, Gem{Tick: s.Start, Len: s.End - s.Start, Lane: s.Note - 48})
			}
			continue
		}
		tr.Spans = append(tr.Spans, s)
	}
	SortGems(tr.Notes)
	return tr
}

// ReadMidi reads a notes.mid into an editable song. ini may be nil.
func ReadMidi(data []byte, ini *Ini) (*Song, error) {
	division, tracks, err := readSMF(data)
	if err != nil {
		return nil, err
	}
	s := &Song{Res: division, Five: map[string]*FiveTrack{}, Vocals: map[string]*VocalTrack{}, Ini: ini}
	if s.Ini == nil {
		s.Ini = &Ini{}
	}
	for i, t := range tracks {
		if i == 0 {
			for _, e := range t.Events {
				switch {
				case e.Status == 0xFF && e.Meta == 0x51 && len(e.Data) == 3:
					us := int(e.Data[0])<<16 | int(e.Data[1])<<8 | int(e.Data[2])
					if us > 0 {
						s.Tempos = append(s.Tempos, Tempo{e.Tick, us})
					}
				case e.Status == 0xFF && e.Meta == 0x58 && len(e.Data) >= 2:
					s.Sigs = append(s.Sigs, Sig{e.Tick, int(e.Data[0]), 1 << min(int(e.Data[1]), 30)})
				default:
					s.TempoExtras = append(s.TempoExtras, e)
				}
			}
			continue
		}
		name := strings.ToUpper(strings.TrimSpace(t.Name))
		switch {
		case name == "EVENTS" && s.Events == nil:
			s.Events = append([]Event{}, body(t)...)
		case name == "BEAT":
			s.HadBeat = true
		case (name == "PART DRUMS" || name == "PART DRUM") && s.Drums == nil:
			s.Drums = readDrums(t)
		default:
			if key := fiveKey(name); key != "" && s.Five[key] == nil {
				s.Five[key] = readFive(t)
				continue
			}
			if key := vocalKey(name); key != "" && s.Vocals[key] == nil {
				s.Vocals[key] = readVocals(t)
				continue
			}
			if d := keysDiff(name); d >= 0 && s.Keys[d] == nil {
				s.Keys[d] = readKeys(t)
				continue
			}
			s.Other = append(s.Other, t)
		}
	}
	s.normalizeTempo()
	return s, nil
}

func fiveKey(name string) string {
	if name == "T1 GEMS" {
		return "guitar"
	}
	for _, f := range FiveFretTracks {
		if f.Track == name {
			return f.Key
		}
	}
	return ""
}

func keysDiff(name string) int {
	for d, n := range ProKeysTracks {
		if n == name {
			return d
		}
	}
	return -1
}

// normalizeTempo sorts the tempo map and adds 120 BPM and 4/4 at tick 0 when missing.
func (s *Song) normalizeTempo() {
	sort.SliceStable(s.Tempos, func(i, j int) bool { return s.Tempos[i].Tick < s.Tempos[j].Tick })
	sort.SliceStable(s.Sigs, func(i, j int) bool { return s.Sigs[i].Tick < s.Sigs[j].Tick })
	if len(s.Tempos) == 0 || s.Tempos[0].Tick != 0 {
		s.Tempos = append([]Tempo{{0, 500000}}, s.Tempos...)
	}
	if len(s.Sigs) == 0 || s.Sigs[0].Tick != 0 {
		s.Sigs = append([]Sig{{0, 4, 4}}, s.Sigs...)
	}
}
