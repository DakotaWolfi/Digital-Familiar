package familiar

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

type HomeInterior struct {
	Storage, Capacity int
	Visitors          string
	History           []HouseEvent `json:",omitempty"`
}
type HouseEvent struct {
	Actor, Name, Action, Object string
	At                          int64
}
type HouseView struct {
	Structure Project
	Interior  HomeInterior
	Items     []Toy
	Occupants []Resident
	Projects  []Project
}

func isHouse(p Project) bool {
	return p.Finished != 0 && contains([]string{"den", "shelter", "nest", "workbench", "corner"}, p.Kind)
}
func houseSettings(p Project) HomeInterior {
	if p.House != nil {
		return *p.House
	}
	n := 2
	if p.Kind == "shelter" {
		n = 4
	}
	return HomeInterior{Storage: 40, Capacity: n, Visitors: "owner"}
}
func houseAccess(p Project, fid string) bool {
	return isHouse(p) && (p.Owner == fid || p.Shared && contains(p.Helpers, fid) || p.Kind == "shelter" && contains(p.Helpers, fid))
}
func houseHasContents(d *Durable, pid string) bool {
	for _, q := range d.Projects {
		if q.Workshop == pid && q.Finished == 0 {
			return true
		}
	}
	for _, t := range d.Objects {
		if t.House == pid {
			return true
		}
	}
	for _, id := range d.HouseOccupants {
		if id == pid {
			return true
		}
	}
	for _, w := range d.Work {
		if w.ReturnHouse == pid || w.Kind == "tidy" && w.Project == pid {
			return true
		}
	}
	return false
}
func nearbyHouse(d *Durable, t Toy) (Project, bool) {
	var best Project
	score := 3000
	for _, p := range d.Projects {
		if !isHouse(p) || p.Hidden || t.Owner != "" && !houseAccess(p, t.Owner) {
			continue
		}
		k := absInt(t.X-p.X) + absInt(t.Y-p.Y)
		if k < score || k == score && p.ID < best.ID {
			best, score = p, k
		}
	}
	return best, best.ID != ""
}
func logHouse(d *Durable, pid, actor, action, object string) {
	p, ok := d.Projects[pid]
	if !ok {
		return
	}
	inside := houseSettings(p)
	inside.History = append(inside.History, HouseEvent{Actor: actor, Name: d.Residents[actor].Name, Action: action, Object: bounded(object, 75), At: now()})
	inside.History = inside.History[max(0, len(inside.History)-48):]
	p.House = &inside
	d.Projects[pid] = p
}
func (h *Host) houseView(pid string) (HouseView, error) {
	var v HouseView
	var e error
	h.DB.view(func(d *Durable) {
		p := d.Projects[pid]
		if !isHouse(p) {
			e = errors.New("house is unavailable")
			return
		}
		p.OwnerLabel = ownershipLabel(d, p.Owner, p.Helpers, p.Shared || p.Kind == "shelter")
		v.Structure, v.Interior = copyState(p), copyState(houseSettings(p))
		for _, t := range d.Objects {
			if t.House == pid || t.Actor != "" && t.State != "carried" && d.Work[t.Actor].ReturnHouse == pid {
				t.OwnerLabel = ownershipLabel(d, t.Owner, nil, t.Shared)
				v.Items = append(v.Items, t.normal(h.ID))
			}
		}
		for fid, id := range d.HouseOccupants {
			if f, ok := d.Residents[fid]; ok && id == pid {
				v.Occupants = append(v.Occupants, Resident{ID: fid, Name: f.Name, Species: f.mind().Species, Activity: f.Schedule.Activity, Appearance: f.Appearance, Scene: Scene{Carry: worldScene(d, f, h.ID).Carry}, Palette: PaletteOf(f), Collar: CollarOf(f)})
			}
		}
		for _, q := range d.Projects {
			if q.Finished == 0 && (q.Workshop == p.ID || p.Kind != "workbench" && q.Workshop == "" && q.Owner == p.Owner) {
				v.Projects = append(v.Projects, copyState(q))
			}
		}
	})
	sort.Slice(v.Items, func(i, j int) bool { return v.Items[i].ID < v.Items[j].ID })
	sort.Slice(v.Occupants, func(i, j int) bool { return v.Occupants[i].ID < v.Occupants[j].ID })
	return v, e
}
func enterHouse(d *Durable, f Familiar, p Project) error {
	if err := canVisit(d, f, p); err != nil {
		return err
	}
	if d.HouseOccupants[f.ID] == p.ID {
		return nil
	}
	if d.HouseOccupants == nil {
		d.HouseOccupants = map[string]string{}
	}
	if prior := d.HouseOccupants[f.ID]; prior != "" {
		logHouse(d, prior, f.ID, "left", "")
	}
	delete(d.HouseExits, f.ID)
	d.HouseOccupants[f.ID] = p.ID
	d.Positions[f.ID] = [2]int{p.X, p.Y}
	logHouse(d, p.ID, f.ID, "entered", "")
	return nil
}
func houseCommand(d *Durable, c Command, host string) (any, error) {
	p := d.Projects[c.Other]
	if !isHouse(p) {
		return nil, errors.New("select a completed house")
	}
	t := d.Objects[c.Target].normal(host)
	switch c.Value {
	case "house-config":
		var cfg HomeInterior
		if json.Unmarshal([]byte(c.Text), &cfg) != nil || cfg.Storage < 0 || cfg.Storage > 96 || cfg.Capacity < 1 || cfg.Capacity > 12 || !contains([]string{"owner", "local"}, cfg.Visitors) {
			return nil, errors.New("invalid house settings")
		}
		cfg.History = houseSettings(p).History
		p.House = &cfg
		if c.Name != "" {
			if len(c.Name) > 96 {
				return nil, errors.New("house name is too long")
			}
			p.Name = strings.TrimSpace(c.Name)
		}
		d.Projects[p.ID] = p
		return nil, nil
	case "house-visit-store":
		return nil, storeVisitItem(d, c, p)
	case "house-workshop-access":
		if p.Kind != "workbench" || p.Owner == "" || c.Target == p.Owner || d.Residents[c.Target].ID == "" {
			return nil, errors.New("choose another local familiar for this workshop")
		}
		if c.Reserve {
			p.Shared = true
			if !contains(p.Helpers, c.Target) {
				p.Helpers = append(p.Helpers, c.Target)
			}
		} else {
			for i, fid := range p.Helpers {
				if fid == c.Target {
					p.Helpers = append(p.Helpers[:i], p.Helpers[i+1:]...)
					break
				}
			}
		}
		d.Projects[p.ID] = p
		return nil, nil
	case "house-clear-history":
		h := houseSettings(p)
		h.History = nil
		p.House = &h
		d.Projects[p.ID] = p
	case "house-store":
		if t.ID == "" || t.Actor != "" || t.Locked || t.State == "buried" || t.State == "installed" || t.House != "" || !storedRoom(d, p.ID) || t.Kind == "pixel" && !housePixelRoom(d, p.ID) {
			return nil, errors.New("object unavailable or house storage is full")
		}
		if t.Owner != "" && !houseAccess(p, t.Owner) {
			return nil, errors.New("object belongs to another household")
		}
		if t.Owner == "" {
			t.Owner = p.Owner
		}
		t.State, t.House, t.X, t.Y, t.Touched = "stored", p.ID, p.X, p.Y, now()
		d.Objects[t.ID] = t
		logHouse(d, p.ID, c.ID, "stored", t.Name)
	case "house-take":
		if t.ID == "" || t.House != p.ID || t.Locked || t.Actor != "" || !looseRoom(d, t.Kind, t.ID) {
			return nil, errors.New("item is not available or loose object limit reached")
		}
		t.State, t.House, t.X, t.Y, t.Display, t.Touched = "available", "", p.X, p.Y, p.Display, now()
		d.Objects[t.ID] = t
		logHouse(d, p.ID, c.ID, "retrieved", t.Name)
	case "house-install", "house-move-item":
		if t.ID == "" || t.House != p.ID || t.Locked || t.Actor != "" || !posValid(c.X, c.Y) {
			return nil, errors.New("choose an available item and valid interior coordinates")
		}
		t.State, t.X, t.Y, t.Touched = "installed", c.X, c.Y, now()
		d.Objects[t.ID] = t
		logHouse(d, p.ID, c.ID, "arranged", t.Name)
	case "house-enter", "house-visit", "house-outside":
		f, ok := d.Residents[c.ID]
		if !ok {
			return nil, errAbsent
		}
		if c.Value == "house-outside" {
			if d.HouseOccupants[f.ID] != p.ID {
				return nil, errors.New("familiar is not inside this house")
			}
			leaveHouse(d, f.ID)
			if w := d.Work[f.ID]; w.Kind == "visit" && w.Phase == "visit-inside" {
				at := d.Positions[f.ID]
				w.X, w.Y = at[0], at[1]
				d.Work[f.ID] = w
				interruptWork(d, f.ID)
			}
		} else {
			if c.Value == "house-enter" && !houseAccess(p, f.ID) {
				return nil, errors.New("visitor permission is required")
			}
			if e := enterHouse(d, f, p); e != nil {
				return nil, e
			}
		}
	case "house-remove":
		for _, q := range d.Projects {
			if q.Workshop == p.ID && q.Finished == 0 {
				return nil, errors.New("finish or cancel the workshop project before removing the workbench")
			}
		}
		if p.Locked || !c.Reserve || c.Text != "remove house" {
			return nil, errors.New("unlock and confirm removal of the house")
		}
		items := []Toy{}
		for _, o := range d.Objects {
			if o.House == p.ID {
				items = append(items, o)
			}
		}
		target := d.Projects[c.Target]
		var owner Familiar
		for _, o := range items {
			switch c.Name {
			case "transfer":
				if target.ID == p.ID || !houseAccess(target, p.Owner) || !houseAccess(target, o.Owner) && o.Owner != "" {
					return nil, errors.New("choose a compatible destination house")
				}
				used := 0
				for _, v := range d.Objects {
					if v.House == target.ID {
						used++
					}
				}
				if used >= houseSettings(target).Storage {
					return nil, errors.New("destination house storage is full")
				}
				o.State, o.House, o.X, o.Y = "stored", target.ID, target.X, target.Y
				d.Objects[o.ID] = o
			case "personal":
				owner = d.Residents[o.Owner]
				if owner.ID == "" {
					return nil, errors.New("item owner is away")
				}
				if e := storePossession(d, &owner, o); e != nil {
					return nil, e
				}
				d.Residents[owner.ID] = owner
			case "delete":
				if o.Locked {
					return nil, errors.New("unlock stored items first")
				}
				delete(d.Objects, o.ID)
			default:
				return nil, errors.New("choose what happens to the house contents")
			}
		}
		for fid, id := range d.HouseOccupants {
			if id == p.ID {
				leaveHouse(d, fid)
			}
		}
		for fid, w := range d.Work {
			if w.ReturnHouse == p.ID || w.Project == p.ID {
				interruptWork(d, fid)
				if t, ok := d.Objects[w.Object]; ok && t.House == p.ID {
					return nil, errors.New("finish moving the active possession before removing its house")
				}
			}
		}
		noticeRestMoved(d, p, true)
		delete(d.Projects, p.ID)
	}
	return nil, nil
}
func leaveHouse(d *Durable, fid string) {
	if pid := d.HouseOccupants[fid]; pid != "" {
		logHouse(d, pid, fid, "left", "")
		delete(d.HouseOccupants, fid)
		if p, ok := d.Projects[pid]; ok {
			worldInit(d)
			e := houseExit(d, p, fid)
			d.Positions[fid] = [2]int{e.X, e.Y}
			if d.HouseExits == nil {
				d.HouseExits = map[string]ExteriorExit{}
			}
			d.HouseExits[fid] = e
		}
	}
}
func cancelObjectTask(d *Durable, t Toy) {
	if w, ok := d.Work[t.Actor]; ok && w.Object == t.ID {
		if g, ok := d.Fetch[w.Project]; ok {
			stopFetch(d, g, false)
		} else {
			interruptWork(d, t.Actor)
		}
	}
}
func startTidy(d *Durable, f *Familiar, l *Life, host string) bool {
	if !worldSettings(d).Autonomous || l.Partner != "" || l.Session != "" || l.Energy < 32 || l.Cooldown["tidying"] > now() {
		return false
	}
	if contains([]string{"sleeping", "resting", "eating"}, f.Schedule.Activity) || now()-l.Since < 6 && f.Schedule.Activity != "happy" {
		return false
	}
	var best Toy
	var home Project
	for _, t := range d.Objects {
		if t.State != "available" || t.Actor != "" || t.Hidden || t.Locked || t.Owner != "" && t.Owner != f.ID {
			continue
		}
		p, ok := nearbyHouse(d, Toy{X: t.X, Y: t.Y, Owner: f.ID})
		if !ok || !storedRoom(d, p.ID) || t.Kind == "pixel" && !housePixelRoom(d, p.ID) {
			continue
		}
		if best.ID == "" || t.Discovered > best.Discovered || t.Discovered == best.Discovered && t.ID < best.ID {
			best, home = t.normal(host), p
		}
	}
	if best.ID == "" {
		return false
	}
	leaveHouse(d, f.ID)
	if beginWork(d, f, l, best, home.ID, "tidy") != nil {
		return false
	}
	delay := int64(85)
	if character(*f, "tidy", "organised", "ordentlich") {
		delay = 30
	}
	l.Cooldown["tidying"] = now() + delay
	return true
}
