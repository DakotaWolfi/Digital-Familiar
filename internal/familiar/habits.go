package familiar

import (
	"encoding/json"
	"errors"
	"sort"
)

type HabitatSettings struct {
	Feeding, Digging, FoodDiscovery, Particles bool
	DigInterval, BuriedLimit                   int
	Weights                                    map[string]int
}

func habitatSettings(d *Durable) HabitatSettings {
	if d.Habitat != nil {
		return *d.Habitat
	}
	return HabitatSettings{Feeding: true, Digging: true, FoodDiscovery: true, Particles: true, DigInterval: 180, BuriedLimit: 16}
}

func food(kind string) bool {
	return contains([]string{"treat", "cookie", "biscuit", "fruit", "food bowl", "moonberry"}, kind)
}
func restingPlace(kind string) bool {
	return contains([]string{"den", "bed", "pillow", "nap cushion", "nest", "blanket", "corner", "shelter"}, kind)
}
func canRest(p Project, fid string) bool {
	return p.Finished != 0 && !p.Hidden && restingPlace(p.Kind) && (p.Owner == fid || p.Shared || p.Kind == "shelter")
}
func hasRestSpace(d *Durable, p Project, fid string) bool {
	if !canRest(p, fid) {
		return false
	}
	capacity := 1
	if p.Shared || p.Kind == "shelter" {
		capacity = 2
	}
	for id, f := range d.Residents {
		if id != fid && f.life().Toy == p.ID && contains([]string{"settling", "resting", "sleeping"}, f.Schedule.Activity) {
			capacity--
		}
	}
	return capacity > 0
}
func preferredRest(d *Durable, f Familiar) (Project, bool) {
	var result Project
	for _, p := range d.Projects {
		if !hasRestSpace(d, p, f.ID) {
			continue
		}
		pref := f.Preferences["den-project/"+p.Host]
		if len(pref) > 0 && pref[0] == p.ID {
			return p, true
		}
		priority := func(v Project) int {
			return 5*condition(v).Level + min(6, livingRestUse(f, v)) + int(seedOf(f.ID+v.ID, 0)%5)
		}
		if result.ID == "" || priority(p) > priority(result) || priority(p) == priority(result) && p.ID < result.ID {
			result = p
		}
	}
	return result, result.ID != ""
}
func livingRestUse(f Familiar, p Project) int { return f.life().Habits["rest/"+p.Kind] }

func noticeRestMoved(d *Durable, p Project, removed bool) {
	if !restingPlace(p.Kind) {
		return
	}
	for k, f := range d.Residents {
		l := f.life()
		if l.Toy != p.ID || !contains([]string{"settling", "sleeping", "resting"}, f.Schedule.Activity) {
			continue
		}
		if removed {
			chooseActivity(&f, &l, "waking up", "find another resting place", "My resting place is unavailable.", 5)
		} else {
			chooseActivity(&f, &l, "settling", "reach my sleeping spot", "My resting place has moved.", 14)
			l.Toy = p.ID
		}
		f.setLife(l)
		if stateFits(d.Config, f) {
			d.Residents[k] = f
		}
	}
}
func sayEvent(f *Familiar, l *Life, en, de string, important bool) {
	m := f.mind()
	if m.Speech == "disabled" || m.Speech == "interaction" || (m.Speech == "important" && !important) {
		return
	}
	interval := m.SpeechInterval
	if interval == 0 {
		interval = 15
	}
	if int64(interval) > now()-l.Cooldown["spontaneous"] {
		return
	}
	l.Cooldown["spontaneous"] = now()
	if m.Language == "de" {
		l.speak(de)
	} else {
		l.speak(en)
	}
}
func eatFood(d *Durable, f *Familiar, l *Life, t Toy) {
	if p := d.Work[f.ID].ReturnHouse; p != "" {
		logHouse(d, p, f.ID, "ate", t.Name)
	}
	delete(d.Objects, t.ID)
	delete(d.Work, f.ID)
	l.Appetite = boundNeed(l.Appetite - 42)
	l.Energy = boundNeed(l.Energy + 5)
	if l.FoodLikes == nil {
		l.FoodLikes = map[string]int{}
	}
	l.FoodLikes[t.Kind] = min(100, l.FoodLikes[t.Kind]+1)
	f.Emotion = "happy"
	chooseActivity(f, l, "eating", "enjoy "+t.Name, "I found a virtual snack.", 10)
	f.remember("food", "Enjoyed "+t.Name, t.ID, "private")
	sayEvent(f, l, "That was tasty!", "Das war lecker!", true)
}

func ownerHabitat(d *Durable, f *Familiar, l *Life, c Command, host string) (any, error) {
	switch c.Value {
	case "eat", "feed":
		if !habitatSettings(d).Feeding {
			return nil, errors.New("feeding is disabled on this host")
		}
		if _, busy := d.Work[f.ID]; busy {
			return nil, errors.New("this familiar is already working with an object")
		}
		t := d.Objects[c.Other].normal(host)
		if c.Value == "feed" {
			if !food(c.Name) || !canCreateObject(d, c.Name) {
				return nil, errors.New("choose a food and check the world limit")
			}
			p := d.Positions[f.ID]
			t = Toy{ID: id(), Kind: c.Name, X: p[0], Y: p[1], Owner: f.ID, Created: now(), Discovered: now()}.normal(host)
		}
		if !food(t.Kind) {
			return nil, errors.New("select an available food object")
		}
		return t, beginWork(d, f, l, t, "", "eat")
	case "share-food":
		t := d.Objects[c.Other]
		if !food(t.Kind) || t.Owner != f.ID || t.Actor != "" {
			return nil, errors.New("select an owned meal")
		}
		t.Shared = c.Reserve
		d.Objects[t.ID] = t
		return t, nil
	case "dig":
		if !posValid(c.X, c.Y) {
			return nil, errors.New("choose a valid digging location")
		}
		if !beginDig(d, f, l, c.X, c.Y) {
			return nil, errors.New("digging is disabled, cooling down or familiar is busy")
		}
	case "bury", "retrieve":
		t := d.Objects[c.Other]
		if t.ID == "" || t.Locked || t.Hidden || t.Actor != "" || t.Structure {
			return nil, errors.New("select an available possession")
		}
		if c.Value == "bury" {
			if !habitatSettings(d).Digging || t.State != "available" || t.Owner != "" && t.Owner != f.ID || t.Kind == "pixel" {
				return nil, errors.New("this object cannot be buried")
			}
			count := 0
			for _, v := range d.Objects {
				if v.State == "buried" {
					count++
				}
			}
			if count >= min(habitatSettings(d).BuriedLimit, clutter(d).Buried) {
				return nil, errors.New("buried stash limit reached")
			}
			t.State, t.Owner, t.Shared = "buried", f.ID, c.Reserve
			f.remember("buried", "Buried "+t.Name, t.ID, "private")
		} else {
			if !looseRoom(d, t.Kind, t.ID) || t.State != "buried" || t.Owner != f.ID && !t.Shared {
				return nil, errors.New("this stash is private or unavailable")
			}
			t.State = "available"
			f.remember("unearthed", "Recovered "+t.Name, t.ID, "private")
		}
		d.Objects[t.ID] = t
		return t, nil
	}
	return nil, nil
}
func beginDig(d *Durable, f *Familiar, l *Life, x, y int) bool {
	cfg := habitatSettings(d)
	if !cfg.Digging || l.Cooldown["dig"] > now() || l.Energy < 24 || l.Partner != "" {
		return false
	}
	if _, busy := d.Work[f.ID]; busy {
		return false
	}
	leaveHouse(d, f.ID)
	start := d.Positions[f.ID]
	d.Work[f.ID] = Work{Phase: "dig-approach", Kind: "dig", X: start[0], Y: start[1], ToX: x, ToY: y}
	l.Cooldown["dig"] = now() + int64(cfg.DigInterval)
	chooseActivity(f, l, "exploring", "investigate an unusual patch", "I want to check the ground here.", 3)
	return true
}

var treasureWeights = map[string]int{"cookie": 9, "treat": 9, "ball": 8, "puzzle": 5, "component": 10, "board": 10, "wood": 14, "stone": 14, "metal": 9, "decoration": 4, "crystal": 5, "rare collectible": 1, "empty": 24, "stash": 14}

func digResult(d *Durable, f Familiar, x, y int) string {
	opt := habitatSettings(d)
	weights := opt.Weights
	if weights == nil {
		weights = treasureWeights
	}
	kinds := make([]string, 0, len(weights))
	for k := range weights {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	selection := make([]int, len(kinds))
	total := 0
	for i, k := range kinds {
		v := weights[k]
		if food(k) && (!opt.Feeding || !opt.FoodDiscovery) {
			v = 0
		}
		if k == "crystal" && f.mind().Species == "dragon" && v > 0 {
			v += 5
		}
		selection[i] = v
		total += v
	}
	if total == 0 {
		return "empty"
	}
	draw := int(seedOf(f.ID, f.Schedule.Steps+int64(x*1001+y)+f.life().Cooldown["dig"]) % uint32(total))
	for i, k := range kinds {
		draw -= selection[i]
		if draw < 0 {
			return k
		}
	}
	return "empty"
}
func workDig(d *Durable, f *Familiar, l *Life, w Work, host string) {
	if w.Kind == "dig-help" {
		lead, active := d.Work[w.Project]
		if !active || lead.Kind != "dig" {
			delete(d.Work, f.ID)
			chooseActivity(f, l, "thinking", "reflect on our search", "We finished looking together.", 10)
			return
		}
		if w.Phase == "dig-excavate" {
			f.Schedule.Next = now() + 3
			return
		}
	}

	switch w.Phase {
	case "dig-approach":
		var x, y bool
		w.X, x = approach(w.X, w.ToX)
		w.Y, y = approach(w.Y, w.ToY)
		d.Positions[f.ID] = [2]int{w.X, w.Y}
		if x && y {
			w.Phase = "dig-excavate"
			chooseActivity(f, l, "digging", "dig into the virtual ground", "I smelled something unusual.", 6)
		}
		d.Work[f.ID] = w
	case "dig-excavate":
		delete(d.Work, f.ID)
		kind := digResult(d, *f, w.ToX, w.ToY)
		t := Toy{}
		if kind == "stash" {
			for _, v := range d.Objects {
				if v.State == "buried" && (v.Owner == f.ID || v.Shared) && absInt(v.X-w.ToX)+absInt(v.Y-w.ToY) < 260 && (t.ID == "" || v.ID < t.ID) {
					t = v
				}
			}
			if t.ID != "" && !looseRoom(d, t.Kind, t.ID) {
				t = Toy{}
			}
			if t.ID != "" {
				t.State = "available"
				d.Objects[t.ID] = t
			}
		} else if kind != "empty" && canCreateObject(d, kind) && (w.Source != "autonomous" || usefulDigFind(d, kind)) {
			t = Toy{ID: id(), Kind: kind, X: w.ToX, Y: w.ToY, Created: now(), Discovered: now(), FoundBy: f.Name, ResourceOrigin: "digging"}.normal(host)
			d.Objects[t.ID] = t
		}
		for fid, task := range d.Work {
			if task.Kind != "dig-help" || task.Project != f.ID {
				continue
			}
			helper, ok := d.Residents[fid]
			if !ok {
				continue
			}
			f.Relationships[fid] = min(100, f.Relationships[fid]+1)
			helper.Relationships[f.ID] = min(100, helper.Relationships[f.ID]+1)
			helper.remember("treasure", "Searched together with "+f.Name, t.ID, "private")
			if stateFits(d.Config, helper) {
				d.Residents[fid] = helper
			}
		}
		l.Energy = boundNeed(l.Energy - 6)
		if t.ID == "" {
			chooseActivity(f, l, "curious", "look at the empty patch", "There was nothing buried here.", 10)
			sayEvent(f, l, "Nothing here this time.", "Hier ist diesmal nichts.", false)
		} else {
			f.remember("treasure", "Unearthed "+t.Name, t.ID, "private")
			chooseActivity(f, l, "happy", "inspect "+t.Name, "I dug up something interesting.", 12)
			sayEvent(f, l, "Look what I dug up: "+t.Name+"!", "Schau mal, ich habe etwas ausgegraben: "+german(t.Name)+"!", true)
		}
	}
}

func planMeal(d *Durable, f *Familiar, l *Life, host string) bool {
	if !habitatSettings(d).Feeding || contains([]string{"sleeping", "resting"}, f.Schedule.Activity) {
		return false
	}
	l.Appetite = boundNeed(l.Appetite + 3)
	if l.Appetite < 45 {
		return false
	}
	var best Toy
	foodScore := func(k string) int { return l.FoodLikes[k]*4 + int(seedOf(f.ID+"/food/"+k, 0)%6) }
	for _, t := range d.Objects {
		if !food(t.Kind) || t.Pinned || t.Favourite || t.Gift || t.Hidden || t.Locked || t.Actor != "" || t.ReservedFor != "" || t.SupplyFor != "" || (t.Owner != "" && t.Owner != f.ID && !t.Shared) {
			continue
		}
		inOccupiedHouse := t.State == "stored" && t.House == d.HouseOccupants[f.ID] && houseAccess(d.Projects[t.House], f.ID)
		if t.State != "available" && !inOccupiedHouse {
			continue
		}
		if best.ID == "" || foodScore(t.Kind) > foodScore(best.Kind) || foodScore(t.Kind) == foodScore(best.Kind) && t.ID < best.ID {
			best = t
		}
	}
	return best.ID != "" && beginWork(d, f, l, best.normal(host), "", "eat") == nil
}

func autoHabits(d *Durable, f *Familiar, l *Life) bool {
	cfg := habitatSettings(d)
	if f.Schedule.Activity == "settling" && l.Toy != "" {
		if p, ok := d.Projects[l.Toy]; ok && hasRestSpace(d, p, f.ID) {
			if isHouse(p) && enterHouse(d, *f, p) == nil {
				logHouse(d, p.ID, f.ID, "rested", "")
				l.Energy = boundNeed(l.Energy + benefitsFor(p, condition(p).Level).Recovery + installedBenefit(d, p.ID, "bed"))
			}
			d.Positions[f.ID] = [2]int{p.X, p.Y}
			learn(l, "rest/"+p.Kind, 1)
			chooseActivity(f, l, "sleeping", "sleep on "+p.Name, "I settled into a comfortable spot.", 80)
			l.Toy = p.ID
			return true
		}
	}
	if l.Energy < 28 && f.Schedule.Activity != "sleeping" {
		if p, ok := preferredRest(d, *f); ok {
			chooseActivity(f, l, "settling", "reach my sleeping spot", "I am heading to a comfortable spot.", 16)
			l.Toy = p.ID
			return true
		}
	}
	if !cfg.Digging || !worldSettings(d).Autonomous || f.Schedule.Activity != "exploring" {
		return false
	}
	chance := 14
	if f.mind().Species == "fox" {
		chance += 14
	}
	if f.mind().Species == "cat" {
		chance -= 5
	}
	if character(*f, "curious", "neugierig", "bold") {
		chance += 20
	}
	if character(*f, "quiet", "ruhig") {
		chance -= 8
	}
	r := seedOf(f.ID, f.Schedule.Steps)
	if int(r%100) >= chance {
		return false
	}
	if !beginDig(d, f, l, 150+int(r/100%700), 570+int(r/70000%320)) {
		return false
	}
	w := d.Work[f.ID]
	w.Source = "autonomous"
	d.Work[f.ID] = w
	return true
}

func habitatConfig(d *Durable, s string) (HabitatSettings, error) {
	var v HabitatSettings
	if json.Unmarshal([]byte(s), &v) != nil || v.DigInterval < 15 || v.DigInterval > 86400 || v.BuriedLimit < 0 || v.BuriedLimit > 64 || len(v.Weights) > 32 {
		return v, errors.New("invalid habitat limits")
	}
	for k, n := range v.Weights {
		if (k != "empty" && k != "stash" && (materials[k] == "" || k == "pixel" || k == "painting")) || n < 0 || n > 1000 {
			return v, errors.New("invalid treasure entry")
		}
	}
	d.Habitat = &v
	return v, nil
}

func inviteDigger(d *Durable, c Command) error {
	a, ok := d.Residents[c.ID]
	b, there := d.Residents[c.Other]
	w, working := d.Work[a.ID]
	if !ok || !there || a.ID == b.ID || !working || w.Kind != "dig" {
		return errors.New("choose a digging familiar and another available resident")
	}
	if _, busy := d.Work[b.ID]; busy || b.life().Partner != "" || b.life().Session != "" || b.life().Energy < 25 {
		return errors.New("the helper is busy or tired")
	}
	l := b.life()
	chooseActivity(&b, &l, "exploring", "help search the ground", "I agreed to help look for treasure.", 3)
	from := d.Positions[b.ID]
	d.Work[b.ID] = Work{Kind: "dig-help", Phase: "dig-approach", Project: a.ID, X: from[0], Y: from[1], ToX: min(1000, w.ToX+70), ToY: w.ToY}
	b.setLife(l)
	if !stateFits(d.Config, b) {
		return errors.New("helper has no state quota")
	}
	d.Residents[b.ID] = b
	return nil
}
