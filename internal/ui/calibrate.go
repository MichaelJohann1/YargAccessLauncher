package ui

import (
	"fmt"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/bass"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/edit"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/sound"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/cuesynth"
	"github.com/MichaelJohann1/YargAccessLauncher/internal/speech"
)

// Calibrate timing: 24 clicks, a measure click every fourth; the player presses Space on each. The
// first four only set the beat. The result is how late the presses land, which play mode in the
// chart editor takes off each press.

const calibrationClicks = 24
const calibrationGap = 0.6 // seconds between clicks: 100 beats a minute

// calibrateDialog runs the calibration and returns the milliseconds found, or false when it was
// closed without a result.
func calibrateDialog(owner walk.Form, gameDir string) (int, bool) {
	dlg := must(walk.NewDialog(owner))
	dlg.SetTitle("Calibrate timing")
	dlg.SetLayout(vbox(8, 8))
	wrapLabel(dlg, "Press Enter to start. You hear 24 clicks; press Space on each one, in time with it. "+
		"The first 4 only give you the beat. Escape closes. The result is used by play mode in the chart editor.")
	view := newEditorView(dlg)
	name(view, "Calibrate timing. Enter starts, Space on each click")
	dlg.SetMinMaxSize(walk.Size{Width: 480, Height: 240}, walk.Size{})

	var clicks, presses []float64
	running := false
	result, got := 0, false
	stop := make(chan struct{})
	defer close(stop)
	say := func(text string) { speech.Speak(text, true) }

	start := func() {
		metro := cuesynth.NewMetronome()
		clicks, presses = nil, nil
		var plays []*cuesynth.Play
		for i := 0; i < calibrationClicks; i++ {
			at := 1 + float64(i)*calibrationGap
			s := metro.Beat
			if i%4 == 0 {
				s = metro.Measure
			}
			clicks = append(clicks, at)
			plays = append(plays, &cuesynth.Play{Start: at, Sound: s, Volume: 1, FadeOut: 0.005})
		}
		end := clicks[len(clicks)-1] + 1
		mix := &sound.Mix{Track: cuesynth.NewCueTrack(plays, end)}
		bass.StopCurrent()
		if _, err := bass.PlayStream(gameDir, mix.Source(0, end), 0, 1, 1); err != nil {
			say(err.Error())
			return
		}
		running = true
		go func() {
			select {
			case <-time.After(time.Duration(end*1000) * time.Millisecond):
			case <-stop:
				return
			}
			dlg.Synchronize(func() {
				if !running {
					return
				}
				running = false
				ms, n := edit.Calibration(clicks, presses)
				if n < 8 {
					say(fmt.Sprintf("Only %d presses were near a click. Press Enter to try again", n))
					return
				}
				result, got = ms, true
				say(fmt.Sprintf("Your presses land %d milliseconds after the click. Saved. Enter tries again, Escape closes", ms))
			})
		}()
	}

	view.onKey = func(key, mods int) bool {
		switch key {
		case win.VK_SPACE:
			if running {
				if s := bass.CurrentStream(); s != nil {
					presses = append(presses, s.Position())
				}
			}
			return true
		case win.VK_RETURN:
			if !running {
				start()
			}
			return true
		case win.VK_ESCAPE:
			running = false
			bass.StopStream()
			dlg.Cancel()
			return true
		}
		return false
	}
	dlg.Starting().Attach(func() { view.SetFocus() })
	dlg.Run()
	bass.StopStream()
	return result, got
}
