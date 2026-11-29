package familiar

import (
	"encoding/binary"
	"encoding/json"
	"net"
	"testing"
)

func TestAuthenticatedDNSServiceDiscovery(t *testing.T) {
	desktop := machine(t, "Desktop", "desktop")
	phone := machine(t, "Empty phone", "portable")
	// No existing peer card or residents on either host.
	var household string
	desktop.DB.view(func(d *Durable) { household = d.RealmKey })
	card := beacon{Peer: phone.Card(), At: now()}
	card.Peer.Address = "192.0.2.1:47442"
	sign := func(c beacon) beacon {
		c.Proof = ""
		body, _ := json.Marshal(c)
		c.Proof = signature(household, "discover", c.Peer.ID, "group", body)
		return c
	}
	src := net.ParseIP("192.0.2.20")
	packet := advertisement(sign(card), []string{src.String(), "2001:db8::10"})
	if packet[7] != 3 || packet[11] != 2 {
		t.Fatal("missing service or IPv4/IPv6 address records")
	}
	q, found := parseDiscovery(packet)
	if q || found.Peer != card.Peer {
		t.Fatal("unreadable DNS-SD advertisement")
	}
	stale := card
	stale.At -= 90
	for _, candidate := range []beacon{stale, card} {
		if candidate.At != card.At {
			candidate = sign(candidate)
		}
		desktop.acceptBeacon(candidate, &net.UDPAddr{IP: src})
		if _, err := desktop.peer(phone.ID); err == nil {
			t.Fatal("admitted stale or unsigned advertisement")
		}
	}
	desktop.acceptBeacon(found, &net.UDPAddr{IP: src})
	if p, e := desktop.peer(phone.ID); e != nil || p.ID != phone.ID || desktop.routes.contact(phone.ID).Observed != "192.0.2.20:47442" {
		t.Fatal("could not discover empty phone")
	}
	desktop.acceptBeacon(found, &net.UDPAddr{IP: net.ParseIP("fe80::e"), Zone: "test-wifi"})
	if desktop.routes.contact(phone.ID).Observed != "[fe80::e%test-wifi]:47442" {
		t.Fatal("lost receiving IPv6 zone")
	}
	a, err := addressAt("fe80::e%test-wifi")
	if err != nil || a != "[fe80::e%test-wifi]:47440" {
		t.Fatal("scoped direct IP", a, err)
	}
	query := discoveryQuery()
	binary.BigEndian.PutUint16(query[4:6], 2)
	query = append(query, 0xc0, 0x0c, 0, 12, 0, 1)
	if yes, _ := parseDiscovery(query); !yes {
		t.Fatal("compressed PTR query")
	}
}

func TestAuthenticatedConnectionIntroducesMissingPairedCard(t *testing.T) {
	a, b := machine(t, "desktop", "desktop"), machine(t, "phone", "portable")
	enroll(t, a, b)
	require(t, a.DB.update(func(d *Durable) error { delete(d.Peers, b.ID); return nil }))
	_, err := b.direct(a.ctx, a.Card(), "status", nil, nil)
	require(t, err)
	p, err := a.peer(b.ID)
	require(t, err)
	if p.Address != b.Card().Address {
		t.Fatal("did not learn the phone's persistent listener from its authenticated connection")
	}
}
