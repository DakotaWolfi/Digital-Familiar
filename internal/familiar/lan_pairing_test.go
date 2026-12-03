package familiar

import (
	"testing"
)

func TestLANPairingRequiresMatchingOwnersAndCertificate(t *testing.T) {
	source := machine(t, "Fresh device", "portable")
	target := machine(t, "Household", "desktop")
	other := machine(t, "Different certificate", "portable")
	device := LANDevice{target.ID, target.addr, now() + 10}
	source.lan.mu.Lock()
	source.lan.devices = map[string]LANDevice{target.ID: device}
	source.lan.mu.Unlock()
	command := func(h *Host, value, id, text string) error {
		_, err := h.lanOwner(t.Context(), Command{Value: value, ID: id, Text: text})
		return err
	}
	if err := command(source, "request", target.ID, ""); err == nil {
		t.Fatal("an invisible host accepted a pairing request")
	}
	require(t, command(target, "visible", "", ""))
	require(t, command(source, "request", target.ID, ""))
	finish := source.lanOwnerState().Outgoing
	approve := target.lanOwnerState().Incoming
	if len(finish.Code) != 8 || finish.Code != approve.Code || len(target.peers()) != 0 {
		t.Fatal("the two owners did not get matching untrusted verification codes")
	}
	if command(source, "finish", target.ID, finish.Code) == nil || command(target, "approve", source.ID, "wrong") == nil || command(source, "finish", target.ID, "wrong") == nil {
		t.Fatal("absent or incorrect owner confirmation was accepted")
	}
	require(t, command(target, "approve", source.ID, approve.Code))
	source.lan.mu.Lock()
	p := source.lan.outgoing
	source.lan.mu.Unlock()
	message := lanRequest{Step: "finish", Session: p.Session, Entropy: p.First, Card: source.Card()}
	if other.lanCall(t.Context(), p.Peer, message, nil) == nil {
		t.Fatal("a different certificate replayed an approved transcript")
	}
	require(t, command(source, "finish", target.ID, finish.Code))
	if len(target.peers()) != 1 || len(source.peers()) != 1 || !containsPeer(target.peers(), source.ID) || !containsPeer(source.peers(), target.ID) {
		t.Fatal("the accepted host IDs were not durably joined")
	}
	var state Summary
	require(t, source.call(t.Context(), target.Card(), "status", nil, &state))
	if state.Host.ID != target.ID {
		t.Fatal("the intended peer did not authenticate after pairing")
	}
	// The exact client may retry a lost response during the approved window,
	// but cannot change a trusted card or cause a second enrollment.
	message.Card.Name = "replay attempt"
	require(t, source.lanCall(t.Context(), p.Peer, message, nil))
	if target.peers()[0].Name != "Fresh device" {
		t.Fatal("a replay changed the stored peer card")
	}
	require(t, command(target, "close", "", ""))
	if source.lanCall(t.Context(), p.Peer, message, nil) == nil {
		t.Fatal("closed pairing transcript remained available")
	}
	spoof := Peer{ID: target.ID, Address: other.addr}
	if source.lanCall(t.Context(), spoof, lanRequest{Step: "commit", Entropy: p.Commit}, nil) == nil {
		t.Fatal("an advertisement with the wrong key accepted a connection")
	}
}

func TestLANPairingRejectionAndExpiry(t *testing.T) {
	destination := machine(t, "Household", "desktop")
	source := machine(t, "Untrusted", "portable")
	_, err := destination.lanOwner(t.Context(), Command{Value: "visible"})
	require(t, err)
	nonce := id() + id()
	commit := lanCommit(source.ID, destination.ID, nonce)
	v, err := destination.acceptLAN(lanRequest{Step: "commit", Entropy: commit}, source.ID, source.addr)
	require(t, err)
	if _, err := destination.acceptLAN(lanRequest{Step: "commit", Entropy: commit}, source.ID, source.addr); err == nil {
		t.Fatal("concurrent request bypassed the admission rate limit")
	}
	session := v.(lanChallenge).Session
	reveal := lanRequest{Step: "reveal", Entropy: nonce, Session: session}
	wrongReveal := reveal
	wrongReveal.Entropy = id() + id()
	if _, err := destination.acceptLAN(wrongReveal, source.ID, source.addr); err == nil {
		t.Fatal("sender chose its entropy after receiving the challenge")
	}
	_, err = destination.acceptLAN(reveal, source.ID, source.addr)
	require(t, err)
	_, err = destination.lanOwner(t.Context(), Command{Value: "reject", ID: source.ID})
	require(t, err)
	if _, err := destination.acceptLAN(reveal, source.ID, source.addr); err == nil {
		t.Fatal("a rejected request was reused")
	}
	destination.lan.mu.Lock()
	destination.lan.nextTry = 0
	destination.lan.mu.Unlock()
	v, err = destination.acceptLAN(lanRequest{Step: "commit", Entropy: commit}, source.ID, source.addr)
	require(t, err)
	destination.lan.mu.Lock()
	destination.lan.incoming.Expires = now() - 1
	destination.lan.mu.Unlock()
	reveal.Session = v.(lanChallenge).Session
	if _, err := destination.acceptLAN(reveal, source.ID, source.addr); err == nil || len(destination.peers()) != 0 {
		t.Fatal("an expired request changed trust")
	}
}
