package familiar

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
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

func TestHubSyncPreservesLeaseAndDepartureDuringFailures(t *testing.T) {
	h := machine(t, "Travel host", "desktop")
	resident, traveller := born(t, h, "Resident"), born(t, h, "Traveller")
	token, guest, departure := id()+id(), id(), id()
	var mode, requests, renewals, departures atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var request struct {
			Operation string `json:"op"`
			ID        string `json:"id"`
			Serial    uint64 `json:"serial"`
		}
		if r.Header.Get("Authorization") != "Bearer "+token || json.NewDecoder(r.Body).Decode(&request) != nil {
			t.Error("invalid authenticated fixture request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if mode.Load() == 3 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if mode.Load() == 4 {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprintf(w, `{"v":1,"error":%q}`, token)
			return
		}
		var data any
		switch request.Operation {
		case "publish":
			data = map[string]int64{"now": now()}
		case "directory":
			data = hubDirectory{Destinations: []HubDestination{}, Homes: []string{h.ID}}
		case "poll":
			if mode.Load() == 2 {
				fmt.Fprint(w, `{"v":1,"data":{"owned":[]}}`)
				return
			}
			data = hubPoll{Owned: []HubTrip{}, Offers: []HubTrip{{ID: guest, Destination: h.ID, State: "visiting", Epoch: 2}}}
		case "lease":
			renewals.Add(1)
			data = HubTrip{ID: guest, State: "visiting", Epoch: 2, Serial: request.Serial, Now: now(), Lease: now() + 40}
		case "depart":
			departures.Add(1)
			if request.ID != departure {
				t.Error("departure replay changed the journal ID")
			}
			if mode.Load() == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				fmt.Fprint(w, `{"v":1,"error":"hub-unavailable"}`)
				return
			}
			data = HubTrip{ID: departure, Familiar: traveller.ID, Source: h.ID, Epoch: traveller.Epoch, State: "queued"}
		default:
			t.Errorf("unexpected operation %q", request.Operation)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"v": 1, "data": data})
	}))
	defer server.Close()
	h.globalHTTP = server.Client()
	var saved hubLink
	require(t, h.DB.update(func(d *Durable) error {
		state := initHubState(d)
		saved = hubLink{URL: server.URL, Token: token, Household: id(), Realm: realm(d), Accepting: true}
		state.Link = saved
		state.Visits[guest] = hubGuest{Epoch: 2, Serial: 1, Instance: h.instance}
		state.Out[departure] = hubDeparture{Familiar: traveller, Target: id() + id(), Minutes: 15}
		delete(d.Residents, traveller.ID)
		return nil
	}))
	h.globalViewMu.Lock()
	h.globalActivities = map[string]guestActivity{guest: {Trip: HubTrip{ID: guest}, Name: "exploring", Deadline: time.Now().Add(10 * time.Second)}}
	h.globalViewMu.Unlock()
	sync := func() error {
		_, err := h.Do(t.Context(), Command{Action: "global-sync"})
		return err
	}

	_, err := h.Do(t.Context(), Command{Action: "global-directory"})
	require(t, err)
	if status := h.hubStatus(); !status.DirectoryFresh || status.StatusFresh {
		t.Fatalf("destination freshness depends on an unrelated trip poll: %+v", status)
	}

	mode.Store(1)
	if err := sync(); hubProblem(err).Category != "api-unavailable" {
		t.Fatalf("departure error not classified: %v", err)
	}
	status := h.hubStatus()
	if renewals.Load() != 1 || status.GuestActivities[guest] == "paused" ||
		status.LastContact == 0 || status.LastSync != 0 || status.StatusFresh ||
		status.Operations["depart"].HTTP != http.StatusServiceUnavailable || len(status.Journals) != 1 {
		t.Fatalf("departure failure blocked or hid healthy lease renewal: %+v", status)
	}

	mode.Store(2)
	if err := sync(); hubProblem(err).Category != "api" {
		t.Fatalf("accepted an incomplete trip list: %v", err)
	}
	h.DB.view(func(d *Durable) {
		if d.Global.Visits[guest].Serial != 2 || d.Global.Out[departure].Familiar.ID != traveller.ID {
			t.Error("incomplete trip list cleared durable travel custody")
		}
	})
	if status = h.hubStatus(); status.Operations["poll"].LastSuccess == 0 || status.StatusFresh {
		t.Fatalf("incomplete trip list replaced the last successful poll: %+v", status)
	}

	mode.Store(3)
	if err := sync(); hubProblem(err).Category != "rate-limit" {
		t.Fatalf("rate limit not classified: %v", err)
	}
	before := requests.Load()
	if err := sync(); hubProblem(err).Category != "rate-limit" || requests.Load() != before || h.hubStatus().RetryAt == 0 {
		t.Fatalf("request ignored active Retry-After: %v", err)
	}
	h.globalRetryUntil.Store(time.Now().Add(-time.Second).UnixNano())

	mode.Store(4)
	if err := sync(); hubProblem(err).Category != "authentication" {
		t.Fatalf("host authentication failure not classified: %v", err)
	}
	status = h.hubStatus()
	diagnostics, err := json.Marshal(status)
	require(t, err)
	if status.Connection != "authentication" || strings.Contains(string(diagnostics), token) {
		t.Fatal("authentication diagnostics are missing or expose a token")
	}

	mode.Store(0)
	require(t, sync())
	require(t, sync())
	status = h.hubStatus()
	if status.Connection != "connected" || !status.StatusFresh || status.LastSync == 0 || status.Failure != "" ||
		len(status.Journals) != 0 || departures.Load() != 2 || activeCount(traveller.ID, h) != 0 ||
		activeCount(resident.ID, h) != 1 || h.hubLink() != saved {
		t.Fatalf("sync did not recover with the original state and a single journal replay: %+v", status)
	}

	h.globalViewMu.Lock()
	h.globalConnectionAt = time.Now().Add(-hubStatusFreshFor)
	h.globalViewMu.Unlock()
	if stale := h.hubStatus(); stale.Connection != "stale" || stale.StatusFresh || stale.Admission.PublishedAt == 0 {
		t.Fatalf("historical heartbeat was presented as current connectivity: %+v", stale)
	}
}

func TestLegacyHubRateLimitAndOwnershipConflictStayDistinct(t *testing.T) {
	h := machine(t, "Rate-limit fixture", "desktop")
	var requests atomic.Int64
	var legacy atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusConflict)
		if legacy.Load() {
			fmt.Fprint(w, `{"v":1,"error":"rate-limit"}`)
		} else {
			fmt.Fprint(w, `{"v":1,"error":"trip-conflict"}`)
		}
	}))
	defer server.Close()
	h.globalHTTP = server.Client()
	token := id() + id()
	link := hubLink{URL: server.URL, Token: token, Household: id()}
	require(t, h.DB.update(func(d *Durable) error {
		link.Realm = realm(d)
		initHubState(d).Link = link
		return nil
	}))
	call := func() error { _, err := h.globalTravel(t.Context(), Command{Action: "global-directory"}); return err }
	if err := call(); hubProblem(err).Category != "conflict" || h.hubStatus().RetryAt != 0 {
		t.Fatalf("normal ownership conflict was classified as a rate limit: %v", err)
	}
	legacy.Store(true)
	err := call()
	if hubProblem(err).Category != "rate-limit" || h.hubStatus().RetryAt < now()+14 {
		t.Fatalf("legacy rate limit was not respected: %v", err)
	}
	if err := call(); hubProblem(err).Category != "rate-limit" || requests.Load() != 2 {
		t.Fatalf("network request escaped the retry window: %v", err)
	}
	response := httptest.NewRecorder()
	writeReply(response, nil, err)
	if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") == "" ||
		!strings.Contains(response.Body.String(), `"Code":"rate-limit"`) || strings.Contains(response.Body.String(), token) {
		t.Fatalf("wrong local HTTP status or exposed credential: %d", response.Code)
	}
	if hubRetryAfter("900", time.Now()) != 15*time.Minute {
		t.Fatal("explicit server retry duration was shortened")
	}
}
