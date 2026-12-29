//go:build linux && !android

package front

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"collar.pet/familiar/internal/familiar"
)

type overlayImage struct {
	data          []byte
	width, height int
	rects         []image.Rectangle
	captions      []image.Rectangle
	light         bool
}

func (p *overlayImage) fill(r image.Rectangle, c color.NRGBA) {
	r = r.Intersect(image.Rect(0, 0, p.width, p.height))
	if r.Empty() {
		return
	}
	x, y := r.Min.X, r.Min.Y
	k := 4 * (y*p.width + x)
	p.data[k], p.data[k+1], p.data[k+2], p.data[k+3] = c.B, c.G, c.R, c.A
	row := p.data[k : k+r.Dx()*4]
	for n := 4; n < len(row); n *= 2 {
		copy(row[n:], row[:n])
	}
	for y++; y < r.Max.Y; y++ {
		k += 4 * p.width
		copy(p.data[k:k+len(row)], row)
	}
}
func (p *overlayImage) clear(r image.Rectangle) {
	r = r.Intersect(image.Rect(0, 0, p.width, p.height))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		clear(p.data[4*(p.width*y+r.Min.X) : 4*(p.width*y+r.Max.X)])
	}
}
func (p *overlayImage) toy(box image.Rectangle, t familiar.Toy) {
	w := box.Dx()
	put := func(x, y, a, b int32, c uintptr) {
		r := image.Rect(int(x)*w/16, int(y)*w/16, int(x+a)*w/16, int(y+b)*w/16).Add(box.Min)
		p.fill(r, color.NRGBA{R: byte(c), G: byte(c >> 8), B: byte(c >> 16), A: 255})
	}
	if t.Building != nil {
		drawBuilding(t, put)
	}
	if src := fragmentImage(t); src != nil {
		area := box
		if t.Building != nil {
			area = image.Rect(w/4, w/2, w/2, w*3/4).Add(box.Min)
		} else if t.Kind != "pixel" && t.Kind != "painting" {
			area = box.Inset(w / 8)
		}
		fragmentCells(src, fitFragmentBox(src, area), p.fill)
		drawHouseWear(t, put)
		return
	}
	drawObject(t, put, func(c uintptr) {
		for y := 0; y < w; y++ {
			edge := int(math.Sqrt(max(0, float64(w*w)/4-math.Pow(float64(y)-float64(w)/2, 2))))
			p.fill(image.Rect(max(0, w/2-edge), y, min(w, w/2+edge), y+1).Add(box.Min), color.NRGBA{R: byte(c), G: byte(c >> 8), B: byte(c >> 16), A: 255})
		}
	})
}
func (p *overlayImage) sprite(box image.Rectangle, m motion, f familiar.Resident) {
	collar := makeCollar(f.Collar)
	appearance := strings.ToLower(f.Appearance)
	size := box.Dx()
	for y := 0; y < poses.Size; y++ {
		for x := 0; x < poses.Size; x++ {
			px := x
			if !m.FaceRight {
				px = poses.Size - 1 - x
			}
			v, n := m.source(px, y)
			pix := animalPixel(n*poses.Size+px, v.Row*poses.Size+y, f.Palette, appearance, f.Species)
			if pix.A == 0 {
				continue
			}
			pix = collar.apply(pix, v, n, px, y, f.Species)
			p.fill(image.Rect(x*size/32, y*size/32, (x+1)*size/32, (y+1)*size/32).Add(box.Min), pix)
		}
	}
}
func (p *overlayImage) illustrated(box image.Rectangle, frame artFrame, right bool) {
	for y := max(0, box.Min.Y); y < min(p.height, box.Max.Y); y++ {
		for x := max(0, box.Min.X); x < min(p.width, box.Max.X); x++ {
			c := frame.at(x-box.Min.X, y-box.Min.Y, box.Dx(), right)
			if c.A != 0 {
				uploadedPixel(p.data[4*(y*p.width+x):], c)
			}
		}
	}
}

func (p *overlayImage) blit(sprite *overlayImage, box image.Rectangle) []image.Rectangle {
	runs := sprite.alphaRuns(image.Rect(0, 0, sprite.width, sprite.height))
	var mask []image.Rectangle
	for _, r := range runs {
		placed := r.Add(box.Min).Intersect(image.Rect(0, 0, p.width, p.height))
		if placed.Empty() {
			continue
		}
		for y := placed.Min.Y; y < placed.Max.Y; y++ {
			src := 4 * ((y-box.Min.Y)*sprite.width + placed.Min.X - box.Min.X)
			dst := 4 * (y*p.width + placed.Min.X)
			n := placed.Dx() * 4
			copy(p.data[dst:dst+n], sprite.data[src:src+n])
		}
		mask = append(mask, placed)
	}
	p.rects = append(p.rects, box)
	return mask
}
func itemBox(at spot, n int) image.Rectangle {
	x, y := int(math.Round(at.X)), int(math.Round(at.Y))
	return image.Rect(x, y, x+n, y+n)
}

// Alpha input rectangles are emitted as vertically joined horizontal runs.
// Rectangles are also used for local hit tests, so an invisible pixel cannot
// accept a click even while another companion is overlapping it.
func (p *overlayImage) alphaRuns(box image.Rectangle) []image.Rectangle {
	box = box.Intersect(image.Rect(0, 0, p.width, p.height))
	var rects []image.Rectangle
	previous := map[[2]int]int{}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		next := map[[2]int]int{}
		for x := box.Min.X; x < box.Max.X; {
			if p.data[(y*p.width+x)*4+3] == 0 {
				x++
				continue
			}
			start := x
			for x < box.Max.X && p.data[(y*p.width+x)*4+3] != 0 {
				x++
			}
			key := [2]int{start, x}
			if i, ok := previous[key]; ok {
				rects[i].Max.Y = y + 1
				next[key] = i
			} else {
				next[key] = len(rects)
				rects = append(rects, image.Rect(start, y, x, y+1))
			}
		}
		previous = next
	}
	return rects
}
func (o *overlay) allowed(ds []familiar.DisplayInfo, id string) ([]area, []string) {
	cfg := o.summary.Desktop
	a, names := habitatScreens(ds, cfg, id)
	if i := slices.Index(names, o.prefs.Output); o.prefs.Output != "" && i >= 0 {
		a, names = []area{a[i]}, []string{names[i]}
	} else if o.prefs.Output != "" {
		return nil, nil
	}
	if cfg != nil && cfg.Mode == "pen" && len(a) > 0 {
		a, names = []area{penBounds(a[0], [4]int{})}, names[:1]
	}
	return a, names
}
func (o *overlay) stepPets(ds []familiar.DisplayInfo, t time.Time, dt float64) {
	active := map[string]bool{}
	others := map[string]spot{}
	for id, m := range o.motions {
		others[id] = m.Pos
	}
	for _, f := range o.summary.Companions() {
		a, names := o.allowed(ds, f.ID)
		if f.Scene.Inside != "" || len(a) == 0 {
			continue
		}
		active[f.ID] = true
		m := o.motions[f.ID]
		size := float64(o.spriteSize())
		if m == nil {
			m = &motion{Pos: a[0].point(125+len(o.motions)%5*150, 920, size), Display: names[0], FaceRight: true}
			o.motions[f.ID] = m
		}
		now := float64(t.UnixMilli()) / 1000
		if o.drag != nil && o.drag.ID == f.ID {
			if o.drag.gesture.dragging {
				m.setPose(heldPose(f), now)
			}
			continue
		}
		var cursor *spot
		if t.Sub(o.lastCursor) < 6*time.Second {
			cursor = &o.cursor
		}
		w := world{Screens: a, DisplayNames: names, Others: others, Cursor: cursor, Toys: o.summary.Objects, Size: size}
		if o.summary.WorldPaused {
			m.reconcile(w)
			m.useExit(f, w, now)
			m.setPose(poseOf(f.Activity, f.Emotion), now)
		} else {
			m.step(f, w, now, dt)
		}
	}
	for id := range o.motions {
		if !active[id] {
			delete(o.motions, id)
			if o.drag != nil && o.drag.ID == id {
				o.cancelDrag()
			}
		}
	}
}
// spriteSize combines this device's sprite size with the dashboard's scale.
func (o *overlay) spriteSize() int {
	if o.summary.Scale <= 0 {
		return o.prefs.Size
	}
	return max(16, o.prefs.Size*o.summary.Scale/100)
}

func (o *overlay) paint(t time.Time, dt float64) error {
	ds := o.displays()
	o.stepPets(ds, t, dt)
	for _, out := range o.outputs {
		if out.width == 0 {
			continue
		}
		if e := o.paintOutput(out, ds, t); e != nil {
			return e
		}
	}
	return nil
}
func (o *overlay) paintOutput(out *wlOutput, ds []familiar.DisplayInfo, t time.Time) error {
	tl := image.Pt(int(out.pos.X), int(out.pos.Y))
	size := o.spriteSize()
	mode := o.summary.Graphics
	illustrated := mode == "eco" || mode == "full"
	drawn := false
	for _, m := range o.motions {
		if m.Display == out.info.ID {
			drawn = true
			break
		}
	}
	a, names := o.allowed(ds, "")
	for _, v := range o.summary.Objects {
		if !v.Hidden && len(names) > 0 && names[(world{Screens: a, DisplayNames: names}).display(v.Display)] == out.info.ID {
			drawn = true
			break
		}
	}
	if !drawn && len(out.previous) == 0 && (o.menu == nil || o.menu.out != out) {
		return nil
	}
	b, e := out.buffer(o.wire, o.shm)
	if e != nil || b == nil {
		return e
	}
	p := overlayImage{data: b.data, width: out.width, height: out.height, light: o.summary.Theme == "light"}
	for _, r := range b.old {
		p.clear(r)
	}
	var inputs []image.Rectangle
	scratch := make([]byte, size*size*4)
	itemImage := func(n int) overlayImage {
		b := scratch[:n*n*4]
		clear(b)
		return overlayImage{data: b, width: n, height: n}
	}
	items := make([]hitItem, 0, 16)
	for _, v := range o.summary.Objects {
		if v.Hidden || v.State == "stored" || v.State == "buried" || v.State == "carried" {
			continue
		}
		a, names := o.allowed(ds, v.Owner)
		if len(names) == 0 {
			continue
		}
		i := (world{Screens: a, DisplayNames: names}).display(v.Display)
		if names[i] != out.info.ID {
			continue
		}
		n := max(18, size*3/8)
		if (v.Kind == "pixel" || v.Kind == "painting") && v.PixelSize > 0 {
			n = v.PixelSize * max(1, n/v.PixelSize)
		}
		if v.Structure {
			n = max(42, size*7/8)
		}
		x, y := v.X, v.Y
		if v.Flight != nil {
			x, y = v.Flight.Position(float64(t.UnixMilli()) / 1000)
		}
		box := itemBox(a[i].point(x, y, float64(n)), n).Sub(tl)
		sprite := itemImage(n)
		if illustrated && v.Kind != "pixel" && v.Pixels == "" && (v.Texture == "" || v.Building != nil) {
			sprite.illustrated(image.Rect(0, 0, n, n), objectFrame(v), true)
			if v.Texture != "" {
				if src := fragmentImage(v); src != nil {
					fragmentCells(src, image.Rect(n*5/8, n*5/8, n*7/8, n*7/8), sprite.fill)
				}
			}
		} else {
			sprite.toy(image.Rect(0, 0, n, n), v)
		}
		runs := p.blit(&sprite, box)
		for _, r := range runs {
			items = append(items, hitItem{id: v.ID, house: v.IsHouse, box: r})
		}
		inputs = append(inputs, runs...)
		if v.Building != nil && v.Progress == 100 {
			p.buildingLabel((box.Min.X+box.Max.X)/2, box.Max.Y-4, v.Building.Title)
		}
	}
	for _, f := range o.summary.Companions() {
		m := o.motions[f.ID]
		if m == nil || m.Display != out.info.ID {
			continue
		}
		box := itemBox(m.Pos, size).Sub(tl)
		sprite := itemImage(size)
		var frame artFrame
		if illustrated {
			frame = artMotion(f, *m, mode, o.summary.ReducedMotion)
			sprite.illustrated(image.Rect(0, 0, size, size), frame, m.FaceRight)
		} else {
			sprite.sprite(image.Rect(0, 0, size, size), *m, f)
		}
		runs := p.blit(&sprite, box)
		if f.Scene.Carry != nil {
			x, y := m.anchor("mouth")
			at := image.Pt(x*size/32, y*size/32)
			if illustrated {
				at = artMouth(frame, size, m.FaceRight)
			}
			r := image.Rect(0, 0, size/3, size/3).Add(box.Min.Add(at.Sub(image.Pt(size/6, 0))))
			if illustrated && f.Scene.Carry.Texture == "" {
				p.illustrated(r, objectFrame(*f.Scene.Carry), true)
			} else {
				p.toy(r, *f.Scene.Carry)
			}
			p.rects = append(p.rects, r)
		}
		for _, r := range runs {
			items = append(items, hitItem{id: f.ID, box: r})
			inputs = append(inputs, r)
		}
		if f.SpeechMode != "disabled" && f.Scene.Speech != "" && t.Unix()-f.Scene.SpokenAt < 5 {
			p.caption((box.Min.X+box.Max.X)/2, box.Min.Y-4, f.Scene.Speech, true)
		}
	}
	if o.menu != nil && o.menu.out == out {
		if t.After(o.menu.expires) {
			o.menu = nil
		} else {
			o.drawMenu(&p)
			inputs = append(inputs, o.menu.box)
		}
	}
	if t.Before(o.feedbackUntil) && len(o.feedback) > 0 && len(ds) > 0 && out.info.ID == ds[0].ID {
		p.label(3, 3, clampText(o.feedback, 60))
	}
	// A previous frame and the next frame may occupy different portions of a
	// reused buffer. Damage both on the compositor, while clearing each buffer
	// only where its own earlier drawing lived.
	w := o.wire
	w.send(out.surface, 1, words(int(b.id), 0, 0))
	damage := append(append([]image.Rectangle(nil), out.previous...), p.rects...)
	if len(damage) > 60 {
		bounds := image.Rectangle{}
		for _, r := range damage {
			bounds = bounds.Union(r)
		}
		damage = []image.Rectangle{bounds}
	}
	for _, r := range damage {
		r = r.Intersect(image.Rect(0, 0, out.width, out.height))
		if !r.Empty() {
			w.send(out.surface, 2, words(r.Min.X, r.Min.Y, r.Dx(), r.Dy()))
		}
	}
	if o.prefs.Through {
		inputs = nil
	}
	o.inputRegion(out, inputs)
	w.send(out.surface, 6, nil)
	b.busy, b.old = true, p.rects
	out.previous = p.rects
	out.items = items
	return nil
}
