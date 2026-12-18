package edit

import (
	"math"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

// Play mode: the part plays the way the game plays it (cues ahead of the notes, Play What You Hear)
// and the keyboard plays along. Each chord is hit when all its notes are pressed within the timing
// window; at the end it says how many were hit and lists the measures with the most misses.

// hitWindow is the game's timing window either side of a note, in seconds of real time.
const hitWindow = 0.07

type pmChord struct {
	tick  int
	time  float64
	lanes []int
	got   map[int]bool
	done  bool
	kind  string // five-fret: strum, hopo or tap
}

type playMode struct {
	chords                 []pmChord
	next                   int
	held                   map[int]bool
	hits, misses, overhits int
	missAt                 map[int]int  // measure index -> misses
	window                 float64      // chart seconds
	frets                  map[int]bool // five-fret: the frets held
	lastHit                int          // five-fret: the last chord hit, -1 none
	lastTap                float64      // five-fret: when the last hopo or tap was hit by fretting
	cut                    bool         // the part's stems are muted after a miss, until the next hit
	lag                    float64      // the timing calibration, in chart seconds
}

// now is where the song was when the player heard it: the playback position less the calibration.
func (e *Editor) judgeTime() float64 { return e.host.Position() - e.pm.lag }

func playLane(part string, lane int) int {
	if part == "drums" && lane == song.PadKick2 {
		return song.PadKick
	}
	return lane
}

func (e *Editor) startPlayMode(fromStart bool) {
	if e.isVocal() {
		e.say("Play mode is for guitar, bass, keys, drums and pro keys")
		return
	}
	if len(e.items) == 0 {
		e.say("No notes to play")
		return
	}
	from := e.cursor
	if fromStart {
		from = 0
	}
	fromTime := e.tmap.Time(from)
	prefs := project.ReadPrefs()
	pm := &playMode{held: map[int]bool{}, missAt: map[int]int{}, window: float64(windowMs(prefs)) / 1000 * e.speed, frets: map[int]bool{}, lastHit: -1, lastTap: -10,
		lag: float64(prefs.CalibrationMs) / 1000 * e.speed}
	kinds := map[int]string{}
	if e.isFive() && e.view != nil {
		for _, n := range e.view.Notes(e.part, song.DiffNames[e.diff]) {
			kinds[n.Tick] = n.Kind
		}
	}
	for _, it := range e.items {
		if it.Time < fromTime-0.001 {
			continue
		}
		c := pmChord{tick: it.Tick, time: it.Time, got: map[int]bool{}, kind: kinds[it.Tick]}
		for _, s := range it.Subs {
			l := playLane(e.part, s.Lane)
			if !containsInt(c.lanes, l) {
				c.lanes = append(c.lanes, l)
			}
		}
		pm.chords = append(pm.chords, c)
	}
	if len(pm.chords) == 0 {
		e.say("No notes after the cursor")
		return
	}
	var plays []*cuesynth.Play
	lead := 0.0
	set := e.playSet(prefs)
	var groups []*cuesynth.Group
	if e.voice != nil {
		played := e.voice.PlayCues(e.view, e.part, song.DiffNames[e.diff], playOptions(prefs, e.voice.Base()))
		plays, lead, groups = played.Plays, played.Lead, played.Groups
		if played.Kept != nil {
			// Listen and Repeat: only the notes you play back are judged, as in the mod.
			var keep []pmChord
			for _, c := range pm.chords {
				if played.Kept[c.tick] {
					keep = append(keep, c)
				}
			}
			pm.chords = keep
		}
	}
	style := "Play What You Hear"
	if set.ListenRepeat {
		style = "Listen and Repeat"
	}
	if len(pm.chords) == 0 {
		e.say("No notes to play back after the cursor")
		return
	}
	first := pm.chords[0].time - lead
	for _, g := range groups {
		if g.End > pm.chords[0].time {
			first = math.Min(first, g.CallStart-cuesynth.SwellLength)
			break
		}
	}
	start := math.Max(0, math.Min(fromTime, first-1))
	e.pm = pm
	keys := "Hold frets on 1 to 5 and strum with Up or Down Arrow; strum with no fret for an open note. Hopos and taps need no strum"
	switch e.part {
	case "drums":
		keys = e.drumKeysText()
	case "prokeys":
		keys = "The number row plays C to B, brackets change the octave"
	}
	e.say("Play mode, " + style + ". " + keys + ". Escape stops")
	e.playFrom = from
	e.host.Play(PlayRequest{From: start, To: e.songEnd(), Plays: plays, Beats: e.beatPlays(start, e.songEnd()), Song: e.HasAudio, Speed: e.speed})
}

func (e *Editor) playModeLane(key, mods int) (int, bool) {
	switch {
	case e.part == "drums" && key >= '1' && key <= '6':
		return key - '1', true
	case e.part == "prokeys":
		if mods == 0 {
			return e.pianoLane(key)
		}
	case e.isFive() && key >= '0' && key <= '5':
		return key - '0', true
	}
	return 0, false
}

func (e *Editor) playModeKey(key, mods int) {
	pm := e.pm
	switch key {
	case KeyEscape, KeySpace:
		e.stopPlayMode()
		return
	}
	if e.isFive() {
		e.fiveKey(key)
		return
	}
	if e.part == "prokeys" && mods == 0 && e.octaveKey(key) {
		return
	}
	lane, ok := e.playModeLane(key, mods)
	if !ok || pm.held[key] {
		return
	}
	pm.held[key] = true
	e.playLane(lane)
}

// playLane judges one drum pad or key played.
func (e *Editor) playLane(lane int) {
	pm := e.pm
	if e.part == "prokeys" && e.voice != nil {
		e.host.Hit(e.laneSound(note{Lane: lane})) // a key sounds its own pitch, as a piano would
	}
	e.Tick()
	t := e.judgeTime()
	best, dist := -1, math.Inf(1)
	for i := pm.next; i < len(pm.chords); i++ {
		c := &pm.chords[i]
		if c.time-t > pm.window {
			break
		}
		if c.done || c.got[lane] || !containsInt(c.lanes, lane) {
			continue
		}
		if d := math.Abs(c.time - t); d <= pm.window && d < dist {
			best, dist = i, d
		}
	}
	if best < 0 {
		pm.overhits++
		e.judged(false)
		return
	}
	c := &pm.chords[best]
	c.got[lane] = true
	if len(c.got) == len(c.lanes) {
		c.done = true
		pm.hits++
		e.judged(true)
	}
}

func (e *Editor) judged(hit bool) {
	e.cutStem(!hit)
	if e.voice != nil {
		e.host.Hit(e.voice.Judged(hit))
	}
}

func (e *Editor) playModeKeyUp(key int) {
	delete(e.pm.held, key)
	if e.isFive() && key >= '1' && key <= '5' {
		e.fretUp(key - '0')
	}
}

// Tick judges the chords whose window has passed; the host calls it often while playing.
func (e *Editor) Tick() {
	e.stageTick()
	pm := e.pm
	if pm == nil {
		return
	}
	t := e.judgeTime()
	for pm.next < len(pm.chords) && pm.chords[pm.next].time+pm.window < t {
		c := &pm.chords[pm.next]
		pm.next++
		if c.done {
			continue
		}
		c.done = true
		pm.misses++
		pm.missAt[barAt(e.bars, c.tick)]++
		e.judged(false)
	}
}

// stopPlayMode stops, leaves the cursor where it stopped, and gives the results.
func (e *Editor) stopPlayMode() {
	pos := e.host.Position()
	e.Tick()
	e.host.Stop()
	e.cursor, e.sub = max(0, e.tmap.TickAt(pos)), -1
	e.playModeResults()
}

// playModeResults ends play mode. There is no score (user, 2026-12-16): it says where it stopped.
func (e *Editor) playModeResults() {
	e.cutStem(false)
	e.pm = nil
	e.lastBar = -1
	e.say("Stopped, " + e.positionText(e.cursor, true))
}

// --- five-fret: hold frets, strum with Up or Down Arrow, as the game's keyboard binds ---

// fiveKey handles a key down in five-fret play mode.
func (e *Editor) fiveKey(key int) {
	pm := e.pm
	if pm.held[key] {
		return
	}
	switch {
	case key >= '1' && key <= '5':
		pm.held[key] = true
		e.fretDown(key - '0')
	case key == KeyUp || key == KeyDown:
		pm.held[key] = true
		e.strum()
	}
}

func (e *Editor) fretDown(f int) {
	e.pm.frets[f] = true
	e.fretChanged()
}

func (e *Editor) fretUp(f int) {
	delete(e.pm.frets, f)
	e.fretChanged()
}

// fretsMatch says whether the held frets play a chord: a single fret may have lower frets held
// with it (anchoring); a chord needs exactly its frets; an open note needs no fret held.
func fretsMatch(held map[int]bool, lanes []int) bool {
	if len(lanes) == 1 && lanes[0] == 0 {
		return len(held) == 0
	}
	if len(lanes) == 1 {
		top := 0
		for f := range held {
			top = max(top, f)
		}
		return top == lanes[0]
	}
	if len(held) != len(lanes) {
		return false
	}
	for _, l := range lanes {
		if !held[l] {
			return false
		}
	}
	return true
}

// nextChord is the first chord not yet judged that is within the window of t, or -1.
func (e *Editor) nextChord(t float64) int {
	pm := e.pm
	for i := pm.next; i < len(pm.chords); i++ {
		c := &pm.chords[i]
		if c.time-t > pm.window {
			return -1
		}
		if !c.done && t-c.time <= pm.window {
			return i
		}
	}
	return -1
}

func (e *Editor) hitChord(i int) {
	pm := e.pm
	pm.chords[i].done = true
	pm.hits++
	pm.lastHit = i
	e.judged(true)
}

func (e *Editor) strum() {
	pm := e.pm
	e.Tick()
	t := e.judgeTime()
	i := e.nextChord(t)
	if i >= 0 && fretsMatch(pm.frets, pm.chords[i].lanes) {
		e.hitChord(i)
		return
	}
	if t-pm.lastTap < pm.window {
		return // a strum just after a hopo or tap played by fretting is let go
	}
	pm.overhits++
	e.judged(false)
}

// fretChanged hits a hopo (after a hit chord) or a tap when the frets now held play it.
func (e *Editor) fretChanged() {
	pm := e.pm
	e.Tick()
	t := e.judgeTime()
	i := e.nextChord(t)
	if i < 0 {
		return
	}
	c := pm.chords[i]
	hopo := c.kind == chartfile.HOPO && pm.lastHit >= 0 && pm.lastHit == i-1
	if (hopo || c.kind == chartfile.TAP) && fretsMatch(pm.frets, c.lanes) && len(pm.frets) > 0 {
		e.hitChord(i)
		pm.lastTap = t
	}
}
