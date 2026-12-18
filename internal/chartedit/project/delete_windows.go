package project

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

type shFileOp struct {
	hwnd     uintptr
	wFunc    uint32
	pFrom    *uint16
	pTo      *uint16
	fFlags   uint16
	aborted  int32
	mappings uintptr
	title    *uint16
}

var procSHFileOperation = syscall.NewLazyDLL("shell32.dll").NewProc("SHFileOperationW")

// Delete moves a project file to the Recycle Bin and forgets its editor state.
func Delete(file string) error {
	if err := recycle(file); err != nil {
		return err
	}
	os.Remove(statePath(file))
	return nil
}

func recycle(dir string) error {
	from, err := syscall.UTF16FromString(dir)
	if err != nil {
		return err
	}
	from = append(from, 0) // the list ends with two nulls
	op := shFileOp{wFunc: 3 /* FO_DELETE */, pFrom: &from[0],
		fFlags: 0x40 | 0x10 | 0x4 | 0x400 /* ALLOWUNDO, NOCONFIRMATION, SILENT, NOERRORUI */}
	r, _, _ := procSHFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	if r != 0 || op.aborted != 0 {
		return errors.New("The project could not be moved to the Recycle Bin.")
	}
	return nil
}
