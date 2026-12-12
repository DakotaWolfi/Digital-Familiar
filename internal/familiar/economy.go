package familiar

// Ambient discoveries keep a small stock of essentials. Projects use their
// existing, separately bounded reservation pool for exact recipe deficits.
var reserveMaterials = []string{"wood", "stone", "metal", "cloth", "component", "board", "crystal"}

type materialReserve struct {
	Stock, Target int
}

func householdReserve(d *Durable) map[string]materialReserve {
	reserves := map[string]materialReserve{}
	for _, kind := range reserveMaterials {
		target := 2 + min(len(d.Residents), 6)
		if kind == "component" || kind == "board" || kind == "crystal" {
			target = 1 + min(len(d.Residents)/2, 3)
		}
		reserves[kind] = materialReserve{Target: target}
	}
	for _, t := range d.Objects {
		r, ok := reserves[t.Kind]
		if !ok || t.Actor != "" || t.ReservedFor != "" || t.SupplyFor != "" || t.Hidden || t.Locked || t.Pinned || t.Gift || t.Favourite || (t.State != "stored" && t.State != "available" && t.State != "") {
			continue
		}
		if t.Owner != "" && (d.Residents[t.Owner].ID == "" || t.House != "" && !houseAccess(d.Projects[t.House], t.Owner)) {
			continue
		}
		if t.Owner == "" && t.House != "" && !communal(d.Projects[t.House]) && d.Residents[d.Projects[t.House].Owner].ID == "" {
			continue
		}
		r.Stock++
		reserves[t.Kind] = r
	}
	for _, f := range d.Residents {
		for _, t := range inventory(f) {
			if r, ok := reserves[t.Kind]; ok && !t.Locked && !t.Favourite && !t.Pinned && !t.Gift && looseRoom(d, t.Kind, "") {
				r.Stock++
				reserves[t.Kind] = r
			}
		}
	}
	return reserves
}

func loosePressure(d *Durable) int {
	used, _ := looseUsage(d, "")
	return percent(used, max(1, looseLimit(d)))
}

// Automatic digs still roll from their existing loot table. Only material the
// household can use becomes a find. Explicit digs and stash recovery are separate.
func usefulDigFind(d *Durable, kind string) bool {
	if !ambientDesktopRoom(d, kind) {
		return false
	}
	if requiredCycleMaterial(d, kind) {
		return true
	}
	pressure := loosePressure(d)
	if food(kind) {
		servings := 0
		for _, t := range d.Objects {
			if food(t.Kind) && t.State == "available" && !t.Hidden && !t.Locked && !t.Pinned && !t.Gift && !t.Favourite {
				servings++
			}
		}
		return servings < max(1, min(3, (len(d.Residents)+2)/3)) && pressure < 90
	}
	if r, ok := householdReserve(d)[kind]; ok {
		return r.Stock < r.Target && (pressure < 75 || r.Stock == 0)
	}
	return pressure < 75 && householdKind(d, kind) < max(1, min(2, len(d.Residents)))
}

func discoveryKind(d *Durable, kind string, seed uint32) string {
	reserves := householdReserve(d)
	if _, ok := reserves[kind]; !ok {
		n := householdKind(d, kind)
		pressure := collectionPressure(d)
		if (pressure.Overall >= 90 || pressure.Overall >= 50 && n > 0) && !requiredCycleMaterial(d, kind) {
			return ""
		}
		// Leave room for essentials when nonessential loose finds approach the limit.
		loose, _ := looseUsage(d, "")
		if !ambientDesktopRoom(d, kind) || n >= max(2, min(len(d.Residents), 4)) || loose >= max(0, looseLimit(d)-3) {
			return ""
		}
		return kind
	}
	best := ""
	gap := 0
	pressure := loosePressure(d)
	for i := range reserveMaterials {
		candidate := reserveMaterials[(i+int(seed%uint32(len(reserveMaterials))))%len(reserveMaterials)]
		r := reserves[candidate]
		if ambientDesktopRoom(d, candidate) && (pressure < 75 || r.Stock == 0 || requiredCycleMaterial(d, candidate)) && r.Target-r.Stock > gap && looseRoom(d, candidate, "") {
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
