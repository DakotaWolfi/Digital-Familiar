//go:build windows

package familiar

import (
	"strings"
	"syscall"
	"testing"
)

func TestWindowsConcurrentReaderDoesNotPoisonState(t *testing.T) {
	store, err := Open(t.TempDir())
	require(t, err)
	defer store.Close()
	p, err := syscall.UTF16PtrFromString(store.path)
	require(t, err)
	reader, err := syscall.CreateFile(p, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	require(t, err)
	change := func(d *Durable) error {
		d.Config.Name = "After reader release"
		return nil
	}
	err = store.update(change)
	require(t, syscall.CloseHandle(reader))
	if err == nil || !strings.Contains(err.Error(), "replace state file") || store.persistenceFailure() != "" {
		t.Fatalf("open read handle caused an unexpected persistence result: %v", err)
	}
	require(t, store.update(change))
	store.view(func(d *Durable) {
		if d.Config.Name != "After reader release" {
			t.Fatal("state update did not recover")
		}
	})
}
