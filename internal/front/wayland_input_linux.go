//go:build linux && !android

package front

import (
	"image"
	"image/color"
	"strings"
	"time"

	"collar.pet/familiar/internal/familiar"
)

type overlayMenu struct {
	out     *wlOutput
	id      string
	here    spot
	box     image.Rectangle
	expires time.Time
}

var menuActions = []string{"Pet", "Call here", "Offer cookie", "Offer toy", "Fetch", "Activity", "Rest", "Visit friend", "Help project", "Open details"}

const menuRow = 18

func (o *overlay) resident(id string) (familiar.Resident, bool) {
	for _, f := range o.summary.Residents {
		if f.ID == id {
			return f, true
		}
	}
	return familiar.Resident{}, false
}
func (o *overlay) pointerEvent(event wlEvent) {
	a := event.args
	switch event.op {
	case 0: // enter
		for _, out := range o.outputs {
			if out.surface == a.u(4) {
				o.current = out
				o.setCursor(a.integer(8), a.integer(12))
				break
			}
		}
	case 1: // leave
		if o.drag == nil {
			o.current = nil
		}
	case 2: // motion
		o.setCursor(a.integer(4), a.integer(8))
		o.dragMotion()
	case 3: // button
		if o.prefs.Through {
			o.cancelDrag()
			return
		}
		button, down := a.u(8), a.u(12) == 1
		switch button {
		case 272:
			if down {
				o.press()
			} else {
				o.release()
			}
		case 273:
			if down {
				o.contextMenu()
			}
		}
	}
}
func (o *overlay) setCursor(x, y int) {
	if o.current != nil {
		o.cursor = o.current.pos
		o.cursor.X += float64(x) / 256
		o.cursor.Y += float64(y) / 256
		o.lastCursor = time.Now()
	}
}
func (o *overlay) localCursor() image.Point {
	if o.current == nil {
		return image.Pt(-1, -1)
	}
	return image.Pt(int(o.cursor.X-o.current.pos.X), int(o.cursor.Y-o.current.pos.Y))
}
func (o *overlay) pick() hitItem {
	if o.current != nil {
		p := o.localCursor()
		for i := len(o.current.items) - 1; i >= 0; i-- {
			x := o.current.items[i]
			if p.In(x.box) {
				return x
			}
		}
	}
	return hitItem{}
}
func (o *overlay) contextMenu() {
	h := o.pick()
	if h.house {
		o.detail("", h.id)
		return
	}
	if _, ok := o.resident(h.id); !ok {
		return
	}
	p := o.localCursor()
	w, height := 114, menuRow*len(menuActions)
	x, y := max(0, min(o.current.width-w, p.X)), max(0, min(o.current.height-height, p.Y))
	o.menu = &overlayMenu{out: o.current, id: h.id, here: o.cursor, box: image.Rect(x, y, x+w, y+height), expires: time.Now().Add(12 * time.Second)}
}
func (o *overlay) press() {
	if o.menu != nil {
		m := o.menu
		o.menu = nil
		if o.current == m.out && o.localCursor().In(m.box) {
			o.menuAction(m, (o.localCursor().Y-m.box.Min.Y)/menuRow)
			return
		}
	}
	h := o.pick()
	if h.house {
		o.detail("", h.id)
		return
	}
	m := o.motions[h.id]
	if m == nil {
		return
	}
	o.drag = &wlDrag{ID: h.id, out: o.current, start: *m, gesture: newPointer(o.cursor, m.Pos, float64(o.prefs.Size), 5)}
}
func (o *overlay) dragMotion() {
	d := o.drag
	if d == nil {
		return
	}
	was := d.gesture.dragging
	if !d.gesture.move(o.cursor) {
		return
	}
	if !was {
		o.queue(familiar.Command{Action: "world", Value: "desktop-hold", ID: d.ID})
		d.renew = time.Now()
	}
	if time.Since(d.renew) > 3*time.Second {
		o.queue(familiar.Command{Action: "world", Value: "desktop-hold", ID: d.ID})
		d.renew = time.Now()
	}
	m := o.motions[d.ID]
	if m == nil {
		return
	}
	a, names := o.allowed(o.displays(), d.ID)
	if len(a) == 0 {
		o.cancelDrag()
		return
	}
	i := viewportFor(a, o.cursor)
	m.Display = names[i]
	m.Pos = a[i].clamp(d.gesture.topLeft(o.cursor, float64(o.prefs.Size)), float64(o.prefs.Size))
}
func (o *overlay) cancelDrag() {
	if d := o.drag; d != nil {
		if m := o.motions[d.ID]; m != nil {
			*m = d.start
		}
		if d.gesture.dragging {
			o.queue(familiar.Command{Action: "world", Value: "desktop-cancel", ID: d.ID})
		}
		o.drag = nil
	}
}
func (o *overlay) release() {
	d := o.drag
	if d == nil {
		return
	}
	o.drag = nil
	if !d.gesture.dragging {
		o.queue(familiar.Command{Action: "engage", Value: "pet", ID: d.ID})
		return
	}
	m := o.motions[d.ID]
	f, _ := o.resident(d.ID)
	a, names := o.allowed(o.displays(), d.ID)
	if m == nil || len(a) == 0 {
		o.queue(familiar.Command{Action: "world", Value: "desktop-cancel", ID: d.ID})
		return
	}
	i := (world{Screens: a, DisplayNames: names}).display(m.Display)
	x, y := a[i].normalized(m.Pos, float64(o.prefs.Size))
	m.putDown(m.Pos, f, float64(time.Now().UnixMilli())/1000)
	o.queue(familiar.Command{Action: "world", Value: "desktop-place", ID: d.ID, Name: names[i], X: x, Y: y})
}
func (o *overlay) menuAction(m *overlayMenu, slot int) {
	f, ok := o.resident(m.id)
	if !ok {
		return
	}
	id := f.ID
	engage := familiar.Command{Action: "engage", ID: id}
	worldCmd := familiar.Command{Action: "world", ID: id}
	var ball, house, project familiar.Toy
	score := -1
	var friend string
	for _, v := range o.summary.Residents {
		if v.ID != id && (friend == "" || v.Scene.Inside != "" && house.ID == "") {
			friend = v.ID
		}
	}
	for _, t := range o.summary.Objects {
		if t.Hidden || t.Locked {
			continue
		}
		if t.Kind == "ball" && t.Actor == "" && t.State == "available" && (t.Owner == "" || t.Owner == id || t.Shared) {
			ball = t
		}
		if t.IsHouse && t.Owner != id {
			n := 0
			for _, r := range o.summary.Residents {
				if r.Scene.Inside == t.ID && r.ID != id {
					n = 2
					break
				}
			}
			if t.Owner == friend {
				n++
			}
			if n > score {
				house, score = t, n
			}
		}
		if t.Structure && t.Progress < 100 && t.Owner == id {
			project = t
		}
	}
	switch slot {
	case 0:
		engage.Value = "pet"
	case 1:
		a, names := o.allowed(o.displays(), id)
		if len(a) == 0 {
			return
		}
		i := viewportFor(a, m.here)
		engage.X, engage.Y = a[i].normalized(m.here, float64(o.prefs.Size))
		engage.Value, engage.Name = "call", names[i]
	case 2:
		worldCmd.Value, worldCmd.Name = "feed", "cookie"
		o.queue(worldCmd)
		return
	case 3:
		if ball.ID != "" {
			engage.Value, engage.Other = "toy", ball.ID
		} else {
			worldCmd.Value = "offer-toy"
			o.queue(worldCmd)
			return
		}
	case 4:
		if ball.ID == "" || friend == "" {
			o.announce("Fetch needs a ball and friend")
			return
		}
		worldCmd.Value, worldCmd.Other, worldCmd.Hosts = "fetch", ball.ID, []string{friend}
		o.queue(worldCmd)
		return
	case 5:
		engage.Value = "activity"
	case 6:
		engage.Value = "rest"
	case 7:
		if house.ID == "" {
			o.announce("No nearby home to visit")
			return
		}
		worldCmd.Value, worldCmd.Other = "visit-neighbour", house.ID
		o.queue(worldCmd)
		return
	case 8:
		if friend == "" {
			o.announce("No local helper")
			return
		}
		if project.ID != "" {
			worldCmd.Value, worldCmd.Other = "invite", project.ID
		} else {
			for _, t := range o.summary.Objects {
				if t.IsHouse && t.Owner == id && t.HomeProject {
					worldCmd.Value, worldCmd.Other = "house-help", t.ID
					break
				}
			}
		}
		if worldCmd.Other == "" {
			o.announce("No active project")
			return
		}
		worldCmd.Target = friend
		o.queue(worldCmd)
		return
	case 9:
		o.detail(id, "")
		return
	default:
		return
	}
	o.queue(engage)
}

var inkText = color.NRGBA{R: 228, G: 240, B: 230, A: 255}
var inkBack = color.NRGBA{R: 25, G: 42, B: 35, A: 255}
var inkHover = color.NRGBA{R: 53, G: 84, B: 68, A: 255}

// Original 4 × 6 bitmap lettering keeps the overlay independent of fonts.
var menuGlyphs = map[rune]string{
	'A': "699F99", 'B': "E99E9E", 'C': "788887", 'D': "E9999E", 'E': "F8E88F", 'F': "F8E888",
	'G': "788B97", 'H': "99F999", 'I': "F6666F", 'J': "311197", 'K': "9ACCA9", 'L': "88888F",
	'M': "9FF999", 'N': "9DDBB9", 'O': "699996", 'P': "E99E88", 'Q': "6999B7", 'R': "E99EA9",
	'S': "78E11E", 'T': "F66666", 'U': "999996", 'V': "999966", 'W': "999FF9", 'X': "996699",
	'Y': "996666", 'Z': "F1248F", '0': "69BD96", '1': "262227", '2': "69124F", '3': "691196",
	'4': "26AF22", '5': "F8E11E", '6': "688E96", '7': "F11244", '8': "696996", '9': "697116",
	'-': "00F000", '.': "000006", '!': "666606", '?': "691406", ':': "066066", '/': "112488",
}

func (p *overlayImage) text(x, y int, s string) {
	for _, ch := range strings.ToUpper(s) {
		switch ch {
		case 'Ä':
			ch = 'A'
		case 'Ö':
			ch = 'O'
		case 'Ü':
			ch = 'U'
		case 'ẞ', 'ß':
			ch = 'S'
		}
		rows := menuGlyphs[ch]
		for j, v := range rows {
			n := int(v - '0')
			if v >= 'A' {
				n = int(v-'A') + 10
			}
			for i := 0; i < 4; i++ {
				if n&(8>>i) != 0 {
					p.fill(image.Rect(x+i, y+j, x+i+1, y+j+1), inkText)
				}
			}
		}
		x += 5
	}
}
func (p *overlayImage) label(x, y int, text string) {
	w := min(p.width, 8+5*len([]rune(text)))
	x, y = max(0, min(p.width-w, x)), max(0, min(p.height-15, y))
	b := image.Rect(x, y, x+w, y+15)
	p.fill(b, inkBack)
	p.text(x+4, y+5, text)
	p.rects = append(p.rects, b)
}
func (o *overlay) drawMenu(p *overlayImage) {
	m := o.menu
	p.fill(m.box, inkBack)
	for i, label := range menuActions {
		y := m.box.Min.Y + i*menuRow
		r := image.Rect(m.box.Min.X+1, y+1, m.box.Max.X-1, y+menuRow-1)
		if o.current == m.out && o.localCursor().In(r) {
			p.fill(r, inkHover)
		}
		p.text(r.Min.X+6, y+6, label)
	}
	p.rects = append(p.rects, m.box)
}
