package front

import (
	"image"
	"image/color"
	"math"
	"sync"

	"collar.pet/familiar/internal/familiar"
)

// dangle is a damped pendulum below the pointer. Positive angles swing the
// paws to the right.
type dangle struct {
	angle, spin   float64
	x, speed      float64
	began, at     float64
	kicked, drift float64
	from          spot
}

func newDangle(cursor, anchor spot, now float64) dangle {
	return dangle{x: cursor.X, began: now, at: now, kicked: now, from: anchor}
}

// step follows the pointer. Distances are measured in sprite sizes so a large
// familiar on a dense display swings like a small one.
func (g *dangle) step(cursor spot, size, now float64) {
	dt := min(.1, now-g.at)
	if dt < .004 || size <= 0 {
		return
	}
	g.at = now
	speed := (cursor.X - g.x) / size / dt
	g.x = cursor.X
	pull := max(-90, min(90, (speed-g.speed)/dt))
	g.speed += (speed - g.speed) * min(1, dt*18)
	// A held familiar puts up with it briefly, then wriggles now and again.
	if now-g.began > 1.4 && now-g.kicked > 1.7 {
		g.kicked = now
		g.drift++
		g.spin += 4.2 * (1 - 2*math.Mod(g.drift, 2))
	}
	for left := dt; left > 0; left -= .008 {
		h := min(left, .008)
		g.spin += h * (-62*math.Sin(g.angle) - 4.6*g.spin - pull*1.5*math.Cos(g.angle))
		g.angle = max(-.55, min(.55, g.angle+h*g.spin))
	}
	if math.Abs(g.angle) >= .55 && g.angle*g.spin > 0 {
		g.spin = 0
	}
}

func (g dangle) swing(right bool) int {
	if right {
		return swingStep(g.angle)
	}
	return swingStep(-g.angle)
}

// topLeft slides the grip from where the familiar was clicked to its scruff.
func (g dangle) topLeft(cursor spot, size float64, right bool, now float64) spot {
	t := max(0, min(1, (now-g.began)/.18))
	t = t * t * (3 - 2*t)
	to := scruffPoint(size, right)
	return spot{cursor.X - (g.from.X*size*(1-t) + to.X*t), cursor.Y - (g.from.Y*size*(1-t) + to.Y*t)}
}

// fondness turns a pointer resting on or moving over the fur into contentment.
type fondness struct {
	level, still, told float64
	last, dropped      spot
	active, wary       bool
}

func (s *fondness) feel(over bool, cursor spot, size, now, dt float64) (tell bool) {
	dt = max(0, min(.15, dt))
	moved := distance(cursor, s.last)
	s.last = cursor
	if s.wary {
		// The hand that just let go is not a caress until it moves.
		if over && distance(cursor, s.dropped) < size*.2 {
			return false
		}
		s.wary = false
	}
	if moved > 1 {
		s.still = 0
	} else {
		s.still += dt
	}
	if over && s.still < 7 {
		s.level = min(1.8, s.level+dt*.6+min(moved/max(1, size), .5)*1.2)
	} else {
		s.level = max(0, s.level-dt*.8)
	}
	if s.level >= 1 {
		s.active = true
	} else if s.level < .35 {
		s.active = false
	}
	if s.active && over && now-s.told > 8 {
		s.told = now
		return true
	}
	return false
}

func (s *fondness) stop() { s.level, s.active = 0, false }

// release is called when a carried familiar is set down under the pointer.
func (s *fondness) release(cursor spot) {
	s.stop()
	s.wary, s.dropped = true, cursor
}

// artBlend is the picture on screen, including a short dissolve between poses.
type artBlend struct {
	now, before artFrame
	mix         float64
}

func blendMotion(f familiar.Resident, m motion, mode string, reduced bool, native, swing int) artBlend {
	b := artBlend{now: artMotionAt(f, m, mode, reduced, native, swing), mix: 1}
	if mode != "full" || reduced || m.ArtBefore == "" {
		return b
	}
	b.mix = max(0, (m.ArtTime-m.ArtSince)/.16)
	if b.mix < 1 {
		old := m
		old.Pose, old.ArtSince, old.WasMoving = m.ArtBefore, m.ArtBeforeSince, false
		b.before = artMotionAt(f, old, mode, reduced, native, 0)
	}
	return b
}

func (b artBlend) at(x, y, size int, right bool) color.NRGBA {
	c := b.now.at(x, y, size, right)
	if b.mix >= 1 || b.before.image == nil {
		return c
	}
	o := b.before.at(x, y, size, right)
	if o == c {
		return c
	}
	w, v := float64(c.A)*b.mix, float64(o.A)*(1-b.mix)
	if w+v < 1 {
		return color.NRGBA{}
	}
	mix := func(a, b uint8) uint8 { return uint8((float64(a)*w + float64(b)*v) / (w + v)) }
	return color.NRGBA{mix(c.R, o.R), mix(c.G, o.G), mix(c.B, o.B), uint8(w + v)}
}

// A pixel counts as fur for the pointer only when it is more than soft shadow.
func (b artBlend) touchable(x, y, size int, right bool) bool { return b.at(x, y, size, right).A > 96 }

const heartPhases = 24

var heartArt sync.Map // [2]int{size, phase} to *image.NRGBA

// hearts drift up beside a contented familiar's head.
func hearts(size, phase int) *image.NRGBA {
	key := [2]int{size, phase}
	if v, ok := heartArt.Load(key); ok {
		return v.(*image.NRGBA)
	}
	d := illustration(size)
	for i, start := range [...]artPoint{pt(106, 40), pt(78, 34), pt(118, 52)} {
		t := math.Mod(float64(phase)/heartPhases+float64(i)*.37, 1)
		fade := uint8(255 * math.Sin(math.Pi*t))
		x := start.x + float32(math.Sin(t*7+float64(i)))*3
		y := start.y - float32(t)*26
		s := [...]float32{5.4, 4.2, 3.6}[i] * float32(.6+.4*math.Min(1, t*3))
		for _, layer := range [...]struct {
			grow float32
			c    color.NRGBA
		}{{1.32, color.NRGBA{122, 38, 66, fade}}, {1, color.NRGBA{244, 112, 140, fade}}} {
			r := s * layer.grow
			d.path(pt(x, y+r), layer.c,
				pt(x-r*1.6, y), pt(x-r*1.1, y-r*1.15), pt(x, y-r*.35),
				pt(x+r*1.1, y-r*1.15), pt(x+r*1.6, y), pt(x, y+r))
		}
	}
	img := d.finish()
	heartArt.Store(key, img)
	return img
}
