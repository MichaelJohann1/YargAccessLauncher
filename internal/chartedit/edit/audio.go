package edit

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/sng"
)

// The song's stems as the editor changes them (user, 2026-12-18): a count-in put in front, a stem
// deleted, or a score's sounds in place of the audio. They are part of undo, like the chart. Editing
// is non-destructive: the audio files in the project are never changed. Saving keeps them and writes
// the edits beside them (project.Edits); only the copy made for YARG has the edits put in.

// Track is one of the song's stems: its file name and its samples as decoded (16-bit stereo at the
// editor's audio rate).
type Track struct {
	Name    string
	Samples []int16
	id      int // which decoded audio this is (a stem from the file, or a score's rendering)
}

// audioState is the stems at one point in the undo history, and the count-ins in front of all of
// them (the first innermost); id changes with every change.
type audioState struct {
	tracks []Track
	pads   []project.Pad
	id     int
}

// audioFiles is what saving needs to know about the stems in the project file.
type audioFiles struct {
	rate   int
	seq    int            // the last id given out
	saved  int            // the audioState id the file holds
	onDisk map[string]int // each stem file in the project, by lower-case name: which audio it holds (0 for one not loaded)
}

// SetAudio gives the editor the song's stems once they are decoded (rate is their sample rate), and
// the project's audio edits: its count-ins and the stems deleted before (left out of tracks).
func (e *Editor) SetAudio(tracks []Track, edits project.Edits, rate int) {
	e.files = audioFiles{rate: rate, onDisk: map[string]int{}}
	for _, r := range edits.Removed {
		e.files.onDisk[strings.ToLower(r)] = 0
	}
	for i := range tracks {
		e.files.seq++
		tracks[i].id = e.files.seq
		e.files.onDisk[strings.ToLower(tracks[i].Name)] = tracks[i].id
	}
	st := e.newAudio(tracks, edits.CountIn)
	e.files.saved = st.id
	e.setAudio(st)
}

// AudioTracks is the stems as they are now, for the host to play; AudioID changes when they or the
// count-ins change.
func (e *Editor) AudioTracks() []Track { return e.audio.tracks }
func (e *Editor) AudioID() int         { return e.audio.id }

// TrackPads is the count-ins stem i plays in front: silence, with the clicks in the backing stem.
func (e *Editor) TrackPads(i int) []project.Pad { return project.StemPads(e.audio.pads, e.Stems, i) }

// AudioRate is the stems' sample rate.
func (e *Editor) AudioRate() int { return e.files.rate }

func (e *Editor) newAudio(tracks []Track, pads []project.Pad) audioState {
	e.files.seq++
	return audioState{tracks, pads, e.files.seq}
}

// padSeconds is how long the count-ins are, and padTicks how much of the chart they take.
func (e *Editor) padSeconds() (secs float64, ticks int) {
	for _, p := range e.audio.pads {
		secs += p.Seconds
		ticks += p.Ticks
	}
	return
}

// setAudio makes st the stems: the track list and the song's length follow.
func (e *Editor) setAudio(st audioState) {
	e.audio = st
	var names []string
	frames := 0
	for _, t := range st.tracks {
		names = append(names, t.Name)
		frames = max(frames, len(t.Samples)/2)
	}
	for _, p := range st.pads {
		if frames > 0 {
			frames += project.PadFrames(p, max(1, e.files.rate))
		}
	}
	e.Stems = names
	if frames > 0 && e.files.rate > 0 {
		e.SetAudioLength(float64(frames)/float64(e.files.rate) - e.Delay())
	} else {
		e.AudioLength, e.HasAudio = 0, len(st.tracks) > 0
	}
	if !e.hasStems() || e.track > len(e.Stems) {
		e.track = 0
	}
}

// saveSong writes the project: the chart, and the audio edits when they changed since the file was
// written. The stem files already there are kept as they are; a score's rendered sounds are added as
// WAV; deleted stems stay in the file, listed as deleted.
func (e *Editor) saveSong() error {
	if e.audio.id == e.files.saved {
		return project.Save(e.File, e.Song)
	}
	var add []sng.Packed
	disk := map[string]int{}
	for k, v := range e.files.onDisk {
		disk[k] = v
	}
	active := map[string]bool{}
	for _, t := range e.audio.tracks {
		name := strings.ToLower(t.Name)
		active[name] = true
		if id, ok := e.files.onDisk[name]; ok && id == t.id {
			continue
		}
		if t.Samples == nil {
			return errors.New("could not read " + t.Name)
		}
		if filepath.Ext(name) != ".wav" {
			name = strings.TrimSuffix(name, filepath.Ext(name)) + ".wav"
		}
		add = append(add, sng.Packed{Name: name, Data: project.WAV(t.Samples, e.files.rate)})
		disk[name] = t.id
	}
	edits := project.Edits{CountIn: e.audio.pads}
	for name := range disk {
		if !active[name] && project.IsStem(name) {
			edits.Removed = append(edits.Removed, name)
		}
	}
	sort.Strings(edits.Removed)
	if err := project.SaveEdits(e.File, e.Song, edits, add); err != nil {
		return err
	}
	e.files.onDisk, e.files.saved = disk, e.audio.id
	return nil
}

// shiftMarks moves what the editor holds by chart position (the cursor, the loop, the selection) by
// ticks, when the count-in moves the chart.
func (e *Editor) shiftMarks(ticks int) {
	e.cursor = max(0, e.cursor+ticks)
	for _, p := range []*int{&e.loopA, &e.loopB} {
		if *p >= 0 {
			*p += ticks
			if *p < 0 {
				*p = -1
			}
		}
	}
	sel := map[int]bool{}
	for t, on := range e.sel {
		if t+ticks >= 0 {
			sel[t+ticks] = on
		}
	}
	e.sel, e.markKind, e.lastTick = sel, "", -1
}

// countInKey is Control K: asks how many bars to add, or whether to take the count-in off.
func (e *Editor) countInKey() {
	if len(e.audio.tracks) == 0 {
		e.say("This song has no audio to put a count-in on")
		return
	}
	items := []string{"One bar", "Two bars"}
	prompt := "Bars of count-in before the song, at its opening tempo and time signature. The chart moves later by those bars, and every stem gets silence in front, with clicks in the backing track. The audio files aren't changed; only the copy for YARG has the count-in. Undo takes it back."
	secs, _ := e.padSeconds()
	if len(e.audio.pads) > 0 {
		items = []string{"Add one bar", "Add two bars", "Remove the count-in"}
		prompt = fmt.Sprintf("The song has %.1f seconds of count-in. Add more, or remove it: the chart moves back to the start of the audio.", secs)
	}
	n := e.host.Choose("Count-in", prompt, items)
	switch {
	case n < 0:
		e.say("Cancelled")
	case n == 2:
		e.removeCountIn()
	default:
		e.addCountIn(n + 1)
	}
}

// addCountIn puts bars of count-in before the song: the chart moves later, every stem gets the same
// silence in front, and the backing stem (else the first) clicks each beat.
func (e *Editor) addCountIn(bars int) {
	if len(e.audio.tracks) == 0 {
		e.say("This song has no audio to put a count-in on")
		return
	}
	e.host.Stop()
	words := "1 bar"
	if bars != 1 {
		words = fmt.Sprintf("%d bars", bars)
	}
	var pad project.Pad
	var err error
	e.change(words+" of count-in", func() {
		var shifted *song.Song
		var ticks int
		shifted, ticks, pad, err = project.CountIn(e.Song, bars, e.Delay())
		if err != nil {
			return
		}
		e.Song = shifted
		e.shiftMarks(ticks)
		pads := append(append([]project.Pad(nil), e.audio.pads...), pad)
		e.setAudio(e.newAudio(e.audio.tracks, pads))
	})
	if err != nil {
		e.undo = e.undo[:len(e.undo)-1]
		e.say("Could not add the count-in: " + err.Error())
		return
	}
	e.mixChanged()
	e.say(fmt.Sprintf("Added %s of count-in, %.1f seconds. The chart moved later", words, pad.Seconds))
}

// removeCountIn takes the count-ins off: the chart moves back to the start of the audio.
func (e *Editor) removeCountIn() {
	secs, ticks := e.padSeconds()
	if len(e.audio.pads) == 0 {
		e.say("There's no count-in to remove")
		return
	}
	e.host.Stop()
	var err error
	e.change("removing the count-in", func() {
		var cut *song.Song
		cut, err = project.RemoveCountIn(e.Song, ticks, secs)
		if err != nil {
			return
		}
		e.Song = cut
		e.shiftMarks(-ticks)
		e.setAudio(e.newAudio(e.audio.tracks, nil))
	})
	if err != nil {
		e.undo = e.undo[:len(e.undo)-1]
		var nb *song.NotesBefore
		if errors.As(err, &nb) {
			e.say("Notes are in the count-in, the first at " + e.positionText(nb.Tick, true) + ". Delete them, then remove the count-in")
			return
		}
		e.say("Could not remove the count-in: " + err.Error())
		return
	}
	e.mixChanged()
	e.say(fmt.Sprintf("Removed the count-in, %.1f seconds. The chart moved earlier", secs))
}

// deleteTrack is Control Shift Delete: takes the stem the track list is on out of the song. Its file
// stays in the project, so it can come back.
func (e *Editor) deleteTrack() {
	s := e.focusStem()
	if s == "" {
		switch {
		case e.hasStems():
			e.say("Mix is the whole song. Down Arrow goes to a stem to delete")
		case len(e.audio.tracks) > 0:
			e.say("The song's only audio can't be deleted")
		default:
			e.say("No tracks: this song has no audio")
		}
		return
	}
	i := e.track - 1
	if i < 0 || i >= len(e.audio.tracks) {
		return
	}
	e.host.Stop()
	e.change("deleted "+stemName(s), func() {
		tracks := append(append([]Track(nil), e.audio.tracks[:i]...), e.audio.tracks[i+1:]...)
		e.setAudio(e.newAudio(tracks, e.audio.pads))
		if e.track > len(e.Stems) {
			e.track = len(e.Stems)
		}
		if !e.hasStems() {
			e.track = 0
			for _, n := range e.Stems {
				// With one stem left the track list is Mix alone, so it can't stay muted or soloed.
				delete(e.stemMute, n)
				delete(e.stemSolo, n)
			}
		}
	})
	e.mixChanged()
	e.say("Deleted " + stemName(s) + ". " + e.trackText())
}

// ScoreImport is a score read for the open chart: the chart it makes and, when its sounds are
// wanted, the stems rendered from it.
type ScoreImport struct {
	Song    *song.Song
	Tracks  []Track // nil for the chart only
	Summary string  // what became what
}

// importScoreKey is Control O: the host picks a score and reads it (asking, when the song has
// audio, whether its sounds come too), then the editor puts it in.
func (e *Editor) importScoreKey() {
	if e.ImportScore == nil {
		e.say("Importing a score works in the launcher")
		return
	}
	e.host.Stop()
	e.ImportScore(len(e.audio.tracks) > 0, e.applyImport)
}

// applyImport puts a score's chart in, as one undo step: its tempo map, time signatures, sections
// and parts replace the song's; the song's other parts stay. With the score's sounds, they replace
// the song's audio and the offset goes to 0; without, the audio and offset stay, to line the chart
// up with (Alt Comma and Alt Period).
func (e *Editor) applyImport(imp ScoreImport) {
	if imp.Song == nil {
		return
	}
	var dropped []string
	e.change("score import", func() {
		in, old := imp.Song, e.Song
		n := *in
		n.Ini = old.Ini
		for _, k := range []string{"name", "artist"} {
			if strings.TrimSpace(old.Ini.Get(k)) == "" && in.Ini.Get(k) != "" {
				n.Ini.Set(k, in.Ini.Get(k))
			}
		}
		n.Five = map[string]*song.FiveTrack{}
		n.Vocals = map[string]*song.VocalTrack{}
		if in.Res == old.Res {
			for k, t := range old.Five {
				n.Five[k] = t
			}
			n.Drums, n.Other, n.HadBeat = old.Drums, old.Other, old.HadBeat
			if !hasKeys(in) {
				n.Keys = old.Keys
			}
			if len(in.Vocals) == 0 {
				for k, t := range old.Vocals {
					n.Vocals[k] = t
				}
			}
		} else {
			// Another resolution: the song's own parts can't be laid on the score's ticks.
			for _, p := range Parts {
				if len(e.diffsWithNotes(p.Key)) > 0 && !partIn(in, p.Key) {
					dropped = append(dropped, partName(p.Key))
				}
			}
		}
		for k, t := range in.Five {
			n.Five[k] = t
		}
		for k, t := range in.Vocals {
			n.Vocals[k] = t
		}
		e.Song = &n
		if imp.Tracks != nil {
			n.Ini.Set("delay", "0")
			for i := range imp.Tracks {
				e.files.seq++
				imp.Tracks[i].id = e.files.seq
			}
			// The score's sounds start with its chart, so a count-in on the old audio goes.
			e.setAudio(e.newAudio(imp.Tracks, nil))
		}
		if len(in.Events) == 0 {
			n.Events = old.Events
		}
		e.cursor = 0
		switch {
		case hasKeys(in):
			e.part = "prokeys"
		case len(in.Vocals) > 0:
			e.part = "vocals"
		}
		e.diff, e.sel, e.sub = song.Expert, map[int]bool{}, -1
	})
	e.mixChanged()
	msg := "Score imported. " + imp.Summary
	if imp.Tracks != nil {
		msg += ". The audio is the score's sounds now"
	} else if len(e.audio.tracks) > 0 {
		msg += ". The audio stayed: Alt Comma and Alt Period move the chart against it"
	}
	if len(dropped) > 0 {
		msg += ". Removed, since the score's timing grid differs: " + joinWords(dropped) + ". Undo brings them back"
	}
	e.say(msg)
}

func hasKeys(s *song.Song) bool {
	for _, k := range s.Keys {
		if k != nil && len(k.Notes) > 0 {
			return true
		}
	}
	return false
}

// partIn says whether the imported song has the part.
func partIn(s *song.Song, key string) bool {
	switch key {
	case "prokeys":
		return hasKeys(s)
	case "vocals", "harm1", "harm2", "harm3":
		_, ok := s.Vocals[key]
		return ok
	}
	_, ok := s.Five[key]
	return ok
}
