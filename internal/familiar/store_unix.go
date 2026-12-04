//go:build !windows

package familiar

import (
	"os"
	"path/filepath"
	"syscall"
)

func lockFile(path string) (*os.File, error) {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, e
	}
	return f, nil
}
func retryStateWrite(operation func() error) error { return operation() }

func durableReplace(a, b string) error {
	if e := os.Rename(a, b); e != nil {
		return e
	}
	d, e := os.Open(filepath.Dir(b))
	if e != nil {
		return persistenceStage("open state directory for flush", e)
	}
	defer d.Close()
	if e = d.Sync(); e != nil {
		return persistenceStage("flush state directory", e)
	}
	return nil
}
