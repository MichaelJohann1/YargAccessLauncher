// Package input reads the chart editor's controllers: MIDI keyboards and drum kits through the
// Windows MIDI API, and guitars, drum kits and gamepads through XInput (Xbox style controllers).
package input

import (
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/edit"
)

var (
	winmm             = syscall.NewLazyDLL("winmm.dll")
	midiInGetNumDevs  = winmm.NewProc("midiInGetNumDevs")
	midiInGetDevCapsW = winmm.NewProc("midiInGetDevCapsW")
	midiInOpen        = winmm.NewProc("midiInOpen")
	midiInStart       = winmm.NewProc("midiInStart")
	midiInStop        = winmm.NewProc("midiInStop")
	midiInReset       = winmm.NewProc("midiInReset")
	midiInClose       = winmm.NewProc("midiInClose")
)

const (
	callbackFunction = 0x30000
	mimData          = 0x3C3
)

type midiInCaps struct {
	Mid, Pid      uint16
	DriverVersion uint32
	Pname         [32]uint16
	Support       uint32
}

// midiEvents gets every MIDI message from the callback, which must not block.
var (
	midiEvents   = make(chan edit.Input, 256)
	midiCallback = syscall.NewCallback(func(h, msg, instance, p1, p2 uintptr) uintptr {
		if msg != mimData {
			return 0
		}
		status, note, vel := int(p1&0xF0), int(p1>>8&0x7F), int(p1>>16&0x7F)
		var in edit.Input
		switch {
		case status == 0x90 && vel > 0:
			in = edit.Input{Dev: edit.DevMidi, Note: note, Vel: vel, Down: true}
		case status == 0x80 || status == 0x90:
			in = edit.Input{Dev: edit.DevMidi, Note: note}
		default:
			return 0
		}
		select {
		case midiEvents <- in:
		default:
		}
		return 0
	})
)

// xinput is XInput's GetState and GetCapabilities, from whichever XInput the system has.
var xinput = func() (get, caps *syscall.LazyProc) {
	for _, n := range []string{"xinput1_4.dll", "xinput1_3.dll", "xinput9_1_0.dll"} {
		d := syscall.NewLazyDLL(n)
		if d.Load() == nil {
			return d.NewProc("XInputGetState"), d.NewProc("XInputGetCapabilities")
		}
	}
	return nil, nil
}

type xinputState struct {
	Packet  uint32
	Buttons uint16
	LT, RT  uint8
	LX, LY  int16
	RX, RY  int16
}

type xinputCaps struct {
	Type, SubType uint8
	Flags         uint16
	Gamepad       [12]byte
	Vibration     [4]byte
}

// subTypes names XInput device kinds and says which editor device each is.
var subTypes = map[uint8]struct {
	name string
	dev  int
}{
	1: {"gamepad", edit.DevGamepad}, 6: {"guitar", edit.DevGuitar}, 7: {"guitar", edit.DevGuitar},
	11: {"bass guitar", edit.DevGuitar}, 8: {"drum kit", edit.DevDrumKit},
}

// Listener reads every controller until Close.
type Listener struct {
	send   func(edit.Input)
	stop   chan struct{}
	done   sync.WaitGroup
	mu     sync.Mutex
	midi   []uintptr
	names  []string
	pads   [4]pad
	sony   map[string]*sonyPad
	recent []padEvent // the last gamepad inputs sent, to drop one pad read twice
}

type pad struct {
	connected bool
	dev       int
	name      string
	buttons   uint32
}

// padEvent is one gamepad input sent: from which source, which button, down or up, and when.
type padEvent struct {
	src, bit int
	down     bool
	at       time.Time
}

// triggerDown is how far a trigger goes (of 255) before it counts as pressed.
const triggerDown = 30

// Start opens the MIDI inputs and starts reading XInput controllers and PlayStation pads; send gets
// each input (on another goroutine).
func Start(send func(edit.Input)) *Listener {
	l := &Listener{send: send, stop: make(chan struct{}), sony: map[string]*sonyPad{}}
	l.openMidi()
	l.done.Add(3)
	go l.forwardMidi()
	go l.pollPads()
	go l.scanHID()
	return l
}

// emit sends each button that changed from old to now. A gamepad press that another source sent
// within 25 ms is dropped: Steam or DS4Windows can show one PlayStation pad as an Xbox pad as well.
func (l *Listener) emit(src, dev int, old, now uint32) {
	changed := old ^ now
	for bit := uint32(1); bit <= bitRT; bit <<= 1 {
		if changed&bit == 0 {
			continue
		}
		down := now&bit != 0
		if dev == edit.DevGamepad && l.twice(src, int(bit), down) {
			continue
		}
		l.send(edit.Input{Dev: dev, Button: int(bit), Down: down})
	}
}

func (l *Listener) twice(src, bit int, down bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for _, e := range l.recent {
		if e.src != src && e.bit == bit && e.down == down && now.Sub(e.at) < 25*time.Millisecond {
			return true
		}
	}
	l.recent = append(l.recent, padEvent{src, bit, down, now})
	if len(l.recent) > 16 {
		l.recent = l.recent[len(l.recent)-16:]
	}
	return false
}

func (l *Listener) openMidi() {
	n, _, _ := midiInGetNumDevs.Call()
	for i := uintptr(0); i < n; i++ {
		var caps midiInCaps
		if r, _, _ := midiInGetDevCapsW.Call(i, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps)); r != 0 {
			continue
		}
		var h uintptr
		if r, _, _ := midiInOpen.Call(uintptr(unsafe.Pointer(&h)), i, midiCallback, 0, callbackFunction); r != 0 {
			continue
		}
		midiInStart.Call(h)
		l.midi = append(l.midi, h)
		l.names = append(l.names, "MIDI "+syscall.UTF16ToString(caps.Pname[:]))
	}
}

func (l *Listener) closeMidi() {
	for _, h := range l.midi {
		midiInStop.Call(h)
		midiInReset.Call(h)
		midiInClose.Call(h)
	}
	l.midi, l.names = nil, nil
}

func (l *Listener) forwardMidi() {
	defer l.done.Done()
	for {
		select {
		case <-l.stop:
			return
		case in := <-midiEvents:
			l.send(in)
		}
	}
}

// pollPads reads the XInput controllers every 2 ms, and looks for new ones each second (asking an
// empty slot is slow).
func (l *Listener) pollPads() {
	defer l.done.Done()
	get, capsProc := xinput()
	if get == nil {
		return
	}
	lastScan := time.Time{}
	for {
		select {
		case <-l.stop:
			return
		default:
		}
		scan := time.Since(lastScan) > time.Second
		if scan {
			lastScan = time.Now()
		}
		for i := range l.pads {
			l.mu.Lock()
			p := l.pads[i]
			l.mu.Unlock()
			if !p.connected && !scan {
				continue
			}
			var st xinputState
			if r, _, _ := get.Call(uintptr(i), uintptr(unsafe.Pointer(&st))); r != 0 {
				if p.connected {
					l.mu.Lock()
					l.pads[i] = pad{}
					l.mu.Unlock()
				}
				continue
			}
			if !p.connected {
				var c xinputCaps
				capsProc.Call(uintptr(i), 0, uintptr(unsafe.Pointer(&c)))
				kind, ok := subTypes[c.SubType]
				if !ok {
					kind = subTypes[1]
				}
				p = pad{connected: true, dev: kind.dev, name: fmt.Sprintf("%s %d", kind.name, i+1), buttons: padBits(st)}
				l.mu.Lock()
				l.pads[i] = p
				l.mu.Unlock()
				continue
			}
			if now := padBits(st); now != p.buttons {
				l.emit(i, p.dev, p.buttons, now)
				l.mu.Lock()
				l.pads[i].buttons = now
				l.mu.Unlock()
			}
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// padBits is an XInput state's buttons, with the triggers as two more bits.
func padBits(st xinputState) uint32 {
	b := uint32(st.Buttons)
	if st.LT > triggerDown {
		b |= bitLT
	}
	if st.RT > triggerDown {
		b |= bitRT
	}
	return b
}

// Devices is the controllers connected, after opening the MIDI inputs again (for one plugged in
// since).
func (l *Listener) Devices() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closeMidi()
	l.openMidi()
	out := append([]string{}, l.names...)
	for _, p := range l.pads {
		if p.connected {
			out = append(out, p.name)
		}
	}
	for _, p := range l.sony {
		out = append(out, p.name)
	}
	return out
}

// Close stops reading and closes the MIDI inputs.
func (l *Listener) Close() {
	close(l.stop)
	l.done.Wait()
	l.mu.Lock()
	l.closeMidi()
	l.mu.Unlock()
}
