package front

import "math"

// A gesture becomes a drag once and remains one even if it returns to its origin.
type pointerGesture struct {
	press, anchor spot
	threshold     float64
	dragging      bool
}

func newPointer(cursor, origin spot, width, threshold float64) pointerGesture {
	return pointerGesture{press: cursor, anchor: spot{(cursor.X - origin.X) / max(1, width), (cursor.Y - origin.Y) / max(1, width)}, threshold: threshold}
}
func (g *pointerGesture) move(cursor spot) bool {
	g.dragging = g.dragging || math.Abs(cursor.X-g.press.X) >= g.threshold || math.Abs(cursor.Y-g.press.Y) >= g.threshold
	return g.dragging
}
func (g pointerGesture) topLeft(cursor spot, size float64) spot {
	return spot{cursor.X - g.anchor.X*size, cursor.Y - g.anchor.Y*size}
}
func viewportFor(areas []area, p spot) int {
	best, nearest := 0, math.Inf(1)
	for i, a := range areas {
		if p.X >= a.Left && p.X < a.Right && p.Y >= a.Top && p.Y < a.Bottom {
			return i
		}
		d := distance(p, a.clamp(p, 0))
		if d < nearest {
			best, nearest = i, d
		}
	}
	return best
}
func (a area) normalized(p spot, size float64) (int, int) {
	p = a.clamp(p, size)
	return int(math.Round((p.X - a.Left) * 1000 / max(1, a.Right-a.Left-size))),
		int(math.Round((p.Y - a.Top) * 1000 / max(1, a.Bottom-a.Top-size)))
}
