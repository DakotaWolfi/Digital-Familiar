package familiar

import "testing"

func TestMutualApproachEndsInStationaryRest(t *testing.T) {
	h := machine(t, "Shared home", "desktop")
	a, b := born(t, h, "A"), born(t, h, "B")
	require(t, h.DB.update(func(d *Durable) error {
		if err := eventPair(d, a.ID, b.ID, "sleep", ""); err != nil {
			return err
		}
		f := d.Residents[a.ID]
		if f.Schedule.Activity != "approaching" {
			t.Fatal(f.Schedule)
		}
		f.Schedule.Next = now() - 1
		d.Residents[a.ID] = f
		return nil
	}))
	h.tick()
	a, _ = h.resident(a.ID)
	b, _ = h.resident(b.ID)
	if a.Schedule.Activity != "sleeping" || b.Schedule.Activity != "sleeping" || a.life().Session != b.life().Session || a.life().Partner != b.ID {
		t.Fatal("paired rest never settled")
	}
}
