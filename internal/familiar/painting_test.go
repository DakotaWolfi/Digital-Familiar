package familiar

import (
	"context"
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
		raw, err := drawPainting(fallbackDrawing(&d, Familiar{ID: "artist"}, Life{}, PaintingDraft{Width: 16, Height: 16}), 16, 16)
		require(t, err)
		spent := fitPainting(raw, cap)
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
		painting.PixelSource != "original painting" || a.Pigment != imagePigment(raw) || painting.PaintInvestment == nil || *painting.PaintInvestment != a.Pigment || len(raw) != 3*painting.PixelSize*painting.PixelHeight {
		t.Fatal("painting payload, custody or attribution did not persist")
	}
	reopened.DB.view(func(d *Durable) {
		for i, spent := range a.Pigment {
			if paintBalance(d)[i]+spent != pigmentCoverage*credit[i] {
				t.Fatal("painting did not debit the exact eighths of RGB units")
			}
		}
	})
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

func TestPigmentFractionalCyclesAndLegacyInvestment(t *testing.T) {
	d := Durable{Pigments: Pigment{20, 40, 64}, PigmentRemainder: Pigment{5, 3, 7}}
	balance := paintBalance(&d)
	pixels := "010307" + strings.Repeat("000000", 255)
	legacy := Toy{Kind: "painting", PixelSize: 16, PixelSource: "original painting", Pixels: pixels}
	credit, err := paintingInvestment(legacy)
	require(t, err)
	if credit != (Pigment{8, 24, 56}) {
		t.Fatalf("v0.4.13 investment changed: %v", credit)
	}
	for cycle := range 100 {
		investment := Pigment{1, 3, 7}
		units := paintBalance(&d)
		for i := range units {
			units[i] -= investment[i]
		}
		setPaintBalance(&d, units)
		tile := Toy{ID: "fractional", Kind: "painting", PixelSize: 16, PixelHeight: 16, PaintInvestment: &investment, PixelSource: "original painting", Pixels: pixels, State: "available"}
		d.Objects = map[string]Toy{tile.ID: tile}
		d = copyState(d)
		if got := paintBalance(&d); got != units {
			t.Fatalf("cycle %d persistence rounded %v to %v", cycle, units, got)
		}
		c := Command{Target: tile.ID, Text: "recycle painting into pigments", Reserve: true}
		_, err = recyclePigment(&d, c)
		require(t, err)
		if _, err := recyclePigment(&d, c); err == nil || paintBalance(&d) != balance {
			t.Fatalf("cycle %d changed the ledger: %v", cycle, paintBalance(&d))
		}
	}
}

func TestPaintingReservationsSurviveCancellationAndPreventDoubleSpend(t *testing.T) {
	h := steppedMachine(t, "Shared paints", "desktop")
	f, g := born(t, h, "First"), born(t, h, "Second")
	home := completeHouse(t, h, f, "community gallery", 500, 700)
	a, b := supply(t, h, "cloth", 500, 700), supply(t, h, "cloth", 500, 700)
	total := Pigment{1000, 1000, 1000}
	require(t, h.DB.update(func(d *Durable) error { d.Pigments = total; return nil }))
	start := func(fid, oid string) error {
		return h.DB.update(func(d *Durable) error {
			worldInit(d)
			artist, canvas := d.Residents[fid], d.Objects[oid]
			life := artist.life()
			d.Work[fid] = Work{Object: oid, ReturnState: "available", Kind: paintingDelivery}
			startPainting(d, home, &artist, &life, canvas)
			return nil
		})
	}
	errs := make(chan error, 2)
	go func() { errs <- start(f.ID, a.ID) }()
	go func() { errs <- start(g.ID, b.ID) }()
	require(t, <-errs)
	require(t, <-errs)
	require(t, h.DB.update(func(d *Durable) error {
		if len(d.PaintingDrafts) != 1 || paintBalance(d) != (Pigment{}) {
			t.Fatalf("reserved the same pigment twice: %d, %v", len(d.PaintingDrafts), paintBalance(d))
		}
		for fid, draft := range d.PaintingDrafts {
			if draft.Token != d.Objects[draft.Canvas].ReservedFor {
				t.Fatal("cloth was not reserved")
			}
			endPainting(d, fid, Pigment{})
			endPainting(d, fid, Pigment{})
			if d.Objects[draft.Canvas].ReservedFor != "" {
				t.Fatal("cloth remained reserved")
			}
		}
		if d.Pigments != total || d.PigmentRemainder != (Pigment{}) {
			t.Fatal("cancellation did not refund exactly once")
		}
		return nil
	}))
}

func TestPaintingInvestmentFollowsResidentWithoutCreditingSource(t *testing.T) {
	source, destination := machine(t, "Palette", "desktop"), machine(t, "Exhibition", "desktop")
	enroll(t, source, destination)
	f := born(t, source, "Traveller")
	painting := Toy{ID: id(), Kind: "painting", Name: "Landscape", PixelSize: 48, PixelHeight: 32,
		PixelSource: "original painting", Pixels: "010307" + strings.Repeat("000000", 48*32-1), Owner: f.ID, State: "available"}
	cost := Pigment{1, 3, 7}
	painting.PaintInvestment = &cost
	require(t, source.DB.update(func(d *Durable) error {
		worldInit(d)
		d.Objects[painting.ID] = painting
		return nil
	}))
	perform(t, source, Command{Value: "give", ID: f.ID, Other: painting.ID})
	require(t, source.move(context.Background(), f.ID, destination.ID, "manual"))
	moved, ok := destination.resident(f.ID)
	if !ok || len(inventory(moved)) != 1 || *inventory(moved)[0].PaintInvestment != cost {
		t.Fatal("painting investment did not transfer")
	}
	source.DB.view(func(d *Durable) {
		if paintBalance(d) != (Pigment{}) {
			t.Fatal("travel credited the source")
		}
	})
}

func TestSoloFamiliarCanReserveClothToPaintAtHome(t *testing.T) {
	h := steppedMachine(t, "Painter at home", "desktop")
	f := born(t, h, "Artist")
	p := completeHouse(t, h, f, "den", 500, 700)
	cloth := supply(t, h, "cloth", p.X, p.Y)
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		d.Pigments = Pigment{9000, 9000, 9000}
		artist := d.Residents[f.ID]
		artist.Schedule.Activity = "standing"
		life := artist.life()
		if !planGalleryPainting(d, &artist, &life, h.ID) || d.Work[f.ID].Object != cloth.ID || d.Work[f.ID].Project != p.ID {
			t.Fatal("personal painting unexpectedly required a communal gallery")
		}
		return nil
	}))
}
