package familiar

import (
	"reflect"
	"testing"
)

func TestMixedOwnerCrystalStacksPreserveAccessAndRecords(t *testing.T) {
	h := machine(t, "Storage", "desktop")
	a, b := born(t, h, "Aster"), born(t, h, "Birch")
	p := completeHouse(t, h, a, "shelter", 400, 710)
	items := map[string]Toy{}
	crystal := func(id, owner, origin string) Toy {
		return Toy{ID: id, Host: h.ID, House: p.ID, State: "stored", Owner: owner, Kind: "crystal", ResourceOrigin: origin}
	}
	items["a"] = crystal("a", a.ID, "dug up")
	manual := crystal("b", b.ID, "visitor discovery")
	manual.Shared = true
	manual.Interior = &InteriorPlacement{Room: "treasures", X: 500, Y: 400, Manual: true}
	items["b"] = manual
	common := crystal("c", a.ID, "resource expedition")
	common.ResourceRarity = "common"
	items["c"] = common
	gift := crystal("gift", a.ID, "friendship gift")
	gift.Gift = true
	items["gift"] = gift
	uncommon := crystal("rare", a.ID, "resource expedition")
	uncommon.ResourceRarity = "uncommon"
	items["rare"] = uncommon
	worn := crystal("worn", a.ID, "discovery")
	worn.Durability = 70
	items["worn"] = worn
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		p.Helpers = []string{b.ID}
		d.Projects[p.ID] = p
		for id, item := range items {
			d.Objects[id] = item
		}
		if projectMaterial(d, manual, a.ID, p.ID) || projectMaterial(d, gift, a.ID, p.ID) {
			t.Fatal("foreign or gifted material became eligible")
		}
		if !projectMaterial(d, manual, b.ID, p.ID) {
			t.Fatal("the item's owner lost access")
		}
		if !hasImprovementMaterials(d, p, a.ID, map[string]int{"crystal": 4}) ||
			hasImprovementMaterials(d, p, a.ID, map[string]int{"crystal": 5}) {
			t.Fatal("material availability did not count each authorized unit")
		}
		life := a.life()
		if beginWork(d, &a, &life, manual, p.ID, "inspect") == nil {
			t.Fatal("mixed-owner stack granted retrieval of a foreign unit")
		}
		return nil
	}))
	v, err := h.houseView(p.ID)
	require(t, err)
	if v.Space.Stored != 6 || len(v.InventoryGroups) != 3 ||
		!reflect.DeepEqual(v.InventoryGroups[0].IDs, []string{"a", "b", "c", "gift"}) ||
		v.StackRestrictions[gift.ID] != "Gift excluded from batch editing" {
		t.Fatalf("unexpected grouping: slots %d, groups %+v, restrictions %v", v.Space.Stored, v.InventoryGroups, v.StackRestrictions)
	}
	require(t, h.DB.update(func(d *Durable) error {
		require(t, changeMaterialStack(d, p, "a", Command{Value: "house-stack-split", X: 1}))
		require(t, changeMaterialStack(d, p, "a", Command{Value: "house-stack-merge", Text: "b"}))
		for id, prev := range items {
			got := d.Objects[id]
			got.Stack = prev.Stack
			if !reflect.DeepEqual(got, prev) {
				t.Fatalf("editing a batch changed member %s: %+v", id, got)
			}
		}
		return nil
	}))
}

func TestShelfCountsPhysicalSlotsIndependentlyOfInventoryGroups(t *testing.T) {
	d := Durable{}
	worldInit(&d)
	p := Project{ID: "den", Kind: "den", Finished: 1, Owner: "owner"}
	d.Projects[p.ID] = p
	box := Toy{ID: "chest", Kind: "chest", House: p.ID, State: "installed"}
	d.Objects[box.ID] = box
	crystal := func(id string, at *InteriorPlacement) Toy {
		return Toy{ID: id, Kind: "crystal", House: p.ID, State: "stored", Interior: at}
	}
	at := &InteriorPlacement{Room: "storage", Container: box.ID}
	d.Objects["a"] = crystal("a", at)
	d.Objects["b"] = crystal("b", at)
	d.Objects["floor"] = crystal("floor", nil)
	for _, id := range []string{"c", "d", "e", "f", "g"} {
		d.Objects[id] = Toy{ID: id, Kind: "ball", House: p.ID, State: "stored", Interior: at}
	}
	items := houseItems(&d, p.ID, "")
	stacks, contents := inspectStorage(&d, items, p.ID)
	if got := contents[box.ID]; got != (ContainerSpace{Items: 7, Stored: 7, Capacity: 6}) {
		t.Fatalf("wrong chest accounting: %+v", got)
	}
	if len(stacks) != 2 || stacks[0].MergeClass == stacks[1].MergeClass || len(inventoryGroups(items)) != 1 {
		t.Fatal("physical and visual grouping did not respect the chest boundary")
	}
	require(t, changeMaterialStack(&d, p, "a", Command{Value: "house-stack-split", X: 1}))
	if containerRoom(&d, box, d.Objects["floor"]) || !containerRoom(&d, box, d.Objects["a"]) {
		t.Fatal("overfull chest mishandled an addition or reposition")
	}
	if got := storageSlots(containerItems(&d, box, "")); got != 7 {
		t.Fatalf("visual split changed occupancy: %d", got)
	}
}
