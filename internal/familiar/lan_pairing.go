package familiar

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const lanPairLifetime = 120

// LAN advertisements carry only the pinned public identity and listening port.
// A name, known peers and the realm key are never sent until owner approval.
type lanAdvertisement struct {
	Identity string
	Port     int
}
type LANDevice struct {
	Identity, Address string
	Until             int64
}
type lanHandshake struct {
	Peer                                 Peer
	Session, Commit, First, Second, Code string
	Expires                              int64
	Approved, Finished                   bool
}
type lanPairState struct {
	mu                     sync.Mutex
	visible, scan, nextTry int64
	devices                map[string]LANDevice
	incoming, outgoing     lanHandshake
	busy                   bool
}
type lanOwnerState struct {
	VisibleUntil, ScanUntil int64
	Devices                 []LANDevice
	Incoming, Outgoing      *lanOwnerCheck
}
type lanOwnerCheck struct {
	Peer, Code string
	Expires    int64
	Approved   bool
}
type lanRequest struct {
	Step, Session, Entropy string
	Card                   Peer `json:",omitempty"`
}
type lanChallenge struct {
	Session, Entropy string
	Expires          int64
}

func privateLANAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	ip := net.ParseIP(strings.SplitN(host, "%", 2)[0])
	return ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLoopback()
}

func lanCommit(client, server, first string) string {
	return digest([]byte("digital-familiar/lan-commit/1\n" + client + "\n" + server + "\n" + first))
}
func lanCode(client, server string, p lanHandshake) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{"digital-familiar/lan-sas/1", client, server, p.Session, p.First, p.Second}, "\n")))
	return fmt.Sprintf("%08d", binary.BigEndian.Uint64(sum[:8])%100000000)
}

func (h *Host) lanAdvertisement() *lanAdvertisement {
	h.lan.mu.Lock()
	defer h.lan.mu.Unlock()
	if now() >= h.lan.visible {
		return nil
	}
	_, port, _ := net.SplitHostPort(h.addr)
	n, _ := strconv.Atoi(port)
	return &lanAdvertisement{h.ID, n}
}

func (h *Host) observeLAN(a lanAdvertisement, src *net.UDPAddr) {
	address := net.JoinHostPort(src.IP.String(), strconv.Itoa(a.Port))
	if src.IP.IsLoopback() || !privateLANAddress(address) || validAddress(address) != nil || !hubIdentifier(a.Identity, 64) || a.Identity == h.ID || h.revokedPeer(a.Identity) {
		return
	}
	h.lan.mu.Lock()
	defer h.lan.mu.Unlock()
	if now() >= h.lan.scan {
		return
	}
	if h.lan.devices == nil {
		h.lan.devices = make(map[string]LANDevice)
	}
	for id, device := range h.lan.devices {
		if device.Until <= now() {
			delete(h.lan.devices, id)
		}
	}
	if len(h.lan.devices) < 24 {
		h.lan.devices[a.Identity] = LANDevice{a.Identity, address, now() + 12}
	}
}

func (h *Host) lanOwnerState() lanOwnerState {
	h.lan.mu.Lock()
	defer h.lan.mu.Unlock()
	state := lanOwnerState{VisibleUntil: h.lan.visible, ScanUntil: h.lan.scan}
	for _, device := range h.lan.devices {
		if device.Until > now() {
			state.Devices = append(state.Devices, device)
		}
	}
	sort.Slice(state.Devices, func(i, j int) bool { return state.Devices[i].Identity < state.Devices[j].Identity })
	if p := h.lan.incoming; p.Expires > now() && p.Code != "" && !p.Finished {
		state.Incoming = &lanOwnerCheck{p.Peer.ID, p.Code, p.Expires, p.Approved}
	}
	if p := h.lan.outgoing; p.Expires > now() && p.Code != "" {
		state.Outgoing = &lanOwnerCheck{p.Peer.ID, p.Code, p.Expires, false}
	}
	return state
}

func (h *Host) lanOwner(ctx context.Context, c Command) (any, error) {
	if c.Via != "" {
		return nil, errors.New("LAN pairing is available only on the local dashboard")
	}
	if c.Value == "request" || c.Value == "finish" {
		return nil, h.lanOutgoing(ctx, c)
	}
	h.lan.mu.Lock()
	switch c.Value {
	case "scan":
		h.lan.scan = now() + lanPairLifetime
	case "visible":
		h.lan.visible = now() + lanPairLifetime
	case "close":
		if h.lan.busy {
			h.lan.mu.Unlock()
			return nil, errors.New("wait for the current pairing step")
		}
		h.lan.visible, h.lan.scan = 0, 0
		h.lan.incoming, h.lan.outgoing = lanHandshake{}, lanHandshake{}
		clear(h.lan.devices)
	case "approve", "reject":
		p := &h.lan.incoming
		if p.Expires <= now() || p.Peer.ID != c.ID || p.Finished || p.Code == "" {
			h.lan.mu.Unlock()
			return nil, errors.New("the pairing request is no longer available")
		}
		if c.Value == "reject" {
			h.lan.incoming = lanHandshake{}
		} else if !secureEqual(c.Text, p.Code) {
			h.lan.mu.Unlock()
			return nil, errors.New("the verification code does not match")
		} else {
			p.Approved = true
		}
	case "":
	default:
		h.lan.mu.Unlock()
		return nil, errors.New("unknown LAN pairing action")
	}
	h.lan.mu.Unlock()
	return h.lanOwnerState(), nil
}

func (h *Host) lanCall(ctx context.Context, p Peer, v lanRequest, out any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	// Use only the freshly discovered private address and the existing pinned
	// TLS transport. A candidate is not eligible for routes or return paths.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+p.Address+"/v1/lan-pair", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	resp, err := h.client(p).Do(req)
	if err != nil {
		return errors.New("the LAN peer is unreachable or its identity changed")
	}
	defer resp.Body.Close()
	return readReply(resp, out)
}

func (h *Host) lanOutgoing(ctx context.Context, c Command) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	h.lan.mu.Lock()
	if h.lan.busy {
		h.lan.mu.Unlock()
		return errors.New("wait for the current pairing step")
	}
	h.lan.busy = true
	device, pending := h.lan.devices[c.ID], h.lan.outgoing
	h.lan.mu.Unlock()
	defer func() { h.lan.mu.Lock(); h.lan.busy = false; h.lan.mu.Unlock() }()
	if c.Value == "request" {
		if pending.Expires > now() || device.Until <= now() || h.revokedPeer(c.ID) || !privateLANAddress(device.Address) {
			return errors.New("start a fresh LAN scan or close the previous pairing request")
		}
		var available bool
		h.DB.view(func(d *Durable) { available = mayJoinLAN(d) })
		if !available {
			return errors.New("only a fresh host can join through LAN pairing; use the existing private invitation workflow otherwise")
		}
		p := lanHandshake{Peer: Peer{ID: device.Identity, Address: device.Address}, First: id() + id()}
		p.Commit = lanCommit(h.ID, p.Peer.ID, p.First)
		var challenge lanChallenge
		if err := h.lanCall(ctx, p.Peer, lanRequest{Step: "commit", Entropy: p.Commit}, &challenge); err != nil {
			return err
		}
		if !hubIdentifier(challenge.Session, 32) || !hubIdentifier(challenge.Entropy, 64) || challenge.Expires <= now() || challenge.Expires > now()+lanPairLifetime+3 {
			return errors.New("invalid LAN pairing challenge")
		}
		p.Session, p.Second, p.Expires = challenge.Session, challenge.Entropy, challenge.Expires
		if err := h.lanCall(ctx, p.Peer, lanRequest{Step: "reveal", Session: p.Session, Entropy: p.First}, nil); err != nil {
			return err
		}
		p.Code = lanCode(h.ID, p.Peer.ID, p)
		h.lan.mu.Lock()
		h.lan.outgoing = p
		h.lan.mu.Unlock()
		return nil
	}
	if pending.Expires <= now() || pending.Peer.ID != c.ID || h.revokedPeer(c.ID) || !secureEqual(pending.Code, c.Text) {
		return errors.New("the verification code does not match or has expired")
	}
	var response joined
	if err := h.lanCall(ctx, pending.Peer, lanRequest{Step: "finish", Session: pending.Session, Entropy: pending.First, Card: h.Card()}, &response); err != nil {
		return err
	}
	if err := h.applyJoin(pending.Peer, response); err != nil {
		return err
	}
	h.lan.mu.Lock()
	h.lan.outgoing = lanHandshake{}
	h.lan.mu.Unlock()
	return nil
}

func mayJoinLAN(d *Durable) bool {
	return d.Global == nil && d.Retirement == nil && !d.BackupHold && !d.UpdateLocked && len(d.Seen)+len(d.Peers)+len(d.Receipts)+len(d.Reservations) == 0
}

func (h *Host) lanWire(w http.ResponseWriter, r *http.Request, identity string) {
	if !privateLANAddress(r.RemoteAddr) || identity == h.ID || h.revokedPeer(identity) || r.Method != http.MethodPost {
		http.Error(w, "LAN pairing unavailable", http.StatusForbidden)
		return
	}
	var request lanRequest
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil || json.Unmarshal(raw, &request) != nil {
		writeReply(w, nil, errors.New("invalid LAN pairing request"))
		return
	}
	response, err := h.acceptLAN(request, identity, r.RemoteAddr)
	writeReply(w, response, err)
}

func (h *Host) acceptLAN(r lanRequest, from, remote string) (any, error) {
	h.lan.mu.Lock()
	defer h.lan.mu.Unlock()
	p := &h.lan.incoming
	if r.Step == "commit" {
		if h.lan.visible <= now() || h.lan.nextTry > now() || p.Expires > now() && !p.Finished || !hubIdentifier(r.Entropy, 64) {
			return nil, errors.New("LAN pairing is closed, busy or temporarily limited")
		}
		h.lan.nextTry = now() + 3
		*p = lanHandshake{Peer: Peer{ID: from}, Session: id(), Commit: r.Entropy, Second: id() + id(), Expires: min(h.lan.visible, now()+lanPairLifetime)}
		return lanChallenge{p.Session, p.Second, p.Expires}, nil
	}
	if p.Expires <= now() || p.Peer.ID != from || !secureEqual(p.Session, r.Session) || !hubIdentifier(r.Entropy, 64) || !secureEqual(p.Commit, lanCommit(from, h.ID, r.Entropy)) {
		return nil, errors.New("invalid or expired LAN pairing request")
	}
	switch r.Step {
	case "reveal":
		p.First = r.Entropy
		p.Code = lanCode(from, h.ID, *p)
		return nil, nil
	case "finish":
		if !p.Approved || p.First != r.Entropy || r.Card.ID != from {
			return nil, errors.New("approve the matching verification code on the other device first")
		}
		_, port, _ := net.SplitHostPort(r.Card.Address)
		host, _, _ := net.SplitHostPort(remote)
		card := Peer{ID: from, Name: bounded(r.Card.Name, 100), Address: net.JoinHostPort(host, port), Role: bounded(r.Card.Role, 32)}
		if validAddress(card.Address) != nil {
			return nil, errors.New("invalid LAN listening port")
		}
		var result joined
		err := h.DB.update(func(d *Durable) error {
			if d.Revoked[from].ID != "" || d.Retirement != nil || d.BackupHold || d.Draining || h.routes.contact(from).Conflict || h.routes.contact(h.ID).Conflict {
				return errors.New("this LAN identity cannot be trusted")
			}
			if p.Finished && d.Peers[from].ID == "" {
				return errors.New("the accepted host is no longer trusted")
			}
			if !p.Finished {
				d.Peers[from] = card
			}
			result = h.joinSnapshot(d, from)
			return nil
		})
		if err != nil {
			return nil, err
		}
		p.Finished = true
		return result, nil
	default:
		return nil, errors.New("unknown LAN pairing step")
	}
}
