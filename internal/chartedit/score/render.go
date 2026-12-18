package score

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"

	"github.com/sinshu/go-meltysynth/meltysynth"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/netx"
)

// The instrument sounds: a General MIDI soundfont under the MIT licence, downloaded the first time a
// score is imported and kept for later imports.
const (
	soundFontURL  = "https://ftp.osuosl.org/pub/musescore/soundfont/MuseScore_General/MuseScore_General.sf2"
	soundFontSize = 215614036
)

// SoundFontPath is where the instrument sounds are kept, beside the chart editor's settings.
func SoundFontPath() string {
	return filepath.Join(filepath.Dir(project.StateDir), "sounds", "general-midi.sf2")
}

// HaveSoundFont says whether the instrument sounds are downloaded.
func HaveSoundFont() bool {
	st, err := os.Stat(SoundFontPath())
	return err == nil && st.Size() == soundFontSize
}

// LoadSoundFont downloads the instrument sounds when they are missing, then loads them.
func LoadSoundFont(progress netx.Progress, cancel <-chan struct{}) (*meltysynth.SoundFont, error) {
	path := SoundFontPath()
	if !HaveSoundFont() {
		if _, err := netx.Download(soundFontURL, path, progress, cancel, nil); err != nil {
			return nil, err
		}
		if !HaveSoundFont() {
			os.Remove(path)
			return nil, errors.New("The instrument sounds did not download completely. Try again.")
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return meltysynth.NewSoundFont(f)
}

// SampleRate is the rendered audio's sample rate.
const SampleRate = 44100

// Line is notes played on one General MIDI instrument.
type Line struct {
	Notes   []Note
	Program int
	Drums   bool
}

// Render plays lines on the soundfont and returns a 16-bit stereo WAV file, seconds long. The audio
// is scaled so its loudest moment is at 80 %. With no soundfont it uses the built-in sounds.
func Render(sf *meltysynth.SoundFont, tm *chartfile.TempoMap, lines []Line, seconds float64) ([]byte, error) {
	if sf == nil {
		return renderSimple(tm, lines, seconds), nil
	}
	settings := meltysynth.NewSynthesizerSettings(SampleRate)
	syn, err := meltysynth.NewSynthesizer(sf, settings)
	if err != nil {
		return nil, err
	}
	type event struct {
		at       int
		on       bool
		ch, key  int32
		velocity int32
	}
	var evs []event
	channels := map[int]int32{}
	next := int32(0)
	for _, l := range lines {
		ch := int32(9)
		if !l.Drums {
			prog := l.Program
			if prog < 0 {
				prog = 0
			}
			c, ok := channels[prog]
			if !ok {
				if next == 9 {
					next++
				}
				if next > 15 {
					next = 0
				}
				c = next
				next++
				channels[prog] = c
				syn.ProcessMidiMessage(c, 0xC0, int32(prog), 0)
			}
			ch = c
		}
		for _, n := range l.Notes {
			on := int(tm.Time(n.Tick) * SampleRate)
			off := int(tm.Time(n.Tick+n.Len) * SampleRate)
			vel := int32(n.Vel)
			if vel <= 0 {
				vel = 90
			}
			evs = append(evs, event{on, true, ch, int32(n.Pitch), min(127, vel)}, event{max(on+1, off), false, ch, int32(n.Pitch), 0})
		}
	}
	sort.SliceStable(evs, func(i, j int) bool {
		if evs[i].at != evs[j].at {
			return evs[i].at < evs[j].at
		}
		return !evs[i].on && evs[j].on
	})
	total := int(seconds * SampleRate)
	left := make([]float32, total)
	right := make([]float32, total)
	pos := 0
	for _, e := range evs {
		at := min(e.at, total)
		if at > pos {
			syn.Render(left[pos:at], right[pos:at])
			pos = at
		}
		if e.on {
			syn.NoteOn(e.ch, e.key, e.velocity)
		} else {
			syn.NoteOff(e.ch, e.key)
		}
	}
	if pos < total {
		syn.Render(left[pos:], right[pos:])
	}
	peak := float32(0)
	for i := range left {
		peak = max(peak, abs32(left[i]), abs32(right[i]))
	}
	gain := float32(1)
	if peak > 0 {
		gain = 0.8 / peak
	}
	return wav(left, right, gain), nil
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

// wav is a 16-bit stereo PCM WAV file of two channels.
func wav(left, right []float32, gain float32) []byte {
	n := len(left)
	out := make([]byte, 44+n*4)
	copy(out, "RIFF")
	binary.LittleEndian.PutUint32(out[4:], uint32(36+n*4))
	copy(out[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(out[16:], 16)
	binary.LittleEndian.PutUint16(out[20:], 1)
	binary.LittleEndian.PutUint16(out[22:], 2)
	binary.LittleEndian.PutUint32(out[24:], SampleRate)
	binary.LittleEndian.PutUint32(out[28:], SampleRate*4)
	binary.LittleEndian.PutUint16(out[32:], 4)
	binary.LittleEndian.PutUint16(out[34:], 16)
	copy(out[36:], "data")
	binary.LittleEndian.PutUint32(out[40:], uint32(n*4))
	for i := range n {
		for c, v := range [2]float32{left[i], right[i]} {
			s := math.Round(float64(v*gain) * 32767)
			s = math.Max(-32768, math.Min(32767, s))
			binary.LittleEndian.PutUint16(out[44+i*4+c*2:], uint16(int16(s)))
		}
	}
	return out
}
