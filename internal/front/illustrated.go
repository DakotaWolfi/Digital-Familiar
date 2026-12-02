package front

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"sync"

	"collar.pet/familiar/internal/familiar"
	"golang.org/x/image/vector"
)

type artPoint struct{ x, y float32 }

func pt(x, y float32) artPoint             { return artPoint{x, y} }
func (a artPoint) add(b artPoint) artPoint { return pt(a.x+b.x, a.y+b.y) }

type drawing struct {
	image  *image.RGBA
	raster *vector.Rasterizer
	scale  float32
}

func illustration(size int) *drawing {
	return &drawing{image.NewRGBA(image.Rect(0, 0, size, size)), vector.NewRasterizer(size, size), float32(size) / 128}
}

// Use the vector rasterizer's premultiplied RGBA fast path while drawing.
// The finished image is converted once for PNG and desktop upload.
func (d *drawing) finish() *image.NRGBA {
	img := d.image
	for i := 0; i < len(img.Pix); i += 4 {
		a := uint32(img.Pix[i+3])
		if a == 0 || a == 255 {
			continue
		}
		for c := 0; c < 3; c++ {
			img.Pix[i+c] = uint8(min(255, (uint32(img.Pix[i+c])*255+a/2)/a))
		}
	}
	return &image.NRGBA{Pix: img.Pix, Stride: img.Stride, Rect: img.Rect}
}

func (d *drawing) path(at artPoint, fillColor color.NRGBA, curves ...artPoint) {
	r, s := d.raster, d.scale
	r.Reset(d.image.Bounds().Dx(), d.image.Bounds().Dy())
	r.MoveTo(at.x*s, at.y*s)
	for i := 0; i < len(curves); i += 3 {
		a, b, e := curves[i], curves[i+1], curves[i+2]
		r.CubeTo(a.x*s, a.y*s, b.x*s, b.y*s, e.x*s, e.y*s)
	}
	r.ClosePath()
	r.Draw(d.image, d.image.Bounds(), image.NewUniform(fillColor), image.Point{})
}

func (d *drawing) poly(c color.NRGBA, points ...artPoint) {
	r, s := d.raster, d.scale
	r.Reset(d.image.Bounds().Dx(), d.image.Bounds().Dy())
	r.MoveTo(points[0].x*s, points[0].y*s)
	for _, p := range points[1:] {
		r.LineTo(p.x*s, p.y*s)
	}
	r.ClosePath()
	r.Draw(d.image, d.image.Bounds(), image.NewUniform(c), image.Point{})
}

func (d *drawing) oval(x, y, rx, ry float32, c color.NRGBA) {
	const k = .55228475
	d.path(pt(x-rx, y), c, pt(x-rx, y-k*ry), pt(x-k*rx, y-ry), pt(x, y-ry),
		pt(x+k*rx, y-ry), pt(x+rx, y-k*ry), pt(x+rx, y),
		pt(x+rx, y+k*ry), pt(x+k*rx, y+ry), pt(x, y+ry),
		pt(x-k*rx, y+ry), pt(x-rx, y+k*ry), pt(x-rx, y))
}

func (d *drawing) line(a, b artPoint, width float32, c color.NRGBA) {
	length := float32(math.Hypot(float64(b.x-a.x), float64(b.y-a.y)))
	if length == 0 {
		return
	}
	x, y := (b.y-a.y)*width/length/2, (a.x-b.x)*width/length/2
	d.poly(c, pt(a.x+x, a.y+y), pt(b.x+x, b.y+y), pt(b.x-x, b.y-y), pt(a.x-x, a.y-y))
	d.oval(a.x, a.y, width/2, width/2, c)
	d.oval(b.x, b.y, width/2, width/2, c)
}

func rgb(code uint32) color.NRGBA {
	return color.NRGBA{uint8(code >> 16), uint8(code >> 8), uint8(code), 255}
}
func tone(c color.NRGBA, other color.NRGBA, amount int) color.NRGBA {
	mix := func(a, b uint8) uint8 { return uint8((int(a)*(100-amount) + int(b)*amount) / 100) }
	return color.NRGBA{mix(c.R, other.R), mix(c.G, other.G), mix(c.B, other.B), c.A}
}

type animalDesign struct {
	coat                                                     [7]uint32 // primary, secondary, muzzle, ears, paws, tail tip, eyes
	bodyY, bodyHeight, headX, headY, headWidth, headHeight   float32
	legWidth, muzzle, earHeight, tailLength, tailWidth, gait float32
	ears, markings                                           string
}

// Original companion silhouettes. Every measurement is in a shared 128-unit
// view box and uses the same ground baseline for portraits and native windows.
var illustratedAnimals = map[string]animalDesign{
	"wolf":         {[7]uint32{0x8294aa, 0x4c5c74, 0xe7d9bb, 0xc68a86, 0x536178, 0xb9c4c6, 0xd3a762}, 74, 17, 90, 54, 19, 17, 9, 15, 21, 28, 8, 1, "pointed", "ruff"},
	"fox":          {[7]uint32{0xd47d48, 0xb6533c, 0xffebc7, 0xb77372, 0x4b3742, 0xf5ddba, 0xdcae57}, 77, 13, 91, 57, 16, 15, 7, 17, 24, 31, 11, 1.15, "pointed", "bibs"},
	"cat":          {[7]uint32{0xa4846d, 0x735758, 0xf1d6b3, 0xd49d9d, 0x866650, 0x604c50, 0x94bb84}, 79, 13, 94, 58, 16, 16, 7, 7, 16, 29, 4, .85, "pointed", "tabby"},
	"dragon":       {[7]uint32{0x619c84, 0x456880, 0xe5ce8b, 0xdd9293, 0x3c747b, 0xd8a0a4, 0xf2bc59}, 80, 16, 92, 55, 18, 16, 9, 12, 17, 31, 6, .78, "horned", "scales"},
	"sabertooth":   {[7]uint32{0xbc895b, 0x795b54, 0xf3dbb7, 0xb77b76, 0xa17960, 0x795849, 0xe5ab4f}, 73, 21, 92, 54, 21, 20, 13, 9, 9, 12, 6, .72, "round", "saber"},
	"snow-leopard": {[7]uint32{0xcad3d6, 0x6f7a8d, 0xf4eee2, 0xc4929d, 0xaeb9c4, 0x808297, 0x7eacbf}, 77, 16, 91, 56, 18, 16, 9, 8, 9, 34, 8, .88, "round", "rosettes"},
	"panther":      {[7]uint32{0x414057, 0x292a40, 0x77718b, 0x876f88, 0x38354a, 0x67637c, 0xe4c56a}, 76, 16, 92, 55, 17, 16, 9, 8, 10, 31, 5, .9, "round", "shadow"},
	"cheetah":      {[7]uint32{0xe0ae66, 0x704d41, 0xf8e2b2, 0xc27b75, 0xc89658, 0x745451, 0xa1673c}, 69, 13, 95, 52, 15, 14, 6, 6, 9, 29, 5, 1.4, "round", "spots"},
	"dog":          {[7]uint32{0xca9b77, 0x84584b, 0xf4dfbd, 0xb77e7d, 0xf1d5ad, 0x9c6a51, 0x684338}, 76, 17, 89, 55, 19, 16, 10, 11, 18, 22, 6, 1.05, "floppy", "patches"},
}

func animalArt(kind string) animalDesign {
	if a, ok := illustratedAnimals[kind]; ok {
		return a
	}
	return illustratedAnimals["wolf"]
}

func animalColors(a animalDesign, f familiar.Resident) [7]color.NRGBA {
	var colors [7]color.NRGBA
	for i, value := range a.coat {
		colors[i] = rgb(value)
	}
	if f.Appearance != "" {
		label := strings.ToLower(f.Appearance)
		switch {
		case strings.Contains(label, "rust") || strings.Contains(label, "red") || strings.Contains(label, "copper") || strings.Contains(label, "amber"):
			colors[0], colors[1] = rgb(0xb87957), rgb(0x714b47)
		case strings.Contains(label, "night") || strings.Contains(label, "black") || strings.Contains(label, "dark"):
			colors[0], colors[1] = rgb(0x505568), rgb(0x33394c)
		case strings.Contains(label, "white") || strings.Contains(label, "snow"):
			colors[0], colors[1] = rgb(0xe4e9e9), rgb(0x9dacc1)
		}
	}
	for i, value := range f.Palette {
		if code, ok := artHex(value); ok {
			colors[i] = code
		}
	}
	return colors
}

func animalAction(activity string) string {
	switch activity {
	case "walk", "run", "carry", "sit", "rest", "sleep", "held", "happy", "play", "greet", "collect", "work", "gift", "idle":
		return activity
	case "starting", "turning", "slow walking", "walking", "exploring", "following", "approaching", "settling", "arriving":
		return "walk"
	case "trotting", "running", "pouncing", "jumping":
		return "run"
	case "carrying object", "carrying":
		return "carry"
	case "sitting", "observing", "stopping":
		return "sit"
	case "resting", "lying", "lying down":
		return "rest"
	case "sleeping":
		return "sleep"
	case "carried", "held sleepy", "being carried", "picked up":
		return "held"
	case "being petted", "petted", "excited", "affectionate":
		return "happy"
	case "playing":
		return "play"
	case "greeting", "talking", "socialising", "socializing", "waving":
		return "greet"
	case "collecting", "digging", "inspecting object", "gathering":
		return "collect"
	case "building", "maintaining", "repairing", "construction", "maintenance":
		return "work"
	case "giving", "receiving", "giving gift", "receiving gift", "gifting", "gift handoff":
		return "gift"
	default:
		return "idle"
	}
}

type artFrame struct {
	image *image.NRGBA
	mouth artPoint
}

type artKey struct {
	species, appearance, action string
	palette                     familiar.Palette
	collar                      familiar.Collar
	size, phase, phases         int
}

var companionArt = struct {
	sync.Mutex
	frames map[artKey]artFrame
	order  []artKey
}{frames: make(map[artKey]artFrame)}

func illustratedFrame(f familiar.Resident, activity string, phase, phases, size int) artFrame {
	key := artKey{f.Species, f.Appearance, animalAction(activity), f.Palette, f.Collar, size, phase, phases}
	companionArt.Lock()
	frame, ok := companionArt.frames[key]
	companionArt.Unlock()
	if ok {
		return frame
	}
	frame = renderAnimal(key)
	companionArt.Lock()
	defer companionArt.Unlock()
	if existing, ok := companionArt.frames[key]; ok {
		return existing
	}
	if len(companionArt.order) == 224 {
		delete(companionArt.frames, companionArt.order[0])
		companionArt.order = companionArt.order[1:]
	}
	companionArt.frames[key] = frame
	companionArt.order = append(companionArt.order, key)
	return frame
}

func renderAnimal(k artKey) artFrame {
	d := illustration(k.size)
	a := animalArt(k.species)
	colors := animalColors(a, familiar.Resident{Species: k.species, Appearance: k.appearance, Palette: k.palette})
	base, detail, muzzle, inner, paw, tip, iris := colors[0], colors[1], colors[2], colors[3], colors[4], colors[5], colors[6]
	ink, shine := tone(base, rgb(0x191d2b), 78), tone(base, rgb(0xfff0d7), 32)
	far := tone(base, detail, 55)
	seconds := float64(k.phase) / float64(k.phases)
	osc := float32(math.Sin(seconds * 2 * math.Pi))
	walk, run, carry := k.action == "walk", k.action == "run", k.action == "carry"
	floor, body, hx, hy := float32(111), a.bodyY, a.headX, a.headY
	stride, reach := float32(0), float32(0)
	sitting, resting, sleeping := k.action == "sit", k.action == "rest", k.action == "sleep"
	held := k.action == "held"
	if walk || run || carry {
		stride = 8 * a.gait
		if run {
			stride *= 1.6
		}
		body -= osc * osc * stride * .22
		hy += osc * 1.6
	}
	if sitting {
		body += 9
		hx -= 6
		hy += 3
	}
	if resting || sleeping {
		body += 17 + osc*.7
		hx -= 2
		hy += 30 + osc*.6
	}
	if held {
		floor -= 10
		body -= 8
		hy -= 9
		stride = 4
	}
	if k.action == "play" {
		body -= max(0, osc) * 7
		hy += 7 - osc*9
		reach = 6
	}
	if k.action == "collect" || k.action == "work" {
		hy += 12 + osc*5
		reach = 8
	}
	if k.action == "greet" || k.action == "gift" {
		hy += osc * 3
		reach = 6
	}
	if k.action == "happy" {
		hx -= osc * 2
		hy += 2 + osc*2
	}
	if !walk && !run && !carry && !resting && !sleeping {
		body += osc * .8
	}

	tailY := body - 7 + osc*3
	if a.markings == "bibs" || a.markings == "ruff" {
		tailY += 8
	}
	if k.action == "happy" || k.action == "play" {
		tailY -= osc * 6
	}
	if sleeping || resting {
		tailY = floor - 3 + osc
	}
	tx := max(8, 40-a.tailLength)
	tailSize := a.tailWidth
	d.path(pt(45, body+2), ink, pt(30, body), pt(tx+3, tailY+8), pt(tx, tailY),
		pt(tx-4, tailY-tailSize), pt(tx+5, tailY-tailSize-4), pt(tx+11, tailY-tailSize),
		pt(tx+17, tailY), pt(33, body-7), pt(46, body-9))
	d.path(pt(43, body-1), base, pt(28, body-2), pt(tx+4, tailY+3), pt(tx+2, tailY-3),
		pt(tx, tailY-tailSize), pt(tx+7, tailY-tailSize-1), pt(tx+12, tailY-tailSize+2),
		pt(tx+17, tailY), pt(33, body-9), pt(46, body-7))
	d.oval(tx+5, tailY-tailSize*.6, 3+a.tailWidth*.27, a.tailWidth*.58, tip)

	leg := func(x, y, offset, rise float32, fur color.NRGBA) {
		ankle := pt(x+offset, floor-rise-4)
		joint := pt(x+offset*.44-2, (y+ankle.y)/2+1)
		start := pt(x, y)
		w := a.legWidth
		d.line(start, joint, w+3, ink)
		d.line(joint, ankle, w*.72+3, ink)
		d.oval(ankle.x+2, ankle.y+1, w*.68, 4.6, ink)
		d.line(start, joint, w, fur)
		d.line(joint, ankle, w*.72, fur)
		d.oval(ankle.x+2, ankle.y, w*.57, 3.8, paw)
		if k.phases > 4 {
			d.oval(ankle.x+4, ankle.y+.4, 1.2, .7, tone(paw, muzzle, 36))
		}
	}
	flex := osc * stride
	if !resting && !sleeping {
		leg(46, body+3, flex*.72+4, max(0, flex*.5)+1, far)
		leg(80, body+2, -flex*.76+3, max(0, -flex*.5)+2, far)
	}
	bodyWidth := float32(30)
	if a.markings == "saber" {
		bodyWidth = 33
	}
	if a.markings == "spots" {
		bodyWidth = 32
	}
	d.oval(62, body, bodyWidth+2, a.bodyHeight+2, ink)
	d.oval(62, body-1, bodyWidth, a.bodyHeight, base)
	d.oval(61, body+5, bodyWidth-6, a.bodyHeight*.61, far)
	d.oval(56, body-7, bodyWidth*.67, a.bodyHeight*.37, shine)
	d.oval(39, body+1, 7, a.bodyHeight*.68, base)
	d.oval(81, body+1, 13, a.bodyHeight*.87, base)
	if resting || sleeping {
		d.oval(60, floor-3, 24, 7, ink)
		d.oval(61, floor-4, 22, 5, base)
		d.oval(86, floor-3, 13, 6, ink)
		d.oval(87, floor-4, 12, 4, paw)
	} else {
		leg(46, body+7, -flex-3, max(0, -flex*.53), base)
		leg(83, body+8, flex+reach, max(0, flex*.55)+max(0, osc*reach), base)
	}
	d.markAnimal(a.markings, body, base, detail, shine)
	if a.markings == "scales" {
		d.path(pt(54, body+4), ink, pt(47, body-3), pt(42, body-11), pt(33, body-27),
			pt(47, body-27), pt(52, body-23), pt(55, body-19),
			pt(63, body-23), pt(71, body-23), pt(76, body-21),
			pt(70, body-14), pt(69, body-4), pt(60, body+3))
		d.poly(detail, pt(35, body-25), pt(55, body-17), pt(73, body-20), pt(59, body+1))
		d.poly(inner, pt(43, body-21), pt(56, body-15), pt(67, body-17), pt(58, body-1))
	}
	mouth := d.animalHead(a, k, hx, hy, osc, base, detail, muzzle, inner, iris, ink, shine)
	return artFrame{d.finish(), mouth}
}

func (d *drawing) markAnimal(mark string, y float32, base, dark, shine color.NRGBA) {
	switch mark {
	case "rosettes", "spots", "shadow":
		for i, p := range [...]artPoint{{40, -4}, {47, 3}, {49, -9}, {55, -2}, {56, 8}, {61, -8}, {64, 3}, {66, 11}, {70, -4}, {75, 5}, {77, -9}, {81, -1}, {86, 6}} {
			width := float32(1.7) + float32(i%3)*.65
			ink := dark
			if mark == "shadow" {
				ink = tone(base, dark, 69)
			}
			d.oval(p.x, y+p.y, width, width*.8, ink)
			if mark == "rosettes" {
				d.oval(p.x+.5, y+p.y-.3, width*.50, width*.36, tone(base, shine, 45))
			}
		}
	case "tabby":
		for i := 0; i < 5; i++ {
			x := float32(41 + i*8)
			d.poly(dark, pt(x, y-10), pt(x+5, y-10), pt(x+7, y-1), pt(x+3, y+1))
		}
	case "ruff", "bibs":
		d.path(pt(85, y-9), dark, pt(79, y-4), pt(78, y+7), pt(83, y+10),
			pt(85, y+4), pt(93, y+4), pt(92, y-7), pt(91, y-7), pt(89, y-8), pt(85, y-9))
	case "patches":
		d.oval(49, y-3, 11, 7, dark)
		d.oval(48, y-6, 9, 5, tone(dark, shine, 26))
	case "saber":
		for _, x := range []float32{46, 53, 60, 67, 74} {
			d.oval(x, y-3+(x-45)*.17, 1.5, 1.3, dark)
		}
	}
}

func (d *drawing) animalHead(a animalDesign, k artKey, x, y, osc float32, base, dark, muzzle, inner, iris, ink, shine color.NRGBA) artPoint {
	w, h := a.headWidth, a.headHeight
	ear := func(ex, ey, width, high float32, far bool) {
		fur := base
		if far {
			fur = dark
		}
		switch a.ears {
		case "round":
			d.oval(ex, ey-high*.4, width, high, ink)
			d.oval(ex, ey-high*.4, width-1.6, high-1.7, fur)
			d.oval(ex+.7, ey-high*.48, width*.54, high*.53, inner)
		case "floppy":
			d.path(pt(ex-6, ey-8), ink, pt(ex+4, ey-11), pt(ex+8, ey-2), pt(ex+7, ey+8),
				pt(ex+6, ey+26), pt(ex-10, ey+26), pt(ex-11, ey+12), pt(ex-11, ey+4), pt(ex-13, ey), pt(ex-6, ey-8))
			d.oval(ex-2, ey+7, 7, 13, fur)
			d.oval(ex-3, ey+8, 3, 7, tone(inner, fur, 55))
		default:
			lean := osc * 2
			d.path(pt(ex-width, ey+4), ink, pt(ex-width, ey-7), pt(ex-5+lean, ey-high-4), pt(ex-2+lean, ey-high),
				pt(ex+4+lean, ey-high+3), pt(ex+width, ey-9), pt(ex+width, ey+4))
			d.poly(fur, pt(ex-width+2, ey+3), pt(ex-2+lean, ey-high+3), pt(ex+width-2, ey+3))
			d.poly(inner, pt(ex-width+4, ey+1), pt(ex-2+lean, ey-high+8), pt(ex+width-4, ey+1))
		}
	}
	ear(x+w*.49, y-h*.62, 6, a.earHeight*.83, true)
	if a.ears != "floppy" {
		ear(x-w*.53, y-h*.62, 7, a.earHeight, false)
	}
	if a.ears == "horned" {
		d.poly(ink, pt(x-7, y-h+1), pt(x-5, y-h-23), pt(x+2, y-h-18), pt(x+6, y-h+1))
		d.poly(muzzle, pt(x-5, y-h), pt(x-4, y-h-20), pt(x+3, y-h+1))
		d.poly(dark, pt(x-17, y+2), pt(x-29, y-4), pt(x-25, y+9), pt(x-17, y+13))
	}
	d.oval(x, y, w+1.6, h+1.5, ink)
	d.oval(x, y-.8, w, h, base)
	d.oval(x-4, y-8, w*.64, h*.39, shine)
	d.oval(x-4, y+8, w*.72, h*.45, muzzle)
	if a.ears == "floppy" {
		ear(x-w*.53, y-h*.36, 8, a.earHeight, false)
	}

	end := float32(math.Min(float64(x+w*.63+a.muzzle), 123))
	my := y + 6
	d.path(pt(x+1, my-4), ink, pt(x+9, my-10), pt(end-3, my-7), pt(end, my-4),
		pt(end+4, my+6), pt(end-5, my+10), pt(x+7, my+9), pt(x+1, my+7), pt(x+1, my+1), pt(x+1, my-4))
	d.path(pt(x+2, my-3), muzzle, pt(x+10, my-8), pt(end-4, my-6), pt(end-1, my-3),
		pt(end+1, my+5), pt(end-4, my+9), pt(x+7, my+8), pt(x+2, my+6), pt(x+2, my+1), pt(x+2, my-3))
	d.oval(end-2, my-2, 3.6, 2.7, ink)
	d.oval(end-1, my-3, 1.2, .65, tone(ink, muzzle, 42))
	d.path(pt(end-3, my+3), ink, pt(end-5, my+6), pt(x+10, my+7), pt(x+8, my+4),
		pt(x+13, my+7), pt(end-6, my+7), pt(end-3, my+3))
	if a.markings == "saber" {
		for _, dx := range []float32{5, 12} {
			p := end - dx
			d.path(pt(p-2, my+3), ink, pt(p+1, my+1), pt(p+4, my+5), pt(p+2, my+8),
				pt(p+1, my+14), pt(p-3, my+17), pt(p-4, my+17), pt(p-2, my+11), pt(p-3, my+8), pt(p-2, my+3))
			d.path(pt(p-1, my+4), rgb(0xfff0cf), pt(p+1, my+3), pt(p+3, my+6), pt(p+1, my+9),
				pt(p, my+13), pt(p-2, my+15), pt(p-3, my+16), pt(p-1, my+10), pt(p-2, my+7), pt(p-1, my+4))
		}
	}
	ex, ey := x+5, y-5
	if a.markings == "spots" {
		d.line(pt(ex+2, ey+4), pt(end-5, my+3), 2.1, dark)
		d.oval(x-6, y-1, 1.6, 1.5, dark)
		d.oval(x-8, y+4, 1.3, 1.4, dark)
	}
	if a.markings == "rosettes" {
		d.oval(x-5, y-3, 2, 1.6, dark)
		d.oval(x-9, y+1, 1.5, 1.3, dark)
	}
	if a.markings == "tabby" {
		d.poly(dark, pt(x-7, y-h+3), pt(x-2, y-h+3), pt(x+1, y-8))
		d.poly(dark, pt(x, y-h+3), pt(x+5, y-h+4), pt(x+5, y-9))
	}
	closed := k.action == "sleep" || k.action == "happy" && osc > .1 || k.phases >= 8 && k.phase == k.phases-1
	if closed {
		d.path(pt(ex-5, ey+1), ink, pt(ex-1, ey-4), pt(ex+3, ey-4), pt(ex+6, ey+1), pt(ex+3, ey-1), pt(ex-2, ey-1), pt(ex-5, ey+1))
	} else {
		d.oval(ex, ey, 5.7, 5.5, ink)
		d.oval(ex+.4, ey-.1, 4.5, 4.4, rgb(0xfff3e2))
		d.oval(ex+1.5, ey+.2, 3.15, 3.75, iris)
		pupil := float32(1.65)
		if a.markings == "tabby" || a.markings == "scales" {
			pupil = 1.05
		}
		d.oval(ex+2, ey+.4, pupil, 2.7, ink)
		d.oval(ex+.6, ey-1.6, 1.05, 1, rgb(0xfff9e9))
	}
	if k.action == "happy" || k.action == "greet" {
		d.oval(x-3, y+4, 5, 2.3, tone(inner, muzzle, 24))
	}
	if k.phases > 4 && (a.markings == "tabby" || a.markings == "rosettes" || a.markings == "shadow" || a.markings == "spots") {
		for _, dy := range []float32{0, 2.6, 5} {
			d.line(pt(x+6, my+dy), pt(x-8, my+dy*1.8-3), .65, tone(ink, muzzle, 53))
		}
	}
	c := makeCollar(k.collar)
	if c.style != "" && c.style != "none" {
		edge := pt(x-w*.72, y+h*.70)
		to := pt(x-w*.24, y+h+3)
		d.line(edge, to, 6, ink)
		d.line(edge, to, 4.1, c.primary)
		d.line(edge.add(pt(1, -1.8)), to.add(pt(1, -1.8)), 1.6, c.secondary)
		if c.style == "cyber" || c.style == "studded" {
			dot := c.glow
			if c.style == "studded" {
				dot = c.buckle
			}
			for i := float32(0); i <= 1; i += .33 {
				d.oval(edge.x+(to.x-edge.x)*i, edge.y+(to.y-edge.y)*i, 1, 1, dot)
			}
		}
		switch c.tag {
		case "circle":
			d.oval(to.x, to.y+4, 3.2, 3.2, c.buckle)
		case "diamond":
			d.poly(c.buckle, to.add(pt(0, 1)), to.add(pt(3, 5)), to.add(pt(0, 9)), to.add(pt(-3, 5)))
		case "heart":
			d.oval(to.x-1.6, to.y+4, 2.5, 2.5, c.buckle)
			d.oval(to.x+1.6, to.y+4, 2.5, 2.5, c.buckle)
			d.poly(c.buckle, to.add(pt(-3.9, 4)), to.add(pt(3.9, 4)), to.add(pt(0, 9)))
		}
	}
	return pt(end-1, my+5)
}

func illustratedAtlas(f familiar.Resident, pose string, phases, size int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size*phases, size))
	for i := 0; i < phases; i++ {
		r := illustratedFrame(f, pose, i, phases, size)
		draw.Draw(out, image.Rect(i*size, 0, (i+1)*size, size), r.image, image.Point{}, draw.Src)
	}
	return out
}
