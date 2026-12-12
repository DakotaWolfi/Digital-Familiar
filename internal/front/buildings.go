package front

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"strconv"

	"collar.pet/familiar/internal/familiar"
)

func supportedBuilding(kind string) bool {
	switch kind {
	case "den", "nest", "corner", "shelter", "workbench", "community workshop", "community warehouse", "community cafe", "community gallery", "playground":
		return true
	}
	return false
}

// Pixel coordinates and palettes are shared by the browser, launcher and native overlays.
func drawBuilding(t familiar.Toy, b func(int32, int32, int32, int32, uintptr)) {
	v, tier := 1, 1
	if t.Building != nil {
		v = min(3, max(1, t.Building.Variant))
		tier = min(4, max(1, t.Building.Tier))
	}
	wall := [3]uintptr{0xa0bfd2, 0xa4c4ab, 0xbe9f99}[v-1]
	roof := [3]uintptr{0x695196, 0x566267, 0x897654}[v-1]
	window := uintptr(0xd4e7b3)
	dark := uintptr(0x363849)
	b(1, 14, 14, 1, dark)
	switch t.Kind {
	case "workbench", "community workshop":
		b(2, 5, 12, 9, wall)
		b(1, 4, 14, 2, roof)
		b(11, 1, 2, 4, dark)
		b(2, 2, 2, 3, roof)
		b(4, 8, 8, 6, dark)
		b(4, 11, 8, 1, roof)
		b(6, 9, 4, 2, window)
	case "community warehouse":
		b(1, 6, 14, 8, wall)
		for y := int32(3); y < 7; y++ {
			b(5-y, y, 6+y*2, 1, roof)
		}
		b(3, 7, 10, 1, window)
		b(4, 9, 8, 5, dark)
		b(4, 10, 8, 1, roof)
		b(4, 12, 8, 1, roof)
	case "community cafe":
		b(2, 5, 12, 9, wall)
		b(2, 3, 12, 3, roof)
		b(5, 3, 3, 2, window)
		b(3, 8, 6, 4, dark)
		b(10, 9, 2, 5, dark)
		for x := int32(1); x < 15; x += 2 {
			b(x, 7, 1, 2, roof)
			b(x+1, 7, 1, 1, window)
		}
	case "community gallery":
		b(2, 6, 12, 8, wall)
		b(1, 5, 14, 2, roof)
		b(3, 4, 10, 1, roof)
		b(5, 3, 6, 1, roof)
		b(7, 2, 2, 1, window)
		for x := int32(3); x <= 12; x += 3 {
			b(x, 7, 1, 6, window)
		}
		b(7, 9, 2, 5, dark)
	case "playground":
		b(1, 11, 14, 3, wall)
		b(3, 5, 2, 7, roof)
		b(10, 5, 2, 8, roof)
		b(2, 4, 11, 2, roof)
		b(6, 6, 1, 4, dark)
		b(8, 6, 1, 4, dark)
		b(6, 10, 3, 1, window)
		b(12, 9, 1, 2, window)
		b(13, 10, 1, 2, window)
		b(14, 11, 1, 2, window)
	default:
		left, width := int32(3), int32(10)
		if t.Kind == "shelter" || tier >= 2 {
			left, width = 1, 14
		}
		b(left, 7, width, 7, wall)
		for y := int32(2); y < 8; y++ {
			x, w := max(int32(0), 10-y), min(int32(16), y*2-3)
			if v == 2 {
				x, w = max(int32(0), 6-y/2), min(int32(16), 6+y)
			}
			if v == 3 {
				x, w = max(int32(0), 9-y), min(int32(16), y+3)
			}
			b(x, y, min(w, 16-x), 1, roof)
		}
		b(7, 10, 3, 4, dark)
		b(4, 9, 2, 2, window)
		if tier >= 2 {
			b(11, 9, 2, 2, window)
		}
		if tier >= 3 {
			b(12, 2, 2, 5, wall)
		}
		if tier >= 4 {
			b(3, 4, 2, 2, window)
		}
	}
	if v == 2 {
		b(2, 13, 1, 1, roof)
	}
	if v == 3 {
		b(13, 12, 1, 2, window)
	}
	wear := exteriorWear(t.Condition)
	for i, p := range [][2]int32{{9, 5}, {4, 10}, {5, 13}, {8, 12}, {11, 11}, {12, 8}} {
		band := (wear >> (2 * i)) & 3
		if band > 0 {
			b(p[0], p[1], 1, 1, 0x64504a)
		}
		if band > 1 {
			b(p[0]+1, p[1]+1, 1, 1, 0x64504a)
		}
	}
}

func worldImage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	number := func(k string) int { v, _ := strconv.Atoi(q.Get(k)); return v }
	t := familiar.Toy{Kind: q.Get("kind"), Condition: exteriorCondition(q.Get("wear")), Structure: q.Get("structure") == "1", Progress: 100}
	if q.Has("progress") {
		t.Progress = number("progress")
	}
	if supportedBuilding(t.Kind) {
		t.Building = &familiar.BuildingAppearance{Tier: number("tier"), Variant: number("variant")}
		t.Structure = true
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_ = png.Encode(w, illustratedObject(t))
}

func buildingImage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if !supportedBuilding(q.Get("kind")) {
		http.NotFound(w, r)
		return
	}
	number := func(k string) int { v, _ := strconv.Atoi(q.Get(k)); return v }
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	t := familiar.Toy{Kind: q.Get("kind"), Condition: exteriorCondition(q.Get("wear")), Structure: true, Progress: 100, Building: &familiar.BuildingAppearance{Tier: number("tier"), Variant: number("variant")}}
	drawBuilding(t, func(x, y, width, height int32, c uintptr) {
		rect := image.Rect(2*int(x), 2*int(y), 2*int(x+width), 2*int(y+height))
		shade := color.NRGBA{R: byte(c), G: byte(c >> 8), B: byte(c >> 16), A: 255}
		draw.Draw(img, rect, image.NewUniform(shade), image.Point{}, draw.Src)
	})
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_ = png.Encode(w, img)
}
