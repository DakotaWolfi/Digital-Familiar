//go:build familiar_demo

package familiar

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Instrumentation exists only in explicitly tagged demo binaries.
func installDemoFaults(h *Host) {
	var mu sync.Mutex
	path := filepath.Join(h.Dir, "demo-fault")
	h.fault = func(point, tx string) error {
		mu.Lock()
		defer mu.Unlock()
		b, e := os.ReadFile(path)
		if e != nil {
			return nil
		}
		p, mode, _ := strings.Cut(strings.TrimSpace(string(b)), " ")
		if p != point {
			return nil
		}
		if e = os.Remove(path); e != nil {
			return e
		}
		if mode == "exit" {
			os.Exit(72)
		}
		return errors.New("simulated lost acknowledgement: " + point)
	}
}
