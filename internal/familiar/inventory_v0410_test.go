package familiar

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestPopulatedV049StorageMigrationAtReportedSaturation(t *testing.T) {
	clock := makingFriendsClock(t)
	h := machine(t, "Populated household", "desktop")
	residents := []Familiar{born(t, h, "Kira"), born(t, h, "Jenna"), born(t, h, "Willow"), born(t, h, "Ash")}
	projects := []Project{}
	for i, f := range residents {
		projects = append(projects, completeHouse(t, h, f, "den", 240+i*100, 720))
	}
	projects = append(projects, completeHouse(t, h, residents[0], "community warehouse", 630, 660), completeHouse(t, h, residents[1], "community workshop", 760, 680))
	ids := map[string]Toy{}
	var collectible Toy
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		cfg := clutter(d)
		cfg.Stored = 120
		d.Clutter = &cfg
		for i, n := range []int{39, 16, 16, 16, 17, 16} {
			p := d.Projects[projects[i].ID]
			in := houseSettings(p)
			in.StorageSchema = 0
			if i == 0 {
				in.Storage = 70
				c := condition(p)
				c.Level, c.Features = 4, []string{"shelves"}
				c.Parts["roof"] = 65
				p.Condition = &c
			}
			p.House = &in
			d.Projects[p.ID] = p
			for j := range n {
				x := Toy{ID: id(), Kind: "decoration", State: "stored", Owner: p.Owner, House: p.ID, Favourite: true}.normal(h.ID)
				if i == 0 && j == 0 {
					x.Kind, x.Name, x.CraftedBy = "shelf", "Storage shelf", residents[0].Name
					m := installedState(x)
					x.Improvement = &m
				}
				d.Objects[x.ID], ids[x.ID] = x, x
			}
		}
		for i := range 25 {
			k := []string{"wood", "cloth", "component", "ball", "decoration"}[i%5]
			x := Toy{ID: id(), Kind: k, Owner: residents[i%4].ID, State: "available", X: 250 + i, Y: 725, Created: now(), Discovered: now()}.normal(h.ID)
			d.Objects[x.ID], ids[x.ID] = x, x
			if i == 3 {
				collectible = x
			}
		}
		a := objectAccounting(d)
		if a.Stored != 120 || a.Loose != 25 || a.Structures != 6 {
			t.Fatalf("fixture accounting %+v", a)
		}
		return nil
	}))
	dir, host := h.Dir, h.ID
	h.Close()
	db, err := Open(dir)
	require(t, err)
	defer db.Close()
	require(t, db.update(func(d *Durable) error {
		worldInit(d)
		p := d.Projects[projects[0].ID]
		z := houseSpace(d, p, "")
		if z.Storage != 72 || z.Stored != 38 || z.Furniture != 1 || p.House.StorageSchema != 1 {
			t.Fatalf("migration %+v", z)
		}
		f := d.Residents[collectible.Owner]
		l := f.life()
		l.Energy = 90
		f.Schedule.Activity = "happy"
		if !startTidy(d, &f, &l, host) {
			t.Fatal("no collection from saturated loose pool")
		}
		carried := false
		for i := 0; i < 100 && d.Work[f.ID].Kind != ""; i++ {
			clock.Add(3)
			applyTask(d, &f, &l, d.Work[f.ID], host)
			carried = carried || d.Objects[d.Work[f.ID].Object].State == "carried"
		}
		if !carried || objectAccounting(d).Loose != 24 || objectAccounting(d).Stored != 121 {
			t.Fatal("tidying did not free a loose slot")
		}
		for id, before := range ids {
			if after := d.Objects[id]; after.ID != id || before.Owner != after.Owner || before.House != "" && before.House != after.House {
				t.Fatalf("possession lost or changed owner: %s", id)
			}
		}
		// Supply still appears for an exact shortage. The objects in this
		// fixture are either owned or protected, so none may be recycled.
		require(t, startHouseWork(d, p, p.Owner, "roof"))
		for i := 0; i < 40; i++ {
			clock.Add(15)
			replenishProjects(d, host)
			ff := d.Residents[p.Owner]
			ll := ff.life()
			if w := d.Work[ff.ID]; w.Kind != "" {
				applyTask(d, &ff, &ll, w, host)
			} else {
				planImprovement(d, &ff, &ll, host)
			}
			ff.setLife(ll)
			d.Residents[ff.ID] = ff
			a := objectAccounting(d)
			if a.Loose > a.LooseLimit || a.ProjectSupplySlots > 1 {
				t.Fatalf("unbounded supply %+v", a)
			}
			if condition(d.Projects[p.ID]).Parts["roof"] == 100 {
				return nil
			}
		}
		t.Fatalf("construction starved: %+v", d.Projects[p.ID].Improvement)
		return nil
	}))
}

func TestMaterialStacksAndFurnitureKeepStableIDs(t *testing.T) {
	d := Durable{}
	worldInit(&d)
	p := Project{ID: id(), Owner: "resident", Kind: "den", Finished: 1, House: &HomeInterior{Storage: 2, Capacity: 2, StorageSchema: 1}}
	d.Projects[p.ID] = p
	put := func(kind string) Toy {
		o := Toy{ID: id(), Kind: kind, Owner: p.Owner, House: p.ID, State: "stored"}.normal("host")
		d.Objects[o.ID] = o
		return o
	}
	wood := put("wood")
	for range 11 {
		put("wood")
	}
	if got := houseSpace(&d, p, "").Stored; got != 12 {
		t.Fatalf("12 pieces use %d slots", got)
	}
	require(t, changeMaterialStack(&d, p, wood.ID, Command{Value: "house-stack-split", X: 5}))
	stacks := materialStacks(houseItems(&d, p.ID, ""))
	if len(stacks) != 2 || len(stacks[0].IDs)+len(stacks[1].IDs) != 12 {
		t.Fatal(stacks)
	}
	require(t, changeMaterialStack(&d, p, stacks[0].IDs[0], Command{Value: "house-stack-merge", Text: stacks[1].IDs[0]}))
	if got := materialStacks(houseItems(&d, p.ID, "")); len(got) != 1 || len(got[0].IDs) != 12 {
		t.Fatal(got)
	}
	if canStore(&d, p.ID, Toy{ID: id(), Kind: "wood", Owner: p.Owner}) {
		t.Fatal("an existing stack bypassed the capacity limit")
	}
	shelf := put("shelf")
	require(t, canInstall(&d, p, shelf, "storage"))
	shelf.State = "installed"
	shelf.Interior = &InteriorPlacement{Room: "storage", X: 500, Y: 500}
	d.Objects[shelf.ID] = shelf
	s := houseSpace(&d, p, "")
	if s.Storage != 10 || s.Stored != 12 || s.Footprint != 2 || s.RoomSpace != 8 {
		t.Fatalf("shelf %+v", s)
	}
	if canInstall(&d, p, Toy{Kind: "shelf"}, "bedroom") == nil {
		t.Fatal("shelf supplied space for a duplicate")
	}
	for _, owner := range []string{"visitor", "other", ""} {
		o := put("wood")
		o.Owner = owner
		d.Objects[o.ID] = o
	}
	gift := put("wood")
	gift.Gift = true
	d.Objects[gift.ID] = gift
	if len(materialStacks(houseItems(&d, p.ID, ""))) != 2 || storageSlots(houseItems(&d, p.ID, "")) != 16 {
		t.Fatal("expected a bounded second stack and a separate gift")
	}
	m := installedState(shelf)
	m.Condition = 20
	shelf.Improvement = &m
	d.Objects[shelf.ID] = shelf
	if s = houseSpace(&d, p, ""); s.Storage != 2 || s.Stored != 16 || len(d.Objects) != 17 {
		t.Fatalf("wear changed possessions: %+v, %d", s, len(d.Objects))
	}
	if canStore(&d, p.ID, Toy{ID: id(), Kind: "cloth", Owner: p.Owner}) {
		t.Fatal("new unrelated storage allowed during overflow")
	}
}

func TestCannotEditStackWhileAnItemIsOnLoan(t *testing.T) {
	d := Durable{}
	worldInit(&d)
	p := Project{ID: id(), Owner: "resident", Kind: "den", Finished: 1, House: &HomeInterior{Storage: 4, Capacity: 2}}
	d.Projects[p.ID] = p
	first := Toy{ID: id(), Kind: "wood", House: p.ID, State: "stored", Owner: p.Owner}.normal("host")
	borrowed := first
	borrowed.ID = id()
	borrowed.Actor, borrowed.House, borrowed.State = p.Owner, "", "carried"
	d.Objects[first.ID], d.Objects[borrowed.ID] = first, borrowed
	d.Work[p.Owner] = Work{Object: borrowed.ID, ReturnHouse: p.ID, ReturnState: "stored"}
	if got := houseSpace(&d, p, "").Stored; got != 2 {
		t.Fatalf("loan did not retain its item slot: %d", got)
	}
	err := changeMaterialStack(&d, p, first.ID, Command{Value: "house-stack-split", X: 1})
	if err == nil || d.Objects[first.ID].Stack != "" || d.Objects[borrowed.ID].Stack != "" {
		t.Fatal("edited a stack that contains a borrowed unit")
	}
	interruptWork(&d, p.Owner)
	require(t, changeMaterialStack(&d, p, first.ID, Command{Value: "house-stack-split", X: 1}))
}

func TestMosaicKeepsFragmentsAndCanBeDisassembled(t *testing.T) {
	h := machine(t, "Gallery", "desktop")
	f := born(t, h, "Jenna")
	p := completeHouse(t, h, f, "community gallery", 400, 710)
	var originals []Toy
	for i := 1; i <= 3; i++ {
		rgb := strings.Repeat(fmt.Sprintf("%02x8940", i), 64)
		obj := perform(t, h, Command{Value: "pixel-import", Name: "8", Text: rgb, Reserve: true, X: 405, Y: 720}).(Toy)
		perform(t, h, Command{Value: "house-store", ID: f.ID, Other: p.ID, Target: obj.ID})
		originals = append(originals, perform(t, h, Command{Value: "inspect", Other: obj.ID}).(Toy))
	}
	ids := originals[0].ID + " " + originals[1].ID
	a := perform(t, h, Command{Value: "house-art-create", ID: f.ID, Other: p.ID, Name: "Autumn windows", Text: ids}).(Artwork)
	perform(t, h, Command{Value: "house-art-exhibit", Other: p.ID, Target: a.ID, Reserve: true})
	if _, err := h.world(Command{Value: "house-take", Other: p.ID, Target: originals[0].ID}); err == nil {
		t.Fatal("fragment moved while displayed")
	}
	if _, err := h.world(Command{Value: "house-art-create", ID: f.ID, Other: p.ID, Name: "Duplicate", Text: ids}); err == nil {
		t.Fatal("fragment displayed twice")
	}
	perform(t, h, Command{Value: "house-art-disassemble", Other: p.ID, Target: a.ID})
	view, err := h.houseView(p.ID)
	require(t, err)
	if len(view.Artwork) != 0 || len(view.Stacks) != 0 || len(view.Items) != 3 {
		t.Fatal("disassembly changed inventory")
	}
	for _, before := range originals {
		after := perform(t, h, Command{Value: "inspect", Other: before.ID}).(Toy)
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("changed fragment %s", before.ID)
		}
	}
}

func TestAutonomousArtworkUsesCarryAndKeepsOriginals(t *testing.T) {
	h := machine(t, "Artwork", "desktop")
	f := born(t, h, "Artist")
	p := completeHouse(t, h, f, "den", 400, 710)
	fragments := []Toy{}
	for i := 1; i <= 2; i++ {
		obj := perform(t, h, Command{Value: "pixel-import", Name: "8", Text: strings.Repeat(fmt.Sprintf("%02x8040", i), 64), Reserve: true, X: 405, Y: 720}).(Toy)
		perform(t, h, Command{Value: "house-store", Other: p.ID, ID: f.ID, Target: obj.ID})
		fragments = append(fragments, obj)
	}
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		d.HouseOccupants = map[string]string{f.ID: p.ID}
		d.Positions[f.ID] = [2]int{p.X - 100, p.Y}
		f := d.Residents[f.ID]
		l := f.life()
		l.Energy = 90
		if !organiseHouse(d, &f, &l) || d.Work[f.ID].Kind != "artwork" {
			t.Fatal("no autonomous artwork task")
		}
		carried := false
		for i := 0; i < 80 && d.Work[f.ID].Kind != ""; i++ {
			applyTask(d, &f, &l, d.Work[f.ID], h.ID)
			carried = carried || d.Objects[d.Work[f.ID].Object].State == "carried"
		}
		if !carried || len(houseArt(d, p.ID)) != 1 {
			t.Fatal("artwork did not complete through movement and carry")
		}
		for _, frag := range fragments {
			if got := d.Objects[frag.ID]; got.Pixels != frag.Pixels || got.Owner != f.ID || got.House != p.ID || got.State != "stored" {
				t.Fatal(got)
			}
		}
		return nil
	}))
}

func TestAutonomousOrganisationUsesCompatibleInstalledShelf(t *testing.T) {
	h := machine(t, "Inventory", "desktop")
	f := born(t, h, "Organiser")
	p := completeHouse(t, h, f, "den", 400, 710)
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		d.HouseOccupants = map[string]string{f.ID: p.ID}
		d.Positions[f.ID] = [2]int{p.X - 100, p.Y}
		shelf := Toy{ID: id(), Kind: "shelf", Owner: f.ID, House: p.ID, State: "installed", Interior: &InteriorPlacement{Room: "storage", X: 500, Y: 500}}.normal(h.ID)
		wood := Toy{ID: id(), Kind: "wood", Owner: f.ID, House: p.ID, State: "stored"}.normal(h.ID)
		d.Objects[shelf.ID], d.Objects[wood.ID] = shelf, wood
		f := d.Residents[f.ID]
		l := f.life()
		l.Energy = 90
		if !organiseHouse(d, &f, &l) || d.Work[f.ID].Kind != "organise" {
			t.Fatal("no autonomous shelf organisation")
		}
		carried := false
		for i := 0; i < 80 && d.Work[f.ID].Kind != ""; i++ {
			applyTask(d, &f, &l, d.Work[f.ID], h.ID)
			carried = carried || d.Objects[wood.ID].State == "carried"
		}
		got := d.Objects[wood.ID]
		if !carried || got.Owner != f.ID || got.State != "stored" || got.Interior == nil || got.Interior.Container != shelf.ID {
			t.Fatalf("item did not reach its shelf: %+v", got)
		}
		return nil
	}))
}

func TestVisitorStoresMaterialWithItsExactCustody(t *testing.T) {
	d := Durable{}
	worldInit(&d)
	p := Project{ID: id(), Owner: "resident", Kind: "den", Finished: 1, House: &HomeInterior{Storage: 1, Capacity: 2, StorageSchema: 1}}
	d.Projects[p.ID] = p
	d.HouseOccupants = map[string]string{p.Owner: p.ID}
	owned := Toy{ID: id(), Kind: "cloth", Owner: p.Owner, House: p.ID, State: "stored"}.normal("host")
	carry := Toy{ID: id(), Kind: "cloth", Actor: p.Owner, State: "carried"}.normal("host")
	d.Objects[owned.ID], d.Objects[carry.ID] = owned, carry
	d.Work[p.Owner] = Work{Kind: "visit", Phase: "visit-inside", Object: carry.ID, Project: p.ID}

	if err := storeVisitItem(&d, Command{ID: p.Owner}, p); err == nil || d.Work[p.Owner].Object != carry.ID {
		t.Fatal("full storage accepted an extra unit or lost its carry job")
	}
	p.House.Storage = 2
	require(t, storeVisitItem(&d, Command{ID: p.Owner}, p))
	stored := d.Objects[carry.ID]
	if stored.Owner != p.Owner || stored.Shared || stored.Actor != "" || houseSpace(&d, p, "").Stored != 2 {
		t.Fatalf("visitor storage disagreed with its capacity check: %+v", stored)
	}
	stacks := materialStacks(houseItems(&d, p.ID, ""))
	if len(stacks) != 1 || len(stacks[0].IDs) != 2 {
		t.Fatal(stacks)
	}
}
