package familiar

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func perform(t *testing.T, h *Host, cmd Command) any {
	t.Helper()
	cmd.Action = "world"
	v, e := h.Do(context.Background(), cmd)
	require(t, e)
	return v
}
func advance(t *testing.T, h *Host, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		require(t, h.DB.update(func(d *Durable) error {
			for k, f := range d.Residents {
				f.Schedule.Next = 0
				d.Residents[k] = f
			}
			return nil
		}))
		h.tick()
	}
}
func supply(t *testing.T, h *Host, k string, x, y int) Toy {
	t.Helper()
	return perform(t, h, Command{Value: "place", Name: k, X: x, Y: y}).(Toy)
}

func TestWorldObjectsCarryPersistAndTravel(t *testing.T) {
	a, b := machine(t, "Workshop", "desktop"), machine(t, "Pocket", "portable")
	enroll(t, a, b)
	f, g := born(t, a, "A"), born(t, a, "B")
	perform(t, a, Command{Value: "settings", Text: `{"Limit":40,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false}`})
	legacy := supply(t, a, "component", 30, 510)
	perform(t, a, Command{Value: "move", Other: legacy.ID, X: 125, Y: 780})
	perform(t, a, Command{Value: "hide", Other: legacy.ID})
	inspect := perform(t, a, Command{Value: "inspect", Other: legacy.ID}).(Toy)
	if !inspect.Hidden || inspect.Y != 780 || inspect.Host != a.ID {
		t.Fatal(inspect)
	}
	perform(t, a, Command{Value: "show", Other: legacy.ID})
	var wg sync.WaitGroup
	successes := make(chan string, 2)
	for _, fid := range []string{f.ID, g.ID} {
		wg.Add(1)
		go func(fid string) {
			defer wg.Done()
			if _, e := a.world(Command{Value: "carry", ID: fid, Other: legacy.ID}); e == nil {
				successes <- fid
			}
		}(fid)
	}
	wg.Wait()
	close(successes)
	winners := []string{}
	for f := range successes {
		winners = append(winners, f)
	}
	if len(winners) != 1 {
		t.Fatal("duplicate reservation", winners)
	}
	holder := winners[0]
	advance(t, a, 14)
	s := a.Summary()
	found := false
	for _, f := range s.Residents {
		if f.ID == holder && f.Scene.Carry != nil && f.Scene.Carry.ID == legacy.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("held object missing from resident's scene")
	}
	perform(t, a, Command{ID: holder, Value: "carry-to", X: 850, Y: 375})
	advance(t, a, 14)
	perform(t, a, Command{ID: holder, Value: "drop"})
	inspect = perform(t, a, Command{Value: "inspect", Other: legacy.ID}).(Toy)
	if inspect.Actor != "" || inspect.State != "available" || inspect.X != 850 || inspect.Y != 375 {
		t.Fatal(inspect)
	}
	perform(t, a, Command{ID: holder, Value: "give", Other: legacy.ID})
	require(t, a.move(context.Background(), holder, b.ID, "exploration"))
	got := b.worldView(holder)
	if len(got.Inventory) != 1 || got.Inventory[0].ID != legacy.ID || len(a.worldView("").Objects) != 0 {
		t.Fatal("inventory was duplicated or lost")
	}
	require(t, b.move(context.Background(), holder, a.ID, "home"))
	got = a.worldView(holder)
	if len(got.Inventory) != 1 || len(b.worldView(holder).Inventory) != 0 {
		t.Fatal("inventory return inconsistent")
	}
	same, e := os.ReadFile(filepath.Join(a.Dir, "host.json"))
	require(t, e)
	var durable Durable
	require(t, json.Unmarshal(same, &durable))
	if items := inventory(durable.Residents[holder]); len(items) != 1 || items[0].ID != legacy.ID {
		t.Fatal("missing durable inventory")
	}
}

func TestCooperativeConstructionPauseAndMigration(t *testing.T) {
	a, b := machine(t, "Workshop", "desktop"), machine(t, "Away", "portable")
	enroll(t, a, b)
	f, g := born(t, a, "Tüftler"), born(t, a, "Helper")
	perform(t, a, Command{Value: "settings", Text: `{"Limit":40,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false}`})
	p := perform(t, a, Command{Value: "build", ID: f.ID, Name: "shelter", X: 500, Y: 750}).(Project)
	perform(t, a, Command{Value: "invite", ID: f.ID, Other: p.ID, Target: g.ID})
	for i := 0; i < 4; i++ {
		supply(t, a, "wood", 470+i*20, 730)
	}
	supply(t, a, "metal", 560, 810)
	advance(t, a, 1)
	// Cooperation should reserve different pieces in the same store transaction.
	view := a.worldView("")
	actors := map[string]bool{}
	for _, obj := range view.Objects {
		if obj.Actor != "" {
			actors[obj.Actor] = true
		}
	}
	if len(actors) != 2 {
		t.Fatal("helpers did not reserve different materials", view.Objects)
	}
	perform(t, a, Command{Value: "pause", ID: f.ID, Other: p.ID})
	advance(t, a, 5)
	view = a.worldView("")
	if view.Projects[0].Stage != 0 || len(view.Objects) != 5 {
		t.Fatal("pause consumed supplies")
	}
	for _, obj := range view.Objects {
		if obj.Actor != "" {
			t.Fatal("pause leaked reservation")
		}
	}
	perform(t, a, Command{Value: "resume", ID: f.ID, Other: p.ID})
	advance(t, a, 11)
	require(t, a.move(context.Background(), f.ID, b.ID, "exploration"))
	if len(b.worldView(f.ID).Projects) > 0 {
		t.Fatal("host-local project migrated")
	}
	state, e := os.ReadFile(filepath.Join(a.Dir, "host.json"))
	require(t, e)
	var d Durable
	require(t, json.Unmarshal(state, &d))
	if d.Projects[p.ID].ID == "" || len(d.Projects[p.ID].Contributors) == 0 {
		t.Fatal("durable progress lost")
	}
	require(t, b.move(context.Background(), f.ID, a.ID, "home"))
	advance(t, a, 62)
	view = a.worldView("")
	if len(view.Projects) != 1 || view.Projects[0].Finished == 0 || len(view.Projects[0].Contributors) < 2 {
		t.Fatal("cooperative shelter not complete", view.Projects)
	}
	for _, o := range view.Objects {
		if o.Kind == "wood" || o.Kind == "metal" {
			t.Fatal("completed project left materials unconsumed", o)
		}
	}
	for _, who := range []string{f.ID, g.ID} {
		res, _ := a.resident(who)
		found := false
		for _, mem := range res.Memories {
			if mem.Kind == "achievement" && mem.Other == p.ID {
				found = true
			}
		}
		if !found {
			t.Fatal("cooperative achievement missing")
		}
	}
}
func TestDiscoverWorkshopAndWorldLimit(t *testing.T) {
	a := machine(t, "Offline workbench", "desktop")
	f := born(t, a, "Engineer")
	if _, e := a.world(Command{ID: f.ID, Value: "build", Name: "led", X: 500, Y: 730}); e == nil {
		t.Fatal("crafting allowed without workbench")
	}
	e := a.DB.update(func(d *Durable) error {
		worldInit(d)
		d.Projects["bench"] = Project{ID: "bench", Kind: "workbench", Owner: f.ID, Finished: 1, X: 510, Y: 710}
		d.WorldSettings = &WorldSettings{Limit: 5, Discovery: 0, Carry: 1, Storage: 5}
		return nil
	})
	require(t, e)
	supply(t, a, "component", 510, 710)
	supply(t, a, "crystal", 510, 710)
	p := perform(t, a, Command{Value: "build", ID: f.ID, Name: "led", X: 10, Y: 20}).(Project)
	if p.X != 510 || p.Y != 710 {
		t.Fatal("invention not at workbench")
	}
	advance(t, a, 47)
	view := a.worldView(f.ID)
	if len(view.Projects) != 1 || len(view.Objects) != 1 || view.Objects[0].Kind != "led" {
		t.Fatal("crafting did not produce usable item:", view)
	}
	perform(t, a, Command{ID: f.ID, Value: "give", Other: view.Objects[0].ID})
	perform(t, a, Command{Value: "settings", Text: `{"Limit":5,"Discovery":100,"Carry":1,"Storage":5,"Autonomous":false}`})
	perform(t, a, Command{ID: f.ID, Value: "suggest"})
	advance(t, a, 1)
	view = a.worldView(f.ID)
	if len(view.Inventory) != 1 || view.Inventory[0].Kind != "led" || len(view.Objects) < 1 {
		t.Fatal("offline inventory or discovery missing", view)
	}
	for i := len(view.Objects) + len(view.Projects); i < view.Settings.Limit; i++ {
		supply(t, a, "stone", 500, 600)
	}
	if _, e := a.world(Command{Value: "place", Name: "stone", X: 500, Y: 601}); e == nil {
		t.Fatal("world exceeded configured cap")
	}
}
