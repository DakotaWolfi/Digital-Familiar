package familiar

import "testing"

func TestSpecializedStoragePreservesLegacyOverflowAndRepairRoom(t *testing.T) {
	p := Project{ID: "den", Kind: "den", Finished: 1, Owner: "resident", House: &HomeInterior{Storage: 16}}
	d := Durable{Projects: map[string]Project{p.ID: p}, Objects: map[string]Toy{},
		PixelCollection: &PixelCollection{Stored: 32}, Work: map[string]Work{}}
	for i := range 12 {
		tile := Toy{ID: string(rune('a' + i)), Kind: "pixel", PixelSize: 8, House: p.ID, State: "stored", Owner: p.Owner, Pinned: true}
		d.Objects[tile.ID] = tile
	}
	loan := d.Objects["a"]
	loan.House, loan.State, loan.Actor = "", "carried", p.Owner
	d.Objects[loan.ID] = loan
	d.Work[p.Owner] = Work{Object: loan.ID, ReturnHouse: p.ID, ReturnState: "stored"}
	space := houseSpace(&d, p, "")
	if space.Stored != 12 || space.Categories["artwork"].Used != 1 || space.Categories["general"].Available != 0 {
		t.Fatalf("legacy and loaned fragments must keep their slots: %+v", space)
	}
	if canStore(&d, p.ID, Toy{ID: "extra", Kind: "pixel"}) || !canStore(&d, p.ID, Toy{ID: "repair", Kind: "wood"}) {
		t.Fatal("overflow should block artwork additions while reserving space for repairs")
	}
	if !canStore(&d, p.ID, loan) || len(d.Objects) != 12 || !d.Objects["b"].Pinned {
		t.Fatal("reorganization, identity or protection changed")
	}
}
