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
	IDs  []string
	Kind string
}

type HouseSpace struct {
	Stored, Storage, Furniture, Footprint, RoomSpace int
	RoomUsed, RoomLimits                             map[string]int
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
	return t.ID != "" && !t.Gift && t.State == "stored" && t.Actor == "" && t.ReservedFor == "" && t.SupplyFor == "" &&
		!t.Locked && !t.Hidden && !t.Favourite && t.Improvement == nil && t.PixelSize == 0 &&
		(t.Kind == "wood" || t.Kind == "stone" || t.Kind == "metal" || t.Kind == "cloth" || specialResource(t.Kind))
}

type stackKey struct {
	kind, name, owner, house, material, origin, rarity, batch, container string
	durability                                                           int
	shared, manual                                                       bool
}

func materialKey(t Toy) stackKey {
	t = t.normal("")
	k := stackKey{kind: t.Kind, name: t.Name, owner: t.Owner, house: t.House, material: t.Material, origin: t.ResourceOrigin,
		rarity: t.ResourceRarity, batch: t.Stack, durability: t.Durability, shared: t.Shared}
	if t.Interior != nil {
		k.container, k.manual = t.Interior.Container, t.Interior.Manual
	}
	return k
}

// Each item remains a first-class record. A stack is a bounded group of
// interchangeable records in the same custody and storage location.
func materialStacks(items []Toy) []MaterialStack {
	groups := map[stackKey][]string{}
	for _, t := range items {
		if stackable(t) {
			k := materialKey(t)
			groups[k] = append(groups[k], t.ID)
		}
	}
	var out []MaterialStack
	for k, ids := range groups {
		sort.Strings(ids)
		for len(ids) > 0 {
			n := min(materialStackLimit, len(ids))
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
		if w := d.Work[t.Actor]; t.Actor != "" && w.Object == t.ID && w.ReturnState == "stored" && w.ReturnHouse == pid {
			t.House, t.State = pid, "stored"
			t.Actor = ""
			items = append(items, t)
		} else if t.House == pid && (t.State == "stored" || t.State == "installed") {
			items = append(items, t)
		}
	}
	return items
}

func storageSlots(items []Toy) int {
	n := 0
	counts := map[stackKey]int{}
	for _, t := range items {
		if t.State == "installed" {
			continue
		}
		if stackable(t) {
			k := materialKey(t)
			if counts[k]%materialStackLimit == 0 {
				n++
			}
			counts[k]++
		} else {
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
	s := HouseSpace{Storage: houseSettings(p).Storage, RoomSpace: 8 + 3*(level-1), RoomUsed: map[string]int{}, RoomLimits: map[string]int{}}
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
	incoming = storedAt(incoming, pid)
	if pid == "" {
		items := houseItems(d, "", incoming.ID)
		used := storageSlots(items)
		return storageSlots(append(items, incoming)) <= max(used, clutter(d).Stored)
	}
	p := d.Projects[pid]
	if !isHouse(p) {
		return false
	}
	s := houseSpace(d, p, incoming.ID)
	items := houseItems(d, pid, incoming.ID)
	return storageSlots(append(items, incoming)) <= max(s.Stored, s.Storage)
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
	if s.Footprint+footprint(t) > s.RoomSpace || s.RoomUsed[room]+footprint(t) > s.RoomLimits[room] {
		return errors.New("this room has no furniture space")
	}
	kind := furnitureType(t)
	if kind == "shelf" || kind == "chest" || kind == "bed" || kind == "bench" || kind == "led" || kind == "carpet" {
		count := 0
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
	for _, group := range []MaterialStack{source, target} {
		for _, member := range group.IDs {
			t := d.Objects[member]
			if !stackable(t) || t.House != p.ID {
				return errors.New("finish moving reserved materials before editing this stack")
			}
		}
	}
	batch := newMaterialBatch()
	var ids []string
	if c.Value == "house-stack-split" {
		if c.X < 1 || c.X >= len(source.IDs) || sFull(d, p) {
			return errors.New("choose a smaller quantity and leave one storage slot free")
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

func sFull(d *Durable, p Project) bool {
	s := houseSpace(d, p, "")
	return s.Stored >= s.Storage
}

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
		if !houseAccess(p, actor) || p.Hidden || p.Locked || (t.Kind == "pixel" && !housePixelRoom(d, p.ID)) {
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
