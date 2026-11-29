package familiar

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRelocatingReservedObjectRetargetsWithoutConsumption(t *testing.T) {
	a := machine(t, "Workshop", "desktop")
	f := born(t, a, "Resident")
	t1 := supply(t, a, "component", 100, 120)
	perform(t, a, Command{Value: "carry", ID: f.ID, Other: t1.ID})
	moved := perform(t, a, Command{Value: "desktop-move", Other: t1.ID, Name: "DISPLAY2", X: 755, Y: 845}).(Toy)
	if moved.ID != t1.ID || moved.Actor != f.ID || moved.State != "reserved" {
		t.Fatal("reservation changed", moved)
	}
	s := a.Summary().Residents[0].Scene
	if s.X != 755 || s.Y != 845 || s.TargetDisplay != "DISPLAY2" {
		t.Fatal("approach target did not update immediately", s)
	}
	advance(t, a, 18)
	if _, e := a.world(Command{Value: "desktop-move", Other: t1.ID, X: 300, Y: 500}); e == nil {
		t.Fatal("moved an object being carried")
	}
	perform(t, a, Command{Value: "drop", ID: f.ID})
	perform(t, a, Command{Value: "lock", Other: t1.ID})
	if _, e := a.world(Command{Value: "desktop-move", Other: t1.ID, X: 300, Y: 500}); e == nil {
		t.Fatal("moved a locked object")
	}
	b, e := os.ReadFile(filepath.Join(a.Dir, "host.json"))
	require(t, e)
	var d Durable
	require(t, json.Unmarshal(b, &d))
	if len(d.Objects) != 1 || d.Objects[t1.ID].Display != "DISPLAY2" || !d.Objects[t1.ID].Locked {
		t.Fatal("object placement was not saved")
	}
}

func TestDeskHoldPausesAndPlacementRetainsInventoryAndWork(t *testing.T) {
	a := machine(t, "Home", "desktop")
	f := born(t, a, "Resident")
	o := supply(t, a, "board", 90, 120)
	perform(t, a, Command{Value: "carry", ID: f.ID, Other: o.ID})
	perform(t, a, Command{Value: "desktop-hold", ID: f.ID})
	advance(t, a, 8)
	r := a.Summary().Residents[0]
	if r.Scene.Carry != nil || !a.residentHeld(f.ID) {
		t.Fatal("work advanced during pickup", r.Scene)
	}
	perform(t, a, Command{Value: "desktop-place", ID: f.ID, X: 240, Y: 590})
	if a.residentHeld(f.ID) || a.worldView(f.ID).Positions[f.ID] != ([2]int{240, 590}) {
		t.Fatal("placement did not resume from new position")
	}
	advance(t, a, 18)
	if a.Summary().Residents[0].Scene.Carry == nil {
		t.Fatal("work was abandoned")
	}
	if len(a.worldView(f.ID).Objects) != 1 || len(a.worldView(f.ID).Inventory) != 0 {
		t.Fatal("placement copied or stored the carried object")
	}
}

func TestMovedProjectDoesNotConsumeResourcesFromOldSite(t *testing.T) {
	a := machine(t, "Home", "desktop")
	f := born(t, a, "Resident")
	project := perform(t, a, Command{Value: "build", ID: f.ID, Name: "den", X: 100, Y: 100}).(Project)
	require(t, a.DB.update(func(d *Durable) error {
		worldInit(d)
		d.Work[f.ID] = Work{Project: project.ID, Phase: "build", X: 100, Y: 100, ToX: 100, ToY: 100}
		return nil
	}))
	perform(t, a, Command{Value: "desktop-move", Other: project.ID, X: 800, Y: 900})
	a.DB.view(func(d *Durable) {
		w := d.Work[f.ID]
		p := d.Projects[project.ID]
		if w.Phase != "site" || w.ToX != 800 || w.ToY != 900 || p.Stage != 0 || p.Work != 0 {
			t.Fatal(w, p)
		}
	})
}

func TestBuildAtRelocatedWorkbenchUsesItsDisplay(t *testing.T) {
	a := machine(t, "Home", "desktop")
	f := born(t, a, "Resident")
	bench := perform(t, a, Command{Value: "build", ID: f.ID, Name: "workbench", X: 100, Y: 100}).(Project)
	require(t, a.DB.update(func(d *Durable) error {
		bench.Stage = len(recipe(d, bench.Kind).Stages)
		bench.Finished = now()
		d.Projects[bench.ID] = bench
		return nil
	}))
	perform(t, a, Command{Value: "desktop-move", Other: bench.ID, Name: "DISPLAY2", X: 410, Y: 380})
	w := perform(t, a, Command{Value: "build", ID: f.ID, Name: "circuit", X: 100, Y: 100}).(Project)
	if w.Display != "DISPLAY2" || w.X != 410 || w.Y != 380 {
		t.Fatal("invention was placed away from its workshop", w)
	}
}
