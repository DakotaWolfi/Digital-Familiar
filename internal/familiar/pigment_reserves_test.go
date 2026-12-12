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
