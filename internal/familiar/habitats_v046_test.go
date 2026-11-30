package familiar

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestHomeAppearanceProgressionAndPrivatePermissions(t *testing.T) {
	h := machine(t, "Household", "desktop")
	a, b, c := born(t, h, "Aster"), born(t, h, "Bramble"), born(t, h, "Cedar")
	first := completeHouse(t, h, a, "den", 160, 710)
	second := completeHouse(t, h, b, "den", 420, 720)
	third := completeHouse(t, h, c, "den", 720, 730)
	private := supply(t, h, "wood", 160, 710)
	perform(t, h, Command{Value: "house-store", Other: first.ID, Target: private.ID})
	require(t, h.DB.update(func(d *Durable) error {
		for _, p := range []Project{first, second, third} {
			q := d.Projects[p.ID]
			// Explicit pre-existing owner-only policy remains in force.
			if p.ID == second.ID {
				cfg := houseSettings(q)
				cfg.Visitors, cfg.Maintenance = "owner", "owner"
				q.House = &cfg
			}
			d.Projects[p.ID] = q
		}
		f := d.Residents[a.ID]
		f.Relationships[b.ID] = 18
		d.Residents[a.ID] = f
		if !canMaintain(d, d.Projects[first.ID], c) || canMaintain(d, d.Projects[second.ID], a) {
			t.Fatal("maintenance policy incorrect")
		}
		if canVisit(d, b, d.Projects[first.ID]) != nil || canVisit(d, c, d.Projects[first.ID]) == nil || canVisit(d, a, d.Projects[second.ID]) == nil {
			t.Fatal("visit privacy incorrect")
		}
		if houseAccess(d.Projects[first.ID], b.ID) || eligibleHomeMaterial(d, d.Objects[private.ID], b.ID) {
			t.Fatal("visit granted private inventory access")
		}
		return nil
	}))
	variants := map[int]bool{}
	for _, p := range []Project{first, second, third} {
		v, e := h.houseView(p.ID)
		require(t, e)
		variants[v.Structure.Appearance.Variant] = true
		if v.Structure.Appearance.Type != "House" || v.Structure.Appearance.OwnerName == "" || v.NextBenefits.Recovery != 6 || len(v.NextMaterials) == 0 {
			t.Fatal(v.Structure.Appearance, v.NextBenefits)
		}
	}
	if len(variants) != 3 {
		t.Fatal("higher-level selector did not spread the new variants")
	}
	require(t, h.customise(Command{Action: "rename", ID: a.ID, Name: "Juniper"}))
	v, e := h.houseView(first.ID)
	require(t, e)
	if v.Structure.Appearance.Title != "Juniper's House" {
		t.Fatal(v.Structure.Appearance)
	}
	perform(t, h, Command{Value: "house-config", Other: first.ID, Name: "Copper Lodge", Text: `{"Storage":35,"Capacity":3,"Visitors":"friends","Maintenance":"local"}`})
	require(t, h.customise(Command{Action: "rename", ID: a.ID, Name: "Rowan"}))
	v, e = h.houseView(first.ID)
	require(t, e)
	if v.Structure.Appearance.Title != "Copper Lodge · House" || v.Structure.Appearance.OwnerName != "Rowan" {
		t.Fatal(v.Structure.Appearance)
	}
}

func TestAutonomousLeisureTravelAndReturn(t *testing.T) {
	var clock atomic.Int64
	clock.Store(time.Now().Unix())
	before := simulationClock
	simulationClock = func() time.Time { return time.Unix(clock.Load(), 0) }
	defer func() { simulationClock = before }()
	ctx := context.Background()
	desk, peer := machine(t, "Home", "desktop"), machine(t, "Visit", "portable")
	defer desk.Close()
	defer peer.Close()
	enroll(t, desk, peer)
	invitee := born(t, desk, "Visitor")
	born(t, desk, "Stays home")
	friend := born(t, peer, "Friend")
	require(t, desk.withFamiliar(invitee.ID, func(f *Familiar) error {
		f.Relationships[friend.ID] = 30
		f.Personality = "curious sociable explorer"
		writePreference(f, travelKey, PersonalTravel{Enabled: true, Social: true})
		return nil
	}))
	require(t, peer.withFamiliar(friend.ID, func(f *Familiar) error { f.Relationships[invitee.ID] = 30; return nil }))
	perform(t, desk, Command{Value: "travel-settings", Text: `{"Enabled":true,"Social":true,"AutoReturn":true,"MaximumVisitors":1,"MinimumBattery":30,"DurationMinutes":2,"CooldownSeconds":60}`})
	perform(t, peer, Command{Value: "travel-settings", Text: `{"Accept":true,"AcceptLeisure":true,"AutoReturn":true,"MaximumVisitors":1,"MinimumBattery":30,"DurationMinutes":2,"CooldownSeconds":60}`})
	f, _ := desk.resident(invitee.ID)
	n := 0
	for !leisureDue(f, "social") && n < 1000 {
		clock.Add(1800)
		n++
	}
	if !leisureDue(f, "social") {
		t.Fatal("no rare travel opportunity in the fixture")
	}
	for _, h := range []*Host{desk, peer} {
		h.Probe.mu.Lock()
		h.Probe.hw.MeasuredAt = now()
		h.Probe.mu.Unlock()
	}
	desk.advanceExpeditions(ctx)
	visitor, ok := peer.resident(invitee.ID)
	if !ok || tripOf(visitor).Kind != "social" || activeCount(invitee.ID, desk, peer) != 1 {
		t.Fatal("visitor failed to arrive with unique authority")
	}
	clock.Add(130)
	peer.advanceExpeditions(ctx)
	f, ok = desk.resident(invitee.ID)
	if !ok || tripOf(f).Phase != "Returned" || tripOf(f).RetryAt-now() < 3*3600 || f.Home != desk.ID {
		t.Fatal("scheduled return changed home or skipped cooldown")
	}
}

func TestNoveltyPrinterFailureAndDeduplication(t *testing.T) {
	h := machine(t, "Experimental station", "general")
	ctx := context.Background()
	f := born(t, h, "Artist")
	h.DB.view(func(d *Durable) {
		if printSettings(d).Enabled || printSettings(d).Autonomous {
			t.Fatal("printing enabled by default")
		}
	})
	require(t, h.DB.update(func(d *Durable) error {
		d.Config.Habitat = "printstation"
		cfg := printSettings(d)
		cfg.Enabled, cfg.Autonomous = true, true
		d.Printing = &cfg
		return nil
	}))
	fake := func(context.Context, string, string, NoveltyPrint) (printerReply, error) {
		return printerReply{OK: true, Result: "busy"}, nil
	}
	job := NoveltyPrint{ID: id(), Kind: "note", Text: "fixture"}
	if e := h.submitNovelty(ctx, job, fake); e == nil {
		t.Fatal("queued job during safety work")
	}
	h.DB.view(func(d *Durable) {
		if len(d.PrintLog) > 0 {
			t.Fatal("busy check changed ledger")
		}
	})
	calls := 0
	dropped := func(_ context.Context, _ string, op string, _ NoveltyPrint) (printerReply, error) {
		if op == "familiar.novelty.status" {
			return printerReply{OK: true, Result: "ready"}, nil
		}
		calls++
		return printerReply{}, errors.New("fixture uncertain ack")
	}
	if e := h.submitNovelty(ctx, job, dropped); e == nil {
		t.Fatal("uncertain print reported success")
	}
	if e := h.submitNovelty(ctx, job, dropped); e == nil || calls != 1 {
		t.Fatal("resubmitted uncertain duplicate")
	}
	require(t, h.withFamiliar(f.ID, func(f *Familiar) error { f.remember("arrival", "Private migration detail", "", "private"); return nil }))
	h.DB.view(func(d *Durable) {
		if pendingNovelty(d).ID != "" {
			t.Fatal("automatic print disregarded consent")
		}
	})
	require(t, h.withFamiliar(f.ID, func(f *Familiar) error { f.Preferences[printConsentKey] = []string{"yes"}; return nil }))
	h.DB.view(func(d *Durable) {
		n := pendingNovelty(d)
		if n.Kind != "postcard" || n.Text == "Private migration detail" {
			t.Fatal("automatic job sent private text")
		}
	})
}

func TestNoveltySocialReceiptsUseOptInAndTemplates(t *testing.T) {
	h := machine(t, "Station", "general")
	a, b := born(t, h, "Aster"), born(t, h, "Bramble")
	if a.ID > b.ID {
		a, b = b, a
	}
	require(t, h.DB.update(func(d *Durable) error {
		cfg := printSettings(d)
		cfg.AllowArt = true
		d.Printing = &cfg
		a.Preferences[printConsentKey] = []string{"yes"}
		a.remember("gift", "Private gift history", b.ID, "private")
		d.Residents[a.ID] = a
		job := pendingNovelty(d)
		if job.Kind != "note" || job.Text == a.Memories[len(a.Memories)-1].Text {
			t.Fatal("gift should produce a template without private memory text", job)
		}
		d.PrintLog = []PrintedEvent{{ID: job.ID}}
		a.remember("play", "Private activity details", b.ID, "private")
		b.remember("play", "Private activity details", a.ID, "private")
		d.Residents[a.ID], d.Residents[b.ID] = a, b
		if pendingNovelty(d).ID != "" {
			t.Fatal("created group portrait without both residents' permissions")
		}
		b.Preferences[printConsentKey] = []string{"yes"}
		d.Residents[b.ID] = b
		job = pendingNovelty(d)
		if job.Kind != "portrait" || job.Name != a.Name+" & "+b.Name || len(job.Rows) == 0 || len(job.Rows[0]) != 16 {
			t.Fatal("group portrait did not include both residents", job)
		}
		d.PrintLog = append(d.PrintLog, PrintedEvent{ID: job.ID})
		if pendingNovelty(d).ID != "" {
			t.Fatal("duplicate souvenir from the other participant")
		}
		return nil
	}))
}
