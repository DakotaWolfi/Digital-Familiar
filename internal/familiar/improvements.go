package familiar

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
)

type WearSettings struct {
	Speed, Minimum                       int
	Target, Preventive, Urgent, Critical int `json:",omitempty"`
}

func (w WearSettings) urgency(value int) string {
	switch {
	case value >= w.Target:
		return "Healthy"
	case value >= w.Preventive:
		return "Preventive"
	case value >= w.Urgent:
		return "High priority"
	case value >= w.Critical:
		return "Urgent"
	default:
		return "Critical"
	}
}

type HouseCondition struct {
	Level    int
	Parts    map[string]int
	Use      int      `json:",omitempty"`
	Features []string `json:",omitempty"`
}
type HouseImprovement struct {
	Goal                  string
	Lead                  string         `json:",omitempty"`
	Work                  int            `json:",omitempty"`
	Contributions         map[string]int `json:",omitempty"`
	Need                  map[string]int
	Delivered             []string
	Helpers, Contributors []string
}
type HousePlan struct {
	Name      string
	Materials map[string]int
}

var houseParts = []string{"roof", "walls", "floor", "entrance", "supports", "equipment"}
var repairPlans = map[string]map[string]int{
	"roof": {"wood": 1, "stone": 1}, "walls": {"wood": 1, "stone": 1},
	"floor": {"wood": 1}, "entrance": {"wood": 1}, "supports": {"stone": 1, "metal": 1},
	"equipment": {"component": 1, "metal": 1},
}
var levelPlans = []map[string]int{nil, {"wood": 2, "cloth": 1}, {"stone": 2, "metal": 1}, {"board": 1, "metal": 2, "crystal": 1}}
var furnishingPlans = map[string]map[string]int{
	"carpet": {"cloth": 2}, "storage chest": {"wood": 2, "metal": 1}, "decoration": {"stone": 1, "cloth": 1},
	"shelves": {"wood": 2}, "sleeping area": {"cloth": 1, "cushion": 1}, "workshop area": {"wood": 1, "metal": 1}, "lighting": {"component": 1, "crystal": 1},
}

var furnishingKinds = map[string]string{
	"shelves": "shelf", "storage chest": "chest", "sleeping area": "cushion", "workshop area": "bench",
	"lighting": "led", "carpet": "carpet", "decoration": "decoration",
}

func plannedFurniture(p Project, goal string) Toy {
	return Toy{Kind: furnishingKinds[goal], House: p.ID, State: "stored", Owner: p.Owner}
}

func condition(p Project) HouseCondition {
	if p.Condition != nil && len(p.Condition.Parts) > 0 {
		c := *p.Condition
		c.Level = min(4, max(1, c.Level))
		return c
	}
	parts := map[string]int{}
	for _, k := range houseParts {
		if k != "equipment" || p.Kind == "workbench" || p.Kind == "community workshop" {
			parts[k] = 100
		}
	}
	return HouseCondition{Level: 1, Parts: parts}
}
func conditionPercent(c HouseCondition) int {
	total := 0
	for _, v := range c.Parts {
		total += v
	}
	return total / max(1, len(c.Parts))
}
func wearSettings(d *Durable) WearSettings {
	w := WearSettings{Speed: 1, Minimum: 45}
	if d.Wear != nil {
		w = *d.Wear
	}
	if w.Target == 0 {
		w.Target = 90
	}
	if w.Preventive == 0 {
		w.Preventive = min(80, w.Target-1)
	}
	if w.Urgent == 0 {
		w.Urgent = min(65, w.Preventive-1)
	}
	if w.Critical == 0 {
		w.Critical = min(50, w.Urgent-1)
	}
	return w
}
func advanceHouseWear(d *Durable, step time.Duration) {
	cfg := wearSettings(d)
	if cfg.Speed == 0 || step <= 0 || worldSettings(d).Paused {
		return
	}
	d.WearTime += int64(step/time.Second) * int64(cfg.Speed)
	if d.WearTime < 3600 {
		return
	}
	elapsed := d.WearTime / 3600
	d.WearTime %= 3600
	for id, p := range d.Projects {
		if !isHouse(p) {
			continue
		}
		c := condition(p)
		wearRate := 1
		if cfg.Speed == 1200 {
			wearRate = 2
		}
		step := max(1, int(elapsed)*wearRate-(c.Level-1))
		for k, v := range c.Parts {
			effort := step
			if k == "entrance" || k == "floor" || k == "equipment" {
				effort = min(2, c.Use)
			}
			c.Parts[k] = min(v, max(cfg.Minimum, v-effort))
		}
		c.Use = 0
		p.Condition = &c
		d.Projects[id] = p
	}
	for id, t := range d.Objects {
		if t.House == "" || !maintainable(t) {
			continue
		}
		item := installedState(t)
		base := int(elapsed)
		if item.Durability >= 85 && base == 1 {
			item.WearRemainder++
			base = item.WearRemainder / 2
			item.WearRemainder %= 2
		}
		uses := item.Uses - item.WearUses
		item.WearUses = item.Uses
		base += min(4, max(0, uses)/3)
		item.Condition = min(item.Condition, max(cfg.Minimum, item.Condition-base))
		t.Improvement = &item
		d.Objects[id] = t
	}
}
func plansFor(p Project) []HousePlan {
	c := condition(p)
	var v []HousePlan
	for _, part := range houseParts {
		if n, ok := c.Parts[part]; ok && n < 100 {
			v = append(v, HousePlan{part, repairPlans[part]})
		}
	}
	if c.Level < 4 {
		v = append(v, HousePlan{"expand", levelPlans[c.Level]})
	}
	for _, name := range []string{"shelves", "storage chest", "sleeping area", "workshop area", "lighting", "carpet", "decoration"} {
		if !contains(c.Features, name) {
			v = append(v, HousePlan{name, furnishingPlans[name]})
		}
	}
	return v
}
func startImprovement(d *Durable, p Project, goal string) error {
	return startHouseWork(d, p, p.Owner, goal)
}
func startHouseWork(d *Durable, p Project, actor, goal string) error {
	if p.Improvement != nil {
		return errors.New("this house already has an active improvement")
	}
	for _, v := range allHousePlans(d, p) {
		if v.Name == goal {
			if goal == "lighting" && specialisedLighting(d, p, d.Residents[actor]) {
				v.Materials = map[string]int{"led chip": 1, "crystal": 1}
			}
			p.Improvement = &HouseImprovement{Goal: goal, Lead: actor, Need: copyState(v.Materials)}
			d.Projects[p.ID] = p
			logHouse(d, p.ID, actor, "planned maintenance", repairLabel(d, goal))
			return nil
		}
	}
	return errors.New("choose an available house improvement")
}
func improvementAccess(p Project, f string) bool {
	return p.Owner == f || p.Improvement != nil && (p.Improvement.Lead == f || contains(p.Improvement.Helpers, f))
}
func remainingImprovement(d *Durable, p Project) map[string]int {
	v := copyState(p.Improvement.Need)
	for _, id := range p.Improvement.Delivered {
		if t, ok := d.Objects[id]; ok && t.ReservedFor == p.ID {
			v[t.Kind]--
		}
	}
	return v
}
func improvementCommand(d *Durable, p Project, c Command) (any, error) {
	switch c.Value {
	case "house-wear":
		var v WearSettings
		if json.Unmarshal([]byte(c.Text), &v) != nil || v.Minimum < 20 || v.Minimum > 95 || v.Speed != 0 && v.Speed != 1 && v.Speed != 4 && v.Speed != 1200 {
			return nil, errors.New("invalid house wear settings")
		}
		w := wearSettings(&Durable{Wear: &v})
		if w.Target < 65 || w.Target > 99 || w.Preventive >= w.Target || w.Urgent >= w.Preventive || w.Critical >= w.Urgent || w.Critical < 10 {
			return nil, errors.New("maintenance thresholds must increase towards the target")
		}
		d.Wear = &v
	case "house-wear-step":
		if wearSettings(d).Speed != 1200 || worldSettings(d).Paused {
			return nil, errors.New("enable accelerated testing and resume the simulation first")
		}
		advanceHouseWear(d, 15*time.Second)
	case "house-improve":
		if d.Residents[p.Owner].ID != "" {
			return nil, startImprovement(d, p, c.Name)
		}
		if f := d.Residents[c.ID]; f.ID != "" && communal(p) && canMaintain(d, p, f) {
			return nil, startHouseWork(d, p, f.ID, c.Name)
		}
		return nil, errors.New("the house owner must be local")
	case "house-help":
		if p.Improvement == nil {
			return nil, errors.New("start an improvement first")
		}
		helpers, err := inviteHelpers(d, p, c, true)
		if err != nil {
			return nil, err
		}
		p.Improvement.Helpers = helpers
		d.Projects[p.ID] = p
	case "house-material":
		t := d.Objects[c.Target]
		f, ok := d.Residents[c.ID]
		if !ok || !improvementAccess(p, f.ID) || t.House != p.ID || t.Owner != f.ID && t.Owner != p.Owner {
			return nil, errors.New("select a usable material in this house")
		}
		if t.Owner != f.ID && !houseAccess(p, f.ID) {
			return nil, errors.New("this material belongs to another familiar")
		}
		return nil, startMaterial(d, p, &f, t, true)
	case "house-cancel-improvement":
		if p.Improvement == nil {
			return nil, nil
		}
		for fid, w := range d.Work {
			if w.Project == p.ID && w.Kind == "home improvement" {
				interruptWork(d, fid)
			}
		}
		for _, id := range p.Improvement.Delivered {
			if t, ok := d.Objects[id]; ok && t.ReservedFor == p.ID {
				t.ReservedFor = ""
				d.Objects[id] = t
			}
		}
		p.RepairAfter = now() + 300
		p.Improvement = nil
		d.Projects[p.ID] = p
	}
	return nil, nil
}
func startMaterial(d *Durable, p Project, f *Familiar, t Toy, explicit bool) error {
	if p.Improvement == nil || remainingImprovement(d, p)[t.Kind] <= 0 || !projectMaterial(d, t, f.ID, p.ID) || len(contentsOf(d, t.ID)) > 0 {
		return errors.New("this material is not available for the improvement")
	}
	if d.Work[f.ID].Kind != "" || f.life().Session != "" {
		return errors.New("the familiar is busy")
	}
	if t.House == "" || d.HouseOccupants[f.ID] != t.House {
		leaveHouse(d, f.ID)
	}
	l := f.life()
	if e := beginWork(d, f, &l, t, p.ID, "home improvement"); e != nil {
		return e
	}
	f.setLife(l)
	if explicit {
		d.Residents[f.ID] = *f
	}
	return nil
}

func planImprovement(d *Durable, f *Familiar, l *Life, host string) bool {
	if l.Energy < 30 || l.Session != "" || contains([]string{"resting", "sleeping", "eating"}, f.Schedule.Activity) {
		return false
	}
	var plans []maintenanceCandidate
	if len(d.Projects) == 0 {
		return false
	}
	auto := worldSettings(d).Autonomous
	cfg := wearSettings(d)
	for _, p := range d.Projects {
		if !isHouse(p) || p.Hidden {
			continue
		}
		own := p.Owner == f.ID
		access := canMaintain(d, p, *f)
		worst, value := worstRepair(d, p)
		if p.Improvement != nil && improvementAccess(p, f.ID) {
			activeValue := repairCondition(d, p, p.Improvement.Goal)
			if own && auto && p.Deferred == nil && activeValue >= 100 && value < cfg.Urgent {
				p.Deferred, p.Improvement = p.Improvement, nil
				d.Projects[p.ID] = p
			} else {
				bonus := 0
				if own {
					bonus = 18
				}
				plans = append(plans, maintenanceCandidate{p, "", cfg.Target - activeValue + bonus + 30})
				continue
			}
		}
		if p.Improvement != nil {
			a := p.Improvement
			lead := a.Lead
			if lead == "" {
				lead = p.Owner
			}
			if auto && access && d.Residents[lead].ID == "" && repairCondition(d, p, a.Goal) < 100 && len(a.Helpers) < 8 {
				a.Lead = f.ID
				d.Projects[p.ID] = p
				plans = append(plans, maintenanceCandidate{p, "", cfg.Target - value + 20})
			}
			continue
		}
		if !auto || !access || p.RepairAfter > now() {
			continue
		}
		if worst != "" && value < cfg.Target && (own || value < cfg.Preventive || communal(p)) {
			score := 2 * (cfg.Target - value)
			if own {
				score += 20
			} else {
				score += min(10, f.Relationships[p.Owner]/5)
			}
			plans = append(plans, maintenanceCandidate{p, worst, score})
		} else if own && p.Deferred != nil {
			plans = append(plans, maintenanceCandidate{p, "resume", 12})
		} else if own && l.Cooldown["house design"] <= now() {
			if goal := planHouseUpgrade(d, p, *f); goal != "" {
				plans = append(plans, maintenanceCandidate{p, goal, 5})
			}
		}
	}
	sort.Slice(plans, func(i, j int) bool {
		if plans[i].priority != plans[j].priority {
			return plans[i].priority > plans[j].priority
		}
		return plans[i].project.ID < plans[j].project.ID
	})
	for _, plan := range plans {
		p := plan.project
		switch plan.goal {
		case "resume":
			p.Improvement, p.Deferred = p.Deferred, nil
			d.Projects[p.ID] = p
		case "":
		default:
			if err := startHouseWork(d, p, f.ID, plan.goal); err != nil {
				continue
			}
			p = d.Projects[p.ID]
			taskActivity(f, l, "inspecting object", "inspect "+p.Name, "I noticed something to improve in my house.")
			return true
		}
		if workOnImprovement(d, p, f, l, host, auto) {
			return true
		}
	}
	return false
}

type maintenanceCandidate struct {
	project  Project
	goal     string
	priority int
}

func workOnImprovement(d *Durable, p Project, f *Familiar, l *Life, host string, auto bool) bool {
	a := p.Improvement
	if !repairTargetPresent(d, p, a) {
		_, _ = improvementCommand(d, p, Command{Value: "house-cancel-improvement"})
		return false
	}
	lead := a.Lead
	if lead == "" {
		lead = p.Owner
	}
	need := remainingImprovement(d, p)
	if len(missingKinds(need)) == 0 {
		if t := plannedFurniture(p, a.Goal); t.Kind != "" && canInstall(d, p, t, roomFor(t)) != nil {
			return false
		}
		if f.ID != lead {
			return false
		}
		at := d.Positions[f.ID]
		if d.HouseOccupants[f.ID] != p.ID {
			leaveHouse(d, f.ID)
			d.Work[f.ID] = Work{Project: p.ID, Kind: "home improvement", Phase: "site", X: at[0], Y: at[1], ToX: p.X, ToY: p.Y}
			taskActivity(f, l, "collecting", "return to "+p.Name, "I am heading to the repair site.")
		} else {
			d.Work[f.ID] = Work{Project: p.ID, Kind: "home improvement", Phase: "repair"}
			taskActivity(f, l, "building", "repair "+p.Name, "I brought the materials for the repair.")
		}
		return true
	}
	for _, w := range d.Work {
		if w.Kind == "home improvement" && w.Project == p.ID {
			need[d.Objects[w.Object].Kind]--
		}
	}
	var items []Toy
	for _, t := range d.Objects {
		if need[t.Kind] > 0 && projectMaterial(d, t, f.ID, p.ID) {
			items = append(items, t)
		}
	}
	looseFirst := loosePressure(d) >= 75
	sort.Slice(items, func(i, j int) bool {
		if looseFirst && (items[i].State == "available") != (items[j].State == "available") {
			return items[i].State == "available"
		}
		if (items[i].House == p.ID) != (items[j].House == p.ID) {
			return items[i].House == p.ID
		}
		return items[i].ID < items[j].ID
	})
	for _, t := range items {
		if startMaterial(d, p, f, t, false) == nil {
			*l = f.life()
			return true
		}
	}
	{
		for i, t := range inventory(*f) {
			if need[t.Kind] <= 0 || t.Pinned || t.Gift || t.Favourite || t.Locked || !looseRoom(d, t.Kind, "") {
				continue
			}
			t.X, t.Y = d.Positions[f.ID][0], d.Positions[f.ID][1]
			t.Host, t.State, t.Owner = host, "available", f.ID
			if startMaterial(d, p, f, t, false) == nil {
				items := inventory(*f)
				setInventory(f, append(items[:i], items[i+1:]...))
				*l = f.life()
				return true
			}
		}
	}
	missing := missingKinds(need)
	if auto && f.ID == lead && len(missing) > 0 {
		recruitRepairHelper(d, p, *f, need)
	}
	return false
}

func eligibleHomeMaterial(d *Durable, t Toy, f string) bool {
	return !t.Pinned && !t.Gift && !fragmentDisplayed(d, t.ID) && t.ReservedFor == "" && !t.Favourite && !t.Hidden && !t.Locked && t.Actor == "" && (t.Owner == "" || t.Owner == f) &&
		(t.State == "available" || t.State == "stored" && (t.House == "" || houseAccess(d.Projects[t.House], f)))
}
func hasImprovementMaterials(d *Durable, p Project, f string, need map[string]int) bool {
	have := map[string]int{}
	for _, t := range d.Objects {
		if projectMaterial(d, t, f, p.ID) || t.ReservedFor == p.ID {
			have[t.Kind]++
		}
	}
	for k, n := range need {
		if have[k] < n {
			return false
		}
	}
	return true
}

func tickImprovement(d *Durable, f *Familiar, l *Life, w Work) {
	p := d.Projects[w.Project]
	if p.Improvement != nil && !repairTargetPresent(d, p, p.Improvement) {
		_, _ = improvementCommand(d, p, Command{Value: "house-cancel-improvement"})
		return
	}
	if p.Improvement == nil || !improvementAccess(p, f.ID) || p.Hidden {
		interruptWork(d, f.ID)
		return
	}
	if w.Phase == "site" {
		var x, y bool
		w.X, x = approach(w.X, p.X)
		w.Y, y = approach(w.Y, p.Y)
		d.Positions[f.ID] = [2]int{w.X, w.Y}
		if x && y {
			if houseAccess(p, f.ID) && d.HouseOccupants[f.ID] != p.ID {
				_ = enterHouse(d, *f, p)
			}
			w.Phase = "repair"
			taskActivity(f, l, "building", "work on "+p.Name, "The materials are ready for the improvement.")
		}
		d.Work[f.ID] = w
		return
	}
	if w.Phase == "repair" {
		for _, n := range remainingImprovement(d, p) {
			if n > 0 {
				delete(d.Work, f.ID)
				return
			}
		}
		a := p.Improvement

		furniture := plannedFurniture(p, a.Goal)
		if furniture.Kind != "" && (len(d.Objects) >= worldObjectLimit || canInstall(d, p, furniture, roomFor(furniture)) != nil) {
			delete(d.Work, f.ID)
			return
		}
		a.Work++
		if a.Work < 3 {
			d.Projects[p.ID] = p
			taskActivity(f, l, "building", "work on "+p.Name, "The materials are ready for the improvement.")
			return
		}
		c := condition(p)
		switch a.Goal {
		case "expand":
			c.Level++
			h := houseSettings(p)
			h.Storage = min(96, h.Storage+8)
			h.Capacity = min(12, h.Capacity+1)
			p.House = &h
			if c.Level >= 3 {
				c.Parts["equipment"] = 100
			}
		default:
			if itemID, ok := strings.CutPrefix(a.Goal, "upgrade/"); ok {
				if t := d.Objects[itemID]; t.House == p.ID && maintainable(t) {
					item := installedState(t)
					item.Level = min(3, item.Level+1)
					item.Quality = min(99, item.Quality+8)
					item.Durability = min(99, item.Durability+8)
					item.Condition, item.LastMaintenance = 100, now()
					t.Improvement = &item
					d.Objects[itemID] = t
				}
			} else if itemID, ok := repairObject(a.Goal); ok {
				if t, found := d.Objects[itemID]; found && t.House == p.ID {
					item := installedState(t)
					item.Condition, item.LastMaintenance = 100, now()
					t.Improvement = &item
					d.Objects[itemID] = t
				}
			} else if _, ok := c.Parts[a.Goal]; ok {
				c.Parts[a.Goal] = 100
				d.Cycle.HouseRepairs++
			} else {
				if !contains(c.Features, a.Goal) {
					c.Features = append(c.Features, a.Goal)
				}
				if a.Goal == "workshop area" {
					c.Parts["equipment"] = 100
				}
			}
		}
		for _, id := range a.Delivered {
			if d.Objects[id].ReservedFor == p.ID {
				delete(d.Objects, id)
				d.Cycle.MaterialsUsed++
			}
		}
		if furniture.Kind != "" {
			t := Toy{ID: id(), Kind: furniture.Kind, Owner: p.Owner, House: p.ID, State: "installed", Created: now(), CraftedBy: f.Name, X: p.X, Y: p.Y}.normal(p.Host)
			t.Interior = &InteriorPlacement{Room: roomFor(t), X: 500, Y: 500}
			item := installedState(t)
			item.Creator, item.Contributors = f.ID, append([]string(nil), a.Contributors...)
			item.Quality = min(99, 68+skills(*f)["construction"]/3+2*len(a.Contributors))
			item.Durability = item.Quality
			t.Improvement = &item
			d.Objects[t.ID] = t
		}
		p.RepairAfter = now() + 30
		if repairCondition(d, p, a.Goal) >= 100 {
			l.Cooldown["house design"] = now() + 300
		}
		awardSkill(f, "construction")
		if repairObjectGoal(a.Goal) || repairPlans[a.Goal] != nil {
			awardSkill(f, "maintenance")
		}
		p.Improvement, p.Condition = nil, &c
		d.Projects[p.ID] = p
		delete(d.Work, f.ID)
		goal := repairLabel(d, a.Goal)
		logHouse(d, p.ID, f.ID, "completed maintenance", goal)
		f.remember("house maintenance", "Improved "+p.Name+": "+goal+".", p.ID, "private")
		for _, id := range a.Contributors {
			peer, ok := d.Residents[id]
			if !ok || peer.ID == f.ID {
				continue
			}
			f.Relationships[id] = min(100, f.Relationships[id]+2)
			peer.Relationships[f.ID] = min(100, peer.Relationships[f.ID]+2)
			awardSkill(&peer, "construction")
			peer.remember("house maintenance", "Helped improve "+p.Name+".", p.ID, "private")
			if stateFits(d.Config, peer) {
				d.Residents[id] = peer
			}
		}
		taskActivity(f, l, "happy", "finish the house improvement", "The house is ready again.")
		return
	}
	t := d.Objects[w.Object]
	if t.Actor != f.ID || t.ReservedFor != "" {
		interruptWork(d, f.ID)
		return
	}
	if w.Phase == "approach" {
		w.ToX, w.ToY = t.X, t.Y
	} else {
		w.ToX, w.ToY = p.X, p.Y
	}
	var x, y bool
	w.X, x = approach(w.X, w.ToX)
	w.Y, y = approach(w.Y, w.ToY)
	d.Positions[f.ID] = [2]int{w.X, w.Y}
	d.Work[f.ID] = w
	if !x || !y {
		return
	}
	if w.Phase == "approach" {
		t.State = "carried"
		d.Objects[t.ID] = t
		w.Phase, w.ToX, w.ToY = "transport", p.X, p.Y
		d.Work[f.ID] = w
		taskActivity(f, l, "carrying", "deliver "+t.Name, "I picked up material for the improvement.")
		return
	}
	need := remainingImprovement(d, p)
	if need[t.Kind] <= 0 {
		interruptWork(d, f.ID)
		return
	}
	// Keep the donated object reserved in the house until the job finishes.
	t.Actor, t.ReservedFor, t.SupplyFor, t.SupplyCache = "", p.ID, "", false
	// Delivered supplies use the project's recipe allowance until completion.
	// Keep their previous location for cancellation and overflow recovery.
	t.House, t.State = w.ReturnHouse, w.ReturnState
	if canStore(d, p.ID, t) {
		t.House, t.State = p.ID, "stored"
	}
	if t.State == "" {
		t.State = "available"
	}
	t.X, t.Y = p.X, p.Y
	if w.ReturnHouse != t.House {
		t.Interior = nil
	}
	d.Objects[t.ID] = t
	delete(d.Work, f.ID)
	p.Improvement.Delivered = append(p.Improvement.Delivered, t.ID)
	if p.Improvement.Contributions == nil {
		p.Improvement.Contributions = map[string]int{}
	}
	p.Improvement.Contributions[f.ID]++
	if !contains(p.Improvement.Contributors, f.ID) {
		p.Improvement.Contributors = append(p.Improvement.Contributors, f.ID)
	}
	d.Projects[p.ID] = p
	logHouse(d, p.ID, f.ID, "contributed", t.Name)
	taskActivity(f, l, "building", "prepare the materials", "My contribution is ready.")
}
