package familiar

import (
	"encoding/json"
	"errors"
	"sort"
)

type ResourceRule struct {
	Weight, Capacity, RegenerateSeconds int
	Rarity                              string
}

type ResourceProfile struct {
	Name  string
	Rules map[string]ResourceRule
}

type ResourceOffer struct {
	Kind, Rarity string
	Available    int
}

type ResourceStock struct {
	Available int
	Updated   int64
}

func standardResources(name string) ResourceProfile {
	kinds := map[string][]string{
		"general":     {"connector", "legacy component", "processor"},
		"computing":   {"processor", "memory chip", "board", "cooling component"},
		"electronics": {"led chip", "sensor", "switch", "connector", "display component", "component"},
		"embedded":    {"led chip", "sensor", "radio component", "display component", "connector"},
		"mobile":      {"camera component", "display component", "motor", "magnet"},
	}
	rules := map[string]ResourceRule{}
	for _, kind := range kinds[name] {
		rules[kind] = ResourceRule{Weight: 5, Capacity: 4, RegenerateSeconds: 300, Rarity: "uncommon"}
	}
	return ResourceProfile{Name: name, Rules: rules}
}

func resourceProfile(d *Durable) ResourceProfile {
	if d.ResourceProfile != nil {
		return *d.ResourceProfile
	}
	switch d.Config.Habitat {
	case "pt35", "printstation":
		return standardResources("electronics")
	case "collar":
		return standardResources("embedded")
	case "mobile":
		return standardResources("mobile")
	}
	switch d.Config.Role {
	case "desktop":
		return standardResources("computing")
	case "collar":
		return standardResources("embedded")
	default:
		return standardResources("general")
	}
}

func configureResources(d *Durable, c Command) (ResourceProfile, error) {
	var cfg ResourceProfile
	if c.Name != "" {
		cfg = standardResources(c.Name)
		if len(cfg.Rules) == 0 {
			return cfg, errors.New("choose a known resource profile")
		}
	} else if json.Unmarshal([]byte(c.Text), &cfg) != nil || len(cfg.Name) == 0 || len(cfg.Name) > 45 || len(cfg.Rules) > 16 {
		return cfg, errors.New("invalid virtual resource profile")
	}
	for kind, r := range cfg.Rules {
		if !specialResource(kind) || r.Weight < 1 || r.Weight > 40 || r.Capacity < 1 || r.Capacity > 12 || r.RegenerateSeconds < 20 || r.RegenerateSeconds > 86400 || !contains([]string{"common", "uncommon", "rare"}, r.Rarity) {
			return cfg, errors.New("invalid resource availability rule")
		}
	}
	// Changing the profile preserves depleted stock and recalculates it under the new rule.
	for kind, st := range d.ResourceStock {
		if rule, ok := cfg.Rules[kind]; ok {
			st.Available = min(st.Available, rule.Capacity)
			d.ResourceStock[kind] = st
		}
	}
	d.ResourceProfile = &cfg
	return cfg, nil
}

func stockAt(d *Durable, kind string, rule ResourceRule) ResourceStock {
	st, ok := d.ResourceStock[kind]
	if !ok {
		return ResourceStock{Available: rule.Capacity, Updated: now()}
	}
	steps := max(0, (now()-st.Updated)/int64(rule.RegenerateSeconds))
	st.Available = min(rule.Capacity, st.Available+int(steps))
	if st.Available == rule.Capacity {
		st.Updated = now()
	} else {
		st.Updated += steps * int64(rule.RegenerateSeconds)
	}
	return st
}

func resourceOffers(d *Durable) []ResourceOffer {
	profile := resourceProfile(d)
	out := make([]ResourceOffer, 0, len(profile.Rules))
	for kind, rule := range profile.Rules {
		out = append(out, ResourceOffer{kind, rule.Rarity, stockAt(d, kind, rule).Available})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

func resourceDraw(d *Durable, kind string, position [2]int, host, finder string) (Toy, bool) {
	if !canCreateObject(d, kind) {
		return Toy{}, false
	}
	return drawResourceStock(d, kind, position, host, finder)
}

func drawResourceStock(d *Durable, kind string, position [2]int, host, finder string) (Toy, bool) {
	cfg := resourceProfile(d)
	rule, ok := cfg.Rules[kind]
	if !ok || !posValid(position[0], position[1]) {
		return Toy{}, false
	}
	st := stockAt(d, kind, rule)
	if st.Available == 0 {
		return Toy{}, false
	}
	st.Available--
	if d.ResourceStock == nil {
		d.ResourceStock = map[string]ResourceStock{}
	}
	d.ResourceStock[kind] = st
	t := Toy{ID: id(), Kind: kind, X: position[0], Y: position[1], Created: now(), Discovered: now(), FoundBy: finder, ResourceRarity: rule.Rarity, ResourceOrigin: host}.normal(host)
	d.Objects[t.ID] = t
	return t, true
}

func specialResource(kind string) bool {
	return contains([]string{"led chip", "sensor", "switch", "connector", "display component", "processor", "memory chip", "cooling component", "radio component", "camera component", "motor", "magnet", "legacy component", "component", "board"}, kind)
}

func weightedResource(d *Durable, n uint32) string {
	cfg := resourceProfile(d)
	offers := visitorResources(d, "")
	var total uint32
	for _, item := range offers {
		if item.Available > 0 {
			total += uint32(cfg.Rules[item.Kind].Weight)
		}
	}
	if total == 0 {
		return ""
	}
	pick := n % total
	for _, item := range offers {
		if item.Available == 0 {
			continue
		}
		weight := uint32(cfg.Rules[item.Kind].Weight)
		if pick < weight {
			return item.Kind
		}
		pick -= weight
	}
	return ""
}

func expeditionResource(kind string) bool {
	return specialResource(kind) && kind != "component" && kind != "board"
}
