package familiar

import (
	"errors"
	"fmt"
	"sort"
)

type GiftOffer struct {
	Object, Name, From, To, Phase string
	Until                         int64
}

func offerGift(d *Durable, f *Familiar, l *Life, c Command, host string) (GiftOffer, error) {
	if fragmentDisplayed(d, c.Other) {
		return GiftOffer{}, errors.New("disassemble the artwork before moving a fragment")
	}
	t := d.Objects[c.Other].normal(host)
	target, ok := d.Residents[c.Target]
	m := GiftOffer{t.ID, t.Name, f.ID, c.Target, "carrying", now() + 100}
	if !ok || target.ID == f.ID || t.ID == "" || t.Hidden || t.Locked || t.Favourite || t.Actor != "" || t.Owner != "" && t.Owner != f.ID || t.State == "buried" || t.State == "installed" || len(contentsOf(d, t.ID)) != 0 {
		return m, errors.New("choose an eligible gift and a local recipient")
	}
	if _, busy := d.Work[f.ID]; busy || l.Session != "" {
		return m, errors.New("the giver is currently busy")
	}
	leaveHouse(d, f.ID)
	if e := beginWork(d, f, l, t, target.ID, "gift"); e != nil {
		return m, e
	}
	w := d.Work[f.ID]
	w.Expires = m.Until
	d.Work[f.ID] = w
	return m, nil
}
func tickGift(d *Durable, f *Familiar, l *Life, w Work, host string) {
	t, ok := d.Objects[w.Object]
	g, here := d.Residents[w.Project]
	if !ok || !here || t.Actor != f.ID || now() >= w.Expires {
		interruptWork(d, f.ID)
		chooseActivity(f, l, "sitting", "finish the gift visit", "I kept the possession.", 8)
		return
	}
	if w.Phase == "offered" {
		if !residentGiftAtRecipient(d, w, *f, g) {
			w.Phase, w.Expires = "gift-carry", now()+55
			d.Work[f.ID] = w
			leaveHouse(d, f.ID)
			taskActivity(f, l, "carrying", "bring "+t.Name+" to "+g.Name, "My friend moved. I’ll bring the gift over.")
			return
		}
		// Manual offers remain available for the owner to accept. An autonomous
		// visitor may accept after a visible greeting and a brief pause.
		if w.Source == "autonomous" && w.Expires-now() <= 24 && residentCanAcceptGift(d, g) {
			if !wantsAutonomousGift(d, t, g) {
				interruptWork(d, f.ID)
				chooseActivity(f, l, "sitting", "finish the gift visit", "I kept the possession.", 8)
				return
			}
			f.setLife(*l)
			d.Residents[f.ID] = *f
			if respondGift(d, Command{ID: g.ID, Target: f.ID, Other: t.ID, Reserve: true}) == nil {
				*f = d.Residents[f.ID]
				*l = f.life()
				taskActivity(f, l, "happy", "finish the gift visit", "They liked the gift.")
				return
			}
		}
		f.Schedule.Next = now() + 3
		return
	}
	house := residentHouse(d, f.ID, g.ID)
	if w.Phase == "approach" {
		w.ToX, w.ToY, w.Display = t.X, t.Y, t.Display
	} else if house.ID != "" {
		w.ToX, w.ToY, w.Display = house.X, house.Y, house.Display
	} else {
		if pid := d.HouseOccupants[g.ID]; pid != "" {
			interruptWork(d, f.ID)
			chooseActivity(f, l, "sitting", "finish the gift visit", "The house cannot receive visitors.", 8)
			return
		}
		to, display := residentLocation(d, g.ID)
		to = visitorOffset(to)
		w.ToX, w.ToY, w.Display = to[0], to[1], display
	}
	var x, y bool
	w.X, x = approach(w.X, w.ToX)
	w.Y, y = approach(w.Y, w.ToY)
	d.Positions[f.ID] = [2]int{w.X, w.Y}
	if t.State == "carried" {
		t.X, t.Y, t.Display = w.X, w.Y, w.Display
		d.Objects[t.ID] = t
	}
	f.Schedule.Next = now() + 3
	if x && y {
		if w.Phase == "approach" {
			w.Phase = "gift-carry"
			t.State = "carried"
			d.Objects[t.ID] = t
			taskActivity(f, l, "carrying", "bring "+t.Name+" to "+g.Name, "I am carrying a gift.")
		} else {
			if w.Phase == "gift-carry" {
				w.Phase = "gift-ready"
				d.Work[f.ID] = w
				return
			}
			if !residentCanAcceptGift(d, g) {
				d.Work[f.ID] = w
				return
			}
			if house.ID != "" {
				if enterHouse(d, *f, house) != nil {
					interruptWork(d, f.ID)
					return
				}
				f.remember("visit", "Visited "+house.Name+" to deliver a gift.", house.ID, "private")
			}
			w.Phase = "offered"
			w.Expires = now() + 30
			taskActivity(f, l, "greeting", "offer "+t.Name, "I brought a gift.")
			sayEvent(f, l, "I brought you "+t.Name+"!", "Ich habe dir etwas mitgebracht: "+german(t.Name)+"!", true)
		}
	}
	d.Work[f.ID] = w
}
func residentCanAcceptGift(d *Durable, g Familiar) bool {
	return d.Work[g.ID].Phase == "" && availableForPair(g, "greet")
}

func residentGiftAtRecipient(d *Durable, w Work, f, g Familiar) bool {
	if inside := d.HouseOccupants[g.ID]; inside != "" {
		return d.HouseOccupants[f.ID] == inside && canVisit(d, f, d.Projects[inside]) == nil
	}
	at, display := residentLocation(d, g.ID)
	return d.HouseOccupants[f.ID] == "" && display == w.Display && nearby([2]int{w.X, w.Y}, at, 116)
}

// A gift uses the recipient’s physical storage space and category. The
// search skips full or inaccessible homes and does not change item custody.
func giftStorage(d *Durable, item Toy, recipient string) (Project, bool) {
	item.Owner, item.Gift = recipient, true
	if p := d.Projects[d.HouseOccupants[recipient]]; houseAccess(p, recipient) && !p.Hidden && !p.Locked && canStore(d, p.ID, storedAt(item, p.ID)) {
		return p, true
	}
	return storageDestination(d, item, recipient)
}

func wantsAutonomousGift(d *Durable, t Toy, recipient Familiar) bool {
	if requiredCycleMaterial(d, t.Kind) {
		return false
	}
	for _, existing := range d.Objects {
		if existing.Owner == recipient.ID && existing.Gift && existing.Kind == t.Kind {
			return false
		}
	}
	for _, existing := range inventory(recipient) {
		if existing.Gift && existing.Kind == t.Kind {
			return false
		}
	}
	_, fits := giftStorage(d, t, recipient.ID)
	return fits
}

func respondGift(d *Durable, c Command) error {
	w, ok := d.Work[c.Target]
	f, from := d.Residents[c.Target]
	g, to := d.Residents[c.ID]
	t, exists := d.Objects[c.Other]
	if !ok || !from || !to || !exists || w.Kind != "gift" || w.Phase != "offered" || w.Expires <= now() || w.Project != g.ID || t.ID != w.Object || t.Actor != f.ID {
		return errors.New("gift is no longer available")
	}
	if !c.Reserve {
		interruptWork(d, f.ID)
		return nil
	}
	if !residentCanAcceptGift(d, g) || !residentGiftAtRecipient(d, w, f, g) {
		return fmt.Errorf("%s is busy or too far away to accept the gift", g.Name)
	}
	original := t
	p, hasStorage := giftStorage(d, t, g.ID)
	if w.Source == "autonomous" && !hasStorage {
		return errors.New("The recipient has no storage space for this gift.")
	}
	t.Gift, t.Stack, t.Interior = true, "", nil
	t.Owner, t.Actor, t.State, t.House, t.Touched, t.Shared = g.ID, "", "available", "", now(), false
	if hasStorage {
		t.State, t.House, t.X, t.Y, t.Display = "stored", p.ID, p.X, p.Y, p.Display
	}
	if t.State == "available" && !looseRoom(d, t.Kind, t.ID) && !chargesLoose(d, original) {
		return errors.New("There is no room to put down the gift.")
	}
	// The autonomous tick also calls this function. Stage the relationships
	// and memories before mutating the world so admission failure keeps custody.
	f, g = copyState(f), copyState(g)
	l := g.life()
	learn(&l, "collect", 1)
	if d.Work[g.ID].Kind == "" && l.Session == "" && !contains([]string{"sleeping", "resting"}, g.Schedule.Activity) {
		chooseActivity(&g, &l, "receiving gift", "admire my gift", "A friend brought me a gift.", 12)
	}
	sayEvent(&g, &l, "Thank you for the gift!", "Danke für das Geschenk!", true)
	g.setLife(l)
	f.Relationships[g.ID] = min(100, f.Relationships[g.ID]+2)
	g.Relationships[f.ID] = min(100, g.Relationships[f.ID]+2)
	f.remember("gift", "Gave "+t.Name+" to "+g.Name+".", g.ID, "private")
	g.remember("gift", "Received "+t.Name+" from "+f.Name+".", f.ID, "private")
	if !stateFits(d.Config, f) || !stateFits(d.Config, g) {
		return errors.New("gift exceeds resident state quota")
	}
	delete(d.Work, f.ID)
	d.Objects[t.ID] = t
	if hasStorage {
		logHouse(d, p.ID, g.ID, "received gift", t.Name)
	}
	d.Residents[f.ID], d.Residents[g.ID] = f, g
	return nil
}
func listGifts(d *Durable) []GiftOffer {
	var v []GiftOffer
	for fid, w := range d.Work {
		if w.Kind == "gift" {
			if t, ok := d.Objects[w.Object]; ok {
				v = append(v, GiftOffer{t.ID, t.Name, fid, w.Project, w.Phase, w.Expires})
			}
		}
	}
	sort.Slice(v, func(i, j int) bool { return v[i].Object < v[j].Object })
	return v
}
func socialInitiative(d *Durable, f *Familiar, l *Life, host string) bool {
	l.SocialStatus = "Waiting for a social opportunity."
	if !worldSettings(d).Autonomous || clutter(d).SocialMinutes == 0 {
		l.SocialStatus = "Autonomous social activities are disabled."
		return false
	}
	if l.Energy < 42 || l.Session != "" || l.Partner != "" || contains([]string{"sleeping", "resting", "eating"}, f.Schedule.Activity) {
		l.SocialStatus = "The familiar is busy or resting."
		return false
	}
	if l.Cooldown["initiative"] > now() || f.Schedule.Steps < 4 {
		return false
	}
	c := clutter(d)
	delay := int64(c.SocialMinutes) * 60
	rhythm := worldSettings(d).Rhythm
	if rhythm == "relaxed" {
		delay *= 2
	} else if rhythm == "lively" {
		delay = max(60, delay*3/4)
	}
	other := preferredFriend(d, *f, func(g Familiar) bool {
		return g.life().Energy >= 32 && availableForPair(g, "play") && d.Work[g.ID].Kind == ""
	})
	if other.ID == "" {
		l.SocialStatus = "No available local friend."
		l.Cooldown["initiative"] = now() + min(45, delay)
		return false
	}
	l.Cooldown["initiative"] = now() + delay
	l.SocialStatus = "Looking for a gift, an open home or a ball."
	var ball, gift Toy
	for _, t := range d.Objects {
		if (t.ReservedFor != "" || t.SupplyFor != "") || t.Pinned || t.Gift || t.Locked || t.Favourite || t.Hidden || t.Actor != "" || t.Owner != "" && t.Owner != f.ID || !contains([]string{"stored", "available"}, t.State) {
			continue
		}
		if t.Kind == "ball" && (ball.ID == "" || t.ID < ball.ID) {
			ball = t
		}
		if f.Relationships[other.ID] > 1 && (food(t.Kind) || t.Kind == "crystal" || t.Kind == "component") && (gift.ID == "" || t.ID < gift.ID) && wantsAutonomousGift(d, t, other) {
			gift = t
		}
	}
	decision := seedOf(f.ID, f.Schedule.Steps)
	if gift.ID != "" && (decision%3 == 0 || ball.ID == "") {
		if _, e := offerGift(d, f, l, Command{Other: gift.ID, Target: other.ID}, host); e == nil {
			w := d.Work[f.ID]
			w.Source = "autonomous"
			d.Work[f.ID] = w
			l.SocialStatus = "Taking a gift to a friend."
			return true
		}
	}
	if pid := d.HouseOccupants[other.ID]; pid != "" && (decision%2 == 0 || ball.ID == "") {
		if startVisit(d, f, l, d.Projects[pid], "") == nil {
			l.SocialStatus = "Visiting a friend at home."
			return true
		}
	}
	if ball.ID == "" || !looseRoom(d, "ball", ball.ID) && ball.House != "" {
		return false
	}
	stored := ball
	if ball.House != "" {
		p := d.Projects[ball.House]
		if !houseAccess(p, f.ID) {
			return false
		}
		ball.State, ball.House, ball.X, ball.Y = "available", "", p.X, p.Y
		d.Objects[ball.ID] = ball
	}
	f.setLife(*l)
	d.Residents[f.ID] = *f
	if _, e := startFetch(d, Command{ID: f.ID, Other: ball.ID, Hosts: []string{other.ID}}, host); e != nil {
		d.Objects[stored.ID] = stored
		return false
	}
	if stored.House != "" {
		logHouse(d, stored.House, f.ID, "retrieved", stored.Name)
	}
	*f = d.Residents[f.ID]
	*l = f.life()
	l.SocialStatus = "Playing fetch with a friend."
	learn(l, "social", 2)
	learn(l, "toy/ball", 2)
	return true
}
