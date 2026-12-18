package input

import (
	"testing"
	"time"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/edit"
)

// TestStartAndClose opens every controller this PC has, waits for the XInput scan, lists them and
// closes.
func TestStartAndClose(t *testing.T) {
	l := Start(func(edit.Input) {})
	time.Sleep(1200 * time.Millisecond)
	t.Logf("controllers: %q", l.Devices())
	l.Close()
}

// TestSonyState reads DualSense and DualShock 4 reports: cross and the d-pad down, L1, the left trigger.
func TestSonyState(t *testing.T) {
	want := uint32(edit.BtnA | edit.BtnDown | edit.BtnLB | bitLT)
	usb := make([]byte, 64) // DualSense over USB
	usb[0], usb[5], usb[8], usb[9] = 0x01, 200, 0x20|4, 0x01
	bt := make([]byte, 78) // DualSense over Bluetooth
	bt[0], bt[6], bt[9], bt[10] = 0x31, 200, 0x20|4, 0x01
	ds4 := make([]byte, 64) // DualShock 4 over USB
	ds4[0], ds4[5], ds4[6], ds4[8] = 0x01, 0x20|4, 0x01, 200
	for name, c := range map[string]struct {
		b  []byte
		ds bool
	}{"usb": {usb, true}, "bluetooth": {bt, true}, "ds4": {ds4, false}} {
		if s, ok := sonyState(c.b, c.ds); !ok || s != want {
			t.Errorf("%s: %#x %v, want %#x", name, s, ok, want)
		}
	}
	// Nothing pressed: the d-pad reads 8.
	idle := make([]byte, 64)
	idle[0], idle[8] = 0x01, 8
	if s, _ := sonyState(idle, true); s != 0 {
		t.Errorf("idle: %#x", s)
	}
}

// TestTwice drops a press another source sent just before (one pad read through XInput and HID).
func TestTwice(t *testing.T) {
	var got []edit.Input
	l := &Listener{send: func(in edit.Input) { got = append(got, in) }}
	l.emit(0, edit.DevGamepad, 0, edit.BtnA)
	l.emit(100, edit.DevGamepad, 0, edit.BtnA)
	if len(got) != 1 || got[0].Button != edit.BtnA || !got[0].Down {
		t.Errorf("got %+v", got)
	}
}
