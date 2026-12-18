package score

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

type xmlScore struct {
	XMLName  xml.Name
	Work     string `xml:"work>work-title"`
	Movement string `xml:"movement-title"`
	Creators []struct {
		Type string `xml:"type,attr"`
		Text string `xml:",chardata"`
	} `xml:"identification>creator"`
	PartList []struct {
		ID          string `xml:"id,attr"`
		Name        string `xml:"part-name"`
		Instruments []struct {
			Name  string `xml:"instrument-name"`
			Sound string `xml:"instrument-sound"`
		} `xml:"score-instrument"`
		Midi []struct {
			Channel int `xml:"midi-channel"`
			Program int `xml:"midi-program"`
		} `xml:"midi-instrument"`
	} `xml:"part-list>score-part"`
	Parts []struct {
		ID       string `xml:"id,attr"`
		Measures []struct {
			Items []xmlItem `xml:",any"`
		} `xml:"measure"`
	} `xml:"part"`
}

// xmlItem is any element of a measure: attributes, note, backup, forward, direction or sound.
type xmlItem struct {
	XMLName   xml.Name
	Divisions float64 `xml:"divisions"`
	Times     []struct {
		Beats    string `xml:"beats"`
		BeatType string `xml:"beat-type"`
	} `xml:"time"`
	Chord *struct{} `xml:"chord"`
	Rest  *struct{} `xml:"rest"`
	Grace *struct{} `xml:"grace"`
	Cue   *struct{} `xml:"cue"`
	Pitch *struct {
		Step   string  `xml:"step"`
		Alter  float64 `xml:"alter"`
		Octave int     `xml:"octave"`
	} `xml:"pitch"`
	Duration float64 `xml:"duration"`
	Voice    string  `xml:"voice"`
	Ties     []struct {
		Type string `xml:"type,attr"`
	} `xml:"tie"`
	Lyrics []struct {
		Number   string   `xml:"number,attr"`
		Syllabic string   `xml:"syllabic"`
		Texts    []string `xml:"text"`
	} `xml:"lyric"`
	NoteDyn float64 `xml:"dynamics,attr"`
	Sounds  []struct {
		Tempo    float64 `xml:"tempo,attr"`
		Dynamics float64 `xml:"dynamics,attr"`
	} `xml:"sound"`
	Rehearsals []string `xml:"direction-type>rehearsal"`
	Dynamics   []struct {
		Marks []struct {
			XMLName xml.Name
		} `xml:",any"`
	} `xml:"direction-type>dynamics"`
	Offset float64 `xml:"offset"`
	// a <sound> straight in the measure
	Tempo float64 `xml:"tempo,attr"`
}

var stepPitch = map[string]int{"C": 0, "D": 2, "E": 4, "F": 5, "G": 7, "A": 9, "B": 11}

var dynVel = map[string]int{"pppp": 20, "ppp": 30, "pp": 42, "p": 55, "mp": 68, "mf": 82, "f": 96, "ff": 110,
	"fff": 120, "ffff": 127, "sf": 105, "sfz": 105, "fz": 105, "fp": 96, "rf": 100, "rfz": 100, "sffz": 115}

// ReadMusicXML reads a partwise MusicXML score. Repeats are not played out: the notes are read once,
// in the order written.
func ReadMusicXML(data []byte) (*Score, error) {
	if bytes.HasPrefix(data, []byte{0xFF, 0xFE}) || bytes.HasPrefix(data, []byte{0xFE, 0xFF}) {
		if u, _, err := transform.Bytes(unicode.BOMOverride(unicode.UTF8.NewDecoder()), data); err == nil {
			data = u
		}
	}
	var x xmlScore
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = func(label string, in io.Reader) (io.Reader, error) { return in, nil }
	if err := d.Decode(&x); err != nil {
		return nil, errors.New("This MusicXML file could not be read: " + err.Error())
	}
	if x.XMLName.Local == "score-timewise" {
		return nil, errors.New("This MusicXML file is written measure by measure (timewise). Export it part by part instead.")
	}
	if x.XMLName.Local != "score-partwise" || len(x.Parts) == 0 {
		return nil, errors.New("This file is not a MusicXML score.")
	}
	sc := &Score{Title: strings.TrimSpace(x.Work)}
	if sc.Title == "" {
		sc.Title = strings.TrimSpace(x.Movement)
	}
	for _, c := range x.Creators {
		if c.Type == "composer" && sc.Composer == "" {
			sc.Composer = strings.TrimSpace(c.Text)
		}
	}

	// The first pass finds how long each measure is (the furthest any part reaches in it, or the time
	// signature's length when nothing is written), so every part's measures start together.
	nMeasures := 0
	for _, p := range x.Parts {
		nMeasures = max(nMeasures, len(p.Measures))
	}
	lengths := make([]float64, nMeasures)
	sigAt := make([]*song.Sig, nMeasures)
	for pi, p := range x.Parts {
		div := 1.0
		for mi, m := range p.Measures {
			pos, reach := 0.0, 0.0
			for _, it := range m.Items {
				switch it.XMLName.Local {
				case "attributes":
					if it.Divisions > 0 {
						div = it.Divisions
					}
					for _, t := range it.Times {
						num := sumBeats(t.Beats)
						den, _ := strconv.Atoi(strings.TrimSpace(t.BeatType))
						if pi == 0 && num > 0 && den > 0 {
							sigAt[mi] = &song.Sig{Num: num, Den: den}
						}
					}
				case "note":
					if it.Grace != nil || it.Chord != nil {
						continue
					}
					pos += it.Duration / div * song.Resolution
				case "backup":
					pos -= it.Duration / div * song.Resolution
				case "forward":
					pos += it.Duration / div * song.Resolution
				}
				reach = math.Max(reach, pos)
			}
			lengths[mi] = math.Max(lengths[mi], reach)
		}
	}
	starts := make([]int, nMeasures+1)
	sig := song.Sig{Num: 4, Den: 4}
	for mi := range nMeasures {
		if sigAt[mi] != nil {
			sig = *sigAt[mi]
			sc.Sigs = append(sc.Sigs, song.Sig{Tick: starts[mi], Num: sig.Num, Den: sig.Den})
		}
		l := int(math.Round(lengths[mi]))
		if l <= 0 {
			l = sig.Num * song.Resolution * 4 / sig.Den
		}
		starts[mi+1] = starts[mi] + l
	}
	// A pickup measure that is shorter than its time signature gets its own signature, so the bar
	// lines after it fall where the score has them.
	if nMeasures > 1 && sigAt[0] != nil {
		full := sigAt[0].Num * song.Resolution * 4 / sigAt[0].Den
		if l := starts[1]; l > 0 && l < full && l%(song.Resolution/2) == 0 {
			sc.Sigs[0] = song.Sig{Tick: 0, Num: l / (song.Resolution / 2), Den: 8}
			if l%song.Resolution == 0 {
				sc.Sigs[0] = song.Sig{Tick: 0, Num: l / song.Resolution, Den: 4}
			}
			if sigAt[1] == nil {
				sc.Sigs = append(sc.Sigs, song.Sig{Tick: starts[1], Num: sigAt[0].Num, Den: sigAt[0].Den})
			}
		}
	}

	info := map[string]int{}
	for i, pl := range x.PartList {
		info[pl.ID] = i
	}
	marked := map[int]bool{}
	for _, p := range x.Parts {
		part := &Part{Program: -1}
		if i, ok := info[p.ID]; ok {
			pl := x.PartList[i]
			part.Name = strings.TrimSpace(pl.Name)
			for _, in := range pl.Instruments {
				if part.Sound == "" {
					part.Sound = strings.TrimSpace(in.Sound)
				}
				if part.Name == "" {
					part.Name = strings.TrimSpace(in.Name)
				}
			}
			for _, m := range pl.Midi {
				if m.Program > 0 && part.Program < 0 {
					part.Program = m.Program - 1
				}
				if m.Channel == 10 {
					part.Drums = true
				}
			}
		}
		if part.Name == "" {
			part.Name = p.ID
		}
		div, vel := 1.0, 82
		tied := map[[2]string]int{} // voice and pitch: the note a tie carries on
		for mi, m := range p.Measures {
			base := float64(starts[mi])
			pos, last := 0.0, 0.0
			for _, it := range m.Items {
				switch it.XMLName.Local {
				case "attributes":
					if it.Divisions > 0 {
						div = it.Divisions
					}
				case "backup":
					pos -= it.Duration / div * song.Resolution
				case "forward":
					pos += it.Duration / div * song.Resolution
				case "sound":
					if it.Tempo > 0 {
						sc.Tempos = append(sc.Tempos, song.Tempo{Tick: int(base + pos), US: int(6e7/it.Tempo + 0.5)})
					}
				case "direction":
					at := int(math.Round(base + pos + it.Offset/div*song.Resolution))
					for _, s := range it.Sounds {
						if s.Tempo > 0 {
							sc.Tempos = append(sc.Tempos, song.Tempo{Tick: at, US: int(6e7/s.Tempo + 0.5)})
						}
						if s.Dynamics > 0 {
							vel = clampVel(int(s.Dynamics * 0.9))
						}
					}
					for _, dy := range it.Dynamics {
						for _, mk := range dy.Marks {
							if v, ok := dynVel[mk.XMLName.Local]; ok {
								vel = v
							}
						}
					}
					for _, r := range it.Rehearsals {
						if r = strings.TrimSpace(r); r != "" && !marked[at] {
							marked[at] = true
							sc.Marks = append(sc.Marks, Mark{at, r})
						}
					}
				case "note":
					if it.Grace != nil || it.Cue != nil {
						continue
					}
					dur := it.Duration / div * song.Resolution
					start := pos
					if it.Chord != nil {
						start = last
					} else {
						last = pos
						pos += dur
					}
					if it.Rest != nil || it.Pitch == nil {
						continue
					}
					pitch := 12*(it.Pitch.Octave+1) + stepPitch[strings.ToUpper(strings.TrimSpace(it.Pitch.Step))] + int(math.Round(it.Pitch.Alter))
					tick := int(math.Round(base + start))
					end := int(math.Round(base + start + dur))
					key := [2]string{it.Voice, strconv.Itoa(pitch)}
					stop, begin := false, false
					for _, t := range it.Ties {
						stop = stop || t.Type == "stop"
						begin = begin || t.Type == "start"
					}
					if i, ok := tied[key]; ok && stop {
						part.Notes[i].Len = max(part.Notes[i].Len, end-part.Notes[i].Tick)
						if !begin {
							delete(tied, key)
						}
						continue
					}
					n := Note{Tick: tick, Len: max(1, end-tick), Pitch: pitch, Vel: vel, Voice: it.Voice}
					if it.NoteDyn > 0 {
						n.Vel = clampVel(int(it.NoteDyn * 0.9))
					}
					n.Lyric = xmlLyric(it)
					part.Notes = append(part.Notes, n)
					if begin {
						tied[key] = len(part.Notes) - 1
					}
				}
			}
		}
		sc.Parts = append(sc.Parts, part)
	}
	sc.finish()
	return sc, nil
}

// xmlLyric is a note's first verse lyric in YARG's form.
func xmlLyric(it xmlItem) string {
	for _, l := range it.Lyrics {
		if l.Number != "" && l.Number != "1" && len(it.Lyrics) > 1 {
			continue
		}
		t := cleanLyric(strings.Join(l.Texts, " "))
		if t == "" {
			return ""
		}
		if s := strings.TrimSpace(l.Syllabic); (s == "begin" || s == "middle") && !strings.HasSuffix(t, "-") {
			t += "-"
		}
		return t
	}
	return ""
}

// sumBeats reads a time signature's beats, which may be a sum like 3+2.
func sumBeats(s string) int {
	n := 0
	for _, f := range strings.Split(s, "+") {
		v, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil {
			return 0
		}
		n += v
	}
	return n
}

func clampVel(v int) int { return min(127, max(1, v)) }
