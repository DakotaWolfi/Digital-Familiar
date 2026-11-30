package familiar

import (
	"sort"
	"strings"
)

type BuildingAppearance struct {
	Type, Title, OwnerName, CustomName string
	Variant, Tier                      int
}

type HomeBenefits struct {
	Recovery, DecorSlots int
	Workshop             bool
}

func buildingType(kind string) string {
	switch kind {
	case "den", "nest", "corner":
		return "House"
	case "shelter":
		return "Shared shelter"
	case "workbench":
		return "Workshop"
	case "community workshop":
		return "Community Workshop"
	case "community warehouse":
		return "Community Warehouse"
	case "community cafe":
		return "Community Café"
	case "community gallery":
		return "Community Gallery"
	case "playground":
		return "Playground"
	default:
		return ""
	}
}

func buildingAppearance(d *Durable, p Project) *BuildingAppearance {
	kind := buildingType(p.Kind)
	if kind == "" {
		return nil
	}
	v := BuildingAppearance{Type: kind, Variant: p.Variant, Tier: condition(p).Level}
	if v.Variant < 1 || v.Variant > 3 {
		v.Variant = 1 + int(seedOf(p.ID, 0)%3)
	}
	if t := strings.TrimSpace(p.Name); t != "" && t != recipe(d, p.Kind).Name && t != kind {
		v.CustomName = t
	}
	if !communal(p) && p.Kind != "shelter" {
		v.OwnerName = d.Residents[p.Owner].Name
		if v.OwnerName == "" {
			v.OwnerName = p.OwnerName
		}
		if v.OwnerName == "" {
			for _, e := range houseSettings(p).History {
				if e.Actor == p.Owner && e.Name != "" {
					v.OwnerName = e.Name
				}
			}
		}
	}
	switch {
	case v.CustomName != "":
		v.Title = v.CustomName + " · " + kind
	case v.OwnerName != "":
		v.Title = v.OwnerName + "'s " + kind
	default:
		v.Title = kind
	}
	return &v
}

func assignBuilding(p *Project, owner Familiar) {
	if buildingType(p.Kind) == "" {
		return
	}
	if p.Variant == 0 {
		p.Variant = 1 + int(seedOf(p.ID, 0)%3)
	}
	if owner.ID == p.Owner && owner.Name != "" {
		p.OwnerName = owner.Name
	}
}

func initializeBuilding(d *Durable, p *Project, owner Familiar) {
	kind := buildingType(p.Kind)
	if kind == "" {
		return
	}
	preferred := int(seedOf(p.Kind+owner.Personality+p.ID, 0) % 3)
	var used [3]int
	for _, other := range d.Projects {
		if buildingType(other.Kind) == kind {
			used[buildingAppearance(d, other).Variant-1]++
		}
	}
	best := preferred
	for offset := 1; offset < 3; offset++ {
		variant := (preferred + offset) % 3
		if used[variant] < used[best] {
			best = variant
		}
	}
	p.Variant = best + 1
	assignBuilding(p, owner)
}

func (h *Host) learnBuildingOwners(residents []Resident) {
	if len(residents) == 0 {
		return
	}
	names := map[string]string{}
	for _, r := range residents {
		if n, e := nameFor(r.Name); e == nil && len(r.ID) == 32 {
			names[r.ID] = n
		}
	}
	var needed bool
	h.DB.view(func(d *Durable) {
		for _, p := range d.Projects {
			if name := names[p.Owner]; buildingType(p.Kind) != "" && name != "" && name != p.OwnerName {
				needed = true
				break
			}
		}
	})
	if !needed {
		return
	}
	_ = h.DB.update(func(d *Durable) error {
		for id, p := range d.Projects {
			if name := names[p.Owner]; buildingType(p.Kind) != "" && name != "" && d.Residents[p.Owner].ID == "" {
				p.OwnerName = name
				d.Projects[id] = p
			}
		}
		return nil
	})
}

func benefitsFor(p Project, level int) HomeBenefits {
	if !isHouse(p) {
		return HomeBenefits{}
	}
	tier := min(4, max(1, level))
	return HomeBenefits{Recovery: (tier - 1) * 6, DecorSlots: (tier - 1) * 2, Workshop: p.Kind == "workbench" || p.Kind == "community workshop" || tier >= 3 || contains(condition(p).Features, "workshop area")}
}

func houseFriend(d *Durable, f Familiar, p Project) bool {
	if p.Owner == "" || f.ID == "" {
		return false
	}
	owner := d.Residents[p.Owner]
	if owner.ID != "" {
		return owner.Relationships[f.ID] >= 10
	}
	return contains(p.VisitorFriends, f.ID)
}

func recordHomeTrust(d *Durable, f Familiar) {
	for id, p := range d.Projects {
		if p.Owner != f.ID || buildingType(p.Kind) == "" {
			continue
		}
		assignBuilding(&p, f)
		p.VisitorFriends = nil
		for fid, value := range f.Relationships {
			if value >= 10 {
				p.VisitorFriends = append(p.VisitorFriends, fid)
			}
		}
		sort.Strings(p.VisitorFriends)
		p.VisitorFriends = p.VisitorFriends[:min(48, len(p.VisitorFriends))]
		d.Projects[id] = p
	}
}
