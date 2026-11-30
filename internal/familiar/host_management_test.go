package familiar

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHostRetirementAndReplacement(t *testing.T) {
	ctx := context.Background()
	a, b, c := machine(t, "Desktop", "desktop"), machine(t, "Old Android", "portable"), machine(t, "Offline witness", "general")
	enroll(t, a, b, c)
	witnessPath := c.Dir
	c.Close()
	f := born(t, b, "Fixture")
	cmd := Command{Action: "host-revoke", ID: b.ID, Text: "retire " + b.ID}
	if _, e := a.Do(ctx, cmd); e == nil {
		t.Fatal("retired resident-owning host")
	}
	require(t, b.move(ctx, f.ID, a.ID, "manual"))
	old, err := a.peer(b.ID)
	require(t, err)
	_, err = a.Do(ctx, cmd)
	require(t, err)
	if !a.revokedPeer(b.ID) || a.rememberPeer(old) == nil {
		t.Fatal("stale roster resurrected revoked key")
	}
	if _, e := b.create("blocked", ""); e == nil {
		t.Fatal("retired host admitted a resident")
	}
	c, err = Start(witnessPath, "127.0.0.1:0", "127.0.0.1:0", nil)
	require(t, err)
	defer c.Close()
	c.reconcileHostDirectory(ctx, a.Card())
	if !c.revokedPeer(b.ID) {
		t.Fatal("revocation was not reconciled from paired host")
	}
	fresh := machine(t, "Replacement", "portable")
	invite, err := a.Do(ctx, Command{Action: "host-replacement-invite", ID: b.ID, Text: "replace " + b.ID})
	require(t, err)
	i := invite.(Invite)
	require(t, fresh.join(ctx, &i))
	if fresh.ID == b.ID || !fresh.revokedPeer(b.ID) || activeCount(f.ID, a, b, fresh) != 1 {
		t.Fatal("replacement mishandled old trust or resident authority")
	}
}
func TestHostLabelProfileAndDuplicateInstance(t *testing.T) {
	ctx := context.Background()
	desktop := machine(t, "Witness", "desktop")
	pt := machine(t, "Mislabelled", "portable")
	enroll(t, desktop, pt)
	_, err := pt.Do(ctx, Command{Action: "host-identity", Name: "PT35", Value: "portable", Target: "pt35"})
	require(t, err)
	desktop.Fleet(ctx)
	p, err := desktop.peer(pt.ID)
	require(t, err)
	if p.Name != "PT35" || pt.Summary().Identity.Habitat != "pt35" {
		t.Fatal("identity metadata correction not propagated")
	}
	collar := initialHostConfig("collarpet", "Orange Pi Zero 3W", "linux")
	raspberry := initialHostConfig("jenna-pt35", "Raspberry Pi 5 Model B", "linux")
	if collar.Habitat != "collar" || raspberry.Habitat != "pt35" || initialHostConfig("arm64", "Generic ARM", "linux").Role != "general" {
		t.Fatal("incorrect board defaults")
	}
	dir := t.TempDir()
	pt.DB.view(func(d *Durable) {
		b, e := json.Marshal(*d)
		require(t, e)
		require(t, os.WriteFile(filepath.Join(dir, "host.json"), b, 0600))
	})
	dupe, err := Start(dir, "127.0.0.1:0", "127.0.0.1:0", nil)
	require(t, err)
	defer dupe.Close()
	if dupe.ID != pt.ID {
		t.Fatal("fixture lost cloned key")
	}
	var v Summary
	_, err = desktop.direct(ctx, dupe.Card(), "status", nil, &v)
	if err == nil || !desktop.routes.contact(pt.ID).Conflict {
		t.Fatal("simultaneous copied identity was accepted")
	}
	deadline := time.Now().Add(3 * time.Second)
	for !pt.routes.contact(pt.ID).Conflict && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if _, err = pt.create("Blocked", ""); err == nil {
		t.Fatal("source instance was not held")
	}
}
func TestEncryptedIdentityCheckpoint(t *testing.T) {
	ctx := context.Background()
	h := machine(t, "Original Android", "portable")
	peer := machine(t, "Witness", "desktop")
	enroll(t, peer, h)
	password := "fixture backup passphrase"
	value, e := backupIdentity(h, password)
	require(t, e)
	encoded, e := json.Marshal(value)
	require(t, e)
	if _, e = openIdentityArchive(string(encoded), "wrong password fixture"); e == nil {
		t.Fatal("bad backup password accepted")
	}
	newHost := machine(t, "Fresh installation", "portable")
	path := newHost.Dir
	require(t, newHost.restoreIdentity(Command{Value: "restore empty host", Reason: password, Text: string(encoded)}))
	if _, e = newHost.create("Blocked", ""); e == nil {
		t.Fatal("created resident while restore queued")
	}
	newHost.Close()
	copyHost, e := Start(path, "127.0.0.1:0", "127.0.0.1:0", nil)
	require(t, e)
	defer copyHost.Close()
	if copyHost.ID != h.ID {
		t.Fatal("original crypto identity lost")
	}
	var witness Summary
	_, err := peer.direct(ctx, h.Card(), "status", nil, &witness)
	require(t, err)
	_, err = peer.direct(ctx, copyHost.Card(), "status", nil, &witness)
	if err == nil || !peer.routes.contact(h.ID).Conflict {
		t.Fatal("the witness accepted a duplicate")
	}
	confirm := "activate " + h.ID
	if e = copyHost.activateRestored(ctx, confirm); e == nil {
		t.Fatal("activated live copy")
	}
	h.Close()
	require(t, copyHost.activateRestored(ctx, confirm))
	if copyHost.Summary().Draining {
		t.Fatal("validated restore left held")
	}
	if _, e = copyHost.create("After restore", ""); e != nil {
		t.Fatal(e)
	}
}

func TestOfflineLegacyRetirementGuardsEvidence(t *testing.T) {
	ctx := context.Background()
	a, old, witness := machine(t, "Desktop", "desktop"), machine(t, "Legacy phone", "portable"), machine(t, "Witness", "general")
	enroll(t, a, old, witness)
	f := born(t, a, "Traveller")
	require(t, a.move(ctx, f.ID, old.ID, "manual"))
	a.Fleet(ctx)
	path, id := old.Dir, old.ID
	old.Close()
	c := Command{Action: "host-prune-offline", ID: id, Text: "evacuated and stopped " + id}
	if _, e := a.Do(ctx, c); e == nil {
		t.Fatal("revoked a known active owner")
	}
	restarted, e := Start(path, "127.0.0.1:0", "127.0.0.1:0", nil)
	require(t, e)
	defer restarted.Close()
	restarted.Probe.mu.Lock()
	restarted.Probe.hw.FreeRAMMiB = 8192
	restarted.Probe.mu.Unlock()
	require(t, restarted.move(ctx, f.ID, a.ID, "manual"))
	a.Fleet(ctx)
	restarted.Close()
	_, e = a.Do(ctx, c)
	require(t, e)
	witness.reconcileHostDirectory(ctx, a.Card())
	if !a.revokedPeer(id) || !witness.revokedPeer(id) || activeCount(f.ID, a) != 1 {
		t.Fatal("offline revocation lost authority or failed to propagate")
	}
}
