package cuesynth

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
)

// Settings is the mod's sound options that change the preview.
type Settings struct {
	// Look-ahead and Drums Look-ahead: 16, 8 or 4 for a sixteenth, eighth or quarter note.
	LookAheadNote, DrumLookAheadNote int
	// The chart's tempo map, which a note value is measured along (Lead). Set by the preview.
	Tempo        *chartfile.TempoMap
	CueRepeats   bool
	Mono         bool // Mono Sound: every cue in the centre
	BeatTicks    bool
	ListenRepeat bool    // Play Style: Listen and Repeat (false: Play What You Hear)
	CallLength   int     // Listen and Repeat: bars in each pattern, 1, 2 or 4
	Master       float64 // 0..1
	Volumes      map[string]float64
}

// DefaultSettings is the mod's defaults.
func DefaultSettings() *Settings {
	return &Settings{LookAheadNote: 8, DrumLookAheadNote: 8, BeatTicks: true, ListenRepeat: true, CallLength: 2,
		Master: 1.0, Volumes: map[string]float64{}}
}

// Volume is one cue's volume, 0..1 (1 when it was never set).
func (s *Settings) Volume(cueID string) float64 {
	if v, ok := s.Volumes[cueID]; ok {
		return v
	}
	return 1.0
}

var sectionRe = regexp.MustCompile(`^\[(.+)\]$`)

// ReadSettings reads the [YargAccess] section of the game's UserData/MelonPreferences.cfg. Defaults
// when it is missing.
func ReadSettings(gameDir string) *Settings {
	s := DefaultSettings()
	raw, err := os.ReadFile(filepath.Join(gameDir, "UserData", "MelonPreferences.cfg"))
	if err != nil {
		return s
	}
	section := ""
	values := map[string]string{}
	var order []string
	for _, line := range pySplitLines(decodeUTF8Sig(raw)) {
		line = pyStrip(line)
		if m := sectionRe.FindStringSubmatch(line); m != nil {
			section = m[1]
			continue
		}
		if section != "YargAccess" || !strings.Contains(line, "=") || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, _ := strings.Cut(line, "=")
		k = pyStrip(k)
		if _, seen := values[k]; !seen {
			order = append(order, k)
		}
		values[k] = strings.Trim(pyStrip(v), `"`)
	}
	num := func(key string, def float64) float64 {
		v, ok := values[key]
		if !ok {
			return def
		}
		if f, ok := pyFloat(v); ok {
			return f
		}
		return def
	}
	get := func(key, def string) string {
		if v, ok := values[key]; ok {
			return v
		}
		return def
	}
	clamp := func(v float64) float64 { return pmax(0.0, pmin(100.0, v)) / 100 }

	s.LookAheadNote = noteDivision(get("LookAheadNote", "eighth"))
	s.DrumLookAheadNote = noteDivision(get("DrumLookAheadNote", "eighth"))
	s.CueRepeats = strings.ToLower(get("CueRepeats", "false")) == "true"
	s.Mono = strings.ToLower(get("MonoCues", "false")) == "true"
	s.BeatTicks = strings.ToLower(get("BeatTicks", "true")) == "true"
	// ModSettings: PlayMode is "repeat" or "hear" (anything else is put back to "repeat"); CallLength
	// is "1", "2" or "4" (anything else is put back to "2"). Without CallLengthBars the saved value
	// counts notes, not bars, and the mod resets it to 2.
	s.ListenRepeat = get("PlayMode", "repeat") != "hear"
	length := get("CallLength", "2")
	if strings.ToLower(get("CallLengthBars", "false")) != "true" {
		length = "2"
	}
	switch length {
	case "1":
		s.CallLength = 1
	case "4":
		s.CallLength = 4
	default:
		s.CallLength = 2
	}
	s.Master = clamp(num("CueVolume", 100))
	for _, k := range order {
		if strings.HasPrefix(k, "Volume_") {
			s.Volumes[k[7:]] = clamp(num(k, 100))
		}
	}
	return s
}

// noteDivision is a Look-ahead setting as 16, 8 or 4; anything else is the default, an eighth note.
func noteDivision(v string) int {
	switch v {
	case "sixteenth":
		return 16
	case "quarter":
		return 4
	}
	return 8
}

// Lead is how far ahead of a note at song time t its sound plays, in seconds, as the mod's
// CueLead.Before: the note value measured back from the note along the tempo map, so it follows
// tempo changes (at 120 beats per minute without a tempo map).
func (s *Settings) Lead(t float64, drums bool) float64 {
	div := s.division(drums)
	m := s.Tempo
	if m == nil || m.Resolution <= 0 || len(m.Tempos) == 0 {
		return 2.0 / float64(div)
	}
	res := float64(m.Resolution)
	at := m.TickAt(t)
	if m.Time(at) < t-1e-9 {
		at++
	}
	pos := float64(at) - 4*res/float64(div)
	var start float64
	if pos >= 0 {
		start = m.Time(int(math.Round(pos)))
	} else {
		// Before the first tick: carry on at the first tempo.
		perTick := (m.Time(m.Resolution) - m.Time(0)) / res
		start = m.Time(0) + pos*perTick
	}
	return math.Max(0, m.Time(at)-start)
}

// LeadText is the look-ahead for the preview's summary: "eighth note".
func (s *Settings) LeadText(drums bool) string {
	switch s.division(drums) {
	case 16:
		return "sixteenth note"
	case 4:
		return "quarter note"
	}
	return "eighth note"
}

// division is the Look-ahead (or Drums Look-ahead) as 16, 8 or 4.
func (s *Settings) division(drums bool) int {
	div := s.LookAheadNote
	if drums {
		div = s.DrumLookAheadNote
	}
	if div != 16 && div != 4 {
		return 8
	}
	return div
}
