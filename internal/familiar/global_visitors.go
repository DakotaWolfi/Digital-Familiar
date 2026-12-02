package familiar

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
)

// A projection has no private state and cannot enter the resident ownership API.
type GuestIdentity struct {
	Trip, Familiar string
	Origin         string `json:",omitempty"`
	LeaseAt        int64
	Feedback       string       `json:",omitempty"`
	Cargo          []VisitCargo `json:",omitempty"`
}
type VisitCargo struct{ ID, Kind string }

type Hospitality struct {
	Invitations, Communal, Collect, Gifts, Maintenance bool
}

func hospitality(d *Durable) Hospitality {
	if d.Global != nil && d.Global.Hospitality != nil {
		return *d.Global.Hospitality
	}
	return Hospitality{true, true, true, true, true}
}

func (s Summary) Companions() []Resident {
	all := append([]Resident(nil), s.Residents...)
	for _, f := range s.Guests {
		if f.Guest != nil && time.Now().UnixMilli() < f.Guest.LeaseAt {
			all = append(all, f)
		}
	}
	return all
}

func (h *Host) isGlobalVisitor(id string) bool {
	h.globalViewMu.RLock()
	defer h.globalViewMu.RUnlock()
	_, known := h.globalActivities[strings.TrimPrefix(id, "guest-")]
	return known
}

func projectGuest(a guestActivity) Resident {
	p := a.Trip.Appearance
	var colors Palette
	for i, key := range []string{"base", "light", "dark", "ear", "nose", "eye", "mark"} {
		colors[i] = p.Palette[key]
	}
	collar := Collar{}
	if p.Collar != nil {
		collar = *p.Collar
	}
	return Resident{ID: guestSlot(a.Trip.ID), Name: p.Name, Species: p.Species, Appearance: p.Appearance, Palette: colors, Collar: collar,
		Activity: a.Name, Scene: a.Scene, Position: a.Position,
		Guest: &GuestIdentity{Trip: a.Trip.ID, Familiar: a.Trip.Familiar, Origin: a.Trip.Origin, LeaseAt: a.Deadline.UnixMilli(), Feedback: a.Feedback}}
}

func (h *Host) visitingCompanions() []Resident {
	var guests []Resident
	h.globalViewMu.RLock()
	defer h.globalViewMu.RUnlock()
	for _, a := range h.globalActivities {
		if a.active() && !a.Trip.Recall {
			g := projectGuest(a)
			h.DB.view(func(d *Durable) {
				for _, v := range d.Global.Cargo[a.Trip.ID] {
					g.Guest.Cargo = append(g.Guest.Cargo, VisitCargo{v.Item, v.Type})
				}
			})
			sort.Slice(g.Guest.Cargo, func(i, j int) bool { return g.Guest.Cargo[i].ID < g.Guest.Cargo[j].ID })
			guests = append(guests, g)
		}
	}
	sort.Slice(guests, func(i, j int) bool { return guests[i].ID < guests[j].ID })
	return guests
}

func (h *Host) updateVisitors() {
	h.globalViewMu.Lock()
	defer h.globalViewMu.Unlock()
	var trips []string
	for trip := range h.globalActivities {
		trips = append(trips, trip)
	}
	sort.Strings(trips)
	for _, trip := range trips {
		a := h.globalActivities[trip]
		if a.Encounter.Kind != "" {
			h.advanceVisitorEncounter(&a)
			h.globalActivities[trip] = a
			continue
		}
		if !a.active() || a.Trip.Recall || a.Hold > now() {
			continue
		}
		if a.Scene.HasTarget {
			moveGuest(&a)
		}
		if a.Until > now() {
			h.globalActivities[trip] = a
			continue
		}
		needsSupply := false
		h.DB.view(func(d *Durable) { needsSupply = guestHabitat(d, a, h.instance) == nil && visitorNeedsSupply(d, a) })
		if needsSupply {
			_ = h.DB.update(func(d *Durable) error {
				if guestHabitat(d, a, h.instance) == nil {
					replenishVisitorResource(d, a, h.ID)
				}
				return nil
			})
		}
		var requested Command
		h.DB.view(func(d *Durable) {
			if guestHabitat(d, a, h.instance) != nil {
				return
			}
			if a.Scene.Inside != "" && guestHouseAccess(d, a, d.Projects[a.Scene.Inside]) != nil {
				leaveGuestHouse(d, &a)
			}
			requested = autonomousWelcome(d, a)
			if requested.Value != "" {
				return
			}
			if a.Scene.Inside != "" {
				leaveGuestHouse(d, &a)
			}
			step := seedOf(trip, now()/8)
			a.Scene.HasTarget, a.Scene.Toy, a.Scene.Partner, a.Scene.Rendezvous = false, "", "", false
			a.Name, a.Until = "exploring", now()+10+int64(step%9)
			a.Scene.X, a.Scene.Y, a.Scene.TargetDisplay = 120+int(step%760), 350+int(step/1000%550), a.Display
			a.Scene.HasTarget = true
			if step%4 == 0 {
				a.Name, a.Scene.HasTarget = "resting", false
			}
			if a.Trip.Social && a.Trip.Experiences && hospitality(d).Collect && habitatSettings(d).Digging && step%3 == 0 {
				var chosen Toy
				for _, t := range d.Objects {
					if availableVisitObject(t) && t.Owner == "" && (chosen.ID == "" || t.Discovered < chosen.Discovered || t.Discovered == chosen.Discovered && t.ID < chosen.ID) {
						chosen = t
					}
				}
				if chosen.ID != "" {
					requested = Command{ID: trip, Value: "collect", Target: chosen.ID}
				}
			}
		})
		h.globalActivities[trip] = a
		if requested.Value != "" {
			if requested.Value == "gift-offer" {
				if h.hospitalityAction(requested, a) == nil {
					a.Feedback = "A resident offered a gift. Accept it to arrange a handoff."
					a.SocialAfter = now() + max(60, int64(clutterSocialMinutes(h))*60)
					a.Until = now() + 12
					h.globalActivities[trip] = a
				}
			} else {
				_, _ = h.startVisitorEncounter(requested, a, true)
			}
		}
	}
}

func guestHouseAccess(d *Durable, a guestActivity, p Project) error {
	if !isHouse(p) || p.Hidden || houseClosesToGuests(p) || !a.Trip.Social {
		return errors.New("this building is closed to the visitor")
	}
	cfg := hospitality(d)
	if communal(p) && cfg.Communal {
		return nil
	}
	if cfg.Invitations && d.Global.Invites[p.ID][guestKey(a)] == p.Owner && p.Owner != "" {
		return nil
	}
	return errors.New("the resident owner must invite the visitor")
}

func houseClosesToGuests(p Project) bool {
	return contains([]string{"owner", "private"}, houseSettings(p).Visitors)
}

func guestKey(a guestActivity) string {
	if hubIdentifier(a.Trip.Familiar, 32) {
		return a.Trip.Familiar
	}
	return a.Trip.ID
}

func leaveGuestHouse(d *Durable, a *guestActivity) {
	p := d.Projects[a.Scene.Inside]
	a.Scene.Inside = ""
	if p.ID != "" {
		a.Position, a.Display = [2]int{p.X, p.Y}, p.Display
		a.Scene.Exit = &ExteriorExit{ID: id(), Display: p.Display, X: p.X, Y: p.Y}
	}
}

func (h *Host) visitCommand(c Command) (any, error) {
	c.ID = strings.TrimPrefix(c.ID, "guest-")
	h.globalViewMu.Lock()
	defer h.globalViewMu.Unlock()
	a := h.globalActivities[c.ID]
	if !a.active() || a.Trip.Recall {
		return nil, errors.New("this visitor’s lease expired")
	}
	if c.Action == "inspect" || c.Action == "global-visitor" && c.Value == "inspect" {
		return projectGuest(a), nil
	}
	var ready error
	h.DB.view(func(d *Durable) { ready = guestHabitat(d, a, h.instance) })
	if ready != nil {
		return nil, ready
	}
	if c.Action == "world" {
		switch c.Value {
		case "desktop-hold":
			h.cancelVisitorEncounter(&a, "Interaction interrupted by moving the visitor.")
			a.Name, a.Hold, a.Until = "carried", now()+4, now()+4
		case "desktop-cancel":
			a.Name, a.Hold, a.Until = "standing", 0, now()+3
		case "desktop-place":
			if !posValid(c.X, c.Y) || len(c.Name) > 64 {
				return nil, errors.New("choose a valid habitat location")
			}
			h.cancelVisitorEncounter(&a, "Interaction interrupted by moving the visitor.")
			a.Position, a.Display, a.Scene = [2]int{c.X, c.Y}, c.Name, Scene{Exit: &ExteriorExit{ID: id(), Display: c.Name, X: c.X, Y: c.Y}}
			a.Name, a.Hold, a.Until = "standing", 0, now()+7
		default:
			return nil, errors.New("this visitor cannot change local property")
		}
		h.globalActivities[c.ID] = a
		return nil, nil
	}
	if c.Action == "global-visitor" {
		switch c.Value {
		case "cancel-encounter":
			if a.Encounter.Kind == "" || a.Encounter.Complete != 0 {
				return nil, errors.New("There is no approach to cancel.")
			}
			h.cancelVisitorEncounter(&a, "Interaction cancelled.")
			h.globalActivities[c.ID] = a
			return a.Feedback, nil
		case "meet", "play-together", "talk-together", "explore-together", "collect", "gift-accept", "guest-gift-accept", "visit-building", "maintain":
			return h.startVisitorEncounter(c, a, false)
		}
		if err := h.hospitalityAction(c, a); err != nil {
			return nil, err
		}
		reply := map[string]string{"gift-offer": "Gift offered. Accept it to arrange a handoff.", "guest-offer": "Gift offered. The resident can accept it.", "gift-decline": "Gift declined.", "guest-gift-decline": "Gift declined.", "invite": "Invitation granted.", "revoke": "Invitation revoked.", "enter": "Visitor entered the building.", "leave": "Visitor left the building."}[c.Value]
		return reply, nil
	}
	if c.Action != "engage" {
		return nil, errors.New("this action requires the familiar’s home household")
	}
	if !a.Trip.Social && contains([]string{"pet", "attention", "talk", "play", "toy"}, c.Value) {
		return nil, errors.New("visitor social activities are disabled by the household")
	}
	if a.Encounter.Kind != "" || a.Cooldown > now() {
		return nil, errors.New("The visitor is busy. Give them a moment.")
	}
	reply := "Hello! I’m here for a visit."
	switch c.Value {
	case "pet", "attention":
		a.Name, reply = "being petted", "I feel welcome here!"
	case "play":
		a.Name, reply = "playing", "Let’s play!"
	case "toy":
		var toy Toy
		h.DB.view(func(d *Durable) { toy = d.Objects[c.Other] })
		if !guestToy(toy) {
			return nil, errors.New("choose a visible communal or unowned toy")
		}
		a.Scene.X, a.Scene.Y, a.Scene.TargetDisplay, a.Scene.HasTarget = toy.X, toy.Y, toy.Display, true
		a.Name, reply = "playing", "I’ll play here and leave the toy where it belongs."
	case "rest", "sleep":
		a.Name, reply = "resting", "This looks like a good place to rest."
	case "follow":
		a.Name, reply = "following", "Show me around!"
	case "talk":
		reply = "I’m enjoying the visit and looking forward to sharing it at home."
	default:
		return nil, errors.New("this action is unavailable to visitors")
	}
	if c.Value != "toy" {
		a.Scene.HasTarget = false
	}
	a.Feedback = ""
	a.Scene.Speech, a.Scene.SpokenAt, a.Until, a.Cooldown = reply, now(), now()+8, now()+2
	h.globalActivities[c.ID] = a
	return reply, nil
}

func guestToy(t Toy) bool {
	return t.ID != "" && !t.Hidden && !t.Locked && !t.Structure && t.House == "" && t.Actor == "" && t.ReservedFor == "" && t.SupplyFor == "" &&
		(t.Owner == "" || t.Shared) && (t.State == "available" || t.State == "placed" || t.State == "dropped") && contains([]string{"ball", "puzzle", "toy"}, t.Kind)
}

func (h *Host) hospitalityAction(c Command, a guestActivity) error {
	// The caller holds globalViewMu so lease transitions and permission changes
	// cannot race local visitor actions.
	err := h.DB.update(func(d *Durable) error {
		if err := guestHabitat(d, a, h.instance); err != nil {
			return err
		}
		p := d.Projects[c.Target]
		switch c.Value {
		case "guest-offer", "guest-gift-accept", "guest-gift-decline":
			if !a.Trip.Experiences || !a.Trip.Souvenirs || !hospitality(d).Gifts {
				return errors.New("visitor gifting is disabled")
			}
			if c.Value == "guest-gift-decline" {
				delete(d.Global.GuestOffers, c.ID)
				return nil
			}
			f := d.Residents[c.Other]
			if f.ID == "" {
				return errors.New("choose a resident recipient")
			}
			if c.Value == "guest-offer" {
				if d.Global.Cargo[c.ID][c.Target].Item == "" {
					return errors.New("the visitor does not own this item")
				}
				if d.Global.GuestOffers == nil {
					d.Global.GuestOffers = map[string]visitGift{}
				}
				d.Global.GuestOffers[c.ID] = visitGift{Owner: f.ID, Object: c.Target}
				return nil
			}
			offer := d.Global.GuestOffers[c.ID]
			v := availableGuestCargo(d, c.ID, offer.Object)
			if offer.Owner != f.ID || v.Item == "" || !looseRoom(d, v.Type, "") || !visitorAtResident(d, a, f.ID) {
				return errors.New("gift offer unavailable or no room for the item")
			}
			if err := queueVisitRecord(d, a, visitExperience{ID: id(), Kind: "gift-out", Peer: f.ID, Item: v.Item, Type: v.Type}, nil); err != nil {
				return err
			}
			delete(d.Global.GuestOffers, c.ID)
			return nil

		case "collect", "gift-offer", "gift-accept", "gift-decline":
			if !a.Trip.Social || a.Scene.Inside != "" {
				return errors.New("visitor must be outside and social activities enabled")
			}
			if c.Value == "gift-decline" {
				delete(d.Global.Gifts, c.ID)
				return nil
			}
			t := d.Objects[c.Target]
			if c.Value == "gift-accept" {
				t = d.Objects[d.Global.Gifts[c.ID].Object]
			}
			if !availableVisitObject(t) {
				return errors.New("this object is protected or unavailable")
			}
			if c.Value == "gift-offer" {
				if !hospitality(d).Gifts || !a.Trip.Souvenirs || c.Other == "" || t.Owner != c.Other || d.Residents[c.Other].ID == "" {
					return errors.New("the resident owner must offer this item")
				}
				if d.Global.Gifts == nil {
					d.Global.Gifts = map[string]visitGift{}
				}
				d.Global.Gifts[c.ID] = visitGift{Owner: c.Other, Object: t.ID}
				return nil
			}
			kind, peer := "collected", ""
			if c.Value == "gift-accept" {
				g := d.Global.Gifts[c.ID]
				if !hospitality(d).Gifts || !a.Trip.Souvenirs || t.Owner != g.Owner || !visitorAtResident(d, a, g.Owner) || !residentAtItem(d, g.Owner, t) {
					return errors.New("the gift offer is no longer available")
				}
				kind, peer = "gift", g.Owner
			} else if !hospitality(d).Collect || t.Owner != "" || a.Display != t.Display || !nearby(a.Position, [2]int{t.X, t.Y}, 24) {
				return errors.New("visitors may collect only unowned, unreserved objects")
			}
			if err := queueVisitEvent(d, a, kind, peer, &t); err != nil {
				return err
			}
			if kind == "gift" {
				delete(d.Global.Gifts, c.ID)
			}
			a.Name, a.Until = "inspecting object", now()+6
		case "maintain":
			if !communal(p) || p.Locked || p.Improvement != nil || houseSettings(p).Maintenance == "owner" ||
				!hospitality(d).Maintenance || guestHouseAccess(d, a, p) != nil || a.Display != p.Display || !nearby(a.Position, [2]int{p.X, p.Y}, 24) {
				return errors.New("this building cannot receive visitor maintenance")
			}
			condition := copyState(condition(p))
			part := ""
			for _, key := range houseParts {
				if v, ok := condition.Parts[key]; ok && v < 100 && (part == "" || v < condition.Parts[part]) {
					part = key
				}
			}
			if part == "" {
				return errors.New("the communal building is already in good condition")
			}
			if err := queueVisitEvent(d, a, "maintained", "", nil); err != nil {
				return err
			}
			condition.Parts[part] = min(100, condition.Parts[part]+1)
			p.Condition = &condition
			d.Projects[p.ID] = p
			a.Name, a.Until, a.Cooldown = "working", now()+12, now()+60
		case "invite", "revoke":
			f := d.Residents[c.Other]
			if f.ID == "" || p.Owner != f.ID || !isHouse(p) || communal(p) {
				return errors.New("choose the resident owner of this house")
			}
			key := guestKey(a)
			if c.Value == "revoke" {
				if !grantGuestInvitation(d, p, key, "-") {
					return errors.New("this house has too many invitation records")
				}
				if a.Scene.Inside == p.ID {
					leaveGuestHouse(d, &a)
				}
				return nil
			}
			if !hospitality(d).Invitations || houseClosesToGuests(p) || !a.Trip.Social ||
				f.Relationships[key] < 2 && taste(f, "social") < 45 && !character(f, "social", "friendly", "curious") {
				return errors.New("the resident owner has not chosen to invite this visitor")
			}
			if !grantGuestInvitation(d, p, key, f.ID) {
				return errors.New("this house has too many invitations")
			}
		case "enter":
			if err := guestHouseAccess(d, a, p); err != nil {
				return err
			}
			occupants := 0
			for _, house := range d.HouseOccupants {
				if house == p.ID {
					occupants++
				}
			}
			for id, guest := range h.globalActivities {
				if id != c.ID && guest.active() && guest.Scene.Inside == p.ID {
					occupants++
				}
			}
			if occupants >= houseSettings(p).Capacity {
				return errors.New("this house is full")
			}
			a.Scene = Scene{Inside: p.ID}
			a.Name, a.Until = "resting", now()+20
			if hubIdentifier(p.Owner, 32) && a.Trip.Experiences {
				return queueVisitEvent(d, a, "hosted", p.Owner, nil)
			}
		case "leave":
			leaveGuestHouse(d, &a)
		default:
			return errors.New("unknown hospitality action")
		}
		return nil
	})
	if err == nil {
		h.globalActivities[c.ID] = a
	}
	return err
}

func grantGuestInvitation(d *Durable, p Project, key, owner string) bool {
	if d.Global.Invites == nil {
		d.Global.Invites = map[string]map[string]string{}
	}
	if d.Global.Invites[p.ID] == nil {
		d.Global.Invites[p.ID] = map[string]string{}
	}
	if len(d.Global.Invites[p.ID]) >= 24 && d.Global.Invites[p.ID][key] == "" {
		return false
	}
	d.Global.Invites[p.ID][key] = owner
	return true
}

func (h *Host) configureHospitality(c Command) (any, error) {
	if c.Text == "" {
		var cfg Hospitality
		h.DB.view(func(d *Durable) { cfg = hospitality(d) })
		return cfg, nil
	}
	var cfg Hospitality
	if json.Unmarshal([]byte(c.Text), &cfg) != nil {
		return nil, errors.New("invalid hospitality settings")
	}
	return cfg, h.DB.update(func(d *Durable) error { initHubState(d).Hospitality = &cfg; return nil })
}
