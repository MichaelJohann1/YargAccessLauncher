package chartfile

import (
	"math"
	"sort"
	"strings"
)

// KeySegment is one stretch of the song in one key, from Start (seconds) to the next segment.
type KeySegment struct {
	Start float64
	Tonic int
	Minor bool
}

// Key change detection, the same as the mod's KeyDetect.DetectSegments: bars are grouped by the scale
// that fits them best, a change costing changePenalty, and a stretch is a new key only when it lasts
// minSegment seconds, has MinNotes notes and fits its own key better than the key before it. A move
// between a major key and its relative minor (the same notes) is not a change, and a song with more
// than maxSegments keys keeps one.
const (
	changePenalty = 5.0
	minSegment    = 15.0
	minMargin     = 0.4
	maxSegments   = 3
)

type pitch struct {
	time, weight float64
	class        int
}

// keyPitches lists the sung and pro keys notes a key is guessed from, in time order.
func keyPitches(byName map[string][]midiEvent, tempo *TempoMap) []pitch {
	var out []pitch
	for _, name := range []string{"PART VOCALS", "HARM1", "HARM2", "HARM3"} {
		events := byName[name]
		if len(events) == 0 {
			continue
		}
		lyric := map[int]string{}
		for _, e := range events {
			if e.kind == evText {
				lyric[e.tick] = strings.TrimRightFunc(e.text, pySpace)
			}
		}
		type sung struct{ a, b, note int }
		var notes []sung
		for note := 36; note < 85; note++ {
			for _, r := range ranges(events, note) {
				notes = append(notes, sung{r.a, r.b, note})
			}
		}
		sort.SliceStable(notes, func(i, j int) bool { return notes[i].a < notes[j].a })
		// As YARG reads them: a note whose lyric is "+" is a pitch slide, part of the note before it,
		// and that note's length runs to the end of its last slide. Only the first pitch counts.
		parent := -1
		for _, n := range notes {
			// YARG's lyric symbols: + is a pitch slide; #, ^ and * mark a note with no pitch. Other
			// symbols ($ % / - =) can sit around them.
			text := strings.Trim(lyric[n.a], "$%/-=")
			if strings.HasPrefix(text, "+") {
				if parent >= 0 {
					out[parent].weight = pmax(out[parent].weight, tempo.Time(n.b)-out[parent].time)
				}
				continue
			}
			if strings.HasSuffix(text, "#") || strings.HasSuffix(text, "^") || strings.HasSuffix(text, "*") {
				parent = -1
				continue
			}
			a := tempo.Time(n.a)
			out = append(out, pitch{a, pmax(0.1, tempo.Time(n.b)-a), n.note % 12})
			parent = len(out) - 1
		}
	}
	if keys := byName["PART REAL_KEYS_X"]; len(keys) > 0 {
		for note := 48; note < 73; note++ {
			for _, r := range ranges(keys, note) {
				a := tempo.Time(r.a)
				out = append(out, pitch{a, pmax(0.1, tempo.Time(r.b)-a), note % 12})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].time < out[j].time })
	return out
}

func bestKey(hist []float64) Key {
	best := math.Inf(-1)
	var result Key
	for tonic := 0; tonic < 12; tonic++ {
		for _, minor := range []bool{false, true} {
			profile := Major
			if minor {
				profile = Minor
			}
			if r := correlate(hist, profile, tonic); r > best {
				best, result = r, Key{tonic, minor}
			}
		}
	}
	return result
}

func fit(hist []float64, k Key) float64 {
	if k.Minor {
		return correlate(hist, Minor, k.Tonic)
	}
	return correlate(hist, Major, k.Tonic)
}

// collection is the set of notes a key uses: a major key and its relative minor share one.
func collection(k Key) int {
	if k.Minor {
		return (k.Tonic + 3) % 12
	}
	return k.Tonic
}

// keySegments returns the song's keys in order: one segment in the whole song's key unless the notes
// clearly change key. whole is the key of the whole song; nil gives nil.
func keySegments(notes []pitch, tempo *TempoMap, whole *Key) []KeySegment {
	if whole == nil {
		return nil
	}
	one := []KeySegment{{0, whole.Tonic, whole.Minor}}
	if len(notes) < 2*MinNotes {
		return one
	}
	var bars []float64
	for _, t := range tempo.Bars {
		if s := tempo.Time(t); len(bars) == 0 || s > bars[len(bars)-1] {
			bars = append(bars, s)
		}
	}
	if len(bars) < 2 {
		bars = bars[:0]
		for t := 0.0; t <= notes[len(notes)-1].time+2; t += 2 {
			bars = append(bars, t)
		}
	}
	nb := len(bars)
	hist := make([][]float64, nb)
	count := make([]int, nb)
	for i := range hist {
		hist[i] = make([]float64, 12)
	}
	bar := 0
	for _, p := range notes {
		for bar+1 < nb && bars[bar+1] <= p.time {
			bar++
		}
		hist[bar][p.class] += p.weight
		count[bar]++
	}

	sumMaj, sumMin := fsum(Major), fsum(Minor)
	logp := make([][]float64, 12)
	for s := 0; s < 12; s++ {
		logp[s] = make([]float64, 12)
		for pc := 0; pc < 12; pc++ {
			logp[s][pc] = math.Log(0.5*Major[((pc-s)%12+12)%12]/sumMaj + 0.5*Minor[((pc-s-9)%12+24)%12]/sumMin)
		}
	}

	// Best path through the bars (Viterbi), a change of set costing changePenalty.
	score := make([]float64, 12)
	from := make([][]int, nb)
	for i := 0; i < nb; i++ {
		from[i] = make([]int, 12)
		bestPrev := 0
		for s := 1; s < 12; s++ {
			if score[s] > score[bestPrev] {
				bestPrev = s
			}
		}
		next := make([]float64, 12)
		for s := 0; s < 12; s++ {
			emit := 0.0
			for pc := 0; pc < 12; pc++ {
				emit += hist[i][pc] * logp[s][pc]
			}
			if i > 0 && score[bestPrev]-changePenalty > score[s] {
				next[s], from[i][s] = score[bestPrev]-changePenalty+emit, bestPrev
			} else {
				next[s], from[i][s] = score[s]+emit, s
			}
		}
		score = next
	}
	path := make([]int, nb)
	last := 0
	for s := 1; s < 12; s++ {
		if score[s] > score[last] {
			last = s
		}
	}
	for i := nb - 1; i >= 0; i-- {
		path[i] = last
		last = from[i][last]
	}

	// Runs of bars in one set; short or thin ones join the run before them (the first: the one after).
	var runs [][2]int
	for i := 0; i < nb; i++ {
		if len(runs) > 0 && path[i] == path[i-1] {
			runs[len(runs)-1][1] = i + 1
		} else {
			runs = append(runs, [2]int{i, i + 1})
		}
	}
	end := math.Max(bars[nb-1], notes[len(notes)-1].time)
	for r := 0; r < len(runs) && len(runs) > 1; {
		n := 0
		for i := runs[r][0]; i < runs[r][1]; i++ {
			n += count[i]
		}
		stop := end
		if runs[r][1] < nb {
			stop = bars[runs[r][1]]
		}
		if n >= MinNotes && stop-bars[runs[r][0]] >= minSegment {
			r++
			continue
		}
		if r > 0 {
			runs[r-1][1] = runs[r][1]
			runs = append(runs[:r], runs[r+1:]...)
			r--
		} else {
			runs[1][0] = runs[0][0]
			runs = runs[1:]
		}
	}

	var result []KeySegment
	var prevHist []float64
	var prevKey Key
	for _, run := range runs {
		h := make([]float64, 12)
		for i := run[0]; i < run[1]; i++ {
			for pc := 0; pc < 12; pc++ {
				h[pc] += hist[i][pc]
			}
		}
		key := bestKey(h)
		if prevHist != nil {
			same := collection(key) == collection(prevKey)
			own, prev := fit(h, key)-fit(h, prevKey), fit(prevHist, prevKey)-fit(prevHist, key)
			clear := own >= minMargin && prev >= minMargin
			// Going back to a key the song was in before needs less proof.
			if !same && !clear && own >= minMargin/2 {
				for _, earlier := range result {
					if earlier.Tonic == key.Tonic && earlier.Minor == key.Minor {
						clear = true
					}
				}
			}
			if same || !clear {
				for pc := 0; pc < 12; pc++ {
					prevHist[pc] += h[pc]
				}
				continue
			}
		}
		start := 0.0
		if len(result) > 0 {
			start = bars[run[0]]
		}
		result = append(result, KeySegment{start, key.Tonic, key.Minor})
		prevHist, prevKey = h, key
	}
	if len(result) > 1 && len(result) <= maxSegments {
		return result
	}
	return one
}
