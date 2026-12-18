package song

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Event is one raw event of a MIDI track, kept byte for byte so tracks the editor doesn't model are
// written back unchanged.
//
// Status is the full status byte: 0x80-0xEF for channel messages (Data is their one or two data
// bytes), 0xFF for meta events (Meta is the type, Data the body), 0xF0 / 0xF7 for SysEx (Data is the
// body after the length, with its closing 0xF7).
type Event struct {
	Tick   int
	Status byte
	Meta   byte
	Data   []byte
}

// RawTrack is a track as read: its name and its events (without the end of track event).
type RawTrack struct {
	Name   string
	Events []Event
}

func (e Event) isNoteOn() bool { return e.Status&0xF0 == 0x90 && len(e.Data) == 2 && e.Data[1] > 0 }
func (e Event) isNoteOff() bool {
	return len(e.Data) == 2 && (e.Status&0xF0 == 0x80 || e.Status&0xF0 == 0x90 && e.Data[1] == 0)
}
func (e Event) channel() int { return int(e.Status & 0x0F) }

// isText is a text-like meta event YARG reads as a text event (not the track name or copyright).
func (e Event) isText() bool {
	return e.Status == 0xFF && e.Meta >= 0x01 && e.Meta <= 0x0F && e.Meta != 0x02 && e.Meta != 0x03
}

var errDamaged = errors.New("notes.mid is damaged")

// readSMF reads a standard MIDI file into its division and raw tracks.
func readSMF(data []byte) (division int, tracks []RawTrack, err error) {
	if len(data) < 14 || !bytes.Equal(data[:4], []byte("MThd")) {
		return 0, nil, errors.New("notes.mid is not a MIDI file")
	}
	defer func() {
		if r := recover(); r != nil {
			division, tracks, err = 0, nil, errDamaged
		}
	}()
	be := binary.BigEndian
	hlen := int(be.Uint32(data[4:8]))
	ntracks := int(be.Uint16(data[10:12]))
	division = int(be.Uint16(data[12:14]))
	if division&0x8000 != 0 || division == 0 {
		return 0, nil, errors.New("notes.mid has no usable ticks per beat")
	}
	pos := 8 + hlen
	for t := 0; t < ntracks; t++ {
		if pos+8 > len(data) || !bytes.Equal(data[pos:pos+4], []byte("MTrk")) {
			break
		}
		tlen := int(be.Uint32(data[pos+4 : pos+8]))
		pos += 8
		end := min(pos+tlen, len(data))
		tick := 0
		var status byte
		tr := RawTrack{}
		for pos < end {
			var delta int
			delta, pos = readVLQ(data, pos)
			tick += delta
			b := data[pos]
			switch {
			case b == 0xFF:
				mtype := data[pos+1]
				var n int
				n, pos = readVLQ(data, pos+2)
				body := append([]byte(nil), data[pos:pos+n]...)
				pos += n
				if mtype == 0x2F {
					pos = end
					continue
				}
				if mtype == 0x03 && tr.Name == "" && len(tr.Events) == 0 {
					tr.Name = string(body)
				}
				tr.Events = append(tr.Events, Event{Tick: tick, Status: 0xFF, Meta: mtype, Data: body})
			case b == 0xF0 || b == 0xF7:
				var n int
				n, pos = readVLQ(data, pos+1)
				tr.Events = append(tr.Events, Event{Tick: tick, Status: b, Data: append([]byte(nil), data[pos:pos+n]...)})
				pos += n
			default:
				if b&0x80 != 0 {
					status = b
					pos++
				}
				if status == 0 {
					return 0, nil, errDamaged
				}
				n := 2
				if k := status & 0xF0; k == 0xC0 || k == 0xD0 {
					n = 1
				}
				tr.Events = append(tr.Events, Event{Tick: tick, Status: status, Data: append([]byte(nil), data[pos:pos+n]...)})
				pos += n
			}
		}
		pos = end
		tracks = append(tracks, tr)
	}
	return division, tracks, nil
}

func readVLQ(data []byte, pos int) (int, int) {
	v := 0
	for {
		b := data[pos]
		pos++
		v = v<<7 | int(b&0x7F)
		if b&0x80 == 0 {
			return v, pos
		}
	}
}

func appendVLQ(out []byte, v int) []byte {
	var buf [5]byte
	i := len(buf) - 1
	buf[i] = byte(v & 0x7F)
	for v >>= 7; v > 0; v >>= 7 {
		i--
		buf[i] = byte(v&0x7F) | 0x80
	}
	return append(out, buf[i:]...)
}

// order puts the events of one tick in the order a reader needs: the track name first, then note
// offs (so a note can end where the next one starts), then meta and SysEx events, then note ons.
func order(e Event) int {
	switch {
	case e.Status == 0xFF && e.Meta == 0x03:
		return 0
	case e.isNoteOff():
		return 1
	case e.isNoteOn():
		return 3
	default:
		return 2
	}
}

// sortEvents sorts a built track by tick, then order, keeping the build order otherwise.
func sortEvents(evs []Event) {
	sort.SliceStable(evs, func(i, j int) bool {
		if evs[i].Tick != evs[j].Tick {
			return evs[i].Tick < evs[j].Tick
		}
		return order(evs[i]) < order(evs[j])
	})
}

// encodeTrack writes one MTrk chunk. The events must be in tick order.
func encodeTrack(evs []Event) []byte {
	var body []byte
	last := 0
	for _, e := range evs {
		body = appendVLQ(body, e.Tick-last)
		last = e.Tick
		switch {
		case e.Status == 0xFF:
			body = append(body, 0xFF, e.Meta)
			body = appendVLQ(body, len(e.Data))
			body = append(body, e.Data...)
		case e.Status == 0xF0 || e.Status == 0xF7:
			body = append(body, e.Status)
			body = appendVLQ(body, len(e.Data))
			body = append(body, e.Data...)
		default:
			body = append(body, e.Status)
			body = append(body, e.Data...)
		}
	}
	body = append(body, 0x00, 0xFF, 0x2F, 0x00)
	out := []byte("MTrk")
	out = binary.BigEndian.AppendUint32(out, uint32(len(body)))
	return append(out, body...)
}

// encodeSMF writes a type 1 MIDI file.
func encodeSMF(division int, tracks [][]Event) []byte {
	out := []byte("MThd")
	out = binary.BigEndian.AppendUint32(out, 6)
	out = binary.BigEndian.AppendUint16(out, 1)
	out = binary.BigEndian.AppendUint16(out, uint16(len(tracks)))
	out = binary.BigEndian.AppendUint16(out, uint16(division))
	for _, t := range tracks {
		out = append(out, encodeTrack(t)...)
	}
	return out
}

func nameEvent(name string) Event {
	return Event{Tick: 0, Status: 0xFF, Meta: 0x03, Data: []byte(name)}
}

func textEvent(tick int, text string) Event {
	return Event{Tick: tick, Status: 0xFF, Meta: 0x01, Data: []byte(text)}
}

func noteEvents(start, end, note, vel, ch int) []Event {
	if end <= start {
		end = start + 1
	}
	return []Event{
		{Tick: start, Status: 0x90 | byte(ch&0x0F), Data: []byte{byte(note), byte(max(1, min(vel, 127)))}},
		{Tick: end, Status: 0x80 | byte(ch&0x0F), Data: []byte{byte(note), 0}},
	}
}

// ReadSMF reads any standard MIDI file into its division (ticks per beat) and raw tracks.
func ReadSMF(data []byte) (division int, tracks []RawTrack, err error) { return readSMF(data) }

// Shifted is the song with everything (notes, phrases, sections, tempo and time signature changes,
// stage events) moved later by ticks. The opening tempo and time signature stay at tick 0, so the
// new start plays at the song's first tempo.
func (s *Song) Shifted(ticks int) (*Song, error) {
	division, tracks, err := readSMF(s.MIDI())
	if err != nil {
		return nil, err
	}
	out := make([][]Event, len(tracks))
	for i, t := range tracks {
		var evs []Event
		for _, e := range t.Events {
			if e.Tick == 0 && e.Status == 0xFF && e.Meta == 0x03 { // the track's name
				evs = append(evs, e)
				continue
			}
			if i == 0 && e.Tick == 0 && e.Status == 0xFF && (e.Meta == 0x51 || e.Meta == 0x58) {
				evs = append(evs, e) // the opening tempo and signature carry on through the new start
				continue
			}
			e.Tick += ticks
			evs = append(evs, e)
		}
		sortEvents(evs)
		out[i] = evs
	}
	return ReadMidi(encodeSMF(division, out), s.Ini)
}

// NotesBefore is CutStart finding a note in the ticks it would cut; Tick is the first one.
type NotesBefore struct{ Tick int }

func (e *NotesBefore) Error() string {
	return fmt.Sprintf("a note at tick %d is in the part cut off", e.Tick)
}

// CutStart is the song with its first ticks taken off, everything after moved that much earlier
// (the opposite of Shifted). The tempo and time signature in force at ticks become the opening ones;
// other events before ticks (sections, lyrics, stage events, beat lines) go. A note of a part there
// is a *NotesBefore.
func (s *Song) CutStart(ticks int) (*Song, error) {
	division, tracks, err := readSMF(s.MIDI())
	if err != nil {
		return nil, err
	}
	out := make([][]Event, len(tracks))
	for i, t := range tracks {
		var evs, carried []Event
		var tempo, sig *Event
		has := map[byte]bool{}
		part := false
		for _, e := range t.Events {
			if e.Tick == 0 && e.Status == 0xFF && e.Meta == 0x03 {
				part = strings.HasPrefix(string(e.Data), "PART ")
				evs = append(evs, e)
				continue
			}
			if e.Tick < ticks {
				switch {
				case i == 0 && e.Status == 0xFF && e.Meta == 0x51:
					c := e
					tempo = &c
				case i == 0 && e.Status == 0xFF && e.Meta == 0x58:
					c := e
					sig = &c
				case part && e.isNoteOn():
					return nil, &NotesBefore{e.Tick}
				}
				continue
			}
			e.Tick -= ticks
			if e.Tick == 0 && e.Status == 0xFF {
				has[e.Meta] = true
			}
			evs = append(evs, e)
		}
		for _, c := range []*Event{tempo, sig} {
			if c != nil && !has[c.Meta] {
				c.Tick = 0
				carried = append(carried, *c)
			}
		}
		evs = append(carried, evs...)
		sortEvents(evs)
		out[i] = evs
	}
	return ReadMidi(encodeSMF(division, out), s.Ini)
}
