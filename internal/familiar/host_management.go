package familiar

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"
)

type HostIdentity struct {
	ID, Name, Hostname, Board, Platform, Role, Habitat, Address, Instance string
	Current                                                               int
	NeedsEvacuation                                                       bool
}

type HostRevocation struct {
	ID, Realm, PublicKey, Proof string
	IssuedBy                    string `json:",omitempty"`
	At                          int64
}

type TrustedHost struct {
	Peer
	Identity            HostIdentity
	LastSeen            int64
	Online, Conflicting bool
}

type HostManagement struct {
	Local                                             HostIdentity
	Trusted                                           []TrustedHost
	Revoked                                           []HostRevocation
	Retired, Conflicting, RestorePending, RestoreHeld bool
}

func detectedBoard() string {
	return bounded(strings.TrimSpace(strings.TrimRight(readText("/proc/device-tree/model"), "\x00")), 100)
}

func initialHostConfig(hostname, board, platform string) Config {
	cfg := defaults(hostname)
	cfg.Graphics = "eco"
	if cfg.Name == "" {
		cfg.Name = "Digital Familiar"
	}
	hint := strings.ToLower(hostname)
	model := strings.ToLower(board)
	switch {
	case (strings.Contains(model, "raspberry pi 5") && strings.Contains(hint, "pt35")) || hint == "pt35":
		cfg.Name, cfg.Role, cfg.Habitat = "PT35", "portable", "pt35"
	case strings.Contains(model, "orange pi zero 3w") && strings.Contains(hint, "collar"):
		cfg.Name, cfg.Role, cfg.Habitat = "Collar Pet", "collar", "collar"
	case platform == "android":
		cfg.Role, cfg.Habitat = "portable", "mobile"
	case platform == "windows":
		cfg.Role = "desktop"
	}
	return cfg
}

func validHabitat(s string) bool {
	return contains([]string{"", "standard", "pt35", "collar", "mobile", "printstation", "epaper"}, s)
}

func (h *Host) identity(d *Durable) HostIdentity {
	p := h.card(d)
	return HostIdentity{ID: p.ID, Name: p.Name, Hostname: h.hostname, Board: h.board, Platform: runtime.GOOS + "/" + runtime.GOARCH, Role: p.Role, Habitat: d.Config.Habitat, Address: p.Address, Instance: h.instance, Current: len(d.Residents), NeedsEvacuation: retirementSafe(d) != nil}
}

func (h *Host) setHostIdentity(c Command) error {
	return h.DB.update(func(d *Durable) error {
		cfg := d.Config
		cfg.Name, cfg.Role, cfg.Habitat = strings.TrimSpace(c.Name), c.Value, c.Target
		if err := validateConfig(cfg); err != nil {
			return err
		}
		d.Config = cfg
		return nil
	})
}

func retirementSafe(d *Durable) error {
	if len(d.Residents)+len(d.Out)+len(d.Staged)+len(d.Trips)+len(d.Reservations)+hubPending(d) > 0 {
		return errors.New("evacuate residents, transfer home reservations and settle migration journals first")
	}
	for _, r := range d.Receipts {
		if (r.Phase == "sent" || r.Phase == "committed" || r.Phase == "prepared") && !r.Finalized {
			return errors.New("finish ownership confirmations before retiring this host")
		}
	}
	return nil
}

func (r HostRevocation) payload() []byte {
	values := []any{"familiar-host-retirement-v1", r.ID, r.Realm, r.At}
	if r.IssuedBy != "" {
		values = append(values, r.IssuedBy)
	}
	b, _ := json.Marshal(values)
	return b
}

func (h *Host) retire() (HostRevocation, error) {
	if h.routes.contact(h.ID).Conflict {
		return HostRevocation{}, errors.New("resolve copied host identity before retirement")
	}
	var r HostRevocation
	e := h.DB.update(func(d *Durable) error {
		if d.Retirement != nil {
			r = *d.Retirement
			return nil
		}
		if err := retirementSafe(d); err != nil {
			return err
		}
		r = signRetirement(d, h.ID, "")
		d.Retirement = &r
		d.Draining, d.ResumeOnRestart = true, false
		return nil
	})
	return r, e
}

func validRetirement(realmID string, r HostRevocation) bool {
	if r.Realm != realmID || len(r.ID) != 64 || len(r.PublicKey) != 64 || len(r.Proof) != 128 || r.At <= 0 || r.At > now()+300 {
		return false
	}
	pub, e := hex.DecodeString(r.PublicKey)
	proof, p := hex.DecodeString(r.Proof)
	issuer := r.ID
	if r.IssuedBy != "" {
		issuer = r.IssuedBy
	}
	return e == nil && p == nil && digest(pub) == issuer && ed25519.Verify(pub, r.payload(), proof)
}

func trustedRetirement(d *Durable, local string, r HostRevocation) bool {
	if !validRetirement(realm(d), r) {
		return false
	}
	if r.IssuedBy == "" || r.IssuedBy == local {
		return true
	}
	if former := d.Revoked[r.IssuedBy]; former.ID != "" {
		return r.At <= former.At
	}
	return d.Peers[r.IssuedBy].ID != ""
}

func signRetirement(d *Durable, id, issuer string) HostRevocation {
	key, _ := hex.DecodeString(d.PrivateKey)
	pub := ed25519.PrivateKey(key).Public().(ed25519.PublicKey)
	r := HostRevocation{ID: id, Realm: realm(d), IssuedBy: issuer, PublicKey: hex.EncodeToString(pub), At: now()}
	r.Proof = hex.EncodeToString(ed25519.Sign(key, r.payload()))
	return r
}

func safeRevocationHere(d *Durable, r HostRevocation) bool {
	return !unsettledWith(d, r.ID) && (r.IssuedBy == "" || !knownOwnershipOn(d, r.ID))
}

func knownOwnershipOn(d *Durable, id string) bool {
	if latest := d.HostCards[id]; latest.Current > 0 || latest.NeedsEvacuation {
		return true
	}
	for _, r := range d.Receipts {
		if r.Phase == "sent" && r.Target == id && r.Epoch >= d.Seen[r.Familiar] && d.Residents[r.Familiar].ID == "" && d.Deletions[r.Familiar].Epoch < r.Epoch {
			return true
		}
	}
	return false
}

func (h *Host) pruneOfflineHost(ctx context.Context, c Command) error {
	if c.ID == h.ID || c.Text != "evacuated and stopped "+c.ID {
		return errors.New("confirm that the selected installation was evacuated and permanently stopped")
	}
	p, e := h.peer(c.ID)
	if e != nil {
		return e
	}
	if h.routes.contact(p.ID).Conflict {
		return errors.New("resolve the copied identity first")
	}
	q, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	var s Summary
	if e = h.call(q, p, "status", nil, &s); e == nil {
		return errors.New("host is online; use verified retirement")
	}
	return h.DB.update(func(d *Durable) error {
		if d.Peers[p.ID].ID == "" || unsettledWith(d, p.ID) || knownOwnershipOn(d, p.ID) {
			return errors.New("known residents or migration commitments must be resolved first")
		}
		if len(d.Revoked) >= 512 {
			return errors.New("retirement record limit reached")
		}
		if d.Revoked == nil {
			d.Revoked = map[string]HostRevocation{}
		}
		d.Revoked[p.ID] = signRetirement(d, p.ID, h.ID)
		delete(d.Peers, p.ID)
		delete(d.HostCards, p.ID)
		return nil
	})
}

func unsettledWith(d *Durable, id string) bool {
	for _, tx := range d.Out {
		if tx.Transfer.Target == id {
			return true
		}
	}
	for _, tx := range d.Staged {
		if tx.Source == id {
			return true
		}
	}
	for _, tx := range d.Receipts {
		if !tx.Finalized && tx.Phase != "aborted" && (tx.Source == id || tx.Target == id) {
			return true
		}
	}
	for _, trip := range d.Trips {
		if trip.Destination == id {
			return true
		}
	}
	for _, f := range d.Residents {
		if trip := tripOf(f); trip.Origin == id && (trip.Phase == "Visiting" || trip.Phase == "Interrupted") {
			return true
		}
	}
	return false
}

func (h *Host) learnRetirements(records []HostRevocation) error {
	if len(records) == 0 {
		return nil
	}
	if len(records) > 512 {
		return errors.New("too many retirement records")
	}
	var fresh []HostRevocation
	h.DB.view(func(d *Durable) {
		for _, r := range records {
			if r.ID != h.ID && d.Revoked[r.ID].ID == "" && trustedRetirement(d, h.ID, r) {
				fresh = append(fresh, r)
			}
		}
	})
	if len(fresh) == 0 {
		return nil
	}
	return h.DB.update(func(d *Durable) error {
		if d.Revoked == nil {
			d.Revoked = map[string]HostRevocation{}
		}
		for _, r := range fresh {
			if len(d.Revoked) >= 512 {
				return errors.New("retirement record limit reached")
			}
			if safeRevocationHere(d, r) && trustedRetirement(d, h.ID, r) {
				d.Revoked[r.ID] = r
				delete(d.Peers, r.ID)
				delete(d.HostCards, r.ID)
			}
		}
		return nil
	})
}

func (h *Host) revokeHost(ctx context.Context, c Command) error {
	if c.ID == h.ID || c.Text != "retire "+c.ID {
		return errors.New("confirm retirement of the selected host ID")
	}
	p, e := h.peer(c.ID)
	if e != nil {
		return e
	}
	var blocked bool
	h.DB.view(func(d *Durable) { blocked = unsettledWith(d, p.ID) })
	if blocked {
		return errors.New("settle ownership and return journeys involving this host first")
	}
	var r HostRevocation
	if e = h.call(ctx, p, "retire-host", nil, &r); e != nil {
		return e
	}
	if r.ID != p.ID {
		return errors.New("the retirement proof identifies another device")
	}
	return h.importRetirement(r)
}

func (h *Host) importRetirement(r HostRevocation) error {
	var allowed bool
	h.DB.view(func(d *Durable) { allowed = r.ID != h.ID && trustedRetirement(d, h.ID, r) && safeRevocationHere(d, r) })
	if !allowed {
		return errors.New("invalid retirement proof or unresolved ownership")
	}
	return h.learnRetirements([]HostRevocation{r})
}

func (h *Host) revokedPeer(id string) (blocked bool) {
	h.DB.view(func(d *Durable) { blocked = d.Revoked[id].ID != "" })
	return
}

func (h *Host) hostManagement(ctx context.Context) HostManagement {
	fleet := h.Fleet(ctx)
	var v HostManagement
	h.DB.view(func(d *Durable) {
		v.Local = h.identity(d)
		v.Retired = d.Retirement != nil
		v.RestorePending, v.RestoreHeld = d.PendingIdentity != nil, d.BackupHold
		v.Conflicting = h.routes.contact(h.ID).Conflict
		for _, p := range d.Peers {
			c := h.routes.contact(p.ID)
			info := d.HostCards[p.ID]
			online, found := findHost(fleet, p.ID)
			if found {
				info = online.Identity
			}
			v.Trusted = append(v.Trusted, TrustedHost{p, info, max(c.Incoming, c.Outgoing, infoLastSeen(d, p.ID)), found, c.Conflict})
		}
		for _, r := range d.Revoked {
			v.Revoked = append(v.Revoked, r)
		}
	})
	sort.Slice(v.Trusted, func(i, j int) bool { return v.Trusted[i].Peer.Name < v.Trusted[j].Peer.Name })
	sort.Slice(v.Revoked, func(i, j int) bool { return v.Revoked[i].At > v.Revoked[j].At })
	return v
}

func infoLastSeen(d *Durable, id string) int64 { return d.HostSeen[id] }

func (h *Host) rememberIdentity(s Summary) {
	meta := s.Identity
	if meta.ID != s.Host.ID || meta.ID == h.ID || !validHabitat(meta.Habitat) || len(meta.Board) > 100 || len(meta.Hostname) > 100 || len(meta.Platform) > 40 || len(meta.Instance) > 32 {
		return
	}
	var update bool
	h.DB.view(func(d *Durable) {
		update = d.Revoked[meta.ID].ID == "" && (d.HostCards[meta.ID] != meta || now()-d.HostSeen[meta.ID] >= 300)
	})
	if !update {
		return
	}
	_ = h.DB.update(func(d *Durable) error {
		if d.Revoked[meta.ID].ID != "" || d.Peers[meta.ID].ID == "" {
			return nil
		}
		if d.HostCards == nil {
			d.HostCards = map[string]HostIdentity{}
		}
		if d.HostSeen == nil {
			d.HostSeen = map[string]int64{}
		}
		d.HostCards[meta.ID] = meta
		d.HostSeen[meta.ID] = now()
		return nil
	})
}

func (h *Host) observeInstance(peer, instance, address string) bool {
	if len(instance) != 32 || validAddress(address) != nil {
		return false
	}
	contact := h.routes.contact(peer)
	if contact.Conflict {
		return true
	}
	if peer == h.ID && instance != h.instance {
		h.routes.change(peer, func(c *peerContact) { c.Conflict = true; c.InstanceAddress = address })
		return true
	}
	if contact.Instance != "" && contact.Instance != instance && contact.InstanceAddress != address {
		old := Peer{ID: peer, Address: contact.InstanceAddress}
		ctx, cancel := context.WithTimeout(h.ctx, 650*time.Millisecond)
		defer cancel()
		var response string
		if _, err := h.direct(ctx, old, "host-instance", nil, &response); err == nil && response == contact.Instance {
			h.routes.change(peer, func(c *peerContact) { c.Conflict = true })
			h.goRun(func() {
				ctx, cancel := context.WithTimeout(h.ctx, 4*time.Second)
				defer cancel()
				_, _ = h.direct(ctx, old, "identity-warning", address, nil)
				_, _ = h.direct(ctx, Peer{ID: peer, Address: address}, "identity-warning", old.Address, nil)
			})
			return true
		}
	}
	h.routes.change(peer, func(c *peerContact) { c.Instance, c.InstanceAddress = instance, address })
	return false
}

func (h *Host) verifyConflict(ctx context.Context, addr string) {
	if validAddress(addr) != nil || addr == h.addr {
		return
	}
	var instance string
	if _, e := h.direct(ctx, Peer{ID: h.ID, Address: addr}, "host-instance", nil, &instance); e == nil && instance != h.instance {
		h.observeInstance(h.ID, instance, addr)
	}
}

func initialIdentityFields() (string, string) {
	hostname, _ := os.Hostname()
	return bounded(hostname, 100), detectedBoard()
}

func arrivalAddress(remote, port string) string {
	if host, _, e := net.SplitHostPort(remote); e == nil && port != "" {
		return net.JoinHostPort(host, port)
	}
	return ""
}

// Metadata and retirement still reconcile when a headless host keeps a
// return-path worker open indefinitely and nobody opens its dashboard.
func (h *Host) maintainHostDirectory() {
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	offset := 0
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-tick.C:
			peers := h.peers()
			for range min(8, len(peers)) {
				p := peers[offset%len(peers)]
				offset++
				q, cancel := context.WithTimeout(h.ctx, 1800*time.Millisecond)
				h.reconcileHostDirectory(q, p)
				cancel()
			}
		}
	}
}

func (h *Host) reconcileHostDirectory(ctx context.Context, p Peer) {
	var s Summary
	if e := h.call(ctx, p, "status", nil, &s); e != nil || s.Protocol != Protocol || s.Host.ID != p.ID {
		return
	}
	_ = h.learnRetirements(s.HostRevocations)
	if h.revokedPeer(p.ID) {
		return
	}
	if route := h.routes.contact(p.ID); route.Verified != "" {
		s.Host.Address = route.Verified
	} else {
		s.Host.Address = p.Address
	}
	_ = h.rememberPeer(s.Host)
	h.rememberIdentity(s)
	h.learnBuildingOwners(s.Residents)
}
