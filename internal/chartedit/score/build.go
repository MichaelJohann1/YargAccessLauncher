package score

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/sinshu/go-meltysynth/meltysynth"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/edit"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// General MIDI programs the stems are played on.
const (
	pianoProgram = 0
	choirProgram = 52 // Choir Aahs
)

// Import makes a chart project from a score file: the chart (every difficulty), and audio stems
// rendered with the instrument sounds (the built-in ones when sf is nil): keys.wav for the keyboards, vocals.wav for the voices and
// song.wav for every other instrument. stage is told each step. It returns the project file and
// a sentence saying what became what.
func Import(file string, sf *meltysynth.SoundFont, stage func(string)) (string, string, error) {
	sc, pl, s, err := ChartFile(file, stage)
	if err != nil {
		return "", "", err
	}
	files, seconds, err := Stems(sc, pl, s, sf, stage)
	if err != nil {
		return "", "", err
	}
	part := "prokeys"
	if len(pl.Keys) == 0 {
		part = "vocals"
	}
	stage("Saving the project")
	out, err := project.CreateFrom(s, files, seconds, part)
	if err != nil {
		return "", "", err
	}
	return out, Summary(sc, pl), nil
}

// ChartFile reads a score and charts it (every difficulty).
func ChartFile(file string, stage func(string)) (*Score, *Plan, *song.Song, error) {
	stage("Reading the score")
	sc, err := Read(file)
	if err != nil {
		return nil, nil, nil, err
	}
	pl := Arrange(sc)
	if len(pl.Keys) == 0 && len(pl.Voices) == 0 {
		return nil, nil, nil, errors.New("This score has no piano or voice part, so there is nothing to chart. Pro keys come from keyboard parts and vocals from voice parts.")
	}
	stage("Charting")
	s := Chart(sc, pl)
	edit.FillEasier(s)
	return sc, pl, s, nil
}

// Stems renders a charted score's audio with the instrument sounds (the built-in ones when sf is
// nil): keys.wav for the keyboards, vocals.wav for the voices and song.wav for every other
// instrument. It returns them and their length in seconds.
func Stems(sc *Score, pl *Plan, s *song.Song, sf *meltysynth.SoundFont, stage func(string)) ([]sng.Packed, float64, error) {
	tm := s.TempoMap()
	seconds := tm.Time(sc.LastTick()) + 2
	var files []sng.Packed
	render := func(name string, lines []Line) error {
		stage("Making the " + name + " audio")
		b, err := Render(sf, tm, lines, seconds)
		if err != nil {
			return err
		}
		files = append(files, sng.Packed{Name: name + ".wav", Data: b})
		return nil
	}
	if len(pl.Keys) > 0 {
		var lines []Line
		for _, p := range pl.Keys {
			lines = append(lines, Line{Notes: p.Notes, Program: pianoProgram})
		}
		if err := render("keys", lines); err != nil {
			return nil, 0, err
		}
	}
	if len(pl.Voices) > 0 {
		var lines []Line
		for _, p := range pl.Voices {
			lines = append(lines, Line{Notes: p.Notes, Program: choirProgram})
		}
		if err := render("vocals", lines); err != nil {
			return nil, 0, err
		}
	}
	if len(pl.Other) > 0 {
		var lines []Line
		for _, p := range pl.Other {
			lines = append(lines, Line{Notes: p.Notes, Program: guessProgram(p), Drums: p.Drums})
		}
		if err := render("song", lines); err != nil {
			return nil, 0, err
		}
	}
	return files, seconds, nil
}

// Summary says what became what: "Pro keys and keys from Piano. Vocals from Soprano. ...".
func Summary(sc *Score, pl *Plan) string {
	names := func(ps []*Part) string {
		var n []string
		for _, p := range ps {
			name := p.Name
			if name == "" {
				name = "an unnamed part"
			}
			n = append(n, name)
		}
		return strings.Join(n, ", ")
	}
	var out []string
	if len(pl.Keys) > 0 {
		out = append(out, "Pro keys and keys from "+names(pl.Keys))
	}
	if len(pl.Voices) > 0 {
		out = append(out, "Vocals from "+names(pl.Voices[:1]))
	}
	if len(pl.Voices) > 1 {
		out = append(out, fmt.Sprintf("Harmonies from %s", names(pl.Voices[:min(3, len(pl.Voices))])))
	}
	if len(pl.Voices) > 3 {
		out = append(out, fmt.Sprintf("%d more voices are in the audio only, since YARG has three harmonies", len(pl.Voices)-3))
	}
	if len(pl.Other) > 0 {
		out = append(out, "In the backing audio only: "+names(pl.Other))
	}
	if len(sc.Marks) > 0 {
		out = append(out, fmt.Sprintf("%d sections", len(sc.Marks)))
	}
	return strings.Join(out, ". ")
}

// guessPrograms are General MIDI programs for parts whose file gives none, found by the MusicXML
// sound or the part's name. The first match wins, so the narrower names come first.
var guessPrograms = []struct {
	re   *regexp.Regexp
	prog int
}{
	{regexp.MustCompile(`(?i)(distort|overdrive)`), 30},
	{regexp.MustCompile(`(?i)fretless`), 35},
	{regexp.MustCompile(`(?i)(contrabass|double bass|upright bass|kontrabass|string bass)`), 32},
	{regexp.MustCompile(`(?i)(bass guitar|electric bass|\be\.? ?bass|\bel\.? ?bass|pluck\.bass|^\s*bass\b)`), 33},
	{regexp.MustCompile(`(?i)(electric guitar|\be\.? ?gtr|\be\.? ?guit|\bel\.? ?guitar|pluck\.guitar\.electric)`), 27},
	{regexp.MustCompile(`(?i)(classical guitar|nylon|pluck\.guitar\.nylon)`), 24},
	{regexp.MustCompile(`(?i)(guitar|gtr|guitare|gitarre|chitarra|guitarra|pluck\.guitar)`), 25},
}

var drumName = regexp.MustCompile(`(?i)(drum|percussion|kit)`)

// guessProgram is the part's program, or one guessed from its sound and name, or -1.
func guessProgram(p *Part) int {
	if p.Program >= 0 || p.Drums || drumName.MatchString(p.Name) {
		return p.Program
	}
	for _, g := range guessPrograms {
		if g.re.MatchString(p.Sound) || g.re.MatchString(p.Name) {
			return g.prog
		}
	}
	return -1
}
