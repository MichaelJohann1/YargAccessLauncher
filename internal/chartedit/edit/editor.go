// Package edit is the chart editor's core: the cursor, grid, moving, what is said, and what is played.
// It knows nothing about windows: a Host speaks, plays and asks for it, so the editor can be tested
// without sound or speech.
package edit

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartfile"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

// Host is the window around the editor.
type Host interface {
	// Say speaks text and shows it as the last message.
	Say(text string)
	// Audition plays sounds now, from chart time at, with the song from at for slice seconds when
	// slice is more than 0. It stops any playback.
	Audition(at float64, plays []*cuesynth.Play, slice float64)
	// Play starts playback.
	Play(req PlayRequest)
	// Stop stops playback or an audition.
	Stop()
	// Playing says whether playback (not an audition) is running.
	Playing() bool
	// Position is the chart time being played.
	Position() float64
	// Ask asks for a line of text, starting with value; done gets it, or is not called when cancelled.
	Ask(title, prompt, value string, done func(text string))
	// AskLong asks for text of many lines (pasted lyrics).
	AskLong(title, prompt string, done func(text string))
	// ShowText shows a long text (the key list) to read.
	ShowText(title, text string)
	// EditFields shows a form of fields to change; false when cancelled.
	EditFields(title string, fields []Field) bool
	// EditSettings shows settings in tabs to change; false when cancelled.
	EditSettings(title string, settings []Setting) bool
	// AskSave asks whether to save unsaved changes: SaveYes, SaveNo or SaveCancel.
	AskSave() int
	// Saved is told when the project was saved to dir.
	Saved(dir string)
	// Close closes the editor (which asks CloseRequest first).
	Close()
	// Choose shows a list to pick from; the index picked, or -1 when cancelled.
	Choose(title, prompt string, items []string) int
	// Hit plays sounds at once over any playback (controllers, note keys). Their At is ignored.
	Hit(plays []*cuesynth.Play)
	// Controllers looks for controllers again and names the ones found.
	Controllers() []string
	// MixChanged makes playback use the editor's volumes (Editor.Mixing) at once.
	MixChanged()
}

// PlayRequest is one playback: from and to in chart seconds.
type PlayRequest struct {
	From, To float64
	Plays    []*cuesynth.Play
	Beats    []*cuesynth.Play // the metronome, heard while Mixing says so
	Song     bool
	Loop     bool
	Speed    float64
}

// Part is a part the editor can show.
type Part struct{ Key, Name string }

// Parts is every part, in the order T moves through them.
var Parts = []Part{{"guitar", "guitar"}, {"guitarcoop", "co-op guitar"}, {"rhythm", "rhythm"}, {"bass", "bass"},
	{"keys", "keys"}, {"drums", "drums"}, {"prokeys", "pro keys"},
	{"vocals", "vocals"}, {"harm1", "harmony 1"}, {"harm2", "harmony 2"}, {"harm3", "harmony 3"}}

func partName(key string) string {
	for _, p := range Parts {
		if p.Key == key {
			return p.Name
		}
	}
	return key
}

// Item is one note or chord in the current part and difficulty.
type Item struct {
	Tick  int
	Time  float64
	Desc  string
	Subs  []Sub
	Plays []*cuesynth.Play
}

// Sub is one fret, pad or key of an item.
type Sub struct {
	Name  string
	Lane  int
	Plays []*cuesynth.Play
}

// Grid is a grid choice: its name and the note value (4 = quarter notes).
type Grid struct {
	Name string
	Div  int
}

// Editor is one open chart.
type Editor struct {
	Song        *song.Song
	Title       string
	ReadOnly    bool
	File        string  // the project's .sng; "" when read only
	AudioLength float64 // the song's audio in seconds (0 without audio)
	HasAudio    bool
	Stems       []string // the song's audio files by lower-case name (song.ogg, guitar.ogg, ...)
	Intro       string   // said first when the editor opens (what an import made), then cleared
	// ImportScore picks a score and reads it for the open chart (Control O); hasAudio says whether
	// to ask if its sounds replace the song's audio. done gets the result. Nil in tests.
	ImportScore func(hasAudio bool, done func(ScoreImport))

	host  Host
	voice *sound.Voice
	view  *chartfile.Chart
	tmap  *chartfile.TempoMap
	bars  []bar
	beats []chartfile.Beat

	part  string
	diff  int
	want  int // the difficulty last picked with Alt D, kept when T changes part; -1 for none
	items []Item

	cursor      int
	sub         int // the item's sub-note picked with Up / Down, -1 for the whole item
	lastBar     int
	lastSection int

	metronome, noteSounds, songAudio bool
	speed                            float64
	loopA, loopB                     int
	keyHelp                          bool
	playFrom                         int

	undo, redo []snapshot
	dirty      bool

	sel       map[int]bool // selected chords by tick
	clipboard *clip
	lastTom   map[int]bool // the cymbal or tom a new pro drums pad gets

	pitch, keyLen int  // pro keys: the pitch cursor (lane) and the insert length (keyLengths)
	keyDot        bool // the duration is dotted
	noteInput     bool // note input (N): note keys enter notes; off, they only play them
	lastTick      int  // where note input last entered a chord; -1 for none
	justEntered   bool // the last key entered a note (Alt Up and Down then change it)
	afterEntry    bool
	vpitch        int // vocals: the pitch cursor (MIDI)
	ltap          *lyricTap
	pm            *playMode

	stageCues []stageCue // stage events playback speaks
	stageNext int
	stageLast float64

	markKind string // "stage" or "section" when the cursor was moved to one, for Delete
	markTick int

	cueVol, songVol float64            // 1 is full volume
	stemGain        map[string]float64 // each stem's volume, by file name
	stemMute        map[string]bool
	stemSolo        map[string]bool
	track           int  // the track list: 0 Song, 1.. each stem
	plainPlay       bool // the playback is Space's, from the cursor (not a loop)

	audio audioState // the stems as edited (count-ins, deleted stems, a score's sounds), in undo
	files audioFiles

	qtaps   []time.Time // Backslash tap tempo
	qtapSet bool
	now     func() time.Time // for tests
}

// New opens a song in the editor. voice may be nil (no sounds, for tests).
func New(s *song.Song, title string, readOnly bool, host Host, voice *sound.Voice) *Editor {
	e := &Editor{Song: s, Title: title, ReadOnly: readOnly, host: host, voice: voice, sub: -1,
		lastBar: -1, lastSection: -1, noteSounds: true, songAudio: true, speed: 1, loopA: -1, loopB: -1, sel: map[int]bool{},
		lastTom: map[int]bool{song.PadBlue: true}, pitch: 12, keyLen: 5, lastTick: -1, vpitch: 60,
		cueVol: 1, songVol: 1, want: -1}
	e.loadPrefs(project.ReadPrefs())
	e.rebuild()
	for _, p := range Parts {
		if len(e.diffsWithNotes(p.Key)) > 0 {
			e.part = p.Key
			break
		}
	}
	if e.part == "" {
		e.part = "guitar"
	}
	e.diff = song.Expert
	if d := e.diffsWithNotes(e.part); len(d) > 0 {
		e.diff = d[len(d)-1]
	}
	e.buildItems()
	return e
}

// Start says what is open. Call it once the window shows.
func (e *Editor) Start() {
	ro := ""
	if e.ReadOnly {
		ro = ", read only"
	}
	intro := ""
	if e.Intro != "" {
		intro = strings.TrimSuffix(e.Intro, ".") + ". "
		e.Intro = ""
	}
	e.host.Say(fmt.Sprintf("%s%s%s. %s. %s. Press F1 for the keys.", intro, e.Title, ro, e.partSummary(), e.positionText(e.cursor, true)))
}

func (e *Editor) rebuild() {
	view, err := chartfile.ReadMidi(e.Song.MIDI(), e.Song.Ini.Map())
	if err != nil {
		view = nil
	}
	e.view = view
	e.tmap = e.Song.TempoMap()
	last := e.Song.LastTick()
	if e.AudioLength > 0 {
		last = max(last, e.tmap.TickAt(e.AudioLength))
	}
	e.bars = buildBars(e.Song, last)
	e.beats = e.tmap.Beats(e.tmap.Time(last) + 4)
}

// SetAudioLength tells the editor how long the song's audio is, once it is decoded.
func (e *Editor) SetAudioLength(seconds float64) {
	e.AudioLength, e.HasAudio = seconds, seconds > 0
	e.rebuild()
}

func (e *Editor) drumKind() string {
	if v := strings.ToLower(strings.TrimSpace(e.Song.Ini.Get("five_lane_drums"))); v == "true" || v == "1" {
		return chartfile.FIVE
	}
	if e.view != nil {
		return e.view.DrumMode
	}
	return chartfile.FOUR
}

// diffsWithNotes is the difficulties of a part with notes, easy first.
func (e *Editor) diffsWithNotes(part string) []int {
	var out []int
	for d := 0; d < 4; d++ {
		switch {
		case isVocalPart(part):
			if t := e.Song.Vocals[part]; d == song.Expert && t != nil && len(t.Notes) > 0 {
				out = append(out, d)
			}
		case part == "drums":
			if e.Song.Drums != nil && len(e.Song.Drums.Diffs[d]) > 0 {
				out = append(out, d)
			}
		case part == "prokeys":
			if k := e.Song.Keys[d]; k != nil && len(k.Notes) > 0 {
				out = append(out, d)
			}
		default:
			if t := e.Song.Five[part]; t != nil && t.Diffs[d] != nil && len(t.Diffs[d].Gems) > 0 {
				out = append(out, d)
			}
		}
	}
	return out
}

func (e *Editor) buildItems() {
	e.items = nil
	if e.view == nil {
		return
	}
	diff := song.DiffNames[e.diff]
	if e.isVocal() {
		e.buildVocals()
		return
	}
	switch e.part {
	case "drums":
		e.buildDrums()
	case "prokeys":
		ends := map[int]int{} // key -> where its held note ends
		for _, n := range e.view.ProkeysNotes(diff) {
			held := heldText(ends, n.Tick, n.Keys, func(k int) string { return PitchName(48 + k) })
			for i, k := range n.Keys {
				ends[k] = n.EndTicks[i]
			}
			it := Item{Tick: n.Tick, Time: n.Time}
			var names []string
			end := n.Tick
			order := make([]int, len(n.Keys))
			for i := range order {
				order[i] = i
			}
			sort.Slice(order, func(a, b int) bool { return n.Keys[order[a]] < n.Keys[order[b]] })
			for _, i := range order {
				k := n.Keys[i]
				name := PitchName(48 + k)
				names = append(names, name)
				end = max(end, n.EndTicks[i])
				it.Subs = append(it.Subs, Sub{Name: e.withLength(name, n.Tick, n.EndTicks[i]), Lane: k, Plays: e.keyPlays(k, n.Time, e.tmap.Time(n.EndTicks[i]))})
			}
			var extra []string
			if n.Gliss {
				extra = append(extra, "glissando")
			}
			if n.Star {
				extra = append(extra, "star power")
			}
			it.Desc = joinWords(append(append([]string{e.withLength(strings.Join(names, " "), n.Tick, end)}, extra...), held))
			if e.voice != nil {
				it.Plays = e.voice.Keys(n, e.tmap)
			}
			e.items = append(e.items, it)
		}
	default:
		prevTop := -1
		ends := map[int]int{} // fret -> where its held note ends
		for _, n := range e.view.Notes(e.part, diff) {
			held := heldText(ends, n.Tick, n.Frets, func(f int) string { return FretNames[f] })
			for _, f := range n.Frets {
				ends[f] = n.EndTick
			}
			kind := sound.KindOf(n, prevTop)
			it := Item{Tick: n.Tick, Time: n.Time}
			var names []string
			for _, f := range n.Frets {
				names = append(names, FretNames[f])
				var plays []*cuesynth.Play
				if e.voice != nil {
					plays = e.voice.Fret(f, kind, n.Time, n.End)
				}
				it.Subs = append(it.Subs, Sub{Name: FretNames[f], Lane: f, Plays: plays})
			}
			kindWord := ""
			switch n.Kind {
			case chartfile.HOPO:
				kindWord = "hopo"
			case chartfile.TAP:
				kindWord = "tap"
			}
			star := ""
			if n.Star {
				star = "star power"
			}
			it.Desc = joinWords([]string{e.withLength(strings.Join(names, " "), n.Tick, n.EndTick), kindWord, star, held})
			if e.voice != nil {
				it.Plays = e.voice.Five(n, prevTop)
			}
			prevTop = sound.TopFret(n)
			e.items = append(e.items, it)
		}
	}
}

// heldText is the notes still held from before at tick, as "green held"; "" when none. ends is each
// lane's last end; lanes the chord at tick plays again are left out.
func heldText(ends map[int]int, tick int, now []int, name func(int) string) string {
	var lanes []int
	for l, end := range ends {
		if end > tick && !containsInt(now, l) {
			lanes = append(lanes, l)
		}
	}
	if len(lanes) == 0 {
		return ""
	}
	sort.Ints(lanes)
	names := make([]string, len(lanes))
	for i, l := range lanes {
		names[i] = name(l)
	}
	return strings.Join(names, " ") + " held"
}

// heldAt is what is still held at a tick with no note of its own: "green held", or "".
func (e *Editor) heldAt(tick int) string {
	if e.view == nil {
		return ""
	}
	diff := song.DiffNames[e.diff]
	ends := map[int]int{}
	switch {
	case e.part == "prokeys":
		for _, n := range e.view.ProkeysNotes(diff) {
			if n.Tick >= tick {
				break
			}
			for i, k := range n.Keys {
				ends[k] = n.EndTicks[i]
			}
		}
		return heldText(ends, tick, nil, func(k int) string { return PitchName(48 + k) })
	case e.isFive():
		for _, n := range e.view.Notes(e.part, diff) {
			if n.Tick >= tick {
				break
			}
			for _, f := range n.Frets {
				ends[f] = n.EndTick
			}
		}
		return heldText(ends, tick, nil, func(f int) string { return FretNames[f] })
	}
	return ""
}

// withLength adds "sustain 2 beats" to a name when the note is held.
func (e *Editor) withLength(name string, tick, end int) string {
	if end <= tick {
		return name
	}
	b := e.bars[barAt(e.bars, tick)]
	return name + ", sustain " + lengthText(end-tick, b.BeatLen)
}

func (e *Editor) keyPlays(key int, at, end float64) []*cuesynth.Play {
	if e.voice == nil {
		return nil
	}
	return e.voice.Key(key, at, end)
}

func (e *Editor) buildDrums() {
	if e.Song.Drums == nil {
		return
	}
	kind := e.drumKind()
	star := map[int]bool{}
	for _, n := range e.view.DrumNotes(song.DiffNames[e.diff]) {
		star[n.Tick] = n.Star
	}
	hits := e.Song.Drums.Diffs[e.diff]
	for i := 0; i < len(hits); {
		j := i
		for j < len(hits) && hits[j].Tick == hits[i].Tick {
			j++
		}
		t := hits[i].Tick
		it := Item{Tick: t, Time: e.tmap.Time(t)}
		var names []string
		for _, h := range hits[i:j] {
			name := padName(h.Pad, h.Tom, kind)
			switch h.Dyn {
			case song.DynGhost:
				name = "ghost " + name
			case song.DynAccent:
				name = "accent " + name
			}
			names = append(names, name)
			var plays []*cuesynth.Play
			if e.voice != nil {
				plays = e.voice.DrumHit(drumHit(h, kind), kind, it.Time)
			}
			it.Subs = append(it.Subs, Sub{Name: name, Lane: h.Pad, Plays: plays})
			it.Plays = append(it.Plays, plays...)
		}
		extra := ""
		if star[t] {
			extra = "star power"
		}
		it.Desc = joinWords([]string{strings.Join(names, ", "), extra})
		e.items = append(e.items, it)
		i = j
	}
}

// drumHit is a model hit as the cue sounds take it.
func drumHit(h song.DrumHit, kind string) chartfile.DrumHit {
	lane := h.Pad
	if lane == song.PadKick2 {
		lane = 0
	}
	d := chartfile.NewDrumHit(lane, kind == chartfile.PRO && h.Pad >= song.PadYellow && h.Pad <= song.PadGreen && !h.Tom)
	switch h.Dyn {
	case song.DynGhost:
		d.Volume = 0.45
	case song.DynAccent:
		d.Volume = 1.0
	}
	return d
}

func (e *Editor) partSummary() string {
	n := len(e.items)
	word := "notes"
	if n == 1 {
		word = "note"
	}
	if e.isVocal() {
		return fmt.Sprintf("%s, %d %s", strings.Title(partName(e.part)), n, word)
	}
	return fmt.Sprintf("%s %s, %d %s", strings.Title(song.DiffNames[e.diff]), partName(e.part), n, word)
}

// itemAt is the index of the item at tick, or -1.
func (e *Editor) itemAt(tick int) int {
	i := sort.Search(len(e.items), func(i int) bool { return e.items[i].Tick >= tick })
	if i < len(e.items) && e.items[i].Tick == tick {
		return i
	}
	return -1
}

// positionText is the cursor's position; full says the measure even when it hasn't changed.
func (e *Editor) positionText(tick int, full bool) string {
	bi := barAt(e.bars, tick)
	b := e.bars[bi]
	text := beatText(b, tick)
	if full || bi != e.lastBar {
		text = fmt.Sprintf("measure %d, %s", bi+1, text)
	}
	e.lastBar = bi
	return text
}

func (e *Editor) sectionAt(tick int) (int, string) {
	idx, name := -1, ""
	for i, s := range e.Song.Sections() {
		if s.Tick <= tick {
			idx, name = i, s.Name
		}
	}
	return idx, name
}

// moveTo puts the cursor on tick, says where it is and what is there, and plays it.
func (e *Editor) moveTo(tick int, prefix string) {
	tick = max(0, tick)
	e.cursor, e.sub = tick, -1
	var parts []string
	if prefix != "" {
		parts = append(parts, prefix)
	}
	if si, name := e.sectionAt(tick); si != e.lastSection {
		e.lastSection = si
		if name != "" {
			parts = append(parts, name)
		}
	}
	parts = append(parts, e.positionText(tick, false))
	if m := e.markersAt(tick); m != "" {
		parts = append(parts, m)
	}
	i := e.itemAt(tick)
	var plays []*cuesynth.Play
	if i >= 0 {
		parts = append(parts, e.items[i].Desc)
		plays = e.items[i].Plays
	} else if held := e.heldAt(tick); held != "" {
		parts = append(parts, held)
	}
	e.host.Say(joinWords(parts))
	if e.host.Playing() && e.plainPlay && e.pm == nil && e.ltap == nil {
		// Playing: the song goes on from the new place (Home then plays from the start).
		e.startPlay(tick, -1, false)
		return
	}
	e.audition(e.tmap.Time(tick), plays)
}

func (e *Editor) audition(at float64, plays []*cuesynth.Play) {
	if e.host.Playing() {
		return
	}
	if len(plays) == 0 {
		e.host.Stop() // nothing here: cut off a held note still sounding (audition returns when playing)
		return
	}
	e.host.Audition(at, plays, 0)
}

func (e *Editor) say(text string) { e.host.Say(text) }

// cutSound stops a held note still sounding from moving, unless the song is playing.
func (e *Editor) cutSound() {
	if !e.host.Playing() {
		e.host.Stop()
	}
}

// --- moving ---

func (e *Editor) nextItem() {
	i := sort.Search(len(e.items), func(i int) bool { return e.items[i].Tick > e.cursor })
	if i >= len(e.items) {
		e.cutSound()
		e.say("No more notes")
		return
	}
	e.moveTo(e.items[i].Tick, "")
}

func (e *Editor) prevItem() {
	i := sort.Search(len(e.items), func(i int) bool { return e.items[i].Tick >= e.cursor }) - 1
	if i < 0 {
		e.cutSound()
		e.say("No earlier notes")
		return
	}
	e.moveTo(e.items[i].Tick, "")
}

func (e *Editor) stepSub(dir int) {
	i := e.itemAt(e.cursor)
	if i < 0 {
		e.say("No note here")
		return
	}
	subs := e.items[i].Subs
	n := e.sub + dir
	if e.sub < 0 {
		n = 0
		if dir < 0 {
			n = len(subs) - 1
		}
	}
	if n < 0 || n >= len(subs) {
		if len(subs) == 1 {
			e.say(subs[0].Name + ", only note")
		} else if n < 0 {
			e.say("Lowest")
		} else {
			e.say("Highest")
		}
		return
	}
	e.sub = n
	if e.part == "prokeys" {
		e.pitch = subs[n].Lane
	}
	e.say(subs[n].Name)
	e.audition(e.items[i].Time, subs[n].Plays)
}

func (e *Editor) gridStep() int {
	return e.keyLenTicks()
}

func (e *Editor) gridMove(dir int) {
	step := e.gridStep()
	bi := barAt(e.bars, e.cursor)
	b := e.bars[bi]
	var t int
	if dir > 0 {
		t = b.Tick + ((e.cursor-b.Tick)/step+1)*step
		if bi+1 < len(e.bars) && t > e.bars[bi+1].Tick {
			t = e.bars[bi+1].Tick
		}
	} else {
		if e.cursor == 0 {
			e.say("Start")
			return
		}
		if e.cursor == b.Tick && bi > 0 {
			b = e.bars[bi-1]
		}
		t = b.Tick + ((e.cursor-b.Tick-1)/step)*step
	}
	e.moveTo(t, "")
}

func (e *Editor) measureMove(dir int) {
	bi := barAt(e.bars, e.cursor)
	switch {
	case dir > 0 && bi+1 < len(e.bars):
		bi++
	case dir > 0:
		e.say("Last measure")
		return
	case e.cursor > e.bars[bi].Tick:
	case bi > 0:
		bi--
	default:
		e.say("Start")
		return
	}
	e.moveTo(e.bars[bi].Tick, "")
}

func (e *Editor) beatMove(dir int) {
	b := e.bars[barAt(e.bars, e.cursor)]
	off := e.cursor - b.Tick
	var t int
	if dir > 0 {
		t = b.Tick + (off/b.BeatLen+1)*b.BeatLen
	} else {
		if e.cursor == 0 {
			e.say("Start")
			return
		}
		if off == 0 {
			b = e.bars[max(0, barAt(e.bars, e.cursor)-1)]
			off = e.cursor - b.Tick
		}
		t = b.Tick + ((off-1)/b.BeatLen)*b.BeatLen
	}
	e.moveTo(t, "")
}

func (e *Editor) sectionMove(dir int) {
	secs := e.Song.Sections()
	if len(secs) == 0 {
		e.say("This chart has no sections")
		return
	}
	if dir > 0 {
		for _, s := range secs {
			if s.Tick > e.cursor {
				e.lastSection = -2
				e.moveTo(s.Tick, "")
				e.markKind, e.markTick = "section", s.Tick
				return
			}
		}
		e.say("No more sections")
		return
	}
	for i := len(secs) - 1; i >= 0; i-- {
		if secs[i].Tick < e.cursor {
			e.lastSection = -2
			e.moveTo(secs[i].Tick, "")
			e.markKind, e.markTick = "section", secs[i].Tick
			return
		}
	}
	e.say("No earlier sections")
}

func (e *Editor) endTick() int {
	last := 0
	if len(e.items) > 0 {
		last = e.items[len(e.items)-1].Tick
	}
	if e.AudioLength > 0 {
		last = max(last, e.tmap.TickAt(e.AudioLength))
	}
	return last
}

func (e *Editor) goToMeasure() {
	e.host.Ask("Go to measure", fmt.Sprintf("Measure number, 1 to %d:", len(e.bars)), "", func(text string) {
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || n < 1 || n > len(e.bars) {
			e.say(fmt.Sprintf("Type a measure from 1 to %d", len(e.bars)))
			return
		}
		e.lastBar = -1
		e.moveTo(e.bars[n-1].Tick, "")
	})
}

func (e *Editor) fullPosition() {
	t := e.tmap.Time(e.cursor)
	us := e.Song.Tempos[0].US
	for _, tp := range e.Song.Tempos {
		if tp.Tick <= e.cursor {
			us = tp.US
		}
	}
	sig := e.Song.Sigs[0]
	for _, g := range e.Song.Sigs {
		if g.Tick <= e.cursor {
			sig = g
		}
	}
	e.say(fmt.Sprintf("%s, %s seconds, tempo %s, %d %d time", e.positionText(e.cursor, true),
		strconv.FormatFloat(math.Round(t*100)/100, 'f', -1, 64), bpmText(us), sig.Num, sig.Den))
}

func bpmText(us int) string {
	return strconv.FormatFloat(math.Round(60e6/float64(us)*100)/100, 'f', -1, 64)
}

// --- parts and difficulties ---

func (e *Editor) partList() []string {
	var out []string
	for _, p := range Parts {
		if !e.ReadOnly || len(e.diffsWithNotes(p.Key)) > 0 {
			out = append(out, p.Key)
		}
	}
	return out
}

func (e *Editor) cyclePart(dir int) {
	list := e.partList()
	if len(list) == 0 {
		e.say("This chart has no parts the editor shows")
		return
	}
	i := 0
	for k, p := range list {
		if p == e.part {
			i = k
		}
	}
	i = (i + dir + len(list)) % len(list)
	e.setPart(list[i])
	e.trackToPart()
	e.say(e.partSummary())
}

// setPart makes key the part being edited, keeping the difficulty when it has notes.
func (e *Editor) setPart(key string) {
	e.part = key
	if e.isVocal() {
		e.diff = song.Expert
	} else if e.want >= 0 {
		e.diff = e.want
	}
	e.sel = map[int]bool{}
	// A picked difficulty stays even when the part has no notes there yet, except in a chart that
	// can't be edited, where an empty difficulty would show nothing.
	if d := e.diffsWithNotes(e.part); len(d) > 0 && !containsInt(d, e.diff) && (e.want < 0 || e.ReadOnly) {
		e.diff = d[len(d)-1]
	}
	e.buildItems()
	e.sub = -1
}

func containsInt(a []int, x int) bool {
	for _, v := range a {
		if v == x {
			return true
		}
	}
	return false
}

func (e *Editor) cycleDiff(dir int) {
	if e.isVocal() {
		e.say("Vocals have one difficulty")
		return
	}
	list := []int{0, 1, 2, 3}
	if e.ReadOnly {
		list = e.diffsWithNotes(e.part)
	}
	if len(list) == 0 {
		e.say("This part has no notes")
		return
	}
	i := 0
	for k, d := range list {
		if d == e.diff {
			i = k
		}
	}
	i = (i + dir + len(list)) % len(list)
	e.diff = list[i]
	e.want = e.diff
	e.sel = map[int]bool{}
	e.buildItems()
	e.sub = -1
	e.say(e.partSummary())
}

// --- playback ---

func (e *Editor) songEnd() float64 {
	end := e.AudioLength
	if len(e.items) > 0 {
		end = math.Max(end, e.items[len(e.items)-1].Time+3)
	}
	return math.Max(end, e.tmap.Time(e.endTick())+1)
}

func (e *Editor) playPlays(from, to float64) []*cuesynth.Play {
	var plays []*cuesynth.Play
	if e.noteSounds {
		plays = e.repeatPlays(from, to)
	}
	if e.noteSounds && plays == nil {
		for _, it := range e.items {
			if it.Time >= from-0.001 && it.Time < to {
				plays = append(plays, it.Plays...)
			}
		}
	}
	return plays
}

// beatPlays is the metronome's clicks from from to to, played under every playback so M turns them
// on and off without restarting it.
func (e *Editor) beatPlays(from, to float64) []*cuesynth.Play {
	if e.voice == nil {
		return nil
	}
	return e.voice.Beats(e.beats, from, to, 0.8)
}

// repeatPlays is what Space plays with Listen and Repeat chosen in F3: the game's schedule (each
// pattern's calls in the bars before it, the swells and the hit bar clicks on your turn), as play mode
// and the song preview have it. Nil with Play What You Hear, on vocals or with no notes: then Space plays
// each note's own sound on its time.
func (e *Editor) repeatPlays(from, to float64) []*cuesynth.Play {
	if e.voice == nil || e.isVocal() {
		return nil
	}
	p := project.ReadPrefs()
	o := playOptions(p, e.voice.Base())
	if !o.ListenRepeat {
		return nil
	}
	all := e.voice.PlayCues(e.view, e.part, song.DiffNames[e.diff], o).Plays
	if len(all) == 0 {
		return nil
	}
	plays := []*cuesynth.Play{}
	for _, pl := range all {
		if pl.Start >= from-0.001 && pl.Start < to {
			plays = append(plays, pl)
		}
	}
	return plays
}

func (e *Editor) startPlay(fromTick int, toTick int, loop bool) {
	from := e.tmap.Time(fromTick)
	to := e.songEnd()
	if toTick >= 0 {
		to = e.tmap.Time(toTick)
	}
	e.playFrom = fromTick
	e.plainPlay = !loop
	e.stageQueue(from)
	e.host.Play(PlayRequest{From: from, To: to, Plays: e.playPlays(from, to), Beats: e.beatPlays(from, to), Song: e.HasAudio, Loop: loop, Speed: e.speed})
}

func (e *Editor) togglePlay() {
	if e.host.Playing() {
		e.host.Stop()
		e.say("Stop")
		return
	}
	e.say("Play")
	e.startPlay(e.cursor, -1, false)
}

func (e *Editor) stopHere() {
	if !e.host.Playing() {
		e.say("Not playing")
		return
	}
	pos := e.host.Position()
	e.host.Stop()
	e.lastBar = -1
	e.moveTo(e.tmap.TickAt(pos), "Stop")
}

func (e *Editor) playLoop() {
	if e.loopA < 0 || e.loopB <= e.loopA {
		e.say("Set the loop start with Alt Shift left bracket and the end with Alt Shift right bracket first")
		return
	}
	if e.host.Playing() {
		e.host.Stop()
		e.say("Stop")
		return
	}
	e.say("Loop")
	e.startPlay(e.loopA, e.loopB, true)
}

// restart applies a changed setting to the playback running.
func (e *Editor) restart() {
	if !e.host.Playing() {
		return
	}
	pos := e.host.Position()
	e.host.Stop()
	e.startPlay(e.tmap.TickAt(pos), -1, false)
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// PlaybackEnded is called by the host when playback reaches its end.
func (e *Editor) PlaybackEnded() {
	if e.pm != nil {
		e.cutStem(false)
		e.pm = nil
	}
	e.say("End of song")
}

// Cursor is the cursor tick.
func (e *Editor) Cursor() int { return e.cursor }

// Items is the current part and difficulty's notes.
func (e *Editor) Items() []Item { return e.items }
