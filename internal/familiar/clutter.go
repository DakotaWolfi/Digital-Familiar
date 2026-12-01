package familiar

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type Clutter struct {
	SocialMinutes                                                                  int
	Loose, Materials, Electronics, Food, Toys, Decorations, Pixels, Buried, Stored int
	RetentionHours                                                                 int
	Automatic, HideObjects                                                         bool
}

func clutter(d *Durable) Clutter {
	if d.Clutter != nil {
		return *d.Clutter
	}
	return Clutter{Loose: 25, Materials: 14, Electronics: 10, Food: 8, Toys: 6, Decorations: 8, Pixels: 12, Buried: 16, Stored: 120, RetentionHours: 72, SocialMinutes: 8}
}
func objectCategory(kind string) string {
	switch {
	case food(kind):
		return "food"
	case specialResource(kind) || contains([]string{"circuit", "led", "radio", "robot", "sign"}, kind):
		return "electronics"
	case contains([]string{"ball", "puzzle", "cushion"}, kind):
		return "toys"
	case kind == "pixel":
		return "pixels"
	case contains([]string{"wood", "metal", "stone", "cloth", "crystal", "unknown"}, kind):
		return "materials"
	default:
		return "decorations"
	}
}
func (v Clutter) cap(group string) int {
	switch group {
	case "food":
		return v.Food
	case "electronics":
		return v.Electronics
	case "toys":
		return v.Toys
	case "pixels":
		return v.Pixels
	case "materials":
		return v.Materials
	default:
		return v.Decorations
	}
}
func isLoose(t Toy) bool { return t.State != "stored" && t.State != "buried" && t.State != "installed" }

// A borrowed stored object keeps its storage slot until the work finishes.
// Materials checked into a project are charged to the stage's bounded recipe.
func chargesLoose(d *Durable, t Toy) bool {
	if !isLoose(t) || t.ReservedFor != "" && d.Projects[t.ReservedFor].ID != "" || t.SupplyCache && t.SupplyFor != "" {
		return false
	}
	w := d.Work[t.Actor]
	return t.Actor == "" || w.Object != t.ID || w.ReturnState != "stored"
}

func looseUsage(d *Durable, ignore string) (int, map[string]int) {
	all, categories := 0, map[string]int{}
	count := func(t Toy) {
		if t.ID != ignore && chargesLoose(d, t) {
			all++
			categories[objectCategory(t.Kind)]++
		}
	}
	for _, t := range d.Objects {
		count(t)
	}
	if d.Global != nil {
		for _, e := range d.Global.Events {
			if e.Escrow != nil {
				count(*e.Escrow)
			}
			if e.Experience.Kind == "gift-out" {
				count(Toy{ID: e.Experience.Item, Kind: e.Experience.Type})
			}
		}
	}
	return all, categories
}

func looseLimit(d *Durable) int { return min(clutter(d).Loose, worldSettings(d).Limit) }

func looseCapacity(d *Durable, kind, ignore string) error {
	limits := clutter(d)
	all, categories := looseUsage(d, ignore)
	if all >= looseLimit(d) {
		return fmt.Errorf("loose object limit reached (%d/%d)", all, looseLimit(d))
	}
	group := objectCategory(kind)
	if n := categories[group]; n >= limits.cap(group) {
		return fmt.Errorf("loose %s limit reached (%d/%d)", group, n, limits.cap(group))
	}
	return nil
}
func looseRoom(d *Durable, kind, ignore string) bool { return looseCapacity(d, kind, ignore) == nil }
func canCreateObject(d *Durable, kind string) bool   { return looseRoom(d, kind, "") }
func storedRoom(d *Durable, p string) bool           { return storedRoomReplacing(d, p, "") }
func storedRoomReplacing(d *Durable, p, replaced string) bool {
	total, inHouse := 0, 0
	for _, w := range d.Work {
		if w.ReturnState == "stored" {
			total++
			if w.ReturnHouse == p {
				inHouse++
			}
		}
	}
	for _, t := range d.Objects {
		if t.State == "stored" || t.State == "installed" {
			total++
			if t.House == p {
				inHouse++
			}
		}
	}
	if replaced != "" {
		total--
		if replaced == p {
			inHouse--
		}
	}
	return total < clutter(d).Stored && (p == "" || inHouse < houseSettings(d.Projects[p]).Storage)
}
func lastTouched(t Toy) int64 { return max(t.Created, t.Discovered, t.Touched, t.Moved) }
func protectedObject(d *Durable, t Toy) bool {
	if t.ReservedFor != "" || t.SupplyFor != "" || t.Hidden || t.Locked || t.Favourite || t.Owner != "" || t.Actor != "" || t.Structure || t.Kind == "rare collectible" || !isLoose(t) {
		return true
	}
	for _, p := range d.Projects {
		if !p.Paused && p.Finished == 0 && wantedMaterials(p, recipe(d, p.Kind))[t.Kind] > 0 {
			return true
		}
	}
	return false
}

type CleanupPreview struct {
	Count, Protected, Stored, Loose int
	IDs                             []string
	Token                           string
}

func cleanupSelection(d *Durable, c Command) CleanupPreview {
	var v CleanupPreview
	for _, raw := range d.Objects {
		t := raw.normal("")
		if t.State == "stored" || t.State == "installed" {
			v.Stored++
		}
		if !chargesLoose(d, t) {
			continue
		}
		v.Loose++
		matches := false
		switch c.Name {
		case "food":
			matches = food(t.Kind) && now()-lastTouched(t) >= int64(clutter(d).RetentionHours)*3600
		case "materials":
			matches = contains([]string{"materials", "electronics"}, objectCategory(t.Kind))
		case "toys", "pixels":
			matches = objectCategory(t.Kind) == c.Name
		case "unowned":
			matches = t.Owner == ""
		case "region":
			matches = t.X >= c.X && t.X <= min(1000, c.X+250) && t.Y >= c.Y && t.Y <= min(1000, c.Y+250)
		case "all", "store":
			matches = true
		}
		if matches {
			if protectedObject(d, t) {
				v.Protected++
				continue
			}
			v.IDs = append(v.IDs, t.ID)
		}
	}
	sort.Strings(v.IDs)
	v.Count = len(v.IDs)
	v.Token = digest([]byte(c.Name + "/" + strings.Join(v.IDs, ",")))
	return v
}
func editableClutter(d *Durable, text string) (Clutter, error) {
	var cfg Clutter
	if json.Unmarshal([]byte(text), &cfg) != nil || cfg.RetentionHours < 1 || cfg.RetentionHours > 8760 || cfg.SocialMinutes < 0 || cfg.SocialMinutes > 1440 {
		return cfg, errors.New("invalid cleanup limits")
	}
	for _, n := range []int{cfg.Loose, cfg.Materials, cfg.Electronics, cfg.Food, cfg.Toys, cfg.Decorations, cfg.Pixels, cfg.Buried, cfg.Stored} {
		if n < 0 || n > 256 {
			return cfg, errors.New("invalid cleanup limits")
		}
	}
	d.Clutter = &cfg
	return cfg, nil
}
func cleanupObjects(d *Durable, c Command) (CleanupPreview, error) {
	v := cleanupSelection(d, c)
	if !c.Reserve || c.Text != v.Token {
		return v, errors.New("review the cleanup preview and confirm again")
	}
	for _, id := range v.IDs {
		t := d.Objects[id]
		if c.Name == "store" {
			p, ok := nearbyHouse(d, t)
			if !ok || !storedRoom(d, p.ID) || t.Kind == "pixel" && !housePixelRoom(d, p.ID) {
				continue
			}
			t.State, t.House, t.Touched = "stored", p.ID, now()
			t.Owner = p.Owner
			d.Objects[id] = t
			logHouse(d, p.ID, "", "stored", t.Name)
		} else {
			delete(d.Objects, id)
		}
	}
	return v, nil
}
func pruneAbandoned(d *Durable) {
	if !clutter(d).Automatic || now()-d.LastCleanup < 3600 {
		return
	}
	d.LastCleanup = now()
	retention := int64(clutter(d).RetentionHours) * 3600
	for id, t := range d.Objects {
		if !protectedObject(d, t) && now()-lastTouched(t) >= retention {
			delete(d.Objects, id)
		}
	}
}
