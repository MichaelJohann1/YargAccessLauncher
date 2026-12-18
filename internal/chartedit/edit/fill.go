package edit

import (
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/song"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
)

// FillEasier makes the easier difficulties of every part that has Expert notes and empty easier
// ones, the way "Make easier difficulties" does in the editor, and gives pro keys its range shifts.
// It is for charts made without the editor open (an imported score).
func FillEasier(s *song.Song) {
	e := New(s, "", false, nullHost{}, nil)
	keep := e.part
	for _, p := range Parts {
		if isVocalPart(p.Key) {
			continue
		}
		e.part = p.Key
		if !e.reducible() {
			continue
		}
		if p.Key == "prokeys" {
			ns, force := e.getNotesOf(song.Expert)
			e.putNotesOf(song.Expert, ns, force)
		}
		for d := song.Hard; d >= song.Easy; d-- {
			if old, _ := e.getNotesOf(d); len(old) > 0 {
				continue
			}
			ns, force := e.reduced(d)
			e.putNotesOf(d, ns, force)
			if p.Key == "prokeys" {
				e.copyKeysPhrases(d)
			}
		}
	}
	e.part = keep
}

// nullHost is a window that is not there.
type nullHost struct{}

func (nullHost) Say(string)                                  {}
func (nullHost) Audition(float64, []*cuesynth.Play, float64) {}
func (nullHost) Play(PlayRequest)                            {}
func (nullHost) Stop()                                       {}
func (nullHost) Playing() bool                               { return false }
func (nullHost) Position() float64                           { return 0 }
func (nullHost) Ask(string, string, string, func(string))    {}
func (nullHost) AskLong(string, string, func(string))        {}
func (nullHost) ShowText(string, string)                     {}
func (nullHost) EditFields(string, []Field) bool             { return false }
func (nullHost) EditSettings(string, []Setting) bool         { return false }
func (nullHost) AskSave() int                                { return SaveNo }
func (nullHost) Saved(string)                                {}
func (nullHost) Close()                                      {}
func (nullHost) Choose(string, string, []string) int         { return -1 }
func (nullHost) Hit([]*cuesynth.Play)                        {}
func (nullHost) Controllers() []string                       { return nil }
func (nullHost) MixChanged()                                 {}
