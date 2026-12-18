package score

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// Plan is which parts of a score become which parts of the chart.
type Plan struct {
	Keys []*Part // piano and other keyboards: pro keys and keys
	// Voices is each sung line, a part or one voice of a part: the main line first, then the rest
	// in score order.
	Voices []*Part
	Other  []*Part // every other instrument: rendered into the backing track only
}

var (
	voiceName = regexp.MustCompile(`(?i)\b(voices?|vocals?|vox|soprano|sopran|mezzo|alto|contralto|tenor|baritone|countertenor|choir|chorus|singers?|canto|stimme|chant)\b`)
	pianoName = regexp.MustCompile(`(?i)(piano|pianoforte|klavier|keyboard|harpsichord|cembalo|clavecin|organ|orgel|celesta|clavi|^pf\.?$|^pno\.?$)`)
	bassVoice = regexp.MustCompile(`(?i)^\s*(bass|basses|b\.?)\s*\d*\s*$`)
)

func lyricCount(p *Part) int {
	n := 0
	for _, x := range p.Notes {
		if x.Lyric != "" {
			n++
		}
	}
	return n
}

func isVoice(p *Part) bool {
	if p.Drums {
		return false
	}
	if strings.HasPrefix(p.Sound, "voice.") {
		return true
	}
	if lyricCount(p) >= 3 {
		return true
	}
	if p.Program >= 52 && p.Program <= 54 || p.Program == 85 {
		return true
	}
	// "Bass" alone is a bass voice only in a score that has other voices; isVoice is asked again for it.
	return voiceName.MatchString(p.Name)
}

func isKeyboard(p *Part) bool {
	if p.Drums {
		return false
	}
	if strings.HasPrefix(p.Sound, "keyboard.") {
		return true
	}
	if pianoName.MatchString(p.Name) {
		return true
	}
	return p.Program >= 0 && p.Program <= 7 && !strings.HasPrefix(p.Sound, "voice.")
}

// Arrange decides which parts become keys and which vocals. A MIDI file that names no instruments
// at all has its unnamed parts taken as piano.
func Arrange(sc *Score) *Plan {
	pl := &Plan{}
	hasVoice := false
	for _, p := range sc.Parts {
		if isVoice(p) {
			hasVoice = true
		}
	}
	var sung []*Part
	for _, p := range sc.Parts {
		switch {
		case p.Drums:
			pl.Other = append(pl.Other, p)
		case isVoice(p) || hasVoice && bassVoice.MatchString(p.Name) && p.Program < 0:
			sung = append(sung, p)
		case isKeyboard(p):
			pl.Keys = append(pl.Keys, p)
		default:
			pl.Other = append(pl.Other, p)
		}
	}
	if len(pl.Keys) == 0 {
		var rest []*Part
		for _, p := range pl.Other {
			if !p.Drums && p.Program < 0 {
				pl.Keys = append(pl.Keys, p)
			} else {
				rest = append(rest, p)
			}
		}
		pl.Other = rest
	}
	// Two voices written on one staff (soprano and alto, say) are two lines.
	var lines []*Part
	for _, p := range sung {
		lines = append(lines, splitVoices(p)...)
	}
	main := 0
	for i, l := range lines {
		if lyricCount(l) > lyricCount(lines[main]) {
			main = i
		}
	}
	if len(lines) > 0 {
		pl.Voices = append(pl.Voices, lines[main])
		for i, l := range lines {
			if i != main {
				pl.Voices = append(pl.Voices, l)
			}
		}
	}
	return pl
}

// splitVoices splits a part into its MusicXML voices when more than one has a fair share of notes.
func splitVoices(p *Part) []*Part {
	count := map[string]int{}
	var order []string
	for _, n := range p.Notes {
		if count[n.Voice] == 0 {
			order = append(order, n.Voice)
		}
		count[n.Voice]++
	}
	var big []string
	for _, v := range order {
		if count[v]*10 >= len(p.Notes) {
			big = append(big, v)
		}
	}
	if len(big) < 2 {
		return []*Part{p}
	}
	sort.SliceStable(big, func(i, j int) bool { return big[i] < big[j] })
	var out []*Part
	for i, v := range big {
		q := &Part{Name: fmt.Sprintf("%s, voice %d", p.Name, i+1), Sound: p.Sound, Program: p.Program}
		for _, n := range p.Notes {
			if n.Voice == v {
				q.Notes = append(q.Notes, n)
			}
		}
		out = append(out, q)
	}
	return out
}

// Chart makes the chart: Expert pro keys and five-lane keys from the keyboard parts, vocals and up to
// three harmonies from the voices, the tempo map, time signatures, sections from rehearsal marks
// and the song's name and composer. The easier difficulties are made afterwards (edit.FillEasier).
func Chart(sc *Score, pl *Plan) *song.Song {
	s := song.New()
	s.Tempos = append([]song.Tempo(nil), sc.Tempos...)
	s.Sigs = append([]song.Sig(nil), sc.Sigs...)
	s.Ini.Set("name", sc.Title)
	s.Ini.Set("artist", sc.Composer)
	s.Ini.Set("delay", "0")
	for _, m := range sc.Marks {
		name := strings.ToLower(strings.Join(strings.Fields(m.Text), "_"))
		s.Events = append(s.Events, song.Event{Tick: m.Tick, Status: 0xFF, Meta: 0x01, Data: []byte("[section " + name + "]")})
	}
	bars := barStarts(s, sc.LastTick())
	if len(pl.Keys) > 0 {
		var all []Note
		for _, p := range pl.Keys {
			all = append(all, p.Notes...)
		}
		gems := proKeys(all, bars)
		s.Keys[song.Expert] = &song.KeysTrack{Name: song.ProKeysTracks[song.Expert], Notes: gems}
		s.Five["keys"] = &song.FiveTrack{Name: "PART KEYS", Diffs: [4]*song.FiveDiff{song.Expert: {Gems: fiveKeys(gems, bars), Force: map[int]song.Force{}}}}
		for d := range s.Five["keys"].Diffs {
			if s.Five["keys"].Diffs[d] == nil {
				s.Five["keys"].Diffs[d] = &song.FiveDiff{Force: map[int]song.Force{}}
			}
		}
	}
	if len(pl.Voices) > 0 {
		main := vocalNotes(pl.Voices[0].Notes)
		s.Vocals["vocals"] = &song.VocalTrack{Name: "PART VOCALS", Notes: main,
			Extras: song.Extras{Spans: phrases(main, bars)}}
		if len(pl.Voices) > 1 {
			var harm [3][]song.VNote
			for i := 0; i < 3 && i < len(pl.Voices); i++ {
				harm[i] = vocalNotes(pl.Voices[i].Notes)
			}
			all := append(append(append([]song.VNote(nil), harm[0]...), harm[1]...), harm[2]...)
			lower := append(append([]song.VNote(nil), harm[1]...), harm[2]...)
			song.SortVNotes(all)
			song.SortVNotes(lower)
			names := []string{"HARM1", "HARM2", "HARM3"}
			for i := range 3 {
				if len(harm[i]) == 0 {
					continue
				}
				t := &song.VocalTrack{Name: names[i], Notes: harm[i]}
				switch i {
				case 0: // HARM1's lines are the scoring phrases for every harmony
					t.Spans = phrases(all, bars)
				case 1: // HARM2's lines show HARM2 and HARM3
					t.Spans = phrases(lower, bars)
				}
				s.Vocals[[]string{"harm1", "harm2", "harm3"}[i]] = t
			}
		}
	}
	return s
}

// barStarts is the tick of every bar line up to past last.
func barStarts(s *song.Song, last int) []int {
	var out []int
	t := 0
	for i := 0; t <= last+4*song.Resolution; i++ {
		out = append(out, t)
		sig := s.Sigs[0]
		for _, g := range s.Sigs {
			if g.Tick <= t {
				sig = g
			}
		}
		t += max(1, sig.Num*song.Resolution*4/sig.Den)
		if i > 100000 {
			break
		}
	}
	return out
}

// barOf is the bar a tick is in.
func barOf(bars []int, tick int) int {
	return max(0, sort.SearchInts(bars, tick+1)-1)
}

// proKeys fits keyboard notes into pro keys' two octaves (C3 to C5, lanes 0 to 24). Each bar is
// moved by whole octaves to fit as many of its notes as it can, the melody counting double and
// staying near the last bar's octave; a note still outside is folded in by octaves. A chord keeps
// its top note and what lies within an octave under it, four notes at most.
func proKeys(notes []Note, bars []int) []song.Gem {
	byTick := map[int][]Note{}
	var ticks []int
	for _, n := range notes {
		if len(byTick[n.Tick]) == 0 {
			ticks = append(ticks, n.Tick)
		}
		byTick[n.Tick] = append(byTick[n.Tick], n)
	}
	sort.Ints(ticks)
	shift := map[int]int{}
	prev := 0
	for b := 0; b < len(bars); b++ {
		var in []Note
		var tops []int
		for _, t := range ticks {
			if barOf(bars, t) != b {
				continue
			}
			top := 0
			for _, n := range byTick[t] {
				in = append(in, n)
				top = max(top, n.Pitch)
			}
			tops = append(tops, top)
		}
		if len(in) == 0 {
			shift[b] = prev
			continue
		}
		best, bestScore := prev, -1<<30
		for k := -48; k <= 48; k += 12 {
			score := 0
			for _, n := range in {
				if p := n.Pitch + k; p >= 48 && p <= 72 {
					score += 2
				}
			}
			for _, top := range tops {
				if p := top + k; p >= 48 && p <= 72 {
					score += 3
				}
			}
			score = score*8 - abs(k-prev)/12*3 - abs(k)/12
			if score > bestScore {
				best, bestScore = k, score
			}
		}
		shift[b] = best
		prev = best
	}
	fold := func(p int) int {
		for p < 48 {
			p += 12
		}
		for p > 72 {
			p -= 12
		}
		return p
	}
	var out []song.Gem
	for _, t := range ticks {
		k := shift[barOf(bars, t)]
		lens := map[int]int{}
		var lanes []int
		for _, n := range byTick[t] {
			l := fold(n.Pitch+k) - 48
			if _, ok := lens[l]; !ok {
				lanes = append(lanes, l)
			}
			lens[l] = max(lens[l], n.Len)
		}
		sort.Sort(sort.Reverse(sort.IntSlice(lanes)))
		top := lanes[0]
		var keep []int
		for _, l := range lanes {
			if top-l <= 12 {
				keep = append(keep, l)
			}
		}
		if len(keep) > 4 {
			keep = []int{keep[0], keep[1], keep[len(keep)-2], keep[len(keep)-1]}
		}
		for _, l := range keep {
			out = append(out, song.Gem{Tick: t, Len: lens[l], Lane: l})
		}
	}
	// A key struck again ends the one before it.
	song.SortGems(out)
	lastAt := map[int]int{}
	for i := range out {
		if j, ok := lastAt[out[i].Lane]; ok && out[j].Tick+out[j].Len > out[i].Tick {
			out[j].Len = max(1, out[i].Tick-out[j].Tick)
		}
		lastAt[out[i].Lane] = i
	}
	return out
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// fiveKeys makes five-lane keys (lanes 1 green to 5 orange) from pro keys. A chord's top note picks
// its lane by where it lies between the lowest and highest top notes of the bars around it; a line
// that goes up or down keeps going that way on the frets, and a repeated note stays put. A chord
// of two notes or more gets a second fret, four or more a third.
func fiveKeys(gems []song.Gem, bars []int) []song.Gem {
	type chord struct {
		tick, top, size, len int
	}
	var cs []chord
	for _, g := range gems {
		if n := len(cs); n > 0 && cs[n-1].tick == g.Tick {
			c := &cs[n-1]
			c.size++
			if g.Lane > c.top {
				c.top, c.len = g.Lane, g.Len
			}
			continue
		}
		cs = append(cs, chord{g.Tick, g.Lane, 1, g.Len})
	}
	var out []song.Gem
	prevTop, prevLane := -1, 3
	for i, c := range cs {
		b := barOf(bars, c.tick)
		lo, hi := c.top, c.top
		for _, d := range cs[max(0, i-24):min(len(cs), i+25)] {
			if db := barOf(bars, d.tick); db >= b-1 && db <= b+1 {
				lo, hi = min(lo, d.top), max(hi, d.top)
			}
		}
		lane := 3
		if hi > lo {
			lane = 1 + ((c.top-lo)*8/(hi-lo)+1)/2 // rounded
		}
		lane = min(5, max(1, lane))
		switch {
		case prevTop < 0:
		case c.top == prevTop:
			lane = prevLane
		case c.top > prevTop && lane <= prevLane:
			lane = min(5, prevLane+1)
		case c.top < prevTop && lane >= prevLane:
			lane = max(1, prevLane-1)
		}
		out = append(out, song.Gem{Tick: c.tick, Len: c.len, Lane: lane})
		if c.size >= 2 {
			second := lane - 2
			if second < 1 {
				second = lane + 2
			}
			out = append(out, song.Gem{Tick: c.tick, Len: c.len, Lane: second})
			if c.size >= 4 {
				third := (lane + second) / 2
				out = append(out, song.Gem{Tick: c.tick, Len: c.len, Lane: third})
			}
		}
		prevTop, prevLane = c.top, lane
	}
	song.SortGems(out)
	return out
}

// vocalNotes makes a sung line into vocal notes: one note at a time (the top one), each ending a
// little before the next, moved by octaves into C2 to C6. A note with no lyric after a sung note
// with no rest between is a slide (+); a line with no lyrics at all is sung on "ah".
func vocalNotes(notes []Note) []song.VNote {
	var line []Note
	for _, n := range notes {
		if k := len(line); k > 0 && line[k-1].Tick == n.Tick {
			if n.Pitch > line[k-1].Pitch {
				line[k-1] = n
			}
			continue
		}
		line = append(line, n)
	}
	hasLyrics := false
	for _, n := range line {
		if n.Lyric != "" {
			hasLyrics = true
		}
	}
	gap := song.Resolution / 16
	var out []song.VNote
	for i, n := range line {
		p := n.Pitch
		for p < song.VocalLow {
			p += 12
		}
		for p > song.VocalHigh {
			p -= 12
		}
		l := n.Len
		if i+1 < len(line) && n.Tick+l > line[i+1].Tick-gap {
			l = line[i+1].Tick - gap - n.Tick
		}
		l = max(song.Resolution/16, l)
		lyric := n.Lyric
		if lyric == "" {
			lyric = "ah"
			if hasLyrics {
				lyric = "+"
				if len(out) == 0 || n.Tick-(out[len(out)-1].Tick+out[len(out)-1].Len) > song.Resolution/2 {
					lyric = "ah"
				}
			}
		}
		out = append(out, song.VNote{Tick: n.Tick, Len: l, Pitch: p, Lyric: lyric})
	}
	return out
}

// phrases is the lines of a vocal part: a new line after a rest of a beat or more, or after a rest
// of half a beat once the line is two bars long.
func phrases(ns []song.VNote, bars []int) []song.Span {
	if len(ns) == 0 {
		return nil
	}
	var out []song.Span
	start, end := ns[0].Tick, ns[0].Tick+ns[0].Len
	for _, n := range ns[1:] {
		rest := n.Tick - end
		long := barOf(bars, n.Tick)-barOf(bars, start) >= 2
		if rest >= song.Resolution || long && rest >= song.Resolution/2 || barOf(bars, n.Tick)-barOf(bars, start) >= 4 && rest > 0 {
			out = append(out, song.Span{Start: start, End: end, Note: song.NotePhrase, Vel: 100})
			start = n.Tick
		}
		end = max(end, n.Tick+n.Len)
	}
	return append(out, song.Span{Start: start, End: end, Note: song.NotePhrase, Vel: 100})
}
