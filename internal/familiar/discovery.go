package familiar

import (
	"encoding/json"
	"net"
	"time"
)

type beacon struct {
	Peer  Peer
	At    int64
	Proof string
}

func (h *Host) beaconState(s string) {
	h.routes.mu.Lock()
	h.routes.discoveryIssue = s
	h.routes.mu.Unlock()
}
func (h *Host) discovery() {
	for h.ctx.Err() == nil {
		h.listenBeacons()
		select {
		case <-h.ctx.Done():
			return
		case <-time.After(4 * time.Second):
		}
	}
}
func (h *Host) listenBeacons() {
	group := &net.UDPAddr{IP: net.IPv4(239, 255, 47, 41), Port: 47441}
	listener, e := net.ListenMulticastUDP("udp4", nil, group)
	if e != nil {
		h.beaconState("Multicast listener unavailable. Authenticated direct and return paths remain available.")
		return
	}
	defer listener.Close()
	send, e := net.DialUDP("udp4", nil, group)
	if e != nil {
		h.beaconState("No multicast route. Check Wi-Fi or use a direct connection.")
		return
	}
	defer send.Close()
	h.beaconState("IPv4 signed beacons on 239.255.47.41 UDP 47441")
	buf := make([]byte, 2048)
	var next, nextLAN time.Time
	start := time.Now()
	for h.ctx.Err() == nil && time.Since(start) < time.Minute {
		var cfg Config
		var key string
		h.DB.view(func(d *Durable) { cfg = d.Config; key = d.RealmKey })
		if cfg.Discover && time.Now().After(next) {
			v := beacon{Peer: h.Card(), At: now()}
			b, _ := json.Marshal(v)
			v.Proof = signature(key, "discover", v.Peer.ID, "group", b)
			b, _ = json.Marshal(v)
			if _, e := send.Write(b); e != nil {
				h.beaconState("Multicast send failed. Rejoining the network.")
				return
			}
			next = time.Now().Add(15 * time.Second)
		}
		if advert := h.lanAdvertisement(); advert != nil && time.Now().After(nextLAN) {
			b, _ := json.Marshal(advert)
			_, _ = send.Write(b)
			nextLAN = time.Now().Add(3 * time.Second)
		}
		listener.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		n, src, e := listener.ReadFromUDP(buf)
		if e != nil {
			if t, ok := e.(net.Error); ok && t.Timeout() {
				continue
			}
			return
		}
		var advert lanAdvertisement
		if json.Unmarshal(buf[:n], &advert) == nil && advert.Identity != "" {
			h.observeLAN(advert, src)
			continue
		}
		if !cfg.Discover {
			continue
		}
		var v beacon
		if json.Unmarshal(buf[:n], &v) != nil || v.Peer.ID == h.ID || v.At < now()-45 || v.At > now()+45 || validAddress(v.Peer.Address) != nil {
			continue
		}
		h.acceptBeacon(v, src)
	}
}
