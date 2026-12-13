//go:build windows && (amd64 || arm64)

package front

import (
	"collar.pet/familiar/internal/familiar"
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"time"
	"unicode/utf8"
)

func (d *desk) penOwner() uintptr {
	if d.mode() == "pen" {
		return d.pen
	}
	return 0
}
func (d *desk) toySize(win uintptr, t familiar.Toy) int {
	n := max(18, scalePet(win)*3/10)
	if (t.Kind == "pixel" || t.Kind == "painting") && t.PixelSize > 0 && t.PixelSize <= 64 {
		n = t.PixelSize * max(1, n/t.PixelSize)
	}
	if t.Structure {
		n *= 3
	}
	return n
}
func (d *desk) syncToys() {
	active := map[string]familiar.Toy{}
	if d.mode() == "free" || d.mode() == "pen" {
		for _, t := range d.local.Objects {
			if !t.Hidden && t.State != "stored" && t.State != "carried" && t.State != "buried" {
				active[t.ID] = t
			}
		}
	}
	for win, old := range d.toys {
		t, ok := active[old.ID]
		if !ok {
			captureChanged(d, win)
			delete(d.toys, win)
			api(user, "DestroyWindow", win)
			continue
		}
		if next, waiting := d.pendingToys[t.ID]; waiting {
			t.X, t.Y, t.Display = next.X, next.Y, next.Display
		}
		d.placeToy(win, t)
		delete(active, t.ID)
	}
	for _, t := range active {
		win := api(user, "CreateWindowExW", 0x08080080, ptr(u("Familiar.Object")), ptr(u(t.Name)), 0x80000000, 0, 0, 24, 24, d.penOwner(), 0, d.instance, 0)
		if win == 0 {
			continue
		}
		d.toys[win] = t
		d.layer = desktopLayer{}
		if (t.Kind == "pixel" || t.Kind == "painting") && fragmentImage(t) != nil {
			api(user, "SetLayeredWindowAttributes", win, 0, 255, 2)
		} else {
			api(user, "SetLayeredWindowAttributes", win, 0xff00ff, 255, 1)
		}
		d.placeToy(win, t)
	}
}
func (d *desk) placeToy(win uintptr, t familiar.Toy) {
	areas, _ := d.habitat(t.Owner)
	if len(areas) == 0 {
		return
	}
	index := d.displayIndex(t.Display, t.Owner)
	if d.drag.win == win && d.drag.gesture.dragging {
		index = d.drag.screen
	}
	a := areas[min(index, len(areas)-1)]
	size := fitSprite(a, d.toySize(win, t))
	if size < 1 {
		return
	}
	x, y := t.X, t.Y
	if t.Flight != nil {
		x, y = t.Flight.Position(float64(time.Now().UnixMilli()) / 1000)
	}
	p := a.point(x, y, float64(size))
	if d.drag.win == win && d.drag.gesture.dragging {
		p = a.clamp(d.drag.pos, float64(size))
	}
	previous := api(user, "GetWindowLongPtrW", win, ^uintptr(19))
	flags := uintptr(0x08080080) | previous&exTopmost
	if d.settings.ClickThrough {
		flags |= 0x20
	}
	if previous != flags {
		api(user, "SetWindowLongPtrW", win, ^uintptr(19), flags)
	}
	if api(user, "GetWindowLongPtrW", win, ^uintptr(7)) != d.penOwner() {
		api(user, "SetWindowLongPtrW", win, ^uintptr(7), d.penOwner())
	}
	extra := 0
	if t.Building != nil && t.Progress == 100 {
		wanted := min(3*size, utf8.RuneCountInString(d.toyDisplayName(t))*max(6, size/11)+12)
		extra = max(0, min((wanted-size)/2, int(p.X-a.Left), int(a.Right-p.X)-size))
	}
	api(user, "SetWindowPos", win, 0, uintptr(int(p.X)-extra), uintptr(int(p.Y)), uintptr(size+2*extra), uintptr(size), 0x54)
	if old := d.toys[win]; !reflect.DeepEqual(old, t) {
		setText(win, t.Name)
		api(user, "InvalidateRect", win, 0, 0)
	}
	d.toys[win] = t
}

func (d *desk) toyMessage(win, m, l uintptr, t familiar.Toy) (uintptr, bool) {
	switch m {
	case 0xf:
		var ps paint
		dc := api(user, "BeginPaint", win, ptr(&ps))
		var box rect
		api(user, "GetClientRect", win, ptr(&box))
		fill(dc, box, 0xff00ff)
		sprite := buildingSpriteBox(box, t, d.raiseNameplate(t))
		switch {
		case (t.Kind == "pixel" || t.Kind == "painting") && paintPixels(dc, sprite, t, false):
		case d.illustratesToy(t):
			paintWorldArt(dc, sprite, t)
		default:
			paintObject(dc, sprite, t)
		}
		if t.Building != nil && t.Progress == 100 && box.R-box.L >= 28 {
			height := nameplateHeight(box.B - box.T)
			bar := rect{box.L, box.B - height, box.R, box.B}
			if d.raiseNameplate(t) {
				bar.T, bar.B = box.T, box.T+height
			}
			fill(dc, bar, 0x346151)
			api(gdi, "SetBkMode", dc, 1)
			api(gdi, "SetTextColor", dc, 0xeff8ed)
			api(user, "DrawTextW", dc, ptr(u(d.toyDisplayName(t))), ^uintptr(0), ptr(&bar), 0x8000|0x20|0x4|1)
		}
		api(user, "EndPaint", win, ptr(&ps))
		return 0, true
	case 0x84:
		if d.settings.ClickThrough {
			return ^uintptr(0), true
		}
		var rc rect
		api(user, "GetClientRect", win, ptr(&rc))
		p := clientPoint(win, l)
		box := buildingSpriteBox(rc, t, d.raiseNameplate(t))
		size, x, y := int(box.R-box.L), int(p.X)-int(box.L), int(p.Y)-int(box.T)
		solid := false
		if d.illustratesToy(t) {
			solid = objectFrame(t).at(x, y, size, true).A >= 128
		} else {
			solid = objectOpaque(t, size, x, y)
		}
		if !solid {
			return ^uintptr(0), true
		}
		return 1, true
	case 0x21:
		return 3, true
	case 0x201, 0x203:
		if !d.settings.ClickThrough {
			setText(d.status, d.toyDisplayName(t)+" · "+d.tr("Selected"))
			if t.IsHouse && t.Locked && m == 0x203 {
				d.openHouse(t.ID)
				return 0, true
			}
			if t.DesktopMovable() && d.pendingToys[t.ID].ID == "" {
				d.startPointer(win, m == 0x203 && t.IsHouse)
			}
		}
		return 0, true
	case 0x200:
		if d.drag.win == win {
			d.movePointer(mouseAt())
		}
		return 0, true
	case 0x202:
		if d.drag.win == win {
			d.movePointer(mouseAt())
			d.endPointer(true)
		}
		return 0, true
	case 0x1f, 0x215:
		captureChanged(d, win)
		return 0, true
	case 0x205:
		if !d.settings.ClickThrough {
			d.toyMenu(t)
		}
		return 0, true
	}
	return 0, false
}
func (d *desk) inspectToy(t familiar.Toy) {
	text := fmt.Sprintf("%s\n%s. %d × %d.\n", d.toyDisplayName(t), d.tr(t.State), t.X, t.Y)
	if t.OwnerLabel != "" {
		text += d.tr("Owner labels") + ": " + t.OwnerLabel + "\n"
	}
	if t.Structure {
		text += fmt.Sprintf("Construction progress %d%%.", t.Progress)
	} else if t.Material != "" {
		text += "Material: " + t.Material + "."
	}
	if t.Locked {
		text += "\nLocked in place."
	}
	api(user, "MessageBoxW", d.main, ptr(u(text)), ptr(u("Inspect virtual object")), 0x40)
}
func (d *desk) toyMenu(t familiar.Toy) {
	m := api(user, "CreatePopupMenu")
	defer api(user, "DestroyMenu", m)
	lock := "Lock in place"
	action := "lock"
	if t.Locked {
		lock = "Unlock"
		action = "unlock"
	}
	entries := []string{"Inspect", lock, "Hide from view", "Store object", "Remove virtual object…", "Move", "Give to familiar", "Recycle"}
	if t.IsHouse {
		entries = append(entries, "Look inside", "Inspect inventory", "Inspect occupants", "Manage house", "Activity history")
	}
	for i, s := range entries {
		api(user, "AppendMenuW", m, 0, uintptr(i+1), ptr(u(d.tr(s))))
	}
	p := mouseAt()
	switch api(user, "TrackPopupMenu", m, 0x102, uintptr(int(p.X)), uintptr(int(p.Y)), 0, d.main, 0) {
	case 1:
		d.inspectToy(t)
	case 2:
		d.worldCommand(familiar.Command{Value: action, Other: t.ID})
	case 3:
		d.worldCommand(familiar.Command{Value: "hide", Other: t.ID})
	case 4:
		d.worldCommand(familiar.Command{Value: "store", Other: t.ID})
	case 5:
		if t.IsHouse {
			d.openHouse(t.ID)
			return
		}
		if api(user, "MessageBoxW", d.main, ptr(u(d.tr("Permanently remove the selected virtual object?"))), ptr(u(t.Name)), 0x124) == 6 {
			d.worldCommand(familiar.Command{Value: "remove", Other: t.ID, Reserve: true, Text: "remove virtual object"})
		}
	case 6:
		d.webPage("", "world=1&object="+t.ID)
	case 7:
		if selected := d.selected(); selected != nil && selected.host.ID == d.local.Host.ID {
			d.worldCommand(familiar.Command{Value: "give", ID: selected.f.ID, Other: t.ID})
		} else {
			d.webPage("", "world=1&object="+t.ID)
		}
	case 8:
		if api(user, "MessageBoxW", d.main, ptr(u(d.tr("Recycle this virtual object?"))), ptr(u(t.Name)), 0x124) == 6 {
			d.worldCommand(familiar.Command{Value: "recycle", Other: t.ID, Text: "recycle virtual object"})
		}
	case 9, 10, 11, 12, 13:
		d.openHouse(t.ID)
	}

}

func (d *desk) openHouse(id string) { d.webPage("", "house="+id) }

func (d *desk) toyDisplayName(t familiar.Toy) string {
	b := t.Building
	if b == nil {
		return d.tr(t.Name)
	}
	kind := d.tr(b.Type)
	switch {
	case b.CustomName != "":
		return b.CustomName + " · " + kind
	case b.OwnerName != "" && d.local.Language == "de":
		return kind + " von " + b.OwnerName
	case b.OwnerName != "":
		return b.OwnerName + "’s " + kind
	}
	return kind
}

func nameplateHeight(size int32) int32 { return max(15, size/5) }

func centeredToyBox(box rect) rect {
	extra := max(0, (box.R-box.L-(box.B-box.T))/2)
	box.L += extra
	box.R -= extra
	return box
}

func (d *desk) raiseNameplate(t familiar.Toy) bool {
	if t.Building == nil || t.Progress != 100 {
		return false
	}
	for _, other := range d.local.Objects {
		if other.Building != nil && other.Progress == 100 && !other.Hidden && other.ID < t.ID && other.Display == t.Display &&
			math.Abs(float64(other.X-t.X)) <= 125 && math.Abs(float64(other.Y-t.Y)) <= 45 {
			return true
		}
	}
	return false
}

func buildingSpriteBox(box rect, t familiar.Toy, raised bool) rect {
	box = centeredToyBox(box)
	if t.Building == nil || t.Progress < 100 || box.R-box.L < 28 {
		return box
	}
	height := nameplateHeight(box.B - box.T)
	box.L += height / 2
	box.R -= height - height/2
	if raised {
		box.T += height
	} else {
		box.B -= height
	}
	return box
}

func (d *desk) illustratesToy(t familiar.Toy) bool {
	return d.local.Graphics != "" && d.local.Graphics != "classic" && t.Kind != "pixel" && t.Pixels == "" && len(t.PaintPNG) == 0 && (t.Texture == "" || t.Building != nil)
}

func paintObject(dc uintptr, box rect, t familiar.Toy) {
	hasTexture := t.Building == nil && paintPixels(dc, box, t, true)
	if hasTexture && !t.IsHouse {
		return
	}
	s := box.R - box.L
	block := func(x, y, w, h int32, c uintptr) {
		fill(dc, rect{box.L + x*s/16, box.T + y*s/16, box.L + (x+w)*s/16, box.T + (y+h)*s/16}, c)
	}
	if hasTexture {
		drawHouseWear(t, block)
		return
	}
	drawObject(t, block, func(color uintptr) {
		br := api(gdi, "CreateSolidBrush", color)
		old := api(gdi, "SelectObject", dc, br)
		api(gdi, "Ellipse", dc, uintptr(box.L+2), uintptr(box.T+2), uintptr(box.R-2), uintptr(box.B-2))
		api(gdi, "SelectObject", dc, old)
		api(gdi, "DeleteObject", br)
	})
	if t.Building != nil && t.Texture != "" {
		size := box.R - box.L
		x, y := box.L+size/4, box.T+size/2
		paintPixels(dc, rect{x, y, x + size/4, y + size/4}, t, true)
	}
}

func paintWorldArt(dc uintptr, box rect, t familiar.Toy) {
	img := illustratedObject(t)
	const width = 64
	pixels := make([]byte, width*width*4)
	for y := 0; y < width; y++ {
		for x := 0; x < width; x++ {
			c := img.NRGBAAt(x, y)
			i := 4 * (y*width + x)
			if c.A < 128 {
				pixels[i], pixels[i+2] = 255, 255
				continue
			}
			pixels[i], pixels[i+1], pixels[i+2] = c.B, c.G, c.R
		}
	}
	info := bitmap{Size: 40, Width: width, Height: -width, Planes: 1, Bits: 32}
	size := box.R - box.L
	api(gdi, "StretchDIBits", dc, uintptr(box.L), uintptr(box.T), uintptr(size), uintptr(size), 0, 0, width, width, ptr(&pixels[0]), ptr(&info), 0, 0xcc0020)
	if t.Building != nil && t.Texture != "" {
		n := size / 4
		x, y := box.L+size*5/8, box.T+size*5/8
		paintPixels(dc, rect{x, y, x + n, y + n}, t, true)
	}
}

func objectOpaque(t familiar.Toy, size, x, y int) bool {
	if size <= 0 || x < 0 || y < 0 || x >= size || y >= size {
		return false
	}
	if t.Kind == "pixel" && t.Pixels != "" {
		return true
	}
	if t.Kind == "pixel" || t.Building == nil && t.Texture != "" {
		return x >= size/8 && x < 7*size/8 && y >= size/8 && y < 7*size/8
	}
	hit := false
	drawObject(t, func(l, top, w, h int32, _ uintptr) {
		hit = hit || x >= int(l)*size/16 && x < int(l+w)*size/16 && y >= int(top)*size/16 && y < int(top+h)*size/16
	}, func(_ uintptr) {
		r := float64(size)/2 - 2
		hit = hit || r > 0 && math.Hypot(float64(x)+.5-float64(size)/2, float64(y)+.5-float64(size)/2) <= r
	})
	return hit
}

func paintPixels(dc uintptr, box rect, t familiar.Toy, colorKey bool) bool {
	src := fragmentImage(t)
	if src == nil {
		return false
	}
	area := image.Rect(int(box.L), int(box.T), int(box.R), int(box.B))
	if t.Kind != "pixel" && t.Kind != "painting" {
		area = area.Inset(area.Dx() / 8)
	}
	fragmentCells(src, fitFragmentBox(src, area), func(r image.Rectangle, c color.NRGBA) {
		if colorKey && c.R == 255 && c.G == 0 && c.B == 255 {
			c.B = 254
		}
		fill(dc, rect{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}, uintptr(c.R)|uintptr(c.G)<<8|uintptr(c.B)<<16)
	})
	return true
}
