package familiar

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestUpgradeFreezesAndPreservesResidents(t *testing.T) {
	h := machine(t, "Familiar", "desktop")
	a, b, c := born(t, h, "A"), born(t, h, "B"), born(t, h, "C")
	tx := id()
	require(t, h.DB.update(func(d *Durable) error { d.Receipts[tx] = Receipt{Familiar: a.ID, Phase: "committed"}; return nil }))
	if _, e := h.upgradeCheckpoint("0.2.2"); e == nil {
		t.Fatal("accepted unresolved transfer")
	}
	require(t, h.DB.update(func(d *Durable) error { delete(d.Receipts, tx); return nil }))
	raw, e := os.ReadFile(filepath.Join(h.Dir, "host.json"))
	require(t, e)
	s, e := h.upgradeCheckpoint("0.2.2")
	require(t, e)
	backup, e := os.ReadFile(s.StateBackup)
	require(t, e)
	if s.HostID != h.ID || len(s.Residents) != 3 || string(backup) != string(raw) {
		t.Fatal("bad checkpoint")
	}
	if _, e = h.upgradeCheckpoint("0.2.2"); e == nil {
		t.Fatal("concurrent update")
	}
	if e = h.customise(Command{Action: "rename", ID: a.ID, Name: "raced upgrade"}); e == nil {
		t.Fatal("changed state after checkpoint")
	}
	if _, e = h.endUpdate(true); e == nil {
		t.Fatal("unverified running version")
	}
	_, e = h.endUpdate(false)
	require(t, e)
	for _, before := range []Familiar{a, b, c} {
		after, _ := h.resident(before.ID)
		if !reflect.DeepEqual(before, after) {
			t.Fatal("resident changed during rollback", before.ID)
		}
	}
	if h.Summary().Draining {
		t.Fatal("failed upgrade left admissions stopped")
	}
}
