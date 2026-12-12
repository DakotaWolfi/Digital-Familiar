package familiar

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

type HomeInterior struct {
	Storage, Capacity int
	StorageSchema     int `json:",omitempty"`
	Visitors          string
	Visits            int          `json:",omitempty"`
	Maintenance       string       `json:",omitempty"`
	History           []HouseEvent `json:",omitempty"`
}
type HouseEvent struct {
	Actor, Name, Action, Object string
	At                          int64
}
type HouseView struct {
	Space                  HouseSpace
	Stacks                 []MaterialStack
	InventoryGroups        []MaterialStack
	StackRestrictions      map[string]string
	Containers             map[string]ContainerSpace
	Artwork                []Artwork
	Mosaic                 *MosaicDraft `json:",omitempty"`
	DisplaySlots           int
	Pigments               Pigment
	BuildingPigments       PigmentReserve
	PigmentRemainder       Pigment
	Recycling              map[string]RecyclingEligibility
	Painting               *PaintingProgress `json:",omitempty"`
	PaintingPending        bool
	Furniture              map[string]FurnitureInfo
	Benefits, NextBenefits HomeBenefits
	NextMaterials          map[string]int `json:",omitempty"`
	Workshop               bool
	Helpers                []HelperChoice
	Maintenance            MaintenanceStatus
	Condition              HouseCondition
	Overall, Comfort       int
	Wear                   WearSettings
	Plans                  []HousePlan
	OccupantPositions      []InteriorOccupant
	Residents              []Resident
	Depot                  []Toy
	DestinationHouses      []Project
	Recipes                map[string]Recipe
	MaterialsNeeded        map[string]int
	Structure              Project
	Interior               HomeInterior
	Items                  []Toy
	Occupants              []Resident
	Projects               []Project
}

func isHouse(p Project) bool {
	return p.Finished != 0 && houseKind(p)
}
func houseKind(p Project) bool {
	return communal(p) || contains([]string{"den", "shelter", "nest", "workbench", "corner"}, p.Kind)
}
func houseSettings(p Project) HomeInterior {
	if p.House != nil {
		cfg := *p.House
		if cfg.Visitors == "" {
			cfg.Visitors = "friends"
		}
		return cfg
	}
	if communal(p) {
		return HomeInterior{Storage: 24, Capacity: 6, Visitors: "local", Maintenance: "local"}
	}
	n := 2
	if p.Kind == "shelter" {
		n = 4
	}
	return HomeInterior{Storage: 40, Capacity: n, Visitors: "friends"}
}
func houseAccess(p Project, fid string) bool {
	return isHouse(p) && fid != "" && (communal(p) || p.Owner == fid || p.Shared && contains(p.Helpers, fid) || p.Kind == "shelter" && contains(p.Helpers, fid))
}
func houseHasContents(d *Durable, pid string) bool {
	if reserve := d.PigmentBuildings[pid]; reserve.Balance != (Pigment{}) || len(reserve.Colours) > 0 {
		return true
	}
	if d.Projects[pid].Improvement != nil || d.Projects[pid].Deferred != nil {
		return true
	}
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
		if w.ReturnHouse == pid || (w.Kind == "tidy" || w.Kind == "organise" || w.Kind == "artwork") && w.Project == pid {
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
	if action == "rested" || action == "used material" {
		var chosen Toy
		for _, t := range d.Objects {
			if t.House != pid || !maintainable(t) {
				continue
			}
			bedding := contains([]string{"bed", "cushion", "pillow", "blanket", "nap cushion"}, t.Kind)
			if (action == "rested" && bedding || action == "used material" && t.Kind == "bench") && (chosen.ID == "" || t.ID < chosen.ID) {
				chosen = t
			}
		}
		if chosen.ID != "" {
			item := installedState(chosen)
			item.Uses = min(9999999, item.Uses+1)
			chosen.Improvement = &item
			d.Objects[chosen.ID] = chosen
		}
	}
	inside := houseSettings(p)
	if action == "entered" && actor != p.Owner {
		inside.Visits = min(1000, inside.Visits+1)
	}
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
		if p.OwnerLabel == "" {
			p.OwnerLabel = p.OwnerName
		}
		if communal(p) {
			p.OwnerLabel = "Community"
		}
		p.Appearance = buildingAppearance(d, p)
		v.Condition = copyState(condition(p))
		v.Benefits = benefitsFor(p, v.Condition.Level)
		if v.Condition.Level < 4 {
			v.NextBenefits = benefitsFor(p, v.Condition.Level+1)
			v.NextMaterials = copyState(levelPlans[v.Condition.Level])
		}
		v.Workshop = hasWorkshop(d, p)
		v.Benefits.Workshop = v.Workshop
		v.Benefits.Recovery += installedBenefit(d, p.ID, "bed")
		v.Helpers = helpersFor(d, p, true)
		v.Maintenance = maintenanceStatus(d, p)
		v.Overall = conditionPercent(v.Condition)
		v.Comfort = v.Condition.Parts["floor"]/2 + 6*v.Condition.Level
		v.Wear = wearSettings(d)
		v.Plans = copyState(allHousePlans(d, p))
		if p.Improvement != nil {
			v.MaterialsNeeded = remainingImprovement(d, p)
		}
		v.Recipes = map[string]Recipe{}
		for k := range recipes {
			v.Recipes[k] = copyState(recipe(d, k))
		}
		v.Space, v.Artwork, v.Furniture = houseSpace(d, p, ""), houseArt(d, p.ID), furnitureInfo
		v.DisplaySlots = displayLimit(p)
		v.BuildingPigments = pigmentReserve(d, pid)
		v.Pigments, v.PigmentRemainder, v.PaintingPending = d.Pigments, d.PigmentRemainder, paintReservations(d, pid)
		for fid, draft := range d.PaintingDrafts {
			if draft.House == pid {
				v.Painting = &PaintingProgress{Artist: fid, Width: draft.Width, Height: draft.Height, Completed: draft.Passes, Required: draft.Required, Planning: draft.PlanUntil > now()}
				break
			}
		}
		v.Recycling = map[string]RecyclingEligibility{}
		if draft, ok := d.MosaicDrafts[p.ID]; ok {
			v.Mosaic = &draft
		}
		v.Stacks, v.Containers = inspectStorage(d, houseItems(d, p.ID, ""), p.ID)
		v.StackRestrictions = map[string]string{}
		v.Structure, v.Interior = copyState(p), copyState(houseSettings(p))
		for _, t := range d.Objects {
			if t.House == pid || loanedFrom(d, t, pid) {
				t.OwnerLabel = ownershipLabel(d, t.Owner, nil, t.Shared)
				if t.OwnerLabel == "" && t.Owner != "" && t.Owner == p.Owner {
					t.OwnerLabel = p.OwnerName
				}
				t.Interior = copyState(placementFor(t))
				if maintainable(t) {
					item := installedState(t)
					t.Improvement = &item
				}
				v.Items = append(v.Items, t.normal(h.ID))
				if t.Kind == "pixel" || t.Kind == "painting" {
					v.Recycling[t.ID] = recyclingEligibility(d, t, t.Owner)
				}
				if why := stackingRestriction(t); why != "" {
					v.StackRestrictions[t.ID] = why
				}
				if t.Kind == "cushion" || t.Kind == "pillow" || t.Kind == "blanket" {
					v.Comfort += 4 * installedState(t).Condition * installedState(t).Quality / 7500
				}
			} else if t.Actor == "" && t.ReservedFor == "" && t.SupplyFor == "" && !t.Hidden && !t.Locked && t.State != "buried" {
				if t.House != "" {
					t.Pixels, t.Texture = "", ""
				}
				v.Depot = append(v.Depot, t.normal(h.ID))
			}
		}
		v.InventoryGroups = inventoryGroups(v.Items)
		for fid, f := range d.Residents {
			v.Residents = append(v.Residents, Resident{ID: fid, Name: f.Name})
			if d.HouseOccupants[fid] != pid {
				continue
			}
			v.OccupantPositions = append(v.OccupantPositions, InteriorOccupant{fid, occupantLocation(d, p, f)})
			v.Occupants = append(v.Occupants, Resident{ID: fid, Name: f.Name, Species: f.mind().Species, Activity: f.Schedule.Activity, Appearance: f.Appearance, Scene: Scene{Carry: worldScene(d, f, h.ID).Carry}, Palette: PaletteOf(f), Collar: CollarOf(f)})
		}
		for _, kind := range []string{"bed", "led", "carpet", "decoration"} {
			v.Comfort += installedBenefit(d, p.ID, kind)
		}
		v.Comfort = min(100, v.Comfort)
		for _, q := range d.Projects {
			if q.ID != p.ID && isHouse(q) {
				v.DestinationHouses = append(v.DestinationHouses, Project{ID: q.ID, Name: q.Name, Kind: q.Kind, Finished: q.Finished})
			}
			if q.Finished == 0 && (q.Workshop == p.ID || p.Kind != "workbench" && q.Workshop == "" && q.Owner == p.Owner) {
				v.Projects = append(v.Projects, copyState(q))
			}
		}
	})
	if e == nil {
		for _, guest := range h.visitingCompanions() {
			if guest.Scene.Inside == pid {
				v.Occupants = append(v.Occupants, guest)
			}
		}
	}
	sort.Slice(v.Residents, func(i, j int) bool { return v.Residents[i].Name < v.Residents[j].Name })
	sort.Slice(v.Depot, func(i, j int) bool { return v.Depot[i].ID < v.Depot[j].ID })
	sort.Slice(v.DestinationHouses, func(i, j int) bool { return v.DestinationHouses[i].Name < v.DestinationHouses[j].Name })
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
	if wearSettings(d).Speed > 0 {
		wear := condition(p)
		wear.Use = min(16, wear.Use+1)
		p = d.Projects[p.ID]
		p.Condition = &wear
		d.Projects[p.ID] = p
	}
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
	case "house-wear", "house-wear-step", "house-improve", "house-help", "house-material", "house-cancel-improvement":
		return improvementCommand(d, p, c)
	case "house-stack-split", "house-stack-merge":
		return nil, changeMaterialStack(d, p, t.ID, c)
	case "house-painting-cancel":
		if !c.Reserve || d.PaintingDrafts[c.ID].House != p.ID || d.Residents[c.ID].ID == "" {
			return nil, errors.New("choose the local artist and confirm cancelling the painting")
		}
		endPainting(d, c.ID, Pigment{})
		logHouse(d, p.ID, c.ID, "cancelled painting", p.Name)
		return nil, nil
	case "house-mosaic-cancel":
		return nil, cancelMosaicCommand(d, p, c)
	case "house-art-create", "house-art-name", "house-art-exhibit", "house-art-disassemble", "house-art-put-away", "house-art-display":
		return artworkCommand(d, p, c)
	case "house-position", "house-label-item", "house-item-state", "house-recycle-item", "house-give-item":
		return interiorItem(d, p, t, c)
	case "house-appearance":
		if buildingType(p.Kind) == "" || c.X < 1 || c.X > 3 {
			return nil, errors.New("choose an exterior variant from 1 to 3")
		}
		p.Variant = c.X
		d.Projects[p.ID] = p
		return nil, nil
	case "house-config":
		var cfg HomeInterior
		if json.Unmarshal([]byte(c.Text), &cfg) != nil || cfg.Storage < 0 || cfg.Storage > 96 || cfg.Capacity < 1 || cfg.Capacity > 12 || !contains([]string{"owner", "friends", "local"}, cfg.Visitors) || !contains([]string{"", "members", "owner", "friends", "local"}, cfg.Maintenance) {
			return nil, errors.New("invalid house settings")
		}
		cfg.History = houseSettings(p).History
		cfg.Visits = houseSettings(p).Visits
		cfg.StorageSchema = 1
		p.House = &cfg
		if c.Name != "" {
			if len(c.Name) > 96 {
				return nil, errors.New("house name is too long")
			}
			p.Name = strings.TrimSpace(c.Name)
		} else if c.Reserve {
			p.Name = recipe(d, p.Kind).Name
		}
		d.Projects[p.ID] = p
		return nil, nil
	case "house-visit-store":
		return nil, storeVisitItem(d, c, p)
	case "house-workshop-access":
		if !hasWorkshop(d, p) || p.Owner == "" || c.Target == p.Owner || d.Residents[c.Target].ID == "" {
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
		if t.ID == "" || t.Actor != "" || t.Locked || t.State == "buried" || t.State == "installed" || t.House != "" || (t.ReservedFor != "" || t.SupplyFor != "") {
			return nil, errors.New("object unavailable or house storage is full")
		}
		if t.Owner != "" && !houseAccess(p, t.Owner) {
			return nil, errors.New("object belongs to another household")
		}
		if communal(p) && t.Kind != "pixel" {
			return nil, donateCommunity(d, p, t, c.ID)
		}
		if p.Owner == "" && t.Kind == "pixel" && d.Residents[c.ID].ID == "" && t.Owner == "" {
			return nil, errors.New("choose the resident who will own the fragment")
		}
		t = storageOwner(p, t, c.ID)
		if !canStore(d, p.ID, t) {
			return nil, errors.New("object unavailable or house storage is full")
		}
		t.X, t.Y, t.Touched = p.X, p.Y, now()
		d.Objects[t.ID] = t
		logHouse(d, p.ID, c.ID, "stored", t.Name)
	case "house-take":
		if t.ID == "" || t.House != p.ID || t.Locked || t.Actor != "" || (t.ReservedFor != "" || t.SupplyFor != "") || !looseRoom(d, t.Kind, t.ID) {
			return nil, errors.New("item is not available or loose object limit reached")
		}
		if fragmentDisplayed(d, t.ID) {
			return nil, errors.New("disassemble the artwork before moving a fragment")
		}
		if len(contentsOf(d, t.ID)) > 0 {
			return nil, errors.New("empty this container first")
		}
		t.Interior = nil
		t.State, t.House, t.X, t.Y, t.Display, t.Touched = "available", "", p.X, p.Y, p.Display, now()
		d.Objects[t.ID] = t
		logHouse(d, p.ID, c.ID, "retrieved", t.Name)
	case "house-move-item":
		if t.State != "installed" {
			return interiorItem(d, p, t, Command{Value: "house-position", ID: c.ID, Name: roomFor(t), X: c.X, Y: c.Y})
		}
		fallthrough
	case "house-install":
		if t.ID == "" || t.House != p.ID || t.Locked || t.Actor != "" || (t.ReservedFor != "" || t.SupplyFor != "") || !posValid(c.X, c.Y) {
			return nil, errors.New("choose an available item and valid interior coordinates")
		}
		if err := canInstall(d, p, t, roomFor(t)); err != nil {
			return nil, err
		}
		t.State, t.Touched = "installed", now()
		t.Interior = &InteriorPlacement{X: c.X, Y: c.Y, Room: roomFor(t), Manual: true}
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
		if len(houseArt(d, p.ID)) > 0 || d.MosaicDrafts[p.ID].Name != "" || paintReservations(d, p.ID) {
			return nil, errors.New("disassemble the artwork before removing this house")
		}
		if p.Improvement != nil || p.Deferred != nil {
			return nil, errors.New("finish or cancel the house improvement first")
		}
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
				if !canStore(d, target.ID, o) {
					return nil, errors.New("destination house storage is full")
				}
				o = storedAt(o, target.ID)
				o.X, o.Y = target.X, target.Y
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
		if t.State != "available" || t.ReservedFor != "" || t.SupplyFor != "" || t.Actor != "" || t.Hidden || t.Locked || t.Pinned || t.Favourite || t.Gift || t.Owner != "" && t.Owner != f.ID {
			continue
		}
		p, ok := storageDestination(d, t, f.ID)
		if !ok {
			continue
		}
		if residentReserve(d, t) || looseGalleryTile(t) && communityArtAcceptsLoose(d) {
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
