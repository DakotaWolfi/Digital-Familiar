package familiar

import (
	"testing"
	"time"
)

func TestHomeImprovementDemonstration(t *testing.T) {
	makingFriendsClock(t)
	h := machine(t, "Fixture workshop", "desktop")
	a, b, c := born(t, h, "Aster"), born(t, h, "Bramble"), born(t, h, "Cedar")
	home := completeHouse(t, h, a, "den", 430, 730)
	perform(t, h, Command{Value: "house-config", Other: home.ID, Text: `{"Storage":12,"Capacity":3,"Visitors":"local"}`})
	perform(t, h, Command{Value: "settings", Text: `{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":true}`})
	perform(t, h, Command{Value: "pixel-config", Text: `{"Enabled":false,"Source":"procedural","Size":8,"Stored":4,"Interval":90}`})
	furniture := supply(t, h, "cushion", 460, 720)
	ball := supply(t, h, "ball", 500, 740)
	wood := supply(t, h, "wood", 420, 740)
	spareWood := supply(t, h, "wood", 440, 740)
	for _, o := range []Toy{furniture, ball, wood, spareWood} {
		perform(t, h, Command{Value: "house-store", Other: home.ID, Target: o.ID})
	}
	perform(t, h, Command{Value: "house-item-state", Other: home.ID, Target: spareWood.ID, Name: "lock"})
	stone := supply(t, h, "stone", 530, 750)
	require(t, h.DB.update(func(d *Durable) error {
		// Digging can add materials even when world discovery is disabled.
		habitat := habitatSettings(d)
		habitat.Digging = false
		d.Habitat = &habitat
		o := d.Objects[stone.ID]
		o.Owner = b.ID
		d.Objects[stone.ID] = o
		return nil
	}))
	perform(t, h, Command{Value: "house-position", Other: home.ID, Target: furniture.ID, Name: "bedroom", X: 630, Y: 605})
	perform(t, h, Command{Value: "house-item-state", Other: home.ID, Target: furniture.ID, Name: "lock"})
	if _, e := h.world(Command{Value: "house-position", Other: home.ID, Target: furniture.ID, Name: "pantry", X: 700, Y: 200}); e == nil {
		t.Fatal("moved a locked object")
	}
	for _, id := range []string{a.ID, c.ID} {
		perform(t, h, Command{Value: "house-visit", Other: home.ID, ID: id})
	}
	perform(t, h, Command{Value: "house-wear", Other: home.ID, Text: `{"Speed":1200,"Minimum":54}`})
	for range 3 {
		perform(t, h, Command{Value: "house-wear-step", Other: home.ID})
	}
	v, e := h.houseView(home.ID)
	require(t, e)
	if v.Condition.Level != 1 || v.Overall >= 100 || v.Condition.Parts["roof"] != 70 {
		t.Fatal(v.Condition)
	}
	runWorldStep(t, h, a.ID)
	v, e = h.houseView(home.ID)
	require(t, e)
	if v.Structure.Improvement == nil || v.Structure.Improvement.Goal != "roof" {
		t.Fatal("no autonomous repair", v.Structure.Improvement)
	}
	perform(t, h, Command{Value: "house-help", Other: home.ID, Target: b.ID})
	for range 30 {
		runWorldStep(t, h, a.ID)
		var repaired bool
		h.DB.view(func(d *Durable) {
			p := d.Projects[home.ID]
			repaired = p.Improvement == nil && condition(p).Parts["roof"] == 100
		})
		if repaired {
			break
		}
		runWorldStep(t, h, b.ID)
	}
	v, e = h.houseView(home.ID)
	require(t, e)
	if v.Structure.Improvement != nil || v.Condition.Parts["roof"] != 100 {
		t.Fatal(v.Structure.Improvement, v.Condition)
	}
	actors := map[string]bool{}
	for _, ev := range v.Interior.History {
		if ev.Action == "contributed" {
			actors[ev.Actor] = true
		}
	}
	if !actors[a.ID] || !actors[b.ID] {
		t.Fatal(v.Interior.History)
	}
	occupants := map[string]bool{}
	for _, f := range v.Occupants {
		occupants[f.ID] = true
	}
	if len(v.Occupants) != 2 || !occupants[a.ID] || !occupants[c.ID] {
		t.Fatalf("roof repair changed occupants: got %v, want %s and %s", occupants, a.ID, c.ID)
	}
	h.DB.view(func(d *Durable) {
		for _, material := range []Toy{wood, stone} {
			if _, exists := d.Objects[material.ID]; exists {
				t.Errorf("roof repair did not consume %s %s", material.Kind, material.ID)
			}
		}
		for _, item := range []Toy{furniture, ball, spareWood} {
			if got := d.Objects[item.ID]; got.House != home.ID || got.Owner != a.ID || got.State != "stored" {
				t.Errorf("roof repair changed custody of %s %s: %+v", item.Kind, item.ID, got)
			}
		}
	})
	perform(t, h, Command{Value: "settings", Text: `{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false}`})
	for _, kind := range []string{"wood", "wood", "cloth"} {
		o := supply(t, h, kind, 430, 730)
		perform(t, h, Command{Value: "house-store", Other: home.ID, Target: o.ID})
	}
	perform(t, h, Command{Value: "house-improve", Other: home.ID, Name: "expand"})
	for range 24 {
		runWorldStep(t, h, a.ID)
	}
	perform(t, h, Command{Value: "house-position", Other: home.ID, Target: ball.ID, Name: "playroom", X: 460, Y: 450})
	v, e = h.houseView(home.ID)
	require(t, e)
	if v.Condition.Level != 2 || v.Structure.ID != home.ID || v.Structure.Owner != a.ID || v.Interior.Storage != 20 || len(v.Items) != 3 {
		t.Fatal(v)
	}
	for _, o := range v.Items {
		switch o.ID {
		case furniture.ID:
			if !o.Locked || o.Interior.X != 630 || o.Interior.Room != "bedroom" {
				t.Fatal(o)
			}
		case ball.ID:
			if o.Interior.Room != "playroom" || o.Interior.Y != 450 {
				t.Fatal(o)
			}
		case spareWood.ID:
			if !o.Locked || o.Owner != a.ID || o.State != "stored" {
				t.Fatal(o)
			}
		default:
			t.Fatal(o)
		}
	}
	dir := h.Dir
	h.Close()
	s, e := Open(dir)
	require(t, e)
	defer s.Close()
	s.view(func(d *Durable) {
		p := d.Projects[home.ID]
		if condition(p).Level != 2 || condition(p).Parts["roof"] != 100 || d.Objects[ball.ID].Interior.Room != "playroom" || d.HouseOccupants[c.ID] != home.ID {
			t.Error("house state did not survive restart")
		}
	})
}

func TestInstalledWorkshopUsesExistingCrafting(t *testing.T) {
	h := machine(t, "House workshop", "desktop")
	f := born(t, h, "Rook")
	p := completeHouse(t, h, f, "den", 410, 730)
	for _, kind := range []string{"wood", "metal"} {
		supply(t, h, kind, 440, 730)
	}
	perform(t, h, Command{Value: "house-improve", Other: p.ID, Name: "workshop area"})
	for range 24 {
		runWorldStep(t, h, f.ID)
	}
	v, e := h.houseView(p.ID)
	require(t, e)
	if !v.Workshop || v.Condition.Parts["equipment"] != 100 {
		t.Fatal(v)
	}
	r := perform(t, h, Command{Value: "build", ID: f.ID, Name: "led", Target: p.ID}).(Project)
	if r.Workshop != p.ID {
		t.Fatal(r)
	}
}

func TestActiveWearAndHouseOrganisation(t *testing.T) {
	h := machine(t, "House wear", "desktop")
	f := born(t, h, "Rook")
	home := completeHouse(t, h, f, "den", 500, 760)
	puzzle := supply(t, h, "puzzle", 530, 760)
	perform(t, h, Command{Value: "house-store", Other: home.ID, Target: puzzle.ID})
	perform(t, h, Command{Value: "house-enter", Other: home.ID, ID: f.ID})
	require(t, h.DB.update(func(d *Durable) error {
		cfg := WearSettings{Speed: 1, Minimum: 42}
		d.Wear = &cfg
		advanceHouseWear(d, 30*time.Minute)
		if condition(d.Projects[home.ID]).Parts["roof"] != 100 {
			t.Fatal("degraded too soon")
		}
		advanceHouseWear(d, 30*time.Minute)
		if condition(d.Projects[home.ID]).Parts["roof"] != 99 {
			t.Fatal("expected gradual wear")
		}
		cfg.Speed = 0
		advanceHouseWear(d, 100*time.Hour)
		if condition(d.Projects[home.ID]).Parts["roof"] != 99 {
			t.Fatal("disabled wear")
		}
		cfg.Speed = 4
		advanceHouseWear(d, 100*time.Hour)
		if condition(d.Projects[home.ID]).Parts["roof"] != 42 {
			t.Fatal("wear floor")
		}
		return nil
	}))
	require(t, h.DB.update(func(d *Durable) error {
		f := d.Residents[f.ID]
		l := f.life()
		l.Energy = 85
		if !organiseHouse(d, &f, &l) {
			t.Fatal("no organisation activity")
		}
		for i := 0; i < 80 && d.Work[f.ID].Kind != ""; i++ {
			applyTask(d, &f, &l, d.Work[f.ID], h.ID)
		}
		if d.Objects[puzzle.ID].Interior == nil || d.Objects[puzzle.ID].Interior.Room != "playroom" {
			t.Fatal("wrong room")
		}
		if organiseHouse(d, &f, &l) {
			t.Fatal("organisation ignored cooldown")
		}
		return nil
	}))
	// A reopen reads the persisted wear, without wall-clock catchup.
	h.Close()
	s, e := Open(h.Dir)
	require(t, e)
	defer s.Close()
	s.view(func(d *Durable) {
		if condition(d.Projects[home.ID]).Parts["roof"] != 42 {
			t.Error("reopen changed condition")
		}
	})
}

func TestShelfPlacementAndCancellationKeepObjectIDs(t *testing.T) {
	h := machine(t, "Containers", "desktop")
	f := born(t, h, "Rook")
	p := completeHouse(t, h, f, "den", 450, 700)
	shelf := supply(t, h, "shelf", 500, 700)
	wood := supply(t, h, "wood", 530, 740)
	for _, o := range []Toy{shelf, wood} {
		perform(t, h, Command{Value: "house-store", Other: p.ID, Target: o.ID})
	}
	perform(t, h, Command{Value: "house-install", Other: p.ID, Target: shelf.ID, X: 720, Y: 450})
	perform(t, h, Command{Value: "house-position", Other: p.ID, Target: wood.ID, Name: "storage", Text: shelf.ID, X: 600, Y: 600})
	if _, err := h.world(Command{Value: "house-take", Other: p.ID, Target: shelf.ID}); err == nil {
		t.Fatal("moved a full shelf outside")
	}
	perform(t, h, Command{Value: "house-improve", Other: p.ID, Name: "storage chest"})
	perform(t, h, Command{Value: "house-material", ID: f.ID, Other: p.ID, Target: wood.ID})
	for range 10 {
		runWorldStep(t, h, f.ID)
	}
	v := perform(t, h, Command{Value: "inspect", Other: wood.ID}).(Toy)
	if v.ReservedFor != p.ID {
		t.Fatal(v)
	}
	perform(t, h, Command{Value: "house-cancel-improvement", Other: p.ID})
	v = perform(t, h, Command{Value: "inspect", Other: wood.ID}).(Toy)
	if v.ReservedFor != "" || v.ID != wood.ID || v.Interior.Container != shelf.ID {
		t.Fatal(v)
	}
}
