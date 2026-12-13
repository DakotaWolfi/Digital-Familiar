package familiar

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
)

const personalPigmentKey = "pigment-reserve-v1"

type PigmentReserve struct {
	Balance Pigment
	Colours map[string]int `json:",omitempty"`
}

type PigmentRequest struct {
	Artist, Donor, House, Colour, Status string
	Remaining                            int
	Expires                              int64
}

type PigmentOverview struct {
	Legacy, Personal PigmentReserve
	Buildings        map[string]PigmentReserve
	Requests         []PigmentRequest
	Reserved         map[string]Pigment
}

func pigmentReserve(d *Durable, scope string) PigmentReserve {
	switch {
	case scope == "":
		return PigmentReserve{Balance: paintBalance(d), Colours: maps.Clone(d.FragmentColours)}
	case strings.HasPrefix(scope, "personal/"):
		var v PigmentReserve
		readPreference(d.Residents[strings.TrimPrefix(scope, "personal/")], personalPigmentKey, &v)
		return v
	default:
		v := d.PigmentBuildings[scope]
		v.Colours = maps.Clone(v.Colours)
		return v
	}
}

func setPigmentReserve(d *Durable, scope string, v PigmentReserve) error {
	switch {
	case scope == "":
		d.FragmentColours = v.Colours
		setPaintBalance(d, v.Balance)
	case strings.HasPrefix(scope, "personal/"):
		id := strings.TrimPrefix(scope, "personal/")
		f := d.Residents[id]
		if f.ID == "" {
			return errors.New("the owner of this portable reserve is away")
		}
		f.Preferences = maps.Clone(f.Preferences)
		writePreference(&f, personalPigmentKey, v)
		if !stateFits(d.Config, f) {
			return errors.New("the portable reserve is full")
		}
		d.Residents[id] = f
	default:
		if d.PigmentBuildings == nil {
			d.PigmentBuildings = make(map[string]PigmentReserve)
		}
		if v.Balance == (Pigment{}) && len(v.Colours) == 0 {
			delete(d.PigmentBuildings, scope)
		} else {
			d.PigmentBuildings[scope] = v
		}
	}
	return nil
}

func canUsePigments(d *Durable, actor, scope string) bool {
	if d.Residents[actor].ID == "" {
		return false
	}
	if scope == "" || scope == "personal/"+actor {
		return true
	}
	p := d.Projects[scope]
	if !houseAccess(p, actor) || p.Hidden || p.Locked {
		return false
	}
	if communal(p) {
		return gallery(p) || p.Kind == "community warehouse" && isHouse(p)
	}
	return p.Owner == actor
}

func reserveWithDrafts(d *Durable, scope string) Durable {
	v := pigmentReserve(d, scope)
	x := Durable{FragmentColours: v.Colours, PaintingDrafts: map[string]PaintingDraft{}}
	for id, draft := range d.PaintingDrafts {
		if draft.Reserve == scope {
			draft.Reserve = ""
			x.PaintingDrafts[id] = draft
		}
	}
	setPaintBalance(&x, v.Balance)
	return x
}

func reserveResult(x *Durable) PigmentReserve {
	return PigmentReserve{Balance: paintBalance(x), Colours: x.FragmentColours}
}

func reserveArtwork(d *Durable, t Toy, scope string) error {
	if scope == "" {
		return addPigment(d, t)
	}
	pool := reserveWithDrafts(d, scope)
	if err := creditArtworkPigment(&pool, t); err != nil {
		return err
	}
	if err := setPigmentReserve(d, scope, reserveResult(&pool)); err != nil {
		return err
	}
	delete(d.Objects, t.ID)
	d.Cycle.RecycledFragments += pool.Cycle.RecycledFragments
	return nil
}

func reserveColour(colour string) (Pigment, bool) {
	amount := int64(channelUnit * pigmentCoverage)
	switch colour {
	case "red":
		return Pigment{amount, 0, 0}, false
	case "green":
		return Pigment{0, amount, 0}, false
	case "blue":
		return Pigment{0, 0, amount}, false
	}
	b, err := hex.DecodeString(colour)
	if err != nil || len(b) != 3 || strings.ToLower(colour) != colour {
		return Pigment{}, false
	}
	return Pigment{int64(b[0]) * pigmentCoverage, int64(b[1]) * pigmentCoverage, int64(b[2]) * pigmentCoverage}, true
}

func mixedPigment(v PigmentReserve) Pigment {
	free := v.Balance
	for key, n := range v.Colours {
		unit, exact := reserveColour(key)
		if !exact {
			continue
		}
		for i, value := range unit {
			free[i] -= value * int64(n)
		}
	}
	return free
}

func transferPigment(d *Durable, source, destination, colour string, units int) error {
	unit, exact := reserveColour(colour)
	if source == destination || units < 1 || units > 4096 || !exact && unit == (Pigment{}) {
		return errors.New("choose a valid pigment transfer")
	}
	from := pigmentReserve(d, source)
	to := reserveWithDrafts(d, destination)
	free := from.Balance
	if exact {
		if from.Colours[colour] < units {
			return errors.New("the donor has too few exact colour units")
		}
		total, kinds := capacityExactColours(&to)
		if !kinds[colour] && len(kinds) >= maxColourKinds || total+units > maxColourPixels {
			return errors.New("the receiving colour reserve is full")
		}
	} else {
		free = mixedPigment(from)
	}
	var amount Pigment
	for i, b := range unit {
		amount[i] = b * int64(units)
		if amount[i] > free[i] {
			return errors.New("the donor has too little unreserved pigment")
		}
		from.Balance[i] -= amount[i]
	}
	if !creditPaint(&to, amount) {
		return errors.New("the receiving reserve is full")
	}
	if exact {
		from.Colours[colour] -= units
		if from.Colours[colour] == 0 {
			delete(from.Colours, colour)
		}
		if to.FragmentColours == nil {
			to.FragmentColours = map[string]int{}
		}
		to.FragmentColours[colour] += units
	}
	// Validate portable quotas for both sides before applying either write.
	for key, v := range map[string]PigmentReserve{source: from, destination: reserveResult(&to)} {
		if !strings.HasPrefix(key, "personal/") {
			continue
		}
		f := d.Residents[strings.TrimPrefix(key, "personal/")]
		if f.ID == "" {
			return errors.New("a portable reserve owner is away")
		}
		f.Preferences = maps.Clone(f.Preferences)
		writePreference(&f, personalPigmentKey, v)
		if !stateFits(d.Config, f) {
			return errors.New("a portable reserve is full")
		}
	}
	if err := setPigmentReserve(d, source, from); err != nil {
		return err
	}
	return setPigmentReserve(d, destination, reserveResult(&to))
}

func pigmentOverview(d *Durable, actor string) PigmentOverview {
	v := PigmentOverview{Legacy: pigmentReserve(d, ""), Buildings: map[string]PigmentReserve{}, Reserved: map[string]Pigment{}}
	if actor != "" {
		v.Personal = pigmentReserve(d, "personal/"+actor)
	}
	for id := range d.Projects {
		if canUsePigments(d, actor, id) {
			v.Buildings[id] = pigmentReserve(d, id)
		}
	}
	for _, draft := range d.PaintingDrafts {
		if draft.Reserve != "" && !canUsePigments(d, actor, draft.Reserve) {
			continue
		}
		amount := v.Reserved[draft.Reserve]
		for i, value := range draft.Budget {
			amount[i] += value
		}
		v.Reserved[draft.Reserve] = amount
	}
	for _, r := range d.PigmentRequests {
		if r.Expires > now() && (r.Artist == actor || r.Donor == actor) {
			v.Requests = append(v.Requests, r)
		}
	}
	return v
}

func pigmentCommand(d *Durable, c Command) error {
	if d.Residents[c.ID].ID == "" {
		return errors.New("select a local familiar")
	}
	personal := "personal/" + c.ID
	switch c.Value {
	case "pigment-reserve-recycle":
		t := d.Objects[c.Target]
		if !canUsePigments(d, c.ID, c.Other) || !c.Reserve || recyclingEligibility(d, t, c.ID).Reason != "" {
			return errors.New("confirm an eligible artwork and an authorized reserve")
		}
		return reserveArtwork(d, t, c.Other)
	case "pigment-transfer":
		if !canUsePigments(d, c.ID, c.Other) || !canUsePigments(d, c.ID, c.Target) || !c.Reserve {
			return errors.New("confirm the transfer between authorized reserves")
		}
		return transferPigment(d, c.Other, c.Target, c.Name, c.X)
	case "pigment-request":
		var request struct {
			Colour string
			Units  int
		}
		if json.Unmarshal([]byte(c.Text), &request) != nil {
			return errors.New("invalid pigment request")
		}
		return requestPigment(d, c.ID, c.Target, c.Other, request.Colour, request.Units)
	case "pigment-cancel", "pigment-refuse", "pigment-gift":
		artist := c.Target
		if c.Value == "pigment-cancel" {
			artist = c.ID
		}
		r := d.PigmentRequests[artist]
		if r.Status != "pending" || r.Expires <= now() || c.Value != "pigment-cancel" && r.Donor != c.ID {
			return errors.New("pigment request unavailable")
		}
		if c.Value == "pigment-gift" {
			return giftRequestedPigment(d, r, personal, c.X)
		}
		r.Status = "cancelled"
		if c.Value == "pigment-refuse" {
			r.Status = "refused"
		}
		d.PigmentRequests[artist] = r
		return nil
	}
	return errors.New("unknown pigment operation")
}

func requestPigment(d *Durable, artist, donor, house, colour string, units int) error {
	unit, exact := reserveColour(colour)
	if artist == donor || d.Residents[donor].ID == "" || !canUsePigments(d, artist, house) || !exact && unit == (Pigment{}) || units < 1 || units > 4096 {
		return errors.New("choose a local donor, colour and quantity")
	}
	old := d.PigmentRequests[artist]
	if old.Expires > now() {
		return errors.New("a request is already pending or in cooldown")
	}
	if d.PigmentRequests == nil {
		d.PigmentRequests = map[string]PigmentRequest{}
	}
	for k, r := range d.PigmentRequests {
		if r.Expires <= now() {
			delete(d.PigmentRequests, k)
		}
	}
	if len(d.PigmentRequests) >= 64 {
		return errors.New("too many active pigment requests")
	}
	d.PigmentRequests[artist] = PigmentRequest{Artist: artist, Donor: donor, House: house, Colour: colour, Remaining: units, Status: "pending", Expires: now() + 2*cycleHour}
	return nil
}

func giftRequestedPigment(d *Durable, r PigmentRequest, source string, units int) error {
	if units < 1 || units > r.Remaining || !canUsePigments(d, r.Artist, r.House) {
		return errors.New("choose a valid quantity and receiving reserve")
	}
	if err := transferPigment(d, source, r.House, r.Colour, units); err != nil {
		return err
	}
	r.Remaining -= units
	if r.Remaining == 0 {
		r.Status = "fulfilled"
	}
	d.PigmentRequests[r.Artist] = r
	return nil
}

func recycleLifecycleArtwork(d *Durable, t Toy, actor string) error {
	scope := t.House
	if !canUsePigments(d, actor, scope) {
		scope = ""
	}
	return reserveArtwork(d, t, scope)
}

func planPigmentSharing(d *Durable, f *Familiar, l *Life) bool {
	if !worldSettings(d).Autonomous || l.Energy < 44 || l.Partner != "" || l.Session != "" ||
		l.Cooldown["pigment sharing"] > now() || contains([]string{"sleeping", "resting", "eating", "playing"}, f.Schedule.Activity) {
		return false
	}
	l.Cooldown["pigment sharing"] = now() + 600
	scope := "personal/" + f.ID
	keys := slices.Sorted(maps.Keys(d.PigmentRequests))
	for _, artist := range keys {
		r := d.PigmentRequests[artist]
		if r.Donor != f.ID || r.Status != "pending" || r.Expires <= now() || f.Relationships[r.Artist] < 3 {
			continue
		}
		unit, exact := reserveColour(r.Colour)
		balance := pigmentReserve(d, scope)
		gift := min(5, r.Remaining)
		if exact {
			gift = min(gift, max(0, balance.Colours[r.Colour]-16))
		} else {
			free := mixedPigment(balance)
			for ch, n := range unit {
				if n > 0 {
					gift = min(gift, max(0, int(free[ch]/n)-8))
				}
			}
		}
		if gift > 0 && giftRequestedPigment(d, r, scope, gift) == nil {
			f.Preferences = d.Residents[f.ID].Preferences
			return cycleActivity(f, l, "organising", "share pigment with a friend")
		}
	}
	if d.PigmentRequests[f.ID].Expires > now() || d.PaintingDrafts[f.ID].Canvas != "" ||
		!character(*f, "creative", "kreativ", "artistic", "künstlerisch") {
		return false
	}
	house := d.HouseOccupants[f.ID]
	if !canUsePigments(d, f.ID, house) || !paintingVenue(d.Projects[house], f.ID) {
		return false
	}
	local := pigmentReserve(d, house).Balance
	legacy := paintBalance(d)
	if local[0]+local[1]+local[2] >= 8*pigmentCoverage*channelUnit || legacy[0]+legacy[1]+legacy[2] >= 8*pigmentCoverage*channelUnit {
		return false
	}
	colour := "blue"
	if l.Habits["colour/c96259"] > l.Habits["colour/629bbd"] {
		colour = "red"
	}
	unit, _ := reserveColour(colour)
	donor := preferredFriend(d, *f, func(g Familiar) bool {
		if f.Relationships[g.ID] < 3 {
			return false
		}
		free := mixedPigment(pigmentReserve(d, "personal/"+g.ID))
		for i, v := range unit {
			if v > 0 && free[i] < v*9 {
				return false
			}
		}
		return true
	})
	if donor.ID == "" || requestPigment(d, f.ID, donor.ID, house, colour, 5) != nil {
		return false
	}
	return cycleActivity(f, l, "thinking", "ask a friend for pigment")
}

// Count reserved exact units against capacity until the painting settles.
func capacityExactColours(d *Durable) (int, map[string]bool) {
	total := 0
	kinds := map[string]bool{}
	for key, n := range d.FragmentColours {
		total += n
		kinds[key] = true
	}
	for _, draft := range d.PaintingDrafts {
		if draft.Reserve != "" {
			continue
		}
		for key, n := range draft.Colours {
			total += n
			kinds[key] = true
		}
	}
	return total, kinds
}
