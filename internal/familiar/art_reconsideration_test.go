package familiar

import (
	"strings"
	"testing"
)

func TestReconsiderationProtectsOtherArtistsAndIntactFragments(t *testing.T) {
	clock := makingFriendsClock(t)
	h := steppedMachine(t, "Art studio", "desktop")
	f, other := born(t, h, "Artist"), born(t, h, "Co-author")
	home := completeHouse(t, h, f, "den", 500, 700)
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		artist := d.Residents[f.ID]
		artist.Personality = "creative"
		artist.Schedule.Activity = "standing"
		for seedOf(artist.ID, artist.Schedule.Steps)%4 != 0 {
			artist.Schedule.Steps++
		}
		a := Artwork{ID: "mosaic", Name: "Original", House: home.ID, Owner: f.ID, Artists: []string{f.ID, other.ID}, Fragments: []string{"a", "b"}, Created: clock.Load() - minimumArtworkAge - 1}
		for _, oid := range a.Fragments {
			d.Objects[oid] = Toy{ID: oid, Kind: "pixel", PixelSize: 8, Pixels: strings.Repeat("0000ff", 64), PixelSource: "procedural", State: "stored", House: home.ID, Owner: f.ID, Created: a.Created}
		}
		d.PixelCollection = &PixelCollection{Colour: "ff0000", Stored: 12}
		d.HouseOccupants = map[string]string{f.ID: home.ID}
		saveArtwork(d, a)
		life := artist.life()
		if reconsiderArtwork(d, &artist, &life) || d.Artworks[a.ID].ID == "" {
			t.Fatal("a participating artist's work was dismantled")
		}
		a.Artists = []string{f.ID}
		saveArtwork(d, a)
		life.Cooldown["reconsider art"] = 0
		part := d.Objects["b"]
		part.Pinned = true
		d.Objects[part.ID] = part
		if reconsiderArtwork(d, &artist, &life) || d.Artworks[a.ID].ID == "" {
			t.Fatal("artwork containing a pinned possession was dismantled")
		}
		part.Pinned = false
		d.Objects[part.ID] = part
		life.Cooldown["reconsider art"] = 0
		if !reconsiderArtwork(d, &artist, &life) || d.Artworks[a.ID].ID != "" {
			t.Fatal("old low-fit artwork was not disassembled")
		}
		for _, oid := range a.Fragments {
			if tile := d.Objects[oid]; tile.Pixels != part.Pixels || tile.State != "stored" || tile.Owner != f.ID {
				t.Fatalf("disassembly changed fragment %q", oid)
			}
		}
		if paintBalance(d) != (Pigment{}) || reconsiderArtwork(d, &artist, &life) {
			t.Fatal("disassembly credited pigments or ignored cooldown")
		}
		return nil
	}))
}
