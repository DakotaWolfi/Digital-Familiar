package front

import (
	"image"
	"strings"
	"sync"

	"collar.pet/familiar/internal/familiar"
)

type objectArtKey struct {
	kind                       string
	variant, tier, stage, wear int
}

var objectArt = struct {
	sync.Mutex
	images map[objectArtKey]*image.NRGBA
}{images: make(map[objectArtKey]*image.NRGBA)}

func illustratedObject(t familiar.Toy) *image.NRGBA {
	k := objectArtKey{kind: worldArtKind(t.Kind), stage: 4}
	if t.Building != nil {
		k.wear = exteriorWear(t.Condition)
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
		"ball", "book", "puzzle", "toy", "ornament", "component", "wood", "cloth", "metal", "shelf", "bench", "decoration",
		"wire", "paper", "crystal", "stone", "board", "food", "gift", "flower", "plant", "glass", "led chip":
		return kind
	case "cookie", "biscuit", "fruit", "food bowl", "moonberry", "treat":
		return "food"
	case "carpet":
		return "rug"
	case "led":
		return "lamp"
	case "cushion", "pillow", "nap cushion", "blanket":
		return "bed"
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
		d.drawBuildingArt(k)
		if k.stage == 4 {
			d.drawExteriorWear(k.wear)
		}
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
	case "food":
		d.path(pt(21, 67), ink, pt(23, 89), pt(38, 105), pt(63, 108),
			pt(94, 105), pt(106, 94), pt(108, 66))
		d.path(pt(25, 69), teal, pt(31, 89), pt(43, 101), pt(63, 104),
			pt(86, 102), pt(102, 90), pt(104, 67))
		d.oval(64, 65, 43, 17, ink)
		d.oval(64, 63, 38, 13, light)
		d.oval(56, 60, 8, 7, rgb(0xb76655))
		d.oval(70, 58, 8, 8, gold)
		d.oval(79, 66, 8, 5, rgb(0xa06652))
		d.line(pt(48, 88), pt(81, 88), 2.6, green)
	case "wood", "board":
		for _, y := range []float32{79, 61, 43} {
			d.poly(ink, pt(17, y), pt(87, y-13), pt(109, y+2), pt(108, y+15), pt(41, y+30), pt(17, y+15))
			d.poly(wood, pt(20, y+2), pt(87, y-10), pt(105, y+3), pt(40, y+17))
			d.poly(gold, pt(20, y+2), pt(40, y+17), pt(40, y+26), pt(20, y+13))
			d.line(pt(42, y+9), pt(82, y-1), 2.5, light)
		}
	case "cloth":
		d.path(pt(21, 62), ink, pt(43, 54), pt(59, 38), pt(79, 35), pt(108, 43), pt(111, 70), pt(109, 86),
			pt(87, 87), pt(63, 94), pt(39, 106), pt(26, 104), pt(21, 82), pt(21, 62))
		d.path(pt(25, 63), teal, pt(44, 55), pt(62, 41), pt(79, 38), pt(101, 43), pt(109, 71), pt(105, 83),
			pt(85, 85), pt(61, 93), pt(39, 102), pt(28, 98), pt(25, 81), pt(25, 63))
		for _, x := range []float32{37, 49, 61} {
			d.line(pt(x, 86), pt(x+31, 57), 3, green)
		}
	case "book", "paper":
		d.poly(ink, pt(18, 55), pt(74, 29), pt(108, 51), pt(107, 83), pt(56, 110), pt(18, 90))
		d.poly(light, pt(22, 58), pt(74, 33), pt(104, 50), pt(54, 73))
		d.poly(wood, pt(22, 62), pt(53, 78), pt(54, 106), pt(22, 87))
		d.poly(light, pt(56, 79), pt(102, 57), pt(102, 81), pt(57, 105))
		d.line(pt(57, 48), pt(75, 41), 2, wood)
		d.line(pt(65, 53), pt(86, 45), 2, wood)
	case "crystal", "glass":
		d.poly(ink, pt(26, 89), pt(35, 47), pt(66, 21), pt(85, 37), pt(105, 78), pt(80, 108), pt(46, 111))
		d.poly(teal, pt(30, 87), pt(38, 49), pt(66, 25), pt(82, 39), pt(101, 79), pt(79, 104), pt(47, 108))
		d.poly(rgb(0x9fe0d0), pt(38, 49), pt(66, 25), pt(62, 71), pt(47, 108))
		d.poly(rgb(0xe4f6db), pt(62, 71), pt(82, 39), pt(91, 61), pt(79, 104))
	case "metal", "component", "led chip":
		d.poly(ink, pt(18, 63), pt(64, 35), pt(112, 53), pt(108, 84), pt(66, 105), pt(18, 86))
		d.poly(rgb(0x9dadae), pt(22, 64), pt(65, 39), pt(108, 54), pt(66, 79))
		d.poly(shadow, pt(22, 66), pt(66, 81), pt(106, 59), pt(105, 81), pt(66, 101), pt(22, 83))
		for _, x := range []float32{42, 69, 87} {
			d.oval(x, 65-(x-42)*.23, 4, 3, ink)
		}
		if k.kind == "led chip" {
			d.oval(66, 62, 12, 8, teal)
			d.oval(64, 59, 8, 5, light)
		}
	case "stone":
		d.poly(ink, pt(15, 86), pt(28, 61), pt(59, 45), pt(92, 56), pt(112, 86), pt(88, 108), pt(44, 111))
		d.poly(rgb(0x8a9b91), pt(20, 86), pt(31, 63), pt(59, 49), pt(90, 60), pt(107, 86), pt(87, 104), pt(45, 107))
		d.poly(shadow, pt(20, 86), pt(49, 87), pt(75, 78), pt(107, 86), pt(87, 104), pt(45, 107))
		d.line(pt(35, 66), pt(58, 55), 3, rgb(0xb6b8a4))
	case "wire":
		d.oval(61, 76, 45, 29, ink)
		d.oval(61, 74, 40, 25, wood)
		d.oval(62, 72, 29, 15, ink)
		d.oval(62, 72, 24, 10, shadow)
		d.path(pt(23, 76), gold, pt(41, 100), pt(87, 98), pt(99, 76), pt(78, 93), pt(44, 92), pt(23, 76))
		d.line(pt(91, 61), pt(109, 37), 5, wood)
		d.line(pt(107, 39), pt(113, 33), 3, light)
	case "shelf", "bench":
		d.poly(ink, pt(24, 30), pt(95, 29), pt(103, 46), pt(99, 108), pt(86, 108), pt(85, 89), pt(40, 90), pt(39, 108), pt(25, 106))
		d.poly(wood, pt(29, 36), pt(94, 35), pt(98, 46), pt(94, 103), pt(90, 102), pt(90, 82), pt(35, 82), pt(34, 103), pt(29, 103))
		if k.kind == "shelf" {
			d.poly(shadow, pt(35, 47), pt(88, 46), pt(87, 78), pt(36, 78))
			d.line(pt(33, 62), pt(93, 61), 5, light)
			d.line(pt(49, 58), pt(49, 49), 7, gold)
			d.line(pt(59, 76), pt(71, 76), 8, teal)
		}
		d.line(pt(27, 40), pt(96, 39), 7, light)
	case "rug":
		d.poly(ink, pt(18, 76), pt(51, 47), pt(112, 60), pt(80, 100), pt(20, 88))
		d.poly(teal, pt(23, 76), pt(52, 51), pt(106, 62), pt(79, 95), pt(24, 85))
		d.poly(gold, pt(37, 76), pt(60, 58), pt(94, 65), pt(74, 87))
		d.poly(wood, pt(49, 75), pt(65, 65), pt(82, 68), pt(70, 80))
	case "lamp":
		d.oval(63, 96, 24, 7, ink)
		d.line(pt(63, 92), pt(63, 59), 8, ink)
		d.line(pt(62, 90), pt(62, 59), 3, wood)
		d.poly(ink, pt(47, 32), pt(79, 32), pt(93, 65), pt(33, 66))
		d.poly(gold, pt(50, 36), pt(76, 36), pt(88, 62), pt(38, 62))
		d.line(pt(54, 39), pt(47, 57), 3, light)
	case "bed", "chest":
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

func (d *drawing) drawBuildingArt(k objectArtKey) {
	ink, ground := rgb(0x293639), rgb(0x85927a)
	timber, roof, plaster := rgb(0x966347), rgb(0x9b5550), rgb(0xe6bc92)
	glass, lit := rgb(0x3e5960), rgb(0xefcca0)
	switch k.variant {
	case 2:
		roof, plaster = rgb(0x4e7773), rgb(0xb7c9a1)
	case 3:
		roof, plaster = rgb(0x6b6385), rgb(0xd0bed7)
	}
	d.oval(63, 108, 53, 9, ground)
	d.poly(ink, pt(13, 94), pt(86, 86), pt(115, 100), pt(92, 113), pt(14, 108))
	d.poly(timber, pt(16, 95), pt(85, 89), pt(111, 100), pt(91, 110), pt(17, 105))
	if k.stage == 0 {
		for _, x := range []float32{31, 53, 76} {
			d.line(pt(x, 99), pt(x+20, 97), 2, lit)
		}
		d.line(pt(23, 97), pt(23, 84), 4, timber)
		d.line(pt(88, 95), pt(88, 82), 4, timber)
		return
	}
	if k.stage == 1 {
		for _, x := range []float32{25, 49, 76, 101} {
			d.line(pt(x, 99), pt(x, 51), 5, timber)
		}
		d.line(pt(25, 55), pt(101, 51), 6, ink)
		d.line(pt(27, 54), pt(100, 50), 3, lit)
		d.line(pt(28, 95), pt(73, 56), 4, timber)
		d.line(pt(74, 95), pt(99, 58), 4, lit)
		return
	}
	window := func(x, y, w, h float32) {
		d.poly(ink, pt(x-2, y-2), pt(x+w+2, y-2), pt(x+w+2, y+h+2), pt(x-2, y+h+2))
		d.poly(glass, pt(x, y), pt(x+w, y), pt(x+w, y+h), pt(x, y+h))
		d.poly(lit, pt(x+1, y+1), pt(x+w-1, y+1), pt(x+1, y+h-1))
		d.line(pt(x+w/2, y), pt(x+w/2, y+h), 1.6, timber)
	}
	warehouse := k.kind == "community warehouse"
	workshop := k.kind == "community workshop" || k.kind == "workbench"
	if warehouse {
		roof = rgb(0x536e77)
		d.poly(ink, pt(12, 61), pt(48, 29), pt(89, 34), pt(118, 57), pt(118, 100), pt(83, 111), pt(12, 103))
		d.poly(rgb(0x9c9b82), pt(82, 54), pt(115, 58), pt(115, 98), pt(83, 108))
		d.poly(plaster, pt(15, 62), pt(79, 57), pt(80, 107), pt(15, 101))
		d.poly(roof, pt(13, 61), pt(48, 32), pt(87, 37), pt(117, 58), pt(81, 58), pt(47, 46))
		d.line(pt(46, 36), pt(81, 56), 2, rgb(0x8da1a1))
		d.poly(ink, pt(27, 68), pt(69, 66), pt(70, 104), pt(27, 101))
		d.poly(glass, pt(31, 71), pt(65, 70), pt(66, 100), pt(31, 98))
		for y := float32(75); y < 99; y += 5 {
			d.line(pt(32, y), pt(65, y), 2, rgb(0x939d95))
		}
		window(89, 68, 17, 9)
		d.poly(timber, pt(88, 88), pt(104, 83), pt(112, 90), pt(112, 99), pt(98, 104), pt(88, 99))
		d.line(pt(92, 91), pt(104, 90), 2, lit)
	} else if workshop {
		roof = rgb(0x447e76)
		d.poly(ink, pt(15, 56), pt(87, 48), pt(114, 61), pt(111, 100), pt(83, 111), pt(16, 103))
		d.poly(plaster, pt(19, 58), pt(84, 53), pt(83, 108), pt(19, 100))
		d.poly(rgb(0x8e9f8c), pt(87, 53), pt(111, 62), pt(109, 98), pt(86, 107))
		d.poly(ink, pt(11, 58), pt(20, 39), pt(46, 36), pt(53, 49), pt(65, 30), pt(87, 31), pt(116, 56), pt(109, 64), pt(85, 56))
		d.poly(roof, pt(15, 55), pt(22, 41), pt(44, 39), pt(53, 53), pt(66, 33), pt(85, 34), pt(112, 56), pt(107, 60), pt(84, 53))
		d.line(pt(97, 47), pt(97, 23), 9, ink)
		d.line(pt(97, 44), pt(97, 26), 5, timber)
		d.poly(ink, pt(36, 69), pt(74, 67), pt(74, 103), pt(36, 102))
		d.line(pt(38, 90), pt(71, 90), 5, timber)
		d.line(pt(47, 86), pt(53, 76), 3, lit)
		d.line(pt(62, 83), pt(69, 78), 3, rgb(0x79a89d))
		window(91, 71, 12, 10)
		d.poly(lit, pt(34, 66), pt(76, 64), pt(80, 70), pt(33, 72))
	} else {
		d.poly(ink, pt(20, 56), pt(77, 47), pt(114, 62), pt(110, 100), pt(77, 112), pt(19, 102))
		d.poly(plaster, pt(23, 57), pt(77, 51), pt(77, 108), pt(23, 100))
		d.poly(tone(plaster, ground, 37), pt(79, 51), pt(111, 63), pt(107, 98), pt(79, 107))
		d.poly(ink, pt(11, 62), pt(45, 20), pt(75, 25), pt(119, 56), pt(111, 65), pt(78, 54), pt(48, 65))
		d.poly(roof, pt(16, 59), pt(45, 24), pt(73, 29), pt(115, 56), pt(109, 61), pt(77, 51), pt(46, 62))
		d.poly(tone(roof, ink, 25), pt(45, 24), pt(73, 29), pt(115, 56), pt(109, 61), pt(77, 51))
		d.line(pt(22, 56), pt(45, 28), 2, tone(roof, lit, 49))
		d.path(pt(49, 105), ink, pt(49, 84), pt(45, 74), pt(58, 73), pt(72, 73), pt(71, 84), pt(71, 107))
		d.path(pt(52, 104), timber, pt(52, 85), pt(50, 77), pt(58, 76), pt(69, 76), pt(68, 84), pt(68, 106))
		d.oval(64, 93, 1.8, 1.8, lit)
		window(29, 72, 11, 13)
		d.line(pt(26, 87), pt(42, 87), 3, roof)
		d.oval(21, 100, 7, 5, rgb(0x799361))
		d.oval(30, 103, 7, 4, rgb(0xa6ad73))
		if k.tier >= 2 {
			window(49, 45, 10, 8)
		}
		if k.tier >= 3 {
			window(91, 72, 10, 11)
		}
	}
	if k.stage == 2 {
		// In the wall stage, exposed rafters and braces cover the roof and openings.
		d.poly(ink, pt(12, 60), pt(44, 23), pt(84, 28), pt(117, 59), pt(85, 63), pt(42, 55))
		d.poly(timber, pt(16, 57), pt(45, 27), pt(83, 31), pt(112, 57), pt(84, 59), pt(43, 51))
		for _, x := range []float32{27, 49, 73, 95} {
			d.line(pt(x, 96), pt(x+5, 57), 3, lit)
		}
	} else if k.stage == 3 {
		d.line(pt(14, 105), pt(14, 61), 4, timber)
		d.line(pt(30, 107), pt(30, 65), 4, timber)
		for _, y := range []float32{72, 83, 94} {
			d.line(pt(14, y), pt(30, y), 2, lit)
		}
	}
}
