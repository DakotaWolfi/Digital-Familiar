package front

import (
	"math"

	"collar.pet/familiar/internal/familiar"
)

// hunt lets an unoccupied familiar decide, now and then, that the pointer is
// prey. It only borrows the sprite: the simulation keeps its own plans.
type hunt struct {
	stage               string
	since, next, began  float64
	movedAt             float64
	seen, from, to, aim spot
}

type quarry struct {
	cursor  spot
	size    float64
	blocked bool // hidden cursor, pressed button, another hunter, or disabled
}

func (h *hunt) enter(stage string, now float64) { h.stage, h.since = stage, now }

func (h *hunt) stop(m *motion, f familiar.Resident, now float64) {
	if h.stage == "" {
		return
	}
	h.stage = ""
	h.next = now + 240 + 480*m.random(f.ID)
	m.Target = m.Pos
	m.Deadline, m.Replan, m.Next = 0, 0, 0
	m.Arrived, m.WasMoving = false, false
}

func canHunt(f familiar.Resident) bool {
	s := f.Scene
	if f.Guest != nil || s.Carry != nil || s.Work != "" || s.Partner != "" || s.Session != "" || s.HasTarget || s.Inside != "" || s.Exit != nil {
		return false
	}
	switch f.Activity {
	case "", "idle", "standing", "sitting", "happy", "curious", "excited", "looking around", "observing", "walking", "running", "exploring", "explore", "playing", "play", "play bow", "tail wag", "ear twitch":
		return true
	}
	return false
}

// step returns whether the hunt owns the sprite and whether it just caught
// the pointer.
func (h *hunt) step(m *motion, f familiar.Resident, w world, q quarry, now, dt float64) (active, caught bool) {
	if distance(q.cursor, h.seen) > 2 {
		h.seen, h.movedAt = q.cursor, now
	}
	if h.next == 0 {
		h.next = now + 60 + 180*m.random(f.ID)
	}
	if len(w.Screens) == 0 || m.Monitor < 0 || m.Monitor >= len(w.Screens) {
		h.stop(m, f, now)
		return false, false
	}
	a := w.Screens[m.Monitor]
	reachable := q.cursor.X >= a.Left && q.cursor.X < a.Right && q.cursor.Y >= a.Top && q.cursor.Y < a.Bottom
	if h.stage == "" {
		if now < h.next {
			return false, false
		}
		if q.blocked || !reachable || !canHunt(f) || now < m.SettleUntil || now < m.ExitUntil || now-h.movedAt > 30 || distance(q.cursor, m.centre(q.size)) < q.size*1.3 {
			h.next = now + 6
			return false, false
		}
		h.began = now
		h.enter("notice", now)
	}
	landing := h.stage == "pounce" || h.stage == "caught" || h.stage == "missed"
	if q.blocked || !canHunt(f) || !landing && !reachable {
		h.stop(m, f, now)
		return false, false
	}
	dt = max(0, min(.15, dt))
	centre := m.centre(q.size)
	dx := q.cursor.X - centre.X
	face := func() {
		if math.Abs(dx) > q.size*.2 && now >= m.Turned {
			if m.FaceRight != (dx > 0) {
				m.Turned = now + .4
			}
			m.FaceRight = dx > 0
		}
	}
	m.WasMoving, m.GaitScale = false, 1
	age := now - h.since
	switch h.stage {
	case "notice":
		face()
		m.setPose("looking around", now)
		if age > .9 {
			h.enter("stalk", now)
		}
	case "stalk":
		face()
		away := distance(q.cursor, centre)
		if now-h.began > 16 {
			h.enter("missed", now)
			break
		}
		if away < q.size*1.9 {
			h.enter("wiggle", now)
			break
		}
		pose, speed := "stalking", q.size*.75
		if away > q.size*5 {
			pose, speed = "trotting", q.size*2.6
		}
		if w.Rate > 0 {
			speed *= w.Rate
		}
		travel := min(away-q.size*1.7, dt*speed)
		m.Pos = a.clamp(spot{m.Pos.X + (q.cursor.X-centre.X)/away*travel, m.Pos.Y + (q.cursor.Y-centre.Y)/away*travel}, q.size)
		m.setPose(pose, now)
		if a.clamp(m.Pos, q.size) == m.Pos && age > 12 {
			h.enter("missed", now)
		}
	case "wiggle":
		face()
		m.setPose("wiggling", now)
		if distance(q.cursor, centre) > q.size*3.4 {
			h.enter("stalk", now)
		} else if age > .85 {
			h.aim, h.from = q.cursor, m.Pos
			h.to, m.FaceRight = pounceSpot(a, q.cursor, q.size, m.FaceRight)
			h.enter("pounce", now)
		}
	case "pounce":
		t := min(1, age/.36)
		m.Pos = a.clamp(spot{h.from.X + (h.to.X-h.from.X)*t, h.from.Y + (h.to.Y-h.from.Y)*t - math.Sin(t*math.Pi)*q.size*.4}, q.size)
		m.setPose("pouncing", now)
		if t == 1 {
			if distance(q.cursor, h.aim) < q.size*.55 {
				h.enter("caught", now)
				return true, true
			}
			h.enter("missed", now)
		}
	case "caught":
		m.setPose("excited", now)
		if age > 1.3 {
			h.stop(m, f, now)
		}
	case "missed":
		m.setPose("looking around", now)
		if age > 1.1 {
			h.stop(m, f, now)
		}
	}
	return h.stage != "", false
}

func (m *motion) centre(size float64) spot { return spot{m.Pos.X + size/2, m.Pos.Y + size*.6} }

// pounceSpot lands with the paws beside the pointer, never on top of it, so a
// playful familiar cannot swallow a click meant for something else.
func pounceSpot(a area, cursor spot, size float64, right bool) (spot, bool) {
	at := func(right bool) spot {
		x := cursor.X + size*.06
		if right {
			x = cursor.X - size*1.06
		}
		return a.clamp(spot{x, cursor.Y - size*.8}, size)
	}
	clear := func(p spot) bool { return cursor.X < p.X || cursor.X >= p.X+size }
	if p := at(right); clear(p) {
		return p, right
	}
	return at(!right), !right
}
