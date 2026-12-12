package familiar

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

func artworkAttachment(f Familiar, object string) bool {
	for _, memory := range f.Memories {
		if memory.Other == object && contains([]string{"gift", "favourite", "bond", "owner note"}, memory.Kind) {
			return true
		}
	}
	return false
}
