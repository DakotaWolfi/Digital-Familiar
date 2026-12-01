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
	case "pixel", "decoration", "sign", "mosaic":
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
func interiorItem(d *Durable, p Project, t Toy, c Command) (any, error) {
	if t.ID == "" || t.House != p.ID || t.Actor != "" || (t.ReservedFor != "" || t.SupplyFor != "") {
		return nil, errors.New("select an available household item")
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
		if c.Text != "" {
			target := d.Objects[c.Text]
			if target.ID == t.ID || interiorContainer(t) || target.House != p.ID || !interiorContainer(target) || target.Actor != "" || (target.ReservedFor != "" || target.SupplyFor != "") {
				return nil, errors.New("choose a shelf or chest in this house")
			}
			n := 0
			for _, o := range d.Objects {
				if o.ID != t.ID && o.Interior != nil && o.Interior.Container == target.ID {
					n++
				}
			}
			if n >= 12 {
				return nil, errors.New("this container is full")
			}
			if at := placementFor(target); at != nil {
				c.Name, c.X, c.Y = at.Room, at.X, at.Y
			} else {
				c.Name = roomFor(target)
			}
		}
		t.Interior = &InteriorPlacement{X: c.X, Y: c.Y, Room: c.Name, Manual: true, Container: c.Text}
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
		if t.House == p.ID && !t.Locked && !t.Hidden && t.Actor == "" && t.ReservedFor == "" && t.SupplyFor == "" && placementFor(t) == nil && (t.Owner == f.ID || t.Owner == "") {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return false
	}
	sort.Strings(ids)
	t := d.Objects[ids[0]]
	room := roomFor(t)
	if character(*f, "collector", "curious", "neugierig") && t.Kind == "decoration" {
		room = "treasures"
	}
	seed := seedOf(t.ID, 0)
	t.Interior = &InteriorPlacement{X: 180 + int(seed%650), Y: 220 + int(seed/650%620), Room: room}
	d.Objects[t.ID] = t
	delay := int64(90)
	if character(*f, "tidy", "organised", "ordentlich") {
		delay = 35
	}
	l.Cooldown["room organisation"] = now() + delay
	taskActivity(f, l, "organising", "arrange "+t.Name, "I put a possession in its room.")
	logHouse(d, p.ID, f.ID, "organised", t.Name)
	return true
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
