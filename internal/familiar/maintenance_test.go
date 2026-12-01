package familiar

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUnattendedHouseholdRepairs(t *testing.T) {
	var clock atomic.Int64
	clock.Store(time.Now().Unix())
	before := simulationClock
	simulationClock = func() time.Time { return time.Unix(clock.Load(), 0) }
	defer func() { simulationClock = before }()
	h := machine(t, "Unattended repair household", "desktop")
	defer h.Close()
	var homes []Project
	for i, name := range []string{"Aster", "Bramble", "Cedar"} {
		f := born(t, h, name)
		homes = append(homes, completeHouse(t, h, f, "den", 250+220*i, 750))
	}
	workbench := supply(t, h, "bench", 250, 750)
	perform(t, h, Command{Value: "house-store", Other: homes[0].ID, Target: workbench.ID})
	require(t, h.DB.update(func(d *Durable) error {
		for _, p := range homes {
			c := condition(p)
			for part := range c.Parts {
				c.Parts[part] = 50
			}
			p.Condition = &c
			d.Projects[p.ID] = p
		}
		t := d.Objects[workbench.ID]
		v := installedState(t)
		v.Condition, v.Quality = 48, 79
		t.Improvement = &v
		d.Objects[t.ID] = t
		return nil
	}))
	hw := h.Probe.get()
	var progress, replenished, playAndRest, overall int
	require(t, h.DB.update(func(d *Durable) error {
		for step := 0; step < 1200; step++ {
			clock.Add(3)
			lastSupply := d.LastSupply
			h.advanceResidents(d, hw)
			if d.LastSupply != lastSupply {
				replenished++
			}
			recovered := true
			for _, p := range homes {
				_, value := worstRepair(d, d.Projects[p.ID])
				recovered = recovered && value > 90
				v := maintenanceStatus(d, d.Projects[p.ID])
				if v.Progress > 0 {
					progress++
				}
			}
			for _, f := range d.Residents {
				if contains([]string{"sleeping", "resting", "playing", "socialising"}, f.Schedule.Activity) {
					playAndRest++
				}
			}
			if recovered && overall == 0 {
				overall = step
			}
			if count, _ := looseUsage(d, ""); count > looseLimit(d) || len(d.Projects) > worldSettings(d).Limit {
				t.Fatal("world exceeded object limit")
			}
		}
		for _, p := range homes {
			if _, value := worstRepair(d, d.Projects[p.ID]); value <= 90 {
				t.Errorf("%s: %v", d.Residents[p.Owner].Name, maintenanceStatus(d, d.Projects[p.ID]))
			}
			if skills(d.Residents[p.Owner])["maintenance"] == 0 {
				t.Errorf("%s has no experience from repairs", p.Owner)
			}
		}
		v := installedState(d.Objects[workbench.ID])
		if v.Condition != 100 || v.Quality != 79 || v.LastMaintenance == 0 {
			t.Errorf("repair changed workbench identity or quality, or did not finish: %+v", v)
		}
		return nil
	}))
	if overall == 0 || progress == 0 || replenished == 0 || playAndRest == 0 {
		t.Fatalf("incomplete simulation: recovered=%d, progress=%d, replenished=%d, play/rest=%d", overall, progress, replenished, playAndRest)
	}
	t.Logf("3 houses restored above 90%% after %d simulated seconds, %d targeted replenishments, %d progress samples, %d play/rest/social resident ticks", 3*(overall+1), replenished, progress, playAndRest)
}

func TestVacantRepairLeavesPrivateInventoryAlone(t *testing.T) {
	h := machine(t, "Neighbour repairs", "desktop")
	f, g := born(t, h, "Away"), born(t, h, "Local")
	p := completeHouse(t, h, f, "den", 440, 750)
	private := supply(t, h, "wood", 440, 750)
	public := supply(t, h, "wood", 530, 750)
	perform(t, h, Command{Value: "house-store", Other: p.ID, Target: private.ID})
	require(t, h.DB.update(func(d *Durable) error {
		home := d.Projects[p.ID]
		c := condition(home)
		c.Parts["floor"] = 51
		home.Condition = &c
		v := houseSettings(home)
		v.Maintenance = "owner"
		home.House = &v
		d.Projects[p.ID] = home
		t := d.Objects[private.ID]
		t.Owner = f.ID
		d.Objects[t.ID] = t
		return nil
	}))
	for range 3 {
		runWorldStep(t, h, g.ID)
	}
	v, e := h.houseView(p.ID)
	require(t, e)
	if v.Structure.Improvement != nil {
		t.Fatal("owner-only house accepted unsolicited repair")
	}
	peer := machine(t, "Portable", "portable")
	enroll(t, h, peer)
	require(t, h.move(context.Background(), f.ID, peer.ID, "manual"))
	perform(t, h, Command{Value: "house-config", Other: p.ID, Text: `{"Storage":12,"Capacity":3,"Visitors":"owner","Maintenance":"local"}`})
	for range 34 {
		runWorldStep(t, h, g.ID)
	}
	v, e = h.houseView(p.ID)
	require(t, e)
	if v.Condition.Parts["floor"] != 100 || len(v.Items) != 1 || v.Items[0].ID != private.ID || len(v.Occupants) != 0 {
		t.Fatalf("condition, private inventory or occupancy incorrect: %+v %+v", v.Condition, v.Items)
	}
	if len(h.worldView("").Objects) != 1 || h.worldView("").Objects[0].ID == public.ID {
		t.Fatal("public repair material was not consumed")
	}
	found := false
	for _, event := range v.Interior.History {
		found = found || event.Actor == g.ID && event.Action == "completed maintenance" && event.Object == "floor"
	}
	if !found {
		t.Fatal("no durable repair contribution")
	}
}

func TestBlockedMaintenanceAndSeverity(t *testing.T) {
	h := machine(t, "Blocked repair", "desktop")
	f := born(t, h, "Aster")
	home := completeHouse(t, h, f, "den", 400, 700)
	perform(t, h, Command{Value: "settings", Text: `{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":true}`})
	require(t, h.DB.update(func(d *Durable) error {
		p := d.Projects[home.ID]
		c := condition(p)
		c.Parts["roof"] = 72
		p.Condition = &c
		d.Projects[p.ID] = p
		return nil
	}))
	for range 8 {
		runWorldStep(t, h, f.ID)
	}
	v, e := h.houseView(home.ID)
	require(t, e)
	if v.Maintenance.Urgency != "High priority" || v.Maintenance.Goal != "roof" || v.Maintenance.Blocked != "Automatic replenishment is disabled" || v.Maintenance.Missing["wood"] != 1 {
		t.Fatalf("incorrect maintenance diagnostics: %+v", v.Maintenance)
	}
	path := h.Dir
	h.Close()
	st, e := Open(path)
	require(t, e)
	defer st.Close()
	st.view(func(d *Durable) {
		if a := d.Projects[home.ID].Improvement; a == nil || a.Goal != "roof" {
			t.Error("blocked repair did not persist")
		}
	})
	if u := wearSettings(&Durable{}).urgency(49); !strings.EqualFold(u, "critical") {
		t.Fatal(u)
	}
}
