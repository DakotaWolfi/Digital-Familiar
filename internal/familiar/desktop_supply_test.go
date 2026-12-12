package familiar

import (
	"fmt"
	"testing"
)

func TestMigratedDesktopOverflow(t *testing.T) {
	clock := makingFriendsClock(t)
	start := clock.Load()
	h := steppedMachine(t, "Migrated household", "desktop")
	var residents []Familiar
	for i := range 3 {
		residents = append(residents, born(t, h, fmt.Sprintf("Resident %d", i+1)))
	}
	warehouse := completeHouse(t, h, residents[0], "community warehouse", 600, 740)
	original := map[string]Toy{}
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		for i := range houseSettings(d.Projects[warehouse.ID]).Storage + 3 {
			id := fmt.Sprintf("warehouse-%d", i)
			d.Objects[id] = Toy{ID: id, Kind: "stone", State: "stored", House: warehouse.ID, Pinned: true}
		}
		for _, row := range []struct {
			kind  string
			count int
		}{{"pixel", 12}, {"component", 5}, {"crystal", 6}} {
			for i := range row.count {
				id := fmt.Sprintf("%s-%02d", row.kind, i)
				tile := Toy{ID: id, Kind: row.kind, State: "available", Created: start - 3*cycleDay, X: 500, Y: 700}
				if row.kind == "pixel" {
					tile = cycleFragment(id, fmt.Sprintf("%06x", 0x888800+i))
					tile.State, tile.Created, tile.X, tile.Y = "available", start-3*cycleDay, 500, 700
					tile.Pinned = i == 0
				}
				d.Objects[id], original[id] = tile, tile
			}
		}
		advanceItemCycle(d)
		return nil
	}))
	clock.Add(cycleDay)
	require(t, h.DB.update(func(d *Durable) error {
		advanceItemCycle(d)
		v := desktopSupply(d, residents[0].ID)
		if v.Loose != 23 || v.Soft != 6 || v.Hard != 11 || v.ByKind["pixel"] != 12 || v.ByKind["component"] != 5 || v.ByKind["crystal"] != 6 {
			t.Fatalf("wrong migrated fixture: %+v", v)
		}
		before, _ := fragmentCondition(d, d.Objects["pixel-00"])
		loose, _ := fragmentCondition(d, d.Objects["pixel-01"])
		if before.Intact <= loose.Intact || loose.Intact < 4 {
			t.Fatal("loose fragments did not age at the expected rate", before, loose)
		}
		var last int
		for step := 0; step < 100; step++ {
			for _, base := range residents {
				f := d.Residents[base.ID]
				l := f.life()
				l.Energy = 100
				if d.Work[f.ID].Kind == "" {
					f.Schedule.Activity = "standing"
				}
				worldTick(d, &f, &l, h.ID)
				f.setLife(l)
				d.Residents[f.ID] = f
			}
			clock.Add(90)
			last = desktopStock(d)
			if last <= 11 {
				break
			}
		}
		if last > 11 {
			t.Fatalf("original overflow never drained: %+v", desktopSupply(d, residents[0].ID))
		}
		if d.Objects["pixel-00"].Pixels != original["pixel-00"].Pixels || !d.Objects["pixel-00"].Pinned {
			t.Fatal("protected RGB lost")
		}
		for id, item := range original {
			if item.Kind != "pixel" && d.Objects[id].Kind != item.Kind {
				t.Fatalf("resource deleted: %s", id)
			}
		}
		if d.Cycle.RecycledFragments == 0 || paintBalance(d) == (Pigment{}) {
			t.Fatal("no original fragment made it to pigment")
		}
		t.Logf("initial 23 loose objects, remaining %d, residual by kind %v", last, desktopSupply(d, residents[0].ID).ByKind)
		return nil
	}))
}

func TestDesktopPopulationLimits(t *testing.T) {
	for _, n := range []int{1, 3, 8} {
		d := Durable{Residents: map[string]Familiar{}}
		for i := range n {
			d.Residents[fmt.Sprint(i)] = Familiar{}
		}
		if soft, hard := desktopThresholds(&d); soft != 3+n || hard != 5+2*n {
			t.Fatal(n, soft, hard)
		}
	}
}
