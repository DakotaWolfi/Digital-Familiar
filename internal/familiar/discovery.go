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

func (h *Host) discovery() {
	g := &net.UDPAddr{IP: net.IPv4(239, 255, 47, 41), Port: 47441}
	l, e := net.ListenMulticastUDP("udp4", nil, g)
	if e != nil {
		return
	}
	defer l.Close()
	send, e := net.DialUDP("udp4", nil, g)
	if e != nil {
		return
	}
	defer send.Close()
	buf := make([]byte, 2048)
	var next time.Time
	for h.ctx.Err() == nil {
		var key string
		var enabled bool
		h.DB.view(func(d *Durable) { key = d.RealmKey; enabled = d.Config.Discover })
		if enabled && time.Now().After(next) {
			v := beacon{Peer: h.Card(), At: now()}
			b, _ := json.Marshal(v)
			v.Proof = signature(key, "discover", v.Peer.ID, "group", b)
			b, _ = json.Marshal(v)
			send.Write(b)
			next = time.Now().Add(15 * time.Second)
		}
		l.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		n, _, e := l.ReadFromUDP(buf)
		if e != nil || !enabled {
			continue
		}
		var v beacon
		if json.Unmarshal(buf[:n], &v) != nil || v.Peer.ID == h.ID || v.At < now()-45 || v.At > now()+45 {
			continue
		}
		proof := v.Proof
		v.Proof = ""
		b, _ := json.Marshal(v)
		if secureEqual(proof, signature(key, "discover", v.Peer.ID, "group", b)) {
			_ = h.rememberPeer(v.Peer)
		}
	}
}
