//go:build windows && (amd64 || arm64)

package front

import (
	"context"
	"math"
	"time"

	"collar.pet/familiar/internal/familiar"
)

type desktopDrag struct {
	before           motion
	win              uintptr
	gesture          pointerGesture
	physical, double bool
	pos              spot
	screen           int
	lastHold, began  time.Time
	protested        bool
}

// The pointer is replaceable so tests never have to move the real one.
var mouseAt = func() spot {
	var p point
	api(user, "GetCursorPos", ptr(&p))
	return spot{float64(p.X), float64(p.Y)}
}
var leftHeld = func() bool {
	key := uintptr(1)
	if api(user, "GetSystemMetrics", 23) != 0 {
		key = 2
	}
	return api(user, "GetAsyncKeyState", key)&0x8000 != 0
}
func captureChanged(d *desk, win uintptr) {
	if d.drag.win == win {
		d.endPointer(false)
	}
}
func (d *desk) startPointer(win uintptr, double bool) {
	if d.drag.win != 0 {
		d.endPointer(false)
	}
	var r rect
	if api(user, "GetWindowRect", win, ptr(&r)) == 0 {
		return
	}
	if _, object := d.toys[win]; object {
		r = centeredToyBox(r)
	}
	s := float64(r.R - r.L)
	threshold := float64(max(4, int(api(user, "GetSystemMetrics", 68)), int(api(user, "GetSystemMetrics", 69))))
	threshold = max(threshold, threshold*float64(naturalSize(win))/80)
	p := mouseAt()
	d.drag = desktopDrag{win: win, gesture: newPointer(p, spot{float64(r.L), float64(r.T)}, s, threshold), physical: leftHeld(), double: double}
	if pet := d.pets[win]; pet != nil {
		d.drag.before = pet.motion
	}
	api(user, "SetCapture", win)
	if api(user, "GetCapture") != win {
		d.endPointer(false)
		return
	}
	api(user, "SetTimer", d.main, 2, 16, 0)
}
func (d *desk) queuePetPlace(c familiar.Command) {
	c.Action = "world"
	select {
	case d.placements <- c:
	case <-d.done:
	default:
		setText(d.status, "The host is busy. Try placing the familiar again.")
	}
}
func (d *desk) placeLoop() {
	for {
		select {
		case <-d.done:
			return
		case c := <-d.placements:
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			e := familiar.Control(ctx, d.ep, c, nil)
			cancel()
			if e != nil && c.Value == "desktop-place" {
				d.post(result{message: e.Error()})
			}
		}
	}
}

func (d *desk) holdPointer() {
	g := &d.drag
	if g.win == 0 {
		return
	}
	if api(user, "GetCapture") != g.win || d.settings.ClickThrough {
		d.endPointer(false)
		return
	}
	if g.physical && api(user, "GetAsyncKeyState", 0x1b)&0x8000 != 0 {
		d.endPointer(false)
		return
	}
	// Keep the dragged sprite under the pointer even when the desktop has
	// foreground focus. A non-activating window may miss the final mouse-up.
	if g.physical && !leftHeld() {
		d.movePointer(mouseAt())
		d.endPointer(true)
	} else if g.physical {
		d.movePointer(mouseAt())
	}
}

func (d *desk) movePointer(cursor spot) {
	g := &d.drag
	if g.win == 0 {
		return
	}
	p := d.pets[g.win]
	t, obj := d.toys[g.win]
	if p == nil && !obj || p != nil && !p.leaving.IsZero() || obj && (t.Locked || !t.DesktopMovable()) {
		d.endPointer(false)
		return
	}
	if !g.gesture.move(cursor) {
		return
	}
	fid := ""
	if p != nil {
		fid = p.f.ID
	} else if obj {
		fid = t.Owner
	}
	areas, names := d.habitat(fid)
	if len(areas) == 0 {
		d.endPointer(false)
		return
	}
	g.screen = viewportFor(areas, cursor)
	a := areas[g.screen]
	size := scalePet(g.win)
	if obj {
		size = d.toySize(g.win, t)
	}
	size = fitSprite(a, size)
	if size < 1 {
		d.endPointer(false)
		return
	}
	first := g.lastHold.IsZero()
	corner := g.gesture.topLeft(cursor, float64(size))
	if p != nil && p.artMode != "classic" {
		clock := clockNow()
		if first {
			p.held = newDangle(cursor, g.gesture.anchor, clock)
		}
		p.held.step(cursor, float64(size), clock)
		corner = p.held.topLeft(cursor, float64(size), p.motion.FaceRight, clock)
	}
	g.pos = a.clamp(corner, float64(size))
	if first {
		api(user, "SetWindowPos", g.win, 0, 0, 0, 0, 0, 0x13)
	}
	if p != nil {
		p.petAt = time.Time{}
		if first && heldPose(p.f) == "held sleepy" {
			p.words, p.until = "Hm?", time.Now().Add(1500*time.Millisecond)
		}
		if first {
			g.began = time.Now()
			p.hunting.stop(&p.motion, p.f, clockNow())
			p.fond.stop()
		} else if !g.protested && time.Since(g.began) > 1300*time.Millisecond {
			g.protested = true
			p.words, p.until = d.tr([]string{"Hey! Not the scruff!", "Put me down, please…"}[g.began.Unix()%2]), time.Now().Add(3*time.Second)
		}
		if first || time.Since(g.lastHold) > 2*time.Second {
			d.queuePetPlace(familiar.Command{ID: p.f.ID, Value: "desktop-hold"})
			g.lastHold = time.Now()
		}
		p.motion.Pos, p.motion.Monitor, p.motion.Display = g.pos, g.screen, names[g.screen]
		p.motion.setPose(heldPose(p.f), clockNow())
		p.size = size
		d.positionPet(p)
	} else {
		if first {
			g.lastHold = time.Now()
		}
		d.placeToy(g.win, t)
	}
}

func (d *desk) endPointer(commit bool) {
	g := d.drag
	if g.win == 0 {
		return
	}
	d.drag = desktopDrag{}
	defer d.stackScene()
	api(user, "KillTimer", d.main, 2)
	if api(user, "GetCapture") == g.win {
		api(user, "ReleaseCapture")
	}
	p := d.pets[g.win]
	t, obj := d.toys[g.win]
	if !g.gesture.dragging {
		if obj && t.IsHouse && g.double && commit {
			d.openHouse(t.ID)
		}
		if p != nil && commit {
			if g.double {
				d.inspectCompanion(p.f)
			} else {
				p.petAt = time.Now().Add(time.Duration(api(user, "GetDoubleClickTime")+30) * time.Millisecond)
			}
		}
		return
	}
	fid := ""
	if p != nil {
		fid = p.f.ID
	} else if obj {
		fid = t.Owner
	}
	areas, names := d.habitat(fid)
	if len(areas) == 0 {
		commit = false
	}
	if p != nil {
		p.held = dangle{}
		p.fond.release(mouseAt())
		if commit {
			g.screen = min(g.screen, len(areas)-1)
			a := areas[g.screen]
			size := fitSprite(a, scalePet(p.win))
			x, y := a.normalized(g.pos, float64(size))
			p.motion.Monitor, p.motion.Display = g.screen, names[g.screen]
			p.motion.putDown(a.clamp(g.pos, float64(size)), p.f, clockNow())
			p.size = size
			d.positionPet(p)
			d.queuePetPlace(familiar.Command{ID: p.f.ID, Value: "desktop-place", X: x, Y: y, Name: names[g.screen]})
		} else {
			if len(areas) > 0 {
				p.motion = g.before
				p.motion.Monitor = min(max(0, p.motion.Monitor), len(areas)-1)
				p.motion.Pos = areas[p.motion.Monitor].clamp(p.motion.Pos, float64(p.size))
				d.positionPet(p)
			}
			d.queuePetPlace(familiar.Command{ID: p.f.ID, Value: "desktop-cancel"})
		}
	} else if obj {
		if commit {
			g.screen = min(g.screen, len(areas)-1)
			a := areas[g.screen]
			size := fitSprite(a, d.toySize(g.win, t))
			t.X, t.Y = a.normalized(g.pos, float64(size))
			cmd := familiar.Command{Value: "desktop-move", Other: t.ID, X: t.X, Y: t.Y}
			if d.mode() == "pen" {
				cmd.Text = "pen"
			} else if g.screen < len(names) {
				t.Display = names[g.screen]
				cmd.Name = t.Display
			}
			d.pendingToys[t.ID] = t
			d.placeToy(g.win, t)
			d.saveToyPosition(cmd)
		} else {
			d.placeToy(g.win, t)
		}
	}
}

func (d *desk) saveToyPosition(c familiar.Command) {
	c.Action = "world"
	go func() {
		err := d.request(c, nil)
		var s familiar.Summary
		e := d.request(familiar.Command{Action: "status"}, &s)
		r := result{placed: c.Other}
		if err != nil {
			r.message = err.Error()
		}
		if e == nil {
			r.scene = &s
		}
		d.post(r)
	}()
}

func fitSprite(a area, size int) int { return min(size, int(min(a.Right-a.Left, a.Bottom-a.Top))) }
func clockNow() float64              { return float64(time.Now().UnixMilli()) / 1000 }
func (d *desk) positionPet(p *companion) {
	p.x, p.y = int(math.Round(p.motion.Pos.X)), int(math.Round(p.motion.Pos.Y))
	api(user, "SetWindowPos", p.win, 0, uintptr(p.x), uintptr(p.y), uintptr(p.size), uintptr(p.size), 0x14)
	api(user, "InvalidateRect", p.win, 0, 0)
}

func clientPoint(win, l uintptr) point {
	p := point{int32(int16(l & 65535)), int32(int16((l >> 16) & 65535))}
	api(user, "ScreenToClient", win, ptr(&p))
	return p
}

func (d *desk) displayIndex(name, fid string) int {
	name = d.displayID(name)
	if d.mode() == "pen" || name == "" {
		return 0
	}
	_, names := d.habitat(fid)
	for i, v := range names {
		if v == name {
			return i
		}
	}
	return 0
}
