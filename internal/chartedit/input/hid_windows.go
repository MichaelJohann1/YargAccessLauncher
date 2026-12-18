package input

import (
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/MichaelJohann1/YargAccessLauncher/internal/chartedit/edit"
)

// PlayStation pads (DualSense, DualSense Edge, DualShock 4) are not XInput devices, so they are read
// from their HID input reports, over USB or Bluetooth.

var hidGUID = windows.GUID{Data1: 0x4D1E55B2, Data2: 0xF16F, Data3: 0x11CF, Data4: [8]byte{0x88, 0xCB, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30}}

// Trigger bits after the XInput button bits.
const (
	bitLT = 0x10000
	bitRT = 0x20000
)

type sonyPad struct {
	name      string
	dualSense bool
	h         windows.Handle
}

// sonyKind says whether a HID device path is a PlayStation pad, and which.
func sonyKind(path string) (name string, dualSense, ok bool) {
	p := strings.ToLower(path)
	if !strings.Contains(p, "054c") {
		return "", false, false
	}
	has := func(pid string) bool { return strings.Contains(p, "pid_"+pid) || strings.Contains(p, "pid&"+pid) }
	switch {
	case has("0ce6"):
		return "DualSense", true, true
	case has("0df2"):
		return "DualSense Edge", true, true
	case has("05c4"), has("09cc"):
		return "DualShock 4", false, true
	}
	return "", false, false
}

// scanHID looks for PlayStation pads every two seconds and reads each one found.
func (l *Listener) scanHID() {
	defer l.done.Done()
	for {
		paths, _ := windows.CM_Get_Device_Interface_List("", &hidGUID, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
		for _, path := range paths {
			name, ds, ok := sonyKind(path)
			if !ok {
				continue
			}
			l.mu.Lock()
			_, open := l.sony[path]
			l.mu.Unlock()
			if open {
				continue
			}
			p16, err := windows.UTF16PtrFromString(path)
			if err != nil {
				continue
			}
			share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE)
			h, err := windows.CreateFile(p16, windows.GENERIC_READ|windows.GENERIC_WRITE, share, nil,
				windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
			if err != nil {
				h, err = windows.CreateFile(p16, windows.GENERIC_READ, share, nil, windows.OPEN_EXISTING,
					windows.FILE_FLAG_OVERLAPPED, 0)
			}
			if err != nil {
				continue
			}
			pad := &sonyPad{name: name, dualSense: ds, h: h}
			l.mu.Lock()
			l.sony[path] = pad
			l.mu.Unlock()
			l.done.Add(1)
			go l.readSony(path, pad)
		}
		select {
		case <-l.stop:
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// readSony reads one pad's reports until it is unplugged or the listener closes.
func (l *Listener) readSony(path string, p *sonyPad) {
	defer l.done.Done()
	defer func() {
		l.mu.Lock()
		delete(l.sony, path)
		l.mu.Unlock()
		windows.CloseHandle(p.h)
	}()
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return
	}
	defer windows.CloseHandle(ev)
	buf := make([]byte, 128)
	var state uint32
	src := 100 + int(uintptr(p.h)&0xFFFF)
	for {
		n, ok := l.readReport(p.h, ev, buf)
		if !ok {
			return
		}
		if s, ok := sonyState(buf[:n], p.dualSense); ok && s != state {
			l.emit(src, edit.DevGamepad, state, s)
			state = s
		}
	}
}

// readReport reads one report, waiting in steps so Close can stop it; false when the pad is gone or
// the listener is closing.
func (l *Listener) readReport(h, ev windows.Handle, buf []byte) (uint32, bool) {
	ov := windows.Overlapped{HEvent: ev}
	windows.ResetEvent(ev)
	var n uint32
	err := windows.ReadFile(h, buf, &n, &ov)
	if err != nil && err != windows.ERROR_IO_PENDING {
		return 0, false
	}
	for {
		r, _ := windows.WaitForSingleObject(ev, 100)
		if r == windows.WAIT_OBJECT_0 {
			break
		}
		select {
		case <-l.stop:
			windows.CancelIoEx(h, &ov)
			windows.GetOverlappedResult(h, &ov, &n, true)
			return 0, false
		default:
		}
	}
	if err := windows.GetOverlappedResult(h, &ov, &n, false); err != nil {
		return 0, false
	}
	return n, true
}

// sonyState is a report's buttons as XInput button bits plus the trigger bits.
func sonyState(b []byte, dualSense bool) (uint32, bool) {
	var b0, b1, lt, rt int
	switch {
	case len(b) < 10:
		return 0, false
	case dualSense && b[0] == 0x01 && len(b) >= 64: // DualSense over USB
		b0, b1, lt, rt = 8, 9, 5, 6
	case dualSense && b[0] == 0x31 && len(b) >= 12: // DualSense over Bluetooth, full reports
		b0, b1, lt, rt = 9, 10, 6, 7
	case b[0] == 0x01: // DualShock 4 over USB; DualSense over Bluetooth, simple reports
		b0, b1, lt, rt = 5, 6, 8, 9
	case !dualSense && b[0] == 0x11 && len(b) >= 12: // DualShock 4 over Bluetooth
		b0, b1, lt, rt = 7, 8, 10, 11
	default:
		return 0, false
	}
	var s uint32
	switch b[b0] & 0x0F { // the d-pad: 0 up, then clockwise; 8 none
	case 0:
		s |= edit.BtnUp
	case 1:
		s |= edit.BtnUp | edit.BtnRight
	case 2:
		s |= edit.BtnRight
	case 3:
		s |= edit.BtnDown | edit.BtnRight
	case 4:
		s |= edit.BtnDown
	case 5:
		s |= edit.BtnDown | edit.BtnLeft
	case 6:
		s |= edit.BtnLeft
	case 7:
		s |= edit.BtnUp | edit.BtnLeft
	}
	bits := []struct {
		at   int
		mask byte
		bit  uint32
	}{
		{b0, 0x10, edit.BtnX}, {b0, 0x20, edit.BtnA}, {b0, 0x40, edit.BtnB}, {b0, 0x80, edit.BtnY},
		{b1, 0x01, edit.BtnLB}, {b1, 0x02, edit.BtnRB}, {b1, 0x10, edit.BtnBack}, {b1, 0x20, edit.BtnStart},
		{b1, 0x40, 0x40}, {b1, 0x80, 0x80},
	}
	for _, x := range bits {
		if b[x.at]&x.mask != 0 {
			s |= x.bit
		}
	}
	if b[lt] > triggerDown {
		s |= bitLT
	}
	if b[rt] > triggerDown {
		s |= bitRT
	}
	return s, true
}
