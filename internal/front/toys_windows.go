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
	"time"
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
		paintObject(dc, box, t)
		api(user, "EndPaint", win, ptr(&ps))
		return 0, true
	case 0x84:
		if d.settings.ClickThrough {
			return ^uintptr(0), true
		}
		var rc rect
		api(user, "GetClientRect", win, ptr(&rc))
		p := clientPoint(win, l)
		if !objectOpaque(t, int(rc.R), int(p.X), int(p.Y)) {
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

func paintObject(dc uintptr, box rect, t familiar.Toy) {
	hasTexture := paintPixels(dc, box, t)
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
}

func objectOpaque(t familiar.Toy, size, x, y int) bool {
	if size <= 0 || x < 0 || y < 0 || x >= size || y >= size {
		return false
	}
	if t.Kind == "pixel" || t.Texture != "" {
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

func drawObject(t familiar.Toy, block func(x, y, w, h int32, c uintptr), ellipse func(uintptr)) {
	colors := map[string]uintptr{
		"ball": 0x5275d1, "component": 0x699154, "puzzle": 0xa37895, "cushion": 0x84acce, "treat": 0x6195be,
		"wood": 0x4d83a6, "stone": 0x869392, "metal": 0xb6aaa0, "board": 0x609d67, "crystal": 0xbca473,
		"unknown": 0x668096, "decoration": 0xca9180, "led": 0x73db92, "radio": 0x7f7880, "robot": 0x92a9a7, "sign": 0x98ccdf, "circuit": 0x6b9650,
	}
	body := colors[t.Kind]
	if body == 0 {
		body = 0x799989
	}
	if t.Structure {
		switch t.Kind {
		case "den", "shelter":
			block(2, 12, 12, 3, 0x689fc1)
			if t.Progress >= 50 {
				for y := int32(1); y < 8; y++ {
					block(8-y, y, 2*y, 1, 0x526b83)
				}
				block(2, 8, 12, 7, 0x689fc1)
				block(6, 10, 4, 5, 0x293b47)
			} else {
				block(2, 6, 2, 8, 0x689fc1)
				block(12, 6, 2, 8, 0x689fc1)
				block(2, 6, 12, 2, 0x689fc1)
			}
		case "workbench":
			block(1, 7, 14, 2, 0x609b9c)
			block(2, 9, 2, 6, 0x5b797f)
			block(12, 9, 2, 6, 0x5b797f)
			block(4, 4, 8, 3, 0x769974)
		case "bed":
			block(1, 8, 14, 5, 0x8da4c3)
			block(2, 7, 4, 4, 0xcee7e4)
			block(1, 12, 13, 2, 0x586e89)
		case "chest":
			block(2, 6, 12, 8, 0x618caa)
			block(2, 8, 12, 1, 0x37566e)
			block(7, 8, 2, 3, 0x80cddf)
		default:
			block(3, 11, 10, 3, 0x8a988d)
			block(6, 6, 4, 5, body)
			block(7, 4, 2, 2, 0xccad8a)
		}
		if t.Progress < 100 {
			block(2, 13, 12, 2, 0x354c52)
			block(2, 13, max(1, 12*int32(t.Progress)/100), 2, 0x82daac)
			if t.Progress < 30 {
				block(3, 8, 1, 4, 0x82aeb9)
				block(12, 8, 1, 4, 0x82aeb9)
			}
		}
		drawHouseWear(t, block)
		return
	}
	switch t.Kind {
	case "chest", "shelf", "bench":
		block(2, 5, 12, 9, 0x618caa)
		block(2, 8, 12, 1, 0x37566e)
		block(7, 8, 2, 2, 0x80cddf)
	case "ball":
		ellipse(body)
		block(5, 4, 3, 2, 0xcfe7fc)
	case "component", "board", "circuit", "radio":
		for x := int32(2); x < 15; x += 4 {
			block(x, 3, 1, 10, 0xa0ada4)
		}
		block(1, 5, 14, 6, body)
		block(5, 6, 5, 3, 0x374839)
	case "cushion":
		block(1, 7, 14, 6, body)
		block(3, 5, 10, 3, body)
		block(3, 11, 10, 1, 0x6988a1)
	case "crystal", "led", "sign":
		block(4, 5, 8, 7, body)
		block(6, 3, 4, 3, body)
		if t.Kind == "crystal" || time.Now().UnixMilli()/550%2 == 0 {
			block(6, 5, 2, 5, 0xe2edcf)
		}
	default:
		block(2, 6, 12, 7, body)
		block(4, 4, 8, 2, body)
		block(4, 7, 5, 1, 0xd4dacf)
	}
	if t.Locked {
		block(11, 2, 3, 4, 0x72cfe7)
	}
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
