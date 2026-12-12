package familiar

import (
	"errors"
	"strings"
)

const (
	paintingDelivery = "gallery painting"
	pigmentDelivery  = "gallery pigments"
	paintSize        = 16
	channelUnit      = 255
	pigmentLimit     = 1 << 30
)

// Pigment stores exact, opaque RGB channel sums in red, green, blue order.
// A normalized pixel unit (255) is only a display scale.
type Pigment [3]int64

func imagePigment(raw []byte) (sum Pigment) {
	for index, value := range raw {
		sum[index%3] += int64(value)
	}
	return sum
}

func fragmentPigment(t Toy) (Pigment, error) {
	raw, mask, err := fragmentRaster(t)
	if err != nil {
		return Pigment{}, err
	}
	var credit Pigment
	for i := range len(raw) / 3 {
		if !missingPixel(mask, i) {
			for j := range 3 {
				credit[j] += int64(raw[i*3+j])
			}
		}
	}
	return credit, nil
}

func addPigment(d *Durable, t Toy) error {
	if err := creditArtworkPigment(d, t); err != nil {
		return err
	}
	delete(d.Objects, t.ID)
	return nil
}

func creditArtworkPigment(d *Durable, t Toy) error {
	credit, err := fragmentPigment(t)
	if t.Kind == "painting" {
		credit, err = paintingInvestment(t)
	} else {
		for i := range credit {
			credit[i] *= pigmentCoverage
		}
	}
	if err != nil {
		return err
	}
	if !creditPaint(d, credit) {
		return errors.New("the pigment ledger is full")
	}
	if t.Kind == "pixel" {
		recoverExactColours(d, t)
		d.Cycle.RecycledFragments++
	}
	return nil
}

func recyclePigment(d *Durable, c Command) (Pigment, error) {
	t := d.Objects[c.Target]
	confirmation := "recycle fragment into pigments"
	if t.Kind == "painting" {
		confirmation = "recycle painting into pigments"
	}
	if !c.Reserve || c.Text != confirmation {
		return d.Pigments, errors.New("confirm permanent pigment recycling")
	}
	if status := recyclingEligibility(d, t, c.ID); status.Reason != "" {
		return d.Pigments, errors.New(status.Reason)
	}
	if err := addPigment(d, t); err != nil {
		return d.Pigments, err
	}
	if t.House != "" {
		logHouse(d, t.House, c.ID, "recycled pigment", t.Name)
	}
	return d.Pigments, nil
}

func paintReservations(d *Durable, house string) bool {
	for _, draft := range d.PaintingDrafts {
		if draft.House == house {
			return true
		}
	}
	for _, w := range d.Work {
		if w.Project == house && w.Kind == paintingDelivery {
			return true
		}
	}
	return false
}

func duplicateLooseFragment(d *Durable, t Toy) bool {
	if clutter(d).DisableLifecycleRecycling {
		return false
	}
	for _, other := range d.Objects {
		if other.ID != t.ID && looseGalleryTile(other) && strings.EqualFold(t.Pixels, other.Pixels) {
			return true
		}
	}
	return false
}

func paintingVenue(p Project, artist string) bool {
	return gallery(p) || isHouse(p) && !communal(p) && p.Owner == artist && artist != "" && !p.Hidden && !p.Locked
}

func planGalleryPainting(d *Durable, f *Familiar, l *Life, host string) bool {
	if !worldSettings(d).Autonomous || worldSettings(d).Carry == 0 || d.PaintingDrafts[f.ID].Canvas != "" || l.Energy < 48 || l.Session != "" ||
		l.Cooldown[paintingDelivery] > now() || contains([]string{"eating", "resting", "sleeping"}, f.Schedule.Activity) {
		return false
	}
	for _, p := range d.Projects {
		if !paintingVenue(p, f.ID) || gallery(p) && !communityArtEnabled(d) {
			continue
		}
		if _, value := worstRepair(d, p); value < wearSettings(d).Urgent {
			return false
		}
		var cloth Toy
		owned := pigmentReserve(d, p.ID).Balance
		if (d.Pigments[0]+d.Pigments[1]+d.Pigments[2] >= 8*channelUnit || owned[0]+owned[1]+owned[2] >= pigmentCoverage*8*channelUnit) && !paintReservations(d, p.ID) &&
			artworkRoom(d, p) && canStore(d, p.ID, Toy{Kind: "painting"}) && len(d.Objects) < worldObjectLimit {
			for _, t := range d.Objects {
				if t.Kind == "cloth" && eligibleHomeMaterial(d, t, f.ID) && t.SupplyFor == "" &&
					(cloth.ID == "" || t.ID < cloth.ID) {
					cloth = t
				}
			}
		}
		l.Cooldown[paintingDelivery] = now() + 90
		if cloth.ID != "" {
			leaveHouse(d, f.ID)
			return beginWork(d, f, l, cloth.normal(host), p.ID, paintingDelivery) == nil
		}
		if !gallery(p) {
			continue
		}
		// Only recycle an unclaimed, idle duplicate automatically. The keeper
		// remains eligible for a mosaic and is checked again at delivery.
		var spare Toy
		for _, t := range d.Objects {
			if looseGalleryTile(t) && now()-lastTouched(t) >= 300 && (spare.ID == "" || t.ID > spare.ID) &&
				duplicateLooseFragment(d, t) {
				if _, err := fragmentPigment(t); err == nil {
					spare = t
				}
			}
		}
		if spare.ID != "" {
			leaveHouse(d, f.ID)
			return beginWork(d, f, l, spare.normal(host), p.ID, pigmentDelivery) == nil
		}
		return false
	}
	return false
}

func deliverGalleryPigment(d *Durable, p Project, f *Familiar, l *Life, t Toy) {
	// This task owns the temporary lock; the underlying fragment must still
	// satisfy the same protection rules and have a separate surviving copy.
	t.Actor, t.State = "", "available"
	if !looseGalleryTile(t) || !duplicateLooseFragment(d, t) || addPigment(d, t) != nil {
		interruptWork(d, f.ID)
		return
	}
	delete(d.Work, f.ID)
	logHouse(d, p.ID, f.ID, "recycled pigment", t.Name)
	taskActivity(f, l, "organising", "sort recycled pigments", "I recovered colours from a duplicate fragment.")
}

func deliverGalleryPainting(d *Durable, p Project, f *Familiar, l *Life, canvas Toy) {
	if canvas.Kind != "cloth" || canvas.Gift || canvas.Pinned || canvas.Favourite || canvas.Hidden || canvas.Locked ||
		(canvas.Owner != "" && canvas.Owner != f.ID) {
		interruptWork(d, f.ID)
		return
	}
	startPainting(d, p, f, l, canvas)
}
