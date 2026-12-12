package familiar

import "sort"

type CycleStats struct {
	Discoveries, RecycledToys, RecycledFragments, RestoredPixels, RepairedToys, FinishedGames int64
	MaterialsUsed, HouseRepairs, PixelFinds, CaughtThrows, MissedThrows                       int64
}

type CollectionPressure struct {
	Stored, Personal, Loose int
	Overall                 int
}

func percent(used, limit int) int {
	if limit <= 0 {
		return 100
	}
	return min(100, used*100/limit)
}

func collectionPressure(d *Durable) CollectionPressure {
	stored, capacity := map[string]int{}, map[string]int{}
	for _, p := range d.Projects {
		if isHouse(p) {
			capacity[p.ID] = houseSettings(p).Storage
		}
	}
	for _, t := range d.Objects {
		switch {
		case t.State == "stored":
			stored[t.House]++
		case t.State == "installed" && capacity[t.House] > 0:
			capacity[t.House] += furnishedStorage(t)
		}
	}
	var total, rooms, personal, highest int
	for id, n := range capacity {
		total += stored[id]
		rooms += n
		highest = max(highest, percent(stored[id], n))
	}
	for _, f := range d.Residents {
		personal += len(inventory(f))
	}
	v := CollectionPressure{
		Stored:   max(highest, percent(total, max(1, rooms)), percent(stored[""], clutter(d).Stored)),
		Personal: percent(personal, max(1, len(d.Residents)*worldSettings(d).Storage)),
		Loose:    loosePressure(d),
	}
	v.Overall = max(v.Stored, v.Personal, v.Loose)
	return v
}

func householdKind(d *Durable, kind string) int {
	n := 0
	for _, t := range d.Objects {
		if t.Kind == kind {
			n++
		}
	}
	for _, f := range d.Residents {
		for _, t := range inventory(f) {
			if t.Kind == kind {
				n++
			}
		}
	}
	return n
}

func isPlayToy(t Toy) bool {
	return contains([]string{"ball", "puzzle", "robot", "radio"}, t.Kind)
}

func toyUsed(t Toy) Toy {
	if isPlayToy(t) {
		t.LastUsed = now()
		t.Durability = max(5, t.normal("").Durability-2)
	}
	return t
}

func requiredCycleMaterial(d *Durable, kind string) bool {
	for _, p := range d.Projects {
		if !p.Paused && p.Finished == 0 && wantedMaterials(p, recipe(d, p.Kind))[kind] > 0 {
			return true
		}
		if p.Improvement != nil && remainingImprovement(d, p)[kind] > 0 {
			return true
		}
	}
	return false
}

func fragmentAbandonment(t Toy) int64 {
	if touched := lastTouched(t); touched > 0 {
		return touched
	}
	if t.FragmentWear != nil {
		return t.FragmentWear.FirstSeen
	}
	return 0
}

func lifecycleEligible(d *Durable, f Familiar, t Toy) bool {
	return inactivePossession(d, t) && (t.Owner == "" || t.Owner == f.ID) &&
		(t.House == "" || houseAccess(d.Projects[t.House], f.ID)) && !requiredCycleMaterial(d, t.Kind)
}

func planItemLifecycle(d *Durable, f *Familiar, l *Life) bool {
	if !worldSettings(d).Autonomous || l.Energy < 45 || l.Partner != "" || l.Session != "" ||
		l.Cooldown["item care"] > now() || contains([]string{"sleeping", "resting", "eating", "playing"}, f.Schedule.Activity) {
		return false
	}
	l.Cooldown["item care"] = now() + 900
	pressure := collectionPressure(d)
	recycle := !clutter(d).DisableLifecycleRecycling
	soft, _ := desktopThresholds(d)
	deskOverflow := desktopStock(d) > soft
	needs := map[string]bool{}
	for _, t := range d.Objects {
		if t.Kind == "pixel" && t.Owner == f.ID && (t.Favourite || t.Pinned || t.Gift) && lifecycleEligible(d, *f, t) {
			if c, err := fragmentCondition(d, t); err == nil {
				for k, n := range c.Needed {
					if d.FragmentColours[k] < n {
						needs[k] = true
					}
				}
			}
		}
	}
	ids := make([]string, 0, len(d.Objects))
	for id := range d.Objects {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		t := d.Objects[id]
		if t.Kind != "pixel" && !isPlayToy(t) {
			continue
		}
		if !lifecycleEligible(d, *f, t) {
			continue
		}
		valued := t.Favourite || t.Gift || t.Pinned || artworkAttachment(*f, id)
		if t.Kind == "pixel" {
			if valued {
				health, e := fragmentCondition(d, t)
				if e == nil && health.Repairable > 0 {
					if fixed, e := restoreFragment(d, t, f.ID); e == nil {
						d.Objects[id] = fixed
						f.Preferences = d.Residents[f.ID].Preferences
						return cycleActivity(f, l, "repairing", "restore a treasured fragment")
					}
				}
			}
			if recycle && !valued && (deskOverflow && t.House == "" && t.State == "available" || pressure.Overall >= 75 || householdKind(d, "pixel") > max(6, len(d.Residents)*4) || suppliesFragmentRepair(t, needs)) &&
				fragmentAbandonment(t) > 0 && now()-max(fragmentAbandonment(t), t.LastMaintained) >= 2*cycleDay && recyclingEligibility(d, t, f.ID).Reason == "" && recycleLifecycleArtwork(d, t, f.ID) == nil {
				return cycleActivity(f, l, "organising", "recycle a spare fragment")
			}
		}
		if !isPlayToy(t) {
			continue
		}
		if valued && t.normal("").Durability <= 75 && t.Owner == f.ID {
			material := "wood"
			if t.Kind == "ball" {
				material = "cloth"
			}
			for _, oid := range ids {
				spare := d.Objects[oid]
				if spare.Kind != material || !eligibleHomeMaterial(d, spare, f.ID) || spare.SupplyFor != "" || requiredCycleMaterial(d, material) {
					continue
				}
				delete(d.Objects, oid)
				t.Durability = min(100, t.Durability+30)
				t.LastMaintained = now()
				d.Objects[id] = t
				d.Cycle.RepairedToys++
				d.Cycle.MaterialsUsed++
				return cycleActivity(f, l, "repairing", "repair a treasured toy")
			}
		}
		if !recycle || valued || t.Created == 0 || now()-max(lastTouched(t), max(t.LastUsed, t.LastMaintained)) < 2*cycleDay ||
			householdKind(d, t.Kind) <= max(2, min(len(d.Residents), 4)) || pressure.Overall < 50 && t.normal("").Durability > 50 {
			continue
		}
		// In-place salvage must fit the destination's material category.
		kind := salvageKind(t)
		if t.House != "" && !canStoreReplacing(d, t, kind) || t.House == "" && t.State == "stored" ||
			t.State == "available" && !looseRoom(d, kind, id) {
			continue
		}
		d.Objects[id] = salvageToy(t, kind)
		d.Cycle.RecycledToys++
		return cycleActivity(f, l, "organising", "recycle a spare toy")
	}
	if recycle && pressure.Personal >= 75 {
		return recyclePortableSpare(d, f, l)
	}
	return false
}

func canStoreReplacing(d *Durable, t Toy, kind string) bool {
	p := d.Projects[t.House]
	if !isHouse(p) {
		return false
	}
	pools := houseSpace(d, p, t.ID).Categories
	return pools[storageKind(Toy{Kind: kind})].Available > 0 || pools["general"].Available > 0
}

func cycleActivity(f *Familiar, l *Life, activity, goal string) bool {
	l.Cooldown["item care"] = now() + 2*cycleHour
	taskActivity(f, l, activity, goal, "I am taking care of our possessions.")
	return true
}

func suppliesFragmentRepair(t Toy, needs map[string]bool) bool {
	if len(needs) == 0 {
		return false
	}
	rgb, mask, err := fragmentRaster(t)
	if err != nil {
		return false
	}
	for i := range len(rgb) / 3 {
		if !missingPixel(mask, i) && needs[t.Pixels[i*6:i*6+6]] {
			return true
		}
	}
	return false
}

func salvageKind(t Toy) string {
	switch t.Kind {
	case "ball":
		return "cloth"
	case "radio", "robot":
		return "metal"
	default:
		return "wood"
	}
}

func salvageToy(t Toy, kind string) Toy {
	return Toy{ID: t.ID, Kind: kind, Owner: t.Owner, Host: t.Host, House: t.House, State: t.State, Display: t.Display,
		X: t.X, Y: t.Y, Created: now(), Touched: now(), ResourceOrigin: "recycled " + t.Kind, Shared: t.Shared}.normal(t.Host)
}

func recyclePortableSpare(d *Durable, f *Familiar, l *Life) bool {
	items := inventory(*f)
	for i, t := range items {
		if t.Owner != f.ID || !inactivePossession(d, t) || t.Gift || t.Pinned || t.Favourite || l.Toy == t.ID ||
			t.Created == 0 || now()-max(lastTouched(t), max(t.LastUsed, t.LastMaintained)) < 2*cycleDay || artworkAttachment(*f, t.ID) {
			continue
		}
		if isPlayToy(t) && householdKind(d, t.Kind) > max(2, min(len(d.Residents), 4)) {
			items[i] = salvageToy(t, salvageKind(t))
			d.Cycle.RecycledToys++
		} else if t.Kind == "pixel" && recyclingEligibility(d, t, f.ID).Reason == "" && creditArtworkPigment(d, t) == nil {
			items = append(items[:i], items[i+1:]...)
		} else {
			continue
		}
		setInventory(f, items)
		return cycleActivity(f, l, "organising", "recycle a spare possession")
	}
	return false
}
