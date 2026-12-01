//go:build familiar_demo

package familiar

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Instrumentation exists only in explicitly tagged demo binaries.
func installDemoFaults(h *Host) {
	// The CI Wine host uses a test-only trust pool. This source is excluded
	// from release binaries, and the fixture still verifies TLS normally.
	if path := os.Getenv("FAMILIAR_DEMO_HUB_CA"); path != "" {
		if pem, err := os.ReadFile(path); err == nil {
			roots := x509.NewCertPool()
			if roots.AppendCertsFromPEM(pem) {
				transport := http.DefaultTransport.(*http.Transport).Clone()
				transport.TLSClientConfig = &tls.Config{RootCAs: roots}
				client := *hubEndpointClient
				client.Transport = transport
				h.globalHTTP = &client
			}
		}
	}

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
