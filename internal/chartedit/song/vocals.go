package song

import (
	"sort"
	"strings"
)

// Vocals as YARG.Core's MidReader reads them (checked in the decompiled source):
//   - Notes 36 to 84 are sung pitches (C2 to C6); 96 is a percussion hit (97, not played, is kept as a
//     plain span).
//   - 105 and 106 are phrases (lines of lyrics, and the scoring phrases); 116 star power; 0 range
//     shift; 1 lyric shift.
//   - Every text event without brackets on a vocal track is a lyric at its tick. Symbols in lyrics: -
//     joins the next syllable, = a joined hyphen, + a pitch slide from the note before, # and ^
//     unpitched, $ hidden (harmonies).
//   - HARM2 and HARM3 take their scoring phrases and star power from HARM1. HARM2 keeps its own
//     phrases for showing lines; HARM3 shows HARM2's.

// MIDI notes on vocal tracks.
const (
	VocalLow    = 36
	VocalHigh   = 84
	NotePerc    = 96
	NotePhrase  = 105
	NotePhrase2 = 106
)

// VocalTracks is every vocal track the editor shows: key, track name.
var VocalTracks = []struct{ Key, Track string }{
	{"vocals", "PART VOCALS"}, {"harm1", "HARM1"}, {"harm2", "HARM2"}, {"harm3", "HARM3"},
}

// VNote is one sung syllable: Pitch 36..84, or NotePerc for a percussion hit. Lyric is the lyric as
// written, with its symbols.
type VNote struct {
	Tick, Len, Pitch int
	Lyric            string
	Vel              int  // the note's velocity, kept as read; 0 writes 100
	LyricMeta        byte // the lyric's meta event type (5 lyric, 1 text); 0 writes 5
}

// VocalTrack is PART VOCALS or a harmony.
type VocalTrack struct {
	Name  string
	Notes []VNote
	Extras
}

func vocalKey(name string) string {
	name = strings.TrimPrefix(name, "PART ")
	if name == "VOCALS" {
		return "vocals"
	}
	for _, v := range VocalTracks[1:] {
		if v.Track == name {
			return v.Key
		}
	}
	return ""
}

func isLyricEvent(e Event) bool {
	if !e.isText() {
		return false
	}
	t := strings.TrimSpace(string(e.Data))
	return t != "" && !strings.HasPrefix(t, "[")
}

// SortVNotes puts notes in tick order, lower pitch first.
func SortVNotes(ns []VNote) {
	sort.SliceStable(ns, func(i, j int) bool {
		if ns[i].Tick != ns[j].Tick {
			return ns[i].Tick < ns[j].Tick
		}
		return ns[i].Pitch < ns[j].Pitch
	})
}

func readVocals(t RawTrack) *VocalTrack {
	spans, rest := pairNotes(body(t))
	tr := &VocalTrack{Name: t.Name}
	for _, s := range spans {
		if s.Note >= VocalLow && s.Note <= VocalHigh || s.Note == NotePerc {
			tr.Notes = append(tr.Notes, VNote{Tick: s.Start, Len: s.End - s.Start, Pitch: s.Note, Vel: s.Vel})
			continue
		}
		tr.Spans = append(tr.Spans, s)
	}
	SortVNotes(tr.Notes)
	at := map[int]int{}
	for i := len(tr.Notes) - 1; i >= 0; i-- {
		at[tr.Notes[i].Tick] = i
	}
	for _, e := range rest {
		if isLyricEvent(e) {
			if i, ok := at[e.Tick]; ok && tr.Notes[i].LyricMeta == 0 {
				tr.Notes[i].Lyric, tr.Notes[i].LyricMeta = string(e.Data), e.Meta
				continue
			}
		}
		tr.Events = append(tr.Events, e)
	}
	return tr
}

func writeVocals(t *VocalTrack) []Event {
	m := &emitter{}
	for _, n := range t.Notes {
		vel := n.Vel
		if vel <= 0 {
			vel = gemVelocity
		}
		m.note(n.Tick, n.Tick+n.Len, n.Pitch, vel, 0)
		if n.Lyric != "" {
			meta := n.LyricMeta
			if meta == 0 {
				meta = 0x05
			}
			m.evs = append(m.evs, Event{Tick: n.Tick, Status: 0xFF, Meta: meta, Data: []byte(n.Lyric)})
		}
	}
	m.extras(t.Extras)
	return m.build(t.Name)
}

// LyricText is a lyric as said: without its symbols, and with the joining hyphen dropped.
func LyricText(l string) string {
	l = strings.Map(func(r rune) rune {
		switch r {
		case '#', '^', '*', '%', '/', '$', '"', '§':
			return -1
		case '=':
			return '\u2010' // a kept hyphen, until the joining one is dropped
		case '_':
			return ' '
		}
		return r
	}, strings.TrimSpace(l))
	l = strings.TrimRight(strings.TrimSpace(l), "-")
	return strings.TrimSpace(strings.ReplaceAll(l, "\u2010", "-"))
}

// Unpitched says whether a lyric marks its note as spoken or shouted, not sung.
func Unpitched(l string) bool {
	l = strings.TrimSpace(l)
	return strings.HasSuffix(l, "#") || strings.HasSuffix(l, "^") || strings.HasSuffix(l, "*") ||
		strings.HasSuffix(l, "#$") || strings.HasSuffix(l, "^$")
}

// Slide says whether a note slides from the note before ("+").
func Slide(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "+") }
