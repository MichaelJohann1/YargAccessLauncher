package edit

import (
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

// Play mode settings (the Play Styles tab of F3), kept for every song. They are the mod's own: Play Style
// (Play What You Hear or Listen and Repeat), Call Length, Cue Repeated Notes and the two look-aheads,
// plus the editor's timing window. Each starts at the editor's default (sound.Defaults) until changed here.

func windowMs(p project.Prefs) int {
	if p.WindowMs > 0 {
		return p.WindowMs
	}
	return int(hitWindow * 1000)
}

// playOptions are the prefs as the voice takes them.
func playOptions(p project.Prefs, base *cuesynth.Settings) sound.PlayOptions {
	o := sound.PlayOptions{ListenRepeat: base.ListenRepeat, CallLength: p.CallLength,
		LeadMs: validLead(p.LeadMs), DrumLeadMs: validLead(p.DrumLeadMs)}
	switch p.PlayStyle {
	case "hear":
		o.ListenRepeat = false
	case "repeat":
		o.ListenRepeat = true
	}
	switch p.CueRepeats {
	case "on", "off":
		on := p.CueRepeats == "on"
		o.CueRepeats = &on
	}
	return o
}

// playSet is the settings play mode uses now.
func (e *Editor) playSet(p project.Prefs) *cuesynth.Settings {
	return applyPlay(e.baseSettings(), p)
}
