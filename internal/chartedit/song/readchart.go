package song

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// .chart sections for each five-fret part, and difficulty prefixes, easy to expert.
var (
	chartFiveSections = map[string]string{"guitar": "Single", "guitarcoop": "DoubleGuitar", "rhythm": "DoubleRhythm",
		"bass": "DoubleBass", "keys": "Keyboard"}
	chartDiffs = [4]string{"Easy", "Medium", "Hard", "Expert"}
	chartLine  = regexp.MustCompile(`^(\d+)\s*=\s*(\w+)\s*(.*)$`)
)

type chartEntry struct {
	tick int
	kind string
	args []string // N / S: number and length; E: the text
}

func (e chartEntry) num(i int) int {
	if i >= len(e.args) {
		return 0
	}
	v, _ := strconv.Atoi(e.args[i])
	return v
}

// ReadChart reads a notes.chart into an editable song, as a MIDI project would hold it. Force flags
// (N 5) become explicit HOPO or strum by YARG's .chart HOPO rule, so the song plays the same once
// saved as MIDI. Star power, solos, fills and rolls come from the hardest difficulty that has them
// (MIDI shares them between difficulties).
func ReadChart(text string, ini *Ini) *Song {
	if ini == nil {
		ini = &Ini{}
	}
	text = strings.TrimPrefix(text, string(rune(0xFEFF)))
	sections := map[string][]chartEntry{}
	name := ""
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			name = line[1 : len(line)-1]
			continue
		}
		if name == "Song" {
			if k, v, ok := strings.Cut(line, "="); ok && strings.EqualFold(strings.TrimSpace(k), "Resolution") {
				sections["Song"] = append(sections["Song"], chartEntry{args: []string{strings.Trim(strings.TrimSpace(v), `"`)}})
			}
			continue
		}
		m := chartLine.FindStringSubmatch(line)
		if m == nil || name == "" {
			continue
		}
		tick, _ := strconv.Atoi(m[1])
		e := chartEntry{tick: tick, kind: m[2]}
		if e.kind == "E" {
			e.args = []string{strings.Trim(strings.TrimSpace(m[3]), `"`)}
		} else {
			e.args = strings.Fields(m[3])
		}
		sections[name] = append(sections[name], e)
	}
	s := &Song{Res: 192, Five: map[string]*FiveTrack{}, Vocals: map[string]*VocalTrack{}, Ini: ini}
	if r := sections["Song"]; len(r) > 0 {
		if v, err := strconv.Atoi(r[0].args[0]); err == nil && v > 0 {
			s.Res = v
		}
	}
	for _, e := range sections["SyncTrack"] {
		switch e.kind {
		case "B":
			if bpm := e.num(0); bpm > 0 {
				s.Tempos = append(s.Tempos, Tempo{e.tick, int(math.RoundToEven(60e9 / float64(bpm)))})
			}
		case "TS":
			den := 4
			if len(e.args) > 1 {
				den = 1 << min(e.num(1), 30)
			}
			s.Sigs = append(s.Sigs, Sig{e.tick, e.num(0), den})
		}
	}
	s.normalizeTempo()
	for _, e := range sections["Events"] {
		if e.kind != "E" {
			continue
		}
		t := strings.TrimSpace(e.args[0])
		t = strings.TrimSuffix(strings.TrimPrefix(t, "["), "]")
		if strings.HasPrefix(t, "lyric ") || t == "phrase_start" || t == "phrase_end" {
			continue // .chart vocals; the editor doesn't convert them
		}
		s.Events = append(s.Events, textEvent(e.tick, "["+t+"]"))
	}
	threshold := ChartHopoThreshold(s.Res, ini)
	for key, suffix := range chartFiveSections {
		var tr *FiveTrack
		var phrases []Span
		for d := 0; d < 4; d++ {
			lines := sections[chartDiffs[d]+suffix]
			if len(lines) == 0 {
				continue
			}
			if tr == nil {
				tr = &FiveTrack{}
				for k := range tr.Diffs {
					tr.Diffs[k] = &FiveDiff{Force: map[int]Force{}}
				}
			}
			var ph []Span
			tr.Diffs[d], ph = chartFive(lines, threshold)
			if len(ph) > 0 {
				phrases = ph // the hardest difficulty with phrases wins
			}
		}
		if tr != nil {
			tr.Spans = phrases
			s.Five[key] = tr
		}
	}
	s.Drums = chartDrumsTrack(sections, ini)
	return s
}

// ChartHopoThreshold is the natural HOPO distance in a .chart, as YARG.Core's IniSubEntry and its
// .chart reader.
func ChartHopoThreshold(res int, ini *Ini) int {
	if f, err := strconv.Atoi(strings.TrimSpace(ini.Get("hopo_frequency"))); err == nil && f > 0 {
		return f
	}
	div := 3
	if e := strings.ToLower(strings.TrimSpace(ini.Get("eighthnote_hopo"))); e == "1" || e == "true" {
		div = 2
	}
	return res/div + res/192
}

// solos pairs E solo / E soloend into spans on note 103 (the end tick included).
func solos(lines []chartEntry) []Span {
	var out []Span
	start := -1
	for _, e := range lines {
		if e.kind != "E" {
			continue
		}
		switch strings.TrimSpace(e.args[0]) {
		case "solo":
			if start < 0 {
				start = e.tick
			}
		case "soloend":
			if start >= 0 {
				out = append(out, Span{start, e.tick + 1, NoteSolo, gemVelocity, 0})
				start = -1
			}
		}
	}
	return out
}

func chartFive(lines []chartEntry, threshold int) (*FiveDiff, []Span) {
	fd := &FiveDiff{Force: map[int]Force{}}
	flip, tap := map[int]bool{}, map[int]bool{}
	var phrases []Span
	seen := map[[2]int]bool{}
	for _, e := range lines {
		if e.kind == "S" && e.num(0) == 2 {
			phrases = append(phrases, Span{e.tick, e.tick + max(1, e.num(1)), NoteStar, gemVelocity, 0})
			continue
		}
		if e.kind != "N" {
			continue
		}
		switch n := e.num(0); n {
		case 5:
			flip[e.tick] = true
		case 6:
			tap[e.tick] = true
		case 0, 1, 2, 3, 4, 7:
			lane := n + 1
			if n == 7 {
				lane = 0
			}
			if !seen[[2]int{e.tick, lane}] {
				seen[[2]int{e.tick, lane}] = true
				fd.Gems = append(fd.Gems, Gem{Tick: e.tick, Len: e.num(1), Lane: lane})
			}
		}
	}
	SortGems(fd.Gems)
	ticks := ChordTicks(fd.Gems)
	lanesAt := func(t int) []int {
		var out []int
		for _, g := range fd.Gems {
			if g.Tick == t {
				out = append(out, g.Lane)
			}
		}
		return out
	}
	for i, t := range ticks {
		switch {
		case tap[t]:
			fd.Force[t] = ForceTap
		case flip[t]:
			natural := false
			if i > 0 {
				cur, prev := lanesAt(t), lanesAt(ticks[i-1])
				natural = len(cur) == 1 && (len(prev) > 1 || prev[0] != cur[0]) && t-ticks[i-1] <= threshold
			}
			if natural {
				fd.Force[t] = ForceStrum
			} else {
				fd.Force[t] = ForceHopo
			}
		}
	}
	return fd, append(phrases, solos(lines)...)
}

func chartDrumsTrack(sections map[string][]chartEntry, ini *Ini) *DrumTrack {
	var tr *DrumTrack
	cymbals := false
	for d := 0; d < 4; d++ {
		for _, e := range sections[chartDiffs[d]+"Drums"] {
			if e.kind == "N" && e.num(0) >= 66 && e.num(0) <= 68 {
				cymbals = true
			}
		}
	}
	pro := cymbals || isTrueText(ini.Get("pro_drums"))
	var phrases []Span
	lanes := map[int][]Span{}
	for d := 0; d < 4; d++ {
		lines := sections[chartDiffs[d]+"Drums"]
		if len(lines) == 0 {
			continue
		}
		if tr == nil {
			tr = &DrumTrack{}
		}
		type tl struct{ tick, lane int }
		cym, accent, ghost := map[tl]bool{}, map[tl]bool{}, map[tl]bool{}
		var hits []DrumHit
		var ph []Span
		seen := map[tl]bool{}
		for _, e := range lines {
			n := e.num(0)
			switch {
			case e.kind == "S":
				switch n {
				case 2:
					ph = append(ph, Span{e.tick, e.tick + max(1, e.num(1)), NoteStar, gemVelocity, 0})
				case 64:
					for note := NoteFill1; note <= NoteFill5; note++ {
						ph = append(ph, Span{e.tick, e.tick + max(1, e.num(1)), note, gemVelocity, 0})
					}
				case 65, 66:
					note := NoteTremolo
					if n == 66 {
						note = NoteTrill
					}
					lanes[d] = append(lanes[d], Span{e.tick, e.tick + max(1, e.num(1)), note, gemVelocity, 0})
				}
			case e.kind != "N":
			case n <= 5:
				if !seen[tl{e.tick, n}] {
					seen[tl{e.tick, n}] = true
					hits = append(hits, DrumHit{Tick: e.tick, Len: e.num(1), Pad: n})
				}
			case n == 32:
				if !seen[tl{e.tick, PadKick2}] {
					seen[tl{e.tick, PadKick2}] = true
					hits = append(hits, DrumHit{Tick: e.tick, Len: e.num(1), Pad: PadKick2})
				}
			case n >= 66 && n <= 68:
				cym[tl{e.tick, n - 64}] = true
			case n >= 34 && n <= 38:
				accent[tl{e.tick, n - 33}] = true
			case n >= 40 && n <= 44:
				ghost[tl{e.tick, n - 39}] = true
			}
		}
		for i := range hits {
			h := &hits[i]
			k := tl{h.Tick, h.Pad}
			if pro && h.Pad >= PadYellow && h.Pad <= PadGreen {
				h.Tom = !cym[k]
			}
			switch {
			case accent[k]:
				h.Dyn = DynAccent
			case ghost[k]:
				h.Dyn = DynGhost
			}
		}
		SortHits(hits)
		tr.Diffs[d] = hits
		ph = append(ph, solos(lines)...)
		if len(ph) > 0 {
			phrases = ph
		}
	}
	if tr == nil {
		return nil
	}
	// Rolls: Expert's, at velocity 45 when Hard has the same one too.
	for _, l := range lanes[Expert] {
		for _, h := range lanes[Hard] {
			if h == l {
				l.Vel = 45
			}
		}
		phrases = append(phrases, l)
	}
	sort.SliceStable(phrases, func(i, j int) bool { return phrases[i].Start < phrases[j].Start })
	tr.Spans = phrases
	if pro && !ini.Has("pro_drums") {
		ini.Set("pro_drums", "True")
	}
	return tr
}

func isTrueText(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "1" || s == "true"
}
