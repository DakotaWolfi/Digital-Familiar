package familiar

import (
	"fmt"
	"testing"
)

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

func TestSpecializedStorageSeparatesOverfullHomeFromLegacyDepot(t *testing.T) {
	p := Project{ID: "jenna-home", Kind: "den", Finished: 1, Owner: "jenna", House: &HomeInterior{Storage: 78}}
	d := Durable{Projects: map[string]Project{p.ID: p}, Objects: map[string]Toy{}}
	for i := range 100 {
		tile := Toy{ID: fmt.Sprintf("stored-%d", i), Kind: "pixel", State: "stored", House: p.ID, Owner: p.Owner, Pinned: true}
		d.Objects[tile.ID] = tile
	}
	for i := range 12 {
		tile := Toy{ID: fmt.Sprintf("loose-%d", i), Kind: "pixel", State: "available"}
		d.Objects[tile.ID] = tile
	}
	a := objectAccounting(&d)
	if a.DepotStored != 0 || a.DepotLimit != 120 || a.StoredSlots != 100 || a.StoredLimit != 198 ||
		a.Loose != 12 || a.LooseLimit != 25 || a.CategoryLimits["pixels"] != 12 || a.LooseByCategory["pixels"] != 12 {
		t.Fatalf("reported household accounting changed: %+v", a)
	}
	wood := Toy{ID: "repair", Kind: "wood"}
	if a.BuildingStorageCategories["general"].OverCapacity == 0 || a.DepotStorageCategories["general"].OverCapacity != 0 ||
		canStore(&d, p.ID, wood) || !canStore(&d, "", wood) || !canStore(&d, p.ID, d.Objects["stored-99"]) ||
		looseCapacity(&d, "pixel", "") == nil || len(d.Objects) != 112 || !d.Objects["stored-99"].Pinned {
		t.Fatal("overfull storage admitted new items, borrowed depot space, or changed protected possessions")
	}
}

func TestFurnishingProjectKeepsRoomDuringInventoryOrganization(t *testing.T) {
	p := Project{ID: "home", Kind: "den", Finished: 1}
	bench := Toy{ID: "found bench", Kind: "bench", House: p.ID, State: "stored"}
	shelf := Toy{ID: "found shelf", Kind: "shelf", House: p.ID, State: "stored"}
	d := Durable{Objects: map[string]Toy{bench.ID: bench, shelf.ID: shelf}}
	plan := &HouseImprovement{Goal: "workshop area"}
	for _, deferred := range []bool{false, true} {
		p.Improvement, p.Deferred = plan, nil
		if deferred {
			p.Improvement, p.Deferred = nil, plan
		}
		if canInstall(&d, p, bench, "workshop") == nil || canInstall(&d, p, bench, "storage") == nil {
			t.Fatal("existing bench could block the booked workshop area")
		}
		if canInstall(&d, p, shelf, "storage") != nil || canInstall(&d, p, plannedFurniture(p, plan.Goal), "workshop") != nil {
			t.Fatal("reservation blocked a compatible installation or its own project")
		}
	}
	if found := d.Objects[bench.ID]; found.ID != bench.ID || found.State != bench.State || found.House != bench.House {
		t.Fatal("checking installation changed an existing possession")
	}
}
