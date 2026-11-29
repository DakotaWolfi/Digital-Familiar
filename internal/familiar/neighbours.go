package familiar

import "errors"

func canVisit(d *Durable, f Familiar, p Project) error {
	if !isHouse(p) || p.Hidden {
		return errors.New("house is unavailable")
	}
	if !houseAccess(p, f.ID) && houseSettings(p).Visitors != "local" {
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

func startVisit(d *Durable, f *Familiar, l *Life, p Project) error {
	if err := canVisit(d, *f, p); err != nil {
		return err
	}
	if _, busy := d.Work[f.ID]; busy || l.Session != "" || d.HouseOccupants[f.ID] == p.ID {
		return errors.New("the visitor is busy or already inside")
	}
	leaveHouse(d, f.ID)
	at := d.Positions[f.ID]
	d.Work[f.ID] = Work{Kind: "visit", Phase: "visit-approach", Project: p.ID, X: at[0], Y: at[1], ToX: p.X, ToY: p.Y, Expires: now() + 75}
	taskActivity(f, l, "approaching", "visit "+p.Name, "I am walking over to visit.")
	return nil
}
func tickVisit(d *Durable, f *Familiar, l *Life, w Work) {
	p := d.Projects[w.Project]
	if canVisit(d, *f, p) != nil || now() >= w.Expires {
		delete(d.Work, f.ID)
		chooseActivity(f, l, "sitting", "finish the visit", "The house is unavailable.", 7)
		return
	}
	var x, y bool
	w.X, x = approach(w.X, p.X)
	w.Y, y = approach(w.Y, p.Y)
	d.Positions[f.ID] = [2]int{w.X, w.Y}
	w.ToX, w.ToY = p.X, p.Y
	if !x || !y {
		d.Work[f.ID] = w
		return
	}
	delete(d.Work, f.ID)
	if enterHouse(d, *f, p) != nil {
		return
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

func benchFor(d *Durable, f Familiar, wanted string) Project {
	var best Project
	for _, b := range d.Projects {
		if b.Kind == "workbench" && !b.Hidden && houseAccess(b, f.ID) && (wanted == "" || b.ID == wanted) && (best.ID == "" || b.ID < best.ID) {
			best = b
		}
	}
	return best
}
