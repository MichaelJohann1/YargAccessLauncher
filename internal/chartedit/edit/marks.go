package edit

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// Moving to stage events (Shift Semicolon, Shift Apostrophe), deleting stage events and sections
// with Delete, and the section names list (N).

// stageTicks is every tick that has a stage event, in order.
func (e *Editor) stageTicks() (ticks []int, at map[int][]stageEvent) {
	evs, _, _ := e.stageEvents()
	at = map[int][]stageEvent{}
	for _, ev := range evs {
		if len(at[ev.tick]) == 0 {
			ticks = append(ticks, ev.tick)
		}
		at[ev.tick] = append(at[ev.tick], ev)
	}
	return ticks, at
}

func stageWords(evs []stageEvent) string {
	var w []string
	for _, ev := range evs {
		w = append(w, ev.text)
	}
	return strings.Join(w, ". ")
}

// stageMove goes to the next or previous moment with stage events and says them.
func (e *Editor) stageMove(dir int) {
	ticks, at := e.stageTicks()
	if len(ticks) == 0 {
		e.say("No stage events. Control Shift A adds them")
		return
	}
	i := sort.SearchInts(ticks, e.cursor) // first tick at or after the cursor
	if dir > 0 {
		if i < len(ticks) && ticks[i] == e.cursor {
			i++
		}
		if i >= len(ticks) {
			e.say("No more stage events")
			return
		}
	} else {
		i--
		if i < 0 {
			e.say("No earlier stage events")
			return
		}
	}
	e.lastBar = -1
	e.moveTo(ticks[i], stageWords(at[ticks[i]]))
	e.markKind, e.markTick = "stage", ticks[i]
}

// deleteMark deletes the stage events or the section the cursor was moved to, or the ones at the
// cursor when there is no note there. It says whether it deleted anything.
func (e *Editor) deleteMark() bool {
	kind := e.markKind
	if kind != "" && e.markTick != e.cursor {
		kind = ""
	}
	if kind == "" && e.itemAt(e.cursor) >= 0 {
		return false
	}
	_, at := e.stageTicks()
	if kind != "section" && len(at[e.cursor]) > 0 {
		e.deleteStage(at[e.cursor])
		return true
	}
	if kind != "stage" {
		for _, s := range e.Song.Sections() {
			if s.Tick == e.cursor {
				e.setSection("", s.Name)
				return true
			}
		}
	}
	return false
}

// deleteStage deletes one of the stage events at a moment, asking which when there are several.
func (e *Editor) deleteStage(evs []stageEvent) {
	pick := evs
	if len(evs) > 1 {
		items := make([]string, 0, len(evs)+1)
		for _, ev := range evs {
			items = append(items, ev.text)
		}
		items = append(items, fmt.Sprintf("All %d of them", len(evs)))
		i := e.host.Choose("Delete stage event", "Delete which?", items)
		if i < 0 {
			return
		}
		if i < len(evs) {
			pick = evs[i : i+1]
		}
	}
	e.change("deleted stage event", func() {
		for _, ev := range pick {
			e.removeStage(ev)
		}
	})
	e.markKind = ""
	if len(pick) == 1 {
		e.say("Deleted " + pick[0].text)
	} else {
		e.say(fmt.Sprintf("Deleted %d stage events", len(pick)))
	}
}

// removeStage takes one stage event out of its track.
func (e *Editor) removeStage(se stageEvent) {
	s := e.Song
	keepText := func(evs []song.Event) []song.Event {
		var out []song.Event
		for _, ev := range evs {
			if se.raw != "" && ev.Tick == se.tick && ev.IsText() && ev.Text() == se.raw {
				continue
			}
			out = append(out, ev)
		}
		return out
	}
	switch se.track {
	case "VENUE":
		for k, o := range s.Other {
			if o.Name != "VENUE" {
				continue
			}
			spans, evs := song.TrackSpans(o)
			var keep []song.Span
			for _, sp := range spans {
				if sp.Start == se.tick && containsInt(se.notes, sp.Note) {
					continue
				}
				keep = append(keep, sp)
			}
			s.Other[k] = song.BuildTrack("VENUE", keep, keepText(evs))
		}
	case "drums":
		if s.Drums != nil {
			s.Drums.Events = keepText(s.Drums.Events)
		}
	case "vocals":
		if t := s.Vocals["vocals"]; t != nil {
			t.Events = keepText(t.Events)
		}
	default:
		if t := s.Five[se.track]; t != nil {
			t.Events = keepText(t.Events)
		}
	}
}

// sectionNames are offered by Control N; the numbered ones get the next number in the song.
var sectionNames = []string{"Intro", "Verse", "Pre-chorus", "Chorus", "Post-chorus", "Bridge", "Solo", "Guitar solo",
	"Bass solo", "Drum solo", "Keys solo", "Breakdown", "Interlude", "Instrumental", "Outro", "Ending"}

var numberedSections = map[string]bool{"Verse": true, "Pre-chorus": true, "Chorus": true, "Post-chorus": true,
	"Bridge": true, "Solo": true, "Guitar solo": true, "Breakdown": true, "Interlude": true}

// sectionNumbered is "Verse 2" when one verse comes before the cursor.
func (e *Editor) sectionNumbered(base string) string {
	if !numberedSections[base] {
		return base
	}
	n := 1
	for _, s := range e.Song.Sections() {
		if s.Tick >= e.cursor {
			continue
		}
		name := strings.TrimRightFunc(s.Name, func(r rune) bool { return unicode.IsDigit(r) || r == ' ' })
		if strings.EqualFold(name, base) {
			n++
		}
	}
	return fmt.Sprintf("%s %d", base, n)
}

// section is Control N: pick a section name for the cursor, type one, or remove the one there.
func (e *Editor) section() {
	cur := ""
	for _, s := range e.Song.Sections() {
		if s.Tick == e.cursor {
			cur = s.Name
		}
	}
	var items []string
	for _, b := range sectionNames {
		items = append(items, e.sectionNumbered(b))
	}
	typeIt := len(items)
	items = append(items, "Type a name")
	if cur != "" {
		items = append(items, "Remove section "+cur)
	}
	prompt := "Section at " + e.positionText(e.cursor, true) + ":"
	if cur != "" {
		prompt = "Section at " + e.positionText(e.cursor, true) + ", now " + cur + ":"
	}
	i := e.host.Choose("Section", prompt, items)
	switch {
	case i < 0:
	case i < typeIt:
		e.setSection(items[i], cur)
	case i == typeIt:
		e.host.Ask("Section", "Section name at the cursor (empty removes it):", cur, func(text string) {
			e.setSection(strings.TrimSpace(text), cur)
		})
	default:
		e.setSection("", cur)
	}
}

// setSection names the section at the cursor; "" removes it.
func (e *Editor) setSection(text, cur string) {
	if text == "" && cur == "" {
		return
	}
	e.change("section", func() {
		var out []song.Event
		for _, ev := range e.Song.Events {
			if ev.Tick == e.cursor && ev.Status == 0xFF {
				if _, ok := song.SectionName(string(ev.Data)); ok {
					continue
				}
			}
			out = append(out, ev)
		}
		if text != "" {
			out = append(out, song.Event{Tick: e.cursor, Status: 0xFF, Meta: 0x01, Data: []byte("[section " + text + "]")})
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Tick < out[j].Tick })
		e.Song.Events = out
	})
	e.lastSection, e.markKind = -2, ""
	if text == "" {
		e.say("Removed section " + cur)
	} else {
		e.say("Section " + text)
	}
}
