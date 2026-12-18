package edit

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

// Vocals and harmonies: one note at a time, each with a pitch (MIDI 36 to 84) and a lyric. Phrases
// (MIDI 105) are the lines; harmony 2 and 3 take their scoring phrases and star power from harmony 1,
// and harmony 3 shows harmony 2's lines.

// phraseSource is the part whose phrases a vocal part's lines come from.
func phraseSource(part string) string {
	if part == "harm3" {
		return "harm2"
	}
	return part
}

// starSource is the part whose star power a vocal part has.
func starSource(part string) string {
	if part == "harm2" || part == "harm3" {
		return "harm1"
	}
	return part
}

func (e *Editor) vocalSpans(part string, notes ...int) []song.Span {
	t := e.Song.Vocals[part]
	if t == nil {
		return nil
	}
	var out []song.Span
	for _, s := range t.Spans {
		for _, n := range notes {
			if s.Note == n {
				out = append(out, s)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

func inSpans(spans []song.Span, tick int) bool {
	for _, s := range spans {
		if tick >= s.Start && tick < s.End {
			return true
		}
	}
	return false
}

func (e *Editor) vocalPlays(n song.VNote) []*cuesynth.Play {
	if e.voice == nil {
		return nil
	}
	at := e.tmap.Time(n.Tick)
	return e.voice.Sing(n.Pitch, at, e.tmap.Time(n.Tick+n.Len), song.Unpitched(n.Lyric))
}

func (e *Editor) buildVocals() {
	t := e.vocalTrack(false)
	if t == nil {
		return
	}
	phrases := e.vocalSpans(phraseSource(e.part), song.NotePhrase, song.NotePhrase2)
	stars := e.vocalSpans(starSource(e.part), song.NoteStar)
	lineStart := map[int]bool{}
	for _, p := range phrases {
		for _, n := range t.Notes {
			if n.Tick >= p.Start && n.Tick < p.End {
				lineStart[n.Tick] = true
				break
			}
		}
	}
	for _, n := range t.Notes {
		it := Item{Tick: n.Tick, Time: e.tmap.Time(n.Tick)}
		var words []string
		if lineStart[n.Tick] {
			words = append(words, "new line")
		}
		lyric := song.LyricText(n.Lyric)
		switch {
		case n.Pitch >= song.NotePerc:
			words = append(words, "percussion")
		case song.Slide(n.Lyric):
			words = append(words, "slide "+PitchName(n.Pitch))
		case song.Unpitched(n.Lyric):
			words = append(words, or(lyric, "no lyric"), "unpitched")
		default:
			words = append(words, or(lyric, "no lyric"), PitchName(n.Pitch))
		}
		if n.Pitch < song.NotePerc {
			b := e.bars[barAt(e.bars, n.Tick)]
			words = append(words, lengthText(max(1, n.Len), b.BeatLen))
		}
		if inSpans(stars, n.Tick) {
			words = append(words, "star power")
		}
		it.Desc = joinWords(words)
		it.Plays = e.vocalPlays(n)
		it.Subs = []Sub{{Name: it.Desc, Lane: n.Pitch, Plays: it.Plays}}
		e.items = append(e.items, it)
	}
}

func or(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}

// vocalAt is the index of the vocal note at the cursor in ns, or -1.
func (e *Editor) vocalAt(ns []note) int {
	for i, n := range ns {
		if n.Tick == e.cursor {
			return i
		}
	}
	return -1
}

// vocalPitch changes the pitch of the note at the cursor, or moves the pitch cursor when there is
// none. Setting a pitch makes an unpitched note sung.
func (e *Editor) vocalPitch(d int) {
	if e.adjustLast(d) {
		return
	}
	ns, force := e.getNotes()
	i := e.vocalAt(ns)
	if i < 0 || ns[i].Lane >= song.NotePerc || e.ReadOnly {
		p := e.vpitch + d
		if p < song.VocalLow || p > song.VocalHigh {
			e.say("Out of range, " + PitchName(e.vpitch))
			return
		}
		e.vpitch = p
		e.say(PitchName(p))
		if e.voice != nil {
			at := e.tmap.Time(e.cursor)
			e.audition(at, e.voice.Sing(p, at, at+0.4, false))
		}
		return
	}
	p := ns[i].Lane + d
	if p < song.VocalLow || p > song.VocalHigh {
		e.say("Out of range, " + PitchName(ns[i].Lane))
		return
	}
	e.change("pitch", func() {
		ns[i].Lane = p
		ns[i].Lyric = strings.TrimRight(ns[i].Lyric, "#^*")
		e.putNotes(ns, force)
	})
	e.vpitch = p
	e.say(PitchName(p))
	if j := e.itemAt(e.cursor); j >= 0 {
		e.audition(e.items[j].Time, e.items[j].Plays)
	}
}

// vocalInsert puts a note at the cursor at the pitch cursor's pitch (or percussion), replacing the
// note there but keeping its lyric.
func (e *Editor) vocalInsert(advance, perc bool) {
	ns, force := e.getNotes()
	n := note{Tick: e.cursor, Len: e.keyLenTicks(), Lane: e.vpitch}
	if perc {
		n.Lane, n.Len = song.NotePerc, max(1, e.Song.Res/8)
	}
	if i := e.vocalAt(ns); i >= 0 {
		n.Lyric, n.Meta, n.Vel = ns[i].Lyric, ns[i].Meta, ns[i].Vel
		ns = append(ns[:i], ns[i+1:]...)
	}
	e.change("added note", func() { e.putNotes(append(ns, n), force) })
	e.sub = -1
	if advance {
		e.cursor += n.Len
		e.lastBar = -1
		e.say(e.positionText(e.cursor, false))
		return
	}
	e.sayHere("")
}

// setLyric asks for the lyric of the note at the cursor.
func (e *Editor) setLyric() {
	ns, force := e.getNotes()
	i := e.vocalAt(ns)
	if i < 0 {
		e.say("No note here. I adds one")
		return
	}
	e.host.Ask("Lyric", "Lyric. End with a hyphen when the word goes on to the next note:", ns[i].Lyric, func(text string) {
		text = strings.TrimSpace(text)
		e.change("lyric", func() {
			ns[i].Lyric = text
			e.putNotes(ns, force)
		})
		e.sayHere("")
	})
}

// lyricMark toggles an ending symbol on the lyric at the cursor: # unpitched.
func (e *Editor) toggleUnpitched() {
	ns, force := e.getNotes()
	i := e.vocalAt(ns)
	if i < 0 || ns[i].Lane >= song.NotePerc {
		e.say("No sung note here")
		return
	}
	un := song.Unpitched(ns[i].Lyric)
	e.change("unpitched", func() {
		if un {
			ns[i].Lyric = strings.TrimRight(ns[i].Lyric, "#^*")
		} else {
			ns[i].Lyric += "#"
		}
		e.putNotes(ns, force)
	})
	if un {
		e.say("Sung")
	} else {
		e.say("Unpitched")
	}
}

// toggleSlide makes the note at the cursor a slide from the note before ("+"), or a plain note.
func (e *Editor) toggleSlide() {
	ns, force := e.getNotes()
	i := e.vocalAt(ns)
	if i < 0 || ns[i].Lane >= song.NotePerc {
		e.say("No sung note here")
		return
	}
	slide := song.Slide(ns[i].Lyric)
	e.change("slide", func() {
		if slide {
			ns[i].Lyric = ""
		} else {
			ns[i].Lyric = "+"
		}
		e.putNotes(ns, force)
	})
	if slide {
		e.say("Not a slide")
	} else {
		e.say("Slide from the note before")
	}
}

// vocalPhrase is B: a line over the selection or the note.
func (e *Editor) vocalPhrase() {
	if e.part == "harm3" {
		e.say("Harmony 3 shows harmony 2's lines")
		return
	}
	e.togglePhrase("line", []int{song.NotePhrase}, 100)
}

// vocalStar is S on vocals: harmony 2 and 3 take star power from harmony 1.
func (e *Editor) vocalStar() {
	if starSource(e.part) != e.part {
		e.say("Harmony star power goes on harmony 1")
		return
	}
	e.togglePhrase("star power", []int{song.NoteStar}, 100)
}

// autoPhrases makes the lines again: a new one after every gap longer than the beats asked for.
func (e *Editor) autoPhrases() {
	if e.part == "harm3" {
		e.say("Harmony 3 shows harmony 2's lines")
		return
	}
	ns, _ := e.getNotes()
	if len(ns) == 0 {
		e.say("No notes")
		return
	}
	e.host.Ask("Lines", "Start a new line after a gap of how many beats?", "2", func(text string) {
		beats, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil || beats <= 0 {
			e.say("Type a number of beats, like 2")
			return
		}
		gap := int(beats * float64(e.Song.Res))
		var lines []song.Span
		start, end := ns[0].Tick, ns[0].Tick+max(1, ns[0].Len)
		for _, n := range ns[1:] {
			if n.Tick-end > gap {
				lines = append(lines, song.Span{Start: start, End: end, Note: song.NotePhrase, Vel: 100})
				start = n.Tick
			}
			end = max(end, n.Tick+max(1, n.Len))
		}
		lines = append(lines, song.Span{Start: start, End: end, Note: song.NotePhrase, Vel: 100})
		e.change("lines", func() {
			sp := e.spans(true)
			var keep []song.Span
			for _, s := range *sp {
				if s.Note != song.NotePhrase && s.Note != song.NotePhrase2 {
					keep = append(keep, s)
				}
			}
			*sp = append(keep, lines...)
		})
		e.say(fmt.Sprintf("%d lines", len(lines)))
	})
}

// --- lyric tap mode ---

type syllable struct {
	text    string
	lineEnd bool
}

// splitLyrics splits words into syllables at hyphens ("Hel-lo" is "Hel-" and "lo"); each line of the
// text ends a line of the chart.
func splitLyrics(text string) []syllable {
	var out []syllable
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		n := len(out)
		for _, w := range strings.FieldsFunc(line, unicode.IsSpace) {
			parts := strings.Split(w, "-")
			for i, p := range parts {
				if p == "" {
					continue
				}
				if i < len(parts)-1 {
					p += "-"
				}
				out = append(out, syllable{text: p})
			}
		}
		if len(out) > n {
			out[len(out)-1].lineEnd = true
		}
	}
	return out
}

type lyricTap struct {
	before snapshot
	syls   []syllable
	next   int
	placed []note
	held   bool
}

func (e *Editor) startLyricTap() {
	if !e.isVocal() {
		e.say("Lyric tap works on vocals and harmonies")
		return
	}
	e.host.AskLong("Lyric tap", "Paste or type the words. Each line becomes a line of the chart; split words with hyphens, like Hel-lo. Alt O is OK.", func(text string) {
		syls := splitLyrics(text)
		if len(syls) == 0 {
			e.say("No words")
			return
		}
		e.ltap = &lyricTap{before: e.snap("lyric tap"), syls: syls}
		e.say(fmt.Sprintf("%d syllables. Press Space on each one and hold it as long as it is sung. Backspace takes one back. Enter keeps them, Escape drops them. First: %s",
			len(syls), song.LyricText(syls[0].text)))
		e.startPlay(e.cursor, -1, false)
	})
}

func (e *Editor) lyricTapKey(key, mods int) {
	l := e.ltap
	switch key {
	case KeyReturn:
		e.finishLyricTap(true)
	case KeyEscape:
		e.finishLyricTap(false)
	case KeyBack:
		if len(l.placed) > 0 {
			l.placed = l.placed[:len(l.placed)-1]
			l.next--
			e.say("Again: " + song.LyricText(l.syls[l.next].text))
		}
	case KeySpace:
		if l.held || mods != 0 {
			return
		}
		if l.next >= len(l.syls) {
			e.say("No more words. Enter keeps them")
			return
		}
		tick := e.gridSnap(e.tmap.TickAt(e.host.Position()))
		if len(l.placed) > 0 && tick <= l.placed[len(l.placed)-1].Tick {
			tick = l.placed[len(l.placed)-1].Tick + e.gridStep()
		}
		l.placed = append(l.placed, note{Tick: tick, Len: e.gridStep(), Lane: e.vpitch, Lyric: l.syls[l.next].text})
		l.held = true
		l.next++
		if l.next < len(l.syls) {
			e.say(song.LyricText(l.syls[l.next].text))
		} else {
			e.say("Last one")
		}
	}
}

func (e *Editor) lyricTapUp(key int) {
	l := e.ltap
	if key != KeySpace || !l.held {
		return
	}
	l.held = false
	n := &l.placed[len(l.placed)-1]
	end := e.gridSnap(e.tmap.TickAt(e.host.Position()))
	n.Len = max(e.gridStep(), end-n.Tick)
}

func (e *Editor) finishLyricTap(keep bool) {
	l := e.ltap
	e.ltap = nil
	e.host.Stop()
	if !keep || len(l.placed) == 0 {
		e.say("Lyric tap dropped")
		return
	}
	// A note runs at most to the next one.
	for i := 0; i+1 < len(l.placed); i++ {
		l.placed[i].Len = max(1, min(l.placed[i].Len, l.placed[i+1].Tick-l.placed[i].Tick))
	}
	ns, force := e.getNotes()
	first, last := l.placed[0].Tick, l.placed[len(l.placed)-1].Tick+l.placed[len(l.placed)-1].Len
	var out []note
	for _, n := range ns {
		if n.Tick < first || n.Tick >= last {
			out = append(out, n)
		}
	}
	out = append(out, l.placed...)
	// Lines from the text's lines, where the place for them is free.
	var lines []song.Span
	start := l.placed[0].Tick
	for i, n := range l.placed {
		if l.syls[i].lineEnd || i == len(l.placed)-1 {
			lines = append(lines, song.Span{Start: start, End: n.Tick + n.Len, Note: song.NotePhrase, Vel: 100})
			if i+1 < len(l.placed) {
				start = l.placed[i+1].Tick
			}
		}
	}
	e.putNotes(out, force)
	if e.part != "harm3" {
		sp := e.spans(true)
		var keep []song.Span
		for _, s := range *sp {
			if (s.Note == song.NotePhrase || s.Note == song.NotePhrase2) && s.Start < last && s.End > first {
				continue
			}
			keep = append(keep, s)
		}
		*sp = append(keep, lines...)
	}
	e.undo = append(e.undo, l.before)
	e.redo = nil
	e.dirty = true
	e.changed()
	e.say(fmt.Sprintf("%d syllables in %d lines. Alt Up and Down set each note's pitch", len(l.placed), len(lines)))
}

// lyricSyllables splits pasted lyrics into one syllable per note: each word is one note, and a word
// written with hyphens ("hel-lo") is one note per part, each but the last ending in a hyphen as
// YARG writes them.
func lyricSyllables(text string) []string {
	var out []string
	for _, w := range strings.Fields(text) {
		parts := strings.Split(w, "-")
		for i, p := range parts {
			if p == "" {
				continue
			}
			if i < len(parts)-1 {
				p += "-"
			}
			out = append(out, p)
		}
	}
	return out
}

// pasteLyrics puts pasted lyrics on the sung notes from the cursor on, one syllable per note.
func (e *Editor) pasteLyrics() {
	e.host.AskLong("Paste lyrics", "Paste or type the lyrics. Each word goes on one note from the cursor on; split a word over notes with hyphens, like hel-lo:", func(text string) {
		syl := lyricSyllables(text)
		if len(syl) == 0 {
			return
		}
		ns, force := e.getNotes()
		sort.SliceStable(ns, func(i, j int) bool { return ns[i].Tick < ns[j].Tick })
		var at []int
		for i, n := range ns {
			if n.Tick >= e.cursor && n.Lane < song.NotePerc {
				at = append(at, i)
			}
		}
		if len(at) == 0 {
			e.say("No sung notes from the cursor on. Add the notes first with I")
			return
		}
		k := min(len(at), len(syl))
		e.change("pasted lyrics", func() {
			for j := 0; j < k; j++ {
				ns[at[j]].Lyric = syl[j]
			}
			e.putNotes(ns, force)
		})
		text = fmt.Sprintf("Put %d syllables on %d notes", k, k)
		switch {
		case len(syl) > k:
			text += fmt.Sprintf(". %d syllables left over: add more notes and paste the rest", len(syl)-k)
		case len(at) > k:
			text += fmt.Sprintf(". %d notes after them have no lyric yet", len(at)-k)
		}
		e.say(text)
	})
}
