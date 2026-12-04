package familiar

import (
	"encoding/hex"
	"errors"
	"slices"
	"sort"
	"strings"
)

type Artwork struct {
	ID, House, Owner, Name string
	Fragments              []string
	Exhibition             bool
	Painting               string   `json:",omitempty"`
	Pigment                Pigment  `json:",omitzero"`
	Columns, Rows          int      `json:",omitempty"`
	Artists                []string `json:",omitempty"`
	Created                int64    `json:",omitempty"`
	DisplayCondition       int      `json:",omitempty"`
}

func houseArt(d *Durable, pid string) []Artwork {
	var out []Artwork
	for _, a := range d.Artworks {
		if a.House == pid {
			a.DisplayCondition = condition(d.Projects[pid]).Parts["walls"]
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func fragmentDisplayed(d *Durable, id string) bool {
	for _, a := range d.Artworks {
		if id != "" && (a.Painting == id || contains(a.Fragments, id)) {
			return true
		}
	}
	return false
}

func usableFragment(d *Durable, p Project, t Toy, actor string) bool {
	return t.ID != "" && t.Kind == "pixel" && t.House == p.ID && t.State == "stored" &&
		t.Owner == actor && t.Actor == "" && t.ReservedFor == "" && t.SupplyFor == "" && !t.Hidden && !t.Locked &&
		slices.Contains([]int{4, 8, 16, 32}, t.PixelSize) && len(t.Pixels) == 6*t.PixelSize*t.PixelSize && !fragmentDisplayed(d, t.ID)
}

func artworkCommand(d *Durable, p Project, c Command) (any, error) {
	if c.Value == "house-art-create" {
		return makeArtwork(d, p, c.ID, c.Name, strings.Fields(c.Text))
	}
	if c.Value == "house-art-display" {
		t := d.Objects[c.Target]
		if !paintingVenue(p, c.ID) || !artworkRoom(d, p) || t.Kind != "painting" || t.House != p.ID || t.Owner == "" || t.Owner != c.ID ||
			protectedArtMaterial(t) || fragmentDisplayed(d, t.ID) {
			return nil, errors.New("choose an available painting and a gallery with display space")
		}
		raw, err := hex.DecodeString(t.Pixels)
		w, h := paintingDimensions(t)
		if err != nil || !validCanvas(w, h) || len(raw) != 3*w*h {
			return nil, errors.New("invalid painting image")
		}
		pigment := imagePigment(raw)
		if t.PaintInvestment != nil {
			pigment = *t.PaintInvestment
		}
		a := Artwork{ID: id(), House: p.ID, Owner: t.Owner, Name: t.Name, Painting: t.ID,
			Artists: []string{t.Owner}, Created: t.Created, Exhibition: true, Pigment: pigment}
		saveArtwork(d, a)
		return a, nil
	}
	a, ok := d.Artworks[c.Target]
	if !ok || a.House != p.ID {
		return nil, errors.New("choose an artwork in this building")
	}
	switch c.Value {
	case "house-art-name":
		name, e := nameFor(c.Name)
		if e != nil {
			return nil, e
		}
		a.Name = name
		if t := d.Objects[a.Painting]; t.ID != "" {
			t.Name = name
			d.Objects[t.ID] = t
		}
	case "house-art-exhibit":
		if c.Reserve && !communal(p) {
			return nil, errors.New("choose a community building for an exhibition")
		}
		a.Exhibition = c.Reserve
	case "house-art-put-away":
		if a.Painting == "" {
			return nil, errors.New("choose a displayed painting")
		}
		delete(d.Artworks, a.ID)
		return nil, nil
	case "house-art-disassemble":
		if a.Painting != "" {
			return nil, errors.New("put the painting away to remove it from display")
		}
		delete(d.Artworks, a.ID)
		logHouse(d, p.ID, c.ID, "disassembled artwork", a.Name)
		return nil, nil
	}
	d.Artworks[a.ID] = a
	return a, nil
}

func makeArtwork(d *Durable, p Project, actor, name string, ids []string) (Artwork, error) {
	var a Artwork
	if actor == "" || d.Residents[actor].ID == "" || !houseAccess(p, actor) || len(ids) < 2 || len(ids) > 4 {
		return a, errors.New("choose two to four fragments owned by one resident")
	}
	if !artworkRoom(d, p) {
		return a, errors.New("this gallery has no display space")
	}
	var err error
	if name, err = nameFor(name); err != nil {
		return a, err
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] || !usableFragment(d, p, d.Objects[id], actor) {
			return a, errors.New("choose distinct, available fragments owned by this resident")
		}
		seen[id] = true
	}
	a = Artwork{ID: id(), House: p.ID, Owner: actor, Name: name, Fragments: append([]string(nil), ids...), Created: now()}
	saveArtwork(d, a)
	logHouse(d, p.ID, actor, "assembled artwork", name)
	return a, nil
}

func saveArtwork(d *Durable, a Artwork) {
	if d.Artworks == nil {
		d.Artworks = map[string]Artwork{}
	}
	d.Artworks[a.ID] = a
}

func fragmentTone(t Toy) (int, int) {
	data, e := hex.DecodeString(t.Pixels)
	if e != nil || len(data) < 3 {
		return 0, 0
	}
	var red, green, blue, contrast, previous int
	for i := 0; i+2 < len(data); i += 3 {
		r, g, b := int(data[i]), int(data[i+1]), int(data[i+2])
		red += r
		green += g
		blue += b
		value := r + g + b
		if i > 0 {
			contrast += absInt(value - previous)
		}
		previous = value
	}
	n := len(data) / 3
	return (red-blue)/n + (red+green+blue)/n, contrast / n
}

func chooseArtwork(d *Durable, p Project, f Familiar) []string {
	if !artworkRoom(d, p) {
		return nil
	}
	type candidate struct {
		id            string
		tone, pattern int
	}
	var options []candidate
	for _, t := range d.Objects {
		if !t.Pinned && !t.Gift && !t.Favourite && usableFragment(d, p, t, f.ID) {
			tone, pattern := fragmentTone(t)
			options = append(options, candidate{t.ID, tone, pattern})
		}
	}
	if len(options) < 2 {
		return nil
	}
	warm := taste(f, "collect") >= 14
	sort.Slice(options, func(i, j int) bool {
		a, b := options[i], options[j]
		if a.tone != b.tone {
			if warm {
				return a.tone > b.tone
			}
			return a.tone < b.tone
		}
		if a.pattern != b.pattern {
			return a.pattern > b.pattern
		}
		return a.id < b.id
	})
	first := options[0]
	second := options[1]
	if character(f, "curious", "neugierig", "creative", "kreativ") {
		second = options[len(options)-1]
	}
	return []string{first.id, second.id}
}
