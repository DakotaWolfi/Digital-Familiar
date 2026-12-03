package familiar

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"syscall"
	"time"
)

type HubConnection struct {
	OK       bool
	Category string
	Message  string
	HTTP     int
	Protocol int
}

const hubStatusFreshFor = 45 * time.Second
const hubDirectoryFreshFor = 80 * time.Second

func (h *Host) recordHubOperation(operation string, start time.Time, err error) {
	h.globalViewMu.Lock()
	defer h.globalViewMu.Unlock()
	s := &h.globalView
	if s.Operations == nil {
		s.Operations = make(map[string]HubOperationStatus)
	}
	report := s.Operations[operation]
	report.LastAttempt = start.Unix()
	report.Category, report.Message, report.HTTP = "", "", 0
	if err == nil {
		report.LastSuccess, report.HTTP = time.Now().Unix(), http.StatusOK
	} else {
		problem := hubProblem(err)
		report.Category, report.Message, report.HTTP = problem.Category, problem.Message, problem.HTTP
	}
	s.Operations[operation] = report
	if operation == "sync" {
		s.Syncing = false
		s.Failure = report.Message
		s.LastSync = report.LastSuccess
	}
	if operation == "sync" || operation == "enroll" || contains([]string{"request-rejected", "conflict", "reconciliation", "cancelled"}, report.Category) {
		return
	}
	s.Connection = report.Category
	h.globalConnectionAt = time.Now()
	if err == nil {
		s.Connection = "connected"
	}
}

// Neither transport errors, which can include a URL, nor server response bodies
// are suitable for diagnostics. Keep these messages independent of credentials.
func hubNetworkError(err error) HubConnection {
	result := func(category, message string) HubConnection {
		return HubConnection{Category: category, Message: message}
	}
	var dns *net.DNSError
	var verify *tls.CertificateVerificationError
	var authority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalid x509.CertificateInvalidError
	var roots x509.SystemRootsError
	var network net.Error
	switch {
	case errors.As(err, &dns):
		if dns.IsTimeout {
			return result("dns-timeout", "Travel Hub DNS lookup timed out. Check the device network and DNS settings.")
		}
		return result("dns", "Travel Hub hostname could not be resolved. Check the address and device DNS settings.")
	case errors.As(err, &roots):
		return result("trust-store", "No trusted certificate authorities could be loaded. Check the device trust store.")
	case errors.As(err, &authority) && runtime.GOOS == "android" && missingAndroidRoots():
		return result("trust-store", "No Android trusted certificate authorities could be loaded. Restart the Android app and retry.")
	case errors.As(err, &verify), errors.As(err, &authority), errors.As(err, &hostname), errors.As(err, &invalid):
		return result("tls-verification", "Travel Hub TLS certificate verification failed. Check the address, device clock, and server certificate chain.")
	case errors.Is(err, syscall.ECONNREFUSED), runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(10061)):
		return result("refused", "Travel Hub server refused the HTTPS connection. Check the address and port.")
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return result("timeout", "Travel Hub HTTPS request timed out. Check the network and retry.")
	case errors.Is(err, context.Canceled):
		return result("cancelled", "Travel Hub connection test was cancelled.")
	default:
		return result("network", "Travel Hub HTTPS connection failed. Check the device network and HTTPS address.")
	}
}

func missingAndroidRoots() bool {
	pool, err := x509.SystemCertPool()
	return err != nil || pool == nil || len(pool.Subjects()) == 0
}

func (h *Host) hubClient() *http.Client {
	if h.globalHTTP != nil {
		return h.globalHTTP
	}
	return hubEndpointClient
}

// TestTravelHub checks the same HTTPS transport used by enrollment. The health
// endpoint accepts a GET without a household credential or any local state.
func TestTravelHub(ctx context.Context, address string) HubConnection {
	return testTravelHub(ctx, hubEndpointClient, address)
}

func testTravelHub(ctx context.Context, client *http.Client, address string) HubConnection {
	base, err := hubEndpoint(address)
	if err != nil {
		return HubConnection{Category: "address", Message: err.Error()}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health.php", nil)
	if err != nil {
		return HubConnection{Category: "address", Message: "Enter the travel portal HTTPS address."}
	}
	response, err := client.Do(req)
	if err != nil {
		return hubNetworkError(err)
	}
	defer response.Body.Close()
	var health struct {
		Service  string `json:"service"`
		Protocol int    `json:"protocol"`
		Ready    bool   `json:"travel_ready"`
	}
	result := HubConnection{HTTP: response.StatusCode}
	// The production endpoint sends its structured readiness body even on 503.
	body, err := io.ReadAll(io.LimitReader(response.Body, 8193))
	if err != nil {
		result = hubNetworkError(err)
		result.HTTP = response.StatusCode
		return result
	}
	valid := len(body) <= 8192 && json.Unmarshal(body, &health) == nil
	if valid && health.Service == "digital-familiar-travel-hub" {
		result.Protocol = health.Protocol
		if result.Protocol != globalHubVersion {
			result.Category, result.Message = "protocol", "Travel Hub API protocol is incompatible with this app."
			return result
		}
		if response.StatusCode == http.StatusServiceUnavailable || response.StatusCode == http.StatusOK && !health.Ready {
			result.Category, result.Message = "api-unavailable", "HTTPS works. The Travel Hub API is offline or under maintenance."
			return result
		}
		if response.StatusCode == http.StatusOK {
			result.OK, result.Category, result.Message = true, "ready", "Travel Hub HTTPS and API are ready."
			return result
		}
	}
	if response.StatusCode != http.StatusOK {
		result.Category, result.Message = "http", fmt.Sprintf("Travel Hub health request returned HTTP %d.", response.StatusCode)
	} else {
		result.Category, result.Message = "api", "HTTPS works. The server did not return valid Travel Hub health information."
	}
	return result
}
