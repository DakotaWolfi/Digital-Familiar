package familiar

import (
	"errors"
	"sort"
	"strings"
)

type InteriorPlacement struct {
	X, Y      int
	Room      string
	Container string `json:",omitempty"`
	Manual    bool   `json:",omitempty"`
}
type InteriorOccupant struct {
	ID string
	At InteriorPlacement
}

var interiorRooms = []string{"bedroom", "workshop", "pantry", "playroom", "gallery", "storage", "treasures"}

func roomFor(t Toy) string {
	switch t.Kind {
	case "bed", "pillow", "cushion", "nap cushion", "blanket", "nest", "cloth":
		return "bedroom"
	case "component", "board", "led", "robot", "radio", "circuit", "workbench", "metal", "bench":
		return "workshop"
	case "ball", "puzzle":
		return "playroom"
	case "pixel", "decoration", "sign", "mosaic", "carpet":
		return "gallery"
	case "crystal", "rare collectible":
		return "treasures"
	case "cookie", "fruit", "biscuit", "moonberry", "treat", "food bowl":
		return "pantry"
	}
	return "storage"
}
func placementFor(t Toy) *InteriorPlacement {
	if t.Interior != nil {
		return t.Interior
	}
	if t.State == "installed" {
		return &InteriorPlacement{X: t.X, Y: t.Y, Room: roomFor(t), Manual: true}
	}
	return nil
}
func interiorContainer(t Toy) bool { return contains([]string{"chest", "shelf"}, t.Kind) }
func containerItems(d *Durable, container Toy, exclude string) []Toy {
	var items []Toy
	for _, existing := range contentsOf(d, container.ID) {
		if existing.ID == exclude {
			continue
		}
		if loanedFrom(d, existing, container.House) {
			existing.House, existing.State, existing.Actor = container.House, "stored", ""
		}
		if existing.House == container.House {
			items = append(items, existing)
		}
	}
	return items
}

func containerRoom(d *Durable, container, item Toy) bool {
	return storageSlots(append(containerItems(d, container, item.ID), item)) <= furnishedStorage(container)
}

func matchingContainer(d *Durable, p Project, t Toy, room string) *InteriorPlacement {
	if interiorContainer(t) {
		return nil
	}
	var location *InteriorPlacement
	for _, box := range d.Objects {
		if box.House != p.ID || box.State != "installed" || box.Hidden || box.Locked || !interiorContainer(box) ||
			box.Owner != t.Owner && !(box.Owner == "" && box.Shared) || box.ReservedFor != "" || box.SupplyFor != "" {
			continue
		}
		at := placementFor(box)
		if at.Room != room || location != nil && location.Container < box.ID {
			continue
		}
		put := t
		put.Interior = &InteriorPlacement{Room: room, X: at.X, Y: at.Y, Container: box.ID}
		if fitsStoragePlacement(d, p, put) && containerRoom(d, box, put) {
			location = put.Interior
		}
	}
	return location
}

func fitsStoragePlacement(d *Durable, p Project, t Toy) bool {
	current := houseSpace(d, p, "")
	return storageSlots(append(houseItems(d, p.ID, t.ID), t)) <= max(current.Stored, current.Storage)
}

func interiorItem(d *Durable, p Project, t Toy, c Command) (any, error) {
	if t.ID == "" || t.House != p.ID || t.Actor != "" || (t.ReservedFor != "" || t.SupplyFor != "") {
		return nil, errors.New("select an available household item")
	}
	if fragmentDisplayed(d, t.ID) && c.Value != "house-label-item" {
		return nil, errors.New("disassemble the artwork before moving a fragment")
	}
	if c.Value == "house-position" && interiorContainer(t) {
		for _, o := range contentsOf(d, t.ID) {
			if o.Locked || o.ReservedFor != "" || o.Actor != "" {
				return nil, errors.New("release or unlock the items in this container first")
			}
		}
	}
	if t.Locked && !(c.Value == "house-item-state" && c.Name == "unlock") && !(c.Value == "house-item-state" && c.Name == "favourite") {
		return nil, errors.New("unlock the item first")
	}
	switch c.Value {
	case "house-position":
		if !posValid(c.X, c.Y) || !contains(interiorRooms, c.Name) {
			return nil, errors.New("choose a valid room and position")
		}
		if t.State == "installed" {
			if err := canInstall(d, p, t, c.Name); err != nil {
				return nil, err
			}
		}
		if c.Text != "" {
			target := d.Objects[c.Text]
			if target.ID == t.ID || interiorContainer(t) || target.House != p.ID || !interiorContainer(target) || target.State != "installed" || t.State == "installed" || target.Actor != "" || (target.ReservedFor != "" || target.SupplyFor != "") {
				return nil, errors.New("choose a shelf or chest in this house")
			}
			candidate := t
			candidate.Interior = &InteriorPlacement{Room: c.Name, Container: target.ID, Manual: true}
			if !containerRoom(d, target, candidate) {
				return nil, errors.New("this container is full")
			}
			if at := placementFor(target); at != nil {
				c.Name, c.X, c.Y = at.Room, at.X, at.Y
			} else {
				c.Name = roomFor(target)
			}
		}
		t.Interior = &InteriorPlacement{X: c.X, Y: c.Y, Room: c.Name, Manual: true, Container: c.Text}
		if t.State == "stored" && !fitsStoragePlacement(d, p, t) {
			return nil, errors.New("this change needs one free storage slot")
		}
		t.Moved = now()
	case "house-label-item":
		name, e := nameFor(c.Name)
		if e != nil {
			return nil, e
		}
		t.Name = name
	case "house-item-state":
		switch c.Name {
		case "lock", "unlock":
			t.Locked = c.Name == "lock"
		case "favourite":
			t.Favourite = c.Reserve
		case "store":
			if t.State == "installed" {
				if len(contentsOf(d, t.ID)) > 0 {
					return nil, errors.New("empty this container first")
				}
				if !canStore(d, p.ID, t) {
					return nil, errors.New("make room in storage before uninstalling furniture")
				}
			}
			t.State = "stored"
			if at := placementFor(t); at != nil {
				at = copyState(at)
				at.Container = ""
				t.Interior = at
			}
		default:
			return nil, errors.New("choose an item action")
		}
	case "house-give-item":
		f, ok := d.Residents[c.ID]
		if !ok || t.Owner != f.ID && t.Owner != p.Owner && t.Owner != "" {
			return nil, errors.New("select the item owner or an eligible possession")
		}
		if len(contentsOf(d, t.ID)) > 0 {
			return nil, errors.New("empty this container first")
		}
		if t.Owner != "" && t.Owner != f.ID {
			giver := d.Residents[t.Owner]
			if giver.ID == "" {
				return nil, errors.New("The item owner is away.")
			}
			l := giver.life()
			offer, err := offerGift(d, &giver, &l, Command{Other: t.ID, Target: f.ID}, p.Host)
			if err != nil {
				return nil, err
			}
			giver.setLife(l)
			if !stateFits(d.Config, giver) {
				return nil, errors.New("The gift exceeds the owner’s state quota.")
			}
			d.Residents[giver.ID] = giver
			return offer, nil
		}
		if e := storePossession(d, &f, t); e != nil {
			return nil, e
		}
		d.Residents[f.ID] = f
		logHouse(d, p.ID, f.ID, "retrieved", t.Name)
		return nil, nil
	case "house-recycle-item":
		if t.Favourite || t.Kind == "rare collectible" || !c.Reserve || len(contentsOf(d, t.ID)) > 0 {
			return nil, errors.New("choose an ordinary unprotected household item")
		}
		delete(d.Objects, t.ID)
		logHouse(d, p.ID, c.ID, "recycled", t.Name)
		return nil, nil
	}
	if interiorContainer(t) && t.Interior != nil {
		for _, o := range contentsOf(d, t.ID) {
			o.Interior = copyState(o.Interior)
			o.Interior.X, o.Interior.Y, o.Interior.Room = t.Interior.X, t.Interior.Y, t.Interior.Room
			d.Objects[o.ID] = o
		}
	}
	d.Objects[t.ID] = t
	if c.Value == "house-position" {
		logHouse(d, p.ID, c.ID, "arranged", t.Name)
	}
	return t, nil
}
func contentsOf(d *Durable, container string) []Toy {
	var out []Toy
	for _, t := range d.Objects {
		if t.Interior != nil && t.Interior.Container == container {
			out = append(out, t)
		}
	}
	return out
}
func organiseHouse(d *Durable, f *Familiar, l *Life) bool {
	if !worldSettings(d).Autonomous || l.Energy < 40 || l.Session != "" || l.Cooldown["room organisation"] > now() ||
		contains([]string{"sleeping", "resting", "eating"}, f.Schedule.Activity) {
		return false
	}
	p := d.Projects[d.HouseOccupants[f.ID]]
	if !houseAccess(p, f.ID) {
		return false
	}
	var ids []string
	for id, t := range d.Objects {
		if t.House == p.ID && !t.Locked && !t.Hidden && t.Actor == "" && t.ReservedFor == "" && t.SupplyFor == "" && placementFor(t) == nil && t.Kind != "pixel" && (t.Owner == f.ID || t.Owner == "") {
			ids = append(ids, id)
		}
	}
	if worldSettings(d).Carry == 0 {
		return false
	}
	sort.Strings(ids)
	art := chooseArtwork(d, p, *f)
	delay := int64(90)
	if character(*f, "tidy", "organised", "ordentlich") {
		delay = 35
	}
	if len(art) > 0 && (len(ids) == 0 || taste(*f, "collect") >= 14 || character(*f, "creative", "kreativ")) {
		t := d.Objects[art[0]]
		if beginWork(d, f, l, t, p.ID, "artwork") == nil {
			w := d.Work[f.ID]
			w.Source = art[1]
			d.Work[f.ID] = w
			l.Cooldown["room organisation"] = now() + delay
			return true
		}
	}
	for _, id := range ids {
		t := d.Objects[id]
		if stackable(t) && matchingContainer(d, p, t, roomFor(t)) == nil {
			continue
		}
		if beginWork(d, f, l, t, p.ID, "organise") == nil {
			l.Cooldown["room organisation"] = now() + delay
			return true
		}
	}
	return false
}

func finishOrganisation(d *Durable, f *Familiar, l *Life, p Project, t Toy, w Work) {
	interruptWork(d, f.ID)
	t = d.Objects[t.ID]
	if w.Kind == "artwork" {
		name := "Household mosaic"
		if strings.EqualFold(f.mind().Language, "de") {
			name = "Hausmosaik"
		}
		if _, err := makeArtwork(d, p, f.ID, name, []string{t.ID, w.Source}); err != nil {
			return
		}
		taskActivity(f, l, "organising", "assemble a mosaic", "I arranged some of my fragments.")
		return
	}
	room := roomFor(t)
	if t.Favourite || character(*f, "collector", "curious", "neugierig") && t.Kind == "decoration" {
		room = "treasures"
	}
	seed := seedOf(t.ID, 0)
	t.Interior = &InteriorPlacement{X: 180 + int(seed%650), Y: 220 + int(seed/650%620), Room: room}
	if location := matchingContainer(d, p, t, room); location != nil {
		t.Interior = location
	}
	if t.Interior.Container == "" && (t.Kind != "led" || !specialisedLighting(d, p, *f)) && furnitureInfo[t.Kind].Purpose != "" && canInstall(d, p, t, room) == nil {
		t.State = "installed"
	}
	d.Objects[t.ID] = t
	awardSkill(f, "organisation")
	_ = enterHouse(d, *f, p)
	taskActivity(f, l, "organising", "arrange "+t.Name, "I put a possession in its room.")
	logHouse(d, p.ID, f.ID, "organised", t.Name)
}

func occupantLocation(d *Durable, p Project, f Familiar) InteriorPlacement {
	l := f.life()
	room := "playroom"
	switch f.Schedule.Activity {
	case "sleeping", "resting", "settling":
		room = "bedroom"
	case "eating":
		room = "pantry"
	case "building":
		room = "workshop"
	case "organising", "collecting", "carrying":
		room = "storage"
		if name := strings.TrimPrefix(l.Goal, "arrange "); name != l.Goal {
			for _, t := range d.Objects {
				if t.House == p.ID && t.Name == name && t.Interior != nil {
					room = t.Interior.Room
					break
				}
			}
		}
	}
	if p.Improvement != nil && d.Work[f.ID].Phase == "repair" {
		switch p.Improvement.Goal {
		case "floor":
			room = "playroom"
		case "entrance", "supports":
			room = "storage"
		case "roof", "walls":
			room = "bedroom"
		}
	}
	v := seedOf(f.ID, 0)
	return InteriorPlacement{Room: room, X: 180 + int(v%550), Y: 250 + int(v/550%520)}
}
