package familiar

// Ambient discoveries keep a small stock of essentials. Projects use their
// existing, separately bounded reservation pool for exact recipe deficits.
var reserveMaterials = []string{"wood", "stone", "metal", "cloth", "component", "board"}

type materialReserve struct {
	Stock, Target int
}

func householdReserve(d *Durable) map[string]materialReserve {
	reserves := map[string]materialReserve{}
	for _, kind := range reserveMaterials {
		reserves[kind] = materialReserve{Target: 2 + min(len(d.Residents), 6)}
	}
	for _, t := range d.Objects {
		r, ok := reserves[t.Kind]
		if !ok || t.Actor != "" || t.ReservedFor != "" || t.SupplyFor != "" || t.Hidden || t.Locked || t.Pinned || t.Gift || t.Favourite || (t.State != "stored" && t.State != "available" && t.State != "") {
			continue
		}
		if t.Owner != "" && d.Residents[t.Owner].ID == "" {
			continue
		}
		r.Stock++
		reserves[t.Kind] = r
	}
	for _, f := range d.Residents {
		for _, t := range inventory(f) {
			if r, ok := reserves[t.Kind]; ok && !t.Locked && !t.Favourite {
				r.Stock++
				reserves[t.Kind] = r
			}
		}
	}
	return reserves
}

func discoveryKind(d *Durable, kind string, seed uint32) string {
	reserves := householdReserve(d)
	if _, ok := reserves[kind]; !ok {
		n := 0
		for _, t := range d.Objects {
			if t.Kind == kind {
				n++
			}
		}
		if n >= max(2, min(len(d.Residents), 4)) {
			return ""
		}
		return kind
	}
	best := ""
	gap := 0
	for i := range reserveMaterials {
		candidate := reserveMaterials[(i+int(seed%uint32(len(reserveMaterials))))%len(reserveMaterials)]
		r := reserves[candidate]
		if r.Target-r.Stock > gap && looseRoom(d, candidate, "") {
			best, gap = candidate, r.Target-r.Stock
		}
	}
	return best
}

// Keep one collectable resource outside while visit collection is enabled, as
// long as the loose pool isn't saturated. Visits use the same loose accounting.
func residentReserve(d *Durable, t Toy) bool {
	if d.Global == nil || len(d.Global.Visits) == 0 || !hospitality(d).Collect || t.Owner != "" || !contains(reserveMaterials, t.Kind) || !availableVisitObject(t) {
		return false
	}
	used, _ := looseUsage(d, "")
	if used >= looseLimit(d) {
		return false
	}
	for _, o := range d.Objects {
		if o.ID != t.ID && o.Owner == "" && contains(reserveMaterials, o.Kind) && availableVisitObject(o) {
			return false
		}
	}
	return true
}
