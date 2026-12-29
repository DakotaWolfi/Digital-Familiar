package familiar

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSpeciesTravelAndPersistence(t *testing.T) {
	home, other := machine(t, "Species home", "desktop"), machine(t, "Species destination", "desktop")
	enroll(t, home, other)
	if home.Summary().Graphics != "eco" {
		t.Fatal("a new installation should use Illustrated Eco")
	}
	require(t, home.DB.update(func(d *Durable) error { d.Config.Graphics = ""; return nil }))
	if home.Summary().Graphics != "classic" {
		t.Fatal("an existing store lost its Classic rendering")
	}
	_, err := home.Do(t.Context(), Command{Action: "graphics", Value: "full", Text: "motion", Reserve: true})
	require(t, err)
	if s := home.Summary(); s.Graphics != "full" || !s.ReducedMotion {
		t.Fatal("graphics settings were not saved")
	}
	if home.Summary().Scale != 100 {
		t.Fatal("an existing store changed size")
	}
	_, err = home.Do(t.Context(), Command{Action: "desktop-scale", X: 160})
	require(t, err)
	for _, bad := range []int{0, 49, 251} {
		if _, err = home.Do(t.Context(), Command{Action: "desktop-scale", X: bad}); err == nil {
			t.Fatalf("accepted %d percent", bad)
		}
	}
	if home.Summary().Scale != 160 {
		t.Fatal("desktop size was not saved")
	}
	for _, kind := range Species {
		t.Run(kind, func(t *testing.T) {
			f, err := home.create("Familiar "+kind, kind)
			require(t, err)
			require(t, home.withFamiliar(f.ID, func(f *Familiar) error {
				f.Personality = "quiet"
				f.remember("private", "Preserved memory", "", "private")
				f.Appearance = strings.Repeat("x", 64)
				return saveCollar(f, `{"Style":"cyber","Tag":"heart","Primary":"#ae5252","Secondary":"#644979","Buckle":"#eac577","Glow":"#66e4db"}`)
			}))
			f, _ = home.resident(f.ID)
			projection := hubAppearance(f).portalProjection()
			if !contains(Species[:4], projection.Species) || len(projection.Appearance) > 96 {
				t.Fatalf("portal v1 rejects projection %#v", projection)
			}
			wire, err := json.Marshal(projection)
			require(t, err)
			var received guestAppearance
			require(t, json.Unmarshal(wire, &received))
			received = received.localProjection()
			if received.Species != kind || received.Appearance != f.Appearance || received.Collar == nil || *received.Collar != CollarOf(f) {
				t.Fatalf("projection lost the species or appearance: %#v", received)
			}
			for _, trip := range []struct{ from, to *Host }{{home, other}, {other, home}} {
				report, err := trip.from.Do(t.Context(), Command{Action: "migrate", ID: f.ID, Target: trip.to.ID})
				require(t, err)
				if !report.(Report).Ready {
					t.Fatalf("migration failed: %+v", report)
				}
				got, ok := trip.to.resident(f.ID)
				if !ok || got.mind().Species != kind || got.Appearance != f.Appearance || CollarOf(got) != CollarOf(f) || got.Personality != "quiet" || len(got.Memories) < len(f.Memories) {
					t.Fatalf("migration changed familiar data: %+v", got)
				}
			}
			require(t, home.DB.update(func(d *Durable) error { delete(d.Residents, f.ID); return nil }))
		})
	}
}
