//go:build windows && (amd64 || arm64)

package front

import (
	"collar.pet/familiar/internal/familiar"
	"time"
)

func desktopArea(r rect) area { return area{float64(r.L), float64(r.T), float64(r.R), float64(r.B)} }
func (d *desk) mode() string {
	if d.local.Desktop != nil && d.local.Desktop.Mode == "pen" {
		mode := d.settings.presentation.mode(time.Now().Unix(), d.settings.Companions, d.settings.Quiet)
		if mode == "free" {
			return "pen"
		}
	}
	return d.settings.presentation.mode(time.Now().Unix(), d.settings.Companions, d.settings.Quiet)
}
func (d *desk) updatePen() {
	if d.mode() != "pen" {
		if d.pen != 0 {
			api(user, "ShowWindow", d.pen, 0)
		}
		return
	}
	if d.pen != 0 && api(user, "IsWindowVisible", d.pen) != 0 {
		return
	}
	var primary area
	if len(d.monitors) > 0 {
		primary = desktopArea(d.monitors[0])
	}
	if primary.Right-primary.Left < 125 {
		primary = area{0, 0, 800, 600}
	}
	if position := d.settings.Pen; position[2] > 0 {
		most := 0.0
		for _, r := range d.monitors {
			x := max(0, min(float64(r.R), float64(position[0]+position[2]))-max(float64(r.L), float64(position[0])))
			y := max(0, min(float64(r.B), float64(position[1]+position[3]))-max(float64(r.T), float64(position[1])))
			if x*y > most {
				most = x * y
				primary = desktopArea(r)
			}
		}
	}
	p := penBounds(primary, d.settings.Pen)
	if d.pen == 0 {
		d.pen = api(user, "CreateWindowExW", 0x80, ptr(u("Familiar.Pen")), ptr(u("Familiar pen  ·  Drag or resize")), 0x00cc0000,
			uintptr(int(p.Left)), uintptr(int(p.Top)), uintptr(int(p.Right-p.Left)), uintptr(int(p.Bottom-p.Top)), 0, 0, d.instance, 0)
	} else {
		api(user, "SetWindowPos", d.pen, 0, uintptr(int(p.Left)), uintptr(int(p.Top)), uintptr(int(p.Right-p.Left)), uintptr(int(p.Bottom-p.Top)), 0x14)
	}
	if d.pen != 0 {
		insert := ^uintptr(1)
		if d.settings.Top {
			insert = ^uintptr(0)
		}
		api(user, "SetWindowPos", d.pen, insert, 0, 0, 0, 0, 0x13)
		api(user, "ShowWindow", d.pen, 4)
	}
}
func (d *desk) areas() []area {
	a, _ := d.habitat("")
	return a
}

func (d *desk) habitat(fid string) ([]area, []string) {
	if d.mode() == "pen" && d.pen != 0 {
		var rc rect
		var p point
		if api(user, "GetClientRect", d.pen, ptr(&rc)) != 0 && api(user, "ClientToScreen", d.pen, ptr(&p)) != 0 && rc.R > 0 && rc.B > 0 {
			return []area{{float64(p.X), float64(p.Y), float64(p.X + rc.R), float64(p.Y + rc.B)}}, []string{""}
		}
	}
	return habitatScreens(d.displays, d.local.Desktop, fid)
}
func (d *desk) togglePet(fid string) {
	if d.settings.HiddenFamiliars == nil {
		d.settings.HiddenFamiliars = map[string]bool{}
	}
	if d.settings.HiddenFamiliars[fid] {
		delete(d.settings.HiddenFamiliars, fid)
	} else {
		d.settings.HiddenFamiliars[fid] = true
	}
	d.save()
	d.syncPets()
	d.timer()
}
func (d *desk) worldCommand(c familiar.Command) {
	c.Action = "world"
	go func() {
		if e := d.request(c, nil); e != nil {
			d.post(result{message: e.Error()})
			return
		}
		var s familiar.Summary
		if d.request(familiar.Command{Action: "status"}, &s) == nil {
			d.post(result{scene: &s})
		}
	}()
}
func (d *desk) penMessage(hwnd, m uintptr) (uintptr, bool) {
	if hwnd != d.pen || hwnd == 0 {
		return 0, false
	}
	switch m {
	case 0x10:
		d.action(232)
		return 0, true
	case 0x232:
		d.endPointer(false)
		var r rect
		if api(user, "GetWindowRect", hwnd, ptr(&r)) != 0 {
			d.settings.Pen = [4]int{int(r.L), int(r.T), int(r.R - r.L), int(r.B - r.T)}
			d.save()
			d.syncPets()
		}
		return 0, true
	case 0xf:
		var ps paint
		dc := api(user, "BeginPaint", hwnd, ptr(&ps))
		var r rect
		api(user, "GetClientRect", hwnd, ptr(&r))
		fill(dc, r, 0xcaddd1)
		fill(dc, rect{0, r.B * 3 / 4, r.R, r.B}, 0xabc6b6)
		api(user, "EndPaint", hwnd, ptr(&ps))
		return 0, true
	}
	return 0, false
}
