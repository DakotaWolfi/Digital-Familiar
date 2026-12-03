package familiar

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestNeighboursDemonstration(t *testing.T) {
	h := steppedMachine(t, "Neighbourhood", "desktop")
	f, g := born(t, h, "Aster"), born(t, h, "Bramble")
	a, b := completeHouse(t, h, f, "den", 220, 760), completeHouse(t, h, g, "den", 720, 800)
	bench := completeHouse(t, h, f, "workbench", 490, 710)
	perform(t, h, Command{Value: "settings", Text: `{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false}`})
	cfg := `{"Mode":"primary"}`
	_, e := h.Do(context.Background(), Command{Action: "desktop-habitat-save", Text: cfg})
	require(t, e)
	if _, e := h.world(Command{Value: "visit-neighbour", ID: f.ID, Other: b.ID}); e == nil {
		t.Fatal("private neighbour admitted a visit")
	}
	perform(t, h, Command{Value: "house-config", Other: b.ID, Name: "Bramble's den", Text: `{"Storage":8,"Capacity":2,"Visitors":"local"}`})
	perform(t, h, Command{Value: "house-enter", ID: g.ID, Other: b.ID})
	perform(t, h, Command{Value: "visit-neighbour", ID: f.ID, Other: b.ID})
	for range 12 {
		runWorldStep(t, h, f.ID)
	}
	view, e := h.houseView(b.ID)
	require(t, e)
	if len(view.Occupants) != 2 {
		t.Fatal(view.Occupants)
	}
	perform(t, h, Command{Value: "house-outside", ID: f.ID, Other: b.ID})

	ball := supply(t, h, "ball", 240, 780)
	perform(t, h, Command{Value: "house-store", Other: a.ID, Target: ball.ID})
	perform(t, h, Command{Value: "visit-neighbour", ID: f.ID, Other: b.ID, Target: ball.ID})
	for range 25 {
		runWorldStep(t, h, f.ID)
	}
	view, e = h.houseView(b.ID)
	require(t, e)
	carried := false
	for _, v := range view.Occupants {
		if v.ID == f.ID && v.Scene.Carry != nil && v.Scene.Carry.ID == ball.ID && v.Scene.Carry.Owner == f.ID {
			carried = true
		}
	}
	if !carried {
		t.Fatal("visitor did not bring its own ball inside")
	}
	if _, err := h.world(Command{Value: "house-visit-store", Other: b.ID, ID: f.ID}); err == nil {
		t.Fatal("ordinary visitors cannot access personal storage")
	}
	perform(t, h, Command{Value: "house-outside", ID: f.ID, Other: b.ID})
	got := perform(t, h, Command{Value: "inspect", Other: ball.ID}).(Toy)
	if got.Owner != f.ID || got.House != a.ID || got.Actor != "" {
		t.Fatal(got)
	}

	cookie := supply(t, h, "cookie", 300, 700)
	perform(t, h, Command{Value: "house-store", Other: a.ID, Target: cookie.ID})
	perform(t, h, Command{Value: "gift-offer", ID: f.ID, Other: cookie.ID, Target: g.ID})
	for range 25 {
		runWorldStep(t, h, f.ID)
	}
	gifts := h.worldView(f.ID).Gifts
	if len(gifts) != 1 || gifts[0].Object != cookie.ID || gifts[0].Phase != "offered" {
		t.Fatal(gifts)
	}
	view, e = h.houseView(b.ID)
	require(t, e)
	if len(view.Occupants) != 2 {
		t.Fatal(view.Occupants)
	}
	perform(t, h, Command{Value: "gift-respond", ID: g.ID, Target: f.ID, Other: cookie.ID, Reserve: true})
	view, e = h.houseView(b.ID)
	require(t, e)
	if len(view.Items) != 1 || view.Items[0].ID != cookie.ID || view.Items[0].Owner != g.ID || view.Items[0].OwnerLabel != g.Name {
		t.Fatal(view.Items)
	}
	perform(t, h, Command{Value: "eat", ID: g.ID, Other: cookie.ID})
	for range 5 {
		runWorldStep(t, h, g.ID)
	}
	gAfter, _ := h.resident(g.ID)
	if gAfter.life().FoodLikes["cookie"] != 1 {
		t.Fatal("cookie not consumed")
	}
	if _, e := h.world(Command{Value: "inspect", Other: cookie.ID}); e == nil {
		t.Fatal("duplicate cookie")
	}
	perform(t, h, Command{Value: "desktop-move", Other: b.ID, X: 155, Y: 210, Name: "desk"})
	perform(t, h, Command{Value: "house-outside", ID: f.ID, Other: b.ID})
	h.DB.view(func(d *Durable) {
		e := d.HouseExits[f.ID]
		if e.House != b.ID || e.HouseX != 155 || e.HouseY != 210 || e.Display != "desk" || !posValid(e.X, e.Y) || e.X == 155 {
			t.Error(e)
		}
	})

	perform(t, h, Command{Value: "house-workshop-access", Other: bench.ID, Target: g.ID, Reserve: true})
	perform(t, h, Command{Value: "house-outside", ID: g.ID, Other: b.ID})
	part, gem := supply(t, h, "component", 400, 690), supply(t, h, "crystal", 540, 750)
	require(t, h.DB.update(func(d *Durable) error {
		x, y := d.Objects[part.ID], d.Objects[gem.ID]
		x.Owner, y.Owner = f.ID, g.ID
		d.Objects[part.ID], d.Objects[gem.ID] = x, y
		return nil
	}))
	pr := perform(t, h, Command{Value: "build", ID: f.ID, Name: "led", Target: bench.ID}).(Project)
	perform(t, h, Command{Value: "invite", ID: f.ID, Other: pr.ID, Target: g.ID})
	for range 35 {
		runWorldStep(t, h, f.ID)
		runWorldStep(t, h, g.ID)
	}
	crafted, e := h.houseView(bench.ID)
	require(t, e)
	if len(crafted.Items) != 1 || crafted.Items[0].ID != pr.ID || crafted.Items[0].CraftedBy == "" || len(crafted.Projects) != 0 {
		t.Fatal(crafted)
	}
	for _, tID := range []string{part.ID, gem.ID} {
		if _, e := h.world(Command{Value: "inspect", Other: tID}); e == nil {
			t.Fatal("ingredient survived crafting")
		}
	}
	names := map[string]bool{}
	for _, ev := range crafted.Interior.History {
		if ev.Action == "used material" {
			names[ev.Name] = true
		}
	}
	if !names[f.Name] || !names[g.Name] {
		t.Fatal(crafted.Interior.History)
	}

	perform(t, h, Command{Value: "pixel-config", Text: `{"Enabled":true,"Source":"image","Interval":30,"Size":4,"Stored":4}`})
	rejection := perform(t, h, Command{Value: "pixel-request", ID: f.ID}).(PixelStatus)
	if rejection.Available || rejection.LastAttempt == 0 || !strings.Contains(rejection.Reason, "Approve") {
		t.Fatal(rejection)
	}
	rgb := strings.Repeat("ef915c", 16)
	raw, _ := json.Marshal([]ImagePatch{{RGB: rgb, Size: 4, X: 460, Y: 660}})
	perform(t, h, Command{Value: "pixel-source", Name: "image", Text: string(raw), Reserve: true})
	perform(t, h, Command{Value: "settings", Text: `{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":true}`})
	require(t, h.withFamiliar(f.ID, func(v *Familiar) error { v.Schedule.Activity = "standing"; return nil }))
	for range 26 {
		runWorldStep(t, h, f.ID)
	}
	pixels := perform(t, h, Command{Value: "pixel-status"}).(PixelStatus)
	if pixels.LastSuccess == 0 || pixels.Count != 1 {
		t.Fatal(pixels)
	}
	fragment := Toy{}
	h.DB.view(func(d *Durable) {
		for _, o := range d.Objects {
			if o.Kind == "pixel" {
				fragment = o
			}
		}
	})
	if fragment.Pixels != rgb || fragment.PixelSource != "image" || fragment.House == "" || fragment.PixelPortable {
		t.Fatal(fragment)
	}
	const collarText = `{"Style":"cyber","Primary":"#aa8946","Secondary":"#662f78","Buckle":"#efafaa","Glow":"#91aed6","Tag":"circle"}`
	_, e = h.Do(context.Background(), Command{Action: "palette", ID: f.ID, Text: collarText})
	require(t, e)
	_, e = h.Do(context.Background(), Command{Action: "rename", ID: f.ID, Name: "Åster"})
	require(t, e)
	// Read the persisted snapshot from a new Store after stopping the host.
	dir := h.Dir
	h.Close()
	reopened, e := Open(dir)
	require(t, e)
	defer reopened.Close()
	reopened.view(func(d *Durable) {
		if d.Config.Desktop.Mode != "primary" || CollarOf(d.Residents[f.ID]).Primary != "#aa8946" || d.Residents[f.ID].Name != "Åster" || d.Objects[pr.ID].House != bench.ID || d.Objects[fragment.ID].Pixels != rgb {
			t.Error("restart lost settings, identities, or objects")
		}
	})
}

func TestCollarSurvivesAuthenticatedMigration(t *testing.T) {
	a, b := machine(t, "A", "general"), machine(t, "B", "general")
	enroll(t, a, b)
	f := born(t, a, "River")
	_, e := a.Do(context.Background(), Command{Action: "palette", ID: f.ID, Text: `{"Style":"fabric","Primary":"#fae6d6","Secondary":"#1a111e","Buckle":"#e2996d","Glow":"#9adef0","Tag":"none"}`})
	require(t, e)
	require(t, a.move(context.Background(), f.ID, b.ID, "accessory test"))
	got, ok := b.resident(f.ID)
	if !ok || CollarOf(got).Style != "fabric" || activeCount(f.ID, a, b) != 1 {
		t.Fatal("collar or authority was lost")
	}
}

func TestTidyingWaitsForRest(t *testing.T) {
	h := machine(t, "Quiet den", "desktop")
	f := born(t, h, "River")
	completeHouse(t, h, f, "den", 220, 700)
	ball := supply(t, h, "ball", 350, 720)
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		res := d.Residents[f.ID]
		l := res.life()
		l.Since = now() - 25
		res.Schedule.Activity = "resting"
		if startTidy(d, &res, &l, h.ID) {
			t.Fatal("tidying interrupted rest")
		}
		res.Schedule.Activity = "sitting"
		if !startTidy(d, &res, &l, h.ID) || d.Work[f.ID].Object != ball.ID {
			t.Fatal("tidying did not resume after rest")
		}
		return nil
	}))
}
