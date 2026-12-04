package familiar

import "sort"

// Limits describe independent pools. Inventory and visitor cargo have their
// own limits, while delivered material is bounded by the active recipe.
type ObjectAccounting struct {
	Total, Loose, LooseLimit, Visible, Hidden, Stored, StoredSlots, StoredLimit, Furniture, DepotStored, DepotLimit int
	Carried, Reserved, Staged, Buried, BuriedLimit, Structures, StructureLimit                                      int
	Owned, Unowned, PersonalInventory, VisitorCargo, Escrow, Orphaned, ProjectSupplySlots                           int
	Reserves                                                                                                        map[string]materialReserve
	ByLocation, ByKind, ByOwner, LooseByCategory, CategoryLimits                                                    map[string]int
	StorageCategories, BuildingStorageCategories, DepotStorageCategories                                            map[string]StoragePool
	BuildingStorageReserved                                                                                         int
	OrphanIDs                                                                                                       []string
}

func objectAccounting(d *Durable) ObjectAccounting {
	cfg := clutter(d)
	v := ObjectAccounting{
		Total: len(d.Objects), LooseLimit: looseLimit(d), DepotLimit: cfg.Stored, BuriedLimit: min(cfg.Buried, habitatSettings(d).BuriedLimit),
		Structures: len(d.Projects), StructureLimit: worldSettings(d).Limit,
		ByLocation: map[string]int{}, ByKind: map[string]int{}, ByOwner: map[string]int{}, CategoryLimits: map[string]int{},
	}
	v.Reserves = householdReserve(d)
	depot := houseItems(d, "", "")
	v.DepotStored = storageSlots(depot)
	v.DepotStorageCategories = storagePools("", v.DepotLimit, v.DepotLimit, depot)
	v.StorageCategories = make(map[string]StoragePool, len(v.DepotStorageCategories))
	v.BuildingStorageCategories = make(map[string]StoragePool, len(v.DepotStorageCategories))
	addStoragePools(v.StorageCategories, v.DepotStorageCategories)
	v.BuildingStorageCategories = map[string]StoragePool{}
	v.StoredSlots, v.StoredLimit = v.DepotStored, v.DepotLimit
	for _, p := range d.Projects {
		if isHouse(p) {
			space := houseSpace(d, p, "")
			v.StoredSlots += space.Stored
			v.StoredLimit += space.Storage
			v.BuildingStorageReserved += space.Reserved
			v.BuildingStorageReserved += space.Reserved
			v.Furniture += space.Furniture
			addStoragePools(v.BuildingStorageCategories, space.Categories)
		}
	}
	addStoragePools(v.StorageCategories, v.BuildingStorageCategories)
	v.Loose, v.LooseByCategory = looseUsage(d, "")
	for _, group := range []string{"materials", "electronics", "food", "toys", "decorations", "pixels"} {
		v.CategoryLimits[group] = cfg.cap(group)
	}
	for _, t := range d.Objects {
		w := d.Work[t.Actor]
		v.ByKind[t.Kind]++
		if t.Owner != "" {
			v.Owned++
			v.ByOwner[t.Owner]++
		} else {
			v.Unowned++
		}
		if t.SupplyCache {
			v.ProjectSupplySlots++
		}
		if t.Hidden {
			v.Hidden++
		}
		if t.ReservedFor != "" || t.SupplyFor != "" || t.Actor != "" {
			v.Reserved++
		}
		if t.State == "stored" || t.State == "installed" || t.Actor != "" && w.Object == t.ID && w.ReturnState == "stored" {
			v.Stored++
		}
		location := "loose"
		switch {
		case t.State == "buried":
			location = "buried"
			v.Buried++
		case t.State == "carried":
			location = "carried"
			v.Carried++
		case t.ReservedFor != "" && d.Projects[t.ReservedFor].ID != "" && !contains(d.MosaicDrafts[t.ReservedFor].Tiles, t.ID):
			location = "staged"
			v.Staged++
		case t.State == "stored" || t.State == "installed":
			location = t.State
		case t.Actor != "" || t.SupplyFor != "":
			location = "reserved"
		}
		v.ByLocation[location]++
		insideStorage := w.ReturnHouse != "" && d.HouseOccupants[t.Actor] == w.ReturnHouse
		if !cfg.HideObjects && !t.Hidden && t.House == "" && !insideStorage && (location == "loose" || location == "reserved") {
			v.Visible++
		}
		if t.House != "" && d.Projects[t.House].ID == "" || t.Actor != "" && w.Object != t.ID && d.Fetch[d.Residents[t.Actor].life().Session].Ball != t.ID ||
			t.ReservedFor != "" && d.Projects[t.ReservedFor].ID == "" || t.SupplyFor != "" && d.Projects[t.SupplyFor].ID == "" {
			v.OrphanIDs = append(v.OrphanIDs, t.ID)
		}
	}
	sort.Strings(v.OrphanIDs)
	v.Orphaned = len(v.OrphanIDs)
	for _, f := range d.Residents {
		v.PersonalInventory += len(inventory(f))
	}
	if d.Global != nil {
		for _, cargo := range d.Global.Cargo {
			v.VisitorCargo += len(cargo)
		}
		for _, e := range d.Global.Events {
			if e.Escrow != nil || e.Experience.Kind == "gift-out" {
				v.Escrow++
			}
		}
	}
	return v
}

func addStoragePools(total, pools map[string]StoragePool) {
	for kind, pool := range pools {
		sum := total[kind]
		sum.Used += pool.Used
		sum.Capacity += pool.Capacity
		sum.Available += pool.Available
		sum.Overflow += pool.Overflow
		sum.OverCapacity += pool.OverCapacity
		total[kind] = sum
	}
}

type ConstructionParticipant struct {
	ID, Name, Activity, Phase string
}

type ConstructionStatus struct {
	Stage, Blocked                                               string
	Progress                                                     int
	Required, Delivered, Remaining, Available, Reserved, Missing map[string]int
	Participants                                                 []ConstructionParticipant
}

func personalConstruction(d *Durable, fid string) string {
	var choice Project
	for _, p := range d.Projects {
		if p.Owner == fid && !communal(p) && canWork(d, fid, p) && (choice.ID == "" || p.Started < choice.Started || p.Started == choice.Started && p.ID < choice.ID) {
			choice = p
		}
	}
	return choice.ID
}

func projectMaterial(d *Durable, t Toy, fid, project string) bool {
	if p := d.Projects[project]; p.Kind == "mosaic" && mosaicHasTile(p, t.ID) {
		return false
	}
	return (t.SupplyFor == "" || t.SupplyFor == project) && eligibleHomeMaterial(d, t.normal(""), fid) && len(contentsOf(d, t.ID)) == 0
}

func supplyWorkers(d *Durable, p Project) []string {
	var workers []string
	for fid := range d.Residents {
		if p.Finished == 0 && canWork(d, fid, p) || p.Finished != 0 && p.Improvement != nil && improvementAccess(p, fid) {
			workers = append(workers, fid)
		}
	}
	return workers
}

func projectStock(d *Durable, p Project, workers []string) (available, reserved, assigned map[string]int) {
	available, reserved, assigned = map[string]int{}, map[string]int{}, map[string]int{}
	for _, t := range d.Objects {
		if t.Actor != "" && d.Work[t.Actor].Project == p.ID {
			reserved[t.Kind]++
			continue
		}
		for _, fid := range workers {
			if projectMaterial(d, t, fid, p.ID) {
				available[t.Kind]++
				if t.SupplyFor == p.ID {
					assigned[t.Kind]++
				}
				break
			}
		}
	}
	for _, fid := range workers {
		for _, t := range inventory(d.Residents[fid]) {
			if !t.Locked && !t.Pinned && !t.Gift && !t.Favourite && looseRoom(d, t.Kind, "") {
				available[t.Kind]++
			}
		}
	}
	return
}

func supplyNeed(d *Durable, p Project) map[string]int {
	if p.Hidden || p.Paused || p.ID == "" {
		return nil
	}
	if p.Finished == 0 {
		return wantedMaterials(p, recipe(d, p.Kind))
	}
	if p.Improvement != nil {
		return remainingImprovement(d, p)
	}
	return nil
}

func constructionProgress(p Project, r Recipe) int {
	if p.Finished != 0 {
		return 100
	}
	done, required := 0, 0
	for stage, step := range r.Stages {
		required += 2
		if stage < p.Stage {
			done += 2
		} else if stage == p.Stage {
			done += min(2, p.Work)
		}
		for kind, count := range step.Materials {
			required += count
			if stage < p.Stage {
				done += count
			} else if stage == p.Stage {
				done += min(count, p.Used[kind])
			}
		}
	}
	return min(99, 100*done/max(1, required))
}

func constructionStatus(d *Durable, p Project) ConstructionStatus {
	r := recipe(d, p.Kind)
	v := ConstructionStatus{Required: map[string]int{}, Delivered: map[string]int{}, Remaining: map[string]int{}, Missing: map[string]int{}}
	workers := supplyWorkers(d, p)
	var assigned map[string]int
	v.Available, v.Reserved, assigned = projectStock(d, p, workers)
	for kind, n := range assigned {
		v.Reserved[kind] += n
		v.Available[kind] -= n
	}
	for stage, step := range r.Stages {
		if stage == p.Stage {
			v.Stage = step.Name
		}
		for kind, count := range step.Materials {
			v.Required[kind] += count
			switch {
			case stage < p.Stage:
				v.Delivered[kind] += count
			case stage == p.Stage:
				v.Delivered[kind] += min(count, p.Used[kind])
			}
		}
	}
	v.Progress = constructionProgress(p, r)
	for kind, n := range v.Required {
		v.Remaining[kind] = max(0, n-v.Delivered[kind])
	}
	for kind, n := range wantedMaterials(p, r) {
		if missing := n - v.Available[kind] - v.Reserved[kind]; missing > 0 {
			v.Missing[kind] = missing
		}
	}
	for id, f := range d.Residents {
		w := d.Work[id]
		if w.Project == p.ID || id == p.Owner || contains(p.Helpers, id) || contains(p.Contributors, id) {
			participant := ConstructionParticipant{ID: id, Name: f.Name, Activity: f.Schedule.Activity}
			if w.Project == p.ID {
				participant.Phase = w.Phase
			}
			v.Participants = append(v.Participants, participant)
		}
	}
	sort.Slice(v.Participants, func(i, j int) bool { return v.Participants[i].ID < v.Participants[j].ID })
	switch {
	case p.Paused || p.Hidden:
		v.Blocked = "Project is paused or hidden"
	case worldSettings(d).Paused:
		v.Blocked = "World is paused"
	case len(workers) == 0:
		v.Blocked = "No eligible resident on this host"
	case worldSettings(d).Carry == 0 && len(wantedMaterials(p, r)) > 0:
		v.Blocked = "Carrying is disabled"
	case len(v.Missing) > 0:
		v.Blocked = supplyBlock(d, v.Missing)
	case r.Workshop && p.Stage+1 == len(r.Stages) && len(wantedMaterials(p, r)) == 0 && !storedRoom(d, p.Workshop, p.Kind):
		if err := looseCapacity(d, p.Kind, ""); err != nil {
			v.Blocked = err.Error()
		}
	}
	return v
}

func supplyBlock(d *Durable, missing map[string]int) string {
	cfg := worldSettings(d)
	if !cfg.Autonomous || cfg.Discovery == 0 {
		return "Automatic replenishment is disabled"
	}
	for _, kind := range missingKinds(missing) {
		if !localSupply(d, kind) {
			return "No local source for " + kind
		}
		if err := looseCapacity(d, kind, ""); err != nil && (looseLimit(d) == 0 || clutter(d).cap(objectCategory(kind)) == 0 || !projectSupplyRoom(d)) {
			return err.Error()
		}
	}
	return "Waiting for material replenishment"
}

func localSupply(d *Durable, kind string) bool {
	return materials[kind] != "" && kind != "pixel" && (!expeditionResource(kind) || resourceProfile(d).Rules[kind].Capacity > 0)
}

func projectSupplyRoom(d *Durable) bool {
	for _, t := range d.Objects {
		if t.SupplyCache {
			return false
		}
	}
	return true
}

// One find per interval, rotating across projects. An allocated find can only
// be carried to its project. Eligible existing possessions are used first.
func replenishProjects(d *Durable, host string) {
	cfg := worldSettings(d)
	if len(d.Objects) >= worldObjectLimit || cfg.Paused || !cfg.Autonomous || cfg.Discovery == 0 || cfg.Carry == 0 || now()-d.LastSupply < int64(10+(100-cfg.Discovery)/5) {
		return
	}
	worldInit(d)
	for key, t := range d.Objects {
		p := d.Projects[t.SupplyFor]
		if t.SupplyFor != "" && t.Actor == "" && (supplyNeed(d, p)[t.Kind] <= 0 || len(supplyWorkers(d, p)) == 0 || now()-t.Touched >= 180) {
			if t.SupplyCache && !looseRoom(d, t.Kind, t.ID) && t.Owner == "" {
				// These are synthetic, project-only finds. Release one into the ordinary
				// world only if it can fit. Existing or owned objects are never removed.
				delete(d.Objects, key)
				continue
			}
			t.SupplyFor, t.SupplyCache = "", false
			d.Objects[key] = t
		}
	}
	ids := make([]string, 0, len(d.Projects))
	for key, p := range d.Projects {
		if len(missingKinds(supplyNeed(d, p))) > 0 {
			ids = append(ids, key)
		}
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return
	}
	start := sort.Search(len(ids), func(i int) bool { return ids[i] > d.SupplyCursor })
	for i := range ids {
		p := d.Projects[ids[(start+i)%len(ids)]]
		workers := supplyWorkers(d, p)
		if len(workers) == 0 {
			continue
		}
		need := supplyNeed(d, p)
		available, reserved, assigned := projectStock(d, p, workers)
		for _, kind := range missingKinds(need) {
			if need[kind] <= reserved[kind]+assigned[kind] {
				continue
			}
			if available[kind] > assigned[kind] {
				// With competing projects, assign one genuinely unowned loose item
				// to the next project instead of relying on resident tick order.
				var existing Toy
				for _, t := range d.Objects {
					if t.Kind == kind && t.Owner == "" && t.House == "" && t.SupplyFor == "" && projectMaterial(d, t, workers[0], p.ID) && (existing.ID == "" || t.ID < existing.ID) {
						existing = t
					}
				}
				if existing.ID != "" && len(ids) > 1 {
					existing.SupplyFor, existing.Touched = p.ID, now()
					d.Objects[existing.ID] = existing
					d.SupplyCursor, d.LastSupply = p.ID, now()
					return
				}
				if need[kind] <= available[kind]+reserved[kind] {
					continue
				}
			}
			if !localSupply(d, kind) {
				continue
			}
			if rule, special := resourceProfile(d).Rules[kind]; expeditionResource(kind) && (!special || stockAt(d, kind, rule).Available <= 0) {
				continue
			}
			cache := !canCreateObject(d, kind)
			if cache && (looseLimit(d) == 0 || clutter(d).cap(objectCategory(kind)) == 0 || !projectSupplyRoom(d)) {
				continue
			}
			seed := seedOf(p.ID+kind, now()/10)
			at := [2]int{140 + int(seed%700), 360 + int(seed/700%520)}
			t := Toy{ID: id(), Kind: kind, Discovered: now(), Created: now(), X: at[0], Y: at[1], Display: p.Display}.normal(host)
			if expeditionResource(kind) {
				var ok bool
				t, ok = drawResourceStock(d, kind, at, host, "")
				if !ok {
					continue
				}
				t.Display = p.Display
			}
			t.SupplyFor, t.SupplyCache, t.Touched = p.ID, cache, now()
			d.Objects[t.ID] = t
			d.LastSupply, d.SupplyCursor = now(), p.ID
			return
		}
	}
}
