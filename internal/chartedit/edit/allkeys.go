package edit

import (
	"strings"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

// quietHost is a Host that does nothing, for building the key list without a window.
type quietHost struct{}

func (quietHost) Say(string)                                  {}
func (quietHost) Audition(float64, []*cuesynth.Play, float64) {}
func (quietHost) Play(PlayRequest)                            {}
func (quietHost) Stop()                                       {}
func (quietHost) Playing() bool                               { return false }
func (quietHost) Position() float64                           { return 0 }
func (quietHost) Ask(string, string, string, func(string))    {}
func (quietHost) AskLong(string, string, func(string))        {}
func (quietHost) ShowText(string, string)                     {}
func (quietHost) EditFields(string, []Field) bool             { return false }
func (quietHost) EditSettings(string, []Setting) bool         { return false }
func (quietHost) AskSave() int                                { return SaveNo }
func (quietHost) Saved(string)                                {}
func (quietHost) Close()                                      {}
func (quietHost) Choose(string, string, []string) int         { return -1 }
func (quietHost) Hit([]*cuesynth.Play)                        {}
func (quietHost) Controllers() []string                       { return nil }
func (quietHost) MixChanged()                                 {}

// AllKeysText is every editor key for every part: the keys all parts share, then for each other
// kind of part the keys it adds or changes.
func AllKeysText() string {
	e := New(song.New(), "", false, quietHost{}, nil)
	kinds := []struct{ part, title string }{
		{"guitar", "guitar, bass, rhythm and keys"}, {"drums", "drums"}, {"prokeys", "pro keys"}, {"vocals", "vocals and harmonies"},
	}
	var b strings.Builder
	b.WriteString("Chart editor keys, for every part. In the editor, F1 lists only the keys of the part you are on.\r\n")
	seen := map[string]bool{}
	for i, k := range kinds {
		e.part = k.part
		if e.isVocal() {
			e.diff = song.Expert
		}
		var extra []string
		for _, g := range e.groups() {
			var lines []string
			for _, bd := range g.keys {
				line := bd.name + ": " + bd.does + "."
				laneKey := g.title == "Notes" && bd.key >= '0' && bd.key <= '9' && bd.mods&^Shift == 0
				if seen[line] && !(i > 0 && laneKey) {
					continue
				}
				seen[line] = true
				lines = append(lines, line)
			}
			if len(lines) == 0 {
				continue
			}
			if i == 0 {
				title := g.title
				if title == "Notes" {
					title = "Notes on " + k.title
				}
				b.WriteString("\r\n" + title + "\r\n" + strings.Join(lines, "\r\n") + "\r\n")
				continue
			}
			extra = append(extra, lines...)
		}
		if len(extra) > 0 {
			b.WriteString("\r\nNotes on " + k.title + "\r\n" + strings.Join(extra, "\r\n") + "\r\n")
		}
	}
	return b.String()
}
