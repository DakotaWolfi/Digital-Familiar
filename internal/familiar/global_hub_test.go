package familiar

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestGlobalCheckpointOwnershipAndConfidentiality(t *testing.T) {
	key, wrongKey, fid, trip := id()+id(), id()+id(), id(), id()
	f := Familiar{ID: fid, Owner: digest([]byte(key)), Name: "Äster",
		Home: id() + id(), Epoch: 8, Preferences: map[string][]string{}, Relationships: map[string]int{}}
	f.remember("private", "Confidential travel diary", "", "private")
	setInventory(&f, []Toy{{ID: id(), Kind: "book", Name: "Travel journal", Owner: f.ID, State: "stored"}})
	sealed, err := sealHubCheckpoint(key, trip, f, "")
	require(t, err)
	encoded, err := base64.StdEncoding.DecodeString(sealed)
	require(t, err)
	if strings.Contains(string(encoded), f.Memories[0].Text) || strings.Contains(string(encoded), key) {
		t.Fatal("private household state is in clear text")
	}
	status := HubTrip{ID: trip, Familiar: fid, Home: f.Home, Epoch: 10}
	got, err := openHubCheckpoint(key, status, sealed)
	require(t, err)
	if got.ID != f.ID || got.Memories[0] != f.Memories[0] || inventory(got)[0].Name != "Travel journal" {
		t.Fatal("checkpoint lost portable state")
	}
	if _, err = openHubCheckpoint(wrongKey, status, sealed); err == nil {
		t.Fatal("foreign household decrypted checkpoint")
	}
	other := status
	other.ID = id()
	if _, err = openHubCheckpoint(key, other, sealed); err == nil {
		t.Fatal("checkpoint accepted under a different trip")
	}
	recovery := id() + id()
	temporary, err := sealHubCheckpoint(key, trip, f, recovery)
	require(t, err)
	status.Home, status.Source = recovery, recovery
	got, err = openHubCheckpoint(key, status, temporary)
	require(t, err)
	if got.Home != f.Home {
		t.Fatal("temporary return rewrote permanent home")
	}
	status.Home = f.Home
	if _, err := openHubCheckpoint(key, status, temporary); err == nil {
		t.Fatal("checkpoint accepted with a different recovery home")
	}
	status.Home = recovery
	status.Source = id() + id()
	if _, err := openHubCheckpoint(key, status, temporary); err == nil {
		t.Fatal("checkpoint accepted from a different source")
	}
	status.Home = f.Home

	encoded[len(encoded)-1] ^= 1
	if _, err = openHubCheckpoint(key, status, base64.StdEncoding.EncodeToString(encoded)); err == nil {
		t.Fatal("tampered checkpoint accepted")
	}
}

func TestLocalResidentAndShutdownWhenHubUnavailable(t *testing.T) {
	h := machine(t, "Independent host", "desktop")
	ctx := context.Background()
	f := born(t, h, "Housemate")
	require(t, h.DB.update(func(d *Durable) error {
		state := initHubState(d)
		state.Link = hubLink{"https://127.0.0.1:1", id() + id(), id(), realm(d), false, false}
		return nil
	}))
	_, e := h.Do(ctx, Command{Action: "global-shutdown-default", ID: f.ID, Value: "persist"})
	require(t, e)
	report, e := h.evacuate(ctx, "preferences", nil)
	require(t, e)
	if !report.SafeShutdown {
		t.Fatal("ordinary local resident unnecessarily held by unavailable hub", report)
	}
	_, ok := h.resident(f.ID)
	if !ok {
		t.Fatal("offline local resident was removed")
	}
	_, e = h.Do(ctx, Command{Action: "resume"})
	require(t, e)
	require(t, h.DB.update(func(d *Durable) error {
		initHubState(d).Visits[id()] = hubGuest{Epoch: 3, Serial: 1, Instance: h.instance}
		return nil
	}))
	report, e = h.evacuate(ctx, "persist", nil)
	require(t, e)
	if report.SafeShutdown {
		t.Fatal("claimed safe shutdown for an unconfirmed global guest")
	}
}

func TestExpiredGlobalVisitorStopsRendering(t *testing.T) {
	h := machine(t, "Destination", "desktop")
	active, expired := id(), id()
	h.globalViewMu.Lock()
	h.globalActivities = map[string]guestActivity{
		active:  {Name: "exploring", Deadline: time.Now().Add(time.Minute)},
		expired: {Name: "exploring", Deadline: time.Now().Add(-time.Second)},
	}
	h.globalViewMu.Unlock()
	s := h.hubStatus()
	if s.GuestActivities[active] != "exploring" || s.GuestActivities[expired] != "paused" {
		t.Fatal("lease deadline did not gate activity")
	}
}

func TestVisitorHospitalityDoesNotGrantPropertyAccess(t *testing.T) {
	h := machine(t, "Destination", "desktop")
	f, err := h.create("Resident", "wolf")
	require(t, err)
	p := completeHouse(t, h, f, "den", 400, 600)
	trip, visitor, item := id(), id(), id()
	require(t, h.DB.update(func(d *Durable) error {
		s := initHubState(d)
		s.Link.Household, s.Link.Accepting = id(), true
		s.Link.Realm = realm(d)
		s.Visits[trip] = hubGuest{Epoch: 2, Instance: h.instance}
		r := d.Residents[f.ID]
		r.Relationships[visitor] = 4
		d.Residents[f.ID] = r
		worldInit(d)
		d.Objects[item] = Toy{ID: item, Kind: "ball", Owner: f.ID, State: "available"}
		return nil
	}))
	h.globalViewMu.Lock()
	h.globalActivities = map[string]guestActivity{trip: {Trip: HubTrip{ID: trip, Familiar: visitor, Epoch: 2, Social: true, Experiences: true}, Deadline: time.Now().Add(time.Minute)}}
	h.globalViewMu.Unlock()
	action := func(value, target string) error {
		_, e := h.Do(t.Context(), Command{Action: "global-visitor", ID: trip, Value: value, Target: target, Other: f.ID})
		return e
	}
	if action("enter", p.ID) == nil || action("collect", item) == nil {
		t.Fatal("visitor bypassed invitation or ownership")
	}
	require(t, action("invite", p.ID))
	require(t, h.DB.update(func(d *Durable) error {
		q := d.Projects[p.ID]
		cfg := houseSettings(q)
		cfg.Visitors = "owner"
		q.House = &cfg
		d.Projects[p.ID] = q
		return nil
	}))
	if action("enter", p.ID) == nil {
		t.Fatal("invitation overrode owners-only privacy")
	}
	require(t, h.DB.update(func(d *Durable) error {
		q := d.Projects[p.ID]
		cfg := houseSettings(q)
		cfg.Visitors = "friends"
		q.House = &cfg
		d.Projects[p.ID] = q
		return nil
	}))
	require(t, action("enter", p.ID))
	if h.Summary().Guests[0].Scene.Inside != p.ID {
		t.Fatal("invited visitor did not enter")
	}
	if b := h.communityView().Buildings[0]; b.Occupants != 1 || !b.Assigned || b.OwnerAway {
		t.Fatalf("the assigned home's count omitted an authorized visitor: %+v", b)
	}
	require(t, action("revoke", p.ID))
	if h.Summary().Guests[0].Scene.Inside != "" {
		t.Fatal("revoked visitor remained inside")
	}
	if b := h.communityView().Buildings[0]; b.Occupants != 0 || !b.Assigned {
		t.Fatalf("revocation must leave an assigned, currently empty home: %+v", b)
	}
	if action("collect", item) == nil {
		t.Fatal("private item was collected")
	}
	h.globalMu.Lock()
	_, err = h.Do(t.Context(), Command{Action: "global-settings", Value: "both", Reserve: false, Text: "true"})
	h.globalMu.Unlock()
	require(t, err)
	if link := h.hubLink(); link.Accepting || !link.Automatic {
		t.Fatal("saved settings were not atomic")
	}
}
