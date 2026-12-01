package familiar

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestHubTransportErrorsAreClassifiedAndRedacted(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&net.DNSError{Name: "credential-fixture.invalid", Err: "secret"}, "dns"},
		{&net.DNSError{IsTimeout: true}, "dns-timeout"},
		{&tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}, "tls-verification"},
		{x509.SystemRootsError{Err: errors.New("secret")}, "trust-store"},
		{syscall.ECONNREFUSED, "refused"},
		{context.DeadlineExceeded, "timeout"},
		{context.Canceled, "cancelled"},
		{errors.New("secret"), "network"},
	} {
		got := hubNetworkError(fmt.Errorf("secret URL or header: %w", tc.err))
		if got.Category != tc.want || strings.Contains(got.Message, "secret") {
			t.Fatalf("got %+v, want %s and a safe message", got, tc.want)
		}
	}
}

func TestTravelHubProbeNeedsNoCredentials(t *testing.T) {
	for _, tc := range []struct {
		status         int
		body, category string
		ok             bool
	}{
		{200, `{"service":"digital-familiar-travel-hub","protocol":1,"travel_ready":true}`, "ready", true},
		{200, `{"service":"digital-familiar-travel-hub","protocol":2,"travel_ready":true}`, "protocol", false},
		{503, `{"service":"digital-familiar-travel-hub","protocol":1,"travel_ready":false}`, "api-unavailable", false},
		{403, "private-response-fixture", "http", false},
		{200, "private-response-fixture", "api", false},
	} {
		t.Run(tc.category, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/health.php" || r.Header.Get("Authorization") != "" {
					t.Error("connection probe was not an anonymous health check")
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			got := testTravelHub(context.Background(), server.Client(), server.URL)
			if got.OK != tc.ok || got.Category != tc.category || got.HTTP != tc.status ||
				strings.Contains(got.Message, "private-response-fixture") {
				t.Fatalf("unexpected probe result %+v", got)
			}
			untrusted := TestTravelHub(context.Background(), server.URL)
			if untrusted.Category != "tls-verification" {
				t.Fatalf("unexpected result on untrusted TLS: %+v", untrusted)
			}
		})
	}
}

func TestTravelHubAPIErrorRedaction(t *testing.T) {
	token := strings.Repeat("a", 64)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		fmt.Fprintf(w, `{"v":1,"error":%q}`, token)
	}))
	defer server.Close()
	host := Host{globalHTTP: server.Client()}
	err := host.hubPost(context.Background(), hubLink{URL: server.URL}, token, "enroll", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "HTTP 403") || strings.Contains(err.Error(), token) {
		t.Fatalf("unsafe API error %v", err)
	}
}

func TestTravelHubProbeReportsTimeoutAfterHeaders(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	client := server.Client()
	client.Timeout = 500 * time.Millisecond
	got := testTravelHub(context.Background(), client, server.URL)
	if got.Category != "timeout" || got.HTTP != http.StatusOK {
		t.Fatalf("unexpected probe result %+v", got)
	}
}
