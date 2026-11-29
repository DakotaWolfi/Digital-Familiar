package familiar

import (
	"errors"
	"strings"
	"time"
)

func (h *Host) holdResident(fid string, hold bool) error {
	if !hold {
		h.desktopHolds.Delete(fid)
		return nil
	}
	if _, ok := h.resident(fid); !ok {
		return errAbsent
	}
	h.desktopHolds.Store(fid, time.Now().Add(7*time.Second))
	return nil
}

func (h *Host) residentHeld(fid string) bool {
	v, ok := h.desktopHolds.Load(fid)
	if !ok {
		return false
	}
	if time.Now().Before(v.(time.Time)) {
		return true
	}
	h.desktopHolds.CompareAndDelete(fid, v)
	return false
}

func placeResident(d *Durable, f *Familiar, c Command) error {
	if !posValid(c.X, c.Y) || d.HouseOccupants[f.ID] != "" || len(c.Name) > 64 {
		return errors.New("invalid familiar placement")
	}
	d.Positions[f.ID] = [2]int{c.X, c.Y}
	d.HouseExits[f.ID] = ExteriorExit{ID: id(), Display: c.Name, X: c.X, Y: c.Y}
	if w, ok := d.Work[f.ID]; ok {
		w.X, w.Y = c.X, c.Y
		switch w.Phase {
		case "inspection":
			w.Phase = "approach"
		case "build":
			w.Phase = "site"
		}
		if t, ok := d.Objects[w.Object]; ok && t.Actor == f.ID && t.State == "carried" {
			t.X, t.Y = c.X, c.Y
			d.Objects[t.ID] = t
		}
		d.Work[f.ID] = w
	}
	f.Schedule.Next = max(f.Schedule.Next, now()+2)
	return nil
}

func moveDisplay(c Command, previous string) (string, error) {
	if c.Value != "desktop-move" || c.Text == "pen" {
		return previous, nil
	}
	if len(c.Name) > 64 || strings.IndexFunc(c.Name, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
		return previous, errors.New("invalid display identifier")
	}
	return c.Name, nil
}

func noteRelocation(d *Durable, owner, item, title string) {
	recipient, ok := d.Residents[owner]
	if !ok {
		return
	}
	for i := len(recipient.Memories) - 1; i >= 0; i-- {
		m := recipient.Memories[i]
		if now()-m.At >= 60 {
			break
		}
		if m.Other == item && m.Kind == "relocated" {
			return
		}
	}
	recipient.remember("relocated", title+" was moved to a new spot.", item, "private")
	if stateFits(d.Config, recipient) {
		d.Residents[owner] = recipient
	}
}

func retargetProject(d *Durable, p Project) {
	for fid, w := range d.Work {
		if w.Project != p.ID || w.Phase == "approach" || w.Phase == "inspection" {
			continue
		}
		w.ToX, w.ToY = p.X, p.Y
		if w.Phase == "build" {
			w.Phase = "site"
		}
		d.Work[fid] = w
	}
	for id, q := range d.Projects {
		if q.Workshop == p.ID && q.Finished == 0 {
			q.X, q.Y, q.Display = p.X, p.Y, p.Display
			d.Projects[id] = q
			retargetProject(d, q)
		}
	}
}
func (t Toy) DesktopMovable() bool { return !t.Locked && (t.Actor == "" || t.State == "reserved") }
