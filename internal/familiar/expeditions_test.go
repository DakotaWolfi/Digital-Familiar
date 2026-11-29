package familiar

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func collectedLED(f Familiar) string {
	for _, m := range f.Memories {
		if m.Kind == "expedition" && strings.HasPrefix(m.Text, "Collected LED ") {
			return m.Other
		}
	}
	return ""
}

func TestUnattendedLightingExpedition(t *testing.T) {
	var clock atomic.Int64
	clock.Store(time.Now().Unix())
	before := simulationClock
	simulationClock = func() time.Time { return time.Unix(clock.Load(), 0) }
	defer func() { simulationClock = before }()
	h := machine(t, "Desktop computing habitat", "desktop")
	p := machine(t, "PT35 electronics habitat", "portable")
	defer h.Close()
	defer p.Close()
	enroll(t, h, p)
	f := born(t, h, "Aster")
	born(t, h, "Cedar")
	home := completeHouse(t, h, f, "den", 400, 750)
	supply(t, h, "crystal", 530, 750)
	require(t, h.withFamiliar(f.ID, func(f *Familiar) error {
		f.Personality = "technical curious engineer"
		return nil
	}))
	perform(t, h, Command{Value: "travel-settings", Text: `{"Enabled":true,"Resources":true,"MaximumVisitors":1,"MinimumBattery":30,"DurationMinutes":4,"CooldownSeconds":60,"AutoReturn":true}`})
	perform(t, h, Command{Value: "travel-personal", ID: f.ID, Text: `{"Enabled":true,"Resources":true}`})
	perform(t, p, Command{Value: "resource-profile", Name: "electronics"})
	perform(t, p, Command{Value: "travel-settings", Text: `{"Accept":true,"MaximumVisitors":1,"MinimumBattery":30,"DurationMinutes":4,"CooldownSeconds":60,"AutoReturn":true}`})
	require(t, p.DB.update(func(d *Durable) error {
		d.Wear = &WearSettings{Speed: 0, Minimum: 45}
		return nil
	}))
	ctx := context.Background()
	seenOutbound, seenCargo, seenReturn, finished := false, false, false, false
	cargo := ""
	for i := 0; i < 480; i++ {
		clock.Add(3)
		for _, host := range []*Host{h, p} {
			host.Probe.mu.Lock()
			host.Probe.hw.MeasuredAt = now()
			host.Probe.hw.BatteryPercent = 88
			host.Probe.mu.Unlock()
			host.tick()
		}
		if i%5 == 0 {
			h.advanceExpeditions(ctx)
			p.advanceExpeditions(ctx)
		}
		if activeCount(f.ID, h, p) != 1 {
			t.Fatal("the familiar lost its unique active host")
		}
		if v, ok := p.resident(f.ID); ok {
			seenOutbound = true
			for _, item := range inventory(v) {
				if item.Kind == "led chip" && item.ResourceOrigin == p.ID {
					cargo = item.ID
					seenCargo = true
				}
			}
		}
		if v, ok := h.resident(f.ID); ok {
			seenReturn = seenReturn || tripOf(v).Phase == "Returned"
			if found := collectedLED(v); found != "" {
				seenCargo, cargo = true, found
			}
		}
		h.DB.view(func(d *Durable) { finished = contains(condition(d.Projects[home.ID]).Features, "lighting") })
		if finished {
			break
		}
	}
	if !seenOutbound || !seenCargo || !seenReturn || !finished {
		view, e := h.houseView(home.ID)
		require(t, e)
		deskLocal, _ := h.resident(f.ID)
		portLocal, _ := p.resident(f.ID)
		t.Fatalf("incomplete expedition: departed=%v packed=%v returned=%v installed=%v, project=%+v, travel=%+v %+v", seenOutbound, seenCargo, seenReturn, finished, view.Maintenance, tripOf(deskLocal), tripOf(portLocal))
	}
	v, _ := h.resident(f.ID)
	if v.Home != h.ID || v.Epoch != 3 || len(v.History) != 2 {
		t.Fatal("identity, home, or journey history changed incorrectly", v.Epoch, v.Home, v.History)
	}
	memory := false
	for _, m := range v.Memories {
		memory = memory || m.Kind == "expedition" && strings.Contains(m.Text, "Returned with the collected")
	}
	if !memory {
		t.Fatal("no genuine return memory")
	}
	for _, host := range []*Host{h, p} {
		host.DB.view(func(d *Durable) {
			if d.Objects[cargo].ID != "" || len(d.Trips) != 0 {
				t.Error("consumed cargo or a return reservation remains")
			}
		})
	}
	t.Logf("Autonomous lighting finished after a verified two-way migration, packed LED %s into portable inventory and spent it at the original house", cargo[:8])
}

func TestExpeditionPermissionAndOwnershipBoundaries(t *testing.T) {
	h := machine(t, "Journey origin", "desktop")
	p := machine(t, "Journey destination", "portable")
	enroll(t, h, p)
	f := born(t, h, "Juniper")
	born(t, h, "Rook")
	home := completeHouse(t, h, f, "den", 410, 750)
	perform(t, h, Command{Value: "travel-settings", Text: `{"Enabled":true,"Resources":true,"MaximumVisitors":1,"MinimumBattery":30,"DurationMinutes":4,"CooldownSeconds":60,"AutoReturn":true}`})
	perform(t, h, Command{Value: "travel-personal", ID: f.ID, Text: `{"Enabled":true,"Resources":true}`})
	perform(t, p, Command{Value: "resource-profile", Name: "electronics"})
	perform(t, h, Command{Value: "house-improve", Other: home.ID, Name: "lighting"})
	crystal := supply(t, h, "crystal", 425, 750)
	require(t, h.DB.update(func(d *Durable) error {
		proj := d.Projects[home.ID]
		t := d.Objects[crystal.ID]
		t.ReservedFor = home.ID
		d.Objects[t.ID] = t
		proj.Improvement.Delivered = []string{crystal.ID}
		d.Projects[home.ID] = proj
		return nil
	}))
	ctx := context.Background()
	trip := Expedition{Origin: h.ID, Destination: p.ID, Project: home.ID, Phase: "Planned", Need: map[string]int{"led chip": 1}, Started: now(), ReturnAt: now() + 240}
	checkFailure := func(match string) {
		t.Helper()
		if err := h.moveExpedition(ctx, f.ID, p.ID, expeditionDeparture, &trip); err == nil || !strings.Contains(err.Error(), match) {
			t.Fatalf("wanted %q but got %v", match, err)
		}
		if _, ok := h.resident(f.ID); !ok || activeCount(f.ID, h, p) != 1 {
			t.Fatal("refused migration changed authority")
		}
	}
	checkFailure("closed")
	perform(t, p, Command{Value: "travel-settings", Text: `{"Accept":true,"MaximumVisitors":1,"MinimumBattery":30,"DurationMinutes":4,"CooldownSeconds":60,"AutoReturn":true}`})
	p.Probe.mu.Lock()
	p.Probe.hw.BatteryPercent = 8
	p.Probe.mu.Unlock()
	checkFailure("battery")
	p.Probe.mu.Lock()
	p.Probe.hw.BatteryPercent = 90
	p.Probe.mu.Unlock()
	_, err := h.Do(ctx, Command{Action: "travel-host", Value: "pause", Reserve: true})
	require(t, err)
	checkFailure("no longer eligible")
	_, err = h.Do(ctx, Command{Action: "travel-host", Value: "pause"})
	require(t, err)
	h.fault = func(point, tx string) error {
		if point == "after-prepare" {
			_, err := p.Do(ctx, Command{Action: "travel-host", Value: "pause", Reserve: true})
			return err
		}
		return nil
	}
	checkFailure("closed")
	h.fault = func(point, tx string) error {
		if point == "after-release" {
			return errors.New("fixture interrupted release")
		}
		return nil
	}
	_, err = p.Do(ctx, Command{Action: "travel-host", Value: "pause"})
	require(t, err)
	if e := h.moveExpedition(ctx, f.ID, p.ID, expeditionDeparture, &trip); e == nil || !strings.Contains(e.Error(), "interrupted") {
		t.Fatalf("interruption not exercised: %v", e)
	}
	path := h.Dir
	h.Close()
	h, err = Start(path, "127.0.0.1:0", "127.0.0.1:0", nil)
	require(t, err)
	defer h.Close()
	h.Recover(ctx)
	if activeCount(f.ID, h, p) != 1 {
		t.Fatal("recovery duplicated authority")
	}
	v, ok := p.resident(f.ID)
	if !ok || tripOf(v).Phase != "Visiting" {
		t.Fatal("interrupted expedition was not recovered")
	}
	require(t, p.withFamiliar(f.ID, func(f *Familiar) error {
		trip := tripOf(*f)
		trip.ReturnAt = now() - 1
		writePreference(f, expeditionKey, trip)
		return nil
	}))
	addr := h.addr
	h.Close()
	p.advanceExpeditions(ctx)
	v, ok = p.resident(f.ID)
	if !ok || tripOf(v).Blocked != "Return host unavailable" {
		t.Fatal("unavailable origin did not preserve the visitor and its recorded reason")
	}
	h, err = Start(path, addr, "127.0.0.1:0", nil)
	require(t, err)
	defer h.Close()
	_, err = p.Do(ctx, Command{Action: "travel-host", Value: "pause", Reserve: true})
	require(t, err)
	_, err = p.Do(ctx, Command{Action: "travel-recall", ID: f.ID})
	require(t, err)
	if activeCount(f.ID, h, p) != 1 {
		t.Fatal("manual recall did not preserve one authoritative copy")
	}
}
