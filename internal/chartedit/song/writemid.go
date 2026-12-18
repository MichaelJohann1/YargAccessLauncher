package song

import (
	"math/bits"
	"sort"
)

// gemVelocity is the velocity of a plain note.
const gemVelocity = 100

// emitter collects a track's notes as spans and its other events, then builds the events with
// overlapping notes of the same pitch cut where the next one starts.
type emitter struct {
	spans []Span
	evs   []Event
}

func (m *emitter) note(start, end, note, vel, ch int) {
	m.spans = append(m.spans, Span{Start: start, End: end, Note: note, Vel: vel, Chan: ch})
}

func (m *emitter) build(name string) []Event {
	sort.SliceStable(m.spans, func(i, j int) bool {
		a, b := m.spans[i], m.spans[j]
		if a.Note != b.Note || a.Chan != b.Chan {
			if a.Note != b.Note {
				return a.Note < b.Note
			}
			return a.Chan < b.Chan
		}
		return a.Start < b.Start
	})
	out := []Event{nameEvent(name)}
	for i, s := range m.spans {
		end := max(s.End, s.Start+1)
		if i+1 < len(m.spans) {
			n := m.spans[i+1]
			if n.Note == s.Note && n.Chan == s.Chan {
				if n.Start == s.Start {
					continue // the same note twice: keep the later copy
				}
				end = min(end, n.Start)
			}
		}
		out = append(out, noteEvents(s.Start, end, s.Note, s.Vel, s.Chan)...)
	}
	out = append(out, m.evs...)
	sortEvents(out)
	return out
}

func (m *emitter) extras(x Extras) {
	for _, s := range x.Spans {
		m.note(s.Start, s.End, s.Note, s.Vel, s.Chan)
	}
	m.evs = append(m.evs, x.Events...)
}

// runs splits sorted ticks into runs where keep is true, as [first, last] pairs.
func runs(ticks []int, keep func(int) bool) [][2]int {
	var out [][2]int
	open := false
	for _, t := range ticks {
		if keep(t) {
			if open {
				out[len(out)-1][1] = t
			} else {
				out = append(out, [2]int{t, t})
				open = true
			}
		} else {
			open = false
		}
	}
	return out
}

func psEvent(tick, diff, code int, start bool) Event {
	v := byte(0)
	if start {
		v = 1
	}
	return Event{Tick: tick, Status: 0xF0, Data: []byte{'P', 'S', 0, 0, byte(diff), byte(code), v, 0xF7}}
}

func writeFive(t *FiveTrack) []Event {
	m := &emitter{}
	hasOpen := false
	var all []int
	for d, fd := range t.Diffs {
		if fd == nil {
			continue
		}
		for _, g := range fd.Gems {
			note := MidiBase[d] + g.Lane - 1
			if g.Lane == 0 {
				hasOpen = true
			}
			m.note(g.Tick, g.Tick+g.Len, note, gemVelocity, 0)
		}
		ticks := ChordTicks(fd.Gems)
		all = append(all, ticks...)
		for _, r := range runs(ticks, func(tk int) bool { return fd.Force[tk] == ForceHopo }) {
			m.note(r[0], r[1]+1, MidiBase[d]+5, gemVelocity, 0)
		}
		for _, r := range runs(ticks, func(tk int) bool { return fd.Force[tk] == ForceStrum }) {
			m.note(r[0], r[1]+1, MidiBase[d]+6, gemVelocity, 0)
		}
	}
	if hasOpen {
		m.evs = append(m.evs, textEvent(0, "[ENHANCED_OPENS]"))
	}
	// Taps: note 104 where every difficulty with a chord there taps it, SysEx for the rest.
	sort.Ints(all)
	all = uniq(all)
	chordAt := func(d, tick int) bool {
		g := t.Diffs[d].Gems
		i := sort.Search(len(g), func(i int) bool { return g[i].Tick >= tick })
		return i < len(g) && g[i].Tick == tick
	}
	allTap := func(tick int) bool {
		any := false
		for d, fd := range t.Diffs {
			if fd == nil || !chordAt(d, tick) {
				continue
			}
			if fd.Force[tick] != ForceTap {
				return false
			}
			any = true
		}
		return any
	}
	for _, r := range runs(all, allTap) {
		m.note(r[0], r[1]+1, NoteTap, gemVelocity, 0)
	}
	for d, fd := range t.Diffs {
		if fd == nil {
			continue
		}
		for _, r := range runs(ChordTicks(fd.Gems), func(tk int) bool { return fd.Force[tk] == ForceTap && !allTap(tk) }) {
			m.evs = append(m.evs, psEvent(r[0], d, 4, true), psEvent(r[1], d, 4, false))
		}
	}
	m.extras(t.Extras)
	return m.build(t.Name)
}

func uniq(a []int) []int {
	out := a[:0]
	for i, x := range a {
		if i == 0 || x != a[i-1] {
			out = append(out, x)
		}
	}
	return out
}

func writeDrums(t *DrumTrack) []Event {
	m := &emitter{}
	dynamics := false
	tom := map[int]map[int]bool{} // pad -> tick -> tom (any difficulty)
	cym := map[int]map[int]bool{}
	for d, hits := range t.Diffs {
		for _, h := range hits {
			note := MidiBase[d] + h.Pad
			if h.Pad == PadKick2 {
				note = MidiBase[d] - 1
			}
			vel := gemVelocity
			if h.Pad != PadKick && h.Pad != PadKick2 {
				switch h.Dyn {
				case DynGhost:
					vel, dynamics = 1, true
				case DynAccent:
					vel, dynamics = 127, true
				}
			}
			m.note(h.Tick, h.Tick+h.Len, note, vel, 0)
			if h.Pad >= PadYellow && h.Pad <= PadGreen {
				set := cym
				if h.Tom {
					set = tom
				}
				if set[h.Pad] == nil {
					set[h.Pad] = map[int]bool{}
				}
				set[h.Pad][h.Tick] = true
			}
		}
	}
	if dynamics {
		m.evs = append(m.evs, textEvent(0, "[ENABLE_CHART_DYNAMICS]"))
	}
	for pad := PadYellow; pad <= PadGreen; pad++ {
		var ticks []int
		for tk := range tom[pad] {
			ticks = append(ticks, tk)
		}
		for tk := range cym[pad] {
			if !tom[pad][tk] {
				ticks = append(ticks, tk)
			}
		}
		sort.Ints(ticks)
		for _, r := range runs(ticks, func(tk int) bool { return tom[pad][tk] }) {
			m.note(r[0], r[1]+1, NoteTomFirst+pad-PadYellow, gemVelocity, 0)
		}
	}
	m.extras(t.Extras)
	return m.build(t.Name)
}

func writeKeys(t *KeysTrack) []Event {
	m := &emitter{}
	for _, g := range t.Notes {
		m.note(g.Tick, g.Tick+g.Len, 48+g.Lane, gemVelocity, 0)
	}
	m.extras(t.Extras)
	return m.build(t.Name)
}

func (s *Song) tempoTrack() []Event {
	var out []Event
	hasName := false
	for _, e := range s.TempoExtras {
		if e.Status == 0xFF && e.Meta == 0x03 {
			hasName = true
		}
	}
	if !hasName {
		out = append(out, nameEvent(s.Ini.Get("name")))
	}
	out = append(out, s.TempoExtras...)
	for _, t := range s.Tempos {
		out = append(out, Event{Tick: t.Tick, Status: 0xFF, Meta: 0x51,
			Data: []byte{byte(t.US >> 16), byte(t.US >> 8), byte(t.US)}})
	}
	for _, g := range s.Sigs {
		den := max(g.Den, 1)
		out = append(out, Event{Tick: g.Tick, Status: 0xFF, Meta: 0x58,
			Data: []byte{byte(g.Num), byte(bits.Len(uint(den)) - 1), 24, 8}})
	}
	sortEvents(out)
	return out
}

// beatTrack is the BEAT track from the time signatures: 12 on each bar's first beat, 13 on the
// others, up to the bar after the song's last tick.
func (s *Song) beatTrack() []Event {
	m := &emitter{}
	end := s.LastTick()
	for k, g := range s.Sigs {
		stop := -1
		if k+1 < len(s.Sigs) {
			stop = s.Sigs[k+1].Tick
		}
		step := max(1, s.Res*4/max(g.Den, 1))
		num := max(1, g.Num)
		more := func(n, t int) bool {
			if stop >= 0 {
				return t < stop
			}
			return t <= end || n%num != 0 // the last signature runs to the end of the song's last bar
		}
		for n, t := 0, g.Tick; more(n, t); n, t = n+1, t+step {
			note := 13
			if n%num == 0 {
				note = 12
			}
			m.note(t, t+max(1, step/4), note, gemVelocity, 0)
		}
	}
	return m.build("BEAT")
}

// MIDI is the song as a notes.mid.
func (s *Song) MIDI() []byte {
	tracks := [][]Event{s.tempoTrack()}
	for _, f := range FiveFretTracks {
		if t := s.Five[f.Key]; t != nil {
			if t.Name == "" {
				t.Name = f.Track
			}
			tracks = append(tracks, writeFive(t))
		}
	}
	if s.Drums != nil {
		if s.Drums.Name == "" {
			s.Drums.Name = "PART DRUMS"
		}
		tracks = append(tracks, writeDrums(s.Drums))
	}
	for d, k := range s.Keys {
		if k != nil {
			if k.Name == "" {
				k.Name = ProKeysTracks[d]
			}
			tracks = append(tracks, writeKeys(k))
		}
	}
	for _, v := range VocalTracks {
		if t := s.Vocals[v.Key]; t != nil {
			if t.Name == "" {
				t.Name = v.Track
			}
			tracks = append(tracks, writeVocals(t))
		}
	}
	for _, o := range s.Other {
		evs := o.Events
		if len(evs) == 0 || evs[0].Status != 0xFF || evs[0].Meta != 0x03 {
			evs = append([]Event{nameEvent(o.Name)}, evs...)
		}
		tracks = append(tracks, evs)
	}
	ev := append([]Event{nameEvent("EVENTS")}, s.Events...)
	sortEvents(ev)
	tracks = append(tracks, ev, s.beatTrack())
	return encodeSMF(s.Res, tracks)
}
