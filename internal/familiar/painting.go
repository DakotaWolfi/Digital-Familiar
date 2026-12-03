package familiar

import (
	"encoding/hex"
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
	if t.Kind != "pixel" || t.PixelSize != 8 || len(t.Pixels) != 8*8*6 {
		return Pigment{}, errors.New("choose an intact 8×8 RGB pixel fragment")
	}
	raw, err := hex.DecodeString(t.Pixels)
	if err != nil {
		return Pigment{}, errors.New("invalid RGB fragment")
	}
	return imagePigment(raw), nil
}

func pigmentEligible(d *Durable, t Toy, actor string) bool {
	return t.ID != "" && !protectedArtMaterial(t) && !fragmentDisplayed(d, t.ID) &&
		(t.State == "available" || t.State == "stored") &&
		(t.Owner == "" || actor != "" && t.Owner == actor && d.Residents[actor].ID != "") &&
		(t.House == "" || houseAccess(d.Projects[t.House], actor))
}

func addPigment(d *Durable, t Toy) error {
	credit, err := fragmentPigment(t)
	if err != nil {
		return err
	}
	balance := d.Pigments
	for i, value := range credit {
		if balance[i] < 0 || balance[i] > pigmentLimit-value {
			return errors.New("the pigment ledger is full")
		}
		balance[i] += value
	}
	d.Pigments = balance
	delete(d.Objects, t.ID)
	return nil
}

func recyclePigment(d *Durable, c Command) (Pigment, error) {
	t := d.Objects[c.Target]
	if !c.Reserve || c.Text != "recycle fragment into pigments" || !pigmentEligible(d, t, c.ID) {
		return d.Pigments, errors.New("confirm recycling an available, unprotected fragment")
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
	for _, w := range d.Work {
		if w.Project == house && w.Kind == paintingDelivery {
			return true
		}
	}
	return false
}

func duplicateLooseFragment(d *Durable, t Toy) bool {
	for _, other := range d.Objects {
		if other.ID != t.ID && looseGalleryTile(other) && strings.EqualFold(t.Pixels, other.Pixels) {
			return true
		}
	}
	return false
}

func planGalleryPainting(d *Durable, f *Familiar, l *Life, host string) bool {
	if !communityArtEnabled(d) || l.Energy < 48 || l.Session != "" ||
		l.Cooldown[paintingDelivery] > now() || contains([]string{"eating", "resting", "sleeping"}, f.Schedule.Activity) {
		return false
	}
	for _, p := range d.Projects {
		if !gallery(p) {
			continue
		}
		if _, value := worstRepair(d, p); value < wearSettings(d).Urgent {
			return false
		}
		var cloth Toy
		if d.Pigments[0]+d.Pigments[1]+d.Pigments[2] >= 8*channelUnit && !paintReservations(d, p.ID) &&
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

// Compose a small landscape from a deterministic palette, horizon and texture.
// Scale each channel independently into its budget and charge the actual raster.
func composePainting(seed uint32, balance Pigment) ([]byte, Pigment) {
	raw := make([]byte, paintSize*paintSize*3)
	sunX, sunY := 3+int(seed%10), 3+int(seed/10%4)
	horizon := 9 + int(seed/40%3)
	for y := range paintSize {
		for x := range paintSize {
			i := 3 * (y*paintSize + x)
			dx, dy := x-sunX, y-sunY
			ridge := horizon - absInt((x+int(seed%7))%9-4)
			switch {
			case dx*dx+dy*dy <= 5:
				raw[i], raw[i+1], raw[i+2] = 245, 180, 95
			case y < ridge:
				raw[i], raw[i+1], raw[i+2] = byte(44+y*11), byte(58+y*5), byte(130+y*4)
			case y < horizon:
				raw[i], raw[i+1], raw[i+2] = 23, byte(35+x*3), 72
			default:
				ripple := byte((x*7 + y*13 + int(seed%41)) % 38)
				raw[i], raw[i+1], raw[i+2] = 32+ripple, 67+ripple, 91+ripple
			}
		}
	}
	demand := imagePigment(raw)
	for i, value := range raw {
		channel := i % 3
		raw[i] = byte(int64(value) * min(demand[channel], max(0, balance[channel])) / demand[channel])
	}
	return raw, imagePigment(raw)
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
	seed := seedOf(f.ID+p.ID, now()+f.Schedule.Steps)
	image, pigment := composePainting(seed, d.Pigments)
	for channel, cost := range pigment {
		d.Pigments[channel] -= cost
	}
	title := []string{"Evening shoreline", "Copper hills", "A quiet horizon"}[seed%3]
	if f.mind().Language == "de" {
		title = []string{"Abend am Ufer", "Kupferhügel", "Ein stiller Horizont"}[seed%3]
	}
	t := Toy{ID: id(), Kind: "painting", Name: title, House: p.ID, State: "stored", Owner: f.ID,
		Pixels: hex.EncodeToString(image), PixelSize: paintSize, PixelSource: "original painting",
		ResourceOrigin: p.Host, CraftedBy: f.Name, Created: now(), X: p.X, Y: p.Y, Display: p.Display}.normal(p.Host)
	delete(d.Objects, canvas.ID)
	delete(d.Work, f.ID)
	d.Objects[t.ID] = t
	saveArtwork(d, Artwork{ID: id(), House: p.ID, Owner: f.ID, Name: title, Painting: t.ID, Exhibition: true,
		Artists: []string{f.ID}, Created: now(), Pigment: pigment})
	logHouse(d, p.ID, f.ID, "finished a painting", title)
	taskActivity(f, l, "building", "paint a gallery canvas", "I made a painting with colours we recovered.")
	f.remember("achievement", "Painted "+title+".", t.ID, "private")
}
