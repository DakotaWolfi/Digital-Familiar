package front

import (
	"collar.pet/familiar/internal/familiar"
	"slices"
)

func habitatScreens(displays []familiar.DisplayInfo, cfg *familiar.DesktopHabitat, fid string) ([]area, []string) {
	var screens []area
	var ids []string
	if len(displays) == 0 {
		return screens, ids
	}
	allowed := func(v familiar.DisplayInfo) bool {
		if cfg == nil || cfg.Mode == "all" {
			return true
		}
		if cfg.Mode == "selected" || cfg.Mode == "multiple" {
			return slices.Contains(cfg.Displays, v.ID) || v.Device != "" && slices.Contains(cfg.Displays, v.Device)
		}
		return v.Primary
	}
	use := func(v familiar.DisplayInfo) {
		screens = append(screens, area{float64(v.X), float64(v.Y), float64(v.X + v.Width), float64(v.Y + v.Height)})
		ids = append(ids, v.ID)
	}
	var fallback *familiar.DisplayInfo
	for _, v := range displays {
		if !allowed(v) {
			continue
		}
		if fallback == nil {
			fallback = &v
		}
		if cfg == nil || len(cfg.Residents[fid]) == 0 || slices.Contains(cfg.Residents[fid], v.ID) || v.Device != "" && slices.Contains(cfg.Residents[fid], v.Device) {
			use(v)
		}
	}
	if len(screens) == 0 {
		if fallback == nil {
			fallback = &displays[0]
		}
		use(*fallback)
	}
	return screens, ids
}

func (m *motion) reconcile(w world) {
	i := m.Monitor
	if m.Display != "" {
		i = slices.Index(w.DisplayNames, m.Display)
		if i < 0 {
			i = viewportFor(w.Screens, m.Pos)
		}
	}
	m.selectScreen(w, min(max(0, i), len(w.Screens)-1))
	m.Pos = m.Bounds.clamp(m.Pos, w.Size)
}
func (m *motion) selectScreen(w world, i int) {
	m.Monitor = i
	if i < len(w.DisplayNames) {
		m.Display = w.DisplayNames[i]
	}
	if a := w.Screens[i]; a != m.Bounds {
		m.Bounds = a
		m.Pos = a.clamp(m.Pos, w.Size)
		m.Target = m.Pos
		m.Deadline, m.Replan = 0, 0
	}
}

func (m *motion) useExit(f familiar.Resident, w world, now float64) {
	e := f.Scene.Exit
	if e == nil || e.ID == m.ExitSeen {
		return
	}
	m.ExitSeen = e.ID
	m.selectScreen(w, w.display(e.Display))
	a := w.Screens[m.Monitor]
	m.Pos = a.point(e.X, e.Y, w.Size)
	if e.House != "" {
		door := a.point(e.HouseX, e.HouseY, w.Size)
		// Keep the pet beside the house even on unusually narrow screens.
		if distance(door, m.Pos) < w.Size*.68 {
			right := door.X+w.Size*.78 <= a.Right-w.Size
			dx := w.Size * .78
			if !right {
				dx = -dx
			}
			m.Pos = a.clamp(spot{door.X + dx, m.Pos.Y}, w.Size)
		}
		m.FaceRight = m.Pos.X >= door.X
		m.setPose("arriving", now)
		m.ExitUntil = now + .8
	}
	m.Target = m.Pos
	m.Deadline = 0
}

// seam returns a route across an actual shared work-area edge in desktop pixels.
func seam(a, b area, p spot, size float64) (spot, spot, bool) {
	lo, hi := max(a.Top, b.Top), min(a.Bottom, b.Bottom)-size
	if lo <= hi && (a.Right == b.Left || a.Left == b.Right) {
		y := min(hi, max(lo, p.Y))
		if a.Right == b.Left {
			return spot{a.Right - size, y}, spot{b.Left, y}, true
		}
		return spot{a.Left, y}, spot{b.Right - size, y}, true
	}
	lo, hi = max(a.Left, b.Left), min(a.Right, b.Right)-size
	if lo <= hi && (a.Bottom == b.Top || a.Top == b.Bottom) {
		x := min(hi, max(lo, p.X))
		if a.Bottom == b.Top {
			return spot{x, a.Bottom - size}, spot{x, b.Top}, true
		}
		return spot{x, a.Top}, spot{x, b.Bottom - size}, true
	}
	return spot{}, spot{}, false
}

func nextScreen(w world, from, to int, p spot) int {
	type hop struct{ screen, first int }
	queue := []hop{{from, -1}}
	seen := map[int]bool{from: true}
	for len(queue) > 0 {
		h := queue[0]
		queue = queue[1:]
		for j, b := range w.Screens {
			if seen[j] {
				continue
			}
			if _, _, ok := seam(w.Screens[h.screen], b, p, w.Size); !ok {
				continue
			}
			first := h.first
			if first < 0 {
				first = j
			}
			if j == to {
				return first
			}
			seen[j] = true
			queue = append(queue, hop{j, first})
		}
	}
	return -1
}
