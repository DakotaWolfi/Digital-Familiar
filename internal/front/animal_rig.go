package front

import (
	"image"
	"image/color"
	"math"
)

// The illustrated animals are built from tapered capsules along a posed
// skeleton. Every part is first united into one silhouette, which gives a
// single clean outline, and is then painted from back to front.
type blob struct {
	a, b artPoint
	r, s float32
}

func ball(p artPoint, r float32) blob { return blob{p, p, r, r} }

type marking struct {
	blobs []blob
	fill  color.NRGBA
	alpha float32
}

type bodyPart struct {
	blobs    []blob
	sheets   [][]artPoint
	fill     color.NRGBA
	markings []marking
	flat     bool
}

type animalRig struct {
	d       *drawing
	w       int
	painted []float32
	ink     color.NRGBA
	light   color.NRGBA
}

func (a artPoint) to(b artPoint, t float32) artPoint {
	return pt(a.x+(b.x-a.x)*t, a.y+(b.y-a.y)*t)
}

// turned rotates an offset; positive angles lift something pointing right.
func (a artPoint) turned(angle float64) artPoint {
	s, c := float32(math.Sin(angle)), float32(math.Cos(angle))
	return pt(a.x*c+a.y*s, -a.x*s+a.y*c)
}

// tube threads a smooth, tapering shape through its joints.
func tube(joints []artPoint, radii []float32) []blob {
	const steps = 6
	at := func(i int) artPoint { return joints[max(0, min(len(joints)-1, i))] }
	var out []blob
	last, lastR := joints[0], radii[0]
	for i := range len(joints) - 1 {
		a, b, c, e := at(i-1), at(i), at(i+1), at(i+2)
		for n := 1; n <= steps; n++ {
			t := float32(n) / steps
			curve := func(a, b, c, e float32) float32 {
				return .5 * (2*b + (c-a)*t + (2*a-5*b+4*c-e)*t*t + (3*b-a-3*c+e)*t*t*t)
			}
			p := pt(curve(a.x, b.x, c.x, e.x), curve(a.y, b.y, c.y, e.y))
			ease := t * t * (3 - 2*t)
			r := radii[i] + (radii[i+1]-radii[i])*ease
			out = append(out, blob{last, p, lastR, r})
			last, lastR = p, r
		}
	}
	return out
}

// coverage unites all shapes in one pass, so overlaps leave no seams.
func (g *animalRig) coverage(blobs []blob, sheets [][]artPoint, grow float32) []float32 {
	r, s := g.d.raster, g.d.scale
	r.Reset(g.w, g.w)
	arc := func(p artPoint, radius float32, from, to float64, first bool) {
		n := max(4, int(math.Ceil((to-from)/.3)))
		for i := range n + 1 {
			a := from + (to-from)*float64(i)/float64(n)
			x, y := (p.x+radius*float32(math.Cos(a)))*s, (p.y+radius*float32(math.Sin(a)))*s
			if first && i == 0 {
				r.MoveTo(x, y)
			} else {
				r.LineTo(x, y)
			}
		}
	}
	add := func(b blob) {
		b.r, b.s = b.r+grow, b.s+grow
		dx, dy := float64(b.b.x-b.a.x), float64(b.b.y-b.a.y)
		length := math.Hypot(dx, dy)
		if length <= math.Abs(float64(b.r-b.s))+1e-4 {
			if b.s > b.r {
				b.a, b.r = b.b, b.s
			}
			arc(b.a, b.r, 0, 2*math.Pi, true)
		} else {
			heading, open := math.Atan2(dy, dx), math.Acos(float64(b.r-b.s)/length)
			arc(b.a, b.r, heading+open, heading+2*math.Pi-open, true)
			arc(b.b, b.s, heading-open, heading+open, false)
		}
		r.ClosePath()
	}
	for _, b := range blobs {
		add(b)
	}
	for _, sheet := range sheets {
		area := float32(0)
		for i, p := range sheet {
			q := sheet[(i+1)%len(sheet)]
			area += p.x*q.y - q.x*p.y
		}
		for i := range sheet {
			p := sheet[i]
			if area < 0 {
				p = sheet[len(sheet)-1-i]
			}
			if i == 0 {
				r.MoveTo(p.x*s, p.y*s)
			} else {
				r.LineTo(p.x*s, p.y*s)
			}
		}
		r.ClosePath()
		if grow > 0 {
			for i, p := range sheet {
				add(blob{p, sheet[(i+1)%len(sheet)], 0, 0})
			}
		}
	}
	mask := image.NewAlpha(image.Rect(0, 0, g.w, g.w))
	r.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	out := make([]float32, len(mask.Pix))
	for i, v := range mask.Pix {
		out[i] = float32(v) / 255
	}
	return out
}

// dab blends onto the premultiplied canvas.
func (g *animalRig) dab(i int, c color.NRGBA, amount float32) {
	amount *= float32(c.A) / 255
	if amount <= 0 {
		return
	}
	p := g.d.image.Pix[i*4 : i*4+4]
	for n, v := range [...]uint8{c.R, c.G, c.B, 255} {
		p[n] = uint8(float32(v)*amount + float32(p[n])*(1-amount) + .5)
	}
}

func (g *animalRig) outline(parts ...bodyPart) {
	var blobs []blob
	var sheets [][]artPoint
	for _, p := range parts {
		blobs, sheets = append(blobs, p.blobs...), append(sheets, p.sheets...)
	}
	for i, v := range g.coverage(blobs, sheets, 1.55) {
		g.dab(i, g.ink, v)
	}
}

func (g *animalRig) paint(p bodyPart) {
	shape := g.coverage(p.blobs, p.sheets, 0)
	// Overlapping parts are parted by a soft line instead of a hard outline.
	edge := tone(p.fill, g.ink, 52)
	for i, v := range g.coverage(p.blobs, p.sheets, 1) {
		g.dab(i, edge, v*g.painted[i])
	}
	for i, v := range shape {
		g.dab(i, p.fill, v)
	}
	for _, m := range p.markings {
		for i, v := range g.coverage(m.blobs, nil, 0) {
			g.dab(i, m.fill, v*shape[i]*m.alpha)
		}
	}
	if !p.flat && g.w >= 48 {
		g.shade(shape)
	}
	for i, v := range shape {
		g.painted[i] = max(g.painted[i], v)
	}
}

// shade rounds a part with light from above and a cool shadow underneath.
func (g *animalRig) shade(shape []float32) {
	at := func(x, y int) float32 {
		if x < 0 || y < 0 || x >= g.w || y >= g.w {
			return 0
		}
		return shape[y*g.w+x]
	}
	unit := g.d.scale
	for y := range g.w {
		for x := range g.w {
			i := y*g.w + x
			v := shape[i]
			if v == 0 {
				continue
			}
			var below, above float32
			for _, n := range [...]float32{1.5, 3, 4.5, 6} {
				below += 1 - at(x-int(n*.35*unit+.5), y+int(n*unit+.5))
			}
			for _, n := range [...]float32{1.2, 2.4, 3.6} {
				above += 1 - at(x+int(n*.35*unit+.5), y-int(n*unit+.5))
			}
			g.dab(i, color.NRGBA{34, 34, 74, 255}, v*below/4*.27)
			g.dab(i, g.light, v*above/3*.24)
		}
	}
}

// stroke adds line work above the painted parts.
func (g *animalRig) stroke(c color.NRGBA, width float32, points ...artPoint) {
	radii := make([]float32, len(points))
	for i := range radii {
		radii[i] = width / 2
	}
	for i, v := range g.coverage(tube(points, radii), nil, 0) {
		g.dab(i, c, v)
	}
}

func (g *animalRig) spot(c color.NRGBA, blobs ...blob) {
	for i, v := range g.coverage(blobs, nil, 0) {
		g.dab(i, c, v)
	}
}
