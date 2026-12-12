package familiar

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

const inventoryPreference = "digital-familiar/inventory/1"

type WorldSettings struct {
	Rhythm                           string `json:",omitempty"`
	Limit, Discovery, Carry, Storage int
	Autonomous, Paused               bool
}

func defaultWorld() WorldSettings {
	return WorldSettings{Limit: 48, Discovery: 26, Carry: 1, Storage: 16, Autonomous: true}
}

type BuildStage struct {
	Name      string
	Materials map[string]int
}
type Recipe struct {
	Name     string
	Stages   []BuildStage
	Workshop bool
}
type Project struct {
	Appearance     *BuildingAppearance `json:",omitempty"`
	OwnerName      string              `json:",omitempty"`
	VisitorFriends []string            `json:",omitempty"`
	Variant        int                 `json:",omitempty"`

	Contributions               map[string]int    `json:",omitempty"`
	Deferred                    *HouseImprovement `json:",omitempty"`
	RepairAfter                 int64             `json:",omitempty"`
	Condition                   *HouseCondition   `json:",omitempty"`
	Improvement                 *HouseImprovement `json:",omitempty"`
	Workshop                    string            `json:",omitempty"`
	House                       *HomeInterior     `json:",omitempty"`
	Texture                     string            `json:",omitempty"`
	Decoration                  []Tile            `json:",omitempty"`
	OwnerLabel                  string            `json:",omitempty"`
	Display                     string            `json:",omitempty"`
	ID, Kind, Owner, Host, Name string
	X, Y, Stage, Work           int
	Used                        map[string]int
	Helpers, Contributors       []string
	Started, Finished           int64
	Paused, Hidden, Locked      bool
	Shared                      bool `json:",omitempty"`
}
type Work struct {
	CommunityArt                 bool   `json:",omitempty"`
	Display                      string `json:",omitempty"`
	Source                       string `json:",omitempty"`
	Expires                      int64  `json:",omitempty"`
	ReturnHouse                  string `json:",omitempty"`
	ReturnState                  string `json:",omitempty"`
	Object, Project, Kind, Phase string
	X, Y                         int
	ToX, ToY                     int
}
type HelperChoice struct {
	Resident
	Unavailable string
}
type WorldView struct {
	Pressure    CollectionPressure
	Cycle       CycleStats
	Games       []FetchGame
	ColourStock map[string]int

	Helpers         map[string][]HelperChoice
	Maintenance     map[string]MaintenanceStatus
	Construction    map[string]ConstructionStatus
	Accounting      ObjectAccounting
	Gifts           []GiftOffer
	PixelCollection PixelCollection
	Sources         map[string]int
	Clutter         Clutter
	Cleanup         CleanupPreview
	Habitat         HabitatSettings
	Settings        WorldSettings
	Projects        []Project
	Objects         []Toy
	Inventory       []Toy
	Recycling       map[string]RecyclingEligibility
	InventoryStacks []MaterialStack
	Recipes         map[string]Recipe
	Positions       map[string][2]int
}

var materials = map[string]string{
	"led chip": "LED", "sensor": "Sensor", "switch": "Switch", "connector": "Connector",
	"display component": "Display component", "processor": "Processor", "memory chip": "Memory chip",
	"cooling component": "Cooling component", "radio component": "Radio component", "camera component": "Camera component",
	"motor": "Motor", "magnet": "Magnet", "legacy component": "Legacy component",
	"chest": "Storage chest", "shelf": "Storage shelf", "bench": "Workshop table",
	"painting": "Original painting", "pixel": "Pixel fragment", "carpet": "Carpet",
	"cookie": "Cookie", "biscuit": "Biscuit", "fruit": "Fruit", "food bowl": "Food bowl", "moonberry": "Moonberry", "rare collectible": "Rare collectible", "cloth": "Cloth",
	"component": "Electronic component", "board": "Circuit board", "wood": "Wood", "stone": "Stone", "metal": "Metal", "crystal": "Crystal",
	"unknown": "Unidentified find", "decoration": "Decoration", "ball": "Ball", "puzzle": "Puzzle", "cushion": "Cushion", "treat": "Treat",
	"led": "LED decoration", "radio": "Toy radio", "circuit": "Decorative circuit board", "robot": "Robot toy", "sign": "Illuminated den sign",
}

func stages(a string, x map[string]int, b string, y map[string]int) []BuildStage {
	return []BuildStage{{a, x}, {b, y}}
}

var recipes = map[string]Recipe{
	"community warehouse": {"Community warehouse", stages("Frame", map[string]int{"wood": 2}, "Shelves", map[string]int{"wood": 1, "metal": 1}), false},
	"community workshop":  {"Community workshop", stages("Bench", map[string]int{"wood": 2}, "Tools", map[string]int{"metal": 1, "component": 1}), false},
	"playground":          {"Playground", stages("Base", map[string]int{"wood": 1}, "Play area", map[string]int{"ball": 1, "cushion": 1}), false},
	"community cafe":      {"Community café", stages("Frame", map[string]int{"wood": 2}, "Seating", map[string]int{"cushion": 1, "cloth": 1}), false},
	"community gallery":   {"Community gallery", stages("Frame", map[string]int{"wood": 2}, "Displays", map[string]int{"stone": 1, "crystal": 1}), false},
	"mosaic":              {"Pixel mosaic", []BuildStage{{"Lay the tiles", map[string]int{"pixel": 2}}}, false},
	"pillow":              {"Pillow", []BuildStage{{"Stuff pillow", map[string]int{"cloth": 1, "cushion": 1}}}, false},
	"nap cushion":         {"Nap cushion", []BuildStage{{"Cover cushion", map[string]int{"cloth": 1, "cushion": 1}}}, false},
	"nest":                {"Nest", []BuildStage{{"Line nest", map[string]int{"wood": 1, "cloth": 1}}}, false},
	"blanket":             {"Blanket", []BuildStage{{"Sew blanket", map[string]int{"cloth": 2}}}, false},
	"corner":              {"Sleeping corner", []BuildStage{{"Pad the corner", map[string]int{"cushion": 1}}}, false},
	"den":                 {"Personal den", stages("Frame", map[string]int{"wood": 2}, "Roof", map[string]int{"wood": 1, "stone": 1}), false},
	"bed":                 {"Sleeping bed", stages("Base", map[string]int{"wood": 1}, "Cushion", map[string]int{"cushion": 1}), false},
	"chest":               {"Storage chest", stages("Box", map[string]int{"wood": 2}, "Hinge", map[string]int{"metal": 1}), false},
	"workbench":           {"Electronics workbench", stages("Bench", map[string]int{"wood": 2}, "Tools", map[string]int{"metal": 1, "component": 1}), false},
	"ornament":            {"Garden ornament", stages("Plinth", map[string]int{"stone": 1}, "Inlay", map[string]int{"crystal": 1}), false},
	"shelter":             {"Shared shelter", stages("Frame", map[string]int{"wood": 3}, "Cover", map[string]int{"wood": 1, "metal": 1}), false},
	"led":                 {"LED decoration", stages("Circuit", map[string]int{"component": 1}, "Lens", map[string]int{"crystal": 1}), true},
	"radio":               {"Toy radio", stages("Circuit", map[string]int{"board": 1, "component": 1}, "Case", map[string]int{"wood": 1}), true},
	"circuit":             {"Decorative circuit board", stages("Board", map[string]int{"board": 1}, "Traces", map[string]int{"metal": 1}), true},
	"robot":               {"Robot toy", stages("Frame", map[string]int{"metal": 1}, "Control", map[string]int{"board": 1, "component": 1}), true},
	"sign":                {"Illuminated den sign", stages("Sign", map[string]int{"wood": 1}, "Lights", map[string]int{"component": 1, "crystal": 1}), true},
}

func worldSettings(d *Durable) WorldSettings {
	if d.WorldSettings != nil {
		return *d.WorldSettings
	}
	return defaultWorld()
}
func recipe(d *Durable, kind string) Recipe {
	if r, ok := d.Recipes[kind]; ok {
		return r
	}
	return recipes[kind]
}
func worldInit(d *Durable) {
	if d.HouseExits == nil {
		d.HouseExits = map[string]ExteriorExit{}
	}
	if d.Objects == nil {
		d.Objects = map[string]Toy{}
	}
	if d.Projects == nil {
		d.Projects = map[string]Project{}
	}
	if d.Work == nil {
		d.Work = map[string]Work{}
	}
	if d.Positions == nil {
		d.Positions = map[string][2]int{}
	}
	migrateHouseStorage(d)
}
func (t Toy) normal(host string) Toy {
	if t.State == "" {
		t.State = "available"
	}
	if t.Host == "" {
		t.Host = host
	}
	if t.Name == "" {
		t.Name = materials[t.Kind]
		if t.Name == "" {
			t.Name = t.Kind
		}
	}
	if t.Owner == "" {
		t.Shared = true
	}
	if t.Material == "" && contains([]string{"wood", "stone", "metal", "component", "board", "crystal", "cushion"}, t.Kind) {
		t.Material = t.Kind
	}
	if t.Durability == 0 {
		t.Durability = 100
	}
	return t
}
func inventory(f Familiar) []Toy {
	var out []Toy
	if raw := f.Preferences[inventoryPreference]; len(raw) == 1 {
		_ = json.Unmarshal([]byte(raw[0]), &out)
	}
	return out
}
func setInventory(f *Familiar, items []Toy) {
	if len(items) == 0 {
		delete(f.Preferences, inventoryPreference)
		return
	}
	raw, _ := json.Marshal(items)
	f.Preferences[inventoryPreference] = []string{string(raw)}
}
func projectRoom(d *Durable) bool { return len(d.Projects) < worldSettings(d).Limit }
func posValid(x, y int) bool      { return x >= 0 && x <= 1000 && y >= 0 && y <= 1000 }
func helperUnavailable(d *Durable, p Project, fid string, improvement bool) string {
	if fid == "" || d.Residents[fid].ID == "" {
		return "This familiar is not a local resident"
	}
	if fid == p.Owner {
		return "Already owns this project"
	}
	if improvement {
		if p.Improvement == nil {
			return "Start an improvement first"
		}
		return ""
	}
	if p.Finished != 0 || p.Paused {
		return "Choose an active construction project"
	}
	if p.Workshop != "" && !houseAccess(d.Projects[p.Workshop], fid) {
		return "Workshop access is required"
	}
	return ""
}

func helpersFor(d *Durable, p Project, improvement bool) []HelperChoice {
	var choices []HelperChoice
	for _, f := range d.Residents {
		if f.ID == p.Owner {
			continue
		}
		choices = append(choices, HelperChoice{Resident: Resident{ID: f.ID, Name: f.Name, Species: f.mind().Species, Appearance: f.Appearance, Palette: PaletteOf(f), Collar: CollarOf(f)}, Unavailable: helperUnavailable(d, p, f.ID, improvement)})
	}
	sort.Slice(choices, func(i, j int) bool {
		if choices[i].Name == choices[j].Name {
			return choices[i].ID < choices[j].ID
		}
		return choices[i].Name < choices[j].Name
	})
	return choices
}

func inviteHelpers(d *Durable, p Project, c Command, improvement bool) ([]string, error) {
	ids := c.Hosts
	if len(ids) == 0 && c.Target != "" {
		ids = []string{c.Target}
	}
	if len(ids) == 0 || len(ids) > len(d.Residents) {
		return nil, errors.New("choose eligible local helpers")
	}
	helpers := p.Helpers
	if improvement {
		helpers = p.Improvement.Helpers
	}
	for _, fid := range ids {
		if why := helperUnavailable(d, p, fid, improvement); why != "" {
			return nil, errors.New(why)
		}
		if !contains(helpers, fid) {
			helpers = append(helpers, fid)
			helper := d.Residents[fid]
			if _, busy := d.Work[fid]; !busy && !contains([]string{"resting", "sleeping", "eating"}, helper.Schedule.Activity) {
				helper.Schedule.Next = now()
				d.Residents[fid] = helper
			}
		}
	}
	return helpers, nil
}

func (h *Host) worldView(fid string) WorldView {
	var view WorldView
	h.DB.view(func(d *Durable) {
		view = WorldView{PixelCollection: pixelCollection(d), Sources: map[string]int{}, Clutter: clutter(d), Cleanup: cleanupSelection(d, Command{Name: "all"}), Habitat: habitatSettings(d), Settings: worldSettings(d), Recipes: map[string]Recipe{}, Positions: copyState(d.Positions), Helpers: map[string][]HelperChoice{}, Maintenance: map[string]MaintenanceStatus{}}
		view.Gifts = listGifts(d)
		view.Pressure, view.Cycle = collectionPressure(d), d.Cycle
		view.ColourStock = copyState(d.FragmentColours)
		for _, g := range d.Fetch {
			view.Games = append(view.Games, g)
		}
		sort.Slice(view.Games, func(i, j int) bool { return view.Games[i].ID < view.Games[j].ID })
		view.Accounting = objectAccounting(d)
		view.Construction = map[string]ConstructionStatus{}
		for k, p := range d.ImagePatches {
			view.Sources[k] = len(p)
		}
		for k := range recipes {
			view.Recipes[k] = copyState(recipe(d, k))
		}
		for _, p := range d.Projects {
			p.OwnerLabel = ownershipLabel(d, p.Owner, p.Helpers, p.Shared || p.Kind == "shelter")
			if communal(p) {
				p.OwnerLabel = "Community"
			}
			p.Texture = tileTexture(p)
			p.Appearance = buildingAppearance(d, p)
			if isHouse(p) {
				view.Maintenance[p.ID] = maintenanceStatus(d, p)
			}
			if p.Finished == 0 {
				view.Construction[p.ID] = constructionStatus(d, p)
			}
			if p.Owner == fid && p.Finished == 0 {
				view.Helpers[p.ID] = helpersFor(d, p, false)
			}
			view.Projects = append(view.Projects, copyState(p))
		}
		view.Recycling = map[string]RecyclingEligibility{}
		for _, t := range d.Objects {
			if t.Kind == "pixel" || t.Kind == "painting" {
				view.Recycling[t.ID] = recyclingEligibility(d, t, t.Owner)
			}
			t.OwnerLabel = ownershipLabel(d, t.Owner, nil, t.Shared)
			view.Objects = append(view.Objects, t.normal(h.ID))
		}
		if f, ok := d.Residents[fid]; ok {
			view.Inventory = inventory(f)
			view.InventoryStacks = materialStacks(view.Inventory)
		}
	})
	sort.Slice(view.Objects, func(i, j int) bool { return view.Objects[i].ID < view.Objects[j].ID })
	sort.Slice(view.Projects, func(i, j int) bool { return view.Projects[i].ID < view.Projects[j].ID })
	return view
}
func displayObjects(d *Durable, host string) []Toy {
	if clutter(d).HideObjects {
		return nil
	}
	var out []Toy
	for _, t := range d.Objects {
		if t.House != "" || t.Actor != "" && d.Work[t.Actor].ReturnHouse != "" && d.HouseOccupants[t.Actor] == d.Work[t.Actor].ReturnHouse {
			continue
		}
		t.OwnerLabel = ownershipLabel(d, t.Owner, nil, t.Shared)
		out = append(out, t.normal(host))
	}
	for _, p := range d.Projects {
		r := recipe(d, p.Kind)
		progress := constructionProgress(p, r)
		var wear map[string]int
		if p.Condition != nil {
			wear = copyState(p.Condition.Parts)
		}
		appearance := buildingAppearance(d, p)
		title := p.Name
		if appearance != nil {
			title = appearance.Title
		}
		out = append(out, Toy{Building: appearance, Condition: wear, HomeProject: p.Improvement != nil, ID: p.ID, Display: p.Display, Kind: p.Kind, Name: title, Host: host, Owner: p.Owner, Texture: tileTexture(p), OwnerLabel: ownershipLabel(d, p.Owner, p.Helpers, p.Shared || p.Kind == "shelter"), Shared: p.Shared || p.Kind == "shelter",
			X: p.X, Y: p.Y, State: "incorporated", Hidden: p.Hidden, Locked: p.Locked, Structure: true, IsHouse: isHouse(p), Progress: progress, Created: p.Started})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (h *Host) world(c Command) (any, error) {
	if c.Value == "desktop-hold" || c.Value == "desktop-cancel" {
		return nil, h.holdResident(c.ID, c.Value == "desktop-hold")
	}
	if c.Value == "desktop-place" {
		defer h.desktopHolds.Delete(c.ID)
	}
	if c.Value == "list" || c.Value == "" {
		return h.worldView(c.ID), nil
	}
	if c.Value == "pigment-reserves" {
		var state PigmentOverview
		h.DB.view(func(d *Durable) { state = pigmentOverview(d, c.ID) })
		return state, nil
	}
	if c.Value == "desktop-supply" {
		var status DesktopSupply
		h.DB.view(func(d *Durable) { status = desktopSupply(d, c.ID) })
		return status, nil
	}
	if c.Value == "pixel-status" {
		var status PixelStatus
		h.DB.view(func(d *Durable) { status = pixelStatus(d) })
		if status.Source == "screen" {
			status.Available = status.ScreenConsent && status.ScreenSupported && now()-h.screenCaptureSeen.Load() <= 12
		}
		return status, nil
	}
	if c.Value == "travel" {
		return h.travelInfo(c.ID), nil
	}
	if c.Value == "community" {
		return h.communityView(), nil
	}
	if c.Value == "house" {
		return h.houseView(c.Other)
	}
	if c.Value == "fragment-condition" {
		var condition FragmentCondition
		var err error
		h.DB.view(func(d *Durable) {
			item, _, _ := fragmentTarget(d, c.ID, c.Target)
			condition, err = fragmentCondition(d, item)
		})
		return condition, err
	}
	if c.Value == "cleanup-preview" {
		var v CleanupPreview
		h.DB.view(func(d *Durable) { v = cleanupSelection(d, c) })
		return v, nil
	}
	if c.Value == "inspect" && c.ID == "" {
		view := h.worldView("")
		for _, t := range view.Objects {
			if t.ID == c.Other {
				return t, nil
			}
		}
		for _, p := range view.Projects {
			if p.ID == c.Other {
				return p, nil
			}
		}
		return nil, errors.New("object is no longer here")
	}
	var result any
	e := h.DB.update(func(d *Durable) error {
		worldInit(d)
		switch c.Value {
		case "fragment-restore":
			item, f, index := fragmentTarget(d, c.ID, c.Target)
			t, err := restoreFragment(d, item, c.ID)
			if err != nil {
				return err
			}
			if index < 0 {
				d.Objects[t.ID] = t
			} else {
				f = d.Residents[f.ID]
				items := inventory(f)
				items[index] = t
				setInventory(&f, items)
				if !stateFits(d.Config, f) {
					return errors.New("restoration exceeds the familiar's state quota")
				}
				d.Residents[f.ID] = f
			}
			result = t
			return nil
		case "community-settings":
			return configureCommunity(d, c.Text)
		case "community-donate":
			return donateCommunity(d, d.Projects[c.Other], d.Objects[c.Target].normal(h.ID), c.ID)
		case "resource-profile":
			v, e := configureResources(d, c)
			result = v
			return e
		case "travel-settings":
			return configureTravel(d, c.Text)
		case "travel-personal":
			f, ok := d.Residents[c.ID]
			if !ok {
				return errAbsent
			}
			var cfg PersonalTravel
			if json.Unmarshal([]byte(c.Text), &cfg) != nil || !validTravelHosts(d, cfg.Allowed) {
				return errors.New("choose trusted destination hosts")
			}
			writePreference(&f, travelKey, cfg)
			if !stateFits(d.Config, f) {
				return errors.New("travel settings exceed resident quota")
			}
			d.Residents[f.ID] = f
			return nil
		case "gift-respond":
			return respondGift(d, c)
		case "clutter-settings":
			v, e := editableClutter(d, c.Text)
			result = v
			return e
		case "cleanup":
			v, e := cleanupObjects(d, c)
			result = v
			return e
		case "hide-world-objects":
			v := clutter(d)
			v.HideObjects = c.Reserve
			d.Clutter = &v
			return nil
		case "house-stack-split", "house-stack-merge", "house-mosaic-cancel", "house-painting-cancel", "house-art-create", "house-art-name", "house-art-exhibit", "house-art-disassemble", "house-art-put-away", "house-art-display", "house-wear", "house-wear-step", "house-improve", "house-help", "house-material", "house-cancel-improvement", "house-position", "house-label-item", "house-item-state", "house-recycle-item", "house-give-item", "house-config", "house-appearance", "house-workshop-access", "house-visit-store", "house-store", "house-take", "house-install", "house-move-item", "house-clear-history", "house-remove", "house-outside", "house-enter", "house-visit":
			v, e := houseCommand(d, c, h.ID)
			result = v
			return e
		case "pigment-reserve-recycle", "pigment-transfer", "pigment-request", "pigment-cancel", "pigment-refuse", "pigment-gift":
			return pigmentCommand(d, c)
		case "pigment-recycle":
			v, e := recyclePigment(d, c)
			result = v
			return e
		case "pixel-config":
			v, e := pixelCollectConfig(d, c.Text)
			result = v
			return e
		case "pixel-source":
			return addImagePatches(d, c)
		case "pixel-import", "pixel-generate", "pixel-screen":
			v, e := placePixel(d, c, h.ID)
			result = v
			return e
		case "pixel-transfer":
			v, e := permitPixel(d, c)
			result = v
			return e
		case "fetch-join", "fetch-leave":
			return modifyFetch(d, c)
		case "fetch":
			v, e := startFetch(d, c, h.ID)
			result = v
			return e
		case "dig-help":
			return inviteDigger(d, c)
		case "conversation":
			v, e := socialSpeech(d, c)
			result = v
			return e
		case "habitat-settings":
			v, e := habitatConfig(d, c.Text)
			result = v
			return e
		case "settings":
			cfg := worldSettings(d)
			if json.Unmarshal([]byte(c.Text), &cfg) != nil || !contains([]string{"", "balanced", "relaxed", "lively"}, cfg.Rhythm) || cfg.Limit < 1 || cfg.Limit > 128 || cfg.Discovery < 0 || cfg.Discovery > 100 || (cfg.Carry < 0 || cfg.Carry > 1) || cfg.Storage < 1 || cfg.Storage > 48 {
				return errors.New("invalid world limits; 0–1 carried objects and up to 48 stored possessions")
			}
			d.WorldSettings = &cfg
			if cfg.Paused {
				cancelFetch(d, "")
			}
			return nil
		case "pause-world", "resume-world":
			cfg := worldSettings(d)
			cfg.Paused = c.Value == "pause-world"
			d.WorldSettings = &cfg
			if cfg.Paused {
				cancelFetch(d, "")
			}
			return nil
		case "recipe":
			if _, ok := recipes[c.Name]; !ok {
				return errors.New("unknown project recipe")
			}
			for _, p := range d.Projects {
				if p.Kind == c.Name && p.Finished == 0 {
					return errors.New("finish active projects before changing their recipe")
				}
			}
			var r Recipe
			if json.Unmarshal([]byte(c.Text), &r) != nil || strings.TrimSpace(r.Name) == "" || len(r.Name) > 64 || len(r.Stages) < 1 || len(r.Stages) > 6 {
				return errors.New("invalid recipe")
			}
			r.Workshop = recipes[c.Name].Workshop
			for _, stage := range r.Stages {
				if len(stage.Name) == 0 || len(stage.Name) > 48 || len(stage.Materials) == 0 || len(stage.Materials) > 8 {
					return errors.New("invalid recipe stage")
				}
				for k, n := range stage.Materials {
					if materials[k] == "" || n < 1 || n > 8 {
						return errors.New("unsupported material or quantity")
					}
				}
			}
			if d.Recipes == nil {
				d.Recipes = map[string]Recipe{}
			}
			d.Recipes[c.Name] = r
			return nil
		case "clear":
			if c.Text != "clear virtual workspace" {
				return errors.New("confirm storing all loose virtual objects")
			}
			v := cleanupSelection(d, Command{Name: "all"})
			for _, key := range v.IDs {
				t := d.Objects[key].normal(h.ID)
				if !canStore(d, "", t) {
					continue
				}
				t.State = "stored"
				d.Objects[key] = t
			}
			return nil
		case "place", "move", "desktop-move", "lock", "unlock", "hide", "show", "store", "restore", "remove", "recycle", "favourite", "pin", "unpin":
			v, e := editWorld(d, h.ID, c)
			result = v
			return e
		}
		f, ok := d.Residents[c.ID]
		if !ok {
			return errAbsent
		}
		l := f.life()
		p, project := d.Projects[c.Other]
		var err error
		switch c.Value {
		case "offer-toy":
			if d.Work[f.ID].Kind != "" || l.Session != "" {
				return errors.New("the familiar is busy")
			}
			if !canCreateObject(d, "ball") {
				return errors.New("there is no room for another toy")
			}
			at := d.Positions[f.ID]
			worldInit(d)
			t := Toy{ID: id(), Kind: "ball", Owner: f.ID, X: min(995, at[0]+24), Y: at[1], Created: now()}.normal(h.ID)
			d.Objects[t.ID] = t
			chooseActivity(&f, &l, "playing", "play with my new ball", "The owner offered me a toy.", 30)
			l.Toy = t.ID
			result = t
		case "eat", "feed", "share-food", "dig", "bury", "retrieve":
			result, err = ownerHabitat(d, &f, &l, c, h.ID)
		case "pixel-request":
			err = requestPixelWork(d, &f, &l, true)
		case "visit-neighbour":
			err = startVisit(d, &f, &l, p, c.Target)
		case "gift-offer":
			result, err = offerGift(d, &f, &l, c, h.ID)
		case "desktop-place":
			if e := placeResident(d, &f, c); e != nil {
				return e
			}
		case "build":
			if !posValid(c.X, c.Y) {
				return errors.New("invalid project position")
			}
			if !projectRoom(d) {
				return fmt.Errorf("structure limit reached (%d/%d)", len(d.Projects), worldSettings(d).Limit)
			}
			k := c.Name
			if k == "mosaic" {
				return errors.New("assemble mosaics in the household artwork gallery")
			}
			r := recipe(d, k)
			if len(r.Stages) == 0 {
				return errors.New("choose a known project")
			}
			if communal(Project{Kind: k}) {
				if err := communalLimitError(d, k); err != nil {
					return err
				}
			}
			var bench Project
			if r.Workshop {
				bench = benchFor(d, f, c.Target)
				if bench.ID == "" {
					return errors.New("an accessible completed workbench is needed")
				}
				c.X, c.Y = bench.X, bench.Y
			}
			p = Project{ID: id(), Kind: k, Name: r.Name, Host: h.ID, Owner: f.ID, Shared: communal(Project{Kind: k}), X: c.X, Y: c.Y, Display: bench.Display, Workshop: bench.ID, Started: now(), Used: map[string]int{}}

			initializeBuilding(d, &p, f)
			d.Projects[p.ID] = p
			if restingPlace(k) {
				f.Preferences["den-project/"+h.ID] = []string{p.ID}
			}
			f.Schedule.Next = now()
			result = p
		case "invite", "pause", "resume", "cancel":
			if !project || p.Owner != f.ID || p.Finished != 0 {
				return errors.New("select an unfinished project owned by this familiar")
			}
			if c.Value == "invite" {
				helpers, err := inviteHelpers(d, p, c, false)
				if err != nil {
					return err
				}
				p.Helpers = helpers
			} else if c.Value == "cancel" {
				if c.Text != "cancel project" {
					return errors.New("confirm cancelling the project")
				}
				interruptProject(d, p.ID)
				delete(d.Projects, p.ID)
				return nil
			} else {
				p.Paused = c.Value == "pause"
				if p.Paused {
					interruptProject(d, p.ID)
				} else {
					f.Schedule.Next = now()
				}
			}
			d.Projects[p.ID] = p
			return nil
		case "inspect", "collect", "carry":
			t := d.Objects[c.Other].normal(h.ID)
			if _, busy := d.Work[f.ID]; busy {
				return errors.New("this familiar is already handling an object")
			}
			err = beginWork(d, &f, &l, t, "", c.Value)
		case "suggest":
			if _, working := d.Work[f.ID]; working {
				interruptWork(d, f.ID)
			}
			chooseActivity(&f, &l, "exploring", "look for useful materials", "The owner suggested gathering supplies.", 24)
		case "drop", "stow", "carry-to":
			work, ok := d.Work[f.ID]
			t, exists := d.Objects[work.Object]
			if !ok || !exists || t.State != "carried" {
				return errors.New("this familiar is not carrying an object")
			}
			if c.Value == "carry-to" {
				if !posValid(c.X, c.Y) {
					return errors.New("invalid carrying destination")
				}
				work.ToX, work.ToY, work.Phase, work.Kind = c.X, c.Y, "transport", "manual"
				d.Work[f.ID] = work
				taskActivity(&f, &l, "carrying", "move "+t.Name, "I am taking this object where you asked.")
				break
			}
			if c.Value == "stow" {
				err = storePossession(d, &f, t)
			} else {
				interruptWork(d, f.ID)
			}
			if err == nil {
				chooseActivity(&f, &l, "sitting", "set down my find", "I have finished carrying my find.", 8)
			}
		case "give", "gift", "take":
			err = transferObject(d, h.ID, &f, c)
		case "rest-den":
			if !project || !hasRestSpace(d, p, f.ID) {
				return errors.New("choose an available resting place")
			}
			chooseActivity(&f, &l, "settling", "reach my sleeping spot", "I am heading to my familiar den.", 15)
			l.Toy = p.ID
			f.Preferences["den-project/"+h.ID] = []string{p.ID}
		case "share-rest":
			if !project || p.Owner != f.ID || !(restingPlace(p.Kind) || p.Kind == "workbench") {
				return errors.New("select an owned resting place")
			}
			p.Shared = c.Reserve
			d.Projects[p.ID] = p
		default:
			return errors.New("unknown world action")
		}
		if err != nil {
			if c.Value == "pixel-request" {
				// Retain the diagnostic even when a manual request could not start.
				result = pixelStatus(d)
				return nil
			}
			return err
		}
		if c.Value == "pixel-request" {
			result = pixelStatus(d)
		}
		f.setLife(l)
		if !stateFits(d.Config, f) {
			return errors.New("possession would exceed resident storage quota")
		}
		d.Residents[f.ID] = f
		return nil
	})
	if e == nil && c.Value == "gift-respond" && c.Reserve {
		h.backgroundObservation(c.ID)
	}
	return result, e
}

func editWorld(d *Durable, host string, c Command) (any, error) {
	if p, ok := d.Projects[c.Other]; ok {
		switch c.Value {
		case "move", "desktop-move":
			if p.Locked || !posValid(c.X, c.Y) {
				return nil, errors.New("structure is locked or position invalid")
			}
			display, e := moveDisplay(c, p.Display)
			if e != nil {
				return nil, e
			}
			if p.X == c.X && p.Y == c.Y && p.Display == display {
				return p, nil
			}
			p.X, p.Y, p.Display = c.X, c.Y, display
			retargetProject(d, p)
			noticeRestMoved(d, p, false)
			noteRelocation(d, p.Owner, p.ID, p.Name)
		case "hide", "show":
			p.Hidden = c.Value == "hide"
			if p.Hidden {
				noticeRestMoved(d, p, true)
			}
		case "lock", "unlock":
			p.Locked = c.Value == "lock"
		case "remove":
			if p.Locked || c.Text != "remove virtual object" || p.Finished == 0 || houseHasContents(d, p.ID) {
				return nil, errors.New("unlock and confirm removal, or cancel the unfinished project")
			}
			noticeRestMoved(d, p, true)
			delete(d.Projects, p.ID)
			return nil, nil
		case "store", "restore":
			p.Hidden = c.Value == "store"
			if p.Hidden {
				noticeRestMoved(d, p, true)
			}
		default:
			return nil, errors.New("unsupported structure operation")
		}
		d.Projects[p.ID] = p
		return p, nil
	}
	var t Toy
	if c.Value == "place" {
		if materials[c.Name] == "" || c.Name == "pixel" || c.Name == "painting" {
			return nil, errors.New("choose a supported object")
		}
		if err := looseCapacity(d, c.Name, ""); err != nil {
			return nil, err
		}
		t = Toy{ID: id(), Kind: c.Name, Created: now()}.normal(host)
	} else {
		t = d.Objects[c.Other].normal(host)
		if t.ID == "" {
			return nil, errors.New("object is no longer here")
		}
		if t.House != "" && !contains([]string{"favourite", "lock", "unlock", "remove"}, c.Value) {
			return nil, errors.New("use the house inventory to manage this item")
		}
		if t.ReservedFor != "" || t.SupplyFor != "" {
			return nil, errors.New("this item is allocated to a construction or improvement project")
		}
		if t.State == "buried" && c.Value != "remove" {
			return nil, errors.New("retrieve buried objects before changing them")
		}
		if t.Actor != "" && c.Value == "remove" && c.Reserve && !t.Locked {
			cancelObjectTask(d, t)
			t = d.Objects[t.ID].normal(host)
		}
		if t.Actor != "" {
			w := d.Work[t.Actor]
			if (c.Value != "move" && c.Value != "desktop-move") || t.State != "reserved" || w.Object != t.ID || w.Phase != "approach" {
				return nil, errors.New("a familiar is using this object")
			}
		}
	}
	switch c.Value {
	case "place", "move", "desktop-move":
		if t.Locked || !posValid(c.X, c.Y) {
			return nil, errors.New("object is locked or position invalid")
		}
		display, e := moveDisplay(c, t.Display)
		if e != nil {
			return nil, e
		}
		if c.Value != "place" && (t.X != c.X || t.Y != c.Y || t.Display != display) {
			noteRelocation(d, t.Owner, t.ID, t.Name)
			if t.Actor != "" {
				w := d.Work[t.Actor]
				w.ToX, w.ToY = c.X, c.Y
				d.Work[t.Actor] = w
				if t.Actor != t.Owner {
					noteRelocation(d, t.Actor, t.ID, t.Name)
				}
			}
		}
		t.X, t.Y, t.Display, t.Moved = c.X, c.Y, display, now()
	case "lock", "unlock":
		t.Locked = c.Value == "lock"
	case "favourite":
		t.Favourite = c.Reserve
	case "pin", "unpin":
		t.Pinned = c.Value == "pin"
	case "hide", "show":
		t.Hidden = c.Value == "hide"
	case "store", "restore":
		if fragmentDisplayed(d, t.ID) {
			return nil, errors.New("disassemble the artwork before moving a fragment")
		}
		if t.Locked {
			return nil, errors.New("object is locked")
		}
		if c.Value == "store" {
			if isLoose(t) && !canStore(d, "", t) {
				return nil, errors.New("household storage is full")
			}
			t.State = "stored"
		} else {
			if err := looseCapacity(d, t.Kind, t.ID); err != nil {
				return nil, err
			}
			t.State, t.House = "available", ""
		}
	case "recycle":
		if protectedObject(d, t) || c.Text != "recycle virtual object" {
			return nil, errors.New("only ordinary loose objects can be recycled")
		}
		delete(d.Objects, t.ID)
		return nil, nil
	case "remove":
		if fragmentDisplayed(d, t.ID) {
			return nil, errors.New("disassemble the artwork before moving a fragment")
		}
		if len(contentsOf(d, t.ID)) > 0 {
			return nil, errors.New("empty this container first")
		}
		if t.Locked || (!c.Reserve && protectedObject(d, t)) || c.Text != "remove virtual object" {
			return nil, errors.New("unlock and confirm removal of the virtual object")
		}
		delete(d.Objects, t.ID)
		return nil, nil
	}
	d.Objects[t.ID] = t
	return t, nil
}

func beginWork(d *Durable, f *Familiar, l *Life, t Toy, project, kind string) error {
	if kind != "inspect" && kind != "eat" && worldSettings(d).Carry == 0 {
		return errors.New("carrying is disabled on this host")
	}
	if fragmentDisplayed(d, t.ID) || t.ID == "" || (t.ReservedFor != "" && !(kind == mosaicDelivery && mosaicWorkAllowed(d, d.Projects[project], t))) || t.SupplyFor != "" && t.SupplyFor != project || t.Locked || t.Hidden || t.Actor != "" || (t.Owner != "" && t.Owner != f.ID && !(kind == "eat" && t.Shared)) ||
		(t.State != "available" && t.State != "stored") {
		return errors.New("object is not available to this familiar")
	}
	if l.Partner != "" {
		releasePartner(d, f.ID, l.Partner, l.Session)
	}
	returnHouse, returnState := t.House, t.State
	if returnHouse != "" && !houseAccess(d.Projects[returnHouse], f.ID) &&
		!(kind == "eat" && t.Shared && d.HouseOccupants[f.ID] == returnHouse && canVisit(d, *f, d.Projects[returnHouse]) == nil) {
		return errors.New("object belongs to another household")
	}
	if returnHouse != "" {
		p := d.Projects[returnHouse]
		t.X, t.Y, t.Display = p.X, p.Y, p.Display
		logHouse(d, returnHouse, f.ID, "retrieved", t.Name)
	}
	t.Actor, t.State, t.House, t.Touched = f.ID, "reserved", "", now()
	d.Objects[t.ID] = t
	from := d.Positions[f.ID]
	if d.Work == nil {
		d.Work = map[string]Work{}
	}
	d.Work[f.ID] = Work{Object: t.ID, Project: project, Kind: kind, Phase: "approach", ReturnHouse: returnHouse, ReturnState: returnState, X: from[0], Y: from[1], ToX: t.X, ToY: t.Y}
	chooseActivity(f, l, "collecting", "approach "+t.Name, "I am approaching a reserved virtual object.", 3)
	return nil
}
func interruptWork(d *Durable, fid string) {
	w, ok := d.Work[fid]
	if !ok {
		return
	}
	if t, ok := d.Objects[w.Object]; ok && t.Actor == fid {
		if t.State == "carried" {
			t.X, t.Y = w.X, w.Y
		}
		if t.Flight != nil {
			t.X, t.Y = t.Flight.Position(float64(now()))
			t.Flight = nil
		}
		t.Actor, t.State = "", "available"
		if w.ReturnHouse == "" && w.ReturnState == "stored" {
			t.State = "stored"
		}
		if w.ReturnHouse != "" {
			if p, ok := d.Projects[w.ReturnHouse]; ok {
				t.State, t.House, t.X, t.Y = w.ReturnState, p.ID, p.X, p.Y
			}
		}
		d.Objects[t.ID] = t
	}
	delete(d.Work, fid)
}
func interruptProject(d *Durable, pid string) {
	for fid, w := range d.Work {
		if w.Project == pid {
			interruptWork(d, fid)
		}
	}
}
func storePossession(d *Durable, f *Familiar, t Toy) error {
	if fragmentDisplayed(d, t.ID) {
		return errors.New("disassemble the artwork before moving a fragment")
	}
	if t.Kind == "pixel" && !t.PixelPortable {
		return errors.New("allow this fragment in portable inventory first; it stays on this host by default")
	}
	items := inventory(*f)
	candidate := t
	candidate.State, candidate.Actor, candidate.Owner, candidate.House, candidate.Stack, candidate.Interior = "stored", "", f.ID, "", "", nil
	if storageSlots(append(items, candidate)) > worldSettings(d).Storage {
		return errors.New("personal inventory is full")
	}
	for _, i := range items {
		if i.ID == t.ID {
			return errors.New("object already belongs to this inventory")
		}
	}
	t.Owner, t.Host, t.State, t.Actor, t.Shared = f.ID, "", "stored", "", false
	t.House, t.Display, t.Stack, t.Interior = "", "", "", nil
	t.Hidden, t.Locked = false, false
	setInventory(f, append(items, t))
	if !stateFits(d.Config, *f) {
		return errors.New("personal inventory exceeds this resident's storage quota")
	}
	delete(d.Objects, t.ID)
	delete(d.Work, f.ID)
	return nil
}
func transferObject(d *Durable, host string, f *Familiar, c Command) error {
	if c.Value == "give" {
		t := d.Objects[c.Other].normal(host)
		if t.ID == "" || t.ReservedFor != "" || t.SupplyFor != "" || t.Actor != "" || t.Locked || t.House != "" && (t.State != "stored" || !houseAccess(d.Projects[t.House], f.ID)) || t.State == "buried" || (t.Owner != "" && t.Owner != f.ID) {
			return errors.New("object is unavailable")
		}
		if e := storePossession(d, f, t); e != nil {
			return e
		}
		if t.House != "" {
			logHouse(d, t.House, f.ID, "retrieved", t.Name)
		}
		return nil
	}
	items := inventory(*f)
	for i, t := range items {
		if t.ID != c.Other {
			continue
		}
		if c.Value == "gift" {
			if _, exists := d.Objects[t.ID]; exists || !looseRoom(d, t.Kind, "") {
				return errors.New("There is no room to stage this gift in the habitat.")
			}
			at, display := residentLocation(d, f.ID)
			t.Host, t.State, t.Display, t.X, t.Y = host, "available", display, at[0], at[1]
			d.Objects[t.ID] = t
			l := f.life()
			if _, err := offerGift(d, f, &l, Command{Other: t.ID, Target: c.Target}, host); err != nil {
				return err
			}
			f.setLife(l)
		} else {
			if !canCreateObject(d, t.Kind) || !posValid(c.X, c.Y) {
				return errors.New("world limit or invalid position")
			}
			if _, ok := d.Objects[t.ID]; ok {
				return errors.New("object is already in the world")
			}
			t.Host, t.State, t.X, t.Y = host, "available", c.X, c.Y
			d.Objects[t.ID] = t
		}
		setInventory(f, append(items[:i], items[i+1:]...))
		return nil
	}
	return fmt.Errorf("object is not in this familiar's inventory")
}
