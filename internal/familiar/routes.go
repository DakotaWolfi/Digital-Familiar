package familiar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type peerContact struct {
	Instance, InstanceAddress              string
	Conflict                               bool
	Incoming, Outgoing, Beacon, Callback   int64
	Observed, Verified, Transport, Problem string
}
type routeBook struct {
	mdnsSockets              int
	firewallAt               int64
	firewall                 string
	mu                       sync.Mutex
	peers                    map[string]peerContact
	waiters                  map[string]chan *returnCall
	workers                  map[string]bool
	pending                  map[string]*returnCall
	listener, discoveryIssue string
	discoveryAt              int64
	events                   []StageEvent
}
type StageEvent struct {
	Familiar, Source, Destination, Stage string
	At                                   int64
}

func (b *routeBook) contact(id string) peerContact {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.peers[id]
}
func (b *routeBook) change(id string, fn func(*peerContact)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.peers == nil {
		b.peers = map[string]peerContact{}
	}
	v := b.peers[id]
	fn(&v)
	b.peers[id] = v
}
func (h *Host) recordStage(fid, from, to, stage string) {
	h.routes.mu.Lock()
	defer h.routes.mu.Unlock()
	x := StageEvent{fid, from, to, stage, time.Now().UnixMilli()}
	h.routes.events = append(h.routes.events, x)
	if len(h.routes.events) > 128 {
		h.routes.events = append([]StageEvent(nil), h.routes.events[1:]...)
	}
}
func (h *Host) stages() []StageEvent {
	h.routes.mu.Lock()
	defer h.routes.mu.Unlock()
	return append([]StageEvent(nil), h.routes.events...)
}
func (h *Host) failed(detail string) {
	advice := help(detail)
	var previous string
	h.DB.view(func(d *Durable) { previous = d.LastFailure })
	if previous != advice {
		_ = h.DB.update(func(d *Durable) error { d.LastFailure = advice; return nil })
	}
}
func help(s string) string {
	switch {
	case strings.Contains(s, "identity mismatch") || strings.Contains(s, "authentication") || strings.Contains(s, "403"):
		return "Authentication failed. Check the permanent host ID and the household invitation."
	case strings.Contains(s, "protocol"):
		return "Incompatible protocol. Update the host applications and retry."
	case strings.Contains(s, "slot") || strings.Contains(s, "budget") || strings.Contains(s, "quota") || strings.Contains(s, "reserve"):
		return "Admission limit reached. Inspect destination capacity, reservations and per-familiar limits."
	case strings.Contains(s, "draining") || strings.Contains(s, "evacuating"):
		return "The host is paused for arrivals. Use Resume admissions on the destination."
	case strings.Contains(s, "battery") || strings.Contains(s, "thermal") || strings.Contains(s, "utilisation"):
		return "The destination is under resource pressure. Check its battery, temperature and workload."
	case strings.Contains(s, "pending") || strings.Contains(s, "release") || strings.Contains(s, "confirm"):
		return "Ownership is being reconciled. Keep both hosts running and use Recover transfers."
	default:
		return "Check the phone's Wi-Fi and foreground notification, the listener address and the private-network firewall rule. Test the paired host by IP."
	}
}
func (h *Host) observe(from, remote, listen string) {
	_, port, err := net.SplitHostPort(listen)
	if err != nil {
		if p, e := h.peer(from); e == nil {
			_, port, _ = net.SplitHostPort(p.Address)
		}
	}
	if port == "" {
		port = "47440"
	}
	host, _, e := net.SplitHostPort(remote)
	if e != nil {
		return
	}
	addr := net.JoinHostPort(host, port)
	if validAddress(addr) != nil {
		return
	}
	// The caller has presented its device key and a valid household proof.
	// Treat its observed address as a candidate until pinned status succeeds.
	if len(from) == 64 {
		if _, e := h.peer(from); e != nil {
			_ = h.rememberPeer(Peer{ID: from, Name: "Paired host " + from[:8], Address: addr, Role: "general"})
		}
	}
	h.routes.change(from, func(c *peerContact) { c.Incoming = now(); c.Observed = addr })
}

type networkSample struct {
	Addresses []string
	Multicast *bool
	Interface string
	At        int64
}

func (h *Host) addresses() []string {
	var ips []string
	add := func(addr string) {
		ip := net.ParseIP(strings.Split(addr, "%")[0])
		if ip != nil && !ip.IsLoopback() && !ip.IsUnspecified() && !ip.IsMulticast() && !contains(ips, addr) {
			ips = append(ips, addr)
		}
	}
	if runtime.GOOS == "android" {
		var s networkSample
		b, _ := os.ReadFile(filepath.Join(h.Dir, "network.json"))
		if json.Unmarshal(b, &s) == nil && now()-s.At < 90 {
			for _, a := range s.Addresses {
				add(a)
			}
		}
	}
	links, _ := net.Interfaces()
	for _, link := range links {
		if link.Flags&net.FlagUp == 0 || link.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := link.Addrs()
		for _, a := range as {
			ip, _, _ := net.ParseCIDR(a.String())
			if ip == nil {
				continue
			}
			s := ip.String()
			if ip.IsLinkLocalUnicast() && ip.To4() == nil {
				s += "%" + link.Name
			}
			add(s)
		}
	}
	return ips
}
func (h *Host) defaultIP() string {
	ips := h.addresses()
	for _, s := range ips {
		if ip := net.ParseIP(s); ip != nil && ip.To4() != nil {
			return s
		}
	}
	if len(ips) > 0 {
		return ips[0]
	}
	return "127.0.0.1"
}
func addressAt(s string) (string, error) {
	s = strings.TrimSpace(s)
	if _, err := netip.ParseAddr(strings.Trim(s, "[]")); err == nil {
		s = net.JoinHostPort(strings.Trim(s, "[]"), "47440")
	} else if !strings.Contains(s, ":") {
		s = net.JoinHostPort(s, "47440")
	}
	if e := validAddress(s); e != nil {
		return "", e
	}
	return s, nil
}
func (h *Host) directTest(ctx context.Context, peerID, addr string) (Summary, error) {
	p, e := h.peer(peerID)
	if e != nil {
		return Summary{}, errors.New("select a paired host ID first")
	}
	if addr != "" {
		p.Address, e = addressAt(addr)
		if e != nil {
			return Summary{}, e
		}
	}
	var s Summary
	_, e = h.direct(ctx, p, "status", nil, &s)
	if e != nil {
		return s, fmt.Errorf("%s (%w)", help(e.Error()), e)
	}
	if s.Protocol != Protocol || s.Host.ID != peerID {
		return s, errors.New("incompatible peer identity or protocol")
	}
	s.Host.Address = p.Address
	return s, h.rememberPeer(s.Host)
}

type PeerDiagnostic struct {
	ID, Name, Address, Transport, Advice          string
	Incoming, Outgoing, Advertisement, ReturnPath int64
	Paired, Compatible                            bool
	Authentication, Compatibility                 string
	Slots                                         int
}
type NetworkReport struct {
	LastConnection                                                               int64
	Protocol                                                                     int
	HostID, Name, Runtime, Listener, Advertised, Discovery, LastMigrationFailure string
	Addresses, Warnings                                                          []string
	Peers                                                                        []PeerDiagnostic
	Hosting                                                                      bool
	Available                                                                    int
	AdmissionIssue                                                               string
}

func (h *Host) diagnostics(ctx context.Context, redacted bool) NetworkReport {
	f := h.Fleet(ctx)
	s := h.Summary()
	var cfg Config
	var fail string
	h.DB.view(func(d *Durable) { cfg = d.Config; fail = d.LastFailure })
	h.routes.mu.Lock()
	dis := h.routes.discoveryIssue
	mdns := h.routes.mdnsSockets
	h.routes.mu.Unlock()
	if !cfg.Discover {
		dis = "Multicast disabled by owner"
	} else if dis == "" {
		dis = "Signed LAN beacons enabled"
	}
	if cfg.Discover {
		dis += fmt.Sprintf("; DNS-SD %s, %d multicast sockets", serviceName, mdns)
	}
	r := NetworkReport{Protocol: Protocol, HostID: h.ID, Name: s.Host.Name, Runtime: "running", Listener: h.addr, Addresses: h.addresses(), Advertised: s.Host.Address, Discovery: dis, LastMigrationFailure: fail, Available: s.Available, AdmissionIssue: s.AdmissionIssue, Hosting: !s.Draining && s.AdmissionIssue == "" && s.Available > 0}
	for _, p := range h.peers() {
		c := h.routes.contact(p.ID)
		pd := PeerDiagnostic{ID: p.ID, Name: p.Name, Address: p.Address, Incoming: c.Incoming, Outgoing: c.Outgoing, Advertisement: c.Beacon, ReturnPath: c.Callback, Transport: c.Transport, Paired: true, Slots: -1, Authentication: "Paired, awaiting connection", Compatibility: "Unknown"}
		if v, ok := findHost(f, p.ID); ok {
			pd.Compatible = v.Protocol == Protocol
			pd.Slots = v.Available
			pd.Authentication = "Verified device and household"
			pd.Compatibility = fmt.Sprintf("Protocol %d", v.Protocol)
		} else {
			pd.Advice = help(c.Problem)
		}
		r.LastConnection = max(r.LastConnection, c.Incoming, c.Outgoing)
		r.Peers = append(r.Peers, pd)
	}
	if runtime.GOOS == "windows" {
		r.Warnings = append(r.Warnings, h.windowsPolicy(ctx))
		r.Warnings = append(r.Warnings, "Check the inbound TCP rule for the actual host executable on the Private profile. LocalSubnet scope is sufficient on a home LAN.")
	}
	if runtime.GOOS == "android" {
		var sample networkSample
		b, _ := os.ReadFile(filepath.Join(h.Dir, "network.json"))
		if json.Unmarshal(b, &sample) == nil && sample.Multicast != nil && !*sample.Multicast {
			r.Warnings = append(r.Warnings, "Android Wi-Fi multicast lock unavailable. Use the direct address or the paired return path.")
		}
		r.Warnings = append(r.Warnings, "Keep the host notification enabled and Wi-Fi connected. Guest isolation, a VPN or an OEM battery policy can prevent incoming connections.")
	}
	if ip, _, _ := net.SplitHostPort(r.Advertised); net.ParseIP(ip).IsLoopback() {
		r.Warnings = append(r.Warnings, "The advertised address is loopback. Set the reachable LAN address or use an authenticated return path.")
	}
	if redacted {
		r.HostID = "local"
		r.Name = "local"
		r.Addresses = nil
		r.Listener = portOnly(r.Listener)
		r.Advertised = portOnly(r.Advertised)
		for i := range r.Peers {
			r.Peers[i].ID = "peer-" + strconv.Itoa(i+1)
			r.Peers[i].Name = ""
			r.Peers[i].Address = portOnly(r.Peers[i].Address)
		}
	}
	return r
}

// Report policy categories only. Profile names and interface labels can identify a home.
func (h *Host) windowsPolicy(ctx context.Context) string {
	h.routes.mu.Lock()
	value, fresh := h.routes.firewall, now()-h.routes.firewallAt < 120
	h.routes.mu.Unlock()
	if fresh && value != "" {
		return value
	}
	q, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	output := toolOutput(q, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `$ErrorActionPreference='Stop'; $c=@(Get-NetConnectionProfile | Select-Object -ExpandProperty NetworkCategory -Unique); $f=Get-NetFirewallProfile -Name Private; Write-Output (($c -join ',')+'|'+$f.Enabled+'|'+$f.DefaultInboundAction)`)
	value = "Windows firewall profile information is unavailable to this user."
	fields := strings.Split(strings.TrimSpace(output), "|")
	if len(fields) == 3 {
		valid := true
		for _, v := range strings.Split(fields[0], ",") {
			if !contains([]string{"Public", "Private", "DomainAuthenticated"}, v) {
				valid = false
			}
		}
		if valid && contains([]string{"True", "False"}, fields[1]) && contains([]string{"Block", "Allow", "NotConfigured"}, fields[2]) {
			value = fmt.Sprintf("Active network categories %s. Private firewall enabled %s, default inbound action %s.", fields[0], fields[1], fields[2])
		}
	}
	h.routes.mu.Lock()
	h.routes.firewall = value
	h.routes.firewallAt = now()
	h.routes.mu.Unlock()
	return value
}
func portOnly(s string) string {
	_, p, e := net.SplitHostPort(s)
	if e != nil {
		return ""
	}
	return "port " + p
}

type Destination struct {
	Host               Peer
	Available, Current bool
	Detail             string
	Slots              int
}

func (h *Host) destinationList(ctx context.Context, fid string) []Destination {
	f := h.Fleet(ctx)
	var out []Destination
	for _, s := range f.Online {
		d := Destination{Host: s.Host, Slots: s.Available}
		for _, r := range s.Residents {
			if r.ID == fid {
				d.Current = true
			}
		}
		if d.Current {
			d.Detail = "Current authoritative host"
		} else if e := h.checkDestination(ctx, s.Host, fid, "exploration"); e != nil {
			d.Detail = e.Error()
		} else {
			d.Available = true
			d.Detail = "Available"
		}
		out = append(out, d)
	}
	for _, p := range f.Offline {
		out = append(out, Destination{Host: p, Detail: "Offline or unreachable. Open Network diagnostics and test the address."})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Host.Name < out[j].Host.Name })
	return out
}
