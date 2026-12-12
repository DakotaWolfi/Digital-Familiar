package familiar

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

type CommunitySettings struct {
	Autonomous bool
	Limit      int
}

type CommunityBuilding struct {
	Appearance *BuildingAppearance `json:",omitempty"`

	ID, Name, Kind, Owner       string
	Public, Finished, OwnerAway bool
	Assigned                    bool
	Occupants, Stored, Capacity int
	Level, Overall              int
	Maintenance                 MaintenanceStatus
	History                     []HouseEvent
}

type CommunityView struct {
	Settings  CommunitySettings
	Buildings []CommunityBuilding
}

func communitySettings(d *Durable) CommunitySettings {
	if d.Community != nil {
		return *d.Community
	}
	return CommunitySettings{Limit: 5}
}

func communal(p Project) bool {
	return contains([]string{"community workshop", "community warehouse", "playground", "community cafe", "community gallery"}, p.Kind)
}

func communalAvailable(d *Durable, kind string) bool {
	return communal(Project{Kind: kind}) && projectRoom(d) && communalLimitError(d, kind) == nil
}

func communalLimitError(d *Durable, kind string) error {
	count := 0
	for _, p := range d.Projects {
		if p.Kind == kind {
			return errors.New("a community building or project of this type already exists")
		}
		if communal(p) {
			count++
		}
	}
	limit := communitySettings(d).Limit
	if count >= limit {
		return fmt.Errorf("shared building limit reached (%d/%d); change it in Community settings", count, limit)
	}
	return nil
}

func (h *Host) communityView() CommunityView {
	var v CommunityView
	h.globalViewMu.RLock()
	defer h.globalViewMu.RUnlock()
	h.DB.view(func(d *Durable) {
		v.Settings = communitySettings(d)
		for _, p := range d.Projects {
			if !houseKind(p) {
				continue
			}
			b := CommunityBuilding{Appearance: buildingAppearance(d, p), ID: p.ID, Name: p.Name, Kind: p.Kind, Owner: d.Residents[p.Owner].Name, Public: communal(p), Finished: p.Finished != 0}
			b.Assigned = !b.Public && p.Kind != "workbench" && (p.Owner != "" || len(p.Helpers) != 0 && (p.Shared || p.Kind == "shelter"))
			b.OwnerAway = p.Owner != "" && b.Owner == ""
			if b.OwnerAway {
				b.Owner = p.OwnerName
			}
			if b.Finished {
				b.Level, b.Overall = condition(p).Level, conditionPercent(condition(p))
				space := houseSpace(d, p, "")
				b.Capacity, b.Stored = space.Storage, space.Stored
				b.Maintenance = maintenanceStatus(d, p)
				cfg := houseSettings(p)
				b.History = copyState(cfg.History[max(0, len(cfg.History)-6):])
				for fid, house := range d.HouseOccupants {
					if house == p.ID && d.Residents[fid].ID != "" {
						b.Occupants++
					}
				}
				for _, guest := range h.globalActivities {
					if guest.Scene.Inside == p.ID && guest.active() && !guest.Trip.Recall && guestHouseAccess(d, guest, p) == nil {
						b.Occupants++
					}
				}
			}
			v.Buildings = append(v.Buildings, b)
		}
	})
	sort.Slice(v.Buildings, func(i, j int) bool {
		return v.Buildings[i].Name < v.Buildings[j].Name || v.Buildings[i].Name == v.Buildings[j].Name && v.Buildings[i].ID < v.Buildings[j].ID
	})
	return v
}

func configureCommunity(d *Durable, text string) error {
	var cfg CommunitySettings
	if json.Unmarshal([]byte(text), &cfg) != nil || cfg.Limit < 0 || cfg.Limit > 5 {
		return errors.New("invalid community building limit")
	}
	d.Community = &cfg
	return nil
}

func urgentOwnedMaintenance(d *Durable, fid string) bool {
	for _, p := range d.Projects {
		if p.Owner == fid && isHouse(p) {
			if _, value := worstRepair(d, p); value < wearSettings(d).Preventive {
				return true
			}
		}
	}
	return false
}

func planCommunity(d *Durable, f *Familiar, l *Life, host string) bool {
	if !communitySettings(d).Autonomous || !worldSettings(d).Autonomous || len(d.Residents) < 2 || l.Energy < 48 || l.Session != "" || f.Schedule.Steps < 5 || l.Cooldown["community plan"] > now() {
		return false
	}
	l.Cooldown["community plan"] = now() + 120
	for _, p := range d.Projects {
		if p.Finished == 0 && (communal(p) || p.Owner == f.ID) || p.Improvement != nil && p.Owner == f.ID {
			return false
		}
	}
	loose, benches, homes := 0, 0, 0
	for _, t := range d.Objects {
		if t.Owner == "" && t.State == "available" && objectCategory(t.Kind) == "materials" {
			loose++
		}
	}
	for _, p := range d.Projects {
		if hasWorkshop(d, p) {
			benches++
		}
		if isHouse(p) && !communal(p) {
			homes++
		}
	}
	kind := "community workshop"
	if loose >= 4 || benches > 0 {
		kind = "community warehouse"
	}
	if communityArtAcceptsLoose(d) && communalAvailable(d, "community gallery") && len(galleryTiles(d)) >= 4 {
		kind = "community gallery"
	}
	if !communalAvailable(d, kind) {
		return false
	}
	if homes < 2 {
		return false
	}
	peer := preferredFriend(d, *f, func(g Familiar) bool {
		return d.Work[g.ID].Kind == "" && g.life().Energy > 38 && !urgentOwnedMaintenance(d, g.ID)
	})
	if peer.ID == "" {
		return false
	}
	for i := range 12 {
		x, y := 140+(i%4)*235, 370+(i/4)*155
		open := true
		for _, p := range d.Projects {
			if absInt(x-p.X)+absInt(y-p.Y) < 120 {
				open = false
				break
			}
		}
		if !open {
			continue
		}
		r := recipe(d, kind)
		p := Project{ID: id(), Kind: kind, Name: r.Name, Owner: f.ID, Helpers: []string{peer.ID}, Host: host, X: x, Y: y, Started: now(), Used: map[string]int{}, Shared: true}
		initializeBuilding(d, &p, *f)
		d.Projects[p.ID] = p
		if !contains([]string{"resting", "sleeping", "eating"}, peer.Schedule.Activity) {
			peer.Schedule.Next = now()
			d.Residents[peer.ID] = peer
		}
		logHouse(d, p.ID, peer.ID, "volunteered", r.Name)
		taskActivity(f, l, "thinking", "plan "+r.Name, "Our household could use a shared building.")
		return true
	}
	return false
}

func donateCommunity(d *Durable, p Project, t Toy, actor string) error {
	if !communal(p) || !isHouse(p) || t.ID == "" || t.House != "" || t.Actor != "" || (t.ReservedFor != "" || t.SupplyFor != "") || t.Locked || t.Hidden || t.Favourite || t.State != "available" || t.Owner != "" && t.Owner != actor {
		return errors.New("select an available donation and a community building with space")
	}
	if t.Kind == "pixel" {
		return errors.New("pixel fragments cannot be donated as communal supplies")
	}
	t.Owner, t.Shared = "", true
	t = storageOwner(p, t, "")
	if !canStore(d, p.ID, t) {
		return errors.New("the community building has no storage space")
	}
	t.X, t.Y, t.Display, t.Touched = p.X, p.Y, p.Display, now()
	d.Objects[t.ID] = t
	logHouse(d, p.ID, actor, "donated", t.Name)
	f, ok := d.Residents[actor]
	if ok {
		f.remember("community", "Donated "+t.Name+" to "+p.Name+".", t.ID, "private")
		if stateFits(d.Config, f) {
			d.Residents[actor] = f
		}
	}
	return nil
}

func recognizeHomeRepairs(d *Durable, f *Familiar) {
	for _, p := range d.Projects {
		if p.Owner != f.ID || !isHouse(p) {
			continue
		}
		for _, e := range houseSettings(p).History {
			if e.Action != "completed maintenance" || e.Actor == "" || e.Actor == f.ID {
				continue
			}
			previous := f.History
			if len(previous) < 2 || e.At <= previous[len(previous)-2].At {
				continue
			}
			f.remember("community", e.Name+" helped maintain "+p.Name+" while I was away.", p.ID, "private")
			f.Relationships[e.Actor] = min(100, f.Relationships[e.Actor]+2)
		}
	}
}

func planCommunityDonation(d *Durable, f *Familiar, l *Life) bool {
	if !communitySettings(d).Autonomous || !worldSettings(d).Autonomous || l.Energy < 42 || l.Session != "" || l.Cooldown["community donation"] > now() {
		return false
	}
	var depot Project
	for _, p := range d.Projects {
		if p.Kind == "community warehouse" && isHouse(p) && !p.Hidden && !p.Locked {
			depot = p
			break
		}
	}
	if depot.ID == "" {
		return false
	}
	l.Cooldown["community donation"] = now() + 180
	var candidate Toy
	reserve := map[string]int{}
	for _, t := range d.Objects {
		if t.House == depot.ID && t.State == "stored" {
			reserve[t.Kind]++
		}
	}
	loose := 0
	for _, t := range d.Objects {
		if t.Owner != "" || t.State != "available" || objectCategory(t.Kind) != "materials" || protectedObject(d, t) || residentReserve(d, t) || !eligibleHomeMaterial(d, t, f.ID) {
			continue
		}
		loose++
		if (requiredCycleMaterial(d, t.Kind) || reserve[t.Kind] < 2) && canStore(d, depot.ID, t) && len(contentsOf(d, t.ID)) == 0 && (candidate.ID == "" || t.ID < candidate.ID) {
			candidate = t
		}
	}
	if loose < 4 || candidate.ID == "" {
		return false
	}
	return beginWork(d, f, l, candidate, depot.ID, "donate") == nil
}
