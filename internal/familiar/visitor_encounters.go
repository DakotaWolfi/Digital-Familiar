package familiar

import (
	"errors"
	"strings"
)

// Encounters are projections of a live lease. No visitor snapshot, private
// memory, or ownership record is loaded into the destination's residents.
type visitorEncounter struct {
	ID, Kind, Resident, Target, Object string
	Ends, Arrived, Complete            int64
}

func visitorSession(s string) bool { return strings.HasPrefix(s, "visit-") }

func guestHabitat(d *Durable, a guestActivity, instance string) error {
	if !a.active() || a.Trip.Recall {
		return errors.New("this visitor’s lease expired")
	}
	if d.Global == nil || !d.Global.Link.Accepting || d.Draining || d.BackupHold || d.Retirement != nil || worldSettings(d).Paused {
		return errors.New("visitor habitat is paused")
	}
	lease := d.Global.Visits[a.Trip.ID]
	if lease.Instance != instance || lease.Stopping || lease.Epoch != a.Trip.Epoch {
		return errors.New("visitor custody changed")
	}
	return nil
}

func residentLocation(d *Durable, fid string) ([2]int, string) {
	if p := d.Projects[d.HouseOccupants[fid]]; p.ID != "" {
		return [2]int{p.X, p.Y}, p.Display
	}
	at, ok := d.Positions[fid]
	if !ok {
		at = [2]int{160 + int(seedOf(fid, 0)%700), 825}
	}
	return at, d.HouseExits[fid].Display
}

func nearby(a, b [2]int, radius int) bool {
	x, y := a[0]-b[0], a[1]-b[1]
	return x*x+y*y <= radius*radius
}

func visitorAtResident(d *Durable, a guestActivity, fid string) bool {
	at, display := residentLocation(d, fid)
	return d.Residents[fid].ID != "" && d.HouseOccupants[fid] == "" && a.Scene.Inside == "" && display == a.Display && nearby(at, a.Position, 116)
}

func residentAtItem(d *Durable, fid string, t Toy) bool {
	at, display := residentLocation(d, fid)
	return display == t.Display && nearby(at, [2]int{t.X, t.Y}, 24)
}

func visitorOffset(at [2]int) [2]int {
	if at[0] > 500 {
		at[0] -= 104
	} else {
		at[0] += 104
	}
	return at
}

func moveGuest(a *guestActivity) bool {
	var x, y bool
	a.Position[0], x = approach(a.Position[0], a.Scene.X)
	a.Position[1], y = approach(a.Position[1], a.Scene.Y)
	if x && y {
		a.Display = a.Scene.TargetDisplay
	}
	return x && y
}

func (h *Host) visitorInteraction(c Command) (any, error) {
	value := map[string]string{"greet": "meet", "welcome": "meet", "play": "play-together", "talk": "talk-together", "explore": "explore-together"}[c.Value]
	if value == "" {
		return nil, errors.New("Choose greet, play, talk or explore with the visitor.")
	}
	c.Action, c.Value = "global-visitor", value
	return h.visitCommand(c)
}

func residentCanMeet(d *Durable, f Familiar, kind string) error {
	if f.ID == "" {
		return errors.New("Choose an available local familiar.")
	}
	l := f.life()
	if l.Session != "" && l.Until > now() || d.Work[f.ID].Kind != "" || d.Work[f.ID].Phase != "" || d.HouseOccupants[f.ID] != "" {
		return errors.New("The resident is busy or inside a building.")
	}
	if !availableForPair(f, kind) || l.Energy < 18 || kind == "play-together" && l.Energy < 30 {
		return errors.New("The resident needs rest and declined the interaction.")
	}
	return nil
}

func clutterSocialMinutes(h *Host) int {
	var minutes int
	h.DB.view(func(d *Durable) { minutes = clutter(d).SocialMinutes })
	return minutes
}

func (h *Host) startVisitorEncounter(c Command, a guestActivity, autonomous bool) (string, error) {
	if a.Encounter.Kind != "" || a.Hold > now() || autonomous && a.Cooldown > now() {
		return "", errors.New("The visitor is busy. Give them a moment.")
	}
	if !a.Trip.Social {
		return "", errors.New("Visitor social activities are disabled by the household.")
	}
	if a.Trip.Until > 0 && a.Trip.Now > 0 && a.Trip.Until-a.Trip.Now < 14 {
		return "", errors.New("The visit is ending too soon for this interaction.")
	}
	pair := visitorEncounter{ID: "visit-" + id(), Kind: c.Value, Target: c.Target, Ends: now() + 58}
	err := h.DB.update(func(d *Durable) error {
		if err := guestHabitat(d, a, h.instance); err != nil {
			return err
		}
		var at [2]int
		var display string
		switch c.Value {
		case "collect":
			t := d.Objects[c.Target]
			if !a.Trip.Experiences || !hospitality(d).Collect || !availableVisitObject(t) || t.Owner != "" {
				return errors.New("Visitors may collect only unowned, unreserved objects.")
			}
			at, display = [2]int{t.X, t.Y}, t.Display
		case "visit-building", "maintain":
			p := d.Projects[c.Target]
			if err := guestHouseAccess(d, a, p); err != nil {
				return err
			}
			if c.Value == "maintain" && (!communal(p) || p.Locked || p.Improvement != nil || houseSettings(p).Maintenance == "owner" || !hospitality(d).Maintenance || !a.Trip.Experiences) {
				return errors.New("This building cannot receive visitor maintenance.")
			}
			at, display = [2]int{p.X, p.Y}, p.Display
		default:
			pair.Resident = c.Other
			switch c.Value {
			case "gift-accept":
				g := d.Global.Gifts[c.ID]
				item := d.Objects[g.Object]
				if g.Owner == "" || item.Owner != g.Owner || !availableVisitObject(item) || !a.Trip.Experiences || !a.Trip.Souvenirs || !hospitality(d).Gifts {
					return errors.New("The resident’s gift offer is unavailable.")
				}
				pair.Resident, pair.Object = g.Owner, g.Object
			case "guest-gift-accept":
				g := d.Global.GuestOffers[c.ID]
				v := availableGuestCargo(d, c.ID, g.Object)
				if g.Owner != c.Other || v.Item == "" || !a.Trip.Experiences || !a.Trip.Souvenirs || !hospitality(d).Gifts {
					return errors.New("The visitor’s gift offer is unavailable.")
				}
				if err := looseCapacity(d, v.Type, ""); err != nil {
					return err
				}
				pair.Object = g.Object
			}
			f := d.Residents[pair.Resident]
			if err := residentCanMeet(d, f, c.Value); err != nil {
				return err
			}
			if h.residentHeld(f.ID) {
				return errors.New("The resident is being moved.")
			}
			l := f.life()
			chooseActivity(&f, &l, "approaching", "meet "+bounded(a.Trip.Appearance.Name, 60), "I agreed to meet a visitor.", 60)
			l.Session, l.Partner = pair.ID, guestSlot(c.ID)
			f.setLife(l)
			if !stateFits(d.Config, f) {
				return errors.New("The resident has insufficient state space for an interaction.")
			}
			d.Residents[f.ID] = f
			at, display = residentLocation(d, f.ID)
			at = visitorOffset(at)
			if c.Value == "gift-accept" {
				item := d.Objects[pair.Object]
				at, display = visitorOffset([2]int{item.X, item.Y}), item.Display
			}
		}
		if a.Scene.Inside != "" {
			leaveGuestHouse(d, &a)
		}
		a.Scene.X, a.Scene.Y, a.Scene.TargetDisplay = at[0], at[1], display
		a.Scene.HasTarget, a.Scene.Rendezvous = true, true
		return nil
	})
	if err != nil {
		return "", err
	}
	a.Name, a.Until, a.Encounter = "approaching", pair.Ends, pair
	a.Scene.Session, a.Scene.Partner = pair.ID, pair.Resident
	if pair.Kind == "guest-gift-accept" {
		h.DB.view(func(d *Durable) {
			item := d.Global.Cargo[c.ID][pair.Object]
			t := Toy{ID: item.Item, Kind: item.Type}.normal(h.ID)
			a.Scene.Carry = &t
		})
	}
	a.Scene.Speech, a.Scene.SpokenAt = "", 0
	a.Feedback = "Accepted. Approaching the meeting point."
	if autonomous {
		a.SocialAfter = now() + max(45, min(180, int64(clutterSocialMinutes(h))*20))
	}
	h.globalActivities[c.ID] = a
	return a.Feedback, nil
}

func (h *Host) cancelVisitorEncounter(a *guestActivity, message string) {
	pair := a.Encounter
	if pair.Kind == "" {
		return
	}
	if pair.Resident != "" {
		_ = h.DB.update(func(d *Durable) error {
			f := d.Residents[pair.Resident]
			l := f.life()
			if f.ID == "" || l.Session != pair.ID {
				return nil
			}
			chooseActivity(&f, &l, "standing", "resume my routine", "The visitor interaction ended.", 5)
			f.setLife(l)
			if stateFits(d.Config, f) {
				d.Residents[f.ID] = f
			}
			return nil
		})
	}
	a.Encounter, a.Name, a.Until = visitorEncounter{}, "standing", now()+6
	a.Scene.Carry = nil
	a.Scene.HasTarget, a.Scene.Rendezvous, a.Scene.Partner, a.Scene.Session = false, false, "", ""
	if a.Scene.Inside != "" {
		a.Name, a.Until = "resting", now()+20
	}
	if message != "" {
		a.Feedback = message
	}
}

func (h *Host) advanceVisitorEncounter(a *guestActivity) {
	pair := a.Encounter
	if pair.Complete != 0 && now() >= pair.Complete {
		h.cancelVisitorEncounter(a, "")
		return
	}
	oldTarget := [2]int{a.Scene.X, a.Scene.Y}
	oldDisplay := a.Scene.TargetDisplay
	var failure error
	h.DB.view(func(d *Durable) {
		if failure = guestHabitat(d, *a, h.instance); failure != nil {
			return
		}
		if pair.Resident != "" {
			f := d.Residents[pair.Resident]
			if f.ID == "" || f.life().Session != pair.ID || h.residentHeld(f.ID) || d.HouseOccupants[f.ID] != "" || d.Work[f.ID].Phase != "" {
				failure = errors.New("The resident moved, left or became busy.")
				return
			}
			at, display := residentLocation(d, f.ID)
			at = visitorOffset(at)
			a.Scene.X, a.Scene.Y, a.Scene.TargetDisplay = at[0], at[1], display
		}
		if pair.Kind == "gift-accept" && pair.Complete == 0 {
			item := d.Objects[pair.Object]
			if !availableVisitObject(item) || item.Owner != pair.Resident {
				failure = errors.New("The gift object is no longer available.")
				return
			}
			at := visitorOffset([2]int{item.X, item.Y})
			a.Scene.X, a.Scene.Y, a.Scene.TargetDisplay = at[0], at[1], item.Display
		}
		if pair.Kind == "collect" && pair.Complete == 0 {
			t := d.Objects[pair.Target]
			if !availableVisitObject(t) || t.Owner != "" {
				failure = errors.New("The object was moved into storage, claimed or reserved.")
				return
			}
			a.Scene.X, a.Scene.Y, a.Scene.TargetDisplay = t.X, t.Y, t.Display
		}
		if pair.Kind == "visit-building" || pair.Kind == "maintain" {
			p := d.Projects[pair.Target]
			if failure = guestHouseAccess(d, *a, p); failure != nil {
				return
			}
			a.Scene.X, a.Scene.Y, a.Scene.TargetDisplay = p.X, p.Y, p.Display
		}
	})
	if failure != nil {
		h.cancelVisitorEncounter(a, "Interaction interrupted. "+failure.Error())
		return
	}
	if pair.Complete != 0 {
		return
	}
	if now() >= pair.Ends {
		h.cancelVisitorEncounter(a, "Interaction interrupted. The meeting point could not be reached in time.")
		return
	}
	if oldTarget != [2]int{a.Scene.X, a.Scene.Y} || oldDisplay != a.Scene.TargetDisplay {
		a.Encounter.Arrived, pair.Arrived = 0, 0
	}
	donorArrived := true
	if pair.Kind == "gift-accept" {
		failure = h.DB.update(func(d *Durable) error {
			if e := guestHabitat(d, *a, h.instance); e != nil {
				return e
			}
			f, item := d.Residents[pair.Resident], d.Objects[pair.Object]
			if f.life().Session != pair.ID || !availableVisitObject(item) || item.Owner != f.ID {
				return errors.New("The donor or gift is no longer available.")
			}
			worldInit(d)
			at, _ := residentLocation(d, f.ID)
			var x, y bool
			at[0], x = approach(at[0], item.X)
			at[1], y = approach(at[1], item.Y)
			d.Positions[f.ID] = at
			donorArrived = x && y
			if donorArrived && d.HouseExits[f.ID].Display != item.Display {
				d.HouseExits[f.ID] = ExteriorExit{ID: id(), Display: item.Display, X: at[0], Y: at[1]}
			}
			return nil
		})
		if failure != nil {
			h.cancelVisitorEncounter(a, "Interaction interrupted. "+failure.Error())
			return
		}
	}
	guestArrived := moveGuest(a)
	if !guestArrived || !donorArrived {
		a.Encounter.Arrived = 0
		return
	}
	if pair.Arrived == 0 {
		a.Encounter.Arrived = now()
		return
	}
	// Keep the target stable for a render interval before showing contact.
	if now()-pair.Arrived < 6 {
		return
	}
	switch pair.Kind {
	case "collect", "gift-accept", "guest-gift-accept", "visit-building", "maintain":
		kind := pair.Kind
		if kind == "visit-building" {
			kind = "enter"
		}
		if failure = h.hospitalityAction(Command{ID: a.Trip.ID, Value: kind, Other: pair.Resident, Target: pair.Target}, *a); failure != nil {
			h.cancelVisitorEncounter(a, "Interaction interrupted. "+failure.Error())
			return
		}
		*a = h.globalActivities[a.Trip.ID]
		if kind == "enter" {
			a.Feedback = "Visitor entered the building."
		} else {
			a.Feedback = "Interaction finished. Waiting for the Travel Hub to confirm."
		}
		if kind == "gift-accept" || kind == "guest-gift-accept" {
			a.Name = "greeting"
		}
		a.Scene.Carry = nil
		a.Encounter.Complete = now() + 6
	default:
		if err := h.completeVisitorSocial(a); err != nil {
			h.cancelVisitorEncounter(a, "Interaction interrupted. "+err.Error())
		}
	}
}

func (h *Host) completeVisitorSocial(a *guestActivity) error {
	pair := a.Encounter
	activity, kind, en, de := "greeting", "met", "It’s good to see you!", "Schön, dich zu sehen!"
	switch pair.Kind {
	case "play-together":
		activity, kind, en, de = "playing", "played", "Let’s play together!", "Lass uns zusammen spielen!"
	case "talk-together":
		activity, en, de = "socialising", "What have you found here?", "Was hast du hier entdeckt?"
	case "explore-together":
		activity, en, de = "exploring", "Let’s look around together.", "Lass uns zusammen umsehen."
	case "farewell":
		activity, en, de = "saying goodbye", "Safe travels!", "Gute Reise!"
	}
	if err := h.DB.update(func(d *Durable) error {
		if err := guestHabitat(d, *a, h.instance); err != nil {
			return err
		}
		if !visitorAtResident(d, *a, pair.Resident) {
			return errors.New("The participants are too far apart.")
		}
		f := d.Residents[pair.Resident]
		l := f.life()
		if l.Session != pair.ID {
			return errors.New("The resident is no longer available.")
		}
		if a.Trip.Experiences && pair.Kind != "farewell" {
			if err := queueVisitEvent(d, *a, kind, f.ID, nil); err != nil {
				return err
			}
		}
		chooseActivity(&f, &l, activity, "spend time with "+bounded(a.Trip.Appearance.Name, 60), "We reached the meeting point.", 13)
		l.Session, l.Partner = pair.ID, guestSlot(a.Trip.ID)
		sayEvent(&f, &l, en, de, true)
		if pair.Kind != "farewell" {
			key := guestKey(*a)
			if f.Relationships == nil {
				f.Relationships = map[string]int{}
			}
			if _, known := f.Relationships[key]; known || len(f.Relationships) < 128 {
				f.Relationships[key] = min(100, f.Relationships[key]+1)
			}
			f.remember("travel", "Spent time with "+bounded(a.Trip.Appearance.Name, 60)+" during a visit.", key, "private")
			if f.Relationships[key] >= 3 && hospitality(d).Invitations && (taste(f, "social") >= 17 || character(f, "friendly", "social", "curious")) {
				for _, p := range d.Projects {
					if isHouse(p) && p.Owner == f.ID && !communal(p) && houseSettings(p).Visitors == "friends" && d.Global.Invites[p.ID][key] != "-" {
						grantGuestInvitation(d, p, key, f.ID)
					}
				}
			}
		}
		f.setLife(l)
		if !stateFits(d.Config, f) {
			return errors.New("The resident has insufficient space for this experience.")
		}
		d.Residents[f.ID] = f
		return nil
	}); err != nil {
		return err
	}
	a.Name, a.Feedback, a.Welcomed = activity, "Interaction completed.", true
	if pair.Kind == "farewell" {
		a.Farewell = true
	}
	a.Scene.Speech, a.Scene.SpokenAt = en, now()
	a.Encounter.Complete = now() + 10
	a.Cooldown = now() + 12
	return nil
}

func autonomousWelcome(d *Durable, a guestActivity) Command {
	if !a.Trip.Social || !worldSettings(d).Autonomous || clutter(d).SocialMinutes == 0 || a.SocialAfter > now() || a.Cooldown > now() {
		return Command{}
	}
	remaining := a.Trip.Until - a.Trip.Now
	if a.Trip.Until > 0 && a.Trip.Now > 0 && (remaining < 14 || a.Farewell) {
		return Command{}
	}
	var peer Familiar
	best := -1
	for _, f := range d.Residents {
		if residentCanMeet(d, f, "meet") != nil {
			continue
		}
		score := f.Relationships[guestKey(a)]*3 + taste(f, "social") + int(seedOf(a.Trip.ID+f.ID, now()/60)%9)
		if score > best || score == best && f.ID < peer.ID {
			peer, best = f, score
		}
	}
	if peer.ID == "" {
		return Command{}
	}
	kind := "meet"
	if a.Trip.Until > 0 && a.Trip.Now > 0 && remaining <= 55 {
		kind = "farewell"
	} else if a.Welcomed {
		step := seedOf(a.Trip.ID+peer.ID, now()/30)
		if step%4 == 0 {
			return Command{}
		}
		if step%7 == 3 {
			var home Project
			for _, p := range d.Projects {
				if guestHouseAccess(d, a, p) == nil && (p.Owner == peer.ID || communal(p)) && (home.ID == "" || p.ID < home.ID) {
					home = p
				}
			}
			if home.ID != "" {
				return Command{ID: a.Trip.ID, Value: "visit-building", Target: home.ID}
			}
		}
		if step%5 == 1 && peer.Relationships[guestKey(a)] >= 3 && !worldSettings(d).Paused && a.Trip.Experiences && a.Trip.Souvenirs && hospitality(d).Gifts && d.Global.Gifts[a.Trip.ID].Object == "" {
			var item Toy
			for _, t := range d.Objects {
				if t.Owner == peer.ID && availableVisitObject(t) && contains([]string{"component", "crystal"}, t.Kind) && (item.ID == "" || t.ID < item.ID) {
					item = t
				}
			}
			if item.ID != "" {
				return Command{ID: a.Trip.ID, Value: "gift-offer", Other: peer.ID, Target: item.ID}
			}
		}
		kind = "talk-together"
		if taste(peer, "toy/ball") >= 15 && residentCanMeet(d, peer, "play-together") == nil {
			kind = "play-together"
		}
		if taste(peer, "explore") >= 15 && step%2 == 0 {
			kind = "explore-together"
		}
	}
	return Command{ID: a.Trip.ID, Value: kind, Other: peer.ID}
}

// Leave a single visitor-accessible find when resident projects have reserved
// all the supplies. This lane has a slower cooldown than project replenishment.
func visitorNeedsSupply(d *Durable, a guestActivity) bool {
	cfg := worldSettings(d)
	if !cfg.Autonomous || cfg.Discovery == 0 || !a.Trip.Experiences || !a.Trip.Social || !hospitality(d).Collect || now()-d.LastVisitorSupply < 90 {
		return false
	}
	for _, t := range d.Objects {
		if availableVisitObject(t) && t.Owner == "" {
			return false
		}
	}
	return true
}

func replenishVisitorResource(d *Durable, a guestActivity, host string) {
	if !visitorNeedsSupply(d, a) {
		return
	}
	kind := []string{"wood", "cloth", "crystal"}[seedOf(a.Trip.ID, now()/90)%3]
	if !canCreateObject(d, kind) {
		return
	}
	worldInit(d)
	at := visitorOffset(a.Position)
	t := Toy{ID: id(), Kind: kind, X: at[0], Y: at[1], Display: a.Display, Created: now(), Discovered: now()}.normal(host)
	d.Objects[t.ID] = t
	d.LastVisitorSupply = now()
}
