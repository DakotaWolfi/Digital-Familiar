package familiar

import (
	"errors"
	"sort"
)

const (
	materialStackLimit = 12
	worldObjectLimit   = 8192
)

type MaterialStack struct {
	IDs        []string
	Kind       string
	MergeClass int  `json:",omitempty"`
	Editable   bool `json:",omitempty"`
}

type ContainerSpace struct {
	Items, Stored, Capacity int
}

type StoragePool struct {
	Used, Capacity, Available, Overflow, OverCapacity int
}

var storageKinds = []string{"materials", "electronics", "food", "artwork", "treasures", "toys"}

func storageKind(t Toy) string {
	switch {
	case t.Kind == "crystal" || t.Kind == "rare collectible":
		return "treasures"
	case t.PixelSize > 0 || t.Kind == "pixel" || t.Kind == "painting":
		return "artwork"
	}
	kind := objectCategory(t.Kind)
	if contains(storageKinds, kind) {
		return kind
	}
	return "general"
}

// Category budgets partition the building's base slots. Furniture only adds
// flexible slots and consumes independent room footprint.
func storagePools(kind string, base, total int, items []Toy) map[string]StoragePool {
	weights := [6]int{24, 12, 10, 12, 8, 10}
	switch kind {
	case "community warehouse":
		weights = [6]int{44, 18, 8, 5, 5, 5}
	case "workbench", "community workshop":
		weights = [6]int{30, 30, 5, 10, 5, 5}
	case "community gallery":
		weights = [6]int{15, 5, 5, 50, 5, 5}
	case "community cafe":
		weights = [6]int{18, 8, 35, 8, 5, 8}
	}
	counts := map[string]int{}
	stored := 0
	for _, t := range items {
		if t.State != "installed" {
			counts[storageKind(t)]++
			stored++
		}
	}
	room := max(0, total-stored)
	pools := make(map[string]StoragePool, len(storageKinds)+1)
	flex := StoragePool{Used: counts["general"], Capacity: total}
	for i, k := range storageKinds {
		limit := base * weights[i] / 100
		used := min(counts[k], limit)
		overflow := counts[k] - used
		pools[k] = StoragePool{Used: used, Capacity: limit, Available: min(room, limit-used), Overflow: overflow}
		flex.Used += overflow
		flex.Capacity -= limit
	}
	flex.Available = max(0, flex.Capacity-flex.Used)
	flex.OverCapacity = max(0, flex.Used-flex.Capacity)
	pools["general"] = flex
	return pools
}

type HouseSpace struct {
	Stored, Storage, Furniture, Footprint, RoomSpace int
	RoomUsed, RoomLimits                             map[string]int
	Categories                                       map[string]StoragePool
	Reserved                                         int
}

type FurnitureInfo struct {
	Purpose, Benefit   string
	Footprint, Storage int
	Materials          map[string]int
}

var furnitureInfo = map[string]FurnitureInfo{
	"shelf":      {"Shelves", "Adds storage slots", 2, 8, furnishingPlans["shelves"]},
	"chest":      {"Storage chest", "Adds storage slots", 2, 6, map[string]int{"wood": 2, "metal": 1}},
	"bed":        {"Bed", "Improves rest and comfort", 2, 0, map[string]int{"wood": 1, "cushion": 1}},
	"cushion":    {"Sleeping area", "Improves rest and comfort", 2, 0, furnishingPlans["sleeping area"]},
	"bench":      {"Workshop area", "Enables workshop projects", 3, 0, furnishingPlans["workshop area"]},
	"workbench":  {"Workshop area", "Enables workshop projects", 3, 0, furnishingPlans["workshop area"]},
	"led":        {"Lighting", "Improves room comfort", 1, 0, furnishingPlans["lighting"]},
	"carpet":     {"Carpet", "Improves room comfort", 2, 0, furnishingPlans["carpet"]},
	"decoration": {"Decoration", "Improves room comfort", 1, 0, furnishingPlans["decoration"]},
}

func stackable(t Toy) bool {
	return t.ID != "" && stackingRestriction(t) == ""
}

func stackingRestriction(t Toy) string {
	switch {
	case t.Gift:
		return "Gift excluded from batch editing"
	case t.Kind == "pixel" || t.PixelSize != 0:
		return "Image fragment kept individually"
	case t.Locked || t.Hidden || t.Favourite || t.Pinned:
		return "Protected possession"
	case t.Actor != "" || t.ReservedFor != "" || t.SupplyFor != "":
		return "In use or reserved"
	case t.State != "stored":
		return "Only stored materials can stack"
	case t.Improvement != nil || len(t.Condition) != 0:
		return "Exceptional possession"
	case !compatibleMaterial(t):
		return "Individual possession"
	}
	return ""
}

func compatibleMaterial(t Toy) bool {
	return t.PixelSize == 0 && t.Improvement == nil && len(t.Condition) == 0 &&
		(contains([]string{"wood", "stone", "metal", "cloth", "crystal"}, t.Kind) || specialResource(t.Kind))
}

type materialGroup struct {
	kind, name, material, rarity, batch string
	durability                          int
}

func materialGroupFor(t Toy) materialGroup {
	t = t.normal("")
	rarity := t.ResourceRarity
	if rarity == "common" {
		rarity = ""
	}
	return materialGroup{t.Kind, t.Name, t.Material, rarity, t.Stack, t.Durability}
}

type stackKey struct {
	materialGroup
	house, container, depotOwner string
	depotShared                  bool
}

func materialKey(t Toy) stackKey {
	k := stackKey{materialGroup: materialGroupFor(t), house: t.House}
	if t.Interior != nil {
		k.container = t.Interior.Container
	}
	if t.House == "" {
		k.depotOwner, k.depotShared = t.Owner, t.Owner == "" || t.Shared
	}
	return k
}

// Batches organize compatible items. Space, ownership, access and reservations
// belong to individual objects.
func materialStacks(items []Toy) []MaterialStack {
	return groupMaterials(items, stackable, materialKey, materialStackLimit)
}

func inventoryGroups(items []Toy) []MaterialStack {
	return groupMaterials(items, func(t Toy) bool {
		return t.ID != "" && t.State == "stored" && compatibleMaterial(t)
	}, func(t Toy) stackKey {
		return stackKey{materialGroup: materialGroupFor(t)}
	}, max(1, len(items)))
}

func groupMaterials(items []Toy, include func(Toy) bool, key func(Toy) stackKey, limit int) []MaterialStack {
	groups := map[stackKey][]string{}
	for _, t := range items {
		if include(t) {
			k := key(t)
			groups[k] = append(groups[k], t.ID)
		}
	}
	var out []MaterialStack
	for k, ids := range groups {
		sort.Strings(ids)
		for len(ids) > 0 {
			n := min(limit, len(ids))
			out = append(out, MaterialStack{IDs: ids[:n:n], Kind: k.kind})
			ids = ids[n:]
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IDs[0] < out[j].IDs[0] })
	return out
}

func houseItems(d *Durable, pid, exclude string) []Toy {
	var items []Toy
	for _, t := range d.Objects {
		if t.ID == exclude {
			continue
		}
		if loanedFrom(d, t, pid) {
			t.House, t.State = pid, "stored"
			t.Actor = ""
			items = append(items, t)
		} else if t.House == pid && (t.State == "stored" || t.State == "installed") {
			items = append(items, t)
		}
	}
	return items
}

func loanedFrom(d *Durable, t Toy, house string) bool {
	w := d.Work[t.Actor]
	return t.Actor != "" && w.Object == t.ID && w.ReturnState == "stored" && w.ReturnHouse == house
}

func stackAvailable(d *Durable, house string, s MaterialStack) bool {
	for _, id := range s.IDs {
		t := d.Objects[id]
		if !stackable(t) || t.House != house {
			return false
		}
	}
	return true
}

func inspectStorage(d *Durable, items []Toy, house string) ([]MaterialStack, map[string]ContainerSpace) {
	stacks := materialStacks(items)
	classes := map[stackKey]int{}
	for i := range stacks {
		s := &stacks[i]
		key := materialKey(d.Objects[s.IDs[0]])
		key.batch = ""
		if classes[key] == 0 {
			classes[key] = len(classes) + 1
		}
		s.MergeClass, s.Editable = classes[key], stackAvailable(d, house, *s)
	}
	grouped := map[string][]Toy{}
	for _, t := range items {
		if t.Interior != nil && t.Interior.Container != "" {
			grouped[t.Interior.Container] = append(grouped[t.Interior.Container], t)
		}
	}
	containers := map[string]ContainerSpace{}
	for _, t := range items {
		if t.State == "installed" && interiorContainer(t) {
			contents := grouped[t.ID]
			containers[t.ID] = ContainerSpace{len(contents), storageSlots(contents), furnishedStorage(t)}
		}
	}
	return stacks, containers
}

func storageSlots(items []Toy) int {
	n := 0
	for _, t := range items {
		if t.State != "installed" {
			n++
		}
	}
	return n
}

func furnitureType(t Toy) string {
	switch t.Kind {
	case "cushion", "bed", "nap cushion", "pillow", "blanket":
		return "bed"
	case "bench", "workbench":
		return "bench"
	}
	return t.Kind
}

func footprint(t Toy) int { return max(1, furnitureInfo[t.Kind].Footprint) }

func houseSpace(d *Durable, p Project, exclude string) HouseSpace {
	level := condition(p).Level
	base := houseSettings(p).Storage
	s := HouseSpace{Storage: base, RoomSpace: 8 + 3*(level-1), RoomUsed: map[string]int{}, RoomLimits: map[string]int{}}
	for _, room := range interiorRooms {
		s.RoomLimits[room] = 3 + level
	}
	if p.Kind == "community warehouse" {
		s.RoomSpace += 3
		s.RoomLimits["storage"] += 2
	}
	items := houseItems(d, p.ID, exclude)
	s.Stored = storageSlots(items)
	for _, t := range items {
		if t.State != "installed" {
			continue
		}
		s.Furniture++
		s.Footprint += footprint(t)
		s.RoomUsed[placementFor(t).Room] += footprint(t)
		s.Storage += furnishedStorage(t)
	}
	booked := mosaicReservations(d, p.ID, exclude)
	if paintReservations(d, p.ID) {
		booked = append(booked, Toy{Kind: "painting", State: "stored"})
	}
	s.Reserved = len(booked)
	s.Categories = storagePools(p.Kind, base, s.Storage, append(items, booked...))
	return s
}

func furnishedStorage(t Toy) int {
	item := installedState(t)
	if t.State != "installed" || item.Condition < 25 || furnitureInfo[t.Kind].Storage == 0 {
		return 0
	}
	return furnitureInfo[t.Kind].Storage + 2*(min(3, max(1, item.Level))-1)
}

func storedAt(t Toy, pid string) Toy {
	if t.House != pid {
		t.Stack, t.Interior = "", nil
	}
	t.State, t.House, t.Actor = "stored", pid, ""
	return t
}

func storageOwner(p Project, t Toy, actor string) Toy {
	t = storedAt(t, p.ID)
	if t.Owner == "" && (!communal(p) || t.Kind == "pixel") {
		t.Shared = false
		t.Owner = p.Owner
		if houseAccess(p, actor) {
			t.Owner = actor
		}
	}
	return t
}

func canStore(d *Durable, pid string, incoming Toy) bool {
	existing := d.Objects[incoming.ID]
	if existing.ID != "" && (existing.House == pid && existing.State == "stored" || loanedFrom(d, existing, pid)) {
		return true // Repositioning or returning an item keeps its reserved slot.
	}
	var pools map[string]StoragePool
	if pid == "" {
		limit := clutter(d).Stored
		pools = storagePools("", limit, limit, houseItems(d, "", incoming.ID))
	} else {
		p := d.Projects[pid]
		if !isHouse(p) || incoming.Kind == "pixel" && !housePixelRoom(d, pid) {
			return false
		}
		pools = houseSpace(d, p, incoming.ID).Categories
	}
	return pools[storageKind(incoming)].Available > 0 || pools["general"].Available > 0
}

func canInstall(d *Durable, p Project, t Toy, room string) error {
	if (t.State != "installed" && furnitureInfo[t.Kind].Purpose == "" && installedRepairs[t.Kind] == "") || !contains(interiorRooms, room) {
		return errors.New("choose furniture or a decoration to install")
	}
	at := placementFor(t)
	if t.State == "installed" && at != nil && at.Room == room {
		return nil
	}
	s := houseSpace(d, p, t.ID)
	kind := furnitureType(t)
	reservedKind := 0
	// An existing possession must leave room for active or deferred furnishings.
	// A plan's own furniture has no item ID until construction completes.
	if t.ID != "" {
		for _, plan := range []*HouseImprovement{p.Improvement, p.Deferred} {
			if plan == nil {
				continue
			}
			planned := plannedFurniture(p, plan.Goal)
			if planned.Kind == "" {
				continue
			}
			space := footprint(planned)
			s.Footprint += space
			s.RoomUsed[roomFor(planned)] += space
			if furnitureType(planned) == kind {
				reservedKind++
			}
		}
	}
	if s.Footprint+footprint(t) > s.RoomSpace || s.RoomUsed[room]+footprint(t) > s.RoomLimits[room] {
		return errors.New("this room has no furniture space")
	}
	if kind == "shelf" || kind == "chest" || kind == "bed" || kind == "bench" || kind == "led" || kind == "carpet" {
		count := reservedKind
		for _, other := range houseItems(d, p.ID, t.ID) {
			if other.State == "installed" && furnitureType(other) == kind {
				count++
			}
		}
		limit := 1
		if kind == "shelf" || kind == "chest" {
			limit += (condition(p).Level - 1) / 2
		}
		if count >= limit {
			return errors.New("this building already has this functional furniture")
		}
	}
	return nil
}

func changeMaterialStack(d *Durable, p Project, id string, c Command) error {
	stacks := materialStacks(houseItems(d, p.ID, ""))
	var source, target MaterialStack
	for _, s := range stacks {
		if contains(s.IDs, id) {
			source = s
		}
		if c.Value == "house-stack-merge" && contains(s.IDs, c.Text) {
			target = s
		}
	}
	if len(source.IDs) == 0 {
		return errors.New("choose an available material stack")
	}
	// Slot accounting includes the reserved home slot of a borrowed item.
	// Stack editing must only touch items that are actually in storage.
	if !stackAvailable(d, p.ID, source) || !stackAvailable(d, p.ID, target) {
		return errors.New("finish moving reserved materials before editing this stack")
	}
	batch := newMaterialBatch()
	var ids []string
	if c.Value == "house-stack-split" {
		if c.X < 1 || c.X >= len(source.IDs) {
			return errors.New("choose a smaller quantity")
		}
		ids = source.IDs[:c.X]
		// Isolate both halves from any other default batch of this material.
		rest := newMaterialBatch()
		for _, id := range source.IDs[c.X:] {
			t := d.Objects[id]
			t.Stack = rest
			d.Objects[id] = t
		}
	} else {
		if len(target.IDs) == 0 || source.IDs[0] == target.IDs[0] || len(source.IDs)+len(target.IDs) > materialStackLimit {
			return errors.New("choose a different compatible stack with room")
		}
		a, b := materialKey(d.Objects[source.IDs[0]]), materialKey(d.Objects[target.IDs[0]])
		a.batch, b.batch = "", ""
		if a != b {
			return errors.New("choose a different compatible stack with room")
		}
		ids = append(append([]string(nil), source.IDs...), target.IDs...)
	}
	for _, id := range ids {
		t := d.Objects[id]
		t.Stack = batch
		d.Objects[id] = t
	}
	return nil
}

func newMaterialBatch() string { return id() }

// v0.4.9 recorded a flat +6 on the house and kept the built shelf in storage.
// Move that contribution to the actual fixture, once, without changing IDs.
func migrateHouseStorage(d *Durable) bool {
	changed := false
	for key, p := range d.Projects {
		if !isHouse(p) || p.House != nil && p.House.StorageSchema != 0 {
			continue
		}
		next := migrateFurniture(d, p)
		if next.House != p.House {
			d.Projects[key] = next
			changed = true
		}
	}
	return changed
}

func migrateFurniture(d *Durable, p Project) Project {
	cfg := houseSettings(p)
	if (p.House == nil && len(condition(p).Features) == 0) || cfg.StorageSchema != 0 || !isHouse(p) {
		return p
	}
	cfg.StorageSchema = 1
	for goal, kind := range furnishingKinds {
		if !contains(condition(p).Features, goal) {
			continue
		}
		var candidate Toy
		for _, t := range d.Objects {
			if t.House == p.ID && t.Kind == kind && t.Improvement != nil && t.CraftedBy != "" &&
				(candidate.ID == "" || t.ID < candidate.ID) {
				candidate = t
			}
		}
		if candidate.ID != "" && goal == "shelves" {
			cfg.Storage = max(0, cfg.Storage-6)
		}
		if candidate.ID != "" && candidate.State == "stored" {
			candidate.State = "installed"
			if candidate.Interior == nil {
				candidate.Interior = &InteriorPlacement{Room: roomFor(candidate), X: 500, Y: 500}
			}
			d.Objects[candidate.ID] = candidate
		}
	}
	p.House = &cfg
	return p
}

func storageDestination(d *Durable, t Toy, actor string) (Project, bool) {
	var best Project
	bestScore := 3000
	for _, p := range d.Projects {
		if !houseAccess(p, actor) || p.Hidden || p.Locked {
			continue
		}
		if communal(p) && t.Owner == "" && actor == "" {
			continue
		}
		if !canStore(d, p.ID, storageOwner(p, t, actor)) {
			continue
		}
		distance := absInt(t.X-p.X) + absInt(t.Y-p.Y)
		if p.Owner == actor {
			distance -= 100
		}
		if communal(p) {
			distance += 180
		}
		if distance < bestScore || distance == bestScore && p.ID < best.ID {
			best, bestScore = p, distance
		}
	}
	return best, best.ID != ""
}

func installedBenefit(d *Durable, pid, kind string) int {
	value := 0
	for _, t := range d.Objects {
		if t.House != pid || t.State != "installed" || furnitureType(t) != kind {
			continue
		}
		item := installedState(t)
		value = max(value, (6+2*(item.Level-1))*item.Condition*item.Quality/7500)
	}
	return value
}
