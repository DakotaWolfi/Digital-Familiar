package familiar

import (
	"encoding/hex"
	"errors"
	"fmt"
)

func placePixel(d *Durable, c Command, host string) (Toy, error) {
	var t Toy
	if !posValid(c.X, c.Y) {
		return t, errors.New("Choose a valid fragment location.")
	}
	if err := looseCapacity(d, "pixel", ""); err != nil {
		return t, err
	}
	n := map[string]int{"4": 4, "8": 8, "16": 16, "32": 32}[c.Name]
	if n == 0 {
		return t, errors.New("choose a fragment size from 4, 8, 16 or 32")
	}
	t = Toy{ID: id(), Kind: "pixel", X: c.X, Y: c.Y, Created: now(), PixelSize: n, FragmentWear: &FragmentWear{At: now()}}.normal(host)
	switch c.Value {
	case "pixel-generate":
		t.Pixels = hex.EncodeToString(proceduralPixels(n, seedOf(t.ID, 0)))
		t.PixelSource = "procedural"
	case "pixel-import":
		if !c.Reserve || len(c.Text) != n*n*6 {
			return Toy{}, errors.New("confirm importing a selected image fragment")
		}
		raw, e := hex.DecodeString(c.Text)
		if e != nil {
			return Toy{}, errors.New("invalid RGB fragment")
		}
		t.Pixels = hex.EncodeToString(raw)
		t.PixelSource = "owner image"
	default:
		return Toy{}, errors.New("screen-content sampling is unavailable")
	}
	d.Objects[t.ID] = t
	return t, nil
}

// proceduralPixels combines a coherent motif with grain at each native pixel.
func proceduralPixels(size int, seed uint32) []byte {
	raw := make([]byte, 3*size*size)
	for y := range size {
		for x := range size {
			index := y*size + x
			grain := uint32(index+1)*0x9e3779b9 ^ seed
			grain ^= grain >> 16
			grain *= 0x7feb352d
			grain ^= grain >> 15
			phase := int(seed>>16) % (2 * size)
			var shade int
			switch seed % 3 {
			case 0:
				shade = absInt((x+2*y+phase)%(2*size) - size)
			case 1:
				shade = absInt(2*x+1-size) + absInt(2*y+1-size)
				shade = absInt((shade+phase)%(2*size) - size)
			case 2:
				shade = (x + phase + (y+phase/2)*(y+phase/2)/size) % size
			}
			for channel := range 3 {
				base := 45 + int(seed>>(8*channel)&127)
				detail := int(grain>>(8*channel)&31) - 15
				raw[3*index+channel] = byte(min(255, base+70*shade/size+detail))
			}
		}
	}
	return raw
}

func permitPixel(d *Durable, c Command) (Toy, error) {
	t := d.Objects[c.Other]
	if t.Kind != "pixel" || t.Actor != "" || t.ReservedFor != "" || t.SupplyFor != "" || t.State == "buried" {
		return Toy{}, errors.New("select an available image fragment")
	}
	t.PixelPortable = c.Reserve
	d.Objects[t.ID] = t
	return t, nil
}
func mosaicHasTile(p Project, id string) bool {
	for _, tile := range p.Decoration {
		if tile.ID == id {
			return true
		}
	}
	return false
}

func mosaicTile(p *Project, t Toy) {
	if t.Kind != "pixel" || len(p.Decoration) >= 4 {
		return
	}
	p.Decoration = append(p.Decoration, Tile{t.ID, t.PixelSize, t.Pixels})
}

type Tile struct {
	ID   string
	Size int
	RGB  string
}

func tileTexture(p Project) string {
	count := min(4, len(p.Decoration))
	if count == 0 {
		return ""
	}
	columns, rows := min(2, count), (count+1)/2
	size := 16
	for _, tile := range p.Decoration[:count] {
		if tile.Size >= 4 && tile.Size <= 32 {
			size = max(size, columns*tile.Size, rows*tile.Size)
		}
	}
	pixels := make([]byte, size*size*3)
	for i, t := range p.Decoration[:count] {
		n := t.Size
		raw, e := hex.DecodeString(t.RGB)
		if e != nil || n < 4 || n > 32 || len(raw) != n*n*3 {
			continue
		}
		w, h := size/columns, size/rows
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				from := 3 * (y*n/h*n + x*n/w)
				to := 3 * ((y+i/columns*h)*size + x + i%columns*w)
				copy(pixels[to:to+3], raw[from:from+3])
			}
		}
	}
	return fmt.Sprintf("%d:%s", size, hex.EncodeToString(pixels))
}

func stripPixel(t *Toy) { t.Pixels, t.Texture, t.PaintPNG = "", "", nil }
func stripPixelSummary(s *Summary) {
	for i := range s.Objects {
		stripPixel(&s.Objects[i])
	}
	for i := range s.Residents {
		if s.Residents[i].Scene.Carry != nil {
			stripPixel(s.Residents[i].Scene.Carry)
		}
	}
}
func peerResult(v any) any {
	switch x := v.(type) {
	case Summary:
		stripPixelSummary(&x)
		return x
	case Fleet:
		for i := range x.Online {
			stripPixelSummary(&x.Online[i])
		}
		return x
	case Inspection:
		for i := range x.Objects {
			stripPixel(&x.Objects[i])
		}
		for i := range x.LocalResidents {
			if t := x.LocalResidents[i].Scene.Carry; t != nil {
				stripPixel(t)
			}
		}
		return x
	case WorldView:
		x.Recycling = nil
		for i := range x.Inventory {
			stripPixel(&x.Inventory[i])
		}
		items := x.Objects[:0]
		for _, t := range x.Objects {
			if t.House != "" {
				continue
			}
			stripPixel(&t)
			items = append(items, t)
		}
		x.Objects = items
		for i := range x.Projects {
			x.Projects[i].Decoration = nil
			x.Projects[i].Texture = ""
			x.Projects[i].House = nil
		}
		return x
	case Toy:
		stripPixel(&x)
		return x
	case Project:
		x.House = nil
		x.Decoration = nil
		x.Texture = ""
		return x
	}
	return v
}
