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

// The shoulder, hip and paws share a ground line across the nine profiles.
// Keeping that line fixed also aligns the art with the existing desktop hit mask.
var illustratedAnimals = map[string]animalDesign{
	"wolf":         {[7]uint32{0x8294aa, 0x4c5c74, 0xe7d9bb, 0xc68a86, 0x536178, 0xb9c4c6, 0xd3a762}, 72, 17, 91, 52, 16, 13, 9.5, 15, 13, 39, 10.5, 1, "pointed", "ruff"},
	"fox":          {[7]uint32{0xd47d48, 0xb6533c, 0xffebc7, 0xb77372, 0x4b3742, 0xf5ddba, 0xdcae57}, 79, 12, 94, 65, 13, 12, 6, 16, 19, 34, 10, 1.15, "pointed", "bibs"},
	"cat":          {[7]uint32{0xa4846d, 0x735758, 0xf1d6b3, 0xd49d9d, 0x866650, 0x604c50, 0x94bb84}, 81, 13, 94, 64, 13, 12, 6.5, 6, 12, 29, 3.8, .85, "pointed", "tabby"},
	"dragon":       {[7]uint32{0x619c84, 0x456880, 0xe5ce8b, 0xdd9293, 0x3c747b, 0xd8a0a4, 0xf2bc59}, 82, 16, 96, 59, 15, 13, 9, 12, 10, 34, 6.7, .78, "horned", "scales"},
	"sabertooth":   {[7]uint32{0xbc895b, 0x795b54, 0xf3dbb7, 0xb77b76, 0xa17960, 0x795849, 0xe5ab4f}, 74, 20, 96, 59, 17, 15, 12, 8, 8, 9, 5, .72, "round", "saber"},
	"snow-leopard": {[7]uint32{0xcad3d6, 0x6f7a8d, 0xf4eee2, 0xc4929d, 0xaeb9c4, 0x808297, 0x7eacbf}, 78, 16, 97, 63, 15, 12, 9, 7, 7, 36, 6.3, .88, "round", "rosettes"},
	"panther":      {[7]uint32{0x414057, 0x292a40, 0x77718b, 0x876f88, 0x38354a, 0x67637c, 0xe4c56a}, 77, 14, 99, 65, 14, 11, 8, 7, 7, 34, 3.8, .9, "round", "shadow"},
	"cheetah":      {[7]uint32{0xe0ae66, 0x704d41, 0xf8e2b2, 0xc27b75, 0xc89658, 0x745451, 0xa1673c}, 68, 13, 98, 53, 12, 10.5, 5.2, 6, 7, 31, 3.6, 1.4, "round", "spots"},
	"dog":          {[7]uint32{0xca9b77, 0x84584b, 0xf4dfbd, 0xb77e7d, 0xf1d5ad, 0x9c6a51, 0x684338}, 76, 15, 93, 58, 16, 13.5, 9, 9, 15, 24, 4.7, 1.05, "floppy", "patches"},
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
	ink, shine := tone(base, rgb(0x1d2533), 77), tone(base, rgb(0xfff0d7), 28)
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

	hip, shoulder := float32(43), float32(82)
	belly := body + a.bodyHeight*.58
	back := body - a.bodyHeight*.62
	if sitting {
		hip -= 4
		belly += 5
	}
	d.animalTail(a, hip, body, floor, osc, k.action, base, detail, tip, ink)

	flex := osc * stride
	if !resting && !sleeping {
		d.animalLeg(pt(hip+3, body+3), floor-1, flex*.76+3, max(0, flex*.45)+1, a.legWidth*.9, true, far, tone(paw, ink, 25), ink)
		d.animalLeg(pt(shoulder+4, body+2), floor-1, -flex*.74+4, max(0, -flex*.45)+1, a.legWidth*.9, false, far, tone(paw, ink, 25), ink)
	}
	d.path(pt(hip-11, body+7), ink,
		pt(hip-15, body), pt(hip-10, back-5), pt(hip+4, back-2),
		pt(hip+18, back+2), pt(shoulder-13, back+4), pt(shoulder-4, back-4),
		pt(shoulder+17, back-10), pt(shoulder+21, body+14), pt(shoulder+4, body+a.bodyHeight*.76),
		pt(shoulder-15, belly+1), pt(hip+20, belly-4), pt(hip+10, belly+3),
		pt(hip-1, belly+8), pt(hip-8, belly+3), pt(hip-11, body+7))
	d.path(pt(hip-8, body+6), base,
		pt(hip-12, body), pt(hip-8, back-3), pt(hip+4, back),
		pt(hip+20, back+3), pt(shoulder-11, back+6), pt(shoulder-3, back-2),
		pt(shoulder+15, back-7), pt(shoulder+19, body+13), pt(shoulder+3, body+a.bodyHeight*.76-2),
		pt(shoulder-15, belly-1), pt(hip+20, belly-6), pt(hip+9, belly+1),
		pt(hip-3, belly+5), pt(hip-7, belly+2), pt(hip-8, body+6))
	d.path(pt(hip-6, body+7), tone(base, detail, 32),
		pt(hip+7, belly+2), pt(shoulder-25, belly-11), pt(shoulder-5, body+4),
		pt(shoulder+2, body+6), pt(shoulder+10, body+10), pt(shoulder+6, body+14),
		pt(shoulder-15, belly+1), pt(hip+19, belly-6), pt(hip+8, belly+2),
		pt(hip+2, belly+4), pt(hip-4, belly+2), pt(hip-6, body+7))
	d.path(pt(hip-5, back+5), tone(base, shine, 45),
		pt(hip+5, back-1), pt(hip+14, back+2), pt(hip+22, back+4),
		pt(shoulder-8, back+8), pt(shoulder-5, back+3), pt(shoulder+5, back+3),
		pt(shoulder-6, back+7), pt(shoulder-7, back+11), pt(hip+17, back+9),
		pt(hip+7, back+5), pt(hip+1, back+4), pt(hip-5, back+5))
	if resting || sleeping {
		d.oval(49, floor-5, 14, 6, ink)
		d.oval(49, floor-6, 12, 4.4, base)
		d.oval(88, floor-4, 15, 5.5, ink)
		d.oval(89, floor-4, 13, 3.5, paw)
	} else {
		hipDepth := float32(4)
		if sitting {
			hipDepth = 11
		}
		d.animalLeg(pt(hip, body+hipDepth), floor, -flex-2, max(0, -flex*.54), a.legWidth, true, base, paw, ink)
		d.animalLeg(pt(shoulder+1, body+4), floor, flex+reach, max(0, flex*.55)+max(0, osc*reach), a.legWidth, false, base, paw, ink)
	}
	d.markAnimal(a.markings, body, base, detail, shine)
	d.animalNeck(a, hx, hy, body, base, detail, muzzle, ink)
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

func (d *drawing) animalLeg(root artPoint, floor, offset, rise, width float32, hind bool, fur, paw, ink color.NRGBA) {
	foot := pt(root.x+offset, floor-rise)
	upper := pt(root.x-2+offset*.32, (root.y+foot.y)*.5)
	hock := pt(foot.x, foot.y-7)
	thigh := width * .56
	if hind {
		upper.x = root.x + 4 + offset*.38
		hock.x -= 4
		thigh *= 1.45
	}
	shin := max(1.7, width*.26)
	draw := func(border float32, shade color.NRGBA) {
		d.path(pt(root.x-thigh-border, root.y), shade,
			pt(root.x-thigh-border, root.y-6), pt(root.x+thigh+border, root.y-7), pt(root.x+thigh+border, root.y),
			pt(root.x+thigh, root.y+8), pt(upper.x+width*.36+border, upper.y-2), pt(upper.x+width*.36+border, upper.y+2),
			pt(upper.x+width*.2, upper.y+6), pt(hock.x+shin+border, hock.y-2), pt(foot.x+shin+border, foot.y-4),
			pt(foot.x+shin, foot.y), pt(foot.x-shin, foot.y), pt(foot.x-shin-border, foot.y-4),
			pt(hock.x-shin-border, hock.y), pt(upper.x-width*.38-border, upper.y+3), pt(upper.x-width*.38-border, upper.y-1),
			pt(upper.x-width*.42, upper.y-4), pt(root.x-thigh-border, root.y+6), pt(root.x-thigh-border, root.y))
	}
	draw(1.25, ink)
	draw(0, fur)
	d.oval(foot.x+width*.18, foot.y-.8, max(3.2, width*.46)+1.2, 3.8, ink)
	d.oval(foot.x+width*.22, foot.y-1.2, max(3.1, width*.46), 2.65, paw)
	d.line(pt(foot.x+width*.4, foot.y-1.7), pt(foot.x+width*.4, foot.y-.2), .75, tone(paw, ink, 42))
}

func (d *drawing) animalTail(a animalDesign, hip, body, floor, wave float32, action string, base, dark, tip, ink color.NRGBA) {
	root := pt(hip-4, body-a.bodyHeight*.21)
	if a.markings == "ruff" {
		d.wolfTail(root.add(pt(6, 0)), floor, wave, a.tailLength, a.tailWidth, action, base, dark, tip, ink)
		return
	}
	lift, curve, wag := float32(0), float32(11), float32(3)
	switch a.markings {
	case "bibs":
		lift, curve, wag = 3, 10, 4
	case "tabby", "shadow":
		lift, curve, wag = -30, -5, 6
	case "rosettes":
		lift, curve = 4, 17
	case "spots":
		lift, curve = -6, 12
	case "patches":
		lift, curve, wag = -20, -6, 8
	case "saber":
		lift, curve, wag = 5, 1, 2
	case "scales":
		lift, curve, wag = 9, 15, 5
	}
	length := a.tailLength
	switch action {
	case "walk", "carry":
		lift, wag = lift*.58, wag*.6
	case "run":
		lift, curve, wag = lift*.28-5, curve*.55, wag*.5
		length += 4
	case "rest", "sleep":
		lift, curve, wag = floor-root.y-8, floor-root.y-6, .7
		length *= .75
	case "greet", "gift", "happy", "play":
		lift, wag = lift-7, wag*1.65
	case "held":
		lift, curve = max(lift, 9), curve*.5
	}
	end := pt(max(a.tailWidth+4, root.x-length), min(floor-4, root.y+lift+wave*wag))
	bend := pt(root.x-(root.x-end.x)*.58, min(floor-4, root.y+curve+wave*wag*.45))
	w := a.tailWidth
	shaft, tipWidth := w*.82, w*.32
	if a.markings == "tabby" || a.markings == "shadow" {
		shaft, tipWidth = w*.74, w*.68
	}
	if a.markings == "saber" {
		tipWidth = w * .54
	}
	draw := func(border float32, shade color.NRGBA) {
		d.path(root.add(pt(1, -w*.49-border)), shade,
			pt(root.x-8, root.y-w*.52-border), pt(bend.x+4, bend.y-shaft-border), end.add(pt(2, -tipWidth-border)),
			end.add(pt(-tipWidth*.7, -tipWidth-border)), end.add(pt(-tipWidth-border, -tipWidth*.08)), end.add(pt(-tipWidth*.4, tipWidth+border)),
			pt(bend.x-5, bend.y+shaft+border), pt(root.x-7, root.y+w*.69+border), root.add(pt(2, w*.48+border)))
	}
	draw(1.2, ink)
	draw(0, base)
	d.path(end.add(pt(2, -tipWidth)), tip,
		end.add(pt(-tipWidth*.7, -tipWidth)), end.add(pt(-tipWidth, -tipWidth*.08)), end.add(pt(-tipWidth*.4, tipWidth)),
		end.add(pt(1, tipWidth)), end.add(pt(3, tipWidth*.8)), end.add(pt(5, tipWidth*.65)),
		end.add(pt(3, tipWidth*.25)), end.add(pt(4, -tipWidth*.6)), end.add(pt(2, -tipWidth)))
	if a.markings == "rosettes" || a.markings == "spots" || a.markings == "tabby" {
		d.line(end.add(pt(3, -tipWidth*.55)), end.add(pt(3, tipWidth*.56)), 1.15, dark)
	}
	if a.markings == "scales" {
		d.poly(dark, end.add(pt(-2, 1)), end.add(pt(-7, -3)), end.add(pt(-4, 5)), end.add(pt(2, 5)))
	}
}

// Integrate a chain of fixed-length segments so wagging bends around the
// rump and swinging the tip never lengthens the tail.
func wolfTailSpine(root artPoint, floor, wave, length float32, action string) [13]artPoint {
	angle, curve, wag := .37, .33, .13
	switch action {
	case "walk", "carry":
		angle, curve, wag = .18, .37, .12
	case "run":
		angle, curve, wag = -.21, .22, .10
	case "rest", "sleep":
		angle, curve, wag = .36, -.72, .025
	case "greet", "gift", "happy", "play":
		angle, curve, wag = .04, .29, .45
	case "held":
		angle, curve = .47, .12
	}
	var points [13]artPoint
	points[0] = root
	step := float64(length) / float64(len(points)-1)
	for i := 1; i < len(points); i++ {
		u := (float64(i) - .5) / float64(len(points)-1)
		heading := angle + curve*u + float64(wave)*wag*(.58+u)
		last := points[i-1]
		heading = min(heading, math.Asin(max(-1, min(1, float64(floor-4-last.y)/step))))
		points[i] = last.add(pt(-float32(math.Cos(heading)*step), float32(math.Sin(heading)*step)))
	}
	return points
}

func (d *drawing) wolfTail(root artPoint, floor, wave, length, width float32, action string, base, dark, tip, ink color.NRGBA) {
	spine := wolfTailSpine(root, floor, wave, length, action)
	radii := [...]float32{.53, .61, .72, .84, .83, .80, .72, .69, .58, .47, .35, .22, .02}
	outline := func(first, last int, border float32, shade color.NRGBA) {
		var points [26]artPoint
		n := last - first + 1
		for i := first; i <= last; i++ {
			behind, ahead := spine[max(0, i-1)], spine[min(len(spine)-1, i+1)]
			dx, dy := ahead.x-behind.x, ahead.y-behind.y
			r := (width*radii[i] + border) / float32(math.Hypot(float64(dx), float64(dy)))
			offset := pt(dy*r, -dx*r)
			points[i-first] = spine[i].add(offset)
			points[2*n-1-(i-first)] = spine[i].add(pt(-offset.x, -offset.y))
		}
		d.poly(shade, points[:2*n]...)
	}
	outline(0, len(spine)-1, 1.15, ink)
	outline(0, len(spine)-1, 0, base)
	outline(8, len(spine)-1, 0, tip)
	d.line(spine[3].add(pt(0, .34*width)), spine[7].add(pt(0, .33*width)), 1.3, tone(base, dark, 55))
}

func (d *drawing) animalNeck(a animalDesign, x, y, body float32, base, dark, muzzle, ink color.NRGBA) {
	shoulder := pt(78, body-9)
	draw := func(pad float32, shade color.NRGBA) {
		d.path(pt(x-12-pad, y-5), shade,
			pt(x-16-pad, y+3), pt(shoulder.x-6, shoulder.y-5), pt(shoulder.x-9, shoulder.y+8),
			pt(shoulder.x-3, body+12), pt(shoulder.x+12, body+15+pad), pt(shoulder.x+17, body+8),
			pt(shoulder.x+22, body+2), pt(x+13+pad, y+20), pt(x+9+pad, y+5),
			pt(x+6, y), pt(x-6, y-9-pad), pt(x-12-pad, y-5))
	}
	draw(1.5, ink)
	draw(0, base)
	if a.markings == "ruff" || a.markings == "bibs" || a.markings == "rosettes" || a.markings == "saber" {
		d.path(pt(x+5, y+5), tone(base, muzzle, 72),
			pt(x-2, y+11), pt(x-4, y+12), pt(x-8, y+13),
			pt(x-6, y+14), pt(x-5, y+15), pt(x-10, y+20),
			pt(x-4, y+18), pt(x-2, y+19), pt(x-6, y+25),
			pt(x-1, y+23), pt(x+2, body+8), pt(x+2, body+6),
			pt(x+7, body+4), pt(x+8, y+10), pt(x+5, y+5))
	} else {
		d.line(pt(x+2, y+12), pt(shoulder.x+13, body+6), 2, tone(base, dark, 48))
	}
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
			py := y + p.y*.63 - 1
			d.oval(p.x, py, width, width*.8, ink)
			if mark == "rosettes" {
				d.oval(p.x+.5, py-.3, width*.50, width*.36, tone(base, shine, 45))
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
	ear(x+w*.23, y-h*.74, 5, a.earHeight*.68, true)
	if a.ears != "floppy" {
		earWidth := float32(7)
		if a.markings == "ruff" {
			earWidth = 8.5
		}
		ear(x-w*.47, y-h*.67, earWidth, a.earHeight, false)
	}
	if a.ears == "horned" {
		d.path(pt(x-10, y-h+5), ink, pt(x-10, y-h-2), pt(x-15, y-h-13), pt(x-21, y-h-18),
			pt(x-9, y-h-16), pt(x-4, y-h-9), pt(x-2, y-h+3))
		d.path(pt(x-9, y-h+2), muzzle, pt(x-10, y-h-5), pt(x-15, y-h-12), pt(x-18, y-h-16),
			pt(x-9, y-h-12), pt(x-6, y-h-7), pt(x-4, y-h+2))
	}
	end := min(x+w*.60+a.muzzle, 122)
	my := y + 6
	bridge := y - h*.45
	if a.markings == "ruff" || a.markings == "bibs" {
		bridge = y - h*.23
	}
	draw := func(pad float32, shade color.NRGBA) {
		d.path(pt(x-w-pad, y-3), shade,
			pt(x-w-pad, y-h), pt(x-7, y-h-pad), pt(x+1, y-h-pad),
			pt(x+9, y-h-pad), pt(x+w*.54, y-h*.78), pt(x+w*.66, bridge),
			pt(x+w*.80, bridge+4), pt(end-2, bridge+4), pt(end+pad, my-3),
			pt(end+3+pad, my+4), pt(end-4, my+8+pad), pt(x+w*.36, my+7+pad),
			pt(x+w*.07, y+h+pad), pt(x-5, y+h+pad), pt(x-10, y+h*.68),
			pt(x-16, y+h*.56), pt(x-w-pad, y+5), pt(x-w-pad, y-3))
	}
	draw(1.7, ink)
	draw(0, base)
	d.path(pt(x-w+3, y-6), shine,
		pt(x-9, y-h+1), pt(x-1, y-h+1), pt(x+6, y-h+3),
		pt(x+4, y-h+4), pt(x+2, y-h+6), pt(x+1, y-h+8),
		pt(x-6, y-h+7), pt(x-9, y-7), pt(x-w+3, y-6))
	d.path(pt(x-w+3, y+1), muzzle,
		pt(x-7, y+6), pt(x+1, my+2), pt(x+6, my-2),
		pt(x+9, my-2), pt(end-2, my-3), pt(end, my),
		pt(end, my+4), pt(end-7, my+7), pt(x+w*.36, my+6),
		pt(x+1, y+h), pt(x-4, y+h-1), pt(x-8, y+h*.66),
		pt(x-11, y+h*.60), pt(x-w+4, y+6), pt(x-w+3, y+1))
	if a.ears == "floppy" {
		ear(x-w*.53, y-h*.36, 8, a.earHeight, false)
	}
	d.path(pt(end-5, my-4), ink,
		pt(end-2, my-6), pt(end+2, my-5), pt(end+1, my-3),
		pt(end, my-1), pt(end-2, my), pt(end-3, my+.8),
		pt(end-4, my-1), pt(end-5, my-2), pt(end-5, my-4))
	d.oval(end-2.4, my-4, 1.3, .65, tone(ink, muzzle, 53))
	d.path(pt(end-3, my+1), ink,
		pt(end-6, my+5), pt(x+10, my+5), pt(x+7, my+3),
		pt(x+12, my+7), pt(end-6, my+8), pt(end-3, my+1))
	if a.markings == "saber" {
		for _, dx := range []float32{5, 12} {
			p := end - dx
			d.path(pt(p-2, my+3), ink, pt(p+1, my+1), pt(p+4, my+5), pt(p+2, my+8),
				pt(p+1, my+14), pt(p-3, my+17), pt(p-4, my+17), pt(p-2, my+11), pt(p-3, my+8), pt(p-2, my+3))
			d.path(pt(p-1, my+4), rgb(0xfff0cf), pt(p+1, my+3), pt(p+3, my+6), pt(p+1, my+9),
				pt(p, my+13), pt(p-2, my+15), pt(p-3, my+16), pt(p-1, my+10), pt(p-2, my+7), pt(p-1, my+4))
		}
	}
	ex, ey := x+4, y-3
	if a.markings == "spots" {
		d.line(pt(ex+2, ey+2), pt(end-4, my+2), 2.5, dark)
		d.oval(x-6, y-1, 1.6, 1.5, dark)
		d.oval(x-8, y+3, 1.3, 1.4, dark)
	}
	if a.markings == "rosettes" {
		d.oval(x-5, y-3, 2, 1.6, dark)
		d.oval(x-9, y+1, 1.5, 1.3, dark)
	}
	if a.markings == "tabby" {
		d.poly(dark, pt(x-7, y-h+2), pt(x-2, y-h+1), pt(x+1, y-6))
		d.poly(dark, pt(x, y-h+1), pt(x+5, y-h+2), pt(x+5, y-8))
	}
	closed := k.action == "sleep" || k.action == "happy" && osc > .1 || k.phases >= 8 && k.phase == k.phases-1
	if closed {
		d.path(pt(ex-4, ey), ink, pt(ex-1, ey-2.5), pt(ex+2, ey-3), pt(ex+5, ey-.5),
			pt(ex+2, ey+.6), pt(ex-2, ey+.5), pt(ex-4, ey))
	} else {
		height := float32(4)
		if a.markings == "ruff" || a.markings == "shadow" || a.markings == "spots" {
			height = 3
		}
		d.path(pt(ex-5, ey), ink,
			pt(ex-2, ey-height-1), pt(ex+2, ey-height-1), pt(ex+5, ey-.8),
			pt(ex+4, ey+height), pt(ex, ey+height+1), pt(ex-5, ey))
		d.oval(ex+.7, ey-.3, 3.35, height*.79, iris)
		pupil := float32(1.6)
		if a.markings == "tabby" || a.markings == "scales" {
			pupil = 1.05
		}
		d.oval(ex+1.55, ey-.22, pupil, height*.58, ink)
		d.oval(ex+.1, ey-height*.37, 1.03, .86, rgb(0xfff9e9))
		if a.markings != "spots" {
			d.path(pt(ex-6, ey-3.5), tone(base, dark, 55),
				pt(ex-3, ey-height-2.9), pt(ex+1, ey-height-3), pt(ex+4, ey-height-.8),
				pt(ex+1, ey-height-1.6), pt(ex-3, ey-height-1), pt(ex-6, ey-3.5))
		}
	}
	if k.action == "happy" || k.action == "greet" {
		d.oval(x-3, y+4, 5, 2.3, tone(inner, muzzle, 24))
	}
	if k.size >= 64 && (a.markings == "tabby" || a.markings == "rosettes" || a.markings == "shadow" || a.markings == "spots") {
		for _, dy := range []float32{0, 2.6, 5} {
			d.line(pt(x+6, my+dy), pt(x-11, my+dy*1.8-3), .75, tone(ink, muzzle, 62))
		}
	}
	c := makeCollar(k.collar)
	if c.style != "" && c.style != "none" {
		edge := pt(x-w*.78, y+h*.44)
		to := pt(x-w*.19, y+h+1)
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
	return pt(end-2, my+3)
}

func illustratedAtlas(f familiar.Resident, pose string, phases, size int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size*phases, size))
	for i := 0; i < phases; i++ {
		r := illustratedFrame(f, pose, i, phases, size)
		draw.Draw(out, image.Rect(i*size, 0, (i+1)*size, size), r.image, image.Point{}, draw.Src)
	}
	return out
}
