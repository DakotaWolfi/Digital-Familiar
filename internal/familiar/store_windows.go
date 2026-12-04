//go:build windows

package familiar

import (
	"errors"
	"os"
	"syscall"
	"time"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")

func lockFile(path string) (*os.File, error) {
	p, e := syscall.UTF16PtrFromString(path)
	if e != nil {
		return nil, e
	}
	h, e := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return nil, e
	}
	return os.NewFile(uintptr(h), path), nil
}
func durableReplace(a, b string) error {
	p, e := syscall.UTF16PtrFromString(a)
	if e != nil {
		return e
	}
	q, e := syscall.UTF16PtrFromString(b)
	if e != nil {
		return e
	}
	move := kernel.NewProc("MoveFileExW")
	return retryPersistence(func() error {
		r, _, err := move.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(q)), 1|8)
		if r == 0 {
			return err
		}
		return nil
	}, windowsTransientWrite, windowsTransientWrite, time.Sleep)
}

func windowsSharingConflict(err error) bool {
	return errors.Is(err, syscall.Errno(32)) || errors.Is(err, syscall.Errno(33))
}

func windowsTransientWrite(err error) bool {
	// A replacement denied by a sharing conflict or an ACL leaves the old
	// file authoritative. Surface the error after bounded retries.
	return windowsSharingConflict(err) || errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}

func retryStateWrite(operation func() error) error {
	return retryPersistence(operation, windowsTransientWrite, windowsSharingConflict, time.Sleep)
}
