package song

// Helpers for the generated venue and animations (edit/venue.go).

// TextEvent is a text event at a tick.
func TextEvent(tick int, text string) Event { return textEvent(tick, text) }

// IsText says whether an event is a text event (not a track name or copyright).
func (e Event) IsText() bool { return e.isText() }

// Text is a text event's text without its brackets.
func (e Event) Text() string { return normText(e.Data) }

// BuildTrack makes a raw track from held notes and other events, as a modelled track is written.
func BuildTrack(name string, spans []Span, evs []Event) RawTrack {
	m := &emitter{spans: spans, evs: evs}
	return RawTrack{Name: name, Events: m.build(name)}
}

// TrackSpans splits a raw track into its held notes and its other events (the name left out).
func TrackSpans(t RawTrack) ([]Span, []Event) {
	var spans []Span
	var evs []Event
	open := map[[2]int][]int{} // note, channel -> indexes of open spans
	for i, e := range t.Events {
		switch {
		case i == 0 && e.Status == 0xFF && e.Meta == 0x03:
		case e.isNoteOn():
			k := [2]int{int(e.Data[0]), int(e.Status & 0x0F)}
			open[k] = append(open[k], len(spans))
			spans = append(spans, Span{Start: e.Tick, End: e.Tick, Note: int(e.Data[0]), Vel: int(e.Data[1]), Chan: int(e.Status & 0x0F)})
		case e.isNoteOff():
			k := [2]int{int(e.Data[0]), int(e.Status & 0x0F)}
			if o := open[k]; len(o) > 0 {
				spans[o[0]].End = e.Tick
				open[k] = o[1:]
			}
		default:
			evs = append(evs, e)
		}
	}
	return spans, evs
}
