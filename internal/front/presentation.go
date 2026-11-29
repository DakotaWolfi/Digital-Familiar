package front

type presentation struct {
	Mode            string
	Pen             [4]int
	QuietUntil      int64
	HiddenFamiliars map[string]bool
	EditObjects     bool
}

func (p presentation) mode(now int64, companions, quiet bool) string {
	if p.QuietUntil > now {
		return "quiet"
	}
	if !companions || quiet || p.Mode == "hidden" {
		return "hidden"
	}
	if p.Mode == "pen" {
		return "pen"
	}
	return "free"
}
func penBounds(s area, p [4]int) area {
	w, h := s.Right-s.Left, s.Bottom-s.Top
	pw, ph := float64(p[2]), float64(p[3])
	if pw == 0 {
		pw = min(w, 520)
	}
	if ph == 0 {
		ph = min(h, 290)
	}
	pw = min(w, max(125, pw))
	ph = min(h, max(100, ph))
	x, y := float64(p[0]), float64(p[1])
	if p[2] == 0 {
		x = s.Right - pw - 12
		y = s.Bottom - ph - 12
	}
	x = min(s.Right-pw, max(s.Left, x))
	y = min(s.Bottom-ph, max(s.Top, y))
	return area{x, y, x + pw, y + ph}
}
