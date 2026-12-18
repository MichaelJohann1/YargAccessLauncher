package project

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/library"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// Pad, Click and Edits are a project's audio edits (see library.EditsFile).
type (
	Pad   = library.Pad
	Click = library.Click
	Edits = library.Edits
)

// CountIn is bars of count-in before the song, at the opening tempo and time signature: the song
// moved that many bars later (sharing s.Ini, with the preview start moved too when set), the ticks it
// moved, and the pad the audio gets. Clicks are where chart time t plays the audio at t + delay
// (seconds).
func CountIn(s *song.Song, bars int, delay float64) (*song.Song, int, Pad, error) {
	sig := song.Sig{Num: 4, Den: 4}
	if len(s.Sigs) > 0 {
		sig = s.Sigs[0]
	}
	us := 500000
	if len(s.Tempos) > 0 {
		us = s.Tempos[0].US
	}
	beats := bars * max(1, sig.Num)
	beatTicks := s.Res * 4 / max(1, sig.Den)
	beatSec := float64(us) / 1e6 * 4 / float64(max(1, sig.Den))
	pad := Pad{Seconds: float64(beats) * beatSec, Ticks: beats * beatTicks}
	for b := range beats {
		if at := float64(b)*beatSec + delay; at >= 0 {
			pad.Clicks = append(pad.Clicks, Click{At: at, Accent: b%max(1, sig.Num) == 0})
		}
	}
	shifted, err := s.Shifted(beats * beatTicks)
	if err != nil {
		return nil, 0, Pad{}, err
	}
	if p, err := strconv.Atoi(strings.TrimSpace(shifted.Ini.Get("preview_start_time"))); err == nil && p > 0 {
		shifted.Ini.Set("preview_start_time", strconv.Itoa(p+int(pad.Seconds*1000)))
	}
	return shifted, beats * beatTicks, pad, nil
}

// RemoveCountIn takes count-ins off the song: ticks of chart at the start (seconds long) go and the
// rest moves earlier, with the preview start. A note in those ticks is a *song.NotesBefore.
func RemoveCountIn(s *song.Song, ticks int, seconds float64) (*song.Song, error) {
	cut, err := s.CutStart(ticks)
	if err != nil {
		return nil, err
	}
	if p, err := strconv.Atoi(strings.TrimSpace(cut.Ini.Get("preview_start_time"))); err == nil && p > 0 {
		cut.Ini.Set("preview_start_time", strconv.Itoa(max(0, p-int(seconds*1000))))
	}
	return cut, nil
}

// StemPads is the pads stem i of names plays: the clicks only in the stem ClickStem picks.
func StemPads(pads []Pad, names []string, i int) []Pad {
	if len(pads) == 0 || i == ClickStem(names) {
		return pads
	}
	out := make([]Pad, len(pads))
	for k, p := range pads {
		out[k] = Pad{Seconds: p.Seconds, Ticks: p.Ticks}
	}
	return out
}

// PadFrames is a pad's length in frames at rate.
func PadFrames(p Pad, rate int) int { return int(p.Seconds*float64(rate) + 0.5) }

// PadSamples is 16-bit stereo samples with the pads put in front, the first pad innermost, and each
// pad's clicks. Without pads it is samples itself.
func PadSamples(samples []int16, pads []Pad, rate int) []int16 {
	if len(pads) == 0 {
		return samples
	}
	lead := 0
	for _, p := range pads {
		lead += PadFrames(p, rate)
	}
	out := make([]int16, lead*2+len(samples))
	copy(out[lead*2:], samples)
	// A pad's clicks are timed in the stem as it was after that pad: the pads added later move them on.
	after := lead
	for _, p := range pads {
		after -= PadFrames(p, rate)
		for _, c := range p.Clicks {
			click(out, after+int(c.At*float64(rate)), c.Accent, rate)
		}
	}
	return out
}

// ClickStem is which stem carries the count-in clicks: the song stem, else the first.
func ClickStem(names []string) int {
	for i, n := range names {
		if strings.EqualFold(strings.TrimSuffix(n, filepath.Ext(n)), "song") {
			return i
		}
	}
	if len(names) == 0 {
		return -1
	}
	return 0
}

// IsStem says whether a file in a song is one of the stems the editor plays (not the preview or the
// crowd).
func IsStem(name string) bool {
	n := strings.ToLower(name)
	ext := filepath.Ext(n)
	return library.AudioExt[ext] && !library.SkipStems[strings.TrimSuffix(n, ext)]
}

// WAV is 16-bit stereo samples as a WAV file.
func WAV(samples []int16, rate int) []byte { return wavFile(samples, rate) }

// SaveEdits writes the song into its project file with its audio edits: every file already there
// stays as it is (deleted stems too, listed in the edits), add are put in, replacing files with the
// same names, and the edits file is written, or dropped when there are none.
func SaveEdits(file string, s *song.Song, ed Edits, add []sng.Packed) error {
	pkg, err := sng.Open(file)
	if err != nil {
		return err
	}
	var out []sng.Packed
	for _, f := range pkg.ReadAll() {
		if strings.EqualFold(f.Name, library.EditsFile) || packedIn(f.Name, add) {
			continue
		}
		out = append(out, f)
	}
	out = append(out, add...)
	if !ed.Empty() {
		out = append(out, sng.Packed{Name: library.EditsFile, Data: ed.JSON()})
	}
	return write(file, s, out)
}

func packedIn(name string, files []sng.Packed) bool {
	for _, f := range files {
		if strings.EqualFold(f.Name, name) {
			return true
		}
	}
	return false
}

// StemDecoder turns a stem's bytes into 16-bit stereo samples at the rate given with it.
type StemDecoder func(name string, data []byte) ([]int16, error)

// rendered is a project's files as YARG gets them: its audio edits put in. Deleted stems and the
// edits file are left out, and a stem with a count-in is written as WAV with the silence and clicks.
// Without edits it is nil.
func rendered(file string, decode StemDecoder, rate int) ([]sng.Packed, [][2]string, error) {
	pkg, err := sng.Open(file)
	if err != nil {
		return nil, nil, nil // not a package to look into: copied as it is
	}
	b, err := pkg.Read(library.EditsFile)
	if err != nil {
		return nil, nil, nil
	}
	ed := library.ParseEdits(b)
	var out []sng.Packed
	var names []string
	for _, f := range pkg.ReadAll() {
		if strings.EqualFold(f.Name, library.EditsFile) || IsStem(f.Name) && ed.IsRemoved(f.Name) {
			continue
		}
		if IsStem(f.Name) {
			names = append(names, f.Name)
		}
		out = append(out, f)
	}
	if len(ed.CountIn) > 0 {
		if decode == nil {
			return nil, nil, errors.New("the count-in can't be put in the audio here")
		}
		i := 0
		for k, f := range out {
			if !IsStem(f.Name) {
				continue
			}
			samples, err := decode(f.Name, f.Data)
			if err != nil {
				return nil, nil, errors.New("could not read " + f.Name + ": " + err.Error())
			}
			wav := strings.TrimSuffix(f.Name, filepath.Ext(f.Name)) + ".wav"
			out[k] = sng.Packed{Name: wav, Data: wavFile(PadSamples(samples, StemPads(ed.CountIn, names, i), rate), rate)}
			i++
		}
	}
	meta := make([][2]string, 0, len(pkg.Metadata))
	for _, k := range sortedKeys(pkg.Metadata) {
		meta = append(meta, [2]string{k, pkg.Metadata[k]})
	}
	return out, meta, nil
}

// errNoAudio is a count-in on a project without audio.
var errNoAudio = errors.New("The project has no audio to put the count-in on.")
