package familiar

import (
	"fmt"
	"reflect"
	"testing"
)

func TestOverfullLegacyStorageRetainsCustodyAndAllowsSorting(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	require(t, err)
	p := Project{ID: id(), Owner: "resident", Kind: "den", Finished: 1, House: &HomeInterior{Storage: 2, Capacity: 2, StorageSchema: 1}}
	objects := map[string]Toy{}
	actor := "visitor"
	for n := range 12 {
		o := Toy{ID: fmt.Sprintf("crystal-%02d", n), Kind: "crystal", House: p.ID, State: "stored", Owner: actor, ResourceOrigin: "friend's expedition", Gift: n == 0, Shared: n%3 == 0}
		o.Interior = &InteriorPlacement{Room: "treasures", X: 410, Y: 560, Manual: true}
		objects[o.ID] = o
	}
	loan := objects["crystal-11"]
	loan.House, loan.State, loan.Actor = "", "carried", actor
	objects[loan.ID] = loan
	require(t, store.update(func(d *Durable) error {
		worldInit(d)
		d.Projects[p.ID] = p
		d.Objects = objects
		d.Work[actor] = Work{Object: loan.ID, ReturnHouse: p.ID, ReturnState: "stored"}
		return nil
	}))
	require(t, store.Close())
	store, err = Open(dir)
	require(t, err)
	defer store.Close()
	require(t, store.update(func(d *Durable) error {
		if !reflect.DeepEqual(d.Objects, objects) || houseSpace(d, p, "").Stored != 12 {
			t.Fatal("storage migration changed a possession or dropped a return reservation")
		}
		if canStore(d, p.ID, Toy{ID: "new", Kind: "crystal", Owner: actor}) {
			t.Fatal("overfull house accepted another compatible material")
		}
		if !canStore(d, p.ID, loan) {
			t.Fatal("returning a carried item lost its reserved slot")
		}
		interruptWork(d, actor)
		if got := d.Objects[loan.ID]; got.House != p.ID || got.Owner != actor || got.State != "stored" {
			t.Fatal(got)
		}
		item := d.Objects["crystal-00"]
		_, err := interiorItem(d, p, item, Command{Value: "house-position", Name: "storage", X: 800, Y: 600})
		require(t, err)
		got := d.Objects[item.ID]
		if !got.Gift || got.Owner != actor || got.ResourceOrigin != item.ResourceOrigin || houseSpace(d, p, "").Stored != 12 {
			t.Fatal(got)
		}
		if _, err := interiorItem(d, p, got, Command{Value: "house-recycle-item", Reserve: true}); err == nil {
			t.Fatal("gift became recyclable")
		}
		for i := 1; i < 12; i++ {
			_, err := houseCommand(d, Command{Value: "house-take", Other: p.ID, Target: fmt.Sprintf("crystal-%02d", i)}, "host")
			require(t, err)
		}
		if !canStore(d, p.ID, d.Objects["crystal-01"]) || len(d.Objects) != 12 {
			t.Fatal("retrieval did not free space or lost a possession")
		}
		return nil
	}))
}

func TestManualPlacementAndPinningAreIndependent(t *testing.T) {
	h := machine(t, "Pinning", "desktop")
	f := born(t, h, "Ash")
	p := completeHouse(t, h, f, "den", 500, 600)
	perform(t, h, Command{Value: "house-enter", Other: p.ID, ID: f.ID})
	shelf, piece := supply(t, h, "shelf", 510, 600), supply(t, h, "wood", 510, 600)
	for _, item := range []Toy{shelf, piece} {
		perform(t, h, Command{Value: "house-store", Other: p.ID, Target: item.ID})
	}
	perform(t, h, Command{Value: "house-install", Other: p.ID, Target: shelf.ID, X: 500, Y: 500})
	perform(t, h, Command{Value: "house-position", Other: p.ID, Target: piece.ID, Name: "storage", X: 300, Y: 400})
	perform(t, h, Command{Value: "house-item-state", Other: p.ID, Target: piece.ID, Name: "pin"})
	require(t, h.DB.update(func(d *Durable) error {
		f := d.Residents[f.ID]
		l := f.life()
		l.Energy = 90
		if organiseHouse(d, &f, &l) || !d.Objects[piece.ID].Pinned {
			t.Fatal("pinned item was eligible for autonomous sorting")
		}
		return nil
	}))
	perform(t, h, Command{Value: "house-item-state", Other: p.ID, Target: piece.ID, Name: "unpin"})
	require(t, h.DB.update(func(d *Durable) error {
		f := d.Residents[f.ID]
		l := f.life()
		l.Energy = 90
		if !organiseHouse(d, &f, &l) {
			t.Fatal("manual placement still suppressed autonomous storage")
		}
		for i := 0; i < 80 && d.Work[f.ID].Kind != ""; i++ {
			applyTask(d, &f, &l, d.Work[f.ID], h.ID)
		}
		item := d.Objects[piece.ID]
		if item.Pinned || item.Interior == nil || item.Interior.Container != shelf.ID || item.Owner != f.ID {
			t.Fatal(item)
		}
		return nil
	}))
}
