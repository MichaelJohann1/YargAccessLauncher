package edit

import (
	"fmt"
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
)

// Virtual key codes (Windows), so the editor can be driven without the window.
const (
	KeyBack      = 0x08
	KeyTab       = 0x09
	KeyReturn    = 0x0D
	KeyEscape    = 0x1B
	KeySpace     = 0x20
	KeyPageUp    = 0x21
	KeyPageDown  = 0x22
	KeyEnd       = 0x23
	KeyHome      = 0x24
	KeyLeft      = 0x25
	KeyUp        = 0x26
	KeyRight     = 0x27
	KeyDown      = 0x28
	KeyDelete    = 0x2E
	KeyF1        = 0x70
	KeyF3        = 0x72
	KeyF5        = 0x74
	KeyF6        = 0x75
	KeyF7        = 0x76
	KeyF12       = 0x7B
	KeySemi      = 0xBA // ;
	KeyEquals    = 0xBB // =
	KeyComma     = 0xBC
	KeyMinus     = 0xBD
	KeyPeriod    = 0xBE
	KeyLBracket  = 0xDB // [
	KeyRBracket  = 0xDD // ]
	KeyQuote     = 0xDE // '
	KeyBackslash = 0xDC
)

// Modifiers.
const (
	Ctrl  = 1
	Shift = 2
	Alt   = 4
)

type binding struct {
	key, mods int
	name      string // how the key is said
	does      string
	run       func(e *Editor)
	readOnly  bool // works in a read-only chart
}

// group is a heading in the key list.
type group struct {
	title string
	keys  []binding
}

func (e *Editor) groups() []group {
	return []group{
		{"Moving", []binding{
			{KeyRight, 0, "Right Arrow", "next note or chord; plays it and says what it is", (*Editor).nextItem, true},
			{KeyLeft, 0, "Left Arrow", "previous note or chord", (*Editor).prevItem, true},
			{KeyUp, 0, "Up Arrow", "the track above: the tracks are Mix (the whole song) at the top, then each stem (song.ogg is Backing); says its volume and whether it is muted or soloed. A stem's track edits its part: the guitar stem is guitar, keys is keys and pro keys, vocals is vocals and harmonies", func(e *Editor) { e.moveTrack(-1) }, true},
			{KeyDown, 0, "Down Arrow", "the track below", func(e *Editor) { e.moveTrack(1) }, true},
			{KeyUp, Shift, "Shift Up Arrow", "higher note in the chord; says and plays that one note", func(e *Editor) { e.stepSub(1) }, true},
			{KeyDown, Shift, "Shift Down Arrow", "lower note in the chord", func(e *Editor) { e.stepSub(-1) }, true},
			{KeyRight, Ctrl, "Control Right Arrow", "one duration step later, onto empty places too", func(e *Editor) { e.gridMove(1) }, true},
			{KeyLeft, Ctrl, "Control Left Arrow", "one duration step earlier", func(e *Editor) { e.gridMove(-1) }, true},
			{KeyPageDown, Ctrl, "Control Page Down", "next beat", func(e *Editor) { e.beatMove(1) }, true},
			{KeyPageUp, Ctrl, "Control Page Up", "previous beat", func(e *Editor) { e.beatMove(-1) }, true},
			{KeyPageDown, 0, "Page Down", "next measure", func(e *Editor) { e.measureMove(1) }, true},
			{KeyPageUp, 0, "Page Up", "previous measure", func(e *Editor) { e.measureMove(-1) }, true},
			{KeyQuote, 0, "Apostrophe", "next section", func(e *Editor) { e.sectionMove(1) }, true},
			{KeySemi, 0, "Semicolon", "previous section", func(e *Editor) { e.sectionMove(-1) }, true},
			{KeyQuote, Shift, "Shift Apostrophe", "next stage event (camera, lighting, effect, band member), saying what happens there", func(e *Editor) { e.stageMove(1) }, true},
			{KeySemi, Shift, "Shift Semicolon", "previous stage event", func(e *Editor) { e.stageMove(-1) }, true},
			{KeyHome, 0, "Home", "start of the song", func(e *Editor) { e.lastBar = -1; e.moveTo(0, "Start") }, true},
			{KeyEnd, 0, "End", "end of the song", func(e *Editor) { e.lastBar = -1; e.moveTo(e.endTick(), "End") }, true},
			{'G', Ctrl, "Control G", "go to a measure by number", (*Editor).goToMeasure, true},
			{'J', Ctrl | Shift, "Control Shift J", "say the full position: measure, beat, seconds, tempo and time signature", (*Editor).fullPosition, true},
		}},
		{"Duration and note input", e.entryKeys()},
		{"Playing", []binding{
			{KeySpace, 0, "Space", "play from the cursor; again stops and goes back to the cursor", (*Editor).togglePlay, true},
			{KeySpace, Shift, "Shift Space", "while playing, stop and leave the cursor where it stopped; when stopped, select or unselect the chord at the cursor", (*Editor).shiftSpace, true},
			{KeySpace, Ctrl, "Control Space", "play the loop between the loop start and end, again to stop", (*Editor).playLoop, true},
			{KeyLBracket, Alt | Shift, "Alt Shift Left Bracket", "set the loop start at the cursor", func(e *Editor) {
				e.loopA = e.cursor
				e.say("Loop start, " + e.positionText(e.cursor, true))
			}, true},
			{KeyRBracket, Alt | Shift, "Alt Shift Right Bracket", "set the loop end at the cursor", func(e *Editor) {
				e.loopB = e.cursor
				e.say("Loop end, " + e.positionText(e.cursor, true))
			}, true},
			{KeyLBracket, 0, "Left Bracket", "slower playback, down to 50 percent", func(e *Editor) { e.setSpeed(-0.1) }, true},
			{KeyRBracket, 0, "Right Bracket", "faster playback, up to 100 percent", func(e *Editor) { e.setSpeed(0.1) }, true},
			{'M', 0, "M", "metronome on or off, also while playing", func(e *Editor) {
				e.metronome = !e.metronome
				p := project.ReadPrefs()
				p.Metronome = e.metronome
				project.WritePrefs(p)
				e.say("Metronome " + onOff(e.metronome))
				e.host.MixChanged()
			}, true},
			{KeyF5, 0, "F5", "mute or unmute the track you are on (Up and Down): a stem, or the whole song", (*Editor).toggleMute, true},
			{KeyF6, 0, "F6", "solo or unsolo the stem you are on (Up and Down): only soloed stems play. On Mix it unsolos every stem", (*Editor).toggleSolo, true},
			{KeyUp, Ctrl, "Control Up Arrow", "the track you are on (Up and Down) louder: the song, or a stem", func(e *Editor) { e.songVolume(0.1) }, true},
			{KeyDown, Ctrl, "Control Down Arrow", "that track quieter", func(e *Editor) { e.songVolume(-0.1) }, true},
			{KeyUp, Ctrl | Shift, "Control Shift Up Arrow", "cues louder: note sounds and the metronome", func(e *Editor) { e.cueVolume(0.1) }, true},
			{KeyDown, Ctrl | Shift, "Control Shift Down Arrow", "cues quieter", func(e *Editor) { e.cueVolume(-0.1) }, true},
			{'P', 0, "P", "play mode from the cursor: the part plays as in the game, with the cues ahead of the notes, and you play along: on guitar and bass hold frets on 1 to 5 and strum with Up or Down Arrow, as in the game; drums on the number keys (1 kick, 2 red, 3 yellow, 4 blue, 5 green; five-lane 5 orange, 6 green); pro keys on the number row (1 to 0, minus and equals are C to B; Left and Right Bracket change the octave). Guitars, drum kits, gamepads and MIDI keyboards and drum kits play too. Escape stops", func(e *Editor) { e.startPlayMode(false) }, false},
			{'P', Shift, "Shift P", "play mode from the start", func(e *Editor) { e.startPlayMode(true) }, false},
		}},
		{"Parts", []binding{
			{'D', Alt, "Alt D", "next difficulty", func(e *Editor) { e.cycleDiff(1) }, true},
			{'D', Alt | Shift, "Alt Shift D", "previous difficulty", func(e *Editor) { e.cycleDiff(-1) }, true},
			{'T', 0, "T", "next part, on the difficulty you picked; the track list moves to its stem", func(e *Editor) { e.cyclePart(1) }, true},
			{'T', Shift, "Shift T", "previous part", func(e *Editor) { e.cyclePart(-1) }, true},
		}},
		{"Notes", append(e.partKeys(), []binding{
			{KeyRBracket, Ctrl, "Control Right Bracket", "longer sustain by one duration step, on the chord or the note picked with Shift Up and Down", func(e *Editor) { e.sustain(1) }, false},
			{KeyLBracket, Ctrl, "Control Left Bracket", "shorter sustain by one duration step", func(e *Editor) { e.sustain(-1) }, false},
			{KeyLBracket, Ctrl | Shift, "Control Shift Left Bracket", "no sustain", func(e *Editor) { e.sustain(0) }, false},
			{KeyDelete, 0, "Delete", "delete the selection, the note picked with Shift Up and Down, or the chord. Right after moving to a section or stage event, or where there is no note, it deletes the section or stage event there; with several stage events at one place it asks which", (*Editor).deleteHere, false},
			{'S', Alt, "Alt S", "star power over the selection or the chord; again removes it", (*Editor).star, false},
			{'O', Alt, "Alt O", "solo over the selection or the chord; again removes it", (*Editor).solo, false},
			{'N', Ctrl, "Control N", "section at the cursor: pick a name (intro, verse, chorus, bridge, solo, outro and more, numbered for you), type one, or remove the one there", (*Editor).section, false},
			{'D', Ctrl, "Control D", "copy this difficulty's notes to another difficulty", (*Editor).copyDifficulty, false},
			{'R', Ctrl | Shift, "Control Shift R", "make Hard, Medium and Easy from Expert, for this part or every part, filling only the empty difficulties or replacing them: fewer notes, smaller chords, and on Medium and Easy fewer frets. Undo takes it back", (*Editor).autoReduce, false},
			{'A', Ctrl | Shift, "Control Shift A", "stage events: add a camera cut, special shot, lighting, effect, spotlight, singalong or band member's state at the cursor, or fill in the whole song from the notes (drum hits, guitar and bass hand positions, players resting or playing, camera cuts and lighting by section)", (*Editor).stageAdd, false},
			{'L', Ctrl | Shift, "Control Shift L", "list the stage events in song order: camera cuts, lighting changes, effects and when each band member rests, plays or solos, with where each one is; Enter on one goes there. F3 turns speaking them while playing on or off", (*Editor).stageList, true},
			{KeyF7, 0, "F7", "chart check: lists problems in this part, Enter on one goes there", (*Editor).chartCheck, true},
		}...)},
		{"Selecting", []binding{
			{KeyRight, Shift, "Shift Right Arrow", "select this chord and the next, moving there", func(e *Editor) { e.extendSelect(1) }, false},
			{KeyLeft, Shift, "Shift Left Arrow", "select this chord and the previous", func(e *Editor) { e.extendSelect(-1) }, false},
			{'A', Ctrl, "Control A", "select every note in this part and difficulty", (*Editor).selectAll, false},
			{KeySpace, Ctrl | Shift, "Control Shift Space", "say what is selected", (*Editor).saySelection, false},
			{KeyRight, Alt, "Alt Right Arrow", "move the selection or the chord one duration step later", func(e *Editor) { e.moveSelection(1) }, false},
			{KeyLeft, Alt, "Alt Left Arrow", "move the selection or the chord one duration step earlier", func(e *Editor) { e.moveSelection(-1) }, false},
			{'C', Ctrl, "Control C", "copy the selection or the chord", func(e *Editor) { e.copySel(false) }, false},
			{'X', Ctrl, "Control X", "cut the selection or the chord", func(e *Editor) { e.copySel(true) }, false},
			{'V', Ctrl, "Control V", "paste at the cursor", (*Editor).paste, false},
		}},
		{"Project", []binding{
			{'S', Ctrl, "Control S", "save the song's .sng: the chart, the song details, the audio and stems", (*Editor).save, false},
			{'Z', Ctrl, "Control Z", "undo, saying what was undone", (*Editor).doUndo, false},
			{'Z', Ctrl | Shift, "Control Shift Z", "redo", (*Editor).doRedo, false},
			{KeyReturn, Alt, "Alt Enter", "song details: name, artist, album, year, genre, charter, preview start, audio delay, a count-in to add or remove, and a skill rating 0 to 6 for each charted part", (*Editor).details, false},
			{'K', Ctrl, "Control K", "add a count-in: one or two bars of clicks before the song, at its opening tempo and time signature, or remove the count-in. The chart and loop markers move, every stem gets silence in front and the backing track clicks. The audio files stay as they are; only the copy for YARG has the count-in. Undo takes it back", (*Editor).countInKey, false},
			{'O', Ctrl, "Control O", "import a score (MIDI or MusicXML) into this chart: its tempo map, sections, pro keys, keys and vocals replace the chart's, the other parts stay. When the song has audio it asks whether the score's sounds replace it or only the chart comes in, to line up with the audio. Undo takes it back", (*Editor).importScoreKey, false},
			{KeyDelete, Ctrl | Shift, "Control Shift Delete", "delete the stem you are on in the track list (Up and Down). Undo brings it back. The file stays in the project, but isn't played or copied to YARG", (*Editor).deleteTrack, false},
		}},
		{"Tempo map", append(e.tempoNudgeKeys(), []binding{
			{KeyBackslash, 0, "Backslash", "tap tempo: tap it on each beat, with the song playing or stopped. Nothing is said; from the fourth tap the tempo where the cursor is follows your taps. Wait 2 seconds to start a new run of taps. Control Shift J says the tempo; Undo takes it back", (*Editor).quickTap, false},
			{'T', Ctrl | Shift, "Control Shift T", "time signature from the cursor's measure", (*Editor).timeSignature, false},
			{KeyDelete, Shift, "Shift Delete", "remove the tempo or time signature change at the cursor", (*Editor).removeMarker, false},
			{KeyComma, Alt, "Alt Comma", "the whole chart 5 milliseconds earlier against the audio", func(e *Editor) { e.nudgeOffset(5) }, false},
			{KeyPeriod, Alt, "Alt Period", "the whole chart 5 milliseconds later against the audio", func(e *Editor) { e.nudgeOffset(-5) }, false},
		}...)},
		{"Help", []binding{
			{KeyF1, 0, "F1", "this list of keys", (*Editor).showHelp, true},
			{KeyF12, 0, "F12", "key help: each key says what it does without doing it; F12 again ends it", nil, true},
			{KeyF3, 0, "F3", "editor settings, in two tabs. Editor: the metronome, note sounds while playing, speaking stage events while playing, the timing calibration with its Calibrate timing button, and the controllers connected. Play Styles: Play Style, Call Length, Cue Repeated Notes, the look-ahead and the timing window, as in YargAccess. Listen and Repeat works in play mode and when Space plays", (*Editor).editorSettings, true},
			{KeyEscape, 0, "Escape", "stop playing, clear the selection, or close the editor", (*Editor).escape, true},
		}},
	}
}

func (e *Editor) setSpeed(d float64) {
	s := e.speed + d
	s = float64(int(s*10+0.5)) / 10
	if s < 0.5 || s > 1.0 {
		e.say(fmt.Sprintf("Speed %d percent", int(e.speed*100+0.5)))
		return
	}
	e.speed = s
	e.say(fmt.Sprintf("Speed %d percent", int(s*100+0.5)))
	e.restart()
}

func (e *Editor) escape() {
	if e.host.Playing() {
		e.host.Stop()
		e.say("Stop")
		return
	}
	if e.clearSelection() {
		return
	}
	e.host.Stop()
	e.host.Close()
}

// pitchPart says whether the part has a pitch cursor (pro keys and vocals).
func (e *Editor) pitchPart() bool { return e.part == "prokeys" || e.isVocal() }

// HelpText is every key, by group.
func (e *Editor) HelpText() string {
	var b strings.Builder
	b.WriteString("Chart editor keys.\r\n")
	if e.ReadOnly {
		b.WriteString("This chart is open read only: you can move and listen, not change it or use play mode.\r\n")
	}
	for _, g := range e.groups() {
		b.WriteString("\r\n" + g.title + "\r\n")
		for _, k := range g.keys {
			if e.ReadOnly && !k.readOnly {
				continue
			}
			b.WriteString(k.name + ": " + k.does + ".\r\n")
		}
	}
	return b.String()
}

func (e *Editor) showHelp() { e.host.ShowText("Chart editor keys", e.HelpText()) }

// Key handles a key press and reports whether the editor used it.
func (e *Editor) Key(key, mods int) bool {
	if e.ltap != nil {
		e.lyricTapKey(key, mods)
		return true
	}
	if e.pm != nil {
		e.playModeKey(key, mods)
		return true
	}
	e.afterEntry, e.justEntered = e.justEntered, false
	if e.noteInput && !e.keyHelp && key == KeyEscape && mods == 0 {
		e.toggleNoteInput()
		return true
	}
	if key == KeyF12 && mods == 0 {
		e.keyHelp = !e.keyHelp
		if e.keyHelp {
			e.say("Key help on. Press keys to hear what they do. F12 ends it.")
		} else {
			e.say("Key help off")
		}
		return true
	}
	if !e.keyHelp && !(key == KeyDelete && mods == 0) {
		e.markKind = ""
	}
	for _, g := range e.groups() {
		for _, k := range g.keys {
			if k.key != key || k.mods != mods {
				continue
			}
			if e.keyHelp {
				e.say(k.name + ": " + k.does)
				return true
			}
			if e.ReadOnly && !k.readOnly {
				e.say("Read only")
				return true
			}
			if k.run != nil {
				k.run(e)
			}
			return true
		}
	}
	if e.keyHelp {
		e.say("Not used")
		return true
	}
	return false
}

// partKeys is the keys only one kind of part has.
func (e *Editor) partKeys() []binding {
	if e.part == "drums" {
		return []binding{
			{'C', Alt, "Alt C", "pro drums: cymbal or tom, on the pad picked with Shift Up and Down or every yellow, blue and green in the chord or selection", (*Editor).toggleCymbal, false},
			{'V', 0, "V", "normal, ghost or accent, on the pad picked with Shift Up and Down or every pad but the kick in the chord or selection", (*Editor).cycleDynamic, false},
			{'F', Alt, "Alt F", "drum fill, where star power is turned on, over the selection or the chord; again removes it", func(e *Editor) {
				e.drumPhrase("drum fill", []int{song.NoteFill1, song.NoteFill1 + 1, song.NoteFill1 + 2, song.NoteFill1 + 3, song.NoteFill5})
			}, false},
			{'R', Alt, "Alt R", "roll over the selection or the chord; again removes it", func(e *Editor) { e.drumPhrase("roll", []int{song.NoteTremolo}) }, false},
			{'R', Alt | Shift, "Alt Shift R", "special roll, on two pads, over the selection or the chord", func(e *Editor) { e.drumPhrase("special roll", []int{song.NoteTrill}) }, false},
			{'D', Ctrl | Shift, "Control Shift D", "drum type: four-lane, pro drums or five-lane", (*Editor).setDrumType, false},
		}
	}
	if e.isVocal() {
		out := []binding{
			{KeyUp, Alt, "Alt Up Arrow", "the note at the cursor a semitone higher, or the pitch cursor when there is no note; says and plays it", func(e *Editor) { e.vocalPitch(1) }, false},
			{KeyDown, Alt, "Alt Down Arrow", "a semitone lower", func(e *Editor) { e.vocalPitch(-1) }, false},
			{KeyUp, Alt | Shift, "Alt Shift Up Arrow", "an octave higher", func(e *Editor) { e.vocalPitch(12) }, false},
			{KeyDown, Alt | Shift, "Alt Shift Down Arrow", "an octave lower", func(e *Editor) { e.vocalPitch(-12) }, false},
			{'I', 0, "I", "insert a note at the cursor with the pitch cursor's pitch and the note length", func(e *Editor) { e.vocalInsert(false, false) }, false},
			{'I', Shift, "Shift I", "insert and move the cursor on by the note length", func(e *Editor) { e.vocalInsert(true, false) }, false},
			{'I', Ctrl | Shift, "Control Shift I", "insert a percussion hit at the cursor", func(e *Editor) { e.vocalInsert(false, true) }, false},
		}
		return append(out, []binding{
			{KeyReturn, 0, "Enter", "type the lyric of the note at the cursor; end it with a hyphen when the word goes on", (*Editor).setLyric, false},
			{KeyReturn, Shift, "Shift Enter", "paste lyrics: paste a whole song's words and they go on the sung notes from the cursor on, one word per note; split a word over notes with hyphens, like hel-lo", (*Editor).pasteLyrics, false},
			{'U', 0, "U", "unpitched (spoken or shouted) or sung, on the note at the cursor", (*Editor).toggleUnpitched, false},
			{'L', Shift, "Shift L", "slide: the note at the cursor glides from the note before; again makes it a plain note", (*Editor).toggleSlide, false},
			{KeyUp, Ctrl | Alt, "Control Alt Up Arrow", "transpose the note, or the selection, up a semitone", func(e *Editor) { e.transpose(1) }, false},
			{KeyDown, Ctrl | Alt, "Control Alt Down Arrow", "transpose down a semitone", func(e *Editor) { e.transpose(-1) }, false},
			{KeyUp, Ctrl | Alt | Shift, "Control Alt Shift Up Arrow", "transpose up an octave", func(e *Editor) { e.transpose(12) }, false},
			{KeyDown, Ctrl | Alt | Shift, "Control Alt Shift Down Arrow", "transpose down an octave", func(e *Editor) { e.transpose(-12) }, false},
			{'B', Alt, "Alt B", "a line (phrase) over the selection or the note; again removes it", (*Editor).vocalPhrase, false},
			{'B', Ctrl, "Control B", "make every line again, starting a new one after each gap of the beats you type", (*Editor).autoPhrases, false},
			{'L', Ctrl, "Control L", "lyric tap: paste the words, then the song plays and Space places each syllable, held as long as it is sung", (*Editor).startLyricTap, false},
		}...)
	}
	if e.part == "prokeys" {
		out := []binding{
			{KeyUp, Alt, "Alt Up Arrow", "pitch cursor up a semitone; says and plays it", func(e *Editor) { e.movePitch(1) }, false},
			{KeyDown, Alt, "Alt Down Arrow", "pitch cursor down a semitone", func(e *Editor) { e.movePitch(-1) }, false},
			{KeyUp, Alt | Shift, "Alt Shift Up Arrow", "pitch cursor up an octave", func(e *Editor) { e.movePitch(12) }, false},
			{KeyDown, Alt | Shift, "Alt Shift Down Arrow", "pitch cursor down an octave", func(e *Editor) { e.movePitch(-12) }, false},
			{'I', 0, "I", "insert a note at the cursor with the pitch cursor's pitch and the note length, or remove it when it is there", func(e *Editor) { e.insertKey(false) }, false},
			{'I', Shift, "Shift I", "insert and move the cursor on by the note length", func(e *Editor) { e.insertKey(true) }, false},
		}
		return append(out, []binding{
			{KeyUp, Ctrl | Alt, "Control Alt Up Arrow", "transpose the note picked with Shift Up and Down, the chord or the selection up a semitone", func(e *Editor) { e.transpose(1) }, false},
			{KeyDown, Ctrl | Alt, "Control Alt Down Arrow", "transpose down a semitone", func(e *Editor) { e.transpose(-1) }, false},
			{KeyUp, Ctrl | Alt | Shift, "Control Alt Shift Up Arrow", "transpose up an octave", func(e *Editor) { e.transpose(12) }, false},
			{KeyDown, Ctrl | Alt | Shift, "Control Alt Shift Down Arrow", "transpose down an octave", func(e *Editor) { e.transpose(-12) }, false},
			{'R', Alt, "Alt R", "trill over the selection or the chord; again removes it", func(e *Editor) { e.togglePhrase("trill", []int{song.NoteTrill}, 100) }, false},
			{'R', Alt | Shift, "Alt Shift R", "glissando over the selection or the chord; again removes it", func(e *Editor) { e.togglePhrase("glissando", []int{song.NoteTremolo}, 100) }, false},
			{'R', Ctrl | Alt, "Control Alt R", "say the range shift at the cursor; range shifts are placed from the notes", (*Editor).rangeAt, true},
		}...)
	}
	if e.isFive() {
		return []binding{
			{'H', Alt, "Alt H", "natural, forced hopo, forced strum or tap, on the chord or the selection", (*Editor).cycleForce, false},
			{'R', Alt, "Alt R", "trill over the selection or the chord; again removes it", func(e *Editor) { e.togglePhrase("trill", []int{song.NoteTrill}, 100) }, false},
			{'R', Alt | Shift, "Alt Shift R", "tremolo over the selection or the chord; again removes it", func(e *Editor) { e.togglePhrase("tremolo", []int{song.NoteTremolo}, 100) }, false},
		}
	}
	return nil
}

func (e *Editor) laneKey(i int) {
	if !e.isFive() {
		e.say("Editing " + partName(e.part) + " comes in a later update")
		return
	}
	e.toggleFret(i)
}
func (e *Editor) star() {
	if e.isVocal() {
		e.vocalStar()
		return
	}
	e.togglePhrase("star power", []int{song.NoteStar}, 100)
}

func (e *Editor) solo() {
	if e.isVocal() {
		e.say("Vocals have no solos")
		return
	}
	n := song.NoteSolo
	if e.part == "prokeys" {
		n = song.NoteKeysSolo
	}
	e.togglePhrase("solo", []int{n}, 100)
}

func (e *Editor) shiftSpace() {
	switch {
	case e.host.Playing():
		e.stopHere()
	case e.ReadOnly:
		e.say("Read only")
	default:
		e.toggleSelect()
	}
}

// tempoNudgeKeys is Alt Page Up and Down on a tempo change, on every part.
func (e *Editor) tempoNudgeKeys() []binding {
	return []binding{
		{KeyPageUp, Alt, "Alt Page Up", "on a tempo change, tempo up 0.1", func(e *Editor) { e.nudgeTempo(0.1) }, false},
		{KeyPageDown, Alt, "Alt Page Down", "on a tempo change, tempo down 0.1", func(e *Editor) { e.nudgeTempo(-0.1) }, false},
		{KeyPageUp, Alt | Shift, "Alt Shift Page Up", "on a tempo change, tempo up 1", func(e *Editor) { e.nudgeTempo(1) }, false},
		{KeyPageDown, Alt | Shift, "Alt Shift Page Down", "on a tempo change, tempo down 1", func(e *Editor) { e.nudgeTempo(-1) }, false},
	}
}
