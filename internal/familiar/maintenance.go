package familiar

import (
	"encoding/json"
	"sort"
	"strings"
)

type InstalledImprovement struct {
	Level, Quality, Condition, Durability int
	Creator                               string
	Contributors                          []string
	Created, LastMaintenance              int64
	Uses                                  int
	WearUses, WearRemainder               int `json:",omitempty"`
}

var installedRepairs = map[string]string{
	"shelf": "wood", "chest": "wood", "bench": "metal",
	"pillow": "cloth", "cushion": "cloth", "bed": "cloth",
	"blanket": "cloth", "nap cushion": "cloth",
	"led": "component", "radio": "component", "circuit": "component",
	"sign": "component", "robot": "component", "decoration": "stone",
}

func maintainable(t Toy) bool {
	return installedRepairs[t.Kind] != "" && (t.State == "installed" || t.State == "stored")
}

func installedState(t Toy) InstalledImprovement {
	if t.Improvement != nil {
		return *t.Improvement
	}
	value := t.Durability
	if value <= 0 {
		value = 100
	}
	return InstalledImprovement{Level: 1, Quality: 75, Condition: value, Durability: 75, Created: t.Created, Creator: t.Owner}
}

func repairObject(goal string) (string, bool) {
	return strings.CutPrefix(goal, "object/")
}

func repairObjectGoal(goal string) bool {
	_, ok := repairObject(goal)
	return ok
}

func repairTargetPresent(d *Durable, p Project, a *HouseImprovement) bool {
	id, item := repairObject(a.Goal)
	if !item {
		return true
	}
	t := d.Objects[id]
	return t.House == p.ID && maintainable(t)
}

func repairLabel(d *Durable, goal string) string {
	if id, ok := repairObject(goal); ok {
		return d.Objects[id].Name
	}
	return goal
}

func repairCondition(d *Durable, p Project, goal string) int {
	if id, ok := repairObject(goal); ok {
		if t := d.Objects[id]; t.House == p.ID && maintainable(t) {
			return installedState(t).Condition
		}
	} else if n, ok := condition(p).Parts[goal]; ok {
		return n
	}
	return 100
}

func allHousePlans(d *Durable, p Project) []HousePlan {
	plans := plansFor(p)
	var improvements []HousePlan
	for _, t := range d.Objects {
		if t.House == p.ID && maintainable(t) && installedState(t).Condition < 100 {
			improvements = append(improvements, HousePlan{"object/" + t.ID, map[string]int{installedRepairs[t.Kind]: 1}})
		}
	}
	sort.Slice(improvements, func(i, j int) bool { return improvements[i].Name < improvements[j].Name })
	return append(plans, improvements...)
}

func worstRepair(d *Durable, p Project) (string, int) {
	worst, score := "", 100
	c := condition(p)
	for _, part := range houseParts {
		if value, ok := c.Parts[part]; ok && value < score {
			worst, score = part, value
		}
	}
	for _, t := range d.Objects {
		if t.House != p.ID || !maintainable(t) {
			continue
		}
		value := installedState(t).Condition
		if target := "object/" + t.ID; value < score || value == score && repairObjectGoal(worst) && target < worst {
			worst, score = target, value
		}
	}
	return worst, score
}

func canMaintain(d *Durable, p Project, f Familiar) bool {
	if p.Owner == f.ID || communal(p) {
		return true
	}
	switch houseSettings(p).Maintenance {
	case "local":
		return true
	case "friends":
		return f.Relationships[p.Owner] >= 10
	case "owner":
		return false
	default:
		return houseAccess(p, f.ID)
	}
}

func missingKinds(need map[string]int) []string {
	var missing []string
	for kind, n := range need {
		if n > 0 {
			missing = append(missing, kind)
		}
	}
	sort.Strings(missing)
	return missing
}

func recruitRepairHelper(d *Durable, p Project, f Familiar, need map[string]int) {
	a := p.Improvement
	if len(a.Helpers) >= 2 {
		return
	}
	peer := preferredFriend(d, f, func(g Familiar) bool {
		if contains(a.Helpers, g.ID) || d.Work[g.ID].Kind != "" || g.life().Energy < 35 || !canMaintain(d, p, g) {
			return false
		}
		for _, q := range d.Projects {
			if q.Owner == g.ID && isHouse(q) {
				if _, value := worstRepair(d, q); value < wearSettings(d).Urgent {
					return false
				}
			}
		}
		for _, t := range d.Objects {
			if t.Owner == g.ID && need[t.Kind] > 0 && eligibleHomeMaterial(d, t, g.ID) {
				return true
			}
		}
		return false
	})
	if peer.ID != "" {
		a.Helpers = append(a.Helpers, peer.ID)
		d.Projects[p.ID] = p
		logHouse(d, p.ID, peer.ID, "volunteered", repairLabel(d, a.Goal))
	}
}

func planHouseUpgrade(d *Durable, p Project, f Familiar) string {
	if worldSettings(d).Carry == 0 || communal(p) {
		return ""
	}
	for _, q := range d.Projects {
		if q.Owner == f.ID && q.Finished == 0 && !q.Paused {
			return ""
		}
	}
	c := condition(p)
	inside := houseSettings(p)
	stored, visits := 0, 0
	for _, t := range d.Objects {
		if t.House == p.ID && t.ReservedFor == "" {
			stored++
		}
	}
	for _, event := range inside.History {
		if event.Action == "entered" && event.Actor != f.ID {
			visits++
		}
	}
	if c.Level < 4 && (stored >= max(2, inside.Storage/2) || max(visits, inside.Visits) >= c.Level*2 || hasImprovementMaterials(d, p, f.ID, levelPlans[c.Level])) {
		return "expand"
	}
	for _, feature := range []string{"workshop area", "lighting", "sleeping area", "shelves"} {
		if contains(c.Features, feature) || !storedRoom(d, p.ID) {
			continue
		}
		switch feature {
		case "workshop area", "lighting":
			if taste(f, "engineering") < 15 {
				continue
			}
		case "sleeping area":
			if c.Use == 0 {
				continue
			}
		case "shelves":
			if stored < max(3, inside.Storage/3) {
				continue
			}
		}
		if feature == "lighting" && specialisedLighting(d, p, f) && hasImprovementMaterials(d, p, f.ID, map[string]int{"crystal": 1}) {
			return "lighting"
		}
		if hasImprovementMaterials(d, p, f.ID, furnishingPlans[feature]) {
			return feature
		}
	}
	return ""
}

func startRepairSearch(d *Durable, p Project, f *Familiar, l *Life, missing []string) bool {
	var local []string
	for _, kind := range missing {
		if !expeditionResource(kind) || resourceProfile(d).Rules[kind].Capacity > 0 {
			local = append(local, kind)
		}
	}
	if len(local) == 0 {
		return false
	}
	key := seedOf(f.ID, now())
	kind := local[key%uint32(len(local))]
	if !canCreateObject(d, kind) && repairSpaceCandidate(d, kind) == "" {
		l.Cooldown["house supply"] = now() + 45
		return false
	}
	l.Cooldown["house supply"] = now() + 20
	at := d.Positions[f.ID]
	leaveHouse(d, f.ID)
	d.Work[f.ID] = Work{Project: p.ID, Kind: "maintenance search", Phase: "dig-approach", Source: kind, X: at[0], Y: at[1], ToX: 140 + int(key%700), ToY: 310 + int(key/700%540)}
	taskActivity(f, l, "exploring", "find "+kind+" for "+p.Name, "I am looking for a material the project still needs.")
	return true
}

func repairSpaceCandidate(d *Durable, kind string) string {
	limits := clutter(d)
	group := objectCategory(kind)
	if limits.Loose == 0 || limits.cap(group) == 0 {
		return ""
	}
	var oldest Toy
	for _, t := range d.Objects {
		if t.Discovered == 0 || t.House != "" || t.Kind == kind || t.PixelSize > 0 || t.CraftedBy != "" || protectedObject(d, t) {
			continue
		}
		if !looseRoom(d, kind, t.ID) {
			continue
		}
		needed := false
		for _, p := range d.Projects {
			if (p.Improvement != nil && p.Improvement.Need[t.Kind] > 0) || (p.Deferred != nil && p.Deferred.Need[t.Kind] > 0) {
				needed = true
				break
			}
		}
		if !needed && (oldest.ID == "" || lastTouched(t) < lastTouched(oldest) || lastTouched(t) == lastTouched(oldest) && t.ID < oldest.ID) {
			oldest = t
		}
	}
	return oldest.ID
}

func tickRepairSearch(d *Durable, f *Familiar, l *Life, w Work, host string) {
	p := d.Projects[w.Project]
	if p.Improvement == nil || !improvementAccess(p, f.ID) || p.Hidden || remainingImprovement(d, p)[w.Source] <= 0 {
		delete(d.Work, f.ID)
		return
	}
	if w.Phase != "digging" {
		var x, y bool
		w.X, x = approach(w.X, w.ToX)
		w.Y, y = approach(w.Y, w.ToY)
		d.Positions[f.ID] = [2]int{w.X, w.Y}
		if x && y {
			w.Phase = "digging"
			taskActivity(f, l, "digging", "search for "+w.Source, "I am checking this spot for construction supplies.")
		}
		d.Work[f.ID] = w
		return
	}
	delete(d.Work, f.ID)
	cfg := worldSettings(d)
	if cfg.Discovery == 0 || seedOf(f.ID, now()+int64(l.Turns))%100 >= uint32(min(100, cfg.Discovery+35)) {
		taskActivity(f, l, "looking around", "check another location", "I did not find the material here.")
		return
	}
	if !canCreateObject(d, w.Source) {
		recycle := repairSpaceCandidate(d, w.Source)
		if recycle == "" {
			return
		}
		logHouse(d, p.ID, f.ID, "recycled", d.Objects[recycle].Name)
		delete(d.Objects, recycle)
	}
	var t Toy
	if expeditionResource(w.Source) {
		if !suppliesAdvertised(visitorResources(d, ""), map[string]int{w.Source: 1}) {
			return
		}
		var ok bool
		t, ok = resourceDraw(d, w.Source, [2]int{w.X, w.Y}, host, f.Name)
		if !ok {
			return
		}
	} else {
		t = Toy{ID: id(), Kind: w.Source, Discovered: now(), Created: now(), FoundBy: f.Name, X: w.X, Y: w.Y}.normal(host)
		d.Objects[t.ID] = t
	}
	f.remember("discovery", "Found "+t.Name+" for "+p.Name+".", t.ID, "private")
	if startMaterial(d, p, f, t, false) == nil {
		*l = f.life()
	}
}

const skillsKey = "digital-familiar/construction-skills/1"

func skills(f Familiar) map[string]int {
	result := map[string]int{}
	if value := f.Preferences[skillsKey]; len(value) == 1 {
		_ = json.Unmarshal([]byte(value[0]), &result)
	}
	return result
}

func awardSkill(f *Familiar, category string) {
	v := skills(*f)
	v[category] = min(100, v[category]+3)
	raw, _ := json.Marshal(v)
	f.Preferences[skillsKey] = []string{string(raw)}
}

type MaintenanceStatus struct {
	Current, Target, Materials, Progress int
	Goal, Urgency, Phase, Blocked, Lead  string
	Need, Missing                        map[string]int
	Helpers                              []string
	Contributions                        map[string]int
}

func maintenanceStatus(d *Durable, p Project) MaintenanceStatus {
	cfg := wearSettings(d)
	goal, value := worstRepair(d, p)
	v := MaintenanceStatus{Current: value, Goal: repairLabel(d, goal), Target: cfg.Target, Urgency: cfg.urgency(value)}
	a := p.Improvement
	if a == nil {
		switch {
		case value >= cfg.Target:
			v.Phase = "No repair needed"
		case !worldSettings(d).Autonomous || worldSettings(d).Paused:
			v.Blocked = "Autonomous work is paused"
		case p.RepairAfter > now():
			v.Blocked = "Waiting for the next inspection"
		default:
			v.Phase = "Awaiting a resident"
		}
		return v
	}
	v.Goal = repairLabel(d, a.Goal)
	v.Missing, v.Need = remainingImprovement(d, p), copyState(a.Need)
	v.Helpers, v.Contributions = append([]string(nil), a.Helpers...), copyState(a.Contributions)
	v.Lead = a.Lead
	if v.Lead == "" {
		v.Lead = p.Owner
	}
	total, missing := 0, 0
	for kind, n := range a.Need {
		total += n
		missing += max(0, v.Missing[kind])
	}
	v.Materials = 100 * (total - missing) / max(1, total)
	v.Progress = (70*v.Materials/100 + 10*a.Work)
	switch {
	case missing == 0 && a.Work > 0:
		v.Phase = "Building"
	case missing == 0:
		v.Phase = "Materials ready"
	default:
		v.Phase = "Gathering materials"
		for _, w := range d.Work {
			if w.Project == p.ID {
				return v
			}
		}
		switch {
		case worldSettings(d).Paused:
			v.Blocked = "Autonomous work is paused"
		case d.Residents[v.Lead].ID == "":
			v.Blocked = "Project lead is away"
		case worldSettings(d).Carry == 0:
			v.Blocked = "Carrying is disabled"
		case !hasImprovementMaterials(d, p, v.Lead, a.Need):
			v.Blocked = "Waiting for supplies"
		}
	}
	return v
}
