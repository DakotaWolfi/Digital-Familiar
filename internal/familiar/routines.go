package familiar

import (
	"fmt"
	"sort"
	"strings"
)

type PersonalGoal struct {
	Kind, Project, Host string
	Started             int64
}

func learn(l *Life, key string, amount int) {
	if l.Habits == nil {
		l.Habits = map[string]int{}
	}
	if len(l.Habits) >= 40 && l.Habits[key] == 0 {
		return
	}
	l.Habits[key] = min(16, l.Habits[key]+amount)
}
func taste(f Familiar, key string) int {
	n := 4 + int(seedOf(f.ID+"/"+key, 0)%4)
	switch key {
	case "toy/puzzle", "engineering":
		if character(f, "technical", "engineer", "technisch", "tüftel", "puzzle") {
			n += 12
		}
	case "toy/ball":
		if character(f, "play", "energet", "verspielt", "sport") {
			n += 12
		}
	case "toy/cushion", "rest", "sleep":
		if character(f, "quiet", "shy", "ruhig", "gemütlich") {
			n += 12
		}
	case "explore", "collect":
		if character(f, "curious", "neugier", "bold", "explor", "samml") {
			n += 12
		}
	case "tidy", "construction":
		if character(f, "tidy", "builder", "ordentlich", "organised", "bauen") {
			n += 10
		}
	case "social":
		if character(f, "social", "friendly", "gesellig", "freundlich") {
			n += 12
		}
		if character(f, "quiet", "shy", "ruhig") {
			n -= 3
		}
	}
	return n
}
func toyChoice(f Familiar, l Life, toys []Toy) Toy {
	var best Toy
	score := -1
	for _, t := range toys {
		if !contains([]string{"ball", "puzzle", "cushion", "component"}, t.Kind) || t.Owner != "" && t.Owner != f.ID && !t.Shared || t.Actor != "" || (t.ReservedFor != "" || t.SupplyFor != "") {
			continue
		}
		n := taste(f, "toy/"+t.Kind) + l.Habits["toy/"+t.Kind] + int(seedOf(f.ID+t.ID, f.Schedule.Steps)%4)
		if t.Owner == f.ID && t.Favourite {
			n += 12
		}
		if isPlayToy(t) {
			n -= (100 - t.normal("").Durability) / 15
		}
		if t.ID == l.Toy {
			n -= 5
		}
		if n > score || n == score && t.ID < best.ID {
			score, best = n, t
		}
	}
	return best
}
func preferredFriend(d *Durable, f Familiar, eligible func(Familiar) bool) Familiar {
	var best Familiar
	score := -1
	for _, g := range d.Residents {
		if g.ID == f.ID || !eligible(g) {
			continue
		}
		n := 3*f.Relationships[g.ID] + int(seedOf(f.ID+g.ID, f.Schedule.Steps/3)%7)
		if f.life().Partner == g.ID {
			n += 2
		}
		if n > score || n == score && g.ID < best.ID {
			score, best = n, g
		}
	}
	return best
}

func planPersonal(d *Durable, f *Familiar, l *Life, host string) bool {
	cfg := worldSettings(d)
	if !cfg.Autonomous || l.Energy < 48 || l.Session != "" || f.Schedule.Steps < 5 || l.Cooldown["personal goal"] > now() {
		return false
	}
	if g := l.Personal; g != nil && g.Host == host {
		if project, ok := d.Projects[g.Project]; ok && project.Finished == 0 {
			return false
		}
		if _, ok := d.Objects[g.Project]; ok || d.Projects[g.Project].Finished != 0 {
			f.remember("personal-project", "Finished working on "+g.Kind+".", g.Project, "private")
			learn(l, "construction", 2)
		}
		l.Personal = nil
	}
	l.Cooldown["personal goal"] = now() + int64(420+seedOf(f.ID, f.Schedule.Steps)%220)
	if !projectRoom(d) {
		return false
	}
	var own []Project
	for _, p := range d.Projects {
		if p.Owner != f.ID {
			continue
		}
		if p.Finished == 0 || p.Improvement != nil {
			return false
		}
		own = append(own, p)
	}
	sort.Slice(own, func(i, j int) bool { return own[i].ID < own[j].ID })
	kind := ""
	var goalHouse Project
	for _, p := range own {
		if isHouse(p) && p.Kind != "workbench" && !communal(p) {
			goalHouse = p
			break
		}
	}
	if goalHouse.ID == "" {
		kind = "den"
	} else if taste(*f, "engineering") >= 14 {
		bench := benchFor(d, *f, "")
		if bench.ID == "" && projectRoom(d) {
			if startImprovement(d, goalHouse, "workshop area") == nil {
				l.Personal = &PersonalGoal{Kind: "workshop area", Project: goalHouse.ID, Host: host, Started: now()}
				taskActivity(f, l, "thinking", "plan a workshop", "I want somewhere to build my inventions.")
				return true
			}
		}
		if bench.ID != "" && storedRoom(d, bench.ID, "led") {
			kind = "led"
			goalHouse = bench
		}
	} else if taste(*f, "rest") >= 14 && !contains(condition(goalHouse).Features, "sleeping area") {
		if startImprovement(d, goalHouse, "sleeping area") == nil {
			l.Personal = &PersonalGoal{"sleeping area", goalHouse.ID, host, now()}
			taskActivity(f, l, "thinking", "make a comfortable bed", "I would like a soft spot of my own.")
			return true
		}
	}
	if kind == "" {
		return false
	}
	for _, t := range d.Objects {
		if t.Owner == f.ID && t.Kind == kind {
			return false
		}
	}
	r := recipe(d, kind)
	p := Project{ID: id(), Kind: kind, Owner: f.ID, Host: host, Name: r.Name, X: 220 + int(seedOf(f.ID, 0)%560), Y: 735, Started: now(), Used: map[string]int{}}
	if r.Workshop {
		p.Workshop, p.X, p.Y, p.Display = goalHouse.ID, goalHouse.X, goalHouse.Y, goalHouse.Display
	}
	initializeBuilding(d, &p, *f)
	d.Projects[p.ID] = p
	if kind == "den" {
		f.Preferences["den-project/"+host] = []string{p.ID}
	}
	l.Personal = &PersonalGoal{Kind: kind, Project: p.ID, Host: host, Started: now()}
	taskActivity(f, l, "exploring", "collect supplies for "+r.Name, "I picked a project to work on over time.")
	return true
}

func (h *Host) offlineWorld(f Familiar, q string, de bool) string {
	type intent int
	const (
		none intent = iota
		house
		project
		favourite
	)
	i := none
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(q, p) {
				return true
			}
		}
		return false
	}
	switch {
	case has("house", "home", "condition", "roof", "haus", "dach", "wohnung"):
		i = house
	case has("project", "workshop", "repair", "building", "projekt", "werkstatt", "reparatur"):
		i = project
	case has("favourite", "favorite", "liebling", "liebst"):
		i = favourite
	}
	if i == none {
		return ""
	}
	l := f.life()
	var line string
	h.DB.view(func(d *Durable) {
		var houses []Project
		for _, p := range d.Projects {
			if p.Owner == f.ID {
				houses = append(houses, p)
			}
		}
		sort.Slice(houses, func(i, j int) bool { return houses[i].ID < houses[j].ID })
		switch i {
		case house:
			for _, p := range houses {
				if !isHouse(p) {
					continue
				}
				c := condition(p)
				variant := l.Turns % 2
				if de {
					line = []string{fmt.Sprintf("%s hat noch %d Prozent Zustand.", p.Name, conditionPercent(c)), fmt.Sprintf("Mein Zuhause %s ist auf Stufe %d und zu %d Prozent intakt.", p.Name, c.Level, conditionPercent(c))}[variant]
				} else {
					line = []string{fmt.Sprintf("%s is at %d percent condition.", p.Name, conditionPercent(c)), fmt.Sprintf("My home, %s, is level %d and %d percent sound.", p.Name, c.Level, conditionPercent(c))}[variant]
				}
				break
			}
		case project:
			for _, p := range houses {
				if p.Improvement != nil {
					if de {
						line = "Ich arbeite an " + german(p.Improvement.Goal) + " in " + p.Name + "."
					} else {
						line = "I'm working on " + p.Improvement.Goal + " at " + p.Name + "."
					}
					break
				}
				if p.Finished == 0 {
					r := recipe(d, p.Kind)
					progress := r.Name
					if p.Stage < len(r.Stages) {
						progress = r.Stages[p.Stage].Name
					}
					if de {
						line = "Mein Bauprojekt ist " + german(p.Name) + ". Als Nächstes: " + german(progress) + "."
					} else {
						line = "My project is " + p.Name + ". The next step is " + progress + "."
					}
					break
				}
			}
		case favourite:
			var t Toy
			for _, o := range d.Objects {
				if o.Owner == f.ID && o.Favourite && (t.ID == "" || o.ID < t.ID) {
					t = o
				}
			}
			if t.ID != "" {
				if de {
					line = "Mein Lieblingsstück ist " + german(t.Name) + "."
				} else {
					line = "My favourite possession is " + t.Name + "."
				}
			}
		}
	})
	if line != "" {
		return line
	}
	if i == favourite {
		best, n := "", 0
		for k, v := range l.FoodLikes {
			if v > n || v == n && k < best {
				best, n = k, v
			}
		}
		if best != "" {
			if de {
				return "Am liebsten esse ich " + german(best) + "."
			}
			return "My favourite snack is " + best + "."
		}
	}
	if de {
		return "Ich habe dazu noch nichts Eigenes gefunden."
	}
	return "I haven't found anything of my own there yet."
}
