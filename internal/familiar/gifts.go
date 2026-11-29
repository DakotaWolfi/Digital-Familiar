package familiar

import (
	"errors"
	"sort"
)

type GiftOffer struct {
	Object, Name, From, To, Phase string
	Until                         int64
}

func offerGift(d *Durable, f *Familiar, l *Life, c Command, host string) (GiftOffer, error) {
	t := d.Objects[c.Other].normal(host)
	target, ok := d.Residents[c.Target]
	m := GiftOffer{t.ID, t.Name, f.ID, c.Target, "carrying", now() + 100}
	if !ok || target.ID == f.ID || t.ID == "" || t.Hidden || t.Locked || t.Favourite || t.Actor != "" || t.Owner != "" && t.Owner != f.ID || t.State == "buried" || t.State == "installed" {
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
		// Manual offers remain available for the owner to accept. An autonomous
		// visitor may accept after a visible greeting and a brief pause.
		if w.Source == "autonomous" && w.Expires-now() <= 24 && d.Work[g.ID].Kind == "" {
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
		w.ToX, w.ToY = t.X, t.Y
	} else if house.ID != "" {
		w.ToX, w.ToY = house.X, house.Y
	} else {
		if pid := d.HouseOccupants[g.ID]; pid != "" {
			interruptWork(d, f.ID)
			chooseActivity(f, l, "sitting", "finish the gift visit", "The house cannot receive visitors.", 8)
			return
		}
		to := d.Positions[g.ID]
		if to == [2]int{} {
			to = [2]int{500, 825}
		}
		w.ToX, w.ToY = min(1000, to[0]+28), to[1]
	}
	var x, y bool
	w.X, x = approach(w.X, w.ToX)
	w.Y, y = approach(w.Y, w.ToY)
	d.Positions[f.ID] = [2]int{w.X, w.Y}
	if t.State == "carried" {
		t.X, t.Y = w.X, w.Y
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
	delete(d.Work, f.ID)
	t.Owner, t.Actor, t.State, t.House, t.Touched = g.ID, "", "available", "", now()
	p, ok := nearbyHouse(d, t)
	if inside := d.Projects[d.HouseOccupants[g.ID]]; houseAccess(inside, g.ID) {
		p, ok = inside, true
	}
	if ok && storedRoom(d, p.ID) && (t.Kind != "pixel" || housePixelRoom(d, p.ID)) {
		t.State, t.House, t.X, t.Y, t.Display = "stored", p.ID, p.X, p.Y, p.Display
		logHouse(d, p.ID, g.ID, "received gift", t.Name)
	}
	d.Objects[t.ID] = t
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
		if t.ReservedFor != "" || t.Locked || t.Favourite || t.Hidden || t.Actor != "" || t.Owner != "" && t.Owner != f.ID || !contains([]string{"stored", "available"}, t.State) {
			continue
		}
		if t.Kind == "ball" && (ball.ID == "" || t.ID < ball.ID) {
			ball = t
		}
		if f.Relationships[other.ID] > 1 && (food(t.Kind) || t.Kind == "crystal" || t.Kind == "component") && (gift.ID == "" || t.ID < gift.ID) {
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
