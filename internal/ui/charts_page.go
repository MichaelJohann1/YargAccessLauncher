package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/edit"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/library"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/project"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/installer"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/speech"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/yargsettings"
)

// Chart editor tab: the Chorus Encore links, then two sub-tabs, Existing charts and Projects.

const (
	chorusGuideURL   = "https://docs.enchor.us/share/jngtrxr2k7/p/chorus-encore-application-guidelines-0beOf5hG9T"
	chorusDiscordURL = "https://discord.gg/cqaUXGm"
)

const existingHelp = "Existing charts lists the songs in YARG's song folders and the launcher's song folder: " +
	"folder songs and .sng packages. Type letters to jump by name. Enter opens the chart read only, to move " +
	"through it, listen and play it. Edit as project, or Control Enter, copies it to Projects to edit. " +
	"In the editor, F1 lists the keys and Escape closes it. The Chart editor help button explains starting a song, stems and saving."

// SubTabs is a plain tab strip (not a walk TabWidget, so Control Tab keeps switching the main tabs).
// The arrow keys move between its tabs; changed is called with the new index.
type SubTabs struct {
	walk.WidgetBase
	changed func(int)
}

func newSubTabs(parent walk.Container, titles []string, accName string) *SubTabs {
	st := &SubTabs{}
	if err := walk.InitWidget(st, parent, "SysTabControl32", win.WS_TABSTOP|win.WS_VISIBLE, 0); err != nil {
		panic(err)
	}
	for i, t := range titles {
		text := syscall.StringToUTF16(t)
		item := win.TCITEM{Mask: win.TCIF_TEXT, PszText: &text[0]}
		st.SendMessage(win.TCM_INSERTITEM, uintptr(i), uintptr(unsafe.Pointer(&item)))
	}
	st.SetMinMaxSize(walk.Size{Height: 26}, walk.Size{Height: 26})
	name(st, accName)
	return st
}

func (st *SubTabs) CreateLayoutItem(ctx *walk.LayoutContext) walk.LayoutItem {
	return walk.NewGreedyLayoutItem()
}

// Current is the selected tab.
func (st *SubTabs) Current() int { return int(st.SendMessage(win.TCM_GETCURSEL, 0, 0)) }

func (st *SubTabs) WndProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	if msg == win.WM_NOTIFY && hwnd != st.Handle() {
		nmh := (*win.NMHDR)(unsafe.Pointer(lParam))
		if nmh.HwndFrom == st.Handle() && int32(nmh.Code) == int32(win.TCN_SELCHANGE) && st.changed != nil {
			st.changed(st.Current())
		}
		return 0
	}
	return st.WidgetBase.WndProc(hwnd, msg, wParam, lParam)
}

// ChartsPage is the Chart editor tab.
type ChartsPage struct {
	w        *MainWindow
	tabs     *SubTabs
	existing *walk.Composite
	projPage *walk.Composite
	projects *projectsPart
	list     *ReportList
	summary  *walk.Label
	entries  []library.Entry
	scanned  bool
	scanning bool
}

func newChartsPage(w *MainWindow) *ChartsPage {
	p := &ChartsPage{w: w}
	tab := w.newPage("Chart editor")

	r := row(tab)
	button(r, "Chart editor &help", func() { detailsDialog(w, "Chart editor help", chartHelpText()) })
	button(r, "Editor &settings", func() { editorSettingsDialog(w, w.cfg.ResolvedGameDir()) })
	button(r, "Chorus Encore application &guide", func() { openURL(chorusGuideURL) })
	button(r, "Chorus Encore &Discord", func() { openURL(chorusDiscordURL) })
	hspacer(r)

	p.tabs = newSubTabs(tab, []string{"Existing charts", "Projects"}, "Chart editor sections")
	p.tabs.changed = p.showSub

	p.existing = must(walk.NewComposite(tab))
	p.existing.SetLayout(vbox(0, 4))
	p.summary = label(p.existing, "Charts are listed when this tab opens.")
	label(p.existing, "Charts:")
	p.list = NewReportList(p.existing, []Column{{"Song", 240}, {"Artist", 180}, {"Charter", 160}, {"Parts", 360}}, "Charts")
	p.list.OnActivated(func() {
		if ctrlDown() {
			p.editAsProject()
		} else {
			p.openSelected()
		}
	})
	p.existing.Layout().(*walk.BoxLayout).SetStretchFactor(p.list, 1)
	br := row(p.existing)
	button(br, "&Open read only", p.openSelected)
	button(br, "&Edit as project", p.editAsProject)
	button(br, "&Refresh", func() { p.scan(false) })
	button(br, "Open song &folder", p.openFolder)
	hspacer(br)
	wrapLabel(p.existing, existingHelp)

	p.projPage = must(walk.NewComposite(tab))
	p.projPage.SetLayout(vbox(0, 4))
	p.projects = newProjectsPart(p, p.projPage)
	p.projPage.SetVisible(false)

	tab.Layout().(*walk.BoxLayout).SetStretchFactor(p.existing, 1)
	tab.Layout().(*walk.BoxLayout).SetStretchFactor(p.projPage, 1)
	return p
}

func (p *ChartsPage) showSub(i int) {
	p.existing.SetVisible(i == 0)
	p.projPage.SetVisible(i == 1)
	if i == 1 {
		p.projects.refresh("")
	}
}

// selectSub shows a sub-tab and selects it on the strip.
func (p *ChartsPage) selectSub(i int) {
	p.tabs.SendMessage(win.TCM_SETCURSEL, uintptr(i), 0)
	p.showSub(i)
}

func ensureDir(dir string) error { return os.MkdirAll(dir, 0o755) }

// OnShown lists the charts the first time the tab opens.
func (p *ChartsPage) OnShown() {
	if !p.scanned {
		p.scan(true)
	}
}

// chartFolders is YARG's song folders and the launcher's song folder.
func (p *ChartsPage) chartFolders() []string {
	folders := yargsettings.SongFolders()
	own := p.w.cfg.ResolvedSongsDir()
	for _, f := range folders {
		if filepath.Clean(f) == filepath.Clean(own) {
			return folders
		}
	}
	return append(folders, own)
}

func (p *ChartsPage) scan(quiet bool) {
	if p.scanning {
		return
	}
	p.scanning, p.scanned = true, true
	p.summary.SetText("Looking for charts.")
	if !quiet {
		speech.Speak("Looking for charts.", true)
	}
	folders := p.chartFolders()
	go func() {
		entries := library.Scan(folders)
		p.w.Synchronize(func() {
			p.scanning = false
			p.entries = entries
			p.list.DeleteAll()
			for _, e := range entries {
				p.list.Add(e.Name, e.Artist, e.Charter, e.PartsText())
			}
			text := fmt.Sprintf("%d charts found.", len(entries))
			if len(entries) == 1 {
				text = "1 chart found."
			}
			p.summary.SetText(text)
			if quiet {
				p.w.logLine(text)
			} else {
				p.w.announce(text, true)
				if len(entries) > 0 {
					p.list.FocusRow(0)
					p.list.SetFocus()
				}
			}
		})
	}()
}

func (p *ChartsPage) selected() *library.Entry {
	i := p.list.Selected()
	if i < 0 || i >= len(p.entries) {
		return nil
	}
	return &p.entries[i]
}

func (p *ChartsPage) openFolder() {
	e := p.selected()
	if e == nil {
		speech.Speak("Select a chart first.", true)
		return
	}
	dir := e.Path
	if e.Sng {
		dir = filepath.Dir(dir)
	}
	p.w.OpenFolder(dir)
}

func (p *ChartsPage) openSelected() {
	e := p.selected()
	if e == nil {
		speech.Speak("Select a chart first.", true)
		return
	}
	entry := *e
	gameDir := p.w.cfg.ResolvedGameDir()
	p.w.RunTask("Opening "+entry.Name, func(inst *installer.Installer) (any, error) {
		return loadChart(entry, gameDir, inst.R.Stage)
	}, func(result any) {
		if c, ok := result.(*openChart); ok && c != nil {
			list := p.list
			p.w.Synchronize(func() {
				runChartEditor(p.w, c, true)
				list.SetFocus()
			})
		}
	})
}

// editorSettingsDialog is the editor's F3 settings outside a chart; they are kept for every chart.
func editorSettingsDialog(owner walk.Form, gameDir string) {
	p := project.ReadPrefs()
	base := sound.Defaults()
	s := edit.Settings(p, base, false, nil)
	settingsDialog(owner, "Chart editor settings", s, gameDir)
	bad := edit.ApplySettings(s, &p, base)
	if err := project.WritePrefs(p); err != nil {
		speech.Speak("Could not save the settings: "+err.Error(), true)
		return
	}
	if len(bad) > 0 {
		speech.Speak("Saved, except "+strings.Join(bad, " and "), true)
		return
	}
	speech.Speak("Settings saved", true)
}
