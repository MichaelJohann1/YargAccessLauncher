package cuesynth

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Settings is the mod's sound options that change the preview.
type Settings struct {
	// Look-ahead and Drums Look-ahead in milliseconds.
	LookAheadMs, DrumLookAheadMs int
	CueRepeats                   bool
	Mono                         bool    // Mono Sound: every cue in the centre
	ListenRepeat                 bool    // Play Style: Listen and Repeat (false: Play What You Hear)
	CallLength                   int     // Listen and Repeat: bars in each pattern, 1, 2 or 4
	Master                       float64 // 0..1
	Volumes                      map[string]float64
}

// DefaultSettings is the mod's defaults.
func DefaultSettings() *Settings {
	return &Settings{LookAheadMs: 300, DrumLookAheadMs: 200, CallLength: 2,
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

	s.LookAheadMs = msChoice(get("LookAheadMs", "300"), 300)
	s.DrumLookAheadMs = msChoice(get("DrumLookAheadMs", "200"), 200)
	s.CueRepeats = strings.ToLower(get("CueRepeats", "false")) == "true"
	s.Mono = strings.ToLower(get("MonoCues", "false")) == "true"
	// ModSettings: PlayMode is "repeat" or "hear" (anything else is put back to "hear"); CallLength
	// is "1", "2" or "4" (anything else is put back to "2"). Without CallLengthBars the saved value
	// counts notes, not bars, and the mod resets it to 2.
	s.ListenRepeat = get("PlayMode", "hear") == "repeat"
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

// msChoice is a Look-ahead setting in milliseconds, as the mod: one of its choices, else the default.
func msChoice(v string, def int) int {
	// Up to 300 ms, as the mod: a longer saved value is 300.
	switch n, _ := strconv.Atoi(v); {
	case n > 300:
		return 300
	case n == 150 || n == 200 || n == 250 || n == 300:
		return n
	}
	return def
}

// Lead is how far ahead of a note its sound plays, in seconds, as the mod's CueLead: the Look-ahead
// (or Drums Look-ahead) in real time. t is unused; the preview plays at full speed.
func (s *Settings) Lead(t float64, drums bool) float64 {
	if drums {
		return float64(s.DrumLookAheadMs) / 1000
	}
	return float64(s.LookAheadMs) / 1000
}

// LeadText is the look-ahead for the preview's summary: "300 millisecond".
func (s *Settings) LeadText(drums bool) string {
	return strconv.Itoa(int(s.Lead(0, drums)*1000+0.5)) + " millisecond"
}
