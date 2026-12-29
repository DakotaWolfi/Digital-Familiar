package familiar

import "sort"

// The pantry closes the household economy. Surplus supplies are traded for
// meals and meals are eaten, so finds leave the world as well as entering it.
const (
	hungerSeconds = 40 // one appetite point
	hungry        = 45
	famished      = 75
	tradeSize     = 3
)

var pantryFoods = []string{"cookie", "biscuit", "fruit", "moonberry", "treat"}
var identifiableFinds = []string{"stone", "metal", "crystal", "component", "board"}

func advanceAppetite(l *Life) {
	at := now()
	if l.HungerAt == 0 || at < l.HungerAt {
		l.Appetite, l.HungerAt = boundNeed(l.Appetite+3), at
		return
	}
	points := (at - l.HungerAt) / hungerSeconds
	l.HungerAt += points * hungerSeconds
	l.Appetite = boundNeed(l.Appetite + int(min(points, 100)))
}

func mealSize(kind string) int {
	if kind == "food bowl" {
		return 70
	}
	return 42
}

func protectedMeal(t Toy) bool {
	return t.Pinned || t.Favourite || t.Gift || t.Hidden || t.Locked || t.Actor != "" || t.ReservedFor != "" || t.SupplyFor != ""
}

func edibleBy(d *Durable, f Familiar, t Toy) bool {
	if !food(t.Kind) || protectedMeal(t) || t.Owner != "" && t.Owner != f.ID && !t.Shared {
		return false
	}
	return t.State == "available" || t.State == "stored" && t.House != "" && houseAccess(d.Projects[t.House], f.ID)
}

func pantryServings(d *Durable, f Familiar) int {
	n := 0
	for _, t := range d.Objects {
		if edibleBy(d, f, t) {
			n++
		}
	}
	return n
}

// householdKeep is the working stock of a kind that is never traded away.
func householdKeep(d *Durable, kind string) int {
	if contains(reserveMaterials, kind) {
		return 4 + min(len(d.Residents), 6)
	}
	return max(2, min(len(d.Residents), 4))
}

func tradable(t Toy) bool {
	return (compatibleMaterial(t) || t.Kind == "decoration" || t.Kind == "unknown") && t.Kind != "rare collectible" && (t.Improvement == nil || t.Kind == "decoration") &&
		!t.Gift && !t.Pinned && !t.Favourite && !t.Locked && !t.Hidden && t.CraftedBy == "" && t.PixelSize == 0
}

func surplusTrade(d *Durable, f Familiar) []Toy {
	stock, offers := map[string]int{}, map[string][]Toy{}
	for _, t := range d.Objects {
		if !tradable(t) || !inactivePossession(d, t) {
			continue
		}
		stock[t.Kind]++
		if lifecycleEligible(d, f, t) && !residentReserve(d, t) && !artworkAttachment(f, t.ID) && len(contentsOf(d, t.ID)) == 0 {
			offers[t.Kind] = append(offers[t.Kind], t)
		}
	}
	var best []Toy
	score := 0
	for kind, items := range offers {
		excess := min(len(items), stock[kind]-householdKeep(d, kind))
		if excess < 1 {
			continue
		}
		loose := 0
		for _, t := range items {
			if t.State == "available" {
				loose++
			}
		}
		// Clear the floor before emptying shelves.
		n := excess + 100*min(loose, excess)
		if n < score || n == score && len(best) > 0 && kind > best[0].Kind {
			continue
		}
		sort.Slice(items, func(i, j int) bool {
			if (items[i].State == "available") != (items[j].State == "available") {
				return items[i].State == "available"
			}
			return items[i].ID < items[j].ID
		})
		best, score = items[:min(excess, tradeSize)], n
	}
	return best
}

func favouriteFood(f Familiar, l *Life, seed uint32) string {
	best := pantryFoods[seed%uint32(len(pantryFoods))]
	if seed%2 == 0 {
		return best // Keep some variety on the menu.
	}
	for _, kind := range pantryFoods {
		if l.FoodLikes[kind] > l.FoodLikes[best] {
			best = kind
		}
	}
	return best
}

// serveMeal sets food down beside the familiar, or in an accessible pantry
// when the floor is full.
func serveMeal(d *Durable, f Familiar, kind, host string) (Toy, bool) {
	at, display := residentLocation(d, f.ID)
	t := Toy{ID: id(), Kind: kind, X: min(990, at[0]+30), Y: at[1], Display: display, Created: now(), Discovered: now(), FoundBy: f.Name}.normal(host)
	if canCreateObject(d, kind) {
		d.Objects[t.ID] = t
		return t, true
	}
	if len(d.Objects) >= worldObjectLimit {
		return t, false
	}
	p, ok := storageDestination(d, t, f.ID)
	if !ok {
		return t, false
	}
	t = storageOwner(p, t, f.ID)
	t.Shared, t.X, t.Y, t.Display = true, p.X, p.Y, p.Display
	d.Objects[t.ID] = t
	return t, true
}

func planPantry(d *Durable, f *Familiar, l *Life, host string) bool {
	cfg, world := habitatSettings(d), worldSettings(d)
	if !cfg.Feeding || !world.Autonomous || l.Energy < 20 || l.Partner != "" || l.Session != "" || l.Cooldown["pantry"] > now() ||
		contains([]string{"sleeping", "resting", "eating", "settling"}, f.Schedule.Activity) {
		return false
	}
	l.Cooldown["pantry"] = now() + 60
	servings := pantryServings(d, *f)
	if servings >= len(d.Residents)+1 {
		return false
	}
	seed := seedOf(f.ID+"/pantry", now())
	kind := favouriteFood(*f, l, seed)
	if !clutter(d).DisableLifecycleRecycling {
		items := surplusTrade(d, *f)
		if len(items) == tradeSize || len(items) > 0 && servings == 0 {
			for _, t := range items {
				delete(d.Objects, t.ID)
			}
			if _, ok := serveMeal(d, *f, kind, host); ok {
				d.Cycle.SuppliesTraded += int64(len(items))
				d.Cycle.MealsServed++
				l.Cooldown["pantry"] = now() + 180
				chooseActivity(f, l, "organising", "trade spare supplies for food", "We had more than we could use, so I swapped some for a meal.", 9)
				sayEvent(f, l, "I swapped our spare "+items[0].Name+" for a snack.", "Ich habe Überzähliges gegen einen Snack getauscht: "+german(items[0].Name)+".", false)
				return true
			}
			for _, t := range items {
				d.Objects[t.ID] = t
			}
		}
	}
	// Foraging is a fallback, so an empty household cannot starve.
	if servings > 0 || l.Appetite < hungry || !cfg.FoodDiscovery || world.Discovery == 0 {
		return false
	}
	if _, ok := serveMeal(d, *f, kind, host); !ok {
		return false
	}
	d.Cycle.MealsServed++
	l.Cooldown["pantry"] = now() + 600
	chooseActivity(f, l, "looking around", "forage for something to eat", "I was hungry and followed my nose.", 8)
	return true
}

func noticeHunger(f *Familiar, l *Life) {
	if l.Appetite < famished || l.Cooldown["hungry"] > now() {
		return
	}
	l.Cooldown["hungry"] = now() + 900
	f.Emotion = "hungry"
	sayEvent(f, l, "My tummy is rumbling…", "Mein Bauch knurrt …", true)
}

// Keep a couple of recent keepsakes of each everyday kind. Older ones return
// to ordinary use. Owner favourites, pins and locks are never reclassified.
func settleKeepsakes(d *Durable) {
	if clutter(d).DisableLifecycleRecycling {
		return
	}
	type shelf struct{ owner, kind string }
	gifts := map[shelf][]Toy{}
	for _, t := range d.Objects {
		if !t.Gift || t.Pinned || t.Favourite || !inactivePossession(d, t) || !(compatibleMaterial(t) || food(t.Kind)) || now()-lastTouched(t) < cycleDay {
			continue
		}
		key := shelf{t.Owner, t.Kind}
		gifts[key] = append(gifts[key], t)
	}
	for key, items := range gifts {
		keep := 2
		if food(key.kind) {
			keep = 0
		}
		sort.Slice(items, func(i, j int) bool {
			if (items[i].State == "stored") != (items[j].State == "stored") {
				return items[i].State == "stored"
			}
			a, b := lastTouched(items[i]), lastTouched(items[j])
			return a > b || a == b && items[i].ID < items[j].ID
		})
		for _, t := range items[min(keep, len(items)):] {
			t.Gift = false
			d.Objects[t.ID] = t
		}
	}
}

// An unidentified find turns out to be whatever the household has least of.
func identifyFind(d *Durable, t Toy) string {
	best, least := "", 0
	start := seedOf(t.ID, 0)
	for i := range identifiableFinds {
		kind := identifiableFinds[(uint32(i)+start)%uint32(len(identifiableFinds))]
		if n := householdKind(d, kind); best == "" || n < least {
			best, least = kind, n
		}
	}
	return best
}

func usefulUnknown(d *Durable) bool {
	for _, kind := range identifiableFinds {
		if householdKind(d, kind) < householdKeep(d, kind) {
			return true
		}
	}
	return false
}
