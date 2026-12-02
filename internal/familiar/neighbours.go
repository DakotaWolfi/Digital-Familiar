package familiar

import "errors"

func canVisit(d *Durable, f Familiar, p Project) error {
	if !isHouse(p) || p.Hidden {
		return errors.New("house is unavailable")
	}
	policy := houseSettings(p).Visitors
	if !houseAccess(p, f.ID) && policy != "local" && !(policy == "friends" && houseFriend(d, f, p)) {
		return errors.New("visitor permission is required")
	}
	count := 0
	for fid, house := range d.HouseOccupants {
		if fid != f.ID && house == p.ID {
			count++
		}
	}
	if count >= houseSettings(p).Capacity {
		return errors.New("house is full")
	}
	return nil
}

func startVisit(d *Durable, f *Familiar, l *Life, p Project, item string) error {
	if err := canVisit(d, *f, p); err != nil {
		return err
	}
	if _, busy := d.Work[f.ID]; busy || l.Session != "" || d.HouseOccupants[f.ID] == p.ID {
		return errors.New("the visitor is busy or already inside")
	}
	leaveHouse(d, f.ID)
	at := d.Positions[f.ID]
	w := Work{Kind: "visit", Phase: "visit-approach", Project: p.ID, X: at[0], Y: at[1], ToX: p.X, ToY: p.Y}
	if item != "" {
		t := d.Objects[item].normal("")
		if err := beginWork(d, f, l, t, p.ID, "visit"); err != nil {
			return err
		}
		w = d.Work[f.ID]
		w.Phase = "visit-pickup"
	} else {
		taskActivity(f, l, "approaching", "visit "+p.Name, "I am walking over to visit.")
	}
	w.Expires = now() + 100
	d.Work[f.ID] = w
	return nil
}
func tickVisit(d *Durable, f *Familiar, l *Life, w Work) {
	p := d.Projects[w.Project]
	t := d.Objects[w.Object]
	if w.Phase == "visit-inside" {
		if now() < w.Expires && canVisit(d, *f, p) == nil && d.HouseOccupants[f.ID] == p.ID && t.Actor == f.ID {
			f.Schedule.Next = now() + 3
			return
		}
		if d.HouseOccupants[f.ID] == p.ID {
			leaveHouse(d, f.ID)
		}
		// A visitor leaves with the item it brought. Return the original
		// object to its storage or put it down at the exterior position.
		at := d.Positions[f.ID]
		w.X, w.Y = at[0], at[1]
		d.Work[f.ID] = w
		interruptWork(d, f.ID)
		chooseActivity(f, l, "sitting", "finish the visit", "I took my possession with me.", 8)
		return
	}
	if canVisit(d, *f, p) != nil || now() >= w.Expires || w.Object != "" && t.Actor != f.ID {
		interruptWork(d, f.ID)
		chooseActivity(f, l, "sitting", "finish the visit", "The house is unavailable.", 7)
		return
	}
	w.ToX, w.ToY = p.X, p.Y
	if w.Phase == "visit-pickup" {
		w.ToX, w.ToY = t.X, t.Y
	}
	var x, y bool
	w.X, x = approach(w.X, w.ToX)
	w.Y, y = approach(w.Y, w.ToY)
	d.Positions[f.ID] = [2]int{w.X, w.Y}
	if t.State == "carried" {
		t.X, t.Y = w.X, w.Y
		d.Objects[t.ID] = t
	}
	if !x || !y {
		d.Work[f.ID] = w
		return
	}
	if w.Phase == "visit-pickup" {
		w.Phase = "visit-approach"
		w.ToX, w.ToY = p.X, p.Y
		d.Work[f.ID] = w
		t.State = "carried"
		d.Objects[t.ID] = t
		taskActivity(f, l, "carrying", "bring "+t.Name+" to "+p.Name, "I picked up something to bring along.")
		return
	}
	if enterHouse(d, *f, p) != nil {
		interruptWork(d, f.ID)
		return
	}
	if w.Object != "" {
		w.Phase, w.Expires = "visit-inside", now()+24
		d.Work[f.ID] = w
	} else {
		delete(d.Work, f.ID)
	}
	chooseActivity(f, l, "greeting", "visit "+p.Name, "I came to see a neighbour.", 18)
	sayEvent(f, l, "Hello! May I sit with you?", "Hallo! Darf ich mich zu dir setzen?", true)
	f.remember("visit", "Visited "+p.Name+".", p.ID, "private")
	if p.Owner != f.ID && d.HouseOccupants[p.Owner] == p.ID {
		if host, ok := d.Residents[p.Owner]; ok {
			host.Relationships[f.ID] = min(100, host.Relationships[f.ID]+1)
			host.remember("visit", f.Name+" came to visit.", f.ID, "private")
			if stateFits(d.Config, host) {
				d.Residents[host.ID] = host
			}
			f.Relationships[host.ID] = min(100, f.Relationships[host.ID]+1)
		}
	}
}

func storeVisitItem(d *Durable, c Command, p Project) error {
	w := d.Work[c.ID]
	t := d.Objects[w.Object]
	if d.HouseOccupants[c.ID] != p.ID || !houseAccess(p, c.ID) || w.Kind != "visit" || w.Phase != "visit-inside" || t.Actor != c.ID || t.State != "carried" {
		return errors.New("only the visitor can store its carried item in an accessible house")
	}
	if !canStore(d, p.ID, storageOwner(p, t, c.ID)) || t.Kind == "pixel" && !housePixelRoom(d, p.ID) {
		return errors.New("house storage is full")
	}
	if t.Owner == "" {
		t.Owner = c.ID
	}
	t.House, t.State, t.Actor, t.Touched = p.ID, "stored", "", now()
	t.X, t.Y, t.Display = p.X, p.Y, p.Display
	d.Objects[t.ID] = t
	delete(d.Work, c.ID)
	logHouse(d, p.ID, c.ID, "stored", t.Name)
	return nil
}

func residentHouse(d *Durable, visitor, recipient string) Project {
	f, ok := d.Residents[visitor]
	if !ok {
		return Project{}
	}
	p := d.Projects[d.HouseOccupants[recipient]]
	if canVisit(d, f, p) == nil {
		return p
	}
	return Project{}
}

func hasWorkshop(d *Durable, p Project) bool {
	return isHouse(p) && (p.Kind == "workbench" || p.Kind == "community workshop" || condition(p).Level >= 3 || installedBenefit(d, p.ID, "bench") > 0)
}

func benchFor(d *Durable, f Familiar, wanted string) Project {
	var best Project
	for _, b := range d.Projects {
		if hasWorkshop(d, b) && !b.Hidden && houseAccess(b, f.ID) && (wanted == "" || b.ID == wanted) && (best.ID == "" || b.ID < best.ID) {
			best = b
		}
	}
	return best
}
