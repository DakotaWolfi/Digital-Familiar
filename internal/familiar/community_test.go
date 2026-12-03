package familiar

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestLittleArchitectsAndExplorersDemonstration(t *testing.T) {
	var clock atomic.Int64
	clock.Store(time.Now().Unix())
	before := simulationClock
	simulationClock = func() time.Time { return time.Unix(clock.Load(), 0) }
	defer func() { simulationClock = before }()
	h := steppedMachine(t, "Household PC", "desktop")
	p := steppedMachine(t, "PT35 virtual electronics habitat", "portable")
	defer h.Close()
	defer p.Close()
	enroll(t, h, p)
	a, b, c, away := born(t, h, "Aster"), born(t, h, "Bramble"), born(t, h, "Cedar"), born(t, h, "Juniper")
	locals := []Familiar{a, b, c}
	homes := []Project{}
	for i, f := range append(locals, away) {
		homes = append(homes, completeHouse(t, h, f, "den", 160+i*210, 710))
	}
	ctx := context.Background()
	require(t, h.move(ctx, away.ID, p.ID, "simulated visit"))
	bench := supply(t, h, "bench", homes[1].X, 720)
	perform(t, h, Command{Value: "house-store", Other: homes[1].ID, Target: bench.ID})
	perform(t, h, Command{Value: "house-install", Other: homes[1].ID, Target: bench.ID, X: 500, Y: 500})
	perform(t, h, Command{Value: "resource-profile", Name: "computing"})
	perform(t, p, Command{Value: "resource-profile", Name: "electronics"})
	perform(t, h, Command{Value: "community-settings", Text: `{"Autonomous":true,"Limit":1}`})
	perform(t, h, Command{Value: "settings", Text: `{"Limit":64,"Discovery":75,"Carry":1,"Storage":24,"Autonomous":true}`})
	perform(t, h, Command{Value: "travel-settings", Text: `{"Enabled":true,"Resources":true,"MaximumVisitors":1,"MinimumBattery":30,"DurationMinutes":5,"CooldownSeconds":60,"AutoReturn":true}`})
	perform(t, p, Command{Value: "travel-settings", Text: `{"Accept":true,"MaximumVisitors":1,"MinimumBattery":30,"DurationMinutes":5,"CooldownSeconds":60,"AutoReturn":true}`})
	perform(t, h, Command{Value: "travel-personal", ID: b.ID, Text: `{"Enabled":true,"Resources":true}`})
	for _, kind := range []string{"crystal", "wood", "wood", "cloth", "stone", "stone", "metal", "component", "ball", "ball", "cookie"} {
		supply(t, h, kind, 530, 720)
	}
	require(t, h.DB.update(func(d *Durable) error {
		for i, p := range homes {
			c := condition(p)
			if i < len(locals) {
				for _, part := range houseParts {
					if _, ok := c.Parts[part]; ok {
						c.Parts[part] = 54
					}
				}
			} else {
				c.Parts["floor"] = 55
			}
			p = d.Projects[p.ID]
			p.Condition = &c
			inside := houseSettings(p)
			inside.Maintenance = "local"
			inside.Visitors = "local"
			p.House = &inside
			d.Projects[p.ID] = p
		}
		for _, g := range []Familiar{b, c} {
			logHouse(d, homes[0].ID, g.ID, "entered", "")
		}
		for _, f := range locals {
			v := d.Residents[f.ID]
			v.Schedule.Steps = 12
			if v.ID == b.ID {
				v.Personality = "technical curious engineer"
			}
			d.Residents[f.ID] = v
		}
		t := d.Objects[bench.ID]
		m := installedState(t)
		m.Condition = 48
		t.Improvement = &m
		d.Objects[t.ID] = t
		return nil
	}))
	var departure, carried, returned, ordinary, repairs, expanded, furnished, commons, realProgress, travellerHome bool
	var project string
	var vacancyHelper string
	for n := 0; n < 2400; n++ {
		clock.Add(3)
		for _, host := range []*Host{h, p} {
			host.Probe.mu.Lock()
			host.Probe.hw.BatteryPercent = 90
			host.Probe.hw.MeasuredAt = now()
			host.Probe.mu.Unlock()
			if n%20 == 0 {
				require(t, host.DB.update(func(d *Durable) error { advanceHouseWear(d, time.Minute); return nil }))
			}
			host.tick()
		}
		if n%5 == 0 {
			h.advanceExpeditions(ctx)
			p.advanceExpeditions(ctx)
		}
		if f, ok := p.resident(b.ID); ok {
			departure = departure || tripOf(f).Phase == "Visiting"
			for _, it := range inventory(f) {
				carried = carried || it.Kind == "led chip"
			}
		}
		if f, ok := h.resident(b.ID); ok {
			returned = returned || tripOf(f).Phase == "Returned"
			carried = carried || collectedLED(f) != ""
		}
		// Check authority across both stores, including the durable outbox
		// of a transfer that has not activated at the destination yet.
		hostsHaveTraveller := false
		h.DB.view(func(a *Durable) {
			p.DB.view(func(z *Durable) {
				_, atHome := a.Residents[b.ID]
				_, visiting := z.Residents[b.ID]
				// A past return does not settle a later expedition.
				travellerHome = atHome && !visiting && len(a.Trips) == 0
				if atHome || visiting {
					hostsHaveTraveller = atHome != visiting
					return
				}
				// A released familiar may have no active copy until its
				// destination commits. It must still have a durable outbox.
				for _, state := range []*Durable{a, z} {
					for _, out := range state.Out {
						if out.Transfer.Familiar.ID == b.ID && (out.Phase == "offering" || out.Phase == "released") {
							hostsHaveTraveller = true
							return
						}
					}
				}
			})
		})
		if !hostsHaveTraveller {
			t.Fatal("duplicate active resident or missing durable authority")
		}
		h.DB.view(func(d *Durable) {
			all := true
			for _, initial := range homes[:3] {
				actual := d.Projects[initial.ID]
				_, v := worstRepair(d, actual)
				all = all && v > 90
				m := maintenanceStatus(d, actual)
				realProgress = realProgress || m.Progress > 0 && m.Progress < 100
			}
			repairs = repairs || all && installedState(d.Objects[bench.ID]).LastMaintenance > 0
			expanded = expanded || condition(d.Projects[homes[0].ID]).Level > 1
			furnished = furnished || contains(condition(d.Projects[homes[1].ID]).Features, "lighting")
			for _, e := range houseSettings(d.Projects[homes[3].ID]).History {
				if e.Action == "completed maintenance" {
					vacancyHelper = e.Actor
				}
			}
			for _, b := range d.Projects {
				if communal(b) && b.Finished != 0 && len(b.Contributors) > 1 {
					commons, project = true, b.ID
				}
			}
			for _, f := range d.Residents {
				ordinary = ordinary || contains([]string{"sleeping", "playing", "resting", "socialising"}, f.Schedule.Activity)
			}
			if count, _ := looseUsage(d, ""); count > looseLimit(d) || len(d.Projects) > worldSettings(d).Limit {
				t.Error("world exceeded configured bounds")
			}
		})
		if n >= 1200 && repairs && expanded && furnished && departure && carried && returned && commons && ordinary && realProgress && travellerHome && vacancyHelper != "" {
			break
		}
	}
	if !repairs || !expanded || !furnished || !departure || !carried || !returned || !commons || !ordinary || !realProgress || !travellerHome || vacancyHelper == "" {
		h.DB.view(func(d *Durable) {
			lightingHome := d.Projects[homes[1].ID]
			resident := d.Residents[b.ID]
			used, categories := looseUsage(d, "")
			t.Logf("lighting home: condition=%+v improvement=%+v deferred=%+v maintenance=%+v space=%+v", condition(lightingHome), lightingHome.Improvement, lightingHome.Deferred, maintenanceStatus(d, lightingHome), houseSpace(d, lightingHome, ""))
			t.Logf("lighting resident: activity=%s work=%+v trip=%+v portable items=%d/%d loose=%d/%d categories=%v LED capacity=%v", resident.Schedule.Activity, d.Work[b.ID], tripOf(resident), len(inventory(resident)), worldSettings(d).Storage, used, looseLimit(d), categories, looseCapacity(d, "led chip", ""))
			for _, item := range inventory(resident) {
				if item.Kind == "led chip" {
					t.Logf("portable LED %s owner=%s origin=%s protected=%t", item.ID, item.Owner, item.ResourceOrigin, item.Gift || item.Pinned || item.Favourite || item.Locked)
				}
			}
			for _, p := range d.Projects {
				if communal(p) {
					t.Logf("community project before deadline: %s finished=%t stage=%d participants=%d contributes=%v", p.Kind, p.Finished != 0, p.Stage, len(p.Helpers), p.Contributions)
				}
			}
		})
		t.Fatalf("maintenance=%v expansion=%v lighting=%v trip=%v cargo=%v return=%v communal=%v ordinary=%v progress=%v traveller home=%v vacant=%v", repairs, expanded, furnished, departure, carried, returned, commons, ordinary, realProgress, travellerHome, vacancyHelper != "")
	}
	require(t, p.move(ctx, away.ID, h.ID, "manual return from test visit"))
	f, ok := h.resident(away.ID)
	if !ok || f.Relationships[vacancyHelper] < 2 {
		t.Fatal("returning resident did not recognise actual maintenance")
	}
	hostPath, peerPath := h.Dir, p.Dir
	h.Close()
	p.Close()
	x, e := Open(hostPath)
	require(t, e)
	defer x.Close()
	x.view(func(d *Durable) {
		if len(d.Residents) != 4 || d.Projects[project].Finished == 0 || condition(d.Projects[homes[0].ID]).Level < 2 || len(d.Trips) > 0 {
			t.Errorf("household progress after reopening: residents=%d project finished=%v home level=%d active trips=%d", len(d.Residents), d.Projects[project].Finished != 0, condition(d.Projects[homes[0].ID]).Level, len(d.Trips))
		}
	})
	y, e := Open(peerPath)
	require(t, e)
	defer y.Close()
	y.view(func(d *Durable) {
		if len(d.Residents) != 0 || len(d.Receipts) == 0 {
			t.Errorf("destination after reopening: residents=%d receipts=%d", len(d.Residents), len(d.Receipts))
		}
	})
	t.Log("Unattended two-host household repaired three occupied homes and an installed bench, repaired a vacant home, expanded a residence, built a shared building with multiple contributors, performed a lighting expedition and preserved durable records.")
}

func TestLightingFinishesWithFullPhysicalStorage(t *testing.T) {
	h := steppedMachine(t, "Full lighting workshop", "desktop")
	f := born(t, h, "Bramble")
	home := completeHouse(t, h, f, "den", 400, 750)
	perform(t, h, Command{Value: "house-config", Other: home.ID, Text: `{"Storage":2,"Capacity":2,"Visitors":"owner"}`})
	perform(t, h, Command{Value: "travel-settings", Text: `{"Enabled":true,"Resources":true,"MaximumVisitors":1,"MinimumBattery":30,"DurationMinutes":5,"CooldownSeconds":60,"AutoReturn":true}`})
	perform(t, h, Command{Value: "travel-personal", ID: f.ID, Text: `{"Enabled":true,"Resources":true}`})
	var possessions []string
	for range 2 {
		wood := supply(t, h, "wood", home.X, home.Y)
		perform(t, h, Command{Value: "house-store", Other: home.ID, Target: wood.ID})
		possessions = append(possessions, wood.ID)
	}
	crystal := supply(t, h, "crystal", home.X, home.Y)
	chip := supply(t, h, "led chip", home.X, home.Y)
	require(t, h.DB.update(func(d *Durable) error {
		if s := houseSpace(d, d.Projects[home.ID], ""); s.Stored != 2 || s.Storage != 2 || canStore(d, home.ID, crystal) {
			t.Fatalf("fixture requires two independently occupied physical slots: %+v", s)
		}
		resident := d.Residents[f.ID]
		resident.Schedule.Activity = "standing"
		item := d.Objects[chip.ID]
		item.ResourceOrigin = id()
		if err := storePossession(d, &resident, item); err != nil {
			return err
		}
		d.Residents[f.ID] = resident
		return nil
	}))
	perform(t, h, Command{Value: "house-improve", Other: home.ID, Name: "lighting"})
	for range 40 {
		runWorldStep(t, h, f.ID)
		var finished bool
		h.DB.view(func(d *Durable) { finished = contains(condition(d.Projects[home.ID]).Features, "lighting") })
		if finished {
			break
		}
	}
	h.DB.view(func(d *Durable) {
		p := d.Projects[home.ID]
		space := houseSpace(d, p, "")
		if !contains(condition(p).Features, "lighting") || p.Improvement != nil || space.Stored != 2 || space.Furniture != 1 {
			t.Fatalf("lighting did not finish within separate storage and furniture capacity: %+v %+v", maintenanceStatus(d, p), space)
		}
		for _, oid := range possessions {
			if item := d.Objects[oid]; item.House != home.ID || item.Owner != f.ID || item.State != "stored" {
				t.Errorf("lighting changed stored possession %s: %+v", oid, item)
			}
		}
		if d.Objects[crystal.ID].ID != "" || d.Objects[chip.ID].ID != "" || len(inventory(d.Residents[f.ID])) != 0 {
			t.Error("lighting did not consume the exact authorized materials")
		}
	})
}
