package ui

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/jchv/go-webview2/webviewloader"
	"github.com/lxn/walk"
	"github.com/lxn/win"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/edit"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/config"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/docpages"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/news"
)

// chartHelpMarkdown is the guide followed by every editor key, as Markdown.
func chartHelpMarkdown() string { return chartHelp + "\n\n" + keysMarkdown(edit.AllKeysText()) }

// chartHelpHTML is the Chart editor help as a web page: headings for each topic and lists, which a
// screen reader moves through in browse mode (H by heading, L by list).
func chartHelpHTML(script bool) string {
	return docpages.Page("Chart editor help", docpages.MarkdownToHTML(chartHelpMarkdown()), script)
}

// keysMarkdown turns the editor's key list (an intro line, then blocks of a title and its keys) into
// a heading per block and a list of its keys.
func keysMarkdown(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var b strings.Builder
	b.WriteString("## Every key\n")
	for i, block := range strings.Split(strings.TrimSpace(text), "\n\n") {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		if i == 0 {
			b.WriteString("\n" + strings.Join(lines, " ") + "\n")
			continue
		}
		b.WriteString("\n### " + lines[0] + "\n\n")
		for _, l := range lines[1:] {
			// A key named with * would otherwise start italics.
			b.WriteString("- " + strings.ReplaceAll(l, "*", "∗") + "\n")
		}
	}
	return b.String()
}

// showChartHelp opens the help in its own window as a web page (Edge WebView2), or as plain text
// when WebView2 is missing. Escape closes it; links open in the default browser.
func showChartHelp(owner walk.Form) {
	if _, err := webviewloader.GetInstalledVersion(); err != nil {
		log.Printf("WebView2 unavailable, chart help shows as text: %v", err)
		detailsDialog(owner, "Chart editor help", news.MarkdownToText(chartHelpMarkdown()))
		return
	}
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle("Chart editor help")
	dlg.SetLayout(vbox(4, 4))
	host := must(walk.NewComposite(dlg))
	name(host, "Chart editor help")
	dlg.Layout().(*walk.BoxLayout).SetStretchFactor(host, 1)
	buttons := row(dlg)
	hspacer(buttons)
	button(buttons, "Open in &browser", openChartHelpInBrowser)
	closeBtn := button(buttons, "&Close", func() { dlg.Cancel() })
	dlg.SetCancelButton(closeBtn)
	dlg.SetMinMaxSize(walk.Size{Width: 800, Height: 600}, walk.Size{})

	var web *edge.Chromium
	focused := false
	dlg.Starting().Attach(func() {
		web = edge.NewChromium()
		web.DataPath = filepath.Join(config.Dir, "WebView2")
		web.MessageCallback = func(msg string) {
			if u := strings.TrimPrefix(msg, "open:"); u != msg && (strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) {
				dlg.Synchronize(func() { openURL(u) })
			}
		}
		// WebView2 takes Escape and Alt+F4 as accelerator keys even while the page has focus.
		web.AcceleratorKeyCallback = func(vk uint) bool {
			if vk == win.VK_ESCAPE || vk == win.VK_F4 && win.GetKeyState(win.VK_MENU) < 0 {
				dlg.Synchronize(func() { dlg.Cancel() })
				return true
			}
			return false
		}
		web.NavigationCompletedCallback = func(*edge.ICoreWebView2, *edge.ICoreWebView2NavigationCompletedEventArgs) {
			dlg.Synchronize(func() {
				if !focused {
					focused = true
					log.Printf("Chart help: page loaded")
					web.Focus()
				}
			})
		}
		if !web.Embed(uintptr(host.Handle())) {
			log.Printf("Chart help: WebView2 could not start")
			closeBtn.SetFocus()
			return
		}
		web.Resize()
		host.SizeChanged().Attach(web.Resize)
		web.NavigateToString(chartHelpHTML(true))
	})
	dlg.Run()
}

// openChartHelpInBrowser writes the help to the temp folder and opens it in the default browser.
func openChartHelpInBrowser() {
	path := filepath.Join(os.TempDir(), "yarg-access-chart-editor-help.html")
	if err := os.WriteFile(path, []byte(chartHelpHTML(false)), 0o644); err != nil {
		log.Printf("Chart help: %v", err)
		return
	}
	openURL("file:///" + filepath.ToSlash(path))
}

// chartHelp is the Chart editor help, in Markdown: how to start a song, add audio and stems, save, and
// get it into YARG. The editor's own F1 lists its keys.
const chartHelp = `# Chart editor help

The Chart editor tab has two sub-tabs, Existing charts and Projects. Tab to the sub-tab strip and use Left and Right Arrow to switch. Existing charts lists the charts you downloaded through Chorus or copied into your song folders, and Rock Band songs in them (CON files and extracted songs.dta folders). YARG's official setlists and other DLC can't be opened. Projects lists the songs you are charting.

## Starting a new song

1. On the Projects sub-tab, press New project.
2. Song audio file: press Browse and pick the full song (ogg, opus, mp3 or wav; YARG can't play flac, so convert a flac first). It is packed into the project as song.ogg, song.mp3 and so on.
3. Stems are optional. Add stems picks one or more files; it says how many were added. They keep their file names, so they must be named as in Naming stems below.
4. Type the name, artist, album, genre, year and charter.
5. The starting tempo and time signature can be left as they are when you don't know them; Backslash in the editor taps the tempo: just tap it on each beat, with the song playing or stopped. Nothing is said; from the fourth tap the tempo follows your taps (a pause of 2 seconds starts again, Control Shift J says the tempo, Undo takes it back).
6. Press Create. The project is one file, Artist - Song.sng, in the Chart Projects folder next to the launcher, and the editor opens.

## Charting a song you already have

On Existing charts, Enter opens a song read only: you can move and listen, not change it or use play mode. Control Enter, or the Edit as project button, copies it into a new project .sng with its audio, stems and album art, and opens that.

Projects are saved as MIDI. A song made as a .chart file is converted and plays the same, with two exceptions. MIDI has one set of star power, solos, drum fills and rolls for all difficulties, and one cymbal or tom marker, so when the difficulties differ, the hardest one is used for all. Six fret parts are left out, because YARG can't play them.

A Rock Band song opens with its audio split into stems (drums, bass, guitar, keys, vocals, and the rest as song), and Edit as project saves them, with the crowd, as WAV stems with a song.ini made from its songs.dta. Most bought Rock Band songs have encrypted audio; those open with no audio, and the editor says so when it opens.

## Importing a score

On Projects, Import score (Alt S) takes a MIDI file (.mid, .midi, .kar) or a MusicXML file (.musicxml, .xml, .mxl) and makes a whole project from it, with nothing to chart by hand. Piano and other keyboard parts become pro keys and keys. The voice with the most lyrics becomes vocals; with more voices, the first three become harmonies 1 to 3. Lyrics, tempo, time signatures and rehearsal marks (as sections) come with them. Expert is made from the score and Hard, Medium and Easy from Expert.

The audio is made from the score too: keys.wav plays the keyboards on piano, vocals.wav the voices on a choir sound, and song.wav every other instrument, guitars and basses on guitar and bass sounds. When the score does not say which instrument a part is, its name decides: a part called Electric Bass or Guitar gets that sound.

The first import asks which sounds to use. Download gets the instrument sounds once, 215 megabytes. Use built-in sounds needs no download and sounds plainer: a piano, a soft choir, nylon, steel, electric, muted, overdriven and distorted guitars, acoustic, finger, pick, fretless, slap and synth basses, a plain tone for the rest and a small drum kit. Check Don't ask again to keep the answer; Sounds for imported scores on the Settings tab changes it later.

Repeats in a MusicXML score are not played out, so write them out first if the piece repeats. The editor opens on the new project and says which parts became which.

## Adding a count-in

Some songs start right away, with no clicks to count you in. In the editor, Control K, or the count-in box in Song details (Alt Enter), puts one or two bars of clicks before the song, at its opening tempo and time signature, the first beat of each bar higher. The whole chart moves later by those bars, loop markers and selection too, and every stem gets the same silence in front, so nothing falls out of time. Control Z takes it back.

When the song has a count-in, Control K can also remove it, or type 0 in the Song details box; that only works when no notes are in the count-in. Your audio files are never changed: the project keeps them as they were and notes the count-in beside them. Only the copy saved for YARG has the clicks and silence put in.

## Naming stems

YARG finds each stem by its file name. A stem with any other name is never played, and YARG doesn't warn you; so the launcher refuses a stem it doesn't recognise and says which one. The ending can be .ogg, .opus, .mp3 or .wav. The names, and the part each one is:

- **song**: the full song, or everything that has no stem of its own (the backing track).
- **guitar**: lead guitar.
- **rhythm**: rhythm guitar.
- **bass**: bass.
- **keys**: keys, used for both keys and pro keys.
- **vocals**: the vocals. **vocals_1** and **vocals_2**: the vocals split in two, used instead of vocals.
- **drums**: the whole kit. Or the kit split: drums_1 the kick, drums_2 the snare, drums_3 the toms, drums_4 the cymbals.
- **crowd**: crowd noise.
- **preview**: a short clip the song list plays; optional.

Album art is album.png or album.jpg. Names don't care about capital letters: Guitar.ogg works.

When a part has no stem, its sound stays in song, and missing notes in YARG or in play mode don't mute anything for it.

## Adding stems later

On the Projects sub-tab, select the song and press Add stems. Pick the stems (named as above) or album art (album.png or album.jpg); they are packed into the song's .sng, and a file with the same name is replaced.

## Saving

Control S in the editor saves the song's .sng: the chart, the song details and the audio and stems, all in one file that YARG plays and that can be shared or uploaded as it is. Where you were in the editor is kept by the launcher, not in the .sng. Closing with changes asks whether to save. Alt Enter changes the song details.

When the box Copy projects to YARG's Chorus song folder is checked (it is at first), saving also copies the .sng into the Chorus song folder (the folder for songs downloaded from Chorus, on the Settings tab) and adds that folder to YARG's song folders. Saving again replaces the copy, so YARG never has the song twice; renaming a project replaces its old copy too. Rescan the songs in YARG to see the song.

If a chart that is not this project is already in the Chorus folder under the same file name, saving asks whether to replace it. Yes copies the project over it, and later saves replace it without asking. No copies nothing; Rename the project to a different name to keep both charts.

## In the editor

The full list of keys follows this guide. F1 in the editor lists the keys for the part you are on. F12 turns on key help: each key says what it does without doing it; F12 again turns it off. Tab moves to the Last message box, which holds the last thing said.

### Editor settings

F3 opens the editor settings, in two tabs; Control Tab switches between them. Editor: the metronome (M also turns it on and off), note sounds while playing, speaking stage events while playing, the timing calibration, and which controllers are connected (open F3 again after plugging one in). Play Styles: how play mode plays the part, below under Controllers. With Listen and Repeat, Space plays it the same way: the pattern, the swells and a click on each of your notes. Each setting has a description that the screen reader reads after its value. Enter or Escape saves and closes. The Editor settings button on the Chart editor tab opens the same settings outside a chart. They are kept for every chart.

### Parts, playing and play mode

T and Shift T change the part, Alt D and Alt Shift D the difficulty. The difficulty you pick stays when T changes part, so Easy guitar goes to Easy bass (vocals have only one). Space plays and stops; Left and Right Bracket make playback slower and faster. P is play mode: play the part along with the song. Alt Page Up and Down change a tempo change by 0.1, with Shift by 1.

### Note input

The number row picks the duration: 1 whole, 2 half, 3 thirty-second, 4 quarter, 5 quarter triplet, 6 sixteenth, 7 sixteenth triplet, 8 eighth, 9 eighth triplet, 0 thirty-second triplet, Minus sixty-fourth, Equals half triplet; Period makes it dotted. The duration is how far Control Left and Right move, and how long new pro keys and vocal notes are.

N turns note input on and off (Escape ends it too). In note input a note key enters its note at the cursor and moves on by the duration; Shift with a note key adds it to the chord just entered. R repeats that chord and moves on, so a strum rhythm is R R R R. H holds the chord just entered one step longer. Backspace takes the chord back. Control Right moves on without a note, like a rest. With note input off, the note keys only play their note, so you can try things out.

### The note keys

- Guitar, bass and five-lane keys: A green, S red, D yellow, F blue, G orange, O open.
- Drums: A kick, S red, D yellow, F blue, G green (orange on five-lane drums), J five-lane green, Z the Expert+ double kick.
- Pro keys and vocals: the letters C, D, E, F, G, A and B, in the octave nearest the last note; right after entering one, Alt Up and Down change it a semitone and Alt Shift Up and Down an octave. Pro keys run from C3 to C5.

Without note input, on pro keys and vocals Alt Up and Down move the pitch cursor and I inserts that pitch at the cursor; Shift I inserts it and moves on by the duration. On guitar, bass and drums the note keys in note input enter notes.

### Sustains

On guitar, bass and five-lane keys notes go in without a sustain; H in note input holds them, and Control Right Bracket makes the note at the cursor one duration longer, Control Left Bracket shorter, Control Shift Left Bracket takes the sustain off. The brackets work the same on pro keys and vocals.

### Positions and lengths

Positions and lengths are read in beats: beat 2, or beat 2 50% halfway to beat 3 (beat 2 25% is a sixteenth after it, beat 2 33% an eighth triplet). A sustain of a beat and a half is 1 beat 50%, and under a beat just the percent, like 25%.

### Notes under a held note

Give the first note a long sustain, then add other notes inside it; the held note keeps ringing and YARG plays it as an extended sustain (hold one fret and strum the others). Inside a sustain the editor says what is still held, for example red, green held, or on an empty grid step beat 2 50%, green held. On pro keys, insert the held chord with a long length, then the moving notes with a short one.

### Drums

On pro drums Alt C makes a pad a cymbal or a tom, V cycles normal, ghost and accent, Alt F is a drum fill, Alt R a roll and Alt Shift R a special roll. In play mode the number keys are the pads in highway order: 1 kick, 2 red, 3 yellow, 4 blue, 5 green, Shift 1 the double kick; on five-lane drums 5 is orange and 6 green. Play mode says the keys when it starts.

### Difficulties

Which difficulties to chart: any you like. You can chart only Easy, only Hard, or all four by hand, and YARG offers just the difficulties that have notes. Alt D and Alt Shift D move between them.

Control Shift R saves work when you chart Expert first: it makes Hard, Medium and Easy from Expert, for this part or every part. Expert itself is never changed. Make the difficulties that have no notes yet keeps any you charted by hand; Replace writes all three again. Each easier one has fewer notes (on Hard, notes closer than a third of a beat are thinned; Medium half a beat; Easy a beat), smaller chords (two notes on Hard and Medium, one on Easy), and fewer frets (Medium green to blue, Easy green to yellow). When it is done it says how many chords each one got, for example Guitar, from 1457 Expert chords: Hard 860, Medium 652, Easy 380. It is a first draft: press Alt D to go to each difficulty and listen. Undo takes it all back.

### Stage events

Control Shift A opens the stage events menu. Its first item, Fill in from the notes, makes animations, camera cuts and lighting for the whole song from the Expert notes: drum hits, guitar and bass hand positions, each player resting, playing or soloing, a camera cut every few measures on whoever is playing (directed cuts on solos), and lighting by section name (intro, verse, chorus, bridge, solo, outro). Choose Only where there are none yet to keep ones a chart already has.

The other items add one event at the cursor: Camera cut (who is shown and how: far, close, from behind, hand or face close-up), Camera special shot (solo shots, into the camera, stage dive, big rock ending and more), Lighting (verse, chorus, strobe, blackout, frenzy, sweep and the rest, plus next, previous and first step), Effect (bloom, black and white, sepia, mirror, trails and the rest, fog on and off), Spotlight and Singalong (on one player for one measure), and Band member (who, then rests, plays, plays a solo, plays hard, plays softly). These are YARG's own names; YARG ignores any event it doesn't know, so the list has only those. Undo takes an added event back. They are only seen in the game, and YARG plays a chart without them.

Control Shift L lists the camera cuts, lighting changes and what each player does (resting, playing, soloing, singalong), with the measure and beat of each. Enter moves the cursor there. While the song plays, these are spoken as they pass; F3, Speak stage events while playing, turns that off or on again, for every song. The drum and hand animations are counted at the end, not listed one by one.

Shift Apostrophe and Shift Semicolon move to the next and previous stage event and say what happens there. Delete right after deletes it; with several at one place it asks which, or all of them.

### Sections

Apostrophe and Semicolon move between sections, and Delete right after one removes it. Where there is no note, Delete also takes the section or stage event at the cursor.

Control N adds a section at the cursor: pick Intro, Verse, Pre-chorus, Chorus, Bridge, Solo, Breakdown, Outro and others from the list (verses, choruses and the like are numbered for you, so the second verse is Verse 2), or Type a name. On a section, the list also has Remove section.

### Trills, star power and solos

Pro keys: Alt R puts a trill over the selected notes or the chord, Alt Shift R a glissando; again removes it; Control Alt R says the range shift. Five-fret parts (guitar, bass, five-lane keys): Alt R is a trill, Alt Shift R a tremolo, and Alt H cycles natural, forced hopo, forced strum and tap. On every part Alt S is star power and Alt O a solo. Range shifts are placed from the notes for you.

### Lyrics

Press T until the part is Vocals (or Harmony 1 to 3). Enter notes with the letters in note input, or I at the pitch cursor (Alt Up and Down move it), then Enter types that note's lyric; end a syllable with a hyphen when the word goes on. Or Control L, lyric tap: paste the words, the song plays, and Space places each syllable, held as long as you hold it. Alt B makes a line (phrase) over the notes, Control B makes every line from the gaps.

Notes need no words: I adds a note with no lyric, and the lyrics can come later. Shift Enter pastes lyrics: paste a whole song's words, and they go on the sung notes from the cursor on, one word per note. Split a word over two notes with a hyphen, like hel-lo. It says how many went on, and how many words are left over when there are more words than notes.

### Volume and tracks

Control Up and Down make the song louder or quieter, and Control Shift Up and Down the cues (note sounds and the metronome), from 0 to 100 percent.

The song's audio is always laid out as tracks: Up and Down move between them, Mix (the whole song) at the top and each stem below (guitar, drums 1 and so on; song.ogg, the backing track with everything else, is Backing); a song whose audio is one file has the Mix track only. Each says its volume and whether it is muted or soloed. Control Up and Down change the volume of the track you are on, F5 mutes or unmutes it and F6 solos it (only soloed stems play; solo more than one to hear them together; F6 on Mix unsolos them all). Every change is heard at once, while the song plays.

Tracks and parts go together: moving to a stem's track edits its part, and says it (the guitar stem is guitar, keys is keys and pro keys, vocals is vocals and the harmonies, every drums stem is drums), and T moves to the part's stem, or to Mix when the part has none. In play mode a miss mutes the part's stems until your next hit, as in YARG. Shift Up and Down pick the notes in a chord.

Control Shift Delete deletes the stem you are on; undo brings it back. Its file stays in the project, but the editor doesn't play it and the copy for YARG leaves it out. Adding the same file again with Add stems brings it back.

### Importing into an open chart

Control O imports a MIDI or MusicXML score into the open chart: its tempo map, sections, pro keys, keys and vocals come in and the other parts stay. When the song has audio it asks whether to keep that audio, to line the chart up with it (Alt Comma and Alt Period), or to use the score's sounds instead. Undo takes the import back.

### Moving while the song plays

While the song plays, moving the cursor (Home, End, Page Up and Down, the arrows, sections) carries the playback with it: Home plays from the start.

## Controllers

Xbox style guitars, drum kits and gamepads (XInput), DualSense and DualShock 4 pads, and MIDI keyboards and drum kits all work in the editor. F3 says which are connected.

### Play Styles

The Play Styles tab of F3 sets how play mode plays, for every song, with the same settings as YargAccess in the game. The editor does not read your game settings. It starts at Play What You Hear, Look-ahead 300, Drums Look-ahead 200, Call Length 2 bars and Cue Repeated Notes on. Space uses the Play Style too when it is Listen and Repeat.

- **Play Style**: Listen and Repeat (exactly as in the game: you hear a pattern, with the listen and your-turn swells, then play it back in the same rhythm; the notes in the listen bars are not played) or Play What You Hear (each note's sound plays a look-ahead before it and you play along).
- **Call Length**: how long each Listen and Repeat pattern is, 1, 2 or 4 bars.
- **Cue Repeated Notes**: on, every note plays its sound; off, a run of the same fret or chord plays only the first one and holds its sound through the run (drums always play every note).
- **Look-ahead** (guitar, bass and keys, 300 milliseconds recommended) and **Drums Look-ahead** (200 recommended): how early each sound plays, 150 to 300 milliseconds, as in the game.
- **Timing window**: how far from the note a hit still counts (70 milliseconds either side by default; larger is easier).

Play mode has no score: play along, each hit and miss plays its sound, and Escape stops where you are.

### Calibrating your timing

If your hits keep landing as misses, calibrate your timing in the editor settings: F3 in a chart, or the Editor settings button on the Chart editor tab. On the Editor tab, press Calibrate timing (Alt C), then Enter, then Space on each of 24 clicks. Play mode takes the delay it measures off every press. The number in the box before the button can also be typed, from -200 to 500.

### Playing with a controller

Play mode (P) takes every controller. A guitar or gamepad plays guitar and bass: hold frets (A green, B red, Y yellow, X blue, left bumper orange; on a PlayStation pad cross, circle, triangle, square and L1) and strum with the D-pad. A drum kit or gamepad plays drums (left bumper kick, B red, Y yellow, X blue, A green). A MIDI drum kit plays drums by the General MIDI drum notes; a MIDI keyboard plays pro keys: each key plays its own note, C3 to C5 as in the game. Keys outside that range make no sound.

Controllers never add notes. Outside play mode a fret, pad or key only plays its sound.

A MIDI device can only be open in one program at a time, so close YARG or other music software first if the launcher doesn't find it. Controllers are only listened to while the editor window is in front.

## Chorus Encore

The two buttons at the top open the Chorus Encore application guide and their Discord, for sending a finished chart.

Before you submit a song to Chorus Encore, read the application guide: the Chorus Encore application guide button at the top of this tab opens it. Chorus has its own rules for what it lists and how to apply.

Chorus Encore is run by its own team, not by YargAccess, so problems with submitting to Chorus can't be fixed here. Join their server with the Chorus Encore Discord button at the top of this tab and ask them there.
`
