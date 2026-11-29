package familiar

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCustomiseAndDeleteAuthority(t *testing.T) {
	ctx := context.Background()
	a, b := machine(t, "A", "desktop"), machine(t, "B", "portable")
	enroll(t, a, b)
	f := born(t, a, "Willow")
	other := born(t, b, "Untouched")
	original := f
	require(t, a.move(ctx, f.ID, b.ID, "exploration"))
	_, e := a.Do(ctx, Command{Action: "rename", ID: f.ID, Name: "  Wölfchen 雪  "})
	require(t, e)
	colours := []string{"#129030", "#FFFFFF", "#EFEFE0", "#FF5577", "#234169", "#BCD9FB", "#89AB0F"}
	_, e = a.Do(ctx, Command{Action: "palette", ID: f.ID, Hosts: colours})
	require(t, e)
	bo, _ := b.resident(f.ID)
	if bo.Name != "Wölfchen 雪" || PaletteOf(bo)[1] != "#ffffff" || !reflect.DeepEqual(bo.Memories[0], original.Memories[0]) {
		t.Fatal("rename/palette lost state")
	}
	require(t, b.move(ctx, f.ID, a.ID, "home"))
	f, _ = a.resident(f.ID)
	if PaletteOf(f) != PaletteOf(bo) || f.Name != bo.Name || f.Home != original.Home || len(f.History) != 2 {
		t.Fatal("migration lost a customisation")
	}
	_, e = a.Do(ctx, Command{Action: "rename", ID: f.ID, Name: "unsafe \u202e"})
	if e == nil {
		t.Fatal("format accepted")
	}
	require(t, b.reserve(f.ID, true))
	_, e = a.Do(ctx, Command{Action: "delete", ID: f.ID, Name: "Willow", Value: "delete"})
	if e == nil {
		t.Fatal("stale name confirmed")
	}
	_, e = a.Do(ctx, Command{Action: "delete", ID: f.ID, Name: f.Name, Value: "delete", Reserve: true})
	require(t, e)
	if _, e = os.Stat(filepath.Join(a.Dir, "deleted-backups", f.ID+".json")); e != nil {
		t.Fatal(e)
	}
	if activeCount(f.ID, a, b) != 0 || activeCount(other.ID, a, b) != 1 || len(b.Summary().Reserved) != 0 {
		t.Fatal("deletion did not isolate resident")
	}
	if e = b.stage(a.ID, Transfer{id(), a.ID, b.ID, "exploration", f}); e == nil {
		t.Fatal("stale transfer resurrected deleted ID")
	}
	marker := a.Summary().Deletions[0]
	c := machine(t, "C", "general")
	require(t, c.DB.update(func(d *Durable) error {
		a.DB.view(func(src *Durable) { d.RealmKey = src.RealmKey })
		d.Residents[f.ID] = f
		d.Seen[f.ID] = f.Epoch
		return nil
	}))
	invalid := marker
	invalid.Epoch++
	require(t, c.learnDeletions([]Deletion{invalid}))
	if _, ok := c.resident(f.ID); !ok {
		t.Fatal("accepted modified marker")
	}
	require(t, c.learnDeletions([]Deletion{marker}))
	if _, ok := c.resident(f.ID); ok {
		t.Fatal("stale snapshot survived reconnection")
	}
}
func TestDeleteBlockedByUnresolvedReceipt(t *testing.T) {
	a := machine(t, "A", "desktop")
	f := born(t, a, "Ash")
	tx := id()
	require(t, a.DB.update(func(d *Durable) error { d.Receipts[tx] = Receipt{Familiar: f.ID, Phase: "committed"}; return nil }))
	_, e := a.deleteResident(context.Background(), Command{ID: f.ID, Name: f.Name, Value: "delete"})
	if e == nil || a.Summary().Current != 1 {
		t.Fatal("deleted with an unresolved handover")
	}
}
