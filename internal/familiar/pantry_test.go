package familiar

import (
	"sync/atomic"
	"testing"
	"time"
)

func pantryClock(t *testing.T) *atomic.Int64 {
	t.Helper()
	var clock atomic.Int64
	clock.Store(time.Now().Unix())
	before := simulationClock
	simulationClock = func() time.Time { return time.Unix(clock.Load(), 0) }
	t.Cleanup(func() { simulationClock = before })
	return &clock
}

func countKind(d *Durable, kind, state string) (n int) {
	for _, t := range d.Objects {
		if t.Kind == kind && t.State == state {
			n++
		}
	}
	return
}

func TestGiftedClutterBecomesMealsAndHungerFalls(t *testing.T) {
	clock := pantryClock(t)
	h := steppedMachine(t, "Crystal hoard", "desktop")
	f := born(t, h, "Magpie")
	hw := h.Probe.get()
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		// The state found in an established household: old gifts fill the
		// materials limit, which in turn prevents food from being found.
		old := now() - 20*cycleDay
		for i := range 17 {
			x := Toy{ID: id(), Kind: "crystal", X: 40 * i, Y: 800, Owner: f.ID, Gift: true, Favourite: i == 0, Created: old, Touched: old}.normal(h.ID)
			d.Objects[x.ID] = x
		}
		v := d.Residents[f.ID]
		l := v.life()
		l.Appetite, l.Energy = 100, 90
		v.setLife(l)
		d.Residents[f.ID] = v
		for range 2 * 1200 {
			clock.Add(3)
			h.advanceResidents(d, hw)
		}
		left := countKind(d, "crystal", "available")
		if left > 6 || d.Cycle.SuppliesTraded == 0 || d.Cycle.MealsEaten == 0 {
			t.Fatalf("hoard remained: %d crystals, cycle %+v", left, d.Cycle)
		}
		kept := 0
		for _, x := range d.Objects {
			if x.Favourite {
				kept++
			}
		}
		if kept != 1 {
			t.Fatal("a favourite was traded away")
		}
		if n := d.Residents[f.ID].life().Appetite; n > famished {
			t.Fatal("resident is still starving", n)
		}
		return nil
	}))
}

func TestKeepsakesRespectOwnerProtectionAndSetting(t *testing.T) {
	h := steppedMachine(t, "Keepsakes", "desktop")
	f := born(t, h, "Aster")
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		old := now() - 3*cycleDay
		for i := range 6 {
			x := Toy{ID: id(), Kind: "crystal", Owner: f.ID, Gift: true, Pinned: i == 0, Created: old + int64(i), Touched: old + int64(i)}.normal(h.ID)
			d.Objects[x.ID] = x
		}
		fresh := Toy{ID: id(), Kind: "cookie", Owner: f.ID, Gift: true, Created: now()}.normal(h.ID)
		d.Objects[fresh.ID] = fresh
		gifts := func() (n int) {
			for _, x := range d.Objects {
				if x.Gift {
					n++
				}
			}
			return
		}
		cfg := clutter(d)
		cfg.DisableLifecycleRecycling = true
		d.Clutter = &cfg
		settleKeepsakes(d)
		if gifts() != 7 {
			t.Fatal("disabled recycling still changed gifts")
		}
		cfg.DisableLifecycleRecycling = false
		d.Clutter = &cfg
		settleKeepsakes(d)
		// One pinned, two kept, and the snack received today.
		if gifts() != 4 || !d.Objects[fresh.ID].Gift {
			t.Fatal("unexpected keepsakes", gifts())
		}
		return nil
	}))
}

func TestForagingPreventsStarvationAndHonoursSettings(t *testing.T) {
	h := steppedMachine(t, "Empty larder", "desktop")
	f := born(t, h, "Aster")
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		f = d.Residents[f.ID]
		f.Schedule.Activity = "standing"
		l := f.life()
		l.Appetite, l.Energy = 80, 80
		off := habitatSettings(d)
		off.FoodDiscovery = false
		d.Habitat = &off
		if planPantry(d, &f, &l, h.ID) || len(d.Objects) != 0 {
			t.Fatal("foraged while food discovery was disabled")
		}
		d.Habitat = nil
		l.Cooldown["pantry"] = 0
		if !planPantry(d, &f, &l, h.ID) || pantryServings(d, f) != 1 {
			t.Fatal("hungry resident found nothing")
		}
		l.Cooldown["pantry"] = 0
		f.Schedule.Activity = "standing"
		if planPantry(d, &f, &l, h.ID) {
			t.Fatal("foraged with a meal waiting")
		}
		return nil
	}))
}

func TestUnknownFindsFavourScarceMaterials(t *testing.T) {
	h := steppedMachine(t, "Finds", "desktop")
	born(t, h, "Aster")
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		for _, kind := range identifiableFinds {
			for range householdKeep(d, kind) {
				if kind != "metal" {
					x := Toy{ID: id(), Kind: kind}.normal(h.ID)
					d.Objects[x.ID] = x
				}
			}
		}
		for i := range 20 {
			if kind := identifyFind(d, Toy{ID: string(rune('a' + i))}); kind != "metal" {
				t.Fatal("surplus find", kind)
			}
		}
		for range householdKeep(d, "metal") {
			x := Toy{ID: id(), Kind: "metal"}.normal(h.ID)
			d.Objects[x.ID] = x
		}
		if discoveryKind(d, "unknown", 1) != "" {
			t.Fatal("a fully stocked household kept collecting mystery finds")
		}
		return nil
	}))
}

func TestAppetiteFollowsTheClock(t *testing.T) {
	clock := pantryClock(t)
	l := Life{}
	advanceAppetite(&l)
	first := l.Appetite
	for range 100 {
		advanceAppetite(&l)
	}
	if l.Appetite != first {
		t.Fatal("planning more often made the familiar hungrier")
	}
	clock.Add(10*hungerSeconds + 5)
	advanceAppetite(&l)
	if l.Appetite != first+10 {
		t.Fatal(l.Appetite)
	}
}
