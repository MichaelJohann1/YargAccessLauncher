package library

import (
	"encoding/json"
	"strings"
)

// EditsFile is the file in a project's .sng that lists the edits made to its audio. The audio files
// themselves are never changed: the editor plays them with the edits, and the copy made for YARG has
// them put in.
const EditsFile = "audio-edits.json"

// Pad is a count-in put in front of every stem: Seconds of silence (Ticks of chart), and the clicks
// in it, which only the stem that carries the clicks plays.
type Pad struct {
	Seconds float64 `json:"seconds"`
	Ticks   int     `json:"ticks"`
	Clicks  []Click `json:"clicks,omitempty"`
}

// Click is one count-in click, in seconds from the start of the stem as it was after that pad; Accent
// is a bar's first beat.
type Click struct {
	At     float64 `json:"at"`
	Accent bool    `json:"accent,omitempty"`
}

// Edits is what was done to a project's audio: the count-ins, the first one innermost, and the stems
// deleted (still in the file, but not played or copied to YARG).
type Edits struct {
	CountIn []Pad    `json:"count_in,omitempty"`
	Removed []string `json:"removed,omitempty"`
}

// Empty says there are no edits.
func (e Edits) Empty() bool { return len(e.CountIn) == 0 && len(e.Removed) == 0 }

// IsRemoved says whether a stem was deleted.
func (e Edits) IsRemoved(name string) bool {
	for _, r := range e.Removed {
		if strings.EqualFold(r, name) {
			return true
		}
	}
	return false
}

// ParseEdits reads an edits file; anything unreadable is no edits.
func ParseEdits(b []byte) Edits {
	var e Edits
	if len(b) > 0 {
		json.Unmarshal(b, &e)
	}
	return e
}

// JSON is the edits as the file holds them.
func (e Edits) JSON() []byte {
	b, _ := json.MarshalIndent(e, "", "  ")
	return b
}
