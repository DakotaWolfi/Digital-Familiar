package familiar

import "errors"

type DesktopSupply struct {
	Loose, Soft, Hard int
	ByKind, ByOrigin  map[string]int
	Items             map[string]DesktopSupplyItem
}

type DesktopSupplyItem struct {
	AgeSeconds int64
	Integrity  int
	Demand     bool
	Action     string
}

func desktopThresholds(d *Durable) (soft, hard int) {
	residents := len(d.Residents)
	hard = min(looseLimit(d), 5+2*residents)
	return min(hard, 3+residents), hard
}

func desktopStock(d *Durable) int {
	total := 0
	for _, t := range d.Objects {
		if chargesLoose(d, t) && !t.Structure && t.Actor == "" && t.SupplyFor == "" && !fragmentDisplayed(d, t.ID) {
			total++
		}
	}
	return total
}

func ambientDesktopRoom(d *Durable, kind string) bool {
	soft, hard := desktopThresholds(d)
	limit := soft
	if requiredCycleMaterial(d, kind) {
		limit = hard
	}
	return desktopStock(d) < limit
}

func desktopSupply(d *Durable, actor string) DesktopSupply {
	soft, hard := desktopThresholds(d)
	v := DesktopSupply{Loose: desktopStock(d), Soft: soft, Hard: hard, ByKind: map[string]int{}, ByOrigin: map[string]int{}, Items: map[string]DesktopSupplyItem{}}
	for id, t := range d.Objects {
		if !chargesLoose(d, t) || t.Structure {
			continue
		}
		origin := t.ResourceOrigin
		if origin == "" {
			origin = t.PixelSource
		}
		if origin == "" {
			origin = "legacy or owner placed"
		}
		v.ByKind[t.Kind]++
		v.ByOrigin[origin]++
		item := DesktopSupplyItem{Demand: requiredCycleMaterial(d, t.Kind), Integrity: t.normal("").Durability}
		if lastTouched(t) > 0 {
			item.AgeSeconds = max(0, now()-lastTouched(t))
		}
		if c, err := fragmentCondition(d, t); err == nil {
			item.Integrity = c.Integrity
		}
		switch {
		case !inactivePossession(d, t) || t.Gift || t.Pinned || t.Favourite:
			item.Action = "Protected or in use"
		case t.Owner != "" && t.Owner != actor:
			item.Action = "Reserved to its owner"
		case item.Demand:
			item.Action = "Useful to an active project"
		default:
			_, canStore := storageDestination(d, t, actor)
			if canStore {
				item.Action = "Storage available"
			} else if t.Kind == "pixel" && !clutter(d).DisableLifecycleRecycling {
				item.Action = "Eligible when abandoned and under collection pressure"
			} else if canReserveDesktopMaterial(d, t) {
				item.Action = "Household reserve available"
			} else {
				item.Action = "No authorized storage or reserve capacity"
			}
		}
		v.Items[id] = item
	}
	return v
}

func canReserveDesktopMaterial(d *Durable, t Toy) bool {
	if t.Kind != "component" && t.Kind != "crystal" || t.House != "" || !canStore(d, "", t) {
		return false
	}
	count := 0
	for _, stored := range d.Objects {
		if stored.House == "" && stored.State == "stored" && stored.Kind == t.Kind {
			count++
		}
	}
	return count < 2+2*len(d.Residents)
}

func planDesktopRecovery(d *Durable, f *Familiar, l *Life, host string) bool {
	soft, _ := desktopThresholds(d)
	if !worldSettings(d).Autonomous || worldSettings(d).Carry == 0 || desktopStock(d) <= soft ||
		l.Energy < 34 || l.Partner != "" || l.Session != "" || l.Cooldown["desktop reserve"] > now() ||
		contains([]string{"sleeping", "resting", "eating", "playing"}, f.Schedule.Activity) {
		return false
	}
	var choice Toy
	for _, t := range d.Objects {
		if t.State != "available" || !lifecycleEligible(d, *f, t) || t.Pinned || t.Gift || t.Favourite ||
			artworkAttachment(*f, t.ID) || lastTouched(t) == 0 || now()-lastTouched(t) < cycleDay ||
			!canReserveDesktopMaterial(d, t) {
			continue
		}
		if choice.ID == "" || lastTouched(t) < lastTouched(choice) || lastTouched(t) == lastTouched(choice) && t.ID < choice.ID {
			choice = t
		}
	}
	if choice.ID == "" || beginWork(d, f, l, choice.normal(host), "", "reserve desktop material") != nil {
		return false
	}
	l.Cooldown["desktop reserve"] = now() + 60
	return true
}

func reserveDesktopMaterial(d *Durable, f *Familiar, t Toy) error {
	if !canReserveDesktopMaterial(d, t) || t.Actor != f.ID || t.Pinned || t.Favourite || t.Gift ||
		t.Locked || t.Hidden || t.Owner != "" && t.Owner != f.ID || t.ReservedFor != "" || t.SupplyFor != "" {
		return errors.New("the household reserve cannot accept this material")
	}
	t.State, t.Actor, t.Touched = "stored", "", now()
	d.Objects[t.ID] = t
	delete(d.Work, f.ID)
	return nil
}
