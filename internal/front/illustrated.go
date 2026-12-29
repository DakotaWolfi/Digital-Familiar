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
	return &drawing{image: image.NewRGBA(image.Rect(0, 0, size, size)), raster: vector.NewRasterizer(size, size), scale: float32(size) / 128}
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
	case "walk", "run", "carry", "sit", "rest", "sleep", "held", "happy", "play", "greet", "collect", "work", "gift", "idle", "eat", "stalk", "wiggle", "pounce", "purr":
		return activity
	case "starting", "turning", "slow walking", "walking", "exploring", "following", "approaching", "settling", "arriving":
		return "walk"
	case "trotting", "running", "jumping":
		return "run"
	case "eating":
		return "eat"
	case "stalking":
		return "stalk"
	case "wiggling":
		return "wiggle"
	case "pouncing":
		return "pounce"
	case "being petted", "petted":
		return "purr"
	case "carrying object", "carrying":
		return "carry"
	case "sitting", "observing", "stopping":
		return "sit"
	case "resting", "lying", "lying down":
		return "rest"
	case "sleeping":
		return "sleep"
	case "carried", "held sleepy", "held cautious", "being carried", "picked up":
		return "held"
	case "excited", "affectionate":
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
	size, phase, phases, swing  int
}

var companionArt = struct {
	sync.Mutex
	frames map[artKey]artFrame
	order  []artKey
	bytes  int
}{frames: make(map[artKey]artFrame)}

func illustratedFrame(f familiar.Resident, activity string, phase, phases, size int) artFrame {
	return swungFrame(f, activity, phase, phases, size, 0)
}

func swungFrame(f familiar.Resident, activity string, phase, phases, size, swing int) artFrame {
	key := artKey{f.Species, f.Appearance, animalAction(activity), f.Palette, f.Collar, size, phase, phases, swing}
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
	companionArt.bytes += 4 * size * size
	for len(companionArt.order) > 0 && (len(companionArt.order) >= 360 || companionArt.bytes > 48<<20) {
		oldest := companionArt.order[0]
		delete(companionArt.frames, oldest)
		companionArt.order = companionArt.order[1:]
		companionArt.bytes -= 4 * oldest.size * oldest.size
	}
	companionArt.frames[key] = frame
	companionArt.order = append(companionArt.order, key)
	return frame
}

func illustratedAtlas(f familiar.Resident, pose string, phases, size int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size*phases, size))
	for i := 0; i < phases; i++ {
		r := illustratedFrame(f, pose, i, phases, size)
		draw.Draw(out, image.Rect(i*size, 0, (i+1)*size, size), r.image, image.Point{}, draw.Src)
	}
	return out
}
