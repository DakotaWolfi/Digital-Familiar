package familiar

import (
	"encoding/hex"
	"errors"
	"sort"
	"strings"
)

const mosaicDelivery = "gallery mosaic"

type MosaicDraft struct {
	Artist, Name   string
	Columns, Rows  int
	Tiles, Artists []string
	Created        int64
}

func gallery(p Project) bool {
	return p.Kind == "community gallery" && isHouse(p) && !p.Hidden && !p.Locked
}

func displayLimit(p Project) int {
	if p.Kind == "community gallery" {
		return 2 + condition(p).Level
	}
	return 1 + condition(p).Level
}

func artworkRoom(d *Durable, p Project) bool {
	booked := 0
	if d.MosaicDrafts[p.ID].Name != "" {
		booked = 1
	}
	if paintReservations(d, p.ID) {
		booked++
	}
	return len(houseArt(d, p.ID))+booked < displayLimit(p)
}

func protectedArtMaterial(t Toy) bool {
	return t.Gift || t.Favourite || t.Pinned || t.Hidden || t.Locked || t.Actor != "" || t.ReservedFor != "" || t.SupplyFor != ""
}

func looseGalleryTile(t Toy) bool {
	return t.ID != "" && t.Kind == "pixel" && t.PixelSize == 8 && t.State == "available" &&
		t.House == "" && t.Owner == "" && t.Discovered > 0 && t.FoundBy != "" &&
		!protectedArtMaterial(t) && len(t.Pixels) == 8*8*6
}

func galleryTiles(d *Durable) []Toy {
	var tiles []Toy
	for _, t := range d.Objects {
		if looseGalleryTile(t) {
			if _, err := hex.DecodeString(t.Pixels); err == nil {
				tiles = append(tiles, t)
			}
		}
	}
	sort.Slice(tiles, func(i, j int) bool { return tiles[i].ID < tiles[j].ID })
	unique := tiles[:0]
	seen := map[string]bool{}
	for _, t := range tiles {
		image := strings.ToLower(t.Pixels)
		if !seen[image] {
			seen[image] = true
			unique = append(unique, t)
		}
	}
	return unique
}

func mosaicSize(available int) (columns, rows int) {
	for h := 2; h <= 3; h++ {
		for w := h; w <= 4; w++ {
			if area := w * h; area <= available && area > columns*rows {
				columns, rows = w, h
			}
		}
	}
	return columns, rows
}

func galleryTileRoom(d *Durable, p Project) int {
	space := houseSpace(d, p, "")
	return min(pixelSlotsAvailable(d, p.ID), space.Categories["artwork"].Available+space.Categories["general"].Available)
}

// Reserved tiles still use their source's loose slot in transit. Each keeps a
// separate claim on its destination slot until it is stored or cancelled.
func mosaicReservations(d *Durable, house, exclude string) []Toy {
	var reserved []Toy
	for _, id := range d.MosaicDrafts[house].Tiles {
		t := d.Objects[id]
		if id != exclude && t.ID != "" && t.ReservedFor == house && t.House != house {
			reserved = append(reserved, storedAt(t, house))
		}
	}
	return reserved
}

func communityArtEnabled(d *Durable) bool {
	return communitySettings(d).Autonomous && worldSettings(d).Autonomous && worldSettings(d).Carry > 0 && len(d.Residents) >= 2
}

func communityArtAcceptsLoose(d *Durable) bool {
	if !communityArtEnabled(d) || pixelCollection(d).Stored == 0 {
		return false
	}
	for _, p := range d.Projects {
		if p.Kind != "community gallery" {
			continue
		}
		if p.Finished == 0 {
			return !p.Paused && !p.Hidden
		}
		return gallery(p) && artworkRoom(d, p) && galleryTileRoom(d, p) >= 4
	}
	return communalAvailable(d, "community gallery")
}

func startMosaic(d *Durable, p Project, f Familiar, tiles []Toy) MosaicDraft {
	width, height := mosaicSize(min(len(tiles), galleryTileRoom(d, p)))
	if width == 0 || !artworkRoom(d, p) {
		return MosaicDraft{}
	}
	type sample struct {
		tone, pattern int
	}
	tones := make(map[string]sample, len(tiles))
	for _, t := range tiles {
		tone, pattern := fragmentTone(t)
		tones[t.ID] = sample{tone, pattern}
	}
	// A coherent palette progresses in tone, with patterned tiles breaking ties.
	warm := taste(f, "collect") >= 14
	sort.SliceStable(tiles, func(i, j int) bool {
		a, b := tones[tiles[i].ID], tones[tiles[j].ID]
		if a.tone == b.tone {
			return a.pattern > b.pattern
		}
		if warm {
			return a.tone > b.tone
		}
		return a.tone < b.tone
	})
	name := "Colours from our neighbourhood"
	if f.mind().Language == "de" {
		name = "Farben unserer Nachbarschaft"
	}
	draft := MosaicDraft{Artist: f.ID, Name: name, Columns: width, Rows: height, Created: now()}
	for _, t := range tiles[:width*height] {
		t.ReservedFor = p.ID
		d.Objects[t.ID] = t
		draft.Tiles = append(draft.Tiles, t.ID)
	}
	if d.MosaicDrafts == nil {
		d.MosaicDrafts = map[string]MosaicDraft{}
	}
	d.MosaicDrafts[p.ID] = draft
	logHouse(d, p.ID, f.ID, "planned mosaic", name)
	return draft
}

func planGalleryMosaic(d *Durable, f *Familiar, l *Life, host string) bool {
	if !communityArtEnabled(d) || l.Energy < 42 || l.Session != "" ||
		l.Cooldown[mosaicDelivery] > now() || contains([]string{"eating", "resting", "sleeping"}, f.Schedule.Activity) {
		return false
	}
	for _, p := range d.Projects {
		if !gallery(p) {
			continue
		}
		if _, value := worstRepair(d, p); value < wearSettings(d).Urgent {
			return false
		}
		draft := d.MosaicDrafts[p.ID]
		if draft.Name == "" {
			if !artworkRoom(d, p) || galleryTileRoom(d, p) < 4 {
				return false
			}
			draft = startMosaic(d, p, *f, galleryTiles(d))
		}
		workers := 0
		for _, w := range d.Work {
			if w.Project == p.ID && w.Kind == mosaicDelivery {
				workers++
			}
		}
		if workers >= 2 {
			return false
		}
		for _, oid := range draft.Tiles {
			t := d.Objects[oid]
			if t.State == "available" && t.Actor == "" && t.ReservedFor == p.ID {
				leaveHouse(d, f.ID)
				return beginWork(d, f, l, t.normal(host), p.ID, mosaicDelivery) == nil
			}
		}
		return false
	}
	return false
}

func mosaicWorkAllowed(d *Durable, p Project, t Toy) bool {
	return gallery(p) && t.ReservedFor == p.ID && contains(d.MosaicDrafts[p.ID].Tiles, t.ID)
}

func deliverMosaicTile(d *Durable, p Project, f *Familiar, l *Life, t Toy) {
	t = storedAt(t, p.ID)
	t.X, t.Y, t.Display, t.Touched = p.X, p.Y, p.Display, now()
	d.Objects[t.ID] = t
	delete(d.Work, f.ID)
	l.Cooldown[mosaicDelivery] = now() + 30
	draft := d.MosaicDrafts[p.ID]
	if !contains(draft.Artists, f.ID) {
		draft.Artists = append(draft.Artists, f.ID)
		d.MosaicDrafts[p.ID] = draft
	}
	logHouse(d, p.ID, f.ID, "contributed a fragment", t.Name)
	taskActivity(f, l, "organising", "lay a mosaic tile", "I delivered a fragment for our gallery.")
	for _, oid := range draft.Tiles {
		if d.Objects[oid].House != p.ID {
			return
		}
	}
	a := Artwork{ID: id(), House: p.ID, Owner: draft.Artist, Name: draft.Name,
		Fragments: draft.Tiles, Columns: draft.Columns, Rows: draft.Rows, Artists: draft.Artists,
		Exhibition: true, Created: now()}
	saveArtwork(d, a)
	cancelMosaic(d, p.ID)
	logHouse(d, p.ID, f.ID, "assembled artwork", a.Name)
	f.remember("achievement", "Completed a communal mosaic.", a.ID, "private")
}

func cancelMosaic(d *Durable, house string) {
	draft := d.MosaicDrafts[house]
	for fid, w := range d.Work {
		if w.Project == house && w.Kind == mosaicDelivery {
			interruptWork(d, fid)
		}
	}
	for _, oid := range draft.Tiles {
		if t := d.Objects[oid]; t.ID != "" && t.ReservedFor == house {
			t.ReservedFor = ""
			d.Objects[oid] = t
		}
	}
	delete(d.MosaicDrafts, house)
}

func pruneMosaics(d *Durable) {
	for house, draft := range d.MosaicDrafts {
		if !gallery(d.Projects[house]) || now()-draft.Created >= 3600 {
			cancelMosaic(d, house)
		}
	}
}

func cancelMosaicCommand(d *Durable, p Project, c Command) error {
	if d.MosaicDrafts[p.ID].Name == "" || !c.Reserve {
		return errors.New("confirm cancelling the communal mosaic")
	}
	cancelMosaic(d, p.ID)
	logHouse(d, p.ID, c.ID, "cancelled mosaic", p.Name)
	return nil
}
