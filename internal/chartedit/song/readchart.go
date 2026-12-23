package song

import (
	"math"
	"regexp"
	"slices"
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
			if k, v, ok := strings.Cut(line, "="); ok {
				sections["Song"] = append(sections["Song"], chartEntry{kind: strings.TrimSpace(k),
					args: []string{strings.Trim(strings.TrimSpace(v), `"`)}})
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
	for _, e := range sections["Song"] {
		if strings.EqualFold(e.kind, "Resolution") {
			if v, err := strconv.Atoi(e.args[0]); err == nil && v > 0 {
				s.Res = v
			}
			break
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
	var lyrics []chartEntry
	for _, e := range sections["Events"] {
		if e.kind != "E" {
			continue
		}
		t := strings.TrimSpace(e.args[0])
		t = strings.TrimSuffix(strings.TrimPrefix(t, "["), "]")
		if strings.HasPrefix(t, "lyric ") || t == "phrase_start" || t == "phrase_end" {
			lyrics = append(lyrics, chartEntry{tick: e.tick, kind: t})
			continue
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
			tr.Diffs[d], ph = chartFive(lines, threshold, MidHopoThreshold(s.Res, ini))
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
	if v := chartLyrics(lyrics, sections, s.Res); v != nil {
		s.Vocals["vocals"] = v
	}
	if len(s.Five) > 0 {
		// A .chart keeps every sustain; a MIDI without this cuts those under a third of a beat. MIDI
		// stores a note without a sustain as 1 tick, and YARG cuts only what is shorter than this, so
		// anything under 2 would turn every such note into a tiny sustain.
		if v, err := strconv.Atoi(strings.TrimSpace(ini.Get("sustain_cutoff_threshold"))); err != nil || v < 2 {
			ini.Set("sustain_cutoff_threshold", "2")
		}
	}
	chartMeta(sections["Song"], ini)
	return s
}

// chartLyrics turns a .chart's lyrics into PART VOCALS with no sung notes: each lyric a lyric event,
// each line a phrase (note 105). YARG reads both through the same lyric code, so the saved song shows
// the same lines; like the .chart, it has no vocals part to play. A line still open at the end runs
// to a beat after the last note, as YARG closes it.
func chartLyrics(lines []chartEntry, sections map[string][]chartEntry, res int) *VocalTrack {
	tr := &VocalTrack{Name: "PART VOCALS"}
	has := false
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].tick < lines[j].tick })
	open := -1
	closeAt := func(t int) {
		if open >= 0 {
			tr.Spans = append(tr.Spans, Span{open, max(t, open+1), NotePhrase, gemVelocity, 0})
			open = -1
		}
	}
	for i := 0; i < len(lines); {
		t := lines[i].tick
		start, end := false, false
		for ; i < len(lines) && lines[i].tick == t; i++ {
			switch k := lines[i].kind; k {
			case "phrase_start":
				start = true
			case "phrase_end":
				end = true
			default:
				if l := strings.TrimPrefix(k, "lyric "); strings.TrimSpace(l) != "" {
					tr.Events = append(tr.Events, Event{Tick: t, Status: 0xFF, Meta: 0x05, Data: []byte(l)})
					has = true
				}
			}
		}
		if start || end {
			closeAt(t)
		}
		if start {
			open = t
		}
	}
	if open >= 0 {
		last := 0
		for name, es := range sections {
			if name == "Song" {
				continue
			}
			for _, e := range es {
				last = max(last, e.tick)
			}
		}
		closeAt(last + res + 1)
	}
	if !has {
		return nil
	}
	return tr
}

// chartMeta copies the song details a .chart's [Song] section holds into song.ini where song.ini
// doesn't have them, as YARG reads them from a .chart (song.ini wins).
func chartMeta(lines []chartEntry, ini *Ini) {
	for _, e := range lines {
		v := strings.TrimSpace(e.args[0])
		if v == "" {
			continue
		}
		f, numErr := strconv.ParseFloat(v, 64)
		missing := func(keys ...string) bool {
			for _, k := range keys {
				if strings.TrimSpace(ini.Get(k)) != "" {
					return false
				}
			}
			return true
		}
		switch e.kind {
		case "Name", "Artist", "Album", "Genre":
			if k := strings.ToLower(e.kind); missing(k) {
				ini.Set(k, v)
			}
		case "Charter":
			if missing("charter", "frets") {
				ini.Set("charter", v)
			}
		case "Year":
			v = strings.TrimSpace(strings.TrimPrefix(v, ","))
			if v != "" && missing("year") {
				ini.Set("year", v)
			}
		case "Difficulty":
			if _, err := strconv.Atoi(v); err == nil && missing("diff_band") {
				ini.Set("diff_band", v)
			}
		case "Offset":
			if numErr == nil && f != 0 && (missing("delay") || strings.TrimSpace(ini.Get("delay")) == "0") {
				ini.Set("delay", strconv.Itoa(int(f*1000)))
			}
		case "PreviewStart", "PreviewEnd":
			k := "preview_start_time"
			if e.kind == "PreviewEnd" {
				k = "preview_end_time"
			}
			if numErr == nil && f > 0 && missing(k) {
				ini.Set(k, strconv.Itoa(int(f*1000)))
			}
		}
	}
}

// ChartHopoThreshold is the natural HOPO distance in a .chart, as YARG.Core's IniSubEntry and its
// .chart reader.
func ChartHopoThreshold(res int, ini *Ini) int {
	t, set := hopoSetting(res, ini)
	if set {
		return t
	}
	return t + res/192
}

// MidHopoThreshold is the natural HOPO distance in a MIDI with this song.ini, as YARG's MIDI reader:
// one tick more than the setting.
func MidHopoThreshold(res int, ini *Ini) int {
	t, _ := hopoSetting(res, ini)
	return t + 1
}

// hopoSetting is IniSubEntry's HOPO threshold: hopo_frequency (set true), else eighthnote_hopo, else
// hopofreq 0..5, else a third of a beat.
func hopoSetting(res int, ini *Ini) (int, bool) {
	if f, err := strconv.Atoi(strings.TrimSpace(ini.Get("hopo_frequency"))); err == nil && f > 0 {
		return f, true
	}
	if ini.Has("eighthnote_hopo") {
		if e := strings.ToLower(strings.TrimSpace(ini.Get("eighthnote_hopo"))); e == "1" || e == "true" {
			return res / 2, false
		}
	} else if f, err := strconv.Atoi(strings.TrimSpace(ini.Get("hopofreq"))); err == nil && f >= 0 && f <= 5 {
		return 4 * res / []int{24, 16, 12, 8, 6, 4}[f], false
	}
	return res / 3, false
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

// chartFive reads one five-fret difficulty. threshold is the .chart's HOPO distance and midThreshold
// the one the saved MIDI will have; a note the MIDI rules would play differently (a different
// distance, or a HOPO after a chord holding its fret, which YARG plays as a strum in a MIDI) is
// forced to what the .chart plays.
func chartFive(lines []chartEntry, threshold, midThreshold int) (*FiveDiff, []Span) {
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
		natural, midHopo := false, false
		if i > 0 {
			cur, prev := lanesAt(t), lanesAt(ticks[i-1])
			shape := len(cur) == 1 && (len(prev) > 1 || prev[0] != cur[0])
			natural = shape && t-ticks[i-1] <= threshold
			midHopo = shape && t-ticks[i-1] <= midThreshold && !(len(prev) > 1 && slices.Contains(prev, cur[0]))
		}
		hopo := natural != flip[t] // what the .chart plays
		switch {
		case tap[t]:
			fd.Force[t] = ForceTap
		case hopo && (flip[t] || !midHopo):
			fd.Force[t] = ForceHopo
		case !hopo && (flip[t] || midHopo):
			fd.Force[t] = ForceStrum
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
	// MIDI has one tom marker for all difficulties, so where they disagree the hardest one decides.
	toms := map[[2]int]bool{}
	for d := 3; d >= 0; d-- {
		for i := range tr.Diffs[d] {
			h := &tr.Diffs[d][i]
			k := [2]int{h.Tick, h.Pad}
			if tom, ok := toms[k]; ok {
				h.Tom = tom
			} else {
				toms[k] = h.Tom
			}
		}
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
	// A MIDI without pro_drums is pro drums in YARG (cymbals unless marked tom); a .chart isn't.
	if !ini.Has("pro_drums") {
		ini.Set("pro_drums", map[bool]string{true: "True", false: "False"}[pro])
	}
	return tr
}

func isTrueText(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "1" || s == "true"
}
