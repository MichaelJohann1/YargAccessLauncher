package edit

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
)

// The tracks: Up and Down always move through them, Mix (the whole song) at the top
// and each stem below, song.ogg said as "backing" (Mix alone when the audio is one file). Control Up and Down change the track's volume, F5
// mutes it and F6 solos it; on Song they change and mute the whole song. Shift Up and Down pick the
// notes in a chord. Changes are heard at once (the mix reads the levels as it plays).
//
// Tracks and parts go together (user, 2026-12-17): moving to a stem's track edits its part (the
// guitar stem is the guitar part), and T moves to the part's stem. In play mode a miss mutes the
// part's stems until the next hit, as in YARG.

// stemParts are the parts a stem plays, by its file name: keys is keys and pro keys, vocals is
// vocals and the harmonies, every drums stem is drums. song, crowd and preview have no part.
func stemParts(file string) []string {
	switch strings.ToLower(strings.TrimSuffix(file, filepath.Ext(file))) {
	case "guitar":
		return []string{"guitar", "guitarcoop"}
	case "rhythm":
		return []string{"rhythm"}
	case "bass":
		return []string{"bass"}
	case "keys":
		return []string{"keys", "prokeys"}
	case "vocals", "vocals_1", "vocals_2":
		return []string{"vocals", "harm1", "harm2", "harm3"}
	case "drums", "drums_1", "drums_2", "drums_3", "drums_4":
		return []string{"drums"}
	}
	return nil
}

// partStems are the song's stems that play part.
func (e *Editor) partStems(part string) []string {
	var out []string
	if !e.hasStems() {
		return nil
	}
	for _, s := range e.Stems {
		for _, p := range stemParts(s) {
			if p == part {
				out = append(out, s)
			}
		}
	}
	return out
}

// trackToPart moves the track list to the part's first stem, or to Mix when the part has none.
func (e *Editor) trackToPart() {
	stems := e.partStems(e.part)
	for _, s := range stems {
		if s == e.focusStem() {
			return
		}
	}
	e.track = 0
	for i, s := range e.Stems {
		if len(stems) > 0 && s == stems[0] {
			e.track = i + 1
		}
	}
}

// partForTrack switches to the part of the stem the track list is on, when the part being edited
// isn't one it plays. It says nothing; it returns whether the part changed.
func (e *Editor) partForTrack() bool {
	parts := stemParts(e.focusStem())
	if len(parts) == 0 || containsString(parts, e.part) {
		return false
	}
	for _, p := range parts {
		if containsString(e.partList(), p) {
			e.setPart(p)
			return true
		}
	}
	return false
}

func containsString(a []string, x string) bool {
	for _, v := range a {
		if v == x {
			return true
		}
	}
	return false
}

// cutStem is play mode muting the part's stems after a miss, and bringing them back on a hit.
func (e *Editor) cutStem(cut bool) {
	if e.pm == nil || e.pm.cut == cut {
		return
	}
	e.pm.cut = cut
	if len(e.partStems(e.part)) > 0 {
		e.mixChanged()
	}
}

// stemName is how a stem file is said: "guitar" for guitar.ogg, "drums 1" for drums_1.opus.
// song.ogg is the backing track: everything not in another stem.
func stemName(file string) string {
	if strings.EqualFold(strings.TrimSuffix(file, filepath.Ext(file)), "song") {
		return "backing"
	}
	return strings.ReplaceAll(strings.TrimSuffix(file, filepath.Ext(file)), "_", " ")
}

// Mixing is how loud each thing plays: the cues, the song, and each stem by file name (after mute
// and solo).
type Mixing struct {
	Cue, Song float64
	Metronome bool
	Stems     map[string]float64
}

// Mixing is the volumes the host plays with.
func (e *Editor) Mixing() Mixing {
	m := Mixing{Cue: e.cueVol, Song: e.songVol, Metronome: e.metronome, Stems: map[string]float64{}}
	if !e.songAudio {
		m.Song = 0
	}
	solo := false
	for _, s := range e.Stems {
		solo = solo || e.stemSolo[s]
	}
	for _, s := range e.Stems {
		g, ok := e.stemGain[s]
		if !ok {
			g = 1
		}
		if e.stemMute[s] || solo && !e.stemSolo[s] {
			g = 0
		}
		m.Stems[s] = g
	}
	if e.pm != nil && e.pm.cut {
		for _, s := range e.partStems(e.part) {
			m.Stems[s] = 0
		}
	}
	return m
}

func percent(v float64) string { return fmt.Sprintf("%d percent", int(math.Round(v*100))) }

// stepVol changes a volume by d, from 0 to 100 percent.
func stepVol(v, d float64) float64 {
	return math.Max(0, math.Min(1, math.Round((v+d)*10)/10))
}

func (e *Editor) hasStems() bool { return len(e.Stems) > 1 }

// focusStem is the stem the track list is on, or "" on Song.
func (e *Editor) focusStem() string {
	if e.track > 0 && e.track <= len(e.Stems) && e.hasStems() {
		return e.Stems[e.track-1]
	}
	return ""
}

func (e *Editor) gainOf(s string) float64 {
	if g, ok := e.stemGain[s]; ok {
		return g
	}
	return 1
}

// trackText is a track as said: "Drums 1, 80 percent, muted".
func (e *Editor) trackText() string {
	s := e.focusStem()
	if s == "" {
		text := "Mix, " + percent(e.songVol)
		if !e.songAudio {
			text += ", muted"
		}
		return text
	}
	text := capitalize(stemName(s)) + ", " + percent(e.gainOf(s))
	if e.stemMute[s] {
		text += ", muted"
	}
	if e.stemSolo[s] {
		text += ", soloed"
	}
	return text
}

// moveTrack is Up and Down in the track list: Song is the top track.
func (e *Editor) moveTrack(dir int) {
	if !e.HasAudio {
		e.say("No tracks: this song has no audio")
		return
	}
	n := 0
	if e.hasStems() {
		n = len(e.Stems)
	}
	t := e.track + dir
	if n == 0 {
		e.say("Only track. " + e.trackText())
		return
	}
	if t < 0 || t > n {
		if t < 0 {
			e.say("Top. " + e.trackText())
		} else {
			e.say("Bottom. " + e.trackText())
		}
		return
	}
	e.track = t
	if e.partForTrack() {
		e.say(e.trackText() + ". " + e.partSummary())
		return
	}
	e.say(e.trackText())
}

func (e *Editor) mixChanged() { e.host.MixChanged() }

// songVolume is Control Up and Down: the focused stem's volume, or the song's.
func (e *Editor) songVolume(d float64) {
	if !e.HasAudio {
		e.say("This song has no audio")
		return
	}
	if s := e.focusStem(); s != "" {
		if e.stemGain == nil {
			e.stemGain = map[string]float64{}
		}
		e.stemGain[s] = stepVol(e.gainOf(s), d)
		e.say(capitalize(stemName(s)) + " " + percent(e.stemGain[s]))
	} else {
		e.songVol = stepVol(e.songVol, d)
		e.say("Mix " + percent(e.songVol))
	}
	e.mixChanged()
}

// cueVolume is Control Shift Up and Down: the note sounds and metronome.
func (e *Editor) cueVolume(d float64) {
	e.cueVol = math.Max(0.1, stepVol(e.cueVol, d))
	e.say("Cues " + percent(e.cueVol))
	e.mixChanged()
}

// toggleMute is F5: mute the focused stem, or the song.
func (e *Editor) toggleMute() {
	if !e.HasAudio {
		e.say("This song has no audio")
		return
	}
	s := e.focusStem()
	if s == "" {
		e.songAudio = !e.songAudio
		if e.songAudio {
			e.say("Mix unmuted")
		} else {
			e.say("Mix muted")
		}
		e.mixChanged()
		return
	}
	if e.stemMute == nil {
		e.stemMute = map[string]bool{}
	}
	e.stemMute[s] = !e.stemMute[s]
	if e.stemMute[s] {
		e.say(capitalize(stemName(s)) + " muted")
	} else {
		e.say(capitalize(stemName(s)) + " unmuted")
	}
	e.mixChanged()
}

// toggleSolo is F6: solo the focused stem (only soloed stems play); on Song it unsolos them all.
func (e *Editor) toggleSolo() {
	s := e.focusStem()
	if s == "" {
		if len(e.stemSolo) == 0 {
			e.say("Nothing soloed. Down Arrow goes to a stem to solo")
			return
		}
		e.stemSolo = nil
		e.say("No stems soloed")
		e.mixChanged()
		return
	}
	if e.stemSolo == nil {
		e.stemSolo = map[string]bool{}
	}
	if e.stemSolo[s] {
		delete(e.stemSolo, s)
		e.say(capitalize(stemName(s)) + " unsoloed")
	} else {
		e.stemSolo[s] = true
		e.say(capitalize(stemName(s)) + " soloed")
	}
	e.mixChanged()
}
