package familiar

import (
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func makingFriendsClock(t *testing.T) *atomic.Int64 {
	t.Helper()
	clock := new(atomic.Int64)
	clock.Store(time.Now().Unix())
	previous := simulationClock
	simulationClock = func() time.Time { return time.Unix(clock.Load(), 0) }
	t.Cleanup(func() { simulationClock = previous })
	return clock
}

func leasedVisitor(t *testing.T, h *Host, at [2]int) (string, string) {
	t.Helper()
	trip, visitor := id(), id()
	require(t, h.DB.update(func(d *Durable) error {
		s := initHubState(d)
		s.Link.Household, s.Link.Accepting = id(), true
		s.Visits[trip] = hubGuest{Epoch: 4, Serial: 1, Instance: h.instance}
		return nil
	}))
	h.globalViewMu.Lock()
	if h.globalActivities == nil {
		h.globalActivities = map[string]guestActivity{}
	}
	h.globalActivities[trip] = guestActivity{Trip: HubTrip{ID: trip, Familiar: visitor, Epoch: 4, Social: true, Experiences: true, Souvenirs: true, Appearance: guestAppearance{Name: "Nottewolf", Species: "wolf"}}, Name: "standing", Position: at, Deadline: time.Now().Add(5 * time.Minute), Until: now() + 120, SocialAfter: now() + 120}
	h.globalViewMu.Unlock()
	return trip, visitor
}

func TestMakingFriendsReproducesFourResidentShortage(t *testing.T) {
	clock := makingFriendsClock(t)
	h := machine(t, "Reproduced shortage", "desktop")
	kira, claudia, jenna, cody := born(t, h, "Kira"), born(t, h, "Claudia"), born(t, h, "Jenna"), born(t, h, "Cody")
	homes := []Project{
		completeHouse(t, h, kira, "community warehouse", 210, 745),
		completeHouse(t, h, claudia, "community workshop", 360, 650),
		completeHouse(t, h, kira, "den", 510, 650),
		completeHouse(t, h, claudia, "den", 660, 650),
		completeHouse(t, h, jenna, "den", 805, 745),
	}
	unfinished := perform(t, h, Command{Value: "build", ID: cody.ID, Name: "den", X: 640, Y: 870}).(Project)
	ball := supply(t, h, "ball", 450, 820)
	storedIDs := map[string]Toy{}
	require(t, h.DB.update(func(d *Durable) error {
		for i, p := range homes {
			c := condition(p)
			c.Level = []int{1, 1, 2, 4, 1}[i]
			if i == 0 {
				c.Parts["roof"] = 76
			}
			p.Condition = &c
			d.Projects[p.ID] = p
			for j := 0; j < []int{4, 4, 14, 14, 7}[i]; j++ {
				kind := "component"
				if j > 1 {
					kind = "pixel"
				}
				owner := p.Owner
				if communal(p) {
					owner = ""
				}
				o := Toy{ID: id(), Kind: kind, Owner: owner, House: p.ID, State: "stored", Favourite: true, X: p.X, Y: p.Y}.normal(h.ID)
				d.Objects[o.ID] = o
				storedIDs[o.ID] = o
			}
		}
		return startHouseWork(d, d.Projects[homes[0].ID], claudia.ID, "roof")
	}))
	view := h.worldView(cody.ID)
	if view.Accounting.Stored != 43 || view.Accounting.Loose != 1 || view.Accounting.Visible != 1 || view.Accounting.Structures != 6 || view.Accounting.Total != 44 || view.Accounting.Orphaned != 0 {
		t.Fatalf("initial accounting: %+v", view.Accounting)
	}
	if view.Construction[unfinished.ID].Missing["wood"] != 2 || view.Maintenance[homes[0].ID].Missing["wood"] != 1 || view.Maintenance[homes[0].ID].Missing["stone"] != 1 {
		t.Fatal("shortage not visible")
	}
	// The legacy raw count already exceeds the default of 48, but we can add an object.
	placed := supply(t, h, "puzzle", 430, 820)
	trip, _ := leasedVisitor(t, h, [2]int{80, 520})
	// Remove only the two test placements to isolate visitor replenishment from the project lane.
	require(t, h.DB.update(func(d *Durable) error {
		delete(d.Objects, placed.ID)
		keep := d.Objects[ball.ID]
		keep.Owner = jenna.ID
		d.Objects[keep.ID] = keep
		return nil
	}))
	h.globalViewMu.Lock()
	a := h.globalActivities[trip]
	require(t, h.DB.update(func(d *Durable) error { replenishVisitorResource(d, a, h.ID); return nil }))
	h.globalViewMu.Unlock()
	var public string
	h.DB.view(func(d *Durable) {
		for _, o := range d.Objects {
			if availableVisitObject(o) && o.Owner == "" {
				public = o.ID
			}
		}
	})
	if public == "" {
		t.Fatal("no visitor-accessible find was replenished")
	}
	if _, e := h.Do(t.Context(), Command{Action: "global-visitor", ID: trip, Value: "collect", Target: public}); e != nil {
		t.Fatal(e)
	}
	for range 12 {
		clock.Add(3)
		h.updateVisitors()
	}
	h.DB.view(func(d *Durable) {
		found := false
		for _, event := range d.Global.Events {
			if event.Experience.Item == public && event.Escrow != nil {
				found = true
			}
		}
		if !found || d.Objects[public].ID != "" {
			t.Error("visitor did not physically collect the same item into escrow")
		}
	})
	var progress, roof, finished, expanded, replenished bool
	checkpoint := make(map[string]Toy, len(storedIDs))
	loans := map[string]Work{}
	stateForPhase := map[string]string{"approach": "reserved", "inspection": "inspecting", "transport": "carried"}
	checkPossession := func(got, want Toy) {
		t.Helper()
		if got.ID != want.ID || got.Owner != want.Owner || got.Kind != want.Kind || !got.Favourite {
			t.Fatalf("stored possession %s lost its identity, owner, kind or favourite flag: %+v", want.ID, got)
		}
	}
	checkStoredLocation := func(got, want Toy) {
		t.Helper()
		if got.House != want.House || got.State != "stored" || got.Actor != "" {
			t.Fatalf("possession %s did not return to storage in %s: %+v", want.ID, want.House, got)
		}
	}
	hw := h.Probe.get()
	require(t, h.DB.update(func(d *Durable) error {
		for range 1100 {
			clock.Add(3)
			h.advanceResidents(d, hw)
			p := d.Projects[unfinished.ID]
			progress = progress || p.Stage > 0 || p.Used["wood"] > 0
			finished = p.Finished != 0
			roof = condition(d.Projects[homes[0].ID]).Parts["roof"] == 100
			expanded = condition(d.Projects[homes[0].ID]).Level >= 2 && condition(d.Projects[homes[1].ID]).Level >= 2
			replenished = replenished || d.LastSupply != 0
			if n, _ := looseUsage(d, ""); n > looseLimit(d) {
				t.Fatalf("loose cap exceeded: %d", n)
			}
			if finished && roof && expanded {
				break
			}
		}
		for key, want := range storedIDs {
			got := d.Objects[key]
			checkPossession(got, want)
			checkpoint[key] = copyState(got)
			if got.Actor == "" {
				checkStoredLocation(got, want)
				continue
			}
			// A favourite component can be undergoing room organisation at
			// the same tick construction and maintenance reach their goals.
			w := d.Work[got.Actor]
			if !loanedFrom(d, got, want.House) || w.Kind != "organise" || w.Project != want.House ||
				d.Residents[got.Actor].ID != got.Actor || got.House != "" || stateForPhase[w.Phase] == "" || got.State != stateForPhase[w.Phase] {
				t.Fatalf("possession %s left storage without a valid return job: item=%+v work=%+v", key, got, w)
			}
			loans[got.Actor] = w
		}
		// Freeze the checkpoint against live ticks before closing the host.
		cfg := worldSettings(d)
		cfg.Paused = true
		d.WorldSettings = &cfg
		return nil
	}))
	if !progress || !roof || !finished || !expanded || !replenished {
		t.Fatalf("progress=%t roof=%t construction=%t communal upgrades=%t supply=%t", progress, roof, finished, expanded, replenished)
	}
	dir := filepath.Dir(h.DB.path)
	h.Close()
	store, err := Open(dir)
	require(t, err)
	defer store.Close()
	store.view(func(d *Durable) {
		if len(d.Residents) != 4 || len(d.Projects) != 6 || d.Projects[unfinished.ID].Finished == 0 || condition(d.Projects[homes[0].ID]).Parts["roof"] != 100 || d.Global.Visits[trip].Epoch != 4 {
			t.Error("restart lost a resident, structure, repair or visitor custody")
		}
		for key, want := range checkpoint {
			if got := d.Objects[key]; !reflect.DeepEqual(got, want) {
				t.Fatalf("restart changed possession %s: got %+v, want %+v", key, got, want)
			}
		}
		for actor, want := range loans {
			if got := d.Work[actor]; got != want {
				t.Fatalf("restart changed the return job for %s: got %+v, want %+v", want.Object, got, want)
			}
		}
	})
	require(t, store.update(func(d *Durable) error {
		// Resume only the saved jobs, so no new activity can borrow the
		// items again before we check their original storage locations.
		for actor, loan := range loans {
			f := d.Residents[actor]
			l := f.life()
			for range 24 {
				w, active := d.Work[actor]
				if !active {
					break
				}
				clock.Add(3)
				applyTask(d, &f, &l, w, h.ID)
			}
			if _, active := d.Work[actor]; active {
				t.Fatalf("saved organisation job did not finish for %s", loan.Object)
			}
			f.setLife(l)
			d.Residents[actor] = f
		}
		for key, want := range storedIDs {
			got := d.Objects[key]
			checkPossession(got, want)
			checkStoredLocation(got, want)
		}
		return nil
	}))
	t.Logf("43 stored possessions and six structures retained; construction, roof repair, both upgrades and visitor collection completed; %d saved organisation jobs resumed.", len(loans))
}

func TestProjectSupplyAtFullyProtectedLooseCapacity(t *testing.T) {
	clock := makingFriendsClock(t)
	h := machine(t, "Full habitat", "desktop")
	f := born(t, h, "Builder")
	p := perform(t, h, Command{ID: f.ID, Value: "build", Name: "den", X: 550, Y: 780}).(Project)
	old := supply(t, h, "decoration", 480, 780)
	require(t, h.DB.update(func(d *Durable) error {
		cfg := clutter(d)
		cfg.Loose = 1
		d.Clutter = &cfg
		item := d.Objects[old.ID]
		item.Owner, item.Favourite = f.ID, true
		d.Objects[item.ID] = item
		hw := h.Probe.get()
		for range 250 {
			clock.Add(3)
			h.advanceResidents(d, hw)
			v := objectAccounting(d)
			if v.Loose != 1 || v.ProjectSupplySlots > 1 || d.Objects[old.ID].Owner != f.ID {
				t.Fatalf("protected saturation: %+v", v)
			}
			if d.Projects[p.ID].Finished != 0 {
				return nil
			}
		}
		t.Fatalf("no progress with a fully protected world: %+v", constructionStatus(d, d.Projects[p.ID]))
		return nil
	}))
	if _, err := h.world(Command{Value: "place", Name: "cloth", X: 400, Y: 700}); err == nil || !strings.Contains(err.Error(), "1/1") {
		t.Fatalf("expected the actual loose-cap rejection, got %v", err)
	}
}

func TestVisitorMeetingBothDirectionsAndDeparture(t *testing.T) {
	clock := makingFriendsClock(t)
	h := machine(t, "Meetings", "desktop")
	f := born(t, h, "Jenna")
	perform(t, h, Command{Value: "settings", Text: `{"Limit":48,"Discovery":0,"Carry":1,"Storage":16}`})
	require(t, h.DB.update(func(d *Durable) error { worldInit(d); d.Positions[f.ID] = [2]int{880, 760}; return nil }))
	trip, guest := leasedVisitor(t, h, [2]int{100, 430})
	step := func(n int) {
		for range n {
			clock.Add(3)
			h.updateVisitors()
		}
	}
	meet := func(from, to, kind string) {
		t.Helper()
		r, e := h.Do(t.Context(), Command{Action: "interact", ID: from, Other: to, Value: kind})
		require(t, e)
		if !strings.Contains(r.(string), "Approaching") {
			t.Fatal(r)
		}
	}
	meet(guestSlot(trip), f.ID, "play")
	s := h.Summary()
	if s.Guests[0].Activity != "approaching" || s.Residents[0].Activity != "approaching" || s.Guests[0].Scene.Session == "" || s.Guests[0].Scene.Session != s.Residents[0].Scene.Session {
		t.Fatal("participants lack shared movement intent")
	}
	if _, e := h.Do(t.Context(), Command{Action: "interact", ID: f.ID, Other: guestSlot(trip), Value: "talk"}); e == nil {
		t.Fatal("visitor accepted a simultaneous action")
	}
	step(10)
	s = h.Summary()
	if s.Guests[0].Activity != "playing" || s.Residents[0].Activity != "playing" || !nearby(s.Guests[0].Position, s.Residents[0].Position, 116) {
		t.Fatalf("play did not start in proximity: %+v %+v", s.Guests[0], s.Residents[0])
	}
	r, _ := h.resident(f.ID)
	if r.Relationships[guest] != 1 {
		t.Fatal(r.Relationships)
	}
	step(7)
	meet(f.ID, guestSlot(trip), "talk")
	step(4)
	if got := h.Summary().Guests[0].Activity; got != "socialising" {
		t.Fatal(got)
	}
	step(8)
	meet(f.ID, guestSlot(trip), "greet")
	h.globalViewMu.Lock()
	a := h.globalActivities[trip]
	a.Deadline = time.Now().Add(-time.Second)
	h.globalActivities[trip] = a
	h.globalViewMu.Unlock()
	step(1)
	r, _ = h.resident(f.ID)
	if len(h.Summary().Guests) != 0 || r.life().Session != "" || r.Relationships[guest] != 2 {
		t.Fatal("lease expiry left a pair locked or recorded an interaction that did not occur")
	}
}

func TestGiftHandoffChecksBothLocalAndForeignProximity(t *testing.T) {
	clock := makingFriendsClock(t)
	h := steppedMachine(t, "Handoffs", "desktop")
	f, g := born(t, h, "Giver"), born(t, h, "Receiver")
	perform(t, h, Command{Value: "settings", Text: `{"Limit":48,"Discovery":0,"Carry":1,"Storage":16}`})
	part := supply(t, h, "component", 90, 820)
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		d.Positions[f.ID] = [2]int{90, 820}
		d.Positions[g.ID] = [2]int{890, 820}
		return nil
	}))
	perform(t, h, Command{Value: "gift-offer", ID: f.ID, Target: g.ID, Other: part.ID})
	accept := Command{Value: "gift-respond", ID: g.ID, Target: f.ID, Other: part.ID, Reserve: true}
	if _, e := h.world(accept); e == nil {
		t.Fatal("remote local gift transferred")
	}
	for range 18 {
		clock.Add(3)
		runWorldStep(t, h, f.ID)
		if offers := h.worldView(f.ID).Gifts; len(offers) == 1 && offers[0].Phase == "offered" {
			break
		}
	}
	require(t, h.DB.update(func(d *Durable) error { d.Positions[g.ID] = [2]int{170, 820}; return nil }))
	if _, e := h.world(accept); e == nil {
		t.Fatal("gift completed after recipient moved")
	}
	for range 18 {
		clock.Add(3)
		runWorldStep(t, h, f.ID)
		if offers := h.worldView(f.ID).Gifts; len(offers) == 1 && offers[0].Phase == "offered" {
			break
		}
	}
	perform(t, h, accept)
	if _, e := h.world(accept); e == nil {
		t.Fatal("gift accepted twice")
	}
	trip, _ := leasedVisitor(t, h, [2]int{900, 420})
	action := func(value, target string) {
		t.Helper()
		_, e := h.Do(t.Context(), Command{Action: "global-visitor", ID: trip, Value: value, Other: g.ID, Target: target})
		require(t, e)
	}
	action("gift-offer", part.ID)
	action("gift-accept", "")
	h.DB.view(func(d *Durable) {
		if d.Objects[part.ID].Owner != g.ID || len(d.Global.Events) != 0 {
			t.Error("foreign gift was escrowed remotely")
		}
	})
	for range 12 {
		clock.Add(3)
		h.updateVisitors()
	}
	h.DB.view(func(d *Durable) {
		var effects int
		for _, e := range d.Global.Events {
			if e.Experience.Kind == "gift" && e.Escrow != nil && e.Escrow.ID == part.ID {
				effects++
			}
		}
		if effects != 1 || d.Objects[part.ID].ID != "" {
			t.Errorf("expected one escrow at physical handoff, got %d", effects)
		}
	})
}

func TestVisitorAutonomousWelcomeRespectsHostingConsent(t *testing.T) {
	clock := makingFriendsClock(t)
	h := machine(t, "Welcome", "desktop")
	f := born(t, h, "Friendly guide")
	trip, visitor := leasedVisitor(t, h, [2]int{280, 680})
	require(t, h.withFamiliar(f.ID, func(v *Familiar) error {
		v.Personality = "Friendly, social and playful"
		return nil
	}))
	h.globalViewMu.Lock()
	a := h.globalActivities[trip]
	a.SocialAfter, a.Until, a.Trip.Social = 0, 0, false
	h.globalActivities[trip] = a
	h.globalViewMu.Unlock()
	h.updateVisitors()
	if h.Summary().Guests[0].Scene.Session != "" {
		t.Fatal("a visit without social consent still initiated an encounter")
	}
	h.globalViewMu.Lock()
	a = h.globalActivities[trip]
	a.Until, a.Trip.Social = 0, true
	h.globalActivities[trip] = a
	h.globalViewMu.Unlock()
	h.updateVisitors()
	if h.Summary().Guests[0].Activity != "approaching" {
		t.Fatal("no autonomous welcome")
	}
	for range 7 {
		clock.Add(3)
		h.updateVisitors()
	}
	h.DB.view(func(d *Durable) {
		if d.Residents[f.ID].Relationships[visitor] != 1 {
			t.Error("welcome did not generate a relationship")
		}
		for _, e := range d.Global.Events {
			if e.Trip == trip && e.Experience.Kind == "met" && e.Experience.Peer == f.ID {
				return
			}
		}
		t.Error("no bounded public visit event for the welcome")
	})
}
