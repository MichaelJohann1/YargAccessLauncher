package score

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// ReadMIDI reads a standard MIDI file. Each channel of each track is a part, named after its track.
// Lyric events (or, in karaoke files with none, the text events) become the lyrics of the notes
// they start on; markers become sections.
func ReadMIDI(data []byte) (*Score, error) {
	div, tracks, err := song.ReadSMF(data)
	if err != nil {
		return nil, errors.New("This is not a MIDI file, or it is damaged.")
	}
	if div <= 0 {
		return nil, errors.New("This MIDI file counts time in frames, which can't be read. Save it with beats instead.")
	}
	at := func(t int) int { return int((int64(t)*song.Resolution + int64(div)/2) / int64(div)) }
	sc := &Score{}
	for ti, tr := range tracks {
		type held struct{ tick, vel int }
		open := map[[2]int][]held{}
		program := map[int]int{}
		parts := map[int]*Part{}
		var chans []int
		var lyrics, texts []Mark
		for _, e := range tr.Events {
			tick := at(e.Tick)
			switch {
			case e.Status == 0xFF:
				switch e.Meta {
				case 0x51:
					if len(e.Data) == 3 {
						us := int(e.Data[0])<<16 | int(e.Data[1])<<8 | int(e.Data[2])
						sc.Tempos = append(sc.Tempos, song.Tempo{Tick: tick, US: us})
					}
				case 0x58:
					if len(e.Data) >= 2 && e.Data[1] < 8 {
						sc.Sigs = append(sc.Sigs, song.Sig{Tick: tick, Num: int(e.Data[0]), Den: 1 << e.Data[1]})
					}
				case 0x05:
					lyrics = append(lyrics, Mark{tick, string(e.Data)})
				case 0x01:
					texts = append(texts, Mark{tick, string(e.Data)})
				case 0x06:
					if t := strings.TrimSpace(string(e.Data)); t != "" {
						sc.Marks = append(sc.Marks, Mark{tick, t})
					}
				}
			case e.Status&0xF0 == 0xC0 && len(e.Data) >= 1:
				program[int(e.Status&0x0F)] = int(e.Data[0])
			case e.Status&0xF0 == 0x90 && len(e.Data) == 2 && e.Data[1] > 0:
				ch := int(e.Status & 0x0F)
				k := [2]int{ch, int(e.Data[0])}
				open[k] = append(open[k], held{tick, int(e.Data[1])})
			case len(e.Data) == 2 && (e.Status&0xF0 == 0x80 || e.Status&0xF0 == 0x90):
				ch := int(e.Status & 0x0F)
				k := [2]int{ch, int(e.Data[0])}
				if len(open[k]) == 0 {
					continue
				}
				h := open[k][0]
				open[k] = open[k][1:]
				p := parts[ch]
				if p == nil {
					p = &Part{Name: tr.Name, Program: -1, Drums: ch == 9}
					if pr, ok := program[ch]; ok {
						p.Program = pr
					}
					parts[ch] = p
					chans = append(chans, ch)
				}
				p.Notes = append(p.Notes, Note{Tick: h.tick, Len: max(1, tick-h.tick), Pitch: int(e.Data[0]), Vel: h.vel})
			}
		}
		if len(lyrics) == 0 {
			for _, t := range texts {
				if s := t.Text; s != "" && s[0] != '@' && !strings.HasPrefix(s, "[") {
					lyrics = append(lyrics, t)
				}
			}
		}
		var mine []*Part
		for _, ch := range chans {
			p := parts[ch]
			if p.Name == "" {
				p.Name = fmt.Sprintf("Track %d", ti+1)
			}
			if len(chans) > 1 {
				p.Name = fmt.Sprintf("%s, channel %d", p.Name, ch+1)
			}
			mine = append(mine, p)
		}
		attachLyrics(mine, midiLyrics(lyrics))
		sc.Parts = append(sc.Parts, mine...)
	}
	sc.finish()
	return sc, nil
}

// midiLyrics makes MIDI lyric events into YARG's form. A syllable with a space after it, or before
// the next one, ends a word; a syllable without one joins the next with a hyphen. Karaoke line
// marks (/ and \) are dropped.
func midiLyrics(ls []Mark) []Mark {
	spaced := false
	for _, l := range ls {
		if strings.ContainsAny(l.Text, " \t") {
			spaced = true
		}
	}
	var out []Mark
	for i, l := range ls {
		raw := strings.Map(func(r rune) rune {
			if r == '/' || r == '\\' || r == '\r' || r == '\n' {
				return ' '
			}
			return r
		}, l.Text)
		t := cleanLyric(raw)
		if t == "" {
			continue
		}
		wordEnd := !spaced || strings.HasSuffix(raw, " ") || strings.HasSuffix(t, "-") ||
			i+1 >= len(ls) || strings.HasPrefix(ls[i+1].Text, " ") || strings.HasPrefix(ls[i+1].Text, "/") ||
			strings.HasPrefix(ls[i+1].Text, `\`)
		if !wordEnd {
			t += "-"
		}
		out = append(out, Mark{l.Tick, t})
	}
	return out
}

// cleanLyric trims a syllable and takes out the characters YARG reads as lyric symbols.
func cleanLyric(s string) string {
	s = strings.TrimFunc(s, unicode.IsSpace)
	s = strings.Map(func(r rune) rune {
		switch r {
		case '#', '^', '$', '+', '=', '%', '*':
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// attachLyrics puts each lyric on the note it starts on (within a thirty-second note), in the first
// of the parts that has one there.
func attachLyrics(parts []*Part, lyrics []Mark) {
	tol := song.Resolution / 8
	for _, l := range lyrics {
		for _, p := range parts {
			best, dist := -1, tol+1
			for i, n := range p.Notes {
				d := n.Tick - l.Tick
				if d < 0 {
					d = -d
				}
				if d < dist && p.Notes[i].Lyric == "" {
					best, dist = i, d
				}
			}
			if best >= 0 {
				p.Notes[best].Lyric = l.Text
				break
			}
		}
	}
}
