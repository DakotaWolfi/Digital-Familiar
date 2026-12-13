package familiar

import (
	"bytes"
	legal "collar.pet/familiar"
	"collar.pet/familiar/internal/update"
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Host struct {
	globalMu                  sync.Mutex
	globalViewMu              sync.RWMutex
	globalActivities          map[string]guestActivity
	globalView                HubStatus
	globalConnectionAt        time.Time
	globalHTTP                *http.Client
	globalRetryUntil          atomic.Int64
	instance, hostname, board string
	displayLock               sync.Mutex
	displays                  []DisplayInfo
	identifyDisplays          int64
	desktopHolds              sync.Map
	screenCaptureSeen         atomic.Int64
	inferenceStats            sync.Map
	minds                     mindQueue
	updater                   *update.Manager
	updateMu                  sync.Mutex
	stopMu                    sync.Mutex
	localStop                 chan struct{}
	applicationAction         string
	stopPreparing             atomic.Bool
	stopRequested             atomic.Bool
	upgradeHooks              UpgradeHooks
	routes                    routeBook
	lan                       lanPairState
	DB                        *Store
	ID, Dir                   string
	Probe                     *Probe
	cert                      tls.Certificate
	addr, admin               string
	ctx                       context.Context
	cancel                    context.CancelFunc
	wg                        sync.WaitGroup
	wire, local               *http.Server
	busyMu                    sync.Mutex
	busy                      int
	activeJobs                sync.Map
	fault                     func(string, string) error // test transport fault boundary
}
type LocalEndpoint struct{ URL, Token string }
type reply struct {
	Data  json.RawMessage
	Error string
	Code  string `json:",omitempty"`
}

func decode(r io.Reader, v any) error { return json.NewDecoder(r).Decode(v) }
func validAddress(a string) error {
	h, p, e := net.SplitHostPort(a)
	port, pe := strconv.Atoi(p)
	if e != nil || pe != nil || port < 1 || port > 65535 || h == "" || strings.ContainsAny(h, "/\\?#@ \t\r\n") {
		return errors.New("address must be host:port")
	}
	return nil
}
func signature(k, path, from, to string, b []byte) string {
	m := hmac.New(sha256.New, []byte(k))
	fmt.Fprintf(m, "familiar-v1\n%s\n%s\n%s\n", path, from, to)
	m.Write(b)
	return hex.EncodeToString(m.Sum(nil))
}
func secureEqual(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
func publicID(c *x509.Certificate) string {
	key, ok := c.PublicKey.(ed25519.PublicKey)
	if !ok {
		return ""
	}
	return digest(key)
}
func makeCert(key ed25519.PrivateKey) (tls.Certificate, error) {
	n, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return tls.Certificate{}, e
	}
	t := &x509.Certificate{SerialNumber: n, Subject: pkix.Name{CommonName: "Digital Familiar"}, NotBefore: time.Unix(0, 0), NotAfter: time.Date(2120, 1, 1, 0, 0, 0, 0, time.UTC), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, t, t, key.Public(), key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, e
}
func Start(dir, listen, admin string, ui http.Handler) (*Host, error) {
	return startHost(dir, listen, admin, ui, true)
}

func startHost(dir, listen, admin string, ui http.Handler, automaticMaintenance bool) (*Host, error) {
	s, e := Open(dir)
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	k, _ := hex.DecodeString(s.data.PrivateKey)
	key := ed25519.PrivateKey(k)
	cert, e := makeCert(key)
	if e != nil {
		return nil, e
	}
	ctx, cancel := context.WithCancel(context.Background())
	hostname, board := initialIdentityFields()
	h := &Host{instance: id(), hostname: hostname, board: board, DB: s, ID: digest(key.Public().(ed25519.PublicKey)), Dir: dir, Probe: newProbe(dir), cert: cert, ctx: ctx, cancel: cancel}
	h.updater = update.New(dir, legal.Version())
	installDemoFaults(h)
	// Only pre-decision transfers can roll back after a crash.
	if !s.data.UpdateLocked && (len(s.data.Out) > 0 || s.data.ResumeOnRestart) {
		if e = s.update(func(d *Durable) error {
			if d.ResumeOnRestart {
				d.Draining = false
				d.ResumeOnRestart = false
			}
			for tx, o := range d.Out {
				if o.Phase == "offering" {
					rollback(d, tx, o)
				}
			}
			return nil
		}); e != nil {
			cancel()
			return nil, e
		}
	}
	l, e := net.Listen("tcp", listen)
	if e != nil {
		cancel()
		return nil, e
	}
	defer func() {
		if !ok {
			l.Close()
		}
	}()
	h.addr = l.Addr().String()
	a, e := listenLocal(dir, admin, s.data.Token)
	if e != nil {
		cancel()
		return nil, e
	}
	if !a.Addr().(*net.TCPAddr).IP.IsLoopback() {
		a.Close()
		cancel()
		return nil, errors.New("control listener must be loopback")
	}
	h.admin = "http://" + a.Addr().String()
	ep, _ := json.Marshal(LocalEndpoint{h.admin, s.data.Token})
	if e = atomicWrite(filepath.Join(dir, "control.json"), ep); e != nil {
		a.Close()
		cancel()
		return nil, e
	}
	baseContext := func(net.Listener) context.Context { return h.ctx }
	h.wire = &http.Server{BaseContext: baseContext, Handler: http.HandlerFunc(h.handleWire), ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 12 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192}
	mux := http.NewServeMux()
	mux.HandleFunc("/local", h.handleLocal)
	if ui != nil {
		mux.Handle("/", ui)
	}
	h.local = &http.Server{BaseContext: baseContext, Handler: mux, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 12 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192}
	tlsListener := tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{cert}, ClientAuth: tls.RequireAnyClientCert, MinVersion: tls.VersionTLS13})
	h.goRun(func() { _ = h.wire.Serve(tlsListener) })
	h.goRun(func() { _ = h.local.Serve(a) })
	if automaticMaintenance {
		h.goRun(h.maintenance)
	}
	h.goRun(func() { h.updater.Run(h.ctx) })
	h.goRun(h.discovery)
	h.goRun(h.mdns)
	h.goRun(h.maintainRoutes)
	h.goRun(h.maintainHostDirectory)
	h.goRun(h.maintainGlobalTravel)
	h.goRun(h.Probe.accelerators)
	ok = true
	return h, nil
}
func (h *Host) goRun(f func())    { h.wg.Add(1); go func() { defer h.wg.Done(); f() }() }
func (h *Host) Listening() string { return h.addr }
func (h *Host) Close() {
	h.cancel()
	ctx, c := context.WithTimeout(context.Background(), 5*time.Second)
	defer c()
	h.local.Shutdown(ctx)
	h.wire.Shutdown(ctx)
	h.local.Close()
	h.wire.Close()
	h.wg.Wait()
	h.DB.Close()
}
func (h *Host) card(d *Durable) Peer {
	a := d.Config.Advertise
	if a == "" {
		a = h.addr
		host, p, _ := net.SplitHostPort(a)
		if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
			a = net.JoinHostPort(h.defaultIP(), p)
		}
	}
	return Peer{h.ID, d.Config.Name, a, d.Config.Role}
}
func (h *Host) Card() (p Peer) { h.DB.view(func(d *Durable) { p = h.card(d) }); return }
func (h *Host) peer(id string) (Peer, error) {
	if id == h.ID {
		return h.Card(), nil
	}
	var p Peer
	h.DB.view(func(d *Durable) { p = d.Peers[id] })
	if p.ID == "" {
		return p, errors.New("unknown host " + id)
	}
	return p, nil
}
func (h *Host) peers() []Peer {
	var a []Peer
	h.DB.view(func(d *Durable) {
		for _, p := range d.Peers {
			a = append(a, p)
		}
	})
	sort.Slice(a, func(i, j int) bool { return a[i].ID < a[j].ID })
	return a
}
func (h *Host) rememberPeer(p Peer) error {
	if len(p.ID) != 64 || p.ID == h.ID || validAddress(p.Address) != nil {
		return errors.New("invalid peer card")
	}
	old, _ := h.peer(p.ID)
	if old == p {
		return nil
	}
	return h.DB.update(func(d *Durable) error {
		if d.Revoked[p.ID].ID != "" {
			return errors.New("trusted host was retired")
		}
		d.Peers[p.ID] = p
		return nil
	})
}
func (h *Host) client(p Peer) *http.Client {
	dialTimeout := 1200 * time.Millisecond
	if c := h.routes.contact(p.ID); c.Callback > 0 && now()-c.Callback < 25 {
		dialTimeout = 400 * time.Millisecond
	}
	t := &http.Transport{DisableKeepAlives: true, TLSHandshakeTimeout: 2 * time.Second, DialContext: (&net.Dialer{Timeout: dialTimeout}).DialContext,
		TLSClientConfig: &tls.Config{Certificates: []tls.Certificate{h.cert}, MinVersion: tls.VersionTLS13,
			// Identities are pinned Ed25519 keys, independent of DNS and public CAs.
			InsecureSkipVerify: true, VerifyConnection: func(c tls.ConnectionState) error {
				if len(c.PeerCertificates) != 1 || !secureEqual(publicID(c.PeerCertificates[0]), p.ID) {
					return errors.New("peer identity mismatch")
				}
				return nil
			}}}
	return &http.Client{Transport: t, Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func (h *Host) call(ctx context.Context, p Peer, path string, in, out any) error {
	if h.revokedPeer(p.ID) {
		return errors.New("trusted host was retired")
	}
	if h.routes.contact(p.ID).Conflict {
		return errors.New("duplicate host identity quarantined")
	}

	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	c := h.routes.contact(p.ID)
	addresses := []string{}
	for _, a := range []string{c.Verified, c.Observed, p.Address} {
		if a != "" && !contains(addresses, a) {
			addresses = append(addresses, a)
		}
	}
	var last error
	// A request that may have reached the peer is never replayed on another route.
	for _, a := range addresses {
		test := p
		test.Address = a
		attempt := ctx
		// Reserve time to try the already authenticated return path on a filtered LAN.
		if c.Callback > 0 && now()-c.Callback < 25 && c.Transport == "authenticated return path" && path != "join" {
			return h.reverse(ctx, p, path, in, out)
		}
		sent, e := h.direct(attempt, test, path, in, out)
		if e == nil {
			return nil
		}
		last = e
		if sent || ctx.Err() != nil {
			return e
		}
	}
	if path != "join" && c.Callback > 0 && now()-c.Callback <= 25 {
		e := h.reverse(ctx, p, path, in, out)
		if e == nil {
			h.routes.change(p.ID, func(c *peerContact) { c.Outgoing = now(); c.Transport = "authenticated return path"; c.Problem = "" })
		}
		return e
	}
	if last == nil {
		last = errors.New("no address for paired host")
	}
	return last
}
func (h *Host) direct(ctx context.Context, p Peer, path string, in, out any) (bool, error) {
	if e := validAddress(p.Address); e != nil {
		return false, e
	}
	b, e := json.Marshal(in)
	if e != nil {
		return false, e
	}
	if len(b) > maxWire {
		return false, errors.New("request too large")
	}
	target := url.URL{Scheme: "https", Host: p.Address, Path: "/v1/" + path}
	var sent atomic.Bool
	trace := &httptrace.ClientTrace{WroteHeaders: func() { sent.Store(true) }}
	req, e := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), "POST", target.String(), bytes.NewReader(b))
	if e != nil {
		return false, e
	}
	var key string
	h.DB.view(func(d *Durable) { key = d.RealmKey })
	req.Header.Set("X-Familiar-Proof", signature(key, path, h.ID, p.ID, b))
	_, port, _ := net.SplitHostPort(h.addr)
	req.Header.Set("X-Familiar-Port", port)
	req.Header.Set("X-Familiar-Instance", h.instance)
	res, e := h.client(p).Do(req)
	if e != nil {
		h.routes.change(p.ID, func(c *peerContact) { c.Problem = help(e.Error()) })
		return sent.Load(), e
	}
	defer res.Body.Close()
	if !identityReadPath(path) && h.observeInstance(p.ID, res.Header.Get("X-Familiar-Instance"), p.Address) {
		return true, errors.New("duplicate host identity or changed endpoint under validation")
	}
	if res.StatusCode == 403 {
		return true, errors.New("peer authentication failed (403)")
	}
	e = readReply(res, out)
	if e == nil && path != "join" {
		h.routes.change(p.ID, func(c *peerContact) {
			c.Outgoing = now()
			c.Verified = p.Address
			c.Transport = "direct TLS"
			c.Problem = ""
		})
	}
	return true, e
}
func readReply(res *http.Response, out any) error {
	var a reply
	if e := decode(io.LimitReader(res.Body, maxWire+1), &a); e != nil {
		return e
	}
	if a.Error != "" {
		return errors.New(a.Error)
	}
	if res.StatusCode != 200 {
		return errors.New(res.Status)
	}
	if out != nil {
		return json.Unmarshal(a.Data, out)
	}
	return nil
}
func writeReply(w http.ResponseWriter, v any, e error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if e != nil {
		status, code := http.StatusConflict, ""
		var rate hubRateLimited
		var busy hubBusyError
		var operation hubOperationError
		switch {
		case errors.As(e, &rate):
			status, code = http.StatusTooManyRequests, "rate-limit"
			w.Header().Set("Retry-After", rate.until.UTC().Format(http.TimeFormat))
		case errors.As(e, &busy):
			code = "hub-busy"
		case errors.As(e, &operation) && operation.Code == http.StatusConflict:
			code = "travel-conflict"
		}
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(reply{Error: e.Error(), Code: code})
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		writeReply(w, nil, err)
		return
	}
	json.NewEncoder(w).Encode(reply{Data: b})
}
func readRequest(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	if r.Method != "POST" {
		return nil, errors.New("expected POST")
	}
	return io.ReadAll(http.MaxBytesReader(w, r.Body, maxWire))
}
func localRequestOrigin(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	if site != "" && site != "same-origin" {
		return false
	}
	switch r.Header.Get("Origin") {
	case "", "http://" + r.Host:
		return true
	case "null":
		// Older open dashboard tabs can suppress Origin via their referrer policy.
		return r.Method == http.MethodPost && site == "same-origin" && r.Header.Get("Sec-Fetch-Mode") == "same-origin"
	default:
		return false
	}
}

func localDenial(w http.ResponseWriter, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(reply{Code: code, Error: message})
}

func (h *Host) handleLocal(w http.ResponseWriter, r *http.Request) {
	var token string
	h.DB.view(func(d *Durable) { token = d.Token })
	if !localRequestOrigin(r) {
		localDenial(w, "local-origin", "The dashboard request origin was denied. Open the dashboard directly from Digital Familiar.")
		return
	}
	if !secureEqual(r.Header.Get("Authorization"), "Bearer "+token) {
		localDenial(w, "local-token", "Local dashboard authorization was denied. Reopen the dashboard from the Familiar application.")
		return
	}
	b, e := readRequest(w, r)
	var cmd Command
	if e == nil {
		e = json.Unmarshal(b, &cmd)
	}
	if e != nil {
		writeReply(w, nil, e)
		return
	}
	var v any
	var stopped func()
	switch {
	case h.stopRequested.Load() && !contains([]string{"status", "local-lifecycle"}, cmd.Action):
		e = errors.New("the runtime is shutting down")
	case cmd.Action == "lan-pair":
		v, e = h.lanOwner(r.Context(), cmd)
	case cmd.Action == "print-integration" && cmd.Via == "":
		v, e = h.printIntegration(cmd)
	case cmd.Action == "local-art-preview" && cmd.Via == "":
		v, e = h.artPreview(r.Context(), cmd)
	case cmd.Action == "local-art-inference-models" && cmd.Via == "":
		v, e = h.artworkInferenceModels(r.Context())
	case cmd.Action == "local-art-inference-settings" && cmd.Via == "":
		v, e = h.artworkInferenceConfig(cmd)
	case cmd.Action == "local-canvas-settings" && cmd.Via == "":
		v, e = h.canvasConfig(cmd)
	case cmd.Action == "local-screen-sample" && cmd.Via == "":
		v, e = h.screenSample(cmd)
	case cmd.Action == "local-desktop-renderer":
		v = h.desktopReport()
	case cmd.Action == "local-lifecycle":
		v = h.lifecycle()
	case cmd.Action == "local-application":
		stopped, e = h.prepareApplicationAction(cmd)
	case cmd.Action == "local-stop":
		v, stopped, e = h.prepareLocalStop(r.Context(), cmd)
	case cmd.Action == "about" || strings.HasPrefix(cmd.Action, "update-"):
		v, e = h.updateCommand(cmd)
	default:
		v, e = h.Do(r.Context(), cmd)
	}
	writeReply(w, v, e)
	// Close waits for this handler, so the owner receives the evacuation report.
	if stopped != nil {
		stopped()
	}
}
func identityReadPath(path string) bool {
	return path == "host-instance" || path == "identity-warning" || path == "host-recovery-witness"
}

func (h *Host) handleWire(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || len(r.TLS.PeerCertificates) != 1 {
		http.Error(w, "device credential required", 403)
		return
	}
	from := publicID(r.TLS.PeerCertificates[0])
	if from == "" {
		http.Error(w, "unknown credential", 403)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/v1/")
	if h.stopRequested.Load() && path != "status" && !identityReadPath(path) {
		writeReply(w, nil, errors.New("the runtime is shutting down"))
		return
	}
	if path == "lan-pair" {
		h.lanWire(w, r, from)
		return
	}
	b, e := readRequest(w, r)
	if e != nil {
		writeReply(w, nil, e)
		return
	}
	var key string
	h.DB.view(func(d *Durable) { key = d.RealmKey })
	if path != "join" && !secureEqual(r.Header.Get("X-Familiar-Proof"), signature(key, path, from, h.ID, b)) {
		http.Error(w, "owner authentication failed", 403)
		return
	}
	if path != "join" && path != "host-recovery-witness" && h.revokedPeer(from) {
		http.Error(w, "trusted host was retired", 403)
		return
	}
	w.Header().Set("X-Familiar-Instance", h.instance)
	if path != "join" && !identityReadPath(path) && h.observeInstance(from, r.Header.Get("X-Familiar-Instance"), arrivalAddress(r.RemoteAddr, r.Header.Get("X-Familiar-Port"))) {
		writeReply(w, nil, errors.New("duplicate host identity or changed endpoint under validation"))
		return
	}
	if path != "join" && !identityReadPath(path) {
		listen := ""
		if port := r.Header.Get("X-Familiar-Port"); port != "" {
			listen = net.JoinHostPort("localhost", port)
		}
		h.observe(from, r.RemoteAddr, listen)
	}
	v, e := h.dispatch(r.Context(), from, path, b)
	if path == "join" && e == nil {
		h.observe(from, r.RemoteAddr, "")
	}
	writeReply(w, v, e)
}
func (h *Host) dispatch(ctx context.Context, from, path string, b []byte) (any, error) {
	var v any
	var e error
	if path != "host-recovery-witness" && h.revokedPeer(from) {
		return nil, errors.New("trusted host was retired")
	}
	if path != "status" && !identityReadPath(path) && path != "retire-host" {
		if h.routes.contact(h.ID).Conflict || h.routes.contact(from).Conflict {
			return nil, errors.New("duplicate host identity quarantined")
		}
		var retired bool
		h.DB.view(func(d *Durable) { retired = d.Retirement != nil || d.BackupHold })
		if retired {
			return nil, errors.New("this host is retired")
		}
	}
	switch path {
	case "host-recovery-witness":
		return h.recoveryWitness(from)
	case "host-instance":
		v = h.instance
	case "identity-warning":
		if _, err := h.peer(from); err != nil {
			return nil, err
		}
		var addr string
		if json.Unmarshal(b, &addr) == nil {
			h.verifyConflict(ctx, addr)
		}
	case "retire-host":
		if _, err := h.peer(from); err != nil {
			return nil, err
		}
		return h.retire()
	case "poll":
		return h.receivePoll(ctx, from, b)
	case "join":
		var j joinRequest
		if e = json.Unmarshal(b, &j); e == nil {
			v, e = h.acceptJoin(from, j)
		}
	case "status":
		s := h.Summary()
		stripPixelSummary(&s)
		v = s
	case "control":
		var c Command
		if e = json.Unmarshal(b, &c); e == nil {
			if !remoteAction(c.Action) || c.Via != "" {
				e = errors.New("unsupported remote owner operation")
			} else {
				v, e = h.Do(ctx, c)
				v = peerResult(v)
			}
		}
	case "deleted":
		var marker Deletion
		if e = json.Unmarshal(b, &marker); e == nil {
			e = h.learnDeletions([]Deletion{marker})
		}
	case "admit":
		var c Command
		if e = json.Unmarshal(b, &c); e == nil {
			e = h.admission(c.ID, c.Reason)
		}
		if e == nil && c.Reason == expeditionDeparture {
			p, err := h.peer(from)
			var source Summary
			if err != nil || h.call(ctx, p, "status", nil, &source) != nil || source.Protocol != Protocol || source.Host.ID != from {
				e = errors.New("the expedition return route is unavailable")
			}
		}
	case "prepare":
		var t Transfer
		if e = json.Unmarshal(b, &t); e == nil {
			h.recordStage(t.Familiar.ID, from, h.ID, "Validating state")
			e = h.stage(from, t)
		}
	case "finish", "closed":
		var tx string
		if e = json.Unmarshal(b, &tx); e == nil {
			if path == "finish" {
				e = h.finishIncoming(from, tx)
			} else {
				v = h.closed(tx)
			}
		}
	case "commit", "abort":
		var tx string
		if e = json.Unmarshal(b, &tx); e == nil {
			e = h.decide(from, tx, path == "commit")
		}
	case "owner":
		var c Command
		if e = json.Unmarshal(b, &c); e == nil {
			if c.Action == "world" && (strings.HasPrefix(c.Value, "pixel-") || strings.HasPrefix(c.Value, "pigment-") || c.Value == "desktop-supply" || strings.HasPrefix(c.Value, "house-") || c.Value == "house" || strings.HasPrefix(c.Value, "cleanup")) {
				e = errors.New("manage image fragments on their local host")
			} else {
				v, e = h.onResident(ctx, c)
				v = peerResult(v)
			}
		}
	case "reserve", "unreserve":
		var fid string
		if e = json.Unmarshal(b, &fid); e == nil {
			e = h.reserve(fid, path == "reserve")
		}
	case "infer":
		var req inferenceRequest
		if e = json.Unmarshal(b, &req); e == nil {
			req.Model = ""
			if req.Context != nil {
				req.Context.Memories, req.Context.Recent = nil, nil
			}
			v, e = h.serveInference(ctx, req, true)
		}
	default:
		e = errors.New("unsupported protocol operation")
	}
	return v, e
}

type joinRequest struct {
	Code string
	Host Peer
}
type joined struct {
	Revoked []HostRevocation `json:",omitempty"`
	Key     string
	Peers   []Peer
}

func (h *Host) invite() (Invite, error) {
	var i Invite
	e := h.DB.update(func(d *Durable) error {
		i = Invite{Host: h.card(d), Code: id() + id(), Expires: now() + 600, Owner: realm(d)}
		d.InviteCode = digest([]byte(i.Code))
		d.InvitePeer = ""
		d.InviteUntil = i.Expires
		return nil
	})
	return i, e
}
func (h *Host) acceptJoin(from string, j joinRequest) (joined, error) {
	var a joined
	e := h.DB.update(func(d *Durable) error {
		if !secureEqual(d.InviteCode, digest([]byte(j.Code))) || d.InviteUntil < now() || (d.InvitePeer != "" && d.InvitePeer != from) || from != j.Host.ID || validAddress(j.Host.Address) != nil {
			return errors.New("invalid, expired or used invitation")
		}
		if d.Revoked[from].ID != "" || d.Retirement != nil || d.BackupHold {
			return errors.New("retired device identities cannot pair")
		}
		d.InvitePeer = from
		d.Peers[from] = j.Host
		a = h.joinSnapshot(d, from)
		return nil
	})
	return a, e
}
func (h *Host) joinSnapshot(d *Durable, from string) joined {
	a := joined{Key: d.RealmKey, Peers: []Peer{h.card(d)}}
	for _, r := range d.Revoked {
		a.Revoked = append(a.Revoked, r)
	}
	for _, p := range d.Peers {
		if p.ID != from {
			a.Peers = append(a.Peers, p)
		}
	}
	return a
}

func containsPeer(peers []Peer, id string) bool {
	for _, p := range peers {
		if p.ID == id {
			return true
		}
	}
	return false
}

func (h *Host) join(ctx context.Context, i *Invite) error {
	if i == nil || len(i.Code) != 64 || i.Host.ID == h.ID {
		return errors.New("invalid invitation")
	}
	var occupied bool
	h.DB.view(func(d *Durable) {
		occupied = realm(d) != i.Owner && (d.Global != nil || len(d.Seen)+len(d.Peers)+len(d.Receipts)+len(d.Reservations) > 0)
	})
	if occupied {
		return errors.New("only a fresh host can join another owner")
	}
	var a joined
	if e := h.call(ctx, i.Host, "join", joinRequest{i.Code, h.Card()}, &a); e != nil {
		return e
	}
	if len(a.Key) != 64 || digest([]byte(a.Key)) != i.Owner {
		return errors.New("invalid enrollment response")
	}
	return h.applyJoin(i.Host, a)
}

func (h *Host) applyJoin(host Peer, a joined) error {
	if !hubIdentifier(a.Key, 64) || !containsPeer(a.Peers, host.ID) {
		return errors.New("invalid enrollment response")
	}
	return h.DB.update(func(d *Durable) error {
		if d.RealmKey != a.Key && (d.Global != nil || len(d.Seen)+len(d.Peers)+len(d.Receipts)+len(d.Reservations) > 0) {
			return errors.New("only a fresh host can join a different owner")
		}
		d.RealmKey = a.Key
		for _, r := range a.Revoked {
			if r.ID != h.ID && (validRetirement(realm(d), r) && (r.IssuedBy == "" || containsPeer(a.Peers, r.IssuedBy))) && safeRevocationHere(d, r) {
				if d.Revoked == nil {
					d.Revoked = map[string]HostRevocation{}
				}
				d.Revoked[r.ID] = r
				delete(d.Peers, r.ID)
			}
		}
		for _, p := range a.Peers {
			if p.ID != h.ID && d.Revoked[p.ID].ID == "" && validAddress(p.Address) == nil {
				if p.ID == host.ID {
					p.Address = host.Address
				}
				d.Peers[p.ID] = p
			}
		}
		return nil
	})
}
func Endpoint(dir string) (LocalEndpoint, error) {
	b, e := os.ReadFile(filepath.Join(dir, "control.json"))
	var p LocalEndpoint
	if e == nil {
		e = json.Unmarshal(b, &p)
	}
	return p, e
}

func listenLocal(dir, address, token string) (net.Listener, error) {
	host, port, _ := net.SplitHostPort(address)
	if port == "0" && net.ParseIP(host).IsLoopback() {
		// Browser tabs retain their origin and session credentials across a
		// runtime restart. Prefer the previous port for this state directory.
		if previous, err := Endpoint(dir); err == nil && secureEqual(previous.Token, token) {
			previousHost, previousPort, err := net.SplitHostPort(strings.TrimPrefix(previous.URL, "http://"))
			if err == nil && previousHost == host && previousPort != "0" &&
				previous.URL == "http://"+net.JoinHostPort(host, previousPort) {
				if listener, err := net.Listen("tcp", net.JoinHostPort(host, previousPort)); err == nil {
					return listener, nil
				}
			}
		}
	}
	return net.Listen("tcp", address)
}

func Control(ctx context.Context, ep LocalEndpoint, c Command, out any) error {
	u, e := url.Parse(ep.URL)
	if e != nil || u.Scheme != "http" || !net.ParseIP(u.Hostname()).IsLoopback() {
		return errors.New("invalid local control endpoint")
	}
	b, e := json.Marshal(c)
	if e != nil {
		return e
	}
	r, e := http.NewRequestWithContext(ctx, "POST", ep.URL+"/local", bytes.NewReader(b))
	if e != nil {
		return e
	}
	r.Header.Set("Authorization", "Bearer "+ep.Token)
	res, e := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(r)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	return readReply(res, out)
}
func convert(v, out any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, out)
}
