package edit

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

// Editor settings (F3, or the Chart editor settings button outside a chart): the things that are
// set once and rarely changed, in two tabs. Editor has the editor's own switches; Play Styles is
// what P plays, with the same choices and texts as YargAccess in the game. All are kept in the prefs.

// Setting is one setting in the dialog: a drop-down when Choices is set, else a text box. Tip is
// its tooltip, also read by the screen reader as the control's description.
type Setting struct {
	Tab, Label string
	Choices    []string
	Index      int
	Text       string
	ReadOnly   bool
	Tip        string
	Calibrate  bool // the text box has a Calibrate timing button beside it that fills it in
}

var offOn = []string{"Off", "On"}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

const (
	setMetronome = iota
	setNoteSounds
	setStageSpeech
	setStyle
	setCallLength
	setCueRepeats
	setLead
	setDrumLead
	setWindow
	setCalibration
	setControllers // only in a chart
)

var callLengths = []int{1, 2, 4}

// leadChoices are the mod's Look-ahead choices in milliseconds.
var leadChoices = []int{150, 200, 250, 300}

func leadLabels(recommended int) []string {
	out := make([]string, len(leadChoices))
	for i, ms := range leadChoices {
		out[i] = fmt.Sprintf("%d milliseconds", ms)
		if ms == recommended {
			out[i] += ", recommended"
		}
	}
	return out
}

func leadIndex(ms int) int {
	for i, c := range leadChoices {
		if c == ms {
			return i
		}
	}
	return len(leadChoices) - 1
}

// validLead is a saved look-ahead the dialog can show; anything else is the default.
func validLead(ms int) int {
	for _, c := range leadChoices {
		if c == ms {
			return ms
		}
	}
	return 0
}

// applyPlay is the defaults base with the prefs' play options on top (a copy).
func applyPlay(base *cuesynth.Settings, p project.Prefs) *cuesynth.Settings {
	return sound.Apply(base, playOptions(p, base))
}

// Settings is the settings dialog's list from the prefs. base is the defaults;
// controllers adds the line naming the plugged-in controllers (inChart: only shown in a chart).
func Settings(p project.Prefs, base *cuesynth.Settings, inChart bool, controllers []string) []Setting {
	set := applyPlay(base, p)
	call := 1
	for i, n := range callLengths {
		if n == set.CallLength {
			call = i
		}
	}
	s := []Setting{
		setMetronome: {Tab: "Editor", Label: "Metronome", Choices: offOn, Index: b2i(p.Metronome),
			Tip: "A woodblock on every beat while the song plays, louder on the first beat of a bar. M turns it on or off in a chart."},
		setNoteSounds: {Tab: "Editor", Label: "Note sounds while playing", Choices: offOn, Index: b2i(!p.NoteSoundsOff),
			Tip: "The chart's note sounds play along with the song when you play it with Space."},
		setStageSpeech: {Tab: "Editor", Label: "Speak stage events while playing", Choices: offOn, Index: b2i(!p.QuietStage),
			Tip: "Lighting, camera and other stage events are spoken as the song reaches them."},
		setStyle: {Tab: "Play Styles", Label: "Play Style", Choices: []string{"Listen and Repeat", "Play What You Hear"}, Index: b2i(!set.ListenRepeat),
			Tip: "Listen and Repeat: a few bars play, then you play them back in the same rhythm. The notes in the bars where a pattern plays are taken out, so you play about half of a chart. Play What You Hear: every note of the chart plays its sound a Look-ahead before you hit it; harder, the song as charted."},
		setCallLength: {Tab: "Play Styles", Label: "Call Length", Choices: []string{"1 bar", "2 bars, recommended", "4 bars"}, Index: call,
			Tip: "Listen and Repeat: how many bars each pattern lasts. A pattern starts on a bar line, and your turn is the same number of bars right after it."},
		setCueRepeats: {Tab: "Play Styles", Label: "Cue Repeated Notes", Choices: offOn, Index: b2i(set.CueRepeats),
			Tip: "On: every note plays its sound ahead. Off: a run of the same fret or chord plays only the first one and holds its sound through the run, so busy passages stay readable: keep the fret down and strum on the hit bar sounds. Drums always play every note."},
		setLead: {Tab: "Play Styles", Label: "Look-ahead", Choices: leadLabels(300), Index: leadIndex(set.LookAheadMs),
			Tip: "How long before you must hit a note its sound plays, for guitar, bass and keys. Play what you hear as soon as you hear it. Raise it if you hit late, lower it if you hit early. 300 is recommended: time to hear the note, reach the fret and strum."},
		setDrumLead: {Tab: "Play Styles", Label: "Drums Look-ahead", Choices: leadLabels(200), Index: leadIndex(set.DrumLookAheadMs),
			Tip: "How long before you must hit a drum note its sound plays. Hit what you hear as soon as you hear it. 200 is recommended: drums have no fret to reach, so the sound can come closer to the hit than on guitar."},
		setWindow: {Tab: "Play Styles", Label: "Timing window in milliseconds, 20 to 300", Text: strconv.Itoa(windowMs(p)),
			Tip: "How far before or after a note a hit still counts, in milliseconds. Only in the editor's play mode."},
		setCalibration: {Tab: "Editor", Label: "Timing calibration in milliseconds, -200 to 500", Text: strconv.Itoa(p.CalibrationMs), Calibrate: true,
			Tip: "How late your presses land, which play mode takes off every press. Calibrate timing measures it: press Enter, then Space on each of 24 clicks. Raise it if hits count as late, lower it if they count as early."},
	}
	if inChart {
		devs := "None. Plug one in and open these settings again"
		if len(controllers) > 0 {
			devs = joinWords(controllers)
		}
		s = append(s, Setting{Tab: "Editor", Label: "Controllers, for play mode", Text: devs, ReadOnly: true,
			Tip: "The guitars, drum kits, gamepads and MIDI keyboards plugged in now. They play in play mode."})
	}
	return s
}

// ApplySettings puts the dialog's choices into the prefs; bad lists the text boxes it could not take.
// A look-ahead equal to the default is kept as 0.
func ApplySettings(s []Setting, p *project.Prefs, base *cuesynth.Settings) (bad []string) {
	p.Metronome = s[setMetronome].Index == 1
	p.NoteSoundsOff = s[setNoteSounds].Index == 0
	p.QuietStage = s[setStageSpeech].Index == 0
	p.PlayStyle = []string{"repeat", "hear"}[s[setStyle].Index&1]
	p.CallLength = callLengths[max(0, min(2, s[setCallLength].Index))]
	p.CueRepeats = strings.ToLower(offOn[s[setCueRepeats].Index&1])
	lead := func(i, mod int) int {
		ms := leadChoices[max(0, min(len(leadChoices)-1, i))]
		if ms == mod {
			return 0
		}
		return ms
	}
	p.LeadMs = lead(s[setLead].Index, base.LookAheadMs)
	p.DrumLeadMs = lead(s[setDrumLead].Index, base.DrumLookAheadMs)
	if n, err := strconv.Atoi(strings.TrimSpace(s[setWindow].Text)); err == nil && n >= 20 && n <= 300 {
		p.WindowMs = n
	} else {
		bad = append(bad, "the timing window (type 20 to 300)")
	}
	if n, err := strconv.Atoi(strings.TrimSpace(s[setCalibration].Text)); err == nil && n >= -200 && n <= 500 {
		p.CalibrationMs = n
	} else {
		bad = append(bad, "the timing calibration (type -200 to 500)")
	}
	return bad
}

// loadPrefs sets the Editor tab's switches from the prefs.
func (e *Editor) loadPrefs(p project.Prefs) {
	e.metronome = p.Metronome
	e.noteSounds = !p.NoteSoundsOff
}

// baseSettings is the defaults play mode starts from.
func (e *Editor) baseSettings() *cuesynth.Settings {
	if e.voice == nil {
		return sound.Defaults()
	}
	return e.voice.Base()
}

func (e *Editor) editorSettings() {
	p := project.ReadPrefs()
	base := e.baseSettings()
	s := Settings(p, base, true, e.host.Controllers())
	if !e.host.EditSettings("Editor settings", s) {
		return
	}
	quiet := p.QuietStage
	bad := ApplySettings(s, &p, base)
	project.WritePrefs(p)
	restart := e.noteSounds != !p.NoteSoundsOff
	e.loadPrefs(p)
	switch {
	case p.QuietStage && !quiet:
		e.stageCues = nil
	case !p.QuietStage && quiet && e.host.Playing():
		e.stageQueue(e.host.Position())
	}
	e.host.MixChanged()
	if restart {
		e.restart()
	}
	if len(bad) > 0 {
		e.say(fmt.Sprintf("Saved, except %s", joinWords(bad)))
		return
	}
	e.say("Settings saved")
}
