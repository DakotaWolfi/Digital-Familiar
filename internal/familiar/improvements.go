package familiar

import (
	"encoding/json"
	"errors"
	"sort"
	"time"
)

type WearSettings struct{ Speed, Minimum int }
type HouseCondition struct {
	Level    int
	Parts    map[string]int
	Use      int      `json:",omitempty"`
	Features []string `json:",omitempty"`
}
type HouseImprovement struct {
	Goal                  string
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
	"shelves": {"wood": 2}, "sleeping area": {"cloth": 1, "cushion": 1}, "workshop area": {"wood": 1, "metal": 1}, "lighting": {"component": 1, "crystal": 1},
}

func condition(p Project) HouseCondition {
	if p.Condition != nil && len(p.Condition.Parts) > 0 {
		return *p.Condition
	}
	parts := map[string]int{}
	for _, k := range houseParts {
		if k != "equipment" || p.Kind == "workbench" {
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
	if d.Wear != nil {
		return *d.Wear
	}
	return WearSettings{Speed: 1, Minimum: 45}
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
		step := max(1, int(elapsed)*2-(c.Level-1))
		for k, v := range c.Parts {
			effort := step
			if k == "entrance" || k == "floor" || k == "equipment" {
				effort = min(2, c.Use)
			}
			if k == "roof" && contains(c.Features, "shelves") {
				effort = max(1, effort-1)
			}
			c.Parts[k] = min(v, max(cfg.Minimum, v-effort))
		}
		c.Use = 0
		p.Condition = &c
		d.Projects[id] = p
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
	for _, name := range []string{"shelves", "sleeping area", "workshop area", "lighting"} {
		if !contains(c.Features, name) {
			v = append(v, HousePlan{name, furnishingPlans[name]})
		}
	}
	return v
}
func startImprovement(d *Durable, p Project, goal string) error {
	if p.Improvement != nil {
		return errors.New("this house already has an active improvement")
	}
	for _, v := range plansFor(p) {
		if v.Name == goal {
			p.Improvement = &HouseImprovement{Goal: goal, Need: copyState(v.Materials)}
			d.Projects[p.ID] = p
			logHouse(d, p.ID, p.Owner, "planned maintenance", goal)
			return nil
		}
	}
	return errors.New("choose an available house improvement")
}
func improvementAccess(p Project, f string) bool {
	return houseAccess(p, f) || p.Improvement != nil && contains(p.Improvement.Helpers, f) && houseSettings(p).Visitors == "local"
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
		d.Wear = &v
	case "house-wear-step":
		if wearSettings(d).Speed != 1200 || worldSettings(d).Paused {
			return nil, errors.New("enable accelerated testing and resume the simulation first")
		}
		advanceHouseWear(d, 15*time.Second)
	case "house-improve":
		if d.Residents[p.Owner].ID == "" {
			return nil, errors.New("the house owner must be local")
		}
		return nil, startImprovement(d, p, c.Name)
	case "house-help":
		if p.Improvement == nil || d.Residents[c.Target].ID == "" || c.Target == p.Owner || !houseAccess(p, c.Target) && houseSettings(p).Visitors != "local" {
			return nil, errors.New("choose an eligible local helper")
		}
		if !contains(p.Improvement.Helpers, c.Target) {
			p.Improvement.Helpers = append(p.Improvement.Helpers, c.Target)
		}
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
		p.Improvement = nil
		d.Projects[p.ID] = p
	}
	return nil, nil
}
func startMaterial(d *Durable, p Project, f *Familiar, t Toy, explicit bool) error {
	if p.Improvement == nil || remainingImprovement(d, p)[t.Kind] <= 0 || !eligibleHomeMaterial(d, t, f.ID) || len(contentsOf(d, t.ID)) > 0 {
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
	var ids []string
	for id, p := range d.Projects {
		if isHouse(p) && !p.Hidden && improvementAccess(p, f.ID) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := d.Projects[id]
		if p.Improvement == nil {
			if !worldSettings(d).Autonomous || p.Owner != f.ID || l.Cooldown["house inspection"] > now() {
				continue
			}
			delay := int64(180)
			if character(*f, "tidy", "organised", "technical", "engineer", "ordentlich", "technisch") {
				delay = 90
			}
			l.Cooldown["house inspection"] = now() + delay
			c := condition(p)
			worst, score := "", 76
			for _, k := range houseParts {
				if v, ok := c.Parts[k]; ok && v < score {
					score, worst = v, k
				}
			}
			if worst == "" {
				busy := false
				for _, q := range d.Projects {
					if q.Owner == f.ID && q.Finished == 0 && !q.Paused {
						busy = true
						break
					}
				}
				if busy {
					continue
				}
				for _, plan := range plansFor(p) {
					if plan.Name != "expand" && furnishingPlans[plan.Name] == nil {
						continue
					}
					if plan.Name == "expand" && (conditionPercent(c) < 85 || c.Use == 0) {
						continue
					}
					if plan.Name == "lighting" && !character(*f, "technical", "engineer", "curious", "technisch", "neugierig") {
						continue
					}
					if hasImprovementMaterials(d, p, f.ID, plan.Materials) {
						worst = plan.Name
						break
					}
				}
			}
			if worst == "" || startImprovement(d, p, worst) != nil {
				continue
			}
			p = d.Projects[id]
			taskActivity(f, l, "inspecting object", "inspect "+p.Name, "I noticed something to improve in my house.")
			return true
		}
		need := remainingImprovement(d, p)
		complete := true
		var missing []string
		for k, n := range need {
			if n > 0 {
				complete = false
				missing = append(missing, k)
			}
		}
		if complete {
			if f.ID != p.Owner {
				continue
			}
			at := d.Positions[f.ID]
			if d.HouseOccupants[f.ID] != id {
				leaveHouse(d, f.ID)
				d.Work[f.ID] = Work{Project: id, Kind: "home improvement", Phase: "site", X: at[0], Y: at[1], ToX: p.X, ToY: p.Y}
				taskActivity(f, l, "collecting", "return to "+p.Name, "I am heading home to work on the house.")
				return true
			}
			d.Work[f.ID] = Work{Project: id, Kind: "home improvement", Phase: "repair"}
			taskActivity(f, l, "building", "repair "+p.Name, "I brought the materials for the repair.")
			return true
		}
		for _, w := range d.Work {
			if w.Kind == "home improvement" && w.Project == id {
				need[d.Objects[w.Object].Kind]--
			}
		}
		var items []Toy
		for _, t := range d.Objects {
			if need[t.Kind] > 0 && eligibleHomeMaterial(d, t, f.ID) {
				items = append(items, t)
			}
		}
		sort.Slice(items, func(i, j int) bool {
			if (items[i].House == id) != (items[j].House == id) {
				return items[i].House == id
			}
			return items[i].ID < items[j].ID
		})
		for _, t := range items {
			if startMaterial(d, p, f, t, false) == nil {
				*l = f.life()
				return true
			}
		}
		if worldSettings(d).Autonomous && f.ID == p.Owner && l.Cooldown["house supply"] <= now() && !hasImprovementMaterials(d, p, f.ID, p.Improvement.Need) {
			l.Cooldown["house supply"] = now() + 20
			sort.Strings(missing)
			if discover(d, f, host, d.Config.Role, missing) {
				taskActivity(f, l, "exploring", "find repair materials", "I found a supply for my house.")
				return true
			}
		}
	}
	return false
}
func eligibleHomeMaterial(d *Durable, t Toy, f string) bool {
	return t.ReservedFor == "" && !t.Favourite && !t.Hidden && !t.Locked && t.Actor == "" && (t.Owner == "" || t.Owner == f) &&
		(t.State == "available" || t.State == "stored" && (t.House == "" || houseAccess(d.Projects[t.House], f)))
}
func hasImprovementMaterials(d *Durable, p Project, f string, need map[string]int) bool {
	have := map[string]int{}
	for _, t := range d.Objects {
		if eligibleHomeMaterial(d, t, f) || t.ReservedFor == p.ID {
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
			if enterHouse(d, *f, p) != nil {
				delete(d.Work, f.ID)
				return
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
		c := condition(p)
		a := p.Improvement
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
			if _, ok := c.Parts[a.Goal]; ok {
				c.Parts[a.Goal] = 100
			} else {
				c.Features = append(c.Features, a.Goal)
				if a.Goal == "shelves" {
					h := houseSettings(p)
					h.Storage = min(96, h.Storage+6)
					p.House = &h
				}
				if a.Goal == "workshop area" {
					c.Parts["equipment"] = 100
				}
			}
		}
		furniture := ""
		switch a.Goal {
		case "shelves":
			furniture = "shelf"
		case "sleeping area":
			furniture = "cushion"
		case "workshop area":
			furniture = "bench"
		case "lighting":
			furniture = "led"
		}
		for _, id := range a.Delivered {
			if d.Objects[id].ReservedFor == p.ID {
				delete(d.Objects, id)
			}
		}
		if furniture != "" && fitsObject(d) && storedRoom(d, p.ID) {
			t := Toy{ID: id(), Kind: furniture, Owner: p.Owner, House: p.ID, State: "stored", Created: now(), CraftedBy: f.Name, X: p.X, Y: p.Y}.normal(p.Host)
			d.Objects[t.ID] = t
		}
		p.Improvement, p.Condition = nil, &c
		d.Projects[p.ID] = p
		delete(d.Work, f.ID)
		logHouse(d, p.ID, f.ID, "completed maintenance", a.Goal)
		f.remember("house maintenance", "Improved "+p.Name+": "+a.Goal+".", p.ID, "private")
		for _, id := range a.Contributors {
			peer, ok := d.Residents[id]
			if !ok || peer.ID == f.ID {
				continue
			}
			f.Relationships[id] = min(100, f.Relationships[id]+2)
			peer.Relationships[f.ID] = min(100, peer.Relationships[f.ID]+2)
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
	if need[t.Kind] <= 0 || !storedRoomReplacing(d, p.ID, w.ReturnHouse) {
		interruptWork(d, f.ID)
		return
	}
	// Keep the donated object reserved in the house until the job finishes.
	t.Actor, t.House, t.State, t.ReservedFor = "", p.ID, "stored", p.ID
	t.X, t.Y = p.X, p.Y
	if w.ReturnHouse != p.ID {
		t.Interior = nil
	}
	d.Objects[t.ID] = t
	delete(d.Work, f.ID)
	p.Improvement.Delivered = append(p.Improvement.Delivered, t.ID)
	if !contains(p.Improvement.Contributors, f.ID) {
		p.Improvement.Contributors = append(p.Improvement.Contributors, f.ID)
	}
	d.Projects[p.ID] = p
	logHouse(d, p.ID, f.ID, "contributed", t.Name)
	taskActivity(f, l, "building", "prepare the materials", "My contribution is ready.")
}
