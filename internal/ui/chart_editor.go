package ui

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"github.com/sinshu/go-meltysynth/meltysynth"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/bass"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/edit"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/input"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/library"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/score"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/speech"
)

// The chart editor window: one control that takes every key (the editor), and the last message in a
// read-only box so it can be read again and shows on braille.

// openChart is a chart loaded for the editor.
type openChart struct {
	dir     string // the project's .sng; "" for a read-only chart
	title   string
	loaded  *library.Loaded
	pcm     *bass.PCM
	stems   []*bass.PCM // each audio file decoded on its own when there are stems (pcm is then nil)
	frames  int         // the song's length in frames
	names   []string
	delay   float64
	voice   *sound.Voice
	gameDir string
	intro   string // said when the editor opens
}

// loadChart reads a chart, decodes its audio and builds the sounds (on a worker goroutine).
func loadChart(e library.Entry, gameDir string, stage func(string)) (*openChart, error) {
	l, err := library.Open(e)
	if err != nil {
		return nil, err
	}
	c := &openChart{title: e.Name, loaded: l, delay: library.Delay(l.Song.Ini), gameDir: gameDir}
	if c.title == "" {
		c.title = l.Song.Ini.Get("name")
	}
	if l.Mogg != nil {
		c.intro = l.Mogg.NoAudio()
		if l.Mogg.Ogg != nil {
			stage("Decoding the song's audio")
			pcms, names, err := decodeMogg(gameDir, l.Mogg, true)
			if err != nil {
				c.intro = "This song's audio could not be read, so it opens without audio."
			}
			for _, p := range pcms {
				c.frames = max(c.frames, p.Frames())
			}
			c.stems, c.names = pcms, names
			l.Mogg.Ogg = nil
		}
	}
	if len(l.Audio) > 0 {
		stage("Decoding the song's audio")
		if len(l.Audio) == 1 {
			if pcm, err := bass.DecodeSong(gameDir, l.Audio); err == nil {
				c.pcm, c.frames = pcm, pcm.Frames()
			}
		} else {
			// Each stem on its own, so the track list can turn each one up, down, mute or solo it.
			for i, f := range l.Audio {
				stage(fmt.Sprintf("Decoding stem %d of %d", i+1, len(l.Audio)))
				pcm, err := bass.DecodeSong(gameDir, [][]byte{f})
				if err != nil {
					pcm = nil
				} else {
					c.frames = max(c.frames, pcm.Frames())
				}
				c.stems = append(c.stems, pcm)
			}
		}
		c.names = l.AudioNames
		l.Audio = nil
	}
	stage("Making the note sounds")
	c.voice = sound.NewVoice()
	return c, nil
}

// decodeMogg splits a Rock Band song's mogg into its stems (the crowd left out when skipCrowd), with a
// stem file name for each.
func decodeMogg(gameDir string, m *library.Mogg, skipCrowd bool) ([]*bass.PCM, []string, error) {
	var mixes []bass.StemMix
	var names []string
	for _, st := range m.Stems {
		if skipCrowd && library.SkipStems[st.Name] {
			continue
		}
		mixes = append(mixes, bass.StemMix{Channels: st.Channels, Left: st.Left, Right: st.Right})
		names = append(names, st.Name+".wav")
	}
	if len(mixes) == 0 {
		return nil, nil, nil
	}
	pcms, err := bass.DecodeMogg(gameDir, m.Ogg, mixes)
	if err != nil {
		return nil, nil, err
	}
	return pcms, names, nil
}

// editorView is the focusable surface that gets every key.
type editorView struct {
	walk.WidgetBase
	onKey   func(key, mods int) bool
	onKeyUp func(key int)
}

const editorViewClass = "YargAccessChartEditor"

var registerEditorView sync.Once

func newEditorView(parent walk.Container) *editorView {
	registerEditorView.Do(func() { walk.MustRegisterWindowClass(editorViewClass) })
	v := &editorView{}
	if err := walk.InitWidget(v, parent, editorViewClass, win.WS_TABSTOP|win.WS_VISIBLE, win.WS_EX_CLIENTEDGE); err != nil {
		panic(err)
	}
	name(v, "Chart editor")
	return v
}

func (v *editorView) CreateLayoutItem(ctx *walk.LayoutContext) walk.LayoutItem {
	return walk.NewGreedyLayoutItem()
}

func keyMods() int {
	m := 0
	if win.GetKeyState(win.VK_CONTROL) < 0 {
		m |= edit.Ctrl
	}
	if win.GetKeyState(win.VK_SHIFT) < 0 {
		m |= edit.Shift
	}
	if win.GetKeyState(win.VK_MENU) < 0 {
		m |= edit.Alt
	}
	return m
}

func (v *editorView) WndProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case win.WM_GETDLGCODE:
		if wParam == win.VK_TAB {
			return 0 // Tab moves to the last message box
		}
		return win.DLGC_WANTALLKEYS
	case win.WM_KEYDOWN, win.WM_SYSKEYDOWN:
		key, mods := int(wParam), keyMods()
		switch {
		case key == win.VK_SHIFT || key == win.VK_CONTROL || key == win.VK_MENU || key == win.VK_LWIN || key == win.VK_RWIN:
			return 0
		case key == win.VK_F4 && mods == edit.Alt:
			// Alt+F4 closes the window.
		case v.onKey != nil && v.onKey(key, mods):
			return 0
		}
	case win.WM_SYSCHAR, win.WM_CHAR:
		return 0 // no beep for keys the editor used
	case win.WM_LBUTTONDOWN:
		v.SetFocus()
	}
	return v.WidgetBase.WndProc(hwnd, msg, wParam, lParam)
}

// editorHost is the editor's Host: speech, the message box, sound, and dialogs.
type editorHost struct {
	w        *MainWindow
	dlg      *walk.Dialog
	last     *walk.TextEdit
	chart    *openChart
	ed       *edit.Editor
	playing  bool
	from, to float64
	loop     bool
	stopTick chan struct{}
	inputs   *input.Listener
	modal    int // dialogs open: controllers are ignored meanwhile
	closed   bool
	levels   *sound.Levels
	stems    []*bass.PCM // the editor's stems as they play now (count-ins in front)
	audioID  int         // the editor's AudioID that stems were made from
}

func (h *editorHost) Say(text string) {
	speech.Speak(text, true)
	h.last.SetText(text)
}

func (h *editorHost) startStream(src bass.Source, at, speed float64) {
	bass.StopCurrent() // the Chorus tab's preview
	if _, err := bass.PlayStream(h.chart.gameDir, src, at, speed, 1); err != nil {
		h.Say(err.Error())
	}
}

func longest(plays []*cuesynth.Play) float64 {
	end := 0.0
	for _, p := range plays {
		d := float64(len(p.Sound.Samples)) / cuesynth.RATE
		if p.HasStop {
			d = p.Stop - p.Start + p.FadeOut
		}
		end = math.Max(end, p.Start+d)
	}
	return end
}

func (h *editorHost) Audition(at float64, plays []*cuesynth.Play, slice float64) {
	h.Stop()
	to := math.Max(at+slice, longest(plays))
	mix := h.mix(slice > 0, plays, nil, to+0.05)
	h.startStream(mix.Source(at, to), at, 1)
}

func (h *editorHost) Play(r edit.PlayRequest) {
	h.Stop()
	mix := h.mix(r.Song, r.Plays, r.Beats, r.To+0.05)
	src := mix.Source(r.From, r.To)
	if r.Loop {
		inner := src
		src = func(out []float32) int {
			n := inner(out)
			for n < len(out)/2 {
				inner = mix.Source(r.From, r.To)
				m := inner(out[n*2:])
				if m == 0 {
					break
				}
				n += m
			}
			return n
		}
	}
	h.from, h.to, h.loop, h.playing = r.From, r.To, r.Loop, true
	h.startStream(src, r.From, r.Speed)
	h.watch()
}

// watch notices when playback reaches its end.
func (h *editorHost) watch() {
	if h.stopTick != nil {
		close(h.stopTick)
	}
	stop := make(chan struct{})
	h.stopTick = stop
	go func() {
		t := time.NewTicker(40 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				h.dlg.Synchronize(func() {
					if h.playing {
						h.ed.Tick()
					}
					if h.playing && !bass.CurrentStream().Playing() {
						h.playing = false
						h.ed.PlaybackEnded()
					}
				})
			}
		}
	}()
}

func (h *editorHost) Stop() {
	bass.StopStream()
	h.playing = false
	if h.stopTick != nil {
		close(h.stopTick)
		h.stopTick = nil
	}
}

func (h *editorHost) Playing() bool { return h.playing }

func (h *editorHost) Position() float64 {
	p := bass.CurrentStream().Position()
	if h.loop && h.to > h.from {
		p = h.from + math.Mod(p-h.from, h.to-h.from)
	}
	return p
}

func (h *editorHost) Ask(title, prompt, value string, done func(string)) {
	h.modal++
	defer func() { h.modal-- }()
	if text, ok := askTextValue(h.dlg, title, prompt, value); ok {
		done(text)
	}
}

func (h *editorHost) AskLong(title, prompt string, done func(string)) {
	h.modal++
	defer func() { h.modal-- }()
	if text, ok := longTextDialog(h.dlg, title, prompt); ok {
		done(text)
	}
}

func (h *editorHost) ShowText(title, text string) {
	h.modal++
	defer func() { h.modal-- }()
	detailsDialog(h.dlg, title, text)
}

func (h *editorHost) EditFields(title string, fields []edit.Field) bool {
	h.modal++
	defer func() { h.modal-- }()
	return fieldsDialog(h.dlg, title, fields)
}

func (h *editorHost) EditSettings(title string, settings []edit.Setting) bool {
	h.modal++
	defer func() { h.modal-- }()
	return settingsDialog(h.dlg, title, settings, h.w.cfg.ResolvedGameDir())
}

func (h *editorHost) AskSave() int {
	h.modal++
	defer func() { h.modal-- }()
	switch r := ask(h.dlg, "Save the changes to "+h.chart.title+"?", "Chart editor"); {
	case r == nil:
		return edit.SaveCancel
	case *r:
		return edit.SaveYes
	}
	return edit.SaveNo
}

func (h *editorHost) Saved(dir string) {
	if msg := h.w.addProjectsToYarg(h.dlg, dir, h.decodeStem); msg != "" {
		h.w.logLine(msg)
		speech.Speak(msg, false)
	}
}

// decodeStem gives the copy for YARG a stem's samples: the editor's when it has them, else decoded
// from the file's bytes.
func (h *editorHost) decodeStem(name string, data []byte) ([]int16, error) {
	for _, t := range h.ed.AudioTracks() {
		if strings.EqualFold(t.Name, name) && t.Samples != nil {
			return t.Samples, nil
		}
	}
	pcm, err := bass.DecodeSong(h.chart.gameDir, [][]byte{data})
	if err != nil {
		return nil, err
	}
	return pcm.Samples, nil
}

func (h *editorHost) Choose(title, prompt string, items []string) int {
	h.modal++
	defer func() { h.modal-- }()
	return chooseDialog(h.dlg, title, prompt, items)
}

// Controllers looks for controllers again and names them.
func (h *editorHost) Controllers() []string {
	if h.inputs == nil {
		return nil
	}
	return h.inputs.Devices()
}

// MixChanged gives a playing mix the editor's volumes at once.
func (h *editorHost) MixChanged() {
	h.buildAudio()
	m := h.ed.Mixing()
	var gains []float64
	for _, t := range h.ed.AudioTracks() {
		gains = append(gains, m.Stems[t.Name])
	}
	h.levels.Set(m.Cue, 0.8*m.Song, gains)
	h.levels.SetMetronome(m.Metronome)
}

// buildAudio makes the stems the mix plays from the editor's, after a count-in, a deleted stem or a
// score's sounds changed them.
func (h *editorHost) buildAudio() {
	if h.levels != nil && h.audioID == h.ed.AudioID() {
		return
	}
	tracks := h.ed.AudioTracks()
	h.stems = make([]*bass.PCM, len(tracks))
	for i, t := range tracks {
		if t.Samples != nil {
			h.stems[i] = &bass.PCM{Samples: project.PadSamples(t.Samples, h.ed.TrackPads(i), bass.Rate)}
		}
	}
	h.levels = sound.NewLevels(len(tracks))
	h.audioID = h.ed.AudioID()
}

// mix is the song and cues at the editor's volumes.
func (h *editorHost) mix(song bool, plays, beats []*cuesynth.Play, end float64) *sound.Mix {
	h.MixChanged()
	m := &sound.Mix{Stems: h.stems, Levels: h.levels, Delay: h.ed.Delay(), Song: song,
		Track: cuesynth.NewCueTrack(plays, end)}
	if len(beats) > 0 {
		m.Metro = cuesynth.NewCueTrack(beats, end)
	}
	return m
}

// Hit plays sounds at once over the playback (record mode).
func (h *editorHost) Hit(plays []*cuesynth.Play) {
	if len(plays) == 0 {
		return
	}
	t := cuesynth.NewCueTrack(plays, longest(plays)+0.05)
	bass.PlayNow(h.chart.gameDir, t.Render(0, t.Frames), h.ed.Mixing().Cue)
}

// importScore is Control O in the editor: pick a score, ask whether its sounds replace the song's
// audio (when there is audio), then read and chart it (and render its sounds) on a worker.
func (h *editorHost) importScore(hasAudio bool, done func(edit.ScoreImport)) {
	h.modal++
	fd := &walk.FileDialog{Title: "Choose a score to import into this chart: MIDI or MusicXML",
		Filter: "Scores (*.mid;*.midi;*.kar;*.musicxml;*.xml;*.mxl)|*.mid;*.midi;*.kar;*.musicxml;*.xml;*.mxl"}
	ok, _ := fd.ShowOpen(h.dlg)
	sounds := true
	if ok && hasAudio {
		r := chooseDialog(h.dlg, "Import score", "This song has audio. Bring in the score's sounds too, or only the chart?",
			[]string{"Chart only: keep the song's audio, to line the chart up with it", "Chart and sounds: the score's sounds replace the song's audio"})
		ok, sounds = r >= 0, r == 1
	}
	h.modal--
	if !ok {
		h.Say("Cancelled")
		return
	}
	in, gameDir := fd.FilePath, h.chart.gameDir
	h.Say("Importing " + filepath.Base(in))
	go func() {
		imp, err := readScore(in, sounds, gameDir)
		h.dlg.Synchronize(func() {
			if h.closed {
				return
			}
			if err != nil {
				h.Say("Could not import the score: " + err.Error())
				return
			}
			done(imp)
		})
	}()
}

// readScore charts a score for the open chart and, when sounds is set, renders its stems with the
// downloaded instrument sounds when they are there (unless the built-in ones are picked in
// Settings), else the built-in ones.
func readScore(file string, sounds bool, gameDir string) (edit.ScoreImport, error) {
	quiet := func(string) {}
	sc, pl, s, err := score.ChartFile(file, quiet)
	if err != nil {
		return edit.ScoreImport{}, err
	}
	imp := edit.ScoreImport{Song: s, Summary: score.Summary(sc, pl)}
	if !sounds {
		return imp, nil
	}
	var sf *meltysynth.SoundFont
	if project.ReadPrefs().ScoreSounds != "builtin" && score.HaveSoundFont() {
		if sf, err = score.LoadSoundFont(nil, nil); err != nil {
			sf = nil
		}
	}
	files, _, err := score.Stems(sc, pl, s, sf, quiet)
	if err != nil {
		return edit.ScoreImport{}, err
	}
	imp.Tracks = []edit.Track{}
	for _, f := range files {
		pcm, err := bass.DecodeSong(gameDir, [][]byte{f.Data})
		if err != nil {
			return edit.ScoreImport{}, err
		}
		imp.Tracks = append(imp.Tracks, edit.Track{Name: f.Name, Samples: pcm.Samples})
	}
	return imp, nil
}

func (h *editorHost) Close() {
	h.Stop()
	h.dlg.Cancel()
}

// askText is a one-line question; ok is false when cancelled.
func askText(owner walk.Form, title, prompt string) (string, bool) {
	return askTextValue(owner, title, prompt, "")
}

// runChartEditor opens the editor window for a loaded chart and returns when it closes.
func runChartEditor(w *MainWindow, c *openChart, readOnly bool) {
	dlg := must(walk.NewDialog(w))
	title := "Chart editor: " + c.title
	if readOnly {
		title += " (read only)"
	}
	dlg.SetTitle(title)
	dlg.SetLayout(vbox(6, 6))
	label(dlg, "Chart:")
	view := newEditorView(dlg)
	label(dlg, "Last message:")
	last := readOnlyText(dlg, "Last message")
	last.SetMinMaxSize(walk.Size{Height: 60}, walk.Size{Height: 60})
	dlg.Layout().(*walk.BoxLayout).SetStretchFactor(view, 1)
	dlg.SetMinMaxSize(walk.Size{Width: 700, Height: 420}, walk.Size{})

	host := &editorHost{w: w, dlg: dlg, last: last, chart: c}
	ed := edit.New(c.loaded.Song, c.title, readOnly, host, c.voice)
	host.ed = ed
	ed.File = c.dir
	var tracks []edit.Track
	if len(c.stems) > 0 {
		for i, p := range c.stems {
			t := edit.Track{Name: c.names[i]}
			if p != nil {
				t.Samples = p.Samples
			}
			tracks = append(tracks, t)
		}
	} else if len(c.names) > 0 {
		t := edit.Track{Name: c.names[0]}
		if c.pcm != nil {
			t.Samples = c.pcm.Samples
		}
		tracks = append(tracks, t)
	}
	ed.SetAudio(tracks, c.loaded.Edits, bass.Rate)
	c.pcm, c.stems = nil, nil // the editor's tracks hold the audio now
	if !readOnly {
		ed.ImportScore = host.importScore
	}
	ed.LoadState()
	view.onKey = ed.Key
	view.onKeyUp = ed.KeyUp
	dlg.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		host.Stop()
		if !ed.CloseRequest() {
			*canceled = true
		}
	})
	dlg.Starting().Attach(func() {
		view.SetFocus()
		ed.Intro = c.intro
		ed.Start()
	})
	host.inputs = input.Start(func(in edit.Input) {
		dlg.Synchronize(func() {
			if host.closed || host.modal > 0 || win.GetForegroundWindow() != dlg.Handle() {
				return
			}
			ed.Input(in)
		})
	})
	dlg.Run()
	host.closed = true
	host.inputs.Close()
}

// chooseDialog is a list to pick from; Enter picks. The index, or -1 when cancelled.
func chooseDialog(owner walk.Form, title, prompt string, items []string) int {
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle(title)
	dlg.SetLayout(vbox(8, 8))
	label(dlg, prompt)
	list := must(walk.NewListBox(dlg))
	list.SetModel(items)
	name(list, prompt)
	list.ItemActivated().Attach(func() { dlg.Accept() })
	buttons := row(dlg)
	hspacer(buttons)
	ok := button(buttons, "OK", func() { dlg.Accept() })
	cancel := button(buttons, "Cancel", func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cancel)
	dlg.SetMinMaxSize(walk.Size{Width: 560, Height: 360}, walk.Size{})
	dlg.Starting().Attach(func() {
		list.SetFocus()
		if len(items) > 0 {
			list.SetCurrentIndex(0)
		}
	})
	if dlg.Run() != walk.DlgCmdOK {
		return -1
	}
	return list.CurrentIndex()
}

// longTextDialog asks for text of many lines; Alt+O is OK, since Enter makes a new line.
func longTextDialog(owner walk.Form, title, prompt string) (string, bool) {
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle(title)
	dlg.SetLayout(vbox(8, 8))
	label(dlg, prompt)
	box := must(walk.NewTextEdit(dlg))
	box.SetMinMaxSize(walk.Size{Height: 220}, walk.Size{})
	name(box, prompt)
	buttons := row(dlg)
	hspacer(buttons)
	button(buttons, "&OK", func() { dlg.Accept() })
	cancel := button(buttons, "Cancel", func() { dlg.Cancel() })
	dlg.SetCancelButton(cancel)
	dlg.SetMinMaxSize(walk.Size{Width: 560, Height: 360}, walk.Size{})
	dlg.Starting().Attach(func() { box.SetFocus() })
	if dlg.Run() != walk.DlgCmdOK {
		return "", false
	}
	return box.Text(), true
}

// settingsDialog shows settings in tabs, as YargAccess's own settings are: a drop-down for each
// choice and a text box for each number. Control Tab and the arrows on the tab strip switch tabs.
// A setting marked Calibrate gets a Calibrate timing button that plays the clicks through gameDir's BASS.
func settingsDialog(owner walk.Form, title string, settings []edit.Setting, gameDir string) bool {
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle(title)
	dlg.SetLayout(vbox(8, 6))
	tw := must(walk.NewTabWidget(dlg))
	pages := map[string]*walk.TabPage{}
	combos := make([]*walk.ComboBox, len(settings))
	boxes := make([]*walk.LineEdit, len(settings))
	for i, s := range settings {
		pg := pages[s.Tab]
		if pg == nil {
			pg = must(walk.NewTabPage())
			pg.SetTitle(s.Tab)
			pg.SetLayout(vbox(8, 4))
			tw.Pages().Add(pg)
			pages[s.Tab] = pg
		}
		var w walk.Widget
		if len(s.Choices) > 0 {
			c := dropDown(pg, s.Label+":", s.Choices)
			c.SetCurrentIndex(s.Index)
			combos[i] = c
			w = c
		} else {
			label(pg, s.Label+":")
			parent := walk.Container(pg)
			if s.Calibrate {
				parent = row(pg)
			}
			b := must(walk.NewLineEdit(parent))
			b.SetText(s.Text)
			b.SetReadOnly(s.ReadOnly)
			name(b, s.Label)
			boxes[i] = b
			w = b
			if s.Calibrate {
				button(parent, "&Calibrate timing", func() {
					if ms, ok := calibrateDialog(dlg, gameDir); ok {
						b.SetText(strconv.Itoa(ms))
						b.SetFocus()
					}
				})
			}
		}
		if s.Tip != "" {
			// The tooltip for the mouse; the description is what the screen reader says after the value.
			w.SetToolTipText(s.Tip)
			w.Accessibility().SetDescription(s.Tip)
		}
	}
	for _, pg := range pages {
		walk.NewVSpacer(pg)
	}
	tabStripFirst(tw)
	tw.CurrentIndexChanged().Attach(func() { focusTabStrip(tw) })
	for _, back := range []bool{false, true} {
		a := walk.NewAction()
		mods := walk.ModControl
		if back {
			mods |= walk.ModShift
		}
		a.SetShortcut(walk.Shortcut{Modifiers: mods, Key: walk.KeyTab})
		a.Triggered().Attach(func() {
			n := tw.Pages().Len()
			if back {
				tw.SetCurrentIndex((tw.CurrentIndex() + n - 1) % n)
			} else {
				tw.SetCurrentIndex((tw.CurrentIndex() + 1) % n)
			}
		})
		dlg.ShortcutActions().Add(a)
	}
	// Enter, Escape, the button and closing the window all save: there is no cancel.
	buttons := row(dlg)
	hspacer(buttons)
	ok := button(buttons, "Save and close", func() { dlg.Accept() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(ok)
	dlg.SetMinMaxSize(walk.Size{Width: 600, Height: 460}, walk.Size{})
	dlg.Starting().Attach(func() { focusTabStrip(tw) })
	// Read the values while closing: once the window is gone its controls read empty.
	dlg.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		for i := range settings {
			switch {
			case combos[i] != nil:
				if n := combos[i].CurrentIndex(); n >= 0 {
					settings[i].Index = n
				}
			case boxes[i] != nil:
				settings[i].Text = boxes[i].Text()
			}
		}
	})
	dlg.Run()
	return true
}
