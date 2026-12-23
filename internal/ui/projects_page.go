package ui

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"github.com/sinshu/go-meltysynth/meltysynth"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/bass"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/edit"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/library"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/score"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/config"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/installer"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/speech"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/yargsettings"
)

const projectsHelp = "Projects are the charts you make, each one .sng file in Chart Projects next to the " +
	"launcher. Enter opens one for editing. New project asks for the song's audio and details. Import score makes " +
	"a project from a MIDI or MusicXML score, with the chart and audio made from it. On Existing " +
	"charts, Edit as project, or Control Enter, copies a chart here to edit; the original is never changed. " +
	"With Copy projects to YARG on, " +
	"saving a project copies it into the Chorus song folder, replacing the copy from its last save, so after a song " +
	"scan in YARG it can be played. If a chart that isn't this project is already there with the same name, saving " +
	"asks whether to replace it; say no and rename the project to keep both."

// projectsPart is the Projects sub-tab.
type projectsPart struct {
	p     *ChartsPage
	list  *ReportList
	infos []project.Info
	addTo *walk.CheckBox
}

func newProjectsPart(p *ChartsPage, parent walk.Container) *projectsPart {
	pp := &projectsPart{p: p}
	label(parent, "Projects:")
	pp.list = NewReportList(parent, []Column{{"Song", 240}, {"Artist", 180}, {"Last edited", 160}, {"Parts charted", 320}}, "Projects")
	pp.list.OnActivated(pp.open)
	parent.Layout().(*walk.BoxLayout).SetStretchFactor(pp.list, 1)
	r := row(parent)
	button(r, "&New project", pp.newProject)
	button(r, "Import &score", pp.importScore)
	button(r, "&Open", pp.open)
	button(r, "Re&name", pp.rename)
	button(r, "D&uplicate", pp.duplicate)
	button(r, "De&lete", pp.delete)
	button(r, "Add s&tems", pp.addStems)
	button(r, "Open projects f&older", func() {
		if err := ensureDir(project.Root); err != nil {
			errorBox(p.w, err.Error(), "Error")
			return
		}
		p.w.OpenFolder(project.Root)
	})
	hspacer(r)
	pp.addTo = must(walk.NewCheckBox(parent))
	pp.addTo.SetText("Copy projects to &YARG's Chorus song folder when saving")
	pp.addTo.SetChecked(p.w.cfg.AddProjectsToYarg)
	pp.addTo.CheckedChanged().Attach(func() {
		p.w.cfg.AddProjectsToYarg = pp.addTo.Checked()
		config.Save(p.w.cfg)
	})
	wrapLabel(parent, projectsHelp)
	return pp
}

func (pp *projectsPart) refresh(focusDir string) {
	pp.infos = project.List()
	pp.list.DeleteAll()
	focus := -1
	for i, in := range pp.infos {
		edited := ""
		if !in.Edited.IsZero() {
			edited = in.Edited.Format("2006-01-02 15:04")
		}
		parts := strings.Join(in.Parts, ", ")
		if parts == "" {
			parts = "nothing charted yet"
		}
		pp.list.Add(in.Name, in.Artist, edited, parts)
		if strings.EqualFold(in.File, focusDir) {
			focus = i
		}
	}
	if focus >= 0 {
		pp.list.FocusRow(focus)
	} else if len(pp.infos) > 0 {
		pp.list.FocusRow(0)
	}
}

func (pp *projectsPart) selected() *project.Info {
	i := pp.list.Selected()
	if i < 0 || i >= len(pp.infos) {
		speech.Speak("Select a project first.", true)
		return nil
	}
	return &pp.infos[i]
}

func (pp *projectsPart) open() {
	if in := pp.selected(); in != nil {
		pp.p.openProject(in.File, in.Name)
	}
}

func (pp *projectsPart) rename() {
	in := pp.selected()
	if in == nil {
		return
	}
	text, ok := askTextValue(pp.p.w, "Rename project", "New song name:", in.Name)
	if !ok || strings.TrimSpace(text) == "" {
		return
	}
	dir, err := project.Rename(in.File, strings.TrimSpace(text))
	if err != nil {
		errorBox(pp.p.w, "The project could not be renamed.\n\n"+err.Error(), "Error")
	}
	pp.refresh(dir)
	pp.p.w.announce("Renamed to "+strings.TrimSpace(text)+".", true)
}

func (pp *projectsPart) duplicate() {
	in := pp.selected()
	if in == nil {
		return
	}
	dir, err := project.Duplicate(in.File)
	if err != nil {
		errorBox(pp.p.w, "The project could not be copied.\n\n"+err.Error(), "Error")
		return
	}
	pp.refresh(dir)
	pp.p.w.announce("Copied to "+filepath.Base(dir)+".", true)
}

func (pp *projectsPart) delete() {
	in := pp.selected()
	if in == nil {
		return
	}
	if !confirm(pp.p.w, fmt.Sprintf("Delete the project %s? Its .sng file, with the chart and audio, goes to the Recycle Bin.", in.Name),
		"Delete project", walk.MsgBoxIconWarning) {
		return
	}
	if err := project.Delete(in.File); err != nil {
		errorBox(pp.p.w, err.Error(), "Error")
		return
	}
	pp.refresh("")
	pp.p.w.announce("Deleted "+in.Name+".", true)
	pp.list.SetFocus()
}

// addStems packs stems or album art into the selected project.
func (pp *projectsPart) addStems() {
	in := pp.selected()
	if in == nil {
		return
	}
	fd := &walk.FileDialog{Title: "Choose stems (guitar.ogg, drums.ogg and so on) or album art",
		Filter: "Audio and art (*.ogg;*.opus;*.mp3;*.wav;*.png;*.jpg)|*.ogg;*.opus;*.mp3;*.wav;*.png;*.jpg"}
	if ok, _ := fd.ShowOpenMultiple(pp.p.w); !ok {
		return
	}
	names, err := project.AddFiles(in.File, fd.FilePaths)
	if err != nil {
		errorBox(pp.p.w, "The files could not be added.\n\n"+err.Error(), "Error")
		return
	}
	pp.refresh(in.File)
	pp.p.w.announce(fmt.Sprintf("Added %s to %s.", strings.Join(names, ", "), in.Name), true)
}

// importScore makes a project from a MIDI or MusicXML score: the chart and audio rendered from it.
func (pp *projectsPart) importScore() {
	fd := &walk.FileDialog{Title: "Choose a score: MIDI or MusicXML",
		Filter: "Scores (*.mid;*.midi;*.kar;*.musicxml;*.xml;*.mxl)|*.mid;*.midi;*.kar;*.musicxml;*.xml;*.mxl"}
	if ok, _ := fd.ShowOpen(pp.p.w); !ok {
		return
	}
	in := fd.FilePath
	download := true
	prefs := project.ReadPrefs()
	switch prefs.ScoreSounds {
	case "builtin":
		download = false
	case "":
		if !score.HaveSoundFont() {
			choice, remember, ok := scoreSoundsDialog(pp.p.w)
			if !ok {
				return
			}
			download = choice == "download"
			if remember {
				prefs.ScoreSounds = choice
				project.WritePrefs(prefs)
				pp.p.w.settings.loadScoreSounds()
			}
		}
	}
	type made struct{ file, summary string }
	pp.p.w.RunTask("Importing "+filepath.Base(in), func(inst *installer.Installer) (any, error) {
		var sf *meltysynth.SoundFont
		if download {
			if !score.HaveSoundFont() {
				inst.R.Stage("Getting the instrument sounds, 215 megabytes, needed once")
			}
			var err error
			sf, err = score.LoadSoundFont(func(done, total int64) { inst.R.Progress(done, total) }, inst.Cancel)
			if err != nil {
				return nil, err
			}
		}
		file, summary, err := score.Import(in, sf, inst.R.Stage)
		if err != nil {
			return nil, err
		}
		return made{file, summary}, nil
	}, func(result any) {
		m, ok := result.(made)
		if !ok {
			return
		}
		pp.p.w.Synchronize(func() {
			pp.refresh(m.file)
			pp.p.openProjectSaying(m.file, strings.TrimSuffix(filepath.Base(m.file), filepath.Ext(m.file)), m.summary)
		})
	})
}

func (pp *projectsPart) newProject() {
	o, ok := newProjectDialog(pp.p.w)
	if !ok {
		return
	}
	dir, err := project.Create(o)
	if err != nil {
		errorBox(pp.p.w, "The project could not be made.\n\n"+err.Error(), "Error")
		return
	}
	pp.refresh(dir)
	pp.p.openProject(dir, o.Name)
}

// openProject opens a project file in the editor.
func (p *ChartsPage) openProject(dir, title string) { p.openProjectSaying(dir, title, "") }

// openProjectSaying opens a project file in the editor, which says intro first.
func (p *ChartsPage) openProjectSaying(dir, title, intro string) {
	gameDir := p.w.cfg.ResolvedGameDir()
	p.w.RunTask("Opening "+title, func(inst *installer.Installer) (any, error) {
		return loadChart(library.Entry{Path: dir, Name: title, Sng: true}, gameDir, inst.R.Stage)
	}, func(result any) {
		c, ok := result.(*openChart)
		if !ok || c == nil {
			return
		}
		c.dir, c.intro = dir, intro
		p.w.Synchronize(func() {
			runChartEditor(p.w, c, false)
			p.projects.refresh(dir)
			p.showSub(1)
			p.projects.list.SetFocus()
		})
	})
}

// editAsProject copies the selected existing chart into Projects and opens the copy.
func (p *ChartsPage) editAsProject() {
	e := p.selected()
	if e == nil {
		speech.Speak("Select a chart first.", true)
		return
	}
	entry := *e
	gameDir := p.w.cfg.ResolvedGameDir()
	type imported struct{ file, note string }
	p.w.RunTask("Copying "+entry.Name+" to Projects", func(inst *installer.Installer) (any, error) {
		decode := func(m *library.Mogg) ([][]int16, []string, error) {
			inst.R.Stage("Splitting the song's audio into stems")
			pcms, names, err := decodeMogg(gameDir, m, false)
			var out [][]int16
			for _, pcm := range pcms {
				out = append(out, pcm.Samples)
			}
			return out, names, err
		}
		file, note, err := project.ImportWith(entry, decode, bass.Rate)
		return imported{file, note}, err
	}, func(result any) {
		r, ok := result.(imported)
		if !ok || r.file == "" {
			return
		}
		p.w.Synchronize(func() {
			p.selectSub(1)
			p.projects.refresh(r.file)
			p.openProjectSaying(r.file, entry.Name, r.note)
		})
	})
}

// addProjectsToYarg copies a saved project into the Chorus song folder, when the setting is on,
// replacing the copy from its last save, and makes sure YARG looks in that folder. It returns what to
// say: nothing when only the copy was replaced. A chart of the same name that isn't this project's copy
// is replaced only if the user says yes; owner is the window that asks.
func (w *MainWindow) addProjectsToYarg(owner walk.Form, file string, decode project.StemDecoder) string {
	if !w.cfg.AddProjectsToYarg {
		return ""
	}
	songs := w.cfg.ResolvedSongsDir()
	target, isNew, err := project.Publish(file, songs, false, decode, bass.Rate)
	if errors.Is(err, project.ErrNameTaken) {
		name := filepath.Base(target)
		if !confirm(owner, name+" is already in the Chorus folder and is not this project. Replace it with this project?",
			"Chart already exists", walk.MsgBoxIconQuestion) {
			return "Not copied to YARG: " + name + " is already in the Chorus folder. Rename the project to copy it."
		}
		target, isNew, err = project.Publish(file, songs, true, decode, bass.Rate)
		if err == nil {
			isNew = true // say it was copied
		}
	}
	switch {
	case err != nil:
		return "Not copied to YARG: " + err.Error()
	}
	var says []string
	if isNew {
		says = append(says, "Copied to the Chorus folder for YARG.")
	}
	needsFolder := !yargsettings.HasSongFolder(songs)
	// The projects folder used to be added to YARG's song folders; with the copies it would show each song twice.
	oldFolder := yargsettings.HasSongFolder(project.Root)
	if needsFolder || oldFolder {
		if installer.IsGameRunning("") {
			return strings.Join(append(says, "YARG is running, so its song folders could not be changed. Save again after closing YARG."), " ")
		}
		if oldFolder {
			yargsettings.RemoveSongFolder(project.Root)
		}
		if needsFolder && len(yargsettings.AddSongFolder(songs)) > 0 {
			says = append(says, "The Chorus folder was added to YARG's song folders.")
		}
	}
	if len(says) > 0 {
		says = append(says, "Scan songs in YARG to play it.")
	}
	return strings.Join(says, " ")
}

// newProjectDialog is the new project form: the audio, the song details, the starting tempo and the
// time signature.
func newProjectDialog(owner walk.Form) (project.NewOptions, bool) {
	var o project.NewOptions
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle("New project")
	dlg.SetLayout(vbox(8, 6))

	r := row(dlg)
	label(r, "Song audio file:")
	audio := must(walk.NewLineEdit(r))
	name(audio, "Song audio file")
	r.Layout().(*walk.BoxLayout).SetStretchFactor(audio, 1)
	button(r, "&Browse", func() {
		fd := &walk.FileDialog{Title: "Choose the song's audio", Filter: "Audio (*.ogg;*.opus;*.mp3;*.wav)|*.ogg;*.opus;*.mp3;*.wav"}
		if ok, _ := fd.ShowOpen(dlg); ok {
			audio.SetText(fd.FilePath)
			audio.SetFocus()
		}
	})
	var stems []string
	r = row(dlg)
	stemLabel := label(r, "Stems: none")
	button(r, "Add &stems", func() {
		fd := &walk.FileDialog{Title: "Choose stems (guitar.ogg, drums.ogg and so on)", Filter: "Audio (*.ogg;*.opus;*.mp3;*.wav)|*.ogg;*.opus;*.mp3;*.wav"}
		if ok, _ := fd.ShowOpenMultiple(dlg); ok {
			stems = append(stems, fd.FilePaths...)
			var names []string
			for _, s := range stems {
				names = append(names, filepath.Base(s))
			}
			stemLabel.SetText("Stems: " + strings.Join(names, ", "))
			speech.Speak(fmt.Sprintf("%d stems", len(stems)), true)
		}
	})
	hspacer(r)

	field := func(text string) *walk.LineEdit {
		r := row(dlg)
		l := label(r, text)
		l.SetMinMaxSize(walk.Size{Width: 160}, walk.Size{Width: 160})
		e := must(walk.NewLineEdit(r))
		name(e, text)
		r.Layout().(*walk.BoxLayout).SetStretchFactor(e, 1)
		return e
	}
	songName := field("Song name:")
	artist := field("Artist:")
	album := field("Album:")
	genre := field("Genre:")
	year := field("Year:")
	charter := field("Charter:")
	bpm := field("Starting tempo, beats per minute:")
	bpm.SetText("120")
	r = row(dlg)
	sigs := []string{"4/4", "3/4", "2/4", "5/4", "6/8", "7/8", "12/8"}
	sig := dropDown(r, "Time signature:", sigs)
	hspacer(r)
	wrapLabel(dlg, "You can tap the tempo in the editor with Control T, which also lines the beats up with the song.")

	buttons := row(dlg)
	hspacer(buttons)
	create := button(buttons, "&Create", func() {
		f, err := strconv.ParseFloat(strings.TrimSpace(bpm.Text()), 64)
		switch {
		case strings.TrimSpace(audio.Text()) == "":
			speech.Speak("Choose the song's audio file first.", true)
			audio.SetFocus()
		case strings.TrimSpace(songName.Text()) == "":
			speech.Speak("Type the song name.", true)
			songName.SetFocus()
		case err != nil || f < 10 || f > 1000:
			speech.Speak("Type a tempo from 10 to 1000.", true)
			bpm.SetFocus()
		default:
			o.BPM = f
			dlg.Accept()
		}
	})
	cancel := button(buttons, "Cancel", func() { dlg.Cancel() })
	dlg.SetDefaultButton(create)
	dlg.SetCancelButton(cancel)
	enterActivates(dlg, dlg.DefaultButton)
	dlg.SetMinMaxSize(walk.Size{Width: 620}, walk.Size{})
	dlg.Starting().Attach(func() { audio.SetFocus() })
	if dlg.Run() != walk.DlgCmdOK {
		return o, false
	}
	o.Audio, o.Stems = strings.TrimSpace(audio.Text()), stems
	o.Name, o.Artist, o.Album = strings.TrimSpace(songName.Text()), strings.TrimSpace(artist.Text()), strings.TrimSpace(album.Text())
	o.Genre, o.Year, o.Charter = strings.TrimSpace(genre.Text()), strings.TrimSpace(year.Text()), strings.TrimSpace(charter.Text())
	parts := strings.Split(sigs[max(0, sig.CurrentIndex())], "/")
	o.Num, _ = strconv.Atoi(parts[0])
	o.Den, _ = strconv.Atoi(parts[1])
	return o, true
}

// fieldsDialog edits a list of text fields; false when cancelled.
func fieldsDialog(owner walk.Form, title string, fields []edit.Field) bool {
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle(title)
	dlg.SetLayout(vbox(8, 6))
	var boxes []*walk.LineEdit
	for _, f := range fields {
		r := row(dlg)
		l := label(r, f.Label+":")
		l.SetMinMaxSize(walk.Size{Width: 180}, walk.Size{Width: 180})
		e := must(walk.NewLineEdit(r))
		e.SetText(f.Value)
		name(e, f.Label)
		r.Layout().(*walk.BoxLayout).SetStretchFactor(e, 1)
		boxes = append(boxes, e)
	}
	buttons := row(dlg)
	hspacer(buttons)
	ok := button(buttons, "OK", func() { dlg.Accept() })
	cancel := button(buttons, "Cancel", func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cancel)
	dlg.SetMinMaxSize(walk.Size{Width: 560}, walk.Size{})
	dlg.Starting().Attach(func() {
		if len(boxes) > 0 {
			boxes[0].SetFocus()
		}
	})
	if dlg.Run() != walk.DlgCmdOK {
		return false
	}
	for i := range fields {
		fields[i].Value = boxes[i].Text()
	}
	return true
}

// askTextValue is askText with a starting value.
func askTextValue(owner walk.Form, title, prompt, value string) (string, bool) {
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle(title)
	dlg.SetLayout(vbox(8, 8))
	label(dlg, prompt)
	box := must(walk.NewLineEdit(dlg))
	box.SetText(value)
	name(box, prompt)
	buttons := row(dlg)
	hspacer(buttons)
	ok := button(buttons, "OK", func() { dlg.Accept() })
	cancel := button(buttons, "Cancel", func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cancel)
	dlg.SetMinMaxSize(walk.Size{Width: 360}, walk.Size{})
	dlg.Starting().Attach(func() {
		box.SetFocus()
		box.SetTextSelection(0, -1)
	})
	if dlg.Run() != walk.DlgCmdOK {
		return "", false
	}
	return box.Text(), true
}

func ctrlDown() bool { return win.GetKeyState(win.VK_CONTROL) < 0 }

// scoreSoundsDialog asks what should play an imported score: the instrument sounds, downloaded once,
// or the built-in sounds. It returns "download" or "builtin", whether to remember the choice, and
// false when cancelled.
func scoreSoundsDialog(owner walk.Form) (string, bool, bool) {
	const download, builtin = 100, 101
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle("Sounds for the score")
	dlg.SetLayout(vbox(8, 8))
	wrapLabel(dlg, "The score's audio is made with instrument sounds. Download them once, 215 megabytes, "+
		"or use the built-in sounds: plainer, with nothing to download.")
	remember := must(walk.NewCheckBox(dlg))
	remember.SetText("&Don't ask again")
	buttons := row(dlg)
	hspacer(buttons)
	get := button(buttons, "Do&wnload", func() { dlg.Close(download) })
	button(buttons, "Use &built-in sounds", func() { dlg.Close(builtin) })
	cancel := button(buttons, "Cancel", func() { dlg.Cancel() })
	dlg.SetDefaultButton(get)
	dlg.SetCancelButton(cancel)
	dlg.SetMinMaxSize(walk.Size{Width: 520}, walk.Size{})
	dlg.Starting().Attach(func() { get.SetFocus() })
	switch dlg.Run() {
	case download:
		return "download", remember.Checked(), true
	case builtin:
		return "builtin", remember.Checked(), true
	}
	return "", false, false
}
