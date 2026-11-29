//go:build windows

package familiar

import (
	"os"
	"syscall"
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
	r, _, e := kernel.NewProc("MoveFileExW").Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(q)), 1|8)
	if r == 0 {
		return e
	}
	return nil
}
