package familiar

import (
	"sort"
)

func nearestDen(d *Durable, fid string) (Project, bool) {
	var best Project
	for _, p := range d.Projects {
		if p.Owner == fid && p.Finished > 0 && (p.Kind == "den" || p.Kind == "bed") && (best.ID == "" || p.Finished > best.Finished || p.Finished == best.Finished && p.ID < best.ID) {
			best = p
		}
	}
	return best, best.ID != ""
}
func worldScene(d *Durable, f Familiar, host string) Scene {
	s := sceneOf(f)
	s.Inside = d.HouseOccupants[f.ID]
	if e, ok := d.HouseExits[f.ID]; ok && s.Inside == "" {
		s.Exit = &e
	}
	s.DirtParticles = habitatSettings(d).Particles
	if visitorSession(s.Session) {
		at, display := residentLocation(d, f.ID)
		s.X, s.Y, s.TargetDisplay, s.HasTarget, s.Rendezvous = at[0], at[1], display, true, true
	}
	if s.Session == "" && s.Inside == "" && d.Work[f.ID].Phase == "" {
		for _, gift := range d.Work {
			if gift.Kind == "gift" && gift.Project == f.ID && contains([]string{"gift-carry", "gift-ready", "offered"}, gift.Phase) {
				at, display := residentLocation(d, f.ID)
				s.X, s.Y, s.TargetDisplay, s.HasTarget, s.Rendezvous = at[0], at[1], display, true, true
				break
			}
		}
	}
	if g, ok := d.Fetch[s.Session]; ok && g.Residents[g.Turn] != f.ID {
		t := d.Objects[g.Ball]
		if t.Flight != nil && (g.Mode == "chase" || g.Residents[g.Receiver] == f.ID) {
			s.HasTarget = true
			s.X, s.Y, s.TargetDisplay = t.Flight.To[0], t.Flight.To[1], t.Display
		}
	}
	if w, ok := d.Work[f.ID]; ok {
		s.Work = w.Project + "/" + w.Object + "/" + w.Phase
		if w.Phase == "approach" || w.Phase == "transport" || w.Phase == "site" || w.Phase == "dig-approach" || w.Phase == "pixel-approach" || (w.Phase == "gift-carry" || w.Phase == "gift-ready" || w.Phase == "offered") || w.Phase == "visit-approach" || w.Phase == "visit-pickup" || w.Kind == "fetch" && w.Phase == "return" {
			s.HasTarget = true
			s.X, s.Y = w.ToX, w.ToY
			if w.Phase == "approach" || w.Phase == "visit-pickup" {
				if t, ok := d.Objects[w.Object]; ok {
					s.X, s.Y, s.TargetDisplay = t.X, t.Y, t.Display
				}
			} else if w.Kind == "gift" {
				s.TargetDisplay, s.Rendezvous = w.Display, true
			} else if p, ok := d.Projects[w.Project]; ok {
				s.X, s.Y, s.TargetDisplay = p.X, p.Y, p.Display
			}
		}
		if t, ok := d.Objects[w.Object]; ok && t.Actor == f.ID && t.State == "carried" {
			item := t.normal(host)
			s.Carry = &item
		}
		return s
	}
	if f.Schedule.Activity == "following" {
		if point := f.life().Call; point != nil {
			s.X, s.Y, s.TargetDisplay, s.HasTarget = point.X, point.Y, point.Display, true
		}
	}
	if f.Schedule.Activity == "settling" && s.Goal == "reach my sleeping spot" {
		if p, ok := d.Projects[s.Toy]; ok && canRest(p, f.ID) {
			s.X, s.Y, s.HasTarget, s.TargetDisplay = p.X, p.Y, true, p.Display
		} else if p, ok := nearestDen(d, f.ID); ok {
			s.X, s.Y, s.HasTarget, s.TargetDisplay = p.X, p.Y, true, p.Display
		}
	}
	return s
}
func approach(x, y int) (int, bool) {
	gap := y - x
	if gap >= -105 && gap <= 105 {
		return y, true
	}
	if gap < 0 {
		return x - 105, false
	}
	return x + 105, false
}
func wantedMaterials(p Project, r Recipe) map[string]int {
	need := map[string]int{}
	if p.Stage < len(r.Stages) {
		for k, n := range r.Stages[p.Stage].Materials {
			if p.Used[k] < n {
				need[k] = n - p.Used[k]
			}
		}
	}
	return need
}
func canWork(d *Durable, fid string, p Project) bool {
	if p.Hidden || p.Workshop != "" && !houseAccess(d.Projects[p.Workshop], fid) || p.Paused || p.Finished != 0 || !(p.Owner == fid || contains(p.Helpers, fid)) {
		return false
	}
	_, active := d.Residents[p.Owner]
	return active || p.Kind == "shelter" || communal(p)
}
func taskActivity(f *Familiar, l *Life, act, goal, reason string) {
	if f.Schedule.Activity == act && l.Goal == goal {
		f.Schedule.Next = now() + 3
		return
	}
	chooseActivity(f, l, act, goal, reason, 3)
}
func discover(d *Durable, f *Familiar, host, environment string, preferred []string) bool {
	cfg := worldSettings(d)
	if cfg.Discovery == 0 || now()-d.LastDiscovery < 20 {
		return false
	}
	chance := cfg.Discovery
	if character(*f, "curious", "neugierig", "technical", "technisch", "engineer") {
		chance = min(100, chance+15)
	}
	n := seedOf(f.ID, now()/3+f.Schedule.Steps)
	if int(n%100) >= chance {
		return false
	}
	kinds := []string{"wood", "stone", "metal", "crystal", "component", "board", "decoration", "unknown", "ball", "cushion", "cloth"}
	if character(*f, "engineer", "technical", "technik") || environment == "desktop" {
		kinds = append(kinds, "component", "board", "metal")
	}
	if environment == "portable" || environment == "collar" {
		kinds = append(kinds, "wood", "stone")
	}
	kind := kinds[(n/100)%uint32(len(kinds))]
	if len(preferred) > 0 && (n/31)%4 < 3 {
		kind = preferred[(n/100)%uint32(len(preferred))]
	}
	if len(preferred) == 0 && n%7 == 0 {
		if resource := weightedResource(d, n/100); resource != "" && discoveryKind(d, resource, n) == resource {
			at := [2]int{130 + int(n%715), 310 + int(n/17%545)}
			if t, ok := resourceDraw(d, resource, at, host, f.Name); ok {
				d.LastDiscovery = now()
				d.Cycle.Discoveries++
				f.remember("discovery", "Found "+t.Name+" while exploring.", t.ID, "private")
				return true
			}
		}
	}
	if kind == "pixel" {
		return false // Fragments enter the world through the collection workflow.
	}
	kind = discoveryKind(d, kind, n)
	if kind == "" || expeditionResource(kind) || !canCreateObject(d, kind) {
		return false
	}
	t := Toy{ID: id(), Kind: kind, X: 130 + int(n%715), Y: 310 + int(n/17%545), Created: now(), Discovered: now(), FoundBy: f.Name}.normal(host)
	f.remember("discovery", "Found "+t.Name+" while exploring.", t.ID, "private")
	if !stateFits(d.Config, *f) {
		f.Memories = f.Memories[:len(f.Memories)-1]
		return false
	}
	d.Objects[t.ID] = t
	d.Cycle.Discoveries++
	d.LastDiscovery = now()
	return true
}
func applyTask(d *Durable, f *Familiar, l *Life, w Work, host string) {
	if w.Kind == "visit" {
		tickVisit(d, f, l, w)
		return
	}
	if w.Kind == "expedition search" {
		tickExpeditionSearch(d, f, l, w, host)
		return
	}
	if w.Kind == "maintenance search" {
		// Legacy searches yield to the shared supply scheduler.
		delete(d.Work, f.ID)
		return
	}
	if w.Kind == "home improvement" {
		tickImprovement(d, f, l, w)
		return
	}
	if w.Kind == "gift" {
		tickGift(d, f, l, w, host)
		return
	}
	if w.Kind == "pixel-collect" {
		collectPixelWork(d, f, l, w, host)
		return
	}
	if w.Kind == "dig" || w.Kind == "dig-help" {
		workDig(d, f, l, w, host)
		return
	}
	var t Toy
	if w.Object != "" {
		var ok bool
		t, ok = d.Objects[w.Object]
		if !ok || t.Actor != f.ID {
			delete(d.Work, f.ID)
			return
		}
	}
	p, has := d.Projects[w.Project]
	publicArtWork := w.Kind == mosaicDelivery && mosaicWorkAllowed(d, p, t) ||
		w.Kind == paintingDelivery && paintingVenue(p, f.ID) || w.Kind == pigmentDelivery && gallery(p)
	if w.Project != "" && (!has || !((w.Kind == "tidy" || w.Kind == "organise" || w.Kind == "artwork") && houseAccess(p, f.ID) || publicArtWork || w.Kind == "donate" && communal(p) && isHouse(p) && !p.Hidden || canWork(d, f.ID, p))) {
		interruptWork(d, f.ID)
		return
	}
	switch w.Phase {
	case "approach", "transport", "site":
		if w.Phase == "approach" {
			w.ToX, w.ToY = t.X, t.Y
		}
		if w.Project != "" && w.Phase != "approach" {
			w.ToX, w.ToY = p.X, p.Y
		}
		var x, y bool
		w.X, x = approach(w.X, w.ToX)
		w.Y, y = approach(w.Y, w.ToY)
		d.Positions[f.ID] = [2]int{w.X, w.Y}
		d.Work[f.ID] = w
		if t.State == "carried" {
			t.X, t.Y = w.X, w.Y
			d.Objects[t.ID] = t
		}
		if !(x && y) {
			if w.Phase == "transport" {
				taskActivity(f, l, "carrying", "carry "+t.Name, "I am transporting virtual material.")
			} else if w.Phase == "site" {
				taskActivity(f, l, "collecting", "walk to "+p.Name, "The next construction stage is ready.")
			} else {
				taskActivity(f, l, "collecting", "approach "+t.Name, "I am approaching a reserved virtual object.")
			}
			return
		}
		if w.Phase == "approach" {
			w.Phase = "inspection"
			d.Work[f.ID] = w
			t.State = "inspecting"
			d.Objects[t.ID] = t
			taskActivity(f, l, "inspecting object", "inspect "+t.Name, "I want to find out what this object is.")
			return
		}
		if w.Phase == "site" {
			w.Phase = "build"
			d.Work[f.ID] = w
			taskActivity(f, l, "building", "work on "+p.Name, "The stage materials are in place.")
			return
		}
		if w.Kind == mosaicDelivery {
			deliverMosaicTile(d, p, f, l, t)
			return
		}
		if w.Kind == paintingDelivery {
			deliverGalleryPainting(d, p, f, l, t)
			return
		}
		if w.Kind == pigmentDelivery {
			deliverGalleryPigment(d, p, f, l, t)
			return
		}
		if w.Kind == "donate" {
			t.Actor, t.State = "", "available"
			if err := donateCommunity(d, p, t, f.ID); err != nil {
				interruptWork(d, f.ID)
				return
			}
			delete(d.Work, f.ID)
			*f = d.Residents[f.ID]
			awardSkill(f, "organisation")
			taskActivity(f, l, "sitting", "deliver donation", "I left supplies for anyone who needs them.")
			return
		}
		if w.Kind == "organise" || w.Kind == "artwork" {
			finishOrganisation(d, f, l, p, t, w)
			return
		}
		if w.Kind == "tidy" {
			if !canStore(d, p.ID, storageOwner(p, t, f.ID)) {
				interruptWork(d, f.ID)
				return
			}
			t = storageOwner(p, t, f.ID)
			t.Touched = now()
			d.Objects[t.ID] = t
			delete(d.Work, f.ID)
			logHouse(d, p.ID, f.ID, "stored", t.Name)
			_ = enterHouse(d, *f, p)
			f.remember("tidied", "Brought "+t.Name+" home.", t.ID, "private")
			taskActivity(f, l, "sitting", "organise my possessions", "I put something useful in my house.")
			f.Schedule.Next = now() + 14
			return
		}
		if w.Project != "" {
			need := wantedMaterials(p, recipe(d, p.Kind))
			if need[t.Kind] > 0 && (p.Kind != "mosaic" || !mosaicHasTile(p, t.ID)) {
				if p.Used == nil {
					p.Used = map[string]int{}
				}
				p.Used[t.Kind]++
				if p.Contributions == nil {
					p.Contributions = map[string]int{}
				}
				p.Contributions[f.ID]++
				mosaicTile(&p, t)
				if !contains(p.Contributors, f.ID) {
					p.Contributors = append(p.Contributors, f.ID)
				}
				d.Projects[p.ID] = p
				if p.Workshop != "" {
					logHouse(d, p.Workshop, f.ID, "used material", t.Name)
				}
				if t.Kind == "pixel" && p.Kind == "mosaic" {
					interruptWork(d, f.ID)
				} else {
					delete(d.Objects, t.ID)
					d.Cycle.MaterialsUsed++
					delete(d.Work, f.ID)
				}
				l.Energy = boundNeed(l.Energy - 3)
				taskActivity(f, l, "inspecting object", "deliver "+t.Name, "I delivered material to "+p.Name+".")
				return
			}
			interruptWork(d, f.ID)
			return
		}
		if w.Kind == "reserve desktop material" {
			if reserveDesktopMaterial(d, f, t) != nil {
				interruptWork(d, f.ID)
			} else {
				taskActivity(f, l, "organising", "store a spare material", "The material is ready for future projects.")
			}
			return
		}
		if w.Kind == "collect" {
			old := *f
			if e := storePossession(d, f, t); e != nil {
				*f = old
				interruptWork(d, f.ID)
			} else {
				f.remember("collected", "Collected and stored "+t.Name+".", t.ID, "private")
			}
			taskActivity(f, l, "sitting", "put away my find", "I finished transporting the object.")
			return
		}
		w.Phase = "holding"
		d.Work[f.ID] = w
		taskActivity(f, l, "standing", "hold "+t.Name, "I am holding this object until it is put down.")
	case "inspection":
		if w.Kind == "eat" {
			if habitatSettings(d).Feeding {
				eatFood(d, f, l, t)
			} else {
				interruptWork(d, f.ID)
			}
			return
		}
		if t.Kind == "unknown" {
			choices := []string{"stone", "metal", "crystal", "component", "board"}
			t.Kind = choices[seedOf(t.ID, 0)%uint32(len(choices))]
			t.Name = ""
			t = t.normal(host)
			f.remember("discovery", "Identified an unknown find as "+t.Name+".", t.ID, "private")
		}
		if w.Kind == "inspect" {
			d.Objects[t.ID] = t
			interruptWork(d, f.ID)
			taskActivity(f, l, "thinking", "reflect on "+t.Name, "The object is available again.")
			return
		}
		t.State = "carried"
		t.X, t.Y = w.X, w.Y
		d.Objects[t.ID] = t
		w.Phase = "transport"
		w.ToX, w.ToY = 180, 795
		if den, ok := nearestDen(d, f.ID); ok {
			w.ToX, w.ToY = den.X, den.Y
		}
		if w.Project != "" {
			w.ToX, w.ToY = p.X, p.Y
		}
		d.Work[f.ID] = w
		taskActivity(f, l, "carrying", "carry "+t.Name, "I picked up a real virtual object.")
	case "holding":
		f.Schedule.Next = now() + 12
	case "build":
		r := recipe(d, p.Kind)
		if p.Stage >= len(r.Stages) || len(wantedMaterials(p, r)) != 0 {
			delete(d.Work, f.ID)
			return
		}
		hasStorage := p.Workshop != "" && storedRoom(d, p.Workshop, p.Kind)
		if r.Workshop && p.Stage+1 == len(r.Stages) && !hasStorage && !looseRoom(d, p.Kind, "") {
			f.Schedule.Next = now() + 30
			return
		}
		p.Work++
		if p.Work < 2 {
			d.Projects[p.ID] = p
			taskActivity(f, l, "building", "work on "+p.Name, "I am assembling "+r.Stages[p.Stage].Name+".")
			return
		}
		p.Stage++
		p.Work = 0
		p.Used = map[string]int{}
		delete(d.Work, f.ID)
		if p.Stage == len(r.Stages) {
			p.Finished = now()
			assignBuilding(&p, d.Residents[p.Owner])
			if pid := d.HouseOccupants[f.ID]; pid != "" {
				logHouse(d, pid, f.ID, "built", p.Name)
			}
			sayEvent(f, l, "I finished building "+p.Name+"!", "Ich bin fertig mit dem Bau: "+german(p.Name)+"!", true)
			if !contains(p.Contributors, f.ID) {
				p.Contributors = append(p.Contributors, f.ID)
			}
			members := append([]string{p.Owner}, p.Contributors...)
			seen := map[string]bool{}
			for _, fid := range members {
				if seen[fid] {
					continue
				}
				seen[fid] = true
				if fid == f.ID {
					awardSkill(f, "construction")
					f.remember("achievement", "Built "+p.Name+".", p.ID, "private")
					continue
				}
				if other, ok := d.Residents[fid]; ok {
					awardSkill(&other, "construction")
					if fid != f.ID {
						f.Relationships[fid] = min(100, f.Relationships[fid]+2)
						other.Relationships[f.ID] = min(100, other.Relationships[f.ID]+2)
					}
					other.remember("achievement", "Helped complete "+p.Name+".", p.ID, "private")
					if stateFits(d.Config, other) {
						d.Residents[fid] = other
					}
				}
			}
			if r.Workshop {
				delete(d.Projects, p.ID)
				t := Toy{ID: p.ID, Kind: p.Kind, Name: p.Name, Host: host, Owner: p.Owner, Created: now(), CraftedBy: f.Name, X: p.X, Y: p.Y, Display: p.Display, State: "available"}.normal(host)
				if hasStorage {
					t.House, t.State = p.Workshop, "stored"
				}
				d.Objects[p.ID] = t
				if p.Workshop != "" {
					logHouse(d, p.Workshop, f.ID, "crafted", p.Name)
				}
				taskActivity(f, l, "happy", "finish "+p.Name, "The invention is ready to use.")
				return
			}
		}
		d.Projects[p.ID] = p
		l.Energy = boundNeed(l.Energy - 5)
		taskActivity(f, l, "happy", "complete construction stage", "I finished working on "+p.Name+".")
	}
}

func planConstruction(d *Durable, f *Familiar, l *Life, host, only string) bool {
	var ids []string
	for id, p := range d.Projects {
		if (only == "" || id == only) && canWork(d, f.ID, p) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		if ownI, ownJ := d.Projects[ids[i]].Owner == f.ID, d.Projects[ids[j]].Owner == f.ID; ownI != ownJ {
			return ownI
		}
		return ids[i] < ids[j]
	})
	if len(ids) == 0 {
		return false
	}
	if l.Energy < 26 {
		l.Energy = boundNeed(l.Energy + 10)
		taskActivity(f, l, "resting", "rest before working", "I will return to the project after a break.")
		f.Schedule.Next = now() + 15
		return true
	}
	for _, id := range ids {
		p := d.Projects[id]
		r := recipe(d, p.Kind)
		need := wantedMaterials(p, r)
		busy := false
		for _, w := range d.Work {
			if w.Project != p.ID {
				continue
			}
			if w.Object == "" {
				busy = true
				break
			}
			if t, ok := d.Objects[w.Object]; ok {
				need[t.Kind]--
			}
		}
		if busy {
			continue
		}
		if communal(p) && len(need) > 0 && len(p.Contributions) == 1 && p.Contributions[f.ID] > 0 && now()-p.Started < 360 {
			partners := append([]string{p.Owner}, p.Helpers...)
			wait := false
			for _, id := range partners {
				g := d.Residents[id]
				if id != f.ID && g.ID != "" && p.Contributions[id] == 0 {
					wait = true
					break
				}
			}
			if wait {
				continue
			}
		}
		if len(need) == 0 {
			from := d.Positions[f.ID]
			d.Work[f.ID] = Work{Project: p.ID, Phase: "site", X: from[0], Y: from[1], ToX: p.X, ToY: p.Y}
			taskActivity(f, l, "collecting", "visit "+p.Name, "I am ready to assemble the next stage.")
			return true
		}
		var candidates []string
		for key, t := range d.Objects {
			if need[t.Kind] > 0 && projectMaterial(d, t, f.ID, p.ID) {
				candidates = append(candidates, key)
			}
		}
		looseFirst := loosePressure(d) >= 75
		sort.Slice(candidates, func(i, j int) bool {
			a, b := d.Objects[candidates[i]], d.Objects[candidates[j]]
			if looseFirst && (a.State == "available") != (b.State == "available") {
				return a.State == "available"
			}
			return a.ID < b.ID
		})
		for _, key := range candidates {
			if beginWork(d, f, l, d.Objects[key].normal(host), p.ID, "deliver") == nil {
				return true
			}
		}
		items := inventory(*f)
		for i, t := range items {
			if need[t.Kind] <= 0 || t.Pinned || t.Gift || t.Favourite || t.Locked || !looseRoom(d, t.Kind, "") {
				continue
			}
			t.X, t.Y = d.Positions[f.ID][0], d.Positions[f.ID][1]
			t.Host, t.State, t.Owner = host, "available", f.ID
			if beginWork(d, f, l, t, p.ID, "deliver") == nil {
				setInventory(f, append(items[:i], items[i+1:]...))
				return true
			}
		}
	}
	return false
}

func worldTick(d *Durable, f *Familiar, l *Life, host string) bool {
	if d.WorldSettings != nil && d.WorldSettings.Paused {
		return true
	}
	worldInit(d)
	if _, ok := d.Positions[f.ID]; !ok {
		d.Positions[f.ID] = [2]int{160 + int(seedOf(f.ID, 0)%700), 825}
	}
	if dialogueTick(d, f, l) {
		return true
	}
	if fetchTick(d, f, l, host) {
		return true
	}
	if work, ok := d.Work[f.ID]; ok {
		applyTask(d, f, l, work, host)
		if f.Schedule.Next <= now() {
			f.Schedule.Next = now() + 3
		}
		return true
	}
	if planExpeditionSearch(d, f, l, host) {
		return true
	}
	if personal := personalConstruction(d, f.ID); personal != "" && !urgentOwnedMaintenance(d, f.ID) && planConstruction(d, f, l, host, personal) {
		return true
	}
	if planImprovement(d, f, l, host) || planConstruction(d, f, l, host, "") || planCommunity(d, f, l, host) {
		return true
	}
	// Reserve a meal before anyone can tidy or offer the food as a gift.
	if planMeal(d, f, l, host) || planItemLifecycle(d, f, l) || organiseHouse(d, f, l) {
		return true
	}
	if pid := d.HouseOccupants[f.ID]; pid != "" && now()-l.Since >= 12 && !contains([]string{"sleeping", "resting", "eating"}, f.Schedule.Activity) {
		leaveHouse(d, f.ID)
	}
	if loosePressure(d) >= 75 && startTidy(d, f, l, host) || planDesktopRecovery(d, f, l, host) {
		return true
	}
	if socialInitiative(d, f, l, host) {
		return true
	}
	if advancePainting(d, f, l, host) || planPigmentSharing(d, f, l) || planGalleryMosaic(d, f, l, host) || planGalleryPainting(d, f, l, host) || startPixelWork(d, f, l) {
		return true
	}
	if startTidy(d, f, l, host) {
		return true
	}
	if autoHabits(d, f, l) {
		return true
	}
	cfg := worldSettings(d)
	if f.Schedule.Activity == "exploring" {
		var prefer []string
		if taste(*f, "engineering") >= 14 {
			prefer = []string{"component", "board", "metal"}
		} else if taste(*f, "collect") >= 14 {
			prefer = []string{"crystal", "decoration", "unknown"}
		}
		discovered := discover(d, f, host, d.Config.Role, prefer)
		if discovered && cfg.Autonomous && l.Energy > 38 {
			best := Toy{}
			for _, t := range d.Objects {
				if t.Created == d.LastDiscovery && (best.ID == "" || t.ID < best.ID) {
					best = t
				}
			}
			if best.ID != "" && beginWork(d, f, l, best.normal(host), "", "inspect") == nil {
				return true
			}
		}
	}
	return planCommunityDonation(d, f, l) || planPersonal(d, f, l, host)
}
