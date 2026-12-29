package familiar

import "testing"

func TestStrokingKeepsWorkAndSleepAndScruffIsResented(t *testing.T) {
	h := steppedMachine(t, "Touch", "desktop")
	f := born(t, h, "Aster")
	require(t, h.DB.update(func(d *Durable) error {
		v := d.Residents[f.ID]
		v.Schedule.Activity = "sleeping"
		l := v.life()
		l.Affection = 50
		v.setLife(l)
		d.Residents[f.ID] = v
		return nil
	}))
	for range 3 {
		if _, err := h.engage(Command{ID: f.ID, Value: "stroke"}); err != nil {
			t.Fatal(err)
		}
	}
	f, _ = h.resident(f.ID)
	if f.Schedule.Activity != "sleeping" || f.life().Affection != 52 || f.Emotion != "happy" {
		t.Fatal("stroke changed the wrong state", f.Schedule.Activity, f.life().Affection, f.Emotion)
	}
	perform(t, h, Command{ID: f.ID, Value: "desktop-place", X: 300, Y: 400})
	perform(t, h, Command{ID: f.ID, Value: "desktop-place", X: 320, Y: 400})
	f, _ = h.resident(f.ID)
	if f.Emotion != "grumpy" || f.life().Affection != 51 {
		t.Fatal("pickup should be mildly disliked once", f.Emotion, f.life().Affection)
	}
	if _, err := h.engage(Command{ID: f.ID, Value: "pounce"}); err != nil {
		t.Fatal(err)
	}
	if f, _ = h.resident(f.ID); f.Emotion != "excited" {
		t.Fatal(f.Emotion)
	}
}
