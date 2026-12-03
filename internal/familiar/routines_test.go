package familiar

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestIndividualTastesAndLearning(t *testing.T) {
	f, g := Familiar{ID: "a", Personality: "technical engineer"}, Familiar{ID: "b", Personality: "energetic playful"}
	toys := []Toy{{ID: "ball", Kind: "ball"}, {ID: "puzzle", Kind: "puzzle"}}
	l := f.life()
	if toyChoice(f, l, toys).ID != "puzzle" || toyChoice(g, g.life(), toys).ID != "ball" {
		t.Fatal("personality did not affect object choice")
	}
	for range 6 {
		learn(&l, "toy/ball", 3)
	}
	f.setLife(l)
	if f.life().Habits["toy/ball"] != 16 || toyChoice(f, f.life(), toys).ID != "ball" {
		t.Fatal("experience did not change toy choice")
	}
}

func TestUnattendedCompanionship(t *testing.T) {
	var clock atomic.Int64
	clock.Store(time.Now().Unix())
	before := simulationClock
	simulationClock = func() time.Time { return time.Unix(clock.Load(), 0) }
	defer func() { simulationClock = before }()
	h := steppedMachine(t, "Offline household", "desktop")
	defer h.Close()
	A, B, C := born(t, h, "Aster"), born(t, h, "Bramble"), born(t, h, "Cedar")
	a, b, c := A.ID, B.ID, C.ID
	den := completeHouse(t, h, A, "den", 420, 750)
	workshop := completeHouse(t, h, B, "workbench", 690, 760)
	require(t, h.DB.update(func(d *Durable) error {
		config := worldSettings(d)
		config.Rhythm = "lively"
		config.Discovery = 75
		d.WorldSettings = &config
		hcfg := habitatSettings(d)
		hcfg.Digging = false
		d.Habitat = &hcfg
		cl := clutter(d)
		cl.SocialMinutes = 1
		d.Clutter = &cl
		for i, fid := range []string{a, b, c} {
			f := d.Residents[fid]
			f.Schedule.Steps = 7
			f.Personality = []string{"tidy sociable explorer", "engineer technical", "energetic playful"}[i]
			for _, g := range []string{a, b, c} {
				if fid != g {
					f.Relationships[g] = 6
				}
			}
			l := f.life()
			l.Appetite = 42
			f.setLife(l)
			d.Residents[fid] = f
		}
		p := d.Projects[den.ID]
		cond := condition(p)
		cond.Parts["roof"] = 63
		p.Condition = &cond
		room := houseSettings(p)
		room.Visitors = "local"
		room.Capacity = 3
		p.House = &room
		d.Projects[p.ID] = p
		return nil
	}))
	for _, kind := range []string{"ball", "ball", "puzzle", "cookie", "biscuit", "wood", "stone", "wood", "stone", "cloth", "metal", "component", "crystal", "board"} {
		supply(t, h, kind, 420, 750)
	}
	if h.hostConfig().Model.Engine != "" {
		t.Fatal("fixture requires an offline host")
	}
	hw := h.Probe.get()
	acts := map[string]int{}
	changes := map[string]int{}
	fetch, visits, gifts, pixels, maintenance, project, organise := 0, 0, 0, 0, 0, 0, 0
	require(t, h.DB.update(func(d *Durable) error {
		for i := 0; i < 2400; i++ {
			clock.Add(3)
			if i%20 == 0 {
				advanceHouseWear(d, time.Minute)
			}
			h.advanceResidents(d, hw)
			for _, f := range d.Residents {
				acts[f.Schedule.Activity]++
				for _, m := range f.Memories {
					if m.At == now() {
						changes[m.Kind]++
					}
				}
			}
			if len(d.Fetch) > 0 {
				fetch++
			}
			for _, w := range d.Work {
				switch w.Kind {
				case "visit":
					visits++
				case "gift":
					gifts++
				case "pixel-collect":
					pixels++
				case "home improvement":
					maintenance++
				}
			}
			if d.Projects[workshop.ID].Finished == 0 {
				t.Fatal("the workshop vanished")
			}
			for _, o := range d.Objects {
				if o.CraftedBy != "" {
					project++
				}
			}
			for _, p := range d.Projects {
				if p.House != nil {
					for _, e := range p.House.History {
						if e.Action == "organised" {
							organise++
						}
					}
				}
			}
			if count, _ := looseUsage(d, ""); count > looseLimit(d) || len(d.Projects) > worldSettings(d).Limit {
				t.Fatal("unbounded objects")
			}
		}
		return nil
	}))
	t.Logf("2 simulated hours and 2400 unattended ticks. Activities=%v; work ticks fetch=%d visits=%d gifts=%d pixels=%d maintenance=%d; crafted world item present=%d; organisation history samples=%d", acts, fetch, visits, gifts, pixels, maintenance, project, organise)
	if len(acts) < 12 || maintenance == 0 || pixels == 0 || fetch == 0 || project == 0 || organise == 0 || changes["house maintenance"] == 0 || changes["food"] == 0 {
		h.DB.view(func(d *Durable) {
			for _, f := range d.Residents {
				t.Logf("resident %s appetite=%d activity=%s house=%s work=%s", f.Name, f.life().Appetite, f.Schedule.Activity, d.HouseOccupants[f.ID], d.Work[f.ID].Kind)
			}
			for _, item := range d.Objects {
				if food(item.Kind) {
					t.Logf("food %s: state=%s owner=%s house=%s actor=%s gift=%t", item.Kind, item.State, item.Owner, item.House, item.Actor, item.Gift)
				}
			}
		})
		t.Fatal("unattended simulation did not complete the expected variety", changes)
	}
	f, _ := h.resident(a)
	reply := h.offline(f, "How is your house?")
	if !strings.Contains(reply, "percent") {
		t.Fatal(reply)
	}
	mindSetting(t, h, f, "de", "wolf")
	f, _ = h.resident(a)
	reply = h.offline(f, "Wie geht es deinem Haus?")
	if !strings.Contains(reply, "Prozent") {
		t.Fatal(reply)
	}
}

func TestUnattendedMealBeforeTidying(t *testing.T) {
	h := steppedMachine(t, "Household", "desktop")
	f := born(t, h, "Aster")
	completeHouse(t, h, f, "den", 420, 750)
	snack := supply(t, h, "cookie", 420, 750)
	gift := supply(t, h, "biscuit", 420, 750)
	require(t, h.DB.update(func(d *Durable) error {
		f = d.Residents[f.ID]
		f.Schedule.Activity, f.Schedule.Steps = "standing", 7
		l := f.life()
		l.Appetite, l.Energy, l.Since = 42, 80, now()-7
		worldInit(d)
		d.Positions[f.ID] = [2]int{420, 750}
		item := d.Objects[gift.ID]
		item.Gift, item.Owner = true, f.ID
		d.Objects[item.ID] = item
		if !worldTick(d, &f, &l, h.ID) || d.Work[f.ID].Kind != "eat" || d.Work[f.ID].Object != snack.ID {
			t.Fatalf("hungry resident did not reserve the ordinary snack: %+v", d.Work[f.ID])
		}
		worldTick(d, &f, &l, h.ID)
		worldTick(d, &f, &l, h.ID)
		if f.Schedule.Activity != "eating" || l.Appetite >= 42 || d.Objects[snack.ID].ID != "" {
			t.Fatal("resident did not complete the meal")
		}
		if kept := d.Objects[gift.ID]; kept.ID != gift.ID || kept.Owner != f.ID || !kept.Gift || kept.Actor != "" {
			t.Fatalf("autonomous meal touched the gifted food: %+v", kept)
		}
		return nil
	}))
}
