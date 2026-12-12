package front

import "strconv"

var exteriorParts = [...]string{"roof", "walls", "floor", "entrance", "supports", "equipment"}

func exteriorWear(parts map[string]int) int {
	bands := 0
	for i, part := range exteriorParts {
		if v, ok := parts[part]; ok && v < 80 {
			band := 1
			if v < 50 {
				band = 2
			}
			bands |= band << (2 * i)
		}
	}
	return bands
}

func exteriorCondition(raw string) map[string]int {
	number, _ := strconv.Atoi(raw)
	parts := make(map[string]int, len(exteriorParts))
	for i, part := range exteriorParts {
		band := (number >> (2 * i)) & 3
		parts[part] = 100 - 30*band
	}
	return parts
}

func (d *drawing) drawExteriorWear(wear int) {
	type mark struct{ x, y float32 }
	marks := [...]mark{{72, 41}, {25, 72}, {35, 98}, {64, 88}, {85, 78}, {99, 88}}
	for i, p := range marks {
		band := (wear >> (2 * i)) & 3
		if band == 0 {
			continue
		}
		if band == 1 {
			d.poly(rgb(0x9b775e), pt(p.x-4, p.y), pt(p.x+5, p.y-2), pt(p.x+7, p.y+5), pt(p.x-2, p.y+6))
			d.line(pt(p.x-3, p.y+2), pt(p.x+4, p.y+1), 1.2, rgb(0xd0a47e))
			continue
		}
		d.line(pt(p.x-4, p.y-4), pt(p.x+1, p.y), 2.1, rgb(0x594741))
		d.line(pt(p.x+1, p.y), pt(p.x-1, p.y+4), 2.1, rgb(0x594741))
		d.line(pt(p.x-1, p.y+4), pt(p.x+5, p.y+9), 2.1, rgb(0x594741))
	}
}
