package familiar

import (
	"encoding/hex"
	"errors"
	"maps"
	"sort"
)

const (
	cycleHour       = 3600
	cycleDay        = 24 * cycleHour
	maxColourKinds  = 4096
	maxColourPixels = 65536
)

// FragmentWear holds a lost-pixel mask. Pixels always retains the original RGB.
type FragmentWear struct {
	Missing   string `json:",omitempty"`
	FirstSeen int64  `json:",omitempty"`
	At        int64
	Debt      int64 `json:",omitempty"`
}

type FragmentCondition struct {
	Intact, Total, Integrity, Repairable int
	Needed                               map[string]int
}

func fragmentRaster(t Toy) ([]byte, []byte, error) {
	if t.Kind != "pixel" || t.PixelSize < 4 || t.PixelSize > 32 || t.PixelHeight != 0 && t.PixelHeight != t.PixelSize {
		return nil, nil, errors.New("choose a supported RGB pixel fragment")
	}
	n := t.PixelSize * t.PixelSize
	rgb, err := hex.DecodeString(t.Pixels)
	if err != nil || len(rgb) != n*3 {
		return nil, nil, errors.New("invalid RGB fragment")
	}
	mask := make([]byte, (n+7)/8)
	if t.FragmentWear != nil && t.FragmentWear.Missing != "" {
		saved, e := hex.DecodeString(t.FragmentWear.Missing)
		if e != nil || len(saved) != len(mask) {
			return nil, nil, errors.New("invalid fragment integrity data")
		}
		copy(mask, saved)
	}
	return rgb, mask, nil
}

func missingPixel(mask []byte, i int) bool { return mask[i/8]&(1<<uint(i%8)) != 0 }

func fragmentCondition(d *Durable, t Toy) (FragmentCondition, error) {
	rgb, mask, err := fragmentRaster(t)
	if err != nil {
		return FragmentCondition{}, err
	}
	n := len(rgb) / 3
	v := FragmentCondition{Total: n, Intact: n, Needed: map[string]int{}}
	for i := range n {
		if missingPixel(mask, i) {
			v.Intact--
			v.Needed[hex.EncodeToString(rgb[i*3:i*3+3])]++
		}
	}
	for colour, n := range v.Needed {
		have := d.FragmentColours[colour]
		if t.House != "" && canUsePigments(d, t.Owner, t.House) {
			have += d.PigmentBuildings[t.House].Colours[colour]
		}
		if t.Owner != "" {
			have += pigmentReserve(d, "personal/"+t.Owner).Colours[colour]
		}
		v.Repairable += min(n, have)
	}
	v.Integrity = 100 * v.Intact / n
	return v, nil
}

func inactivePossession(d *Durable, t Toy) bool {
	return t.ID != "" && !t.Hidden && !t.Structure && !t.Locked && t.Actor == "" && t.ReservedFor == "" && t.SupplyFor == "" && !fragmentDisplayed(d, t.ID) &&
		(t.State == "stored" || t.State == "available")
}

func restoreFragment(d *Durable, t Toy, actor string) (Toy, error) {
	if !inactivePossession(d, t) || t.Owner != "" && (actor != t.Owner || d.Residents[actor].ID == "") ||
		t.House != "" && !houseAccess(d.Projects[t.House], actor) {
		return t, errors.New("choose an idle fragment you may restore")
	}
	for _, scope := range []string{t.House, "personal/" + actor} {
		if scope == "" || !canUsePigments(d, actor, scope) {
			continue
		}
		pool := reserveWithDrafts(d, scope)
		if len(pool.FragmentColours) == 0 {
			continue
		}
		fixed, err := restoreFragmentFrom(&pool, t)
		if err == nil {
			if err = setPigmentReserve(d, scope, reserveResult(&pool)); err != nil {
				return t, err
			}
			d.Cycle.RestoredPixels += pool.Cycle.RestoredPixels
			return fixed, nil
		}
	}
	return restoreFragmentFrom(d, t)
}

func restoreFragmentFrom(d *Durable, t Toy) (Toy, error) {
	rgb, mask, err := fragmentRaster(t)
	if err != nil {
		return t, err
	}
	var spent Pigment
	used := map[string]int{}
	repaired := 0
	for i := range len(rgb) / 3 {
		if !missingPixel(mask, i) {
			continue
		}
		sample := rgb[i*3 : i*3+3]
		key := hex.EncodeToString(sample)
		if d.FragmentColours[key] <= used[key] {
			continue
		}
		repaired++
		used[key]++
		mask[i/8] &^= 1 << uint(i%8)
		for j, b := range sample {
			spent[j] += int64(b) * pigmentCoverage
		}
	}
	if repaired == 0 {
		return t, errors.New("no matching colours are available")
	}
	balance := paintBalance(d)
	for i, amount := range spent {
		if amount > balance[i] {
			return t, errors.New("invalid matching pigment balance")
		}
		balance[i] -= amount
	}
	for key, n := range used {
		d.FragmentColours[key] -= n
		if d.FragmentColours[key] == 0 {
			delete(d.FragmentColours, key)
		}
	}
	setPaintBalance(d, balance)
	wear := *t.FragmentWear
	wear.At = max(wear.At, now())
	wear.Missing = hex.EncodeToString(mask)
	t.FragmentWear = &wear
	t.LastMaintained = now()
	d.Cycle.RestoredPixels += int64(repaired)
	return t, nil
}

func ageFragment(t Toy, rate int64, current int64) Toy {
	if t.Kind != "pixel" {
		return t
	}
	if t.FragmentWear == nil {
		t.FragmentWear = &FragmentWear{At: current, FirstSeen: current}
		return t
	}
	wear := *t.FragmentWear
	if wear.FirstSeen == 0 {
		wear.FirstSeen = wear.At
		t.FragmentWear = &wear
	}
	if current <= wear.At {
		return t
	}
	elapsed := min(current-wear.At, 365*cycleDay)
	wear.At = current
	t.FragmentWear = &wear
	if rate == 0 {
		return t
	}
	rgb, mask, err := fragmentRaster(t)
	if err != nil {
		return t
	}
	n := len(rgb) / 3
	const threshold = 200 * cycleDay
	wear.Debt += elapsed * rate * int64(n)
	loss := int(wear.Debt / threshold)
	wear.Debt %= threshold
	if loss == 0 {
		return t
	}
	intact := n
	for i := range n {
		if missingPixel(mask, i) {
			intact--
		}
	}
	loss = min(loss, intact-(n+19)/20)
	// Circular order starts at an ID-derived offset and is stable across reloads.
	start := int(seedOf(t.ID, 0) % uint32(n))
	for i := 0; i < n && loss > 0; i++ {
		p := (start + i) % n
		if !missingPixel(mask, p) {
			mask[p/8] |= 1 << uint(p%8)
			loss--
		}
	}
	wear.Missing = hex.EncodeToString(mask)
	return t
}

func advanceItemCycle(d *Durable) {
	current := now()
	if d.LastItemCycle != 0 && current-d.LastItemCycle < cycleHour {
		return
	}
	d.LastItemCycle = current
	for id, t := range d.Objects {
		rate := int64(16)
		if t.House != "" || t.State == "stored" {
			rate = 8
		}
		if t.Locked || t.Pinned || t.Favourite || t.Gift {
			rate = 1
		}
		if fragmentDisplayed(d, id) || t.Actor != "" || t.ReservedFor != "" || t.SupplyFor != "" {
			rate = 0
		}
		if t.Kind == "pixel" {
			d.Objects[id] = ageFragment(t, rate, current)
		}
		if isPlayToy(t) {
			if t.LastToyWear == 0 || !inactivePossession(d, t) || t.State != "available" {
				t.LastToyWear = current
			} else if elapsed := min(current-t.LastToyWear, 365*cycleDay) / cycleDay; elapsed > 0 {
				t.Durability = max(5, t.normal("").Durability-int(elapsed))
				t.LastToyWear += elapsed * cycleDay
			}
			d.Objects[id] = t
		}
	}
	for id, f := range d.Residents {
		items := inventory(f)
		changed := false
		for i, t := range items {
			if t.Kind == "pixel" {
				items[i] = ageFragment(t, 4, current)
				changed = true
			}
		}
		if changed {
			f.Preferences = maps.Clone(f.Preferences)
			setInventory(&f, items)
			if stateFits(d.Config, f) {
				d.Residents[id] = f
			}
		}
	}
}

func recoverExactColours(d *Durable, t Toy) {
	rgb, mask, err := fragmentRaster(t)
	if err != nil {
		return
	}
	if d.FragmentColours == nil {
		d.FragmentColours = map[string]int{}
	}
	total, kinds := capacityExactColours(d)

	for i := range len(rgb) / 3 {
		if total >= maxColourPixels {
			break
		}
		if missingPixel(mask, i) {
			continue
		}
		key := hex.EncodeToString(rgb[i*3 : i*3+3])
		if !kinds[key] && len(kinds) >= maxColourKinds {
			continue
		}
		d.FragmentColours[key]++
		kinds[key] = true
		total++
	}
}

// Exact colours are a subset of paintBalance. Spending mixed pigment may turn
// some exact colours into residual mixed paint, but cannot create pigment.
func reconcileColours(d *Durable, balance Pigment) {
	if len(d.FragmentColours) == 0 {
		return
	}
	keys := make([]string, 0, len(d.FragmentColours))
	var exact Pigment
	for key, n := range d.FragmentColours {
		rgb, err := hex.DecodeString(key)
		if err != nil || len(rgb) != 3 || n <= 0 {
			delete(d.FragmentColours, key)
			continue
		}
		keys = append(keys, key)
		for i, b := range rgb {
			exact[i] += int64(n) * int64(b) * pigmentCoverage
		}
	}
	if exact[0] <= balance[0] && exact[1] <= balance[1] && exact[2] <= balance[2] {
		return
	}
	sort.Strings(keys)
	for _, key := range keys {
		rgb, _ := hex.DecodeString(key)
		demote := int64(0)
		for i, b := range rgb {
			unit := int64(b) * pigmentCoverage
			if unit > 0 && exact[i] > balance[i] {
				demote = max(demote, (exact[i]-balance[i]+unit-1)/unit)
			}
		}
		count := min(int(demote), d.FragmentColours[key])
		if count == 0 {
			continue
		}
		d.FragmentColours[key] -= count
		if d.FragmentColours[key] == 0 {
			delete(d.FragmentColours, key)
		}
		for i, b := range rgb {
			exact[i] -= int64(count) * int64(b) * pigmentCoverage
		}
	}
}

func fragmentTarget(d *Durable, actor, id string) (Toy, Familiar, int) {
	if t := d.Objects[id]; t.ID != "" {
		return t, Familiar{}, -1
	}
	f := d.Residents[actor]
	for i, t := range inventory(f) {
		if t.ID == id && t.Owner == actor {
			return t, f, i
		}
	}
	return Toy{}, Familiar{}, -1
}
