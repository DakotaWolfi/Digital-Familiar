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
	return retryStateWrite(func() error {
		r, _, err := move.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(q)), 1|8)
		if r == 0 {
			return err
		}
		return nil
	})
}

func retryStateWrite(operation func() error) error {
	sharing := func(err error) bool {
		return errors.Is(err, syscall.Errno(32)) || errors.Is(err, syscall.Errno(33))
	}
	transient := func(err error) bool {
		// Antivirus and indexing can briefly cause either sharing violations
		// or access denied. A persistent ACL failure must still surface.
		return sharing(err) || errors.Is(err, syscall.ERROR_ACCESS_DENIED)
	}
	return retryPersistence(operation, transient, sharing, time.Sleep)
}
