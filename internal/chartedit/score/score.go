// Package score reads a score (a MIDI file or MusicXML) and makes a chart from it: the piano becomes
// pro keys and five-lane keys, the voices become vocals and harmonies with their lyrics, and the
// tempo, time signatures and rehearsal marks come with them. It also renders the parts to audio
// with a General MIDI soundfont, so the chart has stems to play along to.
package score

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// Score is a piece as read: its parts with their notes in ticks at song.Resolution, its tempo and
// time signature changes and its rehearsal marks.
type Score struct {
	Title, Composer string
	Tempos          []song.Tempo
	Sigs            []song.Sig
	Marks           []Mark
	Parts           []*Part
}

// Mark is a rehearsal mark or MIDI marker: a section name at a tick.
type Mark struct {
	Tick int
	Text string
}

// Part is one instrument or voice.
type Part struct {
	Name string
	// Sound is the MusicXML instrument sound ("keyboard.piano", "voice.soprano"), when the file has one.
	Sound string
	// Program is the General MIDI program, 0 to 127, or -1 when the file gives none.
	Program int
	Drums   bool
	Notes   []Note
}

// Note is one note: MIDI pitch, velocity, and the lyric sung on it as YARG writes lyrics (a hyphen
// at the end joins the next syllable). Voice is the MusicXML voice, so two voices on one staff
// can be told apart.
type Note struct {
	Tick, Len, Pitch, Vel int
	Lyric                 string
	Voice                 string
}

// Extensions is the file types Read takes.
var Extensions = []string{".mid", ".midi", ".kar", ".musicxml", ".xml", ".mxl"}

// Read reads a MIDI file, a MusicXML file or a compressed MusicXML (.mxl) file.
func Read(file string) (*Score, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var sc *Score
	switch strings.ToLower(filepath.Ext(file)) {
	case ".mid", ".midi", ".kar":
		sc, err = ReadMIDI(data)
	case ".mxl":
		if data, err = unzipMXL(data); err == nil {
			sc, err = ReadMusicXML(data)
		}
	case ".musicxml", ".xml":
		sc, err = ReadMusicXML(data)
	default:
		return nil, errors.New("Choose a MIDI file (.mid) or a MusicXML file (.musicxml, .xml or .mxl).")
	}
	if err != nil {
		return nil, err
	}
	if sc.Title == "" {
		sc.Title = strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	}
	return sc, nil
}

// unzipMXL is the score inside a compressed MusicXML file: the root file META-INF/container.xml
// names, or else the first MusicXML file in it.
func unzipMXL(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.New("This .mxl file is damaged.")
	}
	read := func(f *zip.File) ([]byte, error) {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}
	root := ""
	for _, f := range zr.File {
		if strings.EqualFold(f.Name, "META-INF/container.xml") {
			if b, err := read(f); err == nil {
				root = containerRoot(b)
			}
		}
	}
	for _, f := range zr.File {
		if root != "" && f.Name == root {
			return read(f)
		}
	}
	for _, f := range zr.File {
		ext := strings.ToLower(path.Ext(f.Name))
		if !strings.HasPrefix(f.Name, "META-INF/") && (ext == ".xml" || ext == ".musicxml") {
			return read(f)
		}
	}
	return nil, errors.New("This .mxl file has no score in it.")
}

// containerRoot is the first root file META-INF/container.xml names.
func containerRoot(b []byte) string {
	var c struct {
		Files []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if xml.Unmarshal(b, &c) != nil || len(c.Files) == 0 {
		return ""
	}
	return c.Files[0].Path
}

// finish sorts the tempo and time signature changes (one per tick, the last kept), makes sure both
// start at tick 0 and sorts each part's notes.
func (sc *Score) finish() {
	sort.SliceStable(sc.Tempos, func(i, j int) bool { return sc.Tempos[i].Tick < sc.Tempos[j].Tick })
	var tempos []song.Tempo
	for _, t := range sc.Tempos {
		if t.US <= 0 {
			continue
		}
		if n := len(tempos); n > 0 && tempos[n-1].Tick == t.Tick {
			tempos[n-1] = t
			continue
		}
		tempos = append(tempos, t)
	}
	if len(tempos) == 0 || tempos[0].Tick > 0 {
		tempos = append([]song.Tempo{{Tick: 0, US: 500000}}, tempos...)
	}
	sc.Tempos = tempos
	sort.SliceStable(sc.Sigs, func(i, j int) bool { return sc.Sigs[i].Tick < sc.Sigs[j].Tick })
	var sigs []song.Sig
	for _, g := range sc.Sigs {
		if g.Num <= 0 || g.Den <= 0 {
			continue
		}
		if n := len(sigs); n > 0 && sigs[n-1].Tick == g.Tick {
			sigs[n-1] = g
			continue
		}
		if n := len(sigs); n > 0 && sigs[n-1].Num == g.Num && sigs[n-1].Den == g.Den {
			continue
		}
		sigs = append(sigs, g)
	}
	if len(sigs) == 0 || sigs[0].Tick > 0 {
		sigs = append([]song.Sig{{Tick: 0, Num: 4, Den: 4}}, sigs...)
	}
	sc.Sigs = sigs
	sort.SliceStable(sc.Marks, func(i, j int) bool { return sc.Marks[i].Tick < sc.Marks[j].Tick })
	var parts []*Part
	for _, p := range sc.Parts {
		if len(p.Notes) == 0 {
			continue
		}
		sort.SliceStable(p.Notes, func(i, j int) bool {
			a, b := p.Notes[i], p.Notes[j]
			if a.Tick != b.Tick {
				return a.Tick < b.Tick
			}
			return a.Pitch > b.Pitch
		})
		parts = append(parts, p)
	}
	sc.Parts = parts
}

// LastTick is where the last note ends.
func (sc *Score) LastTick() int {
	last := 0
	for _, p := range sc.Parts {
		for _, n := range p.Notes {
			last = max(last, n.Tick+n.Len)
		}
	}
	return last
}
