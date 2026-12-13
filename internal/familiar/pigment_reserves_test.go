package familiar

import (
	"context"
	"testing"
)

func TestConnectionsPigmentGiftsConserveAndTravel(t *testing.T) {
	source, dest := steppedMachine(t, "Source", "desktop"), steppedMachine(t, "Destination", "portable")
	enroll(t, source, dest)
	artist, donor := born(t, source, "Artist"), born(t, source, "Donor")
	home := completeHouse(t, source, artist, "den", 500, 700)
	require(t, source.DB.update(func(d *Durable) error {
		d.Pigments = Pigment{11, 12, 13}
		require(t, setPigmentReserve(d, "personal/"+donor.ID, PigmentReserve{Balance: Pigment{0, 0, 15 * 2040}, Colours: map[string]int{"0000ff": 10}}))
		require(t, requestPigment(d, artist.ID, donor.ID, home.ID, "0000ff", 5))
		r := d.PigmentRequests[artist.ID]
		if err := giftRequestedPigment(d, r, "personal/"+donor.ID, 6); err == nil {
			t.Fatal("overpaid request")
		}
		require(t, giftRequestedPigment(d, r, "personal/"+donor.ID, 2))
		if r = d.PigmentRequests[artist.ID]; r.Remaining != 3 {
			t.Fatal(r)
		}
		require(t, giftRequestedPigment(d, r, "personal/"+donor.ID, 3))
		if d.Pigments != (Pigment{11, 12, 13}) || pigmentReserve(d, home.ID).Colours["0000ff"] != 5 {
			t.Fatal("scoped gift touched legacy pigments")
		}
		if err := pigmentCommand(d, Command{ID: donor.ID, Target: artist.ID, Value: "pigment-gift", X: 1}); err == nil {
			t.Fatal("replayed completed gift")
		}
		return nil
	}))
	require(t, source.move(context.Background(), donor.ID, dest.ID, "manual"))
	dest.DB.view(func(d *Durable) {
		v := pigmentReserve(d, "personal/"+donor.ID)
		if v.Balance[2] != 10*2040 || v.Colours["0000ff"] != 5 {
			t.Fatal(v)
		}
	})
}

func TestConnectionsCancellingPaintingRestoresReservedExactColours(t *testing.T) {
	h := steppedMachine(t, "Colour studio", "desktop")
	f := born(t, h, "Painter")
	home := completeHouse(t, h, f, "den", 500, 700)
	art := supply(t, h, "cloth", 500, 700)
	want := PigmentReserve{Balance: Pigment{50000, 0, 100 * 2040}, Colours: map[string]int{"0000ff": 100}}
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		require(t, setPigmentReserve(d, home.ID, want))
		artist := d.Residents[f.ID]
		l := artist.life()
		startPainting(d, home, &artist, &l, art)
		draft := d.PaintingDrafts[f.ID]
		if draft.Canvas == "" || draft.Reserve != home.ID || draft.Colours["0000ff"] == 0 {
			t.Fatal("no exact colours reserved", draft)
		}
		endPainting(d, f.ID, Pigment{})
		got := pigmentReserve(d, home.ID)
		if got.Balance != want.Balance || got.Colours["0000ff"] != 100 {
			t.Fatal("cancellation consumed exact colours", got)
		}
		return nil
	}))
}
