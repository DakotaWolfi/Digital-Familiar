package front

import (
	"image"
	"strings"
	"sync"

	"collar.pet/familiar/internal/familiar"
)

type objectArtKey struct {
	kind                 string
	variant, tier, stage int
}

var objectArt = struct {
	sync.Mutex
	images map[objectArtKey]*image.NRGBA
}{images: make(map[objectArtKey]*image.NRGBA)}

func illustratedObject(t familiar.Toy) *image.NRGBA {
	k := objectArtKey{kind: worldArtKind(t.Kind), stage: 4}
	if t.Building != nil {
		k.variant, k.tier = max(1, min(3, t.Building.Variant)), max(1, min(4, t.Building.Tier))
	}
	if t.Structure && t.Progress < 100 {
		k.stage = min(3, max(0, t.Progress/25))
	}
	objectArt.Lock()
	defer objectArt.Unlock()
	if img := objectArt.images[k]; img != nil {
		return img
	}
	if len(objectArt.images) >= 160 {
		clear(objectArt.images)
	}
	d := illustration(64)
	d.drawWorldArt(k)
	img := d.finish()
	objectArt.images[k] = img
	return img
}

func worldArtKind(kind string) string {
	switch kind {
	case "community warehouse", "community workshop", "community cafe", "community gallery", "playground",
		"den", "nest", "corner", "shelter", "workbench", "bed", "chest", "rug", "lamp",
		"ball", "book", "puzzle", "toy", "ornament", "component", "wood", "cloth", "metal",
		"wire", "paper", "crystal", "stone", "board", "food", "gift", "flower", "plant", "glass", "led chip":
		return kind
	default:
		if strings.Contains(kind, "gift") || strings.Contains(kind, "keepsake") {
			return "gift"
		}
		return "component"
	}
}

func (d *drawing) drawWorldArt(k objectArtKey) {
	ink, shadow := rgb(0x293639), rgb(0x54675b)
	wood, light, gold := rgb(0xae7350), rgb(0xedd7a8), rgb(0xe4b366)
	green, teal := rgb(0x7d9d79), rgb(0x488180)
	if supportedBuilding(k.kind) {
		d.oval(63, 108, 52, 10, shadow)
		if k.stage < 2 {
			d.poly(ink, pt(17, 91), pt(95, 87), pt(113, 102), pt(86, 112), pt(15, 107))
			d.poly(wood, pt(21, 92), pt(94, 90), pt(108, 101), pt(85, 109), pt(20, 105))
			if k.stage == 1 {
				for _, x := range []float32{27, 53, 81, 101} {
					d.line(pt(x, 98), pt(x, 57), 6, wood)
				}
				d.line(pt(27, 63), pt(101, 58), 8, ink)
				d.line(pt(28, 62), pt(100, 58), 5, gold)
				d.line(pt(29, 93), pt(80, 60), 5, wood)
			}
			return
		}
		wall := []uint32{0xddae83, 0xacc4a5, 0xc0adcc}[max(1, k.variant)-1]
		roof := []uint32{0x9d5954, 0x547775, 0x725f80}[max(1, k.variant)-1]
		switch k.kind {
		case "community warehouse":
			roof, wall = 0x5c757c, 0xc4a27e
		case "community workshop", "workbench":
			roof, wall = 0x497979, 0xc4a789
		case "community cafe":
			roof, wall = 0x9c5e70, 0xe3bc9c
		case "community gallery":
			roof, wall = 0x776a8f, 0xc9bdac
		}
		d.poly(ink, pt(16, 54), pt(87, 47), pt(113, 60), pt(112, 101), pt(84, 113), pt(16, 102))
		d.poly(tone(rgb(wall), shadow, 26), pt(84, 52), pt(111, 62), pt(109, 99), pt(84, 110))
		d.poly(rgb(wall), pt(19, 55), pt(85, 52), pt(85, 109), pt(19, 100))
		for y := float32(65); y < 100; y += 8 {
			d.line(pt(21, y), pt(83, y+2), 1, tone(rgb(wall), wood, 34))
		}
		switch k.kind {
		case "community warehouse", "community workshop", "workbench":
			d.poly(ink, pt(12, 56), pt(16, 32), pt(85, 29), pt(116, 51), pt(115, 63), pt(85, 60))
			d.poly(rgb(roof), pt(15, 54), pt(18, 34), pt(84, 31), pt(112, 51), pt(112, 58), pt(84, 57))
			d.poly(tone(rgb(roof), ink, 24), pt(84, 31), pt(112, 51), pt(112, 58), pt(84, 57))
			d.poly(ink, pt(35, 70), pt(72, 70), pt(72, 106), pt(35, 104))
			if k.kind == "community warehouse" {
				d.poly(wood, pt(38, 73), pt(68, 73), pt(68, 104), pt(38, 102))
				for y := float32(79); y < 101; y += 5 {
					d.line(pt(39, y), pt(67, y+.4), 1.6, ink)
				}
			} else {
				d.line(pt(38, 94), pt(68, 94), 5, wood)
				d.line(pt(44, 88), pt(47, 79), 3, gold)
				d.line(pt(56, 87), pt(64, 84), 3, teal)
				d.line(pt(97, 48), pt(97, 25), 7, ink)
				d.line(pt(97, 44), pt(97, 27), 4, wood)
			}
		default:
			d.poly(ink, pt(8, 60), pt(50, 17), pt(83, 27), pt(120, 58), pt(111, 66), pt(84, 56), pt(48, 65))
			d.poly(rgb(roof), pt(12, 57), pt(50, 20), pt(82, 30), pt(116, 58), pt(110, 62), pt(83, 52), pt(48, 62))
			d.poly(tone(rgb(roof), ink, 29), pt(50, 20), pt(82, 30), pt(116, 58), pt(110, 62), pt(83, 52))
			d.path(pt(45, 104), ink, pt(45, 85), pt(41, 76), pt(57, 73), pt(73, 72), pt(72, 83), pt(72, 107))
			d.path(pt(48, 104), wood, pt(48, 85), pt(46, 78), pt(57, 76), pt(70, 76), pt(69, 83), pt(69, 106))
			d.oval(64, 94, 1.9, 1.9, gold)
			d.oval(29, 76, 6, 8, ink)
			d.oval(29, 76, 4, 6, light)
			if k.tier >= 2 {
				d.oval(51, 46, 8, 8, ink)
				d.oval(51, 46, 5.5, 5.5, light)
				d.line(pt(51, 42), pt(51, 50), 1.5, wood)
			}
		}
		if k.tier >= 3 {
			d.oval(97, 77, 5, 7, ink)
			d.oval(97, 77, 3.8, 5, light)
		}
		if k.stage == 2 {
			d.line(pt(17, 107), pt(16, 60), 5, wood)
			d.line(pt(30, 106), pt(28, 69), 4, gold)
			d.line(pt(16, 82), pt(28, 83), 3, ink)
			d.line(pt(16, 93), pt(29, 94), 3, ink)
		}
		d.oval(20, 103, 8, 4, green)
		d.oval(110, 99, 7, 5, green)
		return
	}
	d.oval(64, 101, 43, 9, shadow)
	switch k.kind {
	case "ball":
		d.oval(64, 65, 41, 40, ink)
		d.oval(64, 63, 38, 37, teal)
		d.path(pt(33, 40), light, pt(49, 62), pt(79, 74), pt(101, 67), pt(99, 72), pt(99, 76), pt(96, 80), pt(73, 81), pt(48, 72), pt(29, 54))
		d.oval(50, 43, 14, 9, tone(teal, light, 59))
	case "gift", "ornament":
		d.poly(ink, pt(21, 50), pt(58, 31), pt(106, 45), pt(105, 95), pt(67, 110), pt(23, 95))
		d.poly(teal, pt(24, 52), pt(65, 67), pt(65, 106), pt(26, 93))
		d.poly(rgb(0x366969), pt(67, 67), pt(103, 48), pt(102, 93), pt(67, 106))
		d.poly(green, pt(25, 49), pt(59, 34), pt(101, 45), pt(66, 66))
		d.poly(gold, pt(41, 43), pt(51, 39), pt(82, 58), pt(81, 99), pt(71, 104), pt(72, 63))
		d.oval(52, 37, 11, 7, rgb(0xb86757))
		d.oval(71, 37, 11, 7, rgb(0xb86757))
	case "wood", "board", "book", "paper", "cloth":
		d.poly(ink, pt(16, 63), pt(62, 31), pt(111, 52), pt(107, 83), pt(65, 108), pt(18, 91))
		d.poly(wood, pt(19, 65), pt(66, 80), pt(104, 55), pt(104, 83), pt(65, 104), pt(20, 89))
		if k.kind == "paper" || k.kind == "book" {
			wood = light
		}
		if k.kind == "cloth" {
			wood = teal
		}
		d.poly(wood, pt(20, 63), pt(62, 35), pt(107, 53), pt(65, 80))
		d.line(pt(34, 63), pt(63, 42), 2, gold)
		d.line(pt(47, 69), pt(77, 47), 2, gold)
	case "crystal", "glass", "stone", "metal", "component", "wire", "led chip":
		d.poly(ink, pt(19, 87), pt(32, 45), pt(59, 23), pt(81, 34), pt(107, 84), pt(86, 105), pt(43, 108))
		d.poly(teal, pt(23, 85), pt(35, 46), pt(58, 27), pt(79, 37), pt(104, 84), pt(84, 102), pt(44, 104))
		d.poly(green, pt(35, 46), pt(58, 27), pt(61, 62), pt(44, 103))
		d.poly(light, pt(61, 62), pt(79, 37), pt(90, 63), pt(84, 100))
		if k.kind != "crystal" && k.kind != "glass" {
			d.poly(tone(shadow, light, 44), pt(23, 85), pt(35, 46), pt(77, 38), pt(104, 83), pt(84, 103), pt(45, 104))
			d.line(pt(43, 58), pt(74, 49), 3, light)
			d.line(pt(62, 73), pt(91, 70), 2, ink)
		}
	case "bed", "rug", "chest":
		d.poly(ink, pt(20, 59), pt(62, 36), pt(111, 54), pt(108, 91), pt(67, 111), pt(20, 96))
		d.poly(wood, pt(23, 61), pt(66, 80), pt(108, 56), pt(106, 89), pt(66, 108), pt(23, 94))
		d.poly(teal, pt(23, 59), pt(63, 40), pt(106, 54), pt(67, 80))
		if k.kind == "chest" {
			d.line(pt(65, 79), pt(66, 107), 3, ink)
			d.oval(67, 85, 6, 7, gold)
		} else {
			d.oval(48, 56, 15, 8, light)
		}
	case "toy", "puzzle":
		d.poly(ink, pt(18, 72), pt(61, 30), pt(109, 54), pt(107, 89), pt(64, 111))
		d.poly(gold, pt(21, 71), pt(61, 34), pt(105, 55), pt(104, 87), pt(64, 107))
		d.poly(rgb(0xa36758), pt(64, 81), pt(105, 55), pt(104, 87), pt(64, 107))
		d.oval(62, 59, 13, 9, teal)
	default:
		d.oval(64, 75, 29, 25, ink)
		d.oval(64, 73, 25, 22, wood)
		d.line(pt(64, 68), pt(65, 39), 6, green)
		d.oval(54, 48, 11, 7, green)
		d.oval(75, 42, 12, 8, gold)
	}
}
