package familiar

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

const serviceName = "_digital-familiar._tcp.local"

func dnsName(s string) []byte {
	var out []byte
	for _, label := range strings.Split(s, ".") {
		out = append(out, byte(len(label)))
		out = append(out, label...)
	}
	return append(out, 0)
}
func dns16(b []byte, v int) []byte { return binary.BigEndian.AppendUint16(b, uint16(v)) }
func dnsRecord(b []byte, name string, kind int, data []byte) []byte {
	b = append(b, dnsName(name)...)
	b = dns16(b, kind)
	b = dns16(b, 1)
	b = binary.BigEndian.AppendUint32(b, 45)
	b = dns16(b, len(data))
	return append(b, data...)
}
func discoveryQuery() []byte {
	b := make([]byte, 12)
	b[5] = 1
	b = append(b, dnsName(serviceName)...)
	b = dns16(b, 12)
	return dns16(b, 1)
}
func advertisement(c beacon, ips []string) []byte {
	instance := "f-" + c.Peer.ID[:16] + "." + serviceName
	host := "f-" + c.Peer.ID[:16] + ".local"
	data, _ := json.Marshal(c)
	encoded := base64.RawStdEncoding.EncodeToString(data)
	txt := []byte{}
	for chunk := 0; len(encoded) > 0; chunk++ {
		n := min(220, len(encoded))
		s := fmt.Sprintf("card%02d=%s", chunk, encoded[:n])
		txt = append(txt, byte(len(s)))
		txt = append(txt, s...)
		encoded = encoded[n:]
	}
	_, port, _ := net.SplitHostPort(c.Peer.Address)
	p, _ := net.LookupPort("tcp", port)
	b := make([]byte, 12)
	b[2] = 0x84
	b[7] = 3
	b = dnsRecord(b, serviceName, 12, dnsName(instance))
	srv := dns16(make([]byte, 4), p)
	b = dnsRecord(b, instance, 33, append(srv, dnsName(host)...))
	b = dnsRecord(b, instance, 16, txt)
	for _, raw := range ips {
		if len(b) > 1150 {
			break
		}
		ip := net.ParseIP(strings.Split(raw, "%")[0])
		if ip == nil || ip.IsLoopback() {
			continue
		}
		if v := ip.To4(); v != nil {
			b = dnsRecord(b, host, 1, v)
		} else {
			b = dnsRecord(b, host, 28, ip.To16())
		}
		b[11]++
	}
	return b
}

// Return the next wire offset separately from offsets used for DNS compression.
func readDNSName(b []byte, at int) (string, int, bool) {
	var labels []string
	next := -1
	size := 0
	for jumps := 0; jumps < 96 && at < len(b); jumps++ {
		n := int(b[at])
		at++
		if n == 0 {
			if next < 0 {
				next = at
			}
			return strings.ToLower(strings.Join(labels, ".")), next, true
		}
		if n&192 == 192 {
			if at >= len(b) {
				break
			}
			offset := (n&63)*256 + int(b[at])
			if offset >= at-1 {
				break
			}
			if next < 0 {
				next = at + 1
			}
			at = offset
			continue
		}
		if n > 63 || at+n > len(b) || size+n+1 > 255 {
			break
		}
		labels = append(labels, string(b[at:at+n]))
		size += n + 1
		at += n
	}
	return "", 0, false
}
func parseDiscovery(b []byte) (query bool, c beacon) {
	if len(b) < 12 {
		return
	}
	at := 12
	for n := int(binary.BigEndian.Uint16(b[4:])); n > 0; n-- {
		name, next, ok := readDNSName(b, at)
		if !ok || next+4 > len(b) {
			return
		}
		typ := binary.BigEndian.Uint16(b[next:])
		if b[2]&128 == 0 && name == serviceName && (typ == 12 || typ == 255) {
			query = true
		}
		at = next + 4
	}
	count := int(binary.BigEndian.Uint16(b[6:])) + int(binary.BigEndian.Uint16(b[8:])) + int(binary.BigEndian.Uint16(b[10:]))
	for i := 0; i < count; i++ {
		name, next, ok := readDNSName(b, at)
		if !ok || next+10 > len(b) {
			return
		}
		n := int(binary.BigEndian.Uint16(b[next+8:]))
		at = next + 10 + n
		if at > len(b) {
			return
		}
		if binary.BigEndian.Uint16(b[next:]) != 16 || !strings.HasSuffix(name, "."+serviceName) || binary.BigEndian.Uint32(b[next+4:]) == 0 {
			continue
		}
		txt := b[next+10 : at]
		parts := map[int]string{}
		for len(txt) > 0 {
			n := int(txt[0])
			txt = txt[1:]
			if n > len(txt) {
				return
			}
			s := string(txt[:n])
			if len(s) > 7 && strings.HasPrefix(s, "card") && s[6] == '=' {
				if n, err := strconv.Atoi(s[4:6]); err == nil && n >= 0 && n < 16 {
					parts[n] = s[7:]
				}
			}
			txt = txt[n:]
		}
		var encoded strings.Builder
		for j := 0; j < len(parts); j++ {
			v, ok := parts[j]
			if !ok {
				return
			}
			encoded.WriteString(v)
		}
		raw, e := base64.RawStdEncoding.DecodeString(encoded.String())
		if e == nil {
			_ = json.Unmarshal(raw, &c)
		}
		return
	}
	return
}
func (h *Host) acceptBeacon(v beacon, src *net.UDPAddr) {
	if len(v.Peer.ID) != 64 || v.Peer.ID == h.ID || v.At < now()-45 || v.At > now()+45 || validAddress(v.Peer.Address) != nil {
		return
	}
	var key string
	h.DB.view(func(d *Durable) { key = d.RealmKey })
	proof := v.Proof
	v.Proof = ""
	b, _ := json.Marshal(v)
	if !secureEqual(signature(key, "discover", v.Peer.ID, "group", b), proof) {
		return
	}
	_, port, _ := net.SplitHostPort(v.Peer.Address)
	ip := src.IP.String()
	if src.IP.To4() == nil && src.IP.IsLinkLocalUnicast() && src.Zone != "" {
		ip += "%" + src.Zone
	}
	h.routes.change(v.Peer.ID, func(c *peerContact) { c.Beacon = now(); c.Observed = net.JoinHostPort(ip, port) })
	if _, e := h.peer(v.Peer.ID); e != nil {
		_ = h.rememberPeer(v.Peer)
	}
}
func (h *Host) mdns() {
	for h.ctx.Err() == nil {
		// Rejoin after an interface change, and bind IPv6 multicast to its link.
		links, _ := net.Interfaces()
		var sockets []*net.UDPConn
		var groups []*net.UDPAddr
		open := func(family string, i *net.Interface, g *net.UDPAddr) {
			l, e := net.ListenMulticastUDP(family, i, g)
			if e == nil {
				sockets = append(sockets, l)
				groups = append(groups, g)
			}
		}
		for _, i := range links {
			if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagMulticast == 0 || i.Flags&net.FlagLoopback != 0 {
				continue
			}
			open("udp4", &i, &net.UDPAddr{IP: net.ParseIP("224.0.0.251"), Port: 5353})
			open("udp6", &i, &net.UDPAddr{IP: net.ParseIP("ff02::fb"), Port: 5353, Zone: i.Name})
			if len(sockets) >= 8 {
				break
			}
		}
		if len(sockets) == 0 {
			open("udp4", nil, &net.UDPAddr{IP: net.ParseIP("224.0.0.251"), Port: 5353})
		}
		h.routes.mu.Lock()
		h.routes.mdnsSockets = len(sockets)
		h.routes.mu.Unlock()
		var done []chan struct{}
		for i, l := range sockets {
			g := groups[i]
			ch := make(chan struct{})
			done = append(done, ch)
			go func() { defer close(ch); defer l.Close(); h.dnsSocket(l, g) }()
		}
		for _, ch := range done {
			<-ch
		}
		select {
		case <-h.ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}
func (h *Host) dnsSocket(l *net.UDPConn, g *net.UDPAddr) {
	end := time.Now().Add(time.Minute)
	var next, last time.Time
	buf := make([]byte, 2048)
	for h.ctx.Err() == nil && time.Now().Before(end) {
		var enabled bool
		var key string
		h.DB.view(func(d *Durable) { enabled = d.Config.Discover; key = d.RealmKey })
		announce := func() {
			if !enabled || time.Since(last) < time.Second {
				return
			}
			last = time.Now()
			v := beacon{Peer: h.Card(), At: now()}
			b, _ := json.Marshal(v)
			v.Proof = signature(key, "discover", v.Peer.ID, "group", b)
			_, _ = l.WriteToUDP(advertisement(v, h.addresses()), g)
		}
		if enabled && time.Now().After(next) {
			_, _ = l.WriteToUDP(discoveryQuery(), g)
			announce()
			next = time.Now().Add(25 * time.Second)
		}
		l.SetReadDeadline(time.Now().Add(time.Second))
		n, from, e := l.ReadFromUDP(buf)
		if e != nil {
			if t, ok := e.(net.Error); ok && t.Timeout() {
				continue
			}
			return
		}
		if !enabled {
			continue
		}
		query, v := parseDiscovery(buf[:n])
		if query {
			announce()
		}
		if v.Peer.ID != "" {
			if from.Zone == "" {
				from.Zone = g.Zone
			}
			h.acceptBeacon(v, from)
		}
	}
}
