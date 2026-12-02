//go:build windows && (amd64 || arm64)

package front

import (
	"collar.pet/familiar/internal/familiar"
	"encoding/hex"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

func (d *desk) penOwner() uintptr {
	if d.mode() == "pen" {
		return d.pen
	}
	return 0
}
func (d *desk) toySize(win uintptr, t familiar.Toy) int {
	n := max(18, scalePet(win)*3/10)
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
		api(user, "SetLayeredWindowAttributes", win, 0xff00ff, 255, 1)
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
	p := a.point(t.X, t.Y, float64(size))
	if d.drag.win == win && d.drag.gesture.dragging {
		p = a.clamp(d.drag.pos, float64(size))
	}
	z := ^uintptr(1)
	flags := uintptr(0x08080080)
	if d.settings.Top {
		z = ^uintptr(0)
		flags |= 8
	}
	if d.settings.ClickThrough {
		flags |= 0x20
	}
	previous := api(user, "GetWindowLongPtrW", win, ^uintptr(19))
	if previous != flags {
		api(user, "SetWindowLongPtrW", win, ^uintptr(19), flags)
	}
	if api(user, "GetWindowLongPtrW", win, ^uintptr(7)) != d.penOwner() {
		api(user, "SetWindowLongPtrW", win, ^uintptr(7), d.penOwner())
	}
	moveFlags := uintptr(0x50)
	if previous&8 == flags&8 {
		moveFlags |= 4
	}
	api(user, "SetWindowPos", win, z, uintptr(int(p.X)), uintptr(int(p.Y)), uintptr(size), uintptr(size), moveFlags)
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
		sprite := buildingSpriteBox(box, t)
		if d.local.Graphics != "classic" && d.local.Graphics != "" && t.Texture == "" {
			paintWorldArt(dc, sprite, t)
		} else {
			paintObject(dc, sprite, t)
		}
		if t.Building != nil && t.Progress == 100 && box.R-box.L >= 28 {
			bar := rect{box.L, box.B - 15, box.R, box.B}
			fill(dc, bar, 0x346151)
			api(gdi, "SetBkMode", dc, 1)
			api(gdi, "SetTextColor", dc, 0xeff8ed)
			api(user, "DrawTextW", dc, ptr(u(t.Building.Title)), ^uintptr(0), ptr(&bar), 0x8000|0x20|0x4|1)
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
		box := buildingSpriteBox(rc, t)
		size, x, y := int(box.R-box.L), int(p.X)-int(box.L), int(p.Y)-int(box.T)
		solid := false
		if d.local.Graphics != "classic" && d.local.Graphics != "" && t.Texture == "" {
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
			setText(d.status, t.Name+" selected")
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
	text := fmt.Sprintf("%s\n%s. %d × %d.\n", d.tr(t.Name), d.tr(t.State), t.X, t.Y)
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

func buildingSpriteBox(box rect, t familiar.Toy) rect {
	if t.Building == nil || t.Progress < 100 || box.R-box.L < 28 {
		return box
	}
	box.L += 7
	box.R -= 8
	box.B -= 15
	return box
}

func paintObject(dc uintptr, box rect, t familiar.Toy) {
	hasTexture := t.Building == nil && paintPixels(dc, box, t)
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
		paintPixels(dc, rect{x, y, x + size/4, y + size/4}, t)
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
}

func objectOpaque(t familiar.Toy, size, x, y int) bool {
	if size <= 0 || x < 0 || y < 0 || x >= size || y >= size {
		return false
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

func paintPixels(dc uintptr, box rect, t familiar.Toy) bool {
	n, raw := t.PixelSize, t.Pixels
	if t.Texture != "" {
		size, texture, _ := strings.Cut(t.Texture, ":")
		n, _ = strconv.Atoi(size)
		raw = texture
	}
	if n < 4 || n > 32 || len(raw) != n*n*6 {
		return false
	}
	data, e := hex.DecodeString(raw)
	if e != nil {
		return false
	}
	size := box.R - box.L
	border := size / 8
	w := size - 2*border
	k := min(n, 12)
	for y := 0; y < k; y++ {
		for x := 0; x < k; x++ {
			i := 3 * (y*n/k*n + x*n/k)
			r, g, b := data[i], data[i+1], data[i+2]
			if r == 255 && b == 255 && g == 0 {
				b = 254
			}
			top, left := box.T+border, box.L+border
			fill(dc, rect{left + int32(x)*w/int32(k), top + int32(y)*w/int32(k), left + int32(x+1)*w/int32(k), top + int32(y+1)*w/int32(k)}, uintptr(r)|uintptr(g)<<8|uintptr(b)<<16)
		}
	}
	return true
}
