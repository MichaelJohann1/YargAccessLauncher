// Package song is the chart editor's editable song: the tempo map, the five-fret, drums and pro keys
// parts as notes the editor can change, and everything else in the chart kept as it was read, so a
// saved notes.mid loses nothing the editor doesn't understand.
//
// The MIDI layout follows YARG.Core's MidReader, checked 2026-12-14:
//   - five-fret (PART GUITAR, PART BASS, ...): per difficulty green..orange at 60/72/84/96 + 0..4,
//     the open note one below when the track has the ENHANCED_OPENS text event (read where it stands,
//     so it is written first), +5 forced HOPO and +6 forced strum over [start, end - 1], 104 tap on
//     every difficulty, Phase Shift SysEx open (code 1) and tap (code 4) per difficulty. Solo 103,
//     star power 116, big rock ending 120, tremolo 126 and trill 127 (Expert, and Hard at velocity
//     41-50), versus 105 / 106.
//   - drums (PART DRUMS): kick..five-lane green at base + 0..5, the Expert+ kick at base - 1 on every
//     difficulty. Yellow, blue and green are cymbals unless a tom marker 110 / 111 / 112 covers them.
//     Ghost (velocity 1) and accent (127) only with ENABLE_CHART_DYNAMICS, never on the kick. Fills
//     120-124, solo 103, star power 116, rolls 126 / 127 as on five-fret.
//   - pro keys (PART REAL_KEYS_E/M/H/X): keys 48..72, range shifts 0/2/4/5/7/9, solo 115, star 116,
//     big rock ending 120, glissando 126, trill 127.
//   - A track's first event is skipped by the reader: it must be the track name.
package song

import (
	"sort"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// Resolution is the ticks per beat of new projects.
const Resolution = 480

// Difficulties, easy to expert, index the Diffs arrays.
const (
	Easy = iota
	Medium
	Hard
	Expert
)

// DiffNames is each difficulty's name, easy to expert.
var DiffNames = [4]string{"easy", "medium", "hard", "expert"}

// MidiBase is each difficulty's first MIDI note (green, or the kick).
var MidiBase = [4]int{60, 72, 84, 96}

// MIDI phrase notes.
const (
	NoteSolo     = 103
	NoteTap      = 104
	NoteVersus1  = 105
	NoteVersus2  = 106
	NoteFlam     = 109
	NoteStar     = 116
	NoteBRE      = 120 // big rock ending (fill 1 on drums, BRE on five-fret and pro keys)
	NoteFill1    = 120
	NoteFill5    = 124
	NoteTremolo  = 126 // drum roll; pro keys glissando
	NoteTrill    = 127 // drum special roll (swell); pro keys trill
	NoteKeysSolo = 115
	NoteTomFirst = 110 // 110 yellow, 111 blue, 112 green
)

// FiveFretTracks is the five-fret parts in order: part key and MIDI track name.
var FiveFretTracks = []struct{ Key, Track string }{
	{"guitar", "PART GUITAR"}, {"guitarcoop", "PART GUITAR COOP"}, {"rhythm", "PART RHYTHM"},
	{"bass", "PART BASS"}, {"keys", "PART KEYS"},
}

// ProKeysTracks is each difficulty's pro keys track, easy to expert.
var ProKeysTracks = [4]string{"PART REAL_KEYS_E", "PART REAL_KEYS_M", "PART REAL_KEYS_H", "PART REAL_KEYS_X"}

// Tempo is a tempo change: microseconds per beat from a tick.
type Tempo struct{ Tick, US int }

// Sig is a time signature from a tick. Den is the note value (4 for x/4).
type Sig struct{ Tick, Num, Den int }

// Span is a held MIDI note: a phrase marker, or a note the editor keeps without modelling.
type Span struct{ Start, End, Note, Vel, Chan int }

// Extras is what a modelled track holds besides its notes: phrase and other notes, text and other
// meta events, SysEx and other channel messages, all written back as they were.
type Extras struct {
	Spans  []Span
	Events []Event
}

// SpansOf is the spans on one MIDI note, in start order.
func (x *Extras) SpansOf(note int) []Span {
	var out []Span
	for _, s := range x.Spans {
		if s.Note == note {
			out = append(out, s)
		}
	}
	return out
}

// Gem is one fret, pad or key: lane, start tick and length in ticks (the MIDI note's length; YARG
// treats lengths under its sustain cutoff as no sustain).
type Gem struct{ Tick, Len, Lane int }

// Force is how a five-fret chord is played when it isn't left to the HOPO rules.
type Force int

const (
	Natural Force = iota
	ForceHopo
	ForceStrum
	ForceTap
)

// FiveDiff is one difficulty of a five-fret part. Lanes: 0 open, 1..5 green..orange. Force is by
// chord tick; a chord missing from it is natural.
type FiveDiff struct {
	Gems  []Gem
	Force map[int]Force
}

// FiveTrack is a five-fret part.
type FiveTrack struct {
	Name  string
	Diffs [4]*FiveDiff
	Extras
}

// Drum pads. On four-lane, PadGreen is green; on five-lane PadGreen is orange and PadFive is green.
const (
	PadKick = iota
	PadRed
	PadYellow
	PadBlue
	PadGreen
	PadFive
	PadKick2 // the Expert+ double kick
)

// Dynamics of a drum hit.
const (
	DynNormal = iota
	DynGhost
	DynAccent
)

// DrumHit is one pad hit. Tom applies to yellow, blue and green (they are cymbals otherwise).
type DrumHit struct {
	Tick, Len, Pad int
	Dyn            int
	Tom            bool
}

// DrumTrack is the drums part.
type DrumTrack struct {
	Name  string
	Diffs [4][]DrumHit
	Extras
}

// KeysTrack is one difficulty of pro keys. Lanes 0..24 are C3..C5 (MIDI 48..72).
type KeysTrack struct {
	Name  string
	Notes []Gem
	Extras
}

// Song is a chart being edited.
type Song struct {
	Res    int
	Tempos []Tempo
	Sigs   []Sig
	// TempoExtras is the tempo track's other events (its name, key signatures, text).
	TempoExtras []Event
	// Events is the EVENTS track's events (sections, [music_start], [end], ...), in tick order.
	Events []Event
	Five   map[string]*FiveTrack
	Drums  *DrumTrack
	Keys   [4]*KeysTrack
	// Vocals is PART VOCALS and the harmonies by key (vocals, harm1, harm2, harm3).
	Vocals map[string]*VocalTrack
	// Other is every other track (venue, animations, ...), written back unchanged.
	Other []RawTrack
	// HadBeat is whether the source had a BEAT track (one is always written).
	HadBeat bool
	Ini     *Ini
}

// New is an empty song at 120 BPM in 4/4.
func New() *Song {
	return &Song{Res: Resolution, Tempos: []Tempo{{0, 500000}}, Sigs: []Sig{{0, 4, 4}},
		Five: map[string]*FiveTrack{}, Vocals: map[string]*VocalTrack{}, Ini: &Ini{}}
}

// TempoMap is the song's tempo map in chartfile's form (seconds, beats, bars).
func (s *Song) TempoMap() *chartfile.TempoMap {
	m := &chartfile.TempoMap{Resolution: s.Res}
	for _, t := range s.Tempos {
		m.Tempos = append(m.Tempos, chartfile.Tempo{Tick: t.Tick, US: t.US})
	}
	for _, g := range s.Sigs {
		m.Signatures = append(m.Signatures, chartfile.Signature{Tick: g.Tick, Num: g.Num, Den: g.Den})
	}
	m.Finish()
	return m
}

// Sections is the EVENTS track's sections: [section name] or [prc_name].
func (s *Song) Sections() []Section {
	var out []Section
	for _, e := range s.Events {
		if !e.isText() {
			continue
		}
		if name, ok := SectionName(string(e.Data)); ok {
			out = append(out, Section{e.Tick, name})
		}
	}
	return out
}

// Section is a named section.
type Section struct {
	Tick int
	Name string
}

// SectionName is the name in a section event, with underscores as spaces.
func SectionName(text string) (string, bool) {
	t := strings.TrimSpace(text)
	t = strings.TrimSuffix(strings.TrimPrefix(t, "["), "]")
	for _, p := range []string{"section ", "prc_"} {
		if strings.HasPrefix(t, p) {
			return strings.TrimSpace(strings.ReplaceAll(t[len(p):], "_", " ")), true
		}
	}
	return "", false
}

// LastTick is the last tick anything in the song reaches.
func (s *Song) LastTick() int {
	last := 0
	see := func(t int) { last = max(last, t) }
	for _, e := range s.Events {
		see(e.Tick)
	}
	for _, t := range s.Five {
		for _, d := range t.Diffs {
			if d != nil {
				for _, g := range d.Gems {
					see(g.Tick + g.Len)
				}
			}
		}
		for _, sp := range t.Spans {
			see(sp.End)
		}
	}
	if s.Drums != nil {
		for _, d := range s.Drums.Diffs {
			for _, h := range d {
				see(h.Tick + h.Len)
			}
		}
		for _, sp := range s.Drums.Spans {
			see(sp.End)
		}
	}
	for _, k := range s.Keys {
		if k != nil {
			for _, g := range k.Notes {
				see(g.Tick + g.Len)
			}
		}
	}
	for _, v := range s.Vocals {
		for _, n := range v.Notes {
			see(n.Tick + n.Len)
		}
	}
	for _, o := range s.Other {
		for _, e := range o.Events {
			see(e.Tick)
		}
	}
	return last
}

// SortGems sorts gems by tick, then lane.
func SortGems(g []Gem) {
	sort.Slice(g, func(i, j int) bool {
		if g[i].Tick != g[j].Tick {
			return g[i].Tick < g[j].Tick
		}
		return g[i].Lane < g[j].Lane
	})
}

// SortHits sorts drum hits by tick, then pad.
func SortHits(h []DrumHit) {
	sort.Slice(h, func(i, j int) bool {
		if h[i].Tick != h[j].Tick {
			return h[i].Tick < h[j].Tick
		}
		return h[i].Pad < h[j].Pad
	})
}

// ChordTicks is the distinct ticks of sorted gems.
func ChordTicks(g []Gem) []int {
	var out []int
	for i, x := range g {
		if i == 0 || x.Tick != g[i-1].Tick {
			out = append(out, x.Tick)
		}
	}
	return out
}
