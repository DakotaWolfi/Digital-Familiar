package familiar

import (
	"encoding/hex"
	"slices"
	"sort"
)

const minimumArtworkAge = 6 * 60 * 60

type RecyclingEligibility struct {
	Reason, Artwork, ArtworkName string
}

func recyclingEligibility(d *Durable, t Toy, actor string) RecyclingEligibility {
	for _, a := range d.Artworks {
		if t.ID != "" && (a.Painting == t.ID || contains(a.Fragments, t.ID)) {
			return RecyclingEligibility{Reason: "Part of an existing artwork", Artwork: a.ID, ArtworkName: a.Name}
		}
	}
	show := func(reason string) RecyclingEligibility { return RecyclingEligibility{Reason: reason} }
	for _, draft := range d.MosaicDrafts {
		if contains(draft.Tiles, t.ID) {
			return show("Reserved for an unfinished mosaic")
		}
	}
	switch {
	case t.Owner != "" && d.Residents[t.Owner].ID == "":
		return show("Owner currently away")
	case t.Actor != "" || t.ReservedFor != "" || t.SupplyFor != "" || t.State == "carried":
		return show("Active work or carrying reservation")
	case protectedArtMaterial(t):
		return show("Protected possession")
	case t.ID == "" || !contains([]string{"stored", "available"}, t.State) ||
		t.Owner != "" && t.Owner != actor || t.House != "" && !houseAccess(d.Projects[t.House], actor):
		return show("Insufficient permissions")
	}
	var err error
	if t.Kind == "painting" {
		_, err = paintingInvestment(t)
	} else {
		_, err = fragmentPigment(t)
	}
	if err != nil {
		return show("Unsupported artwork format")
	}
	return RecyclingEligibility{}
}

func legacyBlocks(t Toy) bool {
	data, err := hex.DecodeString(t.Pixels)
	if err != nil || t.PixelSize != 8 || len(data) != 8*8*3 || t.PixelSource != "procedural" {
		return false
	}
	for y := 0; y < 8; y += 2 {
		for x := 0; x < 8; x += 2 {
			i := 3 * (y*8 + x)
			if !slices.Equal(data[i:i+3], data[i+3:i+6]) || !slices.Equal(data[i:i+6], data[i+24:i+30]) {
				return false
			}
		}
	}
	return true
}

func artworkAttachment(f Familiar, object string) bool {
	for _, memory := range f.Memories {
		if memory.Other == object && contains([]string{"gift", "favourite", "bond", "owner note"}, memory.Kind) {
			return true
		}
	}
	return false
}

func reconsiderArtwork(d *Durable, f *Familiar, l *Life) bool {
	if !worldSettings(d).Autonomous || l.Energy < 49 || l.Session != "" || l.Partner != "" ||
		l.Cooldown["reconsider art"] > now() || contains([]string{"eating", "sleeping", "resting"}, f.Schedule.Activity) {
		return false
	}
	l.Cooldown["reconsider art"] = now() + 900
	if seedOf(f.ID, f.Schedule.Steps)%4 != 0 {
		return false
	}
	p := d.Projects[d.HouseOccupants[f.ID]]
	if !houseAccess(p, f.ID) || p.Hidden || p.Locked || communal(p) && !communitySettings(d).Autonomous {
		return false
	}
	tasteColour := fragmentPreference(pixelCollection(d), *f, *l)
	pigment := paintBalance(d)
	need := pigment[0]+pigment[1]+pigment[2] < pigmentCoverage*32*channelUnit
	pressure := !canStore(d, p.ID, Toy{Kind: "pixel"})
	value := func(t Toy) int {
		if artworkAttachment(*f, t.ID) {
			return 1000
		}
		if t.Kind == "painting" {
			return 700
		}
		score := patchScore(ImagePatch{RGB: t.Pixels, Size: t.PixelSize}, tasteColour)
		if legacyBlocks(t) {
			score -= 28
		}
		return score
	}
	for _, artwork := range houseArt(d, p.ID) {
		created := artwork.Created
		if created == 0 {
			created = p.Finished
			for _, oid := range artwork.Fragments {
				created = max(created, d.Objects[oid].Created)
			}
		}
		if artwork.Owner != f.ID || created == 0 || now()-created < minimumArtworkAge ||
			artworkAttachment(*f, artwork.ID) || slices.ContainsFunc(artwork.Artists, func(id string) bool { return id != f.ID }) {
			continue
		}
		if artwork.Painting != "" {
			t := d.Objects[artwork.Painting]
			if !need || !pressure || protectedArtMaterial(t) || t.Owner != f.ID || artworkAttachment(*f, t.ID) {
				continue
			}
			delete(d.Artworks, artwork.ID)
			if recyclingEligibility(d, t, f.ID).Reason != "" || addPigment(d, t) != nil {
				saveArtwork(d, artwork)
				continue
			}
			logHouse(d, p.ID, f.ID, "recycled a painting", artwork.Name)
		} else {
			poorFit := false
			safe := len(artwork.Fragments) >= 2
			for _, oid := range artwork.Fragments {
				t := d.Objects[oid]
				if t.ID == "" || t.House != p.ID || t.State != "stored" || t.Owner != f.ID && !(communal(p) && t.Owner == "" && len(artwork.Artists) == 1) ||
					protectedArtMaterial(t) || artworkAttachment(*f, t.ID) {
					safe = false
				}
				poorFit = poorFit || value(t) < 600
			}
			if !safe || !poorFit || !pressure && !need && !character(*f, "creative", "kreativ") {
				continue
			}
			delete(d.Artworks, artwork.ID)
			logHouse(d, p.ID, f.ID, "disassembled artwork", artwork.Name)
		}
		l.Cooldown["reconsider art"] = now() + minimumArtworkAge
		l.Cooldown["room organisation"] = now() + 600
		taskActivity(f, l, "organising", "reconsider my artwork", "I am making room for a different composition.")
		return true
	}
	if !need && !pressure {
		return false
	}
	var candidates []Toy
	for _, t := range d.Objects {
		if t.House == p.ID && t.Owner == f.ID && t.Created > 0 && now()-t.Created >= minimumArtworkAge &&
			recyclingEligibility(d, t, f.ID).Reason == "" && value(t) < 600 {
			candidates = append(candidates, t)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, b := value(candidates[i]), value(candidates[j])
		return a < b || a == b && candidates[i].ID < candidates[j].ID
	})
	if len(candidates) == 0 || addPigment(d, candidates[0]) != nil {
		return false
	}
	l.Cooldown["reconsider art"] = now() + minimumArtworkAge
	logHouse(d, p.ID, f.ID, "recycled pigment", candidates[0].Name)
	taskActivity(f, l, "organising", "sort colours for a new artwork", "I kept the patterns I want to work with.")
	return true
}
