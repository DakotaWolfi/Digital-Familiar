package familiar

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestPigmentRecyclingConservesExactChannels(t *testing.T) {
	mixed := strings.Repeat("0000ff", 6) + strings.Repeat("ffff00", 6) + strings.Repeat("00ff00", 4) + strings.Repeat("000000", 48)
	part := Toy{ID: "fragment", Kind: "pixel", PixelSize: 8, State: "available", Pixels: mixed}
	d := Durable{Objects: map[string]Toy{part.ID: part}}
	command := Command{Target: part.ID, Reserve: true, Text: "recycle fragment into pigments"}
	expected := Pigment{6 * 255, 10 * 255, 6 * 255}
	got, err := recyclePigment(&d, command)
	require(t, err)
	if got != expected || len(d.Objects) != 0 {
		t.Fatalf("mixed RGB yielded %+v", got)
	}
	if _, err := recyclePigment(&d, command); err == nil || d.Pigments != expected {
		t.Fatal("duplicate recycle credited the same fragment")
	}

	for _, test := range []struct {
		Pixels string
		Units  Pigment
	}{
		{strings.Repeat("ffffff", 64), Pigment{64 * 255, 64 * 255, 64 * 255}},
		{strings.Repeat("000000", 64), Pigment{}},
		{"017f80" + strings.Repeat("000000", 63), Pigment{1, 127, 128}},
	} {
		part.Pixels = test.Pixels
		if got, err := fragmentPigment(part); err != nil || got != test.Units {
			t.Fatalf("unexpected RGB units: %+v %v", got, err)
		}
	}
	limits := []Pigment{{0, 0, 0}, {1, 17, 541}, {1537, 0, 4305}}
	for _, cap := range limits {
		raw, spent := composePainting(14, cap)
		if len(raw) != 3*paintSize*paintSize || imagePigment(raw) != spent {
			t.Fatal("paint cost diverged from its image")
		}
		for i, unit := range spent {
			if unit < 0 || unit > cap[i] {
				t.Fatalf("paint exceeded %v: %v", cap, spent)
			}
		}
	}

	d.Residents = map[string]Familiar{"owner": {ID: "owner"}, "other": {ID: "other"}}
	part.Owner = "owner"
	for _, protected := range []Toy{part, {ID: part.ID, Kind: "pixel", PixelSize: 8, Pixels: mixed, State: "available", Gift: true},
		{ID: part.ID, Kind: "pixel", PixelSize: 8, Pixels: mixed, State: "available", Pinned: true},
		{ID: part.ID, Kind: "pixel", PixelSize: 8, Pixels: mixed, State: "available", Favourite: true},
		{ID: part.ID, Kind: "pixel", PixelSize: 8, Pixels: mixed, State: "available", ReservedFor: "project"}} {
		d.Objects[part.ID] = protected
		command.ID = "other"
		if _, err := recyclePigment(&d, command); err == nil || d.Objects[part.ID].ID != part.ID || d.Pigments != expected {
			t.Fatal("recycling changed a protected or unauthorized possession")
		}
	}
	d.Objects[part.ID] = part
	command.ID, command.Reserve = "owner", false
	if _, err := recyclePigment(&d, command); err == nil {
		t.Fatal("owner confirmation was skipped")
	}
}

func TestAutonomousPaintingFinishesAfterRestart(t *testing.T) {
	clock := makingFriendsClock(t)
	h := steppedMachine(t, "Painter", "desktop")
	f := born(t, h, "Painter")
	born(t, h, "Neighbour")
	home := completeHouse(t, h, f, "community gallery", 500, 700)
	stock := completeHouse(t, h, f, "community warehouse", 520, 720)
	canvas := supply(t, h, "cloth", stock.X, stock.Y)
	perform(t, h, Command{Value: "house-store", Other: stock.ID, Target: canvas.ID})
	credit := Pigment{64 * 255, 64 * 255, 64 * 255}
	require(t, h.DB.update(func(d *Durable) error {
		d.Pigments = credit
		d.Community = &CommunitySettings{Autonomous: true, Limit: 2}
		settings := worldSettings(d)
		settings.Discovery = 0
		d.WorldSettings = &settings
		artist := d.Residents[f.ID]
		l := artist.life()
		artist.Schedule.Activity = "standing"
		if !planGalleryPainting(d, &artist, &l, h.ID) || d.Work[f.ID].Object != canvas.ID {
			t.Fatal("artist did not reserve warehouse cloth")
		}
		artist.setLife(l)
		d.Residents[f.ID] = artist
		return nil
	}))
	path := h.Dir
	h.Close()
	reopened, err := startHost(path, "127.0.0.1:0", "127.0.0.1:0", nil, false)
	require(t, err)
	defer reopened.Close()
	for range 50 {
		clock.Add(3)
		runWorldStep(t, reopened, f.ID)
	}
	view, err := reopened.houseView(home.ID)
	require(t, err)
	if len(view.Artwork) != 1 || len(view.Items) != 1 || view.PaintingPending || view.Space.Stored != 1 {
		t.Fatalf("expected one durable painting: %+v %+v", view.Artwork, view.Space)
	}
	a, painting := view.Artwork[0], view.Items[0]
	raw, err := hex.DecodeString(painting.Pixels)
	require(t, err)
	if a.Painting != painting.ID || painting.Owner != f.ID || a.Owner != f.ID || painting.CraftedBy != f.Name || !a.Exhibition ||
		painting.PixelSource != "original painting" || a.Pigment != imagePigment(raw) || len(raw) != 3*paintSize*paintSize {
		t.Fatal("painting payload, custody or attribution did not persist")
	}
	for i, spent := range a.Pigment {
		if view.Pigments[i]+spent != credit[i] {
			t.Fatal("painting did not debit the exact rendered RGB channels")
		}
	}
	reopened.DB.view(func(d *Durable) {
		if d.Objects[canvas.ID].ID != "" {
			t.Fatal("painting did not consume its one cloth substrate")
		}
	})
	perform(t, reopened, Command{Value: "house-art-put-away", Other: home.ID, Target: a.ID})
	perform(t, reopened, Command{Value: "house-art-display", Other: home.ID, ID: f.ID, Target: painting.ID})
	after, err := reopened.houseView(home.ID)
	require(t, err)
	if len(after.Artwork) != 1 || after.Artwork[0].Pigment != a.Pigment || after.PaintingPending || after.Pigments != view.Pigments {
		t.Fatal("re-exhibition changed the ledger or artwork")
	}
}
