//go:build windows && (amd64 || arm64)

package front

import "collar.pet/familiar/internal/familiar"

// Virtual objects have no OS file representation. The overlay never accepts input.
func (d *desk) syncToys() {
	enabled := d.settings.Companions && !d.settings.Quiet && len(d.local.Residents) > 0 && len(d.monitors) > 0
	active := map[string]familiar.Toy{}
	if enabled {
		for _, t := range d.local.Objects {
			active[t.ID] = t
		}
	}
	for win, old := range d.toys {
		t, ok := active[old.ID]
		if !ok {
			delete(d.toys, win)
			api(user, "DestroyWindow", win)
			continue
		}
		d.placeToy(win, t)
		delete(active, t.ID)
	}
	for _, t := range active {
		win := api(user, "CreateWindowExW", 0x080800a0, ptr(u("Familiar.Object")), ptr(u(t.Kind)), 0x80000000, 0, 0, 24, 24, 0, 0, d.instance, 0)
		if win == 0 {
			continue
		}
		d.toys[win] = t
		api(user, "SetLayeredWindowAttributes", win, 0xff00ff, 255, 1)
		d.placeToy(win, t)
	}
}
func (d *desk) placeToy(win uintptr, t familiar.Toy) {
	r := d.monitors[0]
	size := max(16, scalePet(win)*3/10)
	x := int(r.L) + t.X*(int(r.R-r.L)-size)/1000
	y := int(r.T) + t.Y*(int(r.B-r.T)-size)/1000
	z := ^uintptr(1) // HWND_NOTOPMOST
	if d.settings.Top {
		z = ^uintptr(0)
	}
	api(user, "SetWindowPos", win, z, uintptr(x), uintptr(y), uintptr(size), uintptr(size), 0x50)
	d.toys[win] = t
}
func paintToy(win uintptr, kind string) {
	var ps paint
	dc := api(user, "BeginPaint", win, ptr(&ps))
	defer api(user, "EndPaint", win, ptr(&ps))
	var box rect
	api(user, "GetClientRect", win, ptr(&box))
	fill(dc, box, 0xff00ff)
	colors := map[string]uintptr{"ball": 0x5275d1, "component": 0x699154, "puzzle": 0xa37895, "cushion": 0x84acce, "treat": 0x6195be}
	s := box.R
	block := func(x, y, w, h int32, c uintptr) {
		fill(dc, rect{x * s / 16, y * s / 16, (x + w) * s / 16, (y + h) * s / 16}, c)
	}
	body := colors[kind]
	switch kind {
	case "ball":
		br := api(gdi, "CreateSolidBrush", body)
		old := api(gdi, "SelectObject", dc, br)
		api(gdi, "Ellipse", dc, 2, 2, uintptr(s-2), uintptr(s-2))
		api(gdi, "SelectObject", dc, old)
		api(gdi, "DeleteObject", br)
		block(5, 4, 3, 2, 0xcfe7fc)
	case "component":
		for x := int32(2); x < 15; x += 4 {
			block(x, 3, 1, 10, 0xa0ada4)
		}
		block(1, 5, 14, 6, body)
		block(5, 6, 5, 3, 0x374839)
	case "puzzle":
		block(3, 4, 9, 9, body)
		block(6, 2, 3, 4, body)
		block(11, 7, 3, 3, body)
		block(3, 7, 3, 3, 0xff00ff)
	case "cushion":
		block(1, 7, 14, 6, body)
		block(3, 5, 10, 3, body)
		block(3, 11, 10, 1, 0x6988a1)
	case "treat":
		block(4, 6, 8, 4, body)
		block(2, 4, 3, 4, body)
		block(2, 9, 3, 3, body)
		block(11, 4, 3, 4, body)
		block(11, 9, 3, 3, body)
	}
}
