package familiar

import (
	"fmt"
	"strings"
	"testing"
)

func TestCommunalMosaicPersistsReservationsAndCustody(t *testing.T) {
	clock := makingFriendsClock(t)
	h := steppedMachine(t, "Gallery", "desktop")
	artist, helper := born(t, h, "Painter"), born(t, h, "Helper")
	p := completeHouse(t, h, artist, "community gallery", 500, 700)
	originals := map[string]Toy{}
	protected := Toy{ID: "gift", Kind: "pixel", PixelSize: 8, Pixels: strings.Repeat("ffffff", 64),
		State: "available", Discovered: now(), FoundBy: "Guest", Gift: true, Owner: helper.ID}
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		cl := clutter(d)
		cl.Pixels = 20
		d.Clutter = &cl
		d.Community = &CommunitySettings{Autonomous: true, Limit: 2}
		world := worldSettings(d)
		world.Discovery = 0
		d.WorldSettings = &world
		d.PixelCollection = &PixelCollection{Stored: 8}
		habitat := habitatSettings(d)
		habitat.Digging = false
		d.Habitat = &habitat
		d.Objects[protected.ID] = protected
		for i := range 12 {
			tile := Toy{ID: fmt.Sprintf("tile-%02d", i), Kind: "pixel", State: "available", PixelSize: 8, Pixels: strings.Repeat(fmt.Sprintf("%02x805a", i), 64),
				Host: h.ID, ResourceOrigin: "habitat", PixelSource: "procedural", FoundBy: artist.Name, Discovered: now(), X: 500, Y: 700}
			originals[tile.ID] = tile
			d.Objects[tile.ID] = tile
		}
		for _, who := range []Familiar{artist, helper} {
			f := d.Residents[who.ID]
			l := f.life()
			f.Schedule.Activity = "standing"
			if !planGalleryMosaic(d, &f, &l, h.ID) {
				t.Fatal("could not plan concurrent deliveries")
			}
			f.setLife(l)
			d.Residents[f.ID] = f
		}
		draft := d.MosaicDrafts[p.ID]
		if draft.Columns != 4 || draft.Rows != 3 || len(draft.Tiles) != 12 || d.Work[artist.ID].Object == d.Work[helper.ID].Object {
			t.Fatalf("invalid reservation or shape: %+v", draft)
		}
		if space := houseSpace(d, p, ""); space.Reserved != 12 || space.Stored != 0 {
			t.Fatalf("destination slots were not booked: %+v", space)
		}
		if used, _ := looseUsage(d, ""); used != 13 {
			t.Fatalf("draft released %d loose slots early", 13-used)
		}
		return nil
	}))
	path := h.Dir
	h.Close()
	reopened, err := startHost(path, "127.0.0.1:0", "127.0.0.1:0", nil, false)
	require(t, err)
	defer reopened.Close()
	for range 600 {
		clock.Add(3)
		reopened.tick()
		var done bool
		reopened.DB.view(func(d *Durable) { done = len(d.Artworks) > 0 })
		if done {
			break
		}
	}
	first, err := reopened.houseView(p.ID)
	require(t, err)
	if len(first.Artwork) != 1 || first.Mosaic != nil || len(first.Artwork[0].Artists) != 2 || first.Space.Stored != 12 || first.Space.Reserved != 0 {
		t.Fatalf("mosaic did not resume and finish: %+v %+v %+v", first.Artwork, first.Mosaic, first.Space)
	}
	for _, tile := range first.Items {
		old := originals[tile.ID]
		if tile.Owner != old.Owner || tile.Pixels != old.Pixels || tile.ResourceOrigin != old.ResourceOrigin || tile.FoundBy != old.FoundBy {
			t.Fatalf("tile custody or image changed: %+v", tile)
		}
	}
	perform(t, reopened, Command{Value: "house-art-disassemble", Other: p.ID, Target: first.Artwork[0].ID})
	reopened.DB.view(func(d *Durable) {
		if len(d.Artworks) != 0 || !d.Objects[protected.ID].Gift || d.Objects[protected.ID].Owner != protected.Owner {
			t.Fatal("protected gift or disassembly changed")
		}
		for id := range originals {
			if tile := d.Objects[id]; tile.House != p.ID || tile.State != "stored" || tile.ReservedFor != "" {
				t.Fatalf("unexpected disassembled tile: %+v", tile)
			}
		}
	})
}

func TestMosaicShapesAvoidThinStrips(t *testing.T) {
	for n, want := range map[int][2]int{3: {0, 0}, 6: {3, 2}, 11: {3, 3}, 12: {4, 3}} {
		w, h := mosaicSize(n)
		if [2]int{w, h} != want {
			t.Errorf("%d fragments gave %d by %d, want %v", n, w, h, want)
		}
	}
}
