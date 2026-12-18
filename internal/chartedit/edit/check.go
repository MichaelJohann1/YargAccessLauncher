package edit

import (
	"fmt"
	"sort"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// problem is one chart check finding: where and what.
type problem struct {
	diff, tick int
	text       string
}

// check lists the current part's problems on every difficulty.
func (e *Editor) check() []problem {
	var out []problem
	keep := e.diff
	defer func() { e.diff = keep }()
	var have []int
	if e.isVocal() {
		e.diff = song.Expert
		ns, _ := e.getNotes()
		out = append(out, e.checkVocals(ns)...)
		sortProblems(out)
		return out
	}
	for d := 0; d < 4; d++ {
		e.diff = d
		ns, _ := e.getNotes()
		if len(ns) == 0 {
			continue
		}
		have = append(have, d)
		out = append(out, e.checkNotes(d, ns)...)
	}
	if len(have) > 0 && len(have) < 4 {
		for d := 0; d < 4; d++ {
			if !containsInt(have, d) {
				out = append(out, problem{d, 0, fmt.Sprintf("%s %s has no notes", strings.Title(song.DiffNames[d]), partName(e.part))})
			}
		}
	}
	e.diff = song.Expert
	if sp := e.spans(false); sp != nil {
		ns, _ := e.getNotes()
		for _, s := range *sp {
			names := map[int]string{song.NoteStar: "Star power", song.NoteSolo: "Solo"}
			switch e.part {
			case "drums":
				names[song.NoteFill1] = "Drum fill"
				names[song.NoteTremolo] = "Roll"
				names[song.NoteTrill] = "Special roll"
			case "prokeys":
				names = map[int]string{song.NoteStar: "Star power", song.NoteKeysSolo: "Solo"}
			}
			name := names[s.Note]
			if name == "" {
				continue
			}
			empty := true
			for _, n := range ns {
				if n.Tick >= s.Start && n.Tick < s.End {
					empty = false
					break
				}
			}
			if empty {
				out = append(out, problem{song.Expert, s.Start, name + " with no Expert notes in it"})
			}
		}
	}
	sortProblems(out)
	return out
}

func sortProblems(out []problem) {
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].tick != out[j].tick {
			return out[i].tick < out[j].tick
		}
		return out[i].diff > out[j].diff
	})
}

func (e *Editor) checkNotes(d int, ns []note) []problem {
	var out []problem
	diff := strings.Title(song.DiffNames[d])
	cut := e.cutoff()
	close := max(1, e.Song.Res/16) // closer than a sixty-fourth note
	var ticks []int
	lanes := map[int][]note{}
	for _, n := range ns {
		if len(ticks) == 0 || ticks[len(ticks)-1] != n.Tick {
			ticks = append(ticks, n.Tick)
		}
		lanes[n.Tick] = append(lanes[n.Tick], n)
	}
	for i, t := range ticks {
		chord := lanes[t]
		if i+1 < len(ticks) {
			next := ticks[i+1]
			if next-t < close {
				out = append(out, problem{d, t, diff + ": two notes almost on top of each other"})
			}
			for _, n := range chord {
				if e.part != "drums" && n.Len >= cut && t+n.Len > next {
					out = append(out, problem{d, t, diff + ": a sustain runs into the next note"})
					break
				}
			}
		}
		switch {
		case e.isFive():
			open, frets := false, 0
			for _, n := range chord {
				if n.Lane == 0 {
					open = true
				} else {
					frets++
				}
			}
			if open && frets > 0 {
				out = append(out, problem{d, t, diff + ": an open note with frets, which YARG can't play"})
			}
		case e.part == "drums":
			hands := 0
			for _, n := range chord {
				if n.Lane != song.PadKick && n.Lane != song.PadKick2 {
					hands++
				}
			}
			if hands > 2 {
				out = append(out, problem{d, t, diff + fmt.Sprintf(": %d pads at once, more than two hands", hands)})
			}
		case e.part == "prokeys":
			lo, hi := 99, -1
			for _, n := range chord {
				lo, hi = min(lo, n.Lane), max(hi, n.Lane)
			}
			if len(chord) > 4 || hi-lo > 12 {
				out = append(out, problem{d, t, diff + ": a chord too wide for one hand"})
			}
		}
	}
	return out
}

// chartCheck lists the problems; choosing one moves there.
func (e *Editor) chartCheck() {
	probs := e.check()
	if len(probs) == 0 {
		e.say("No problems found in " + partName(e.part))
		return
	}
	var lines []string
	for _, p := range probs {
		e.lastBar = -1
		lines = append(lines, p.text+", "+e.positionText(p.tick, true))
	}
	e.say(fmt.Sprintf("%d problems", len(probs)))
	i := e.host.Choose("Chart check", fmt.Sprintf("%d problems in %s. Enter moves there:", len(probs), partName(e.part)), lines)
	if i < 0 {
		return
	}
	if probs[i].diff != e.diff {
		e.diff = probs[i].diff
		if !e.isVocal() {
			e.want = e.diff
		}
		e.buildItems()
	}
	e.lastBar = -1
	e.moveTo(probs[i].tick, strings.Title(song.DiffNames[e.diff]))
}

// checkVocals finds notes that overlap, notes outside every line, sung notes with no lyric, and
// lines and star power with no notes.
func (e *Editor) checkVocals(ns []note) []problem {
	var out []problem
	x := song.Expert
	lines := e.vocalSpans(phraseSource(e.part), song.NotePhrase, song.NotePhrase2)
	for i, n := range ns {
		if i+1 < len(ns) && n.Tick+n.Len > ns[i+1].Tick {
			out = append(out, problem{x, n.Tick, "A note runs into the next one"})
		}
		if len(lines) > 0 && !inSpans(lines, n.Tick) {
			out = append(out, problem{x, n.Tick, "A note outside every line"})
		}
		if n.Lane < song.NotePerc && strings.TrimSpace(n.Lyric) == "" {
			out = append(out, problem{x, n.Tick, "A note with no lyric"})
		}
	}
	if len(ns) > 0 && len(lines) == 0 && e.part != "harm3" {
		out = append(out, problem{x, ns[0].Tick, "No lines yet; B or Control B makes them"})
	}
	empty := func(s song.Span, name string) {
		for _, n := range ns {
			if n.Tick >= s.Start && n.Tick < s.End {
				return
			}
		}
		out = append(out, problem{x, s.Start, name + " with no notes in it"})
	}
	if e.part != "harm3" {
		for _, s := range e.vocalSpans(e.part, song.NotePhrase, song.NotePhrase2) {
			empty(s, "A line")
		}
	}
	if starSource(e.part) == e.part {
		for _, s := range e.vocalSpans(e.part, song.NoteStar) {
			empty(s, "Star power")
		}
	}
	return out
}
