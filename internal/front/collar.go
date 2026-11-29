package front

import (
	"collar.pet/familiar/internal/familiar"
	"encoding/hex"
	"image/color"
)

type collarPaint struct {
	style, tag                       string
	primary, secondary, buckle, glow color.NRGBA
}

func makeCollar(c familiar.Collar) collarPaint {
	parse := func(s string) color.NRGBA {
		if len(s) == 7 {
			if b, e := hex.DecodeString(s[1:]); e == nil {
				return color.NRGBA{R: b[0], G: b[1], B: b[2], A: 255}
			}
		}
		return color.NRGBA{}
	}
	return collarPaint{c.Style, c.Tag, parse(c.Primary), parse(c.Secondary), parse(c.Buckle), parse(c.Glow)}
}

func (c collarPaint) apply(base color.NRGBA, def pose, n, x, y int, species string) color.NRGBA {
	if base.A == 0 || c.style == "" || n >= len(def.Anchors) {
		return base
	}
	a, ok := def.Anchors[n]["neck"]
	if !ok {
		return base
	}
	dx, dy := x-a[0], y-a[1]
	half := 4
	if species == "cat" {
		half = 3
	}
	if a[0] >= 20 {
		half = 3
		dy -= dx / 2
	}
	if dx < -half || dx > half || dy < -1 || dy > 4 {
		return base
	}
	switch {
	case dy == 0:
		if c.style == "studded" && dx%2 == 0 {
			return c.buckle
		}
		if c.style == "cyber" && dx%2 == 0 {
			return c.glow
		}
		return c.primary
	case dy == -1:
		return c.secondary
	case dy == 1 && dx == half-1:
		return c.buckle
	case c.tag == "circle" && ((dy == 2 || dy == 4) && dx >= -1 && dx <= 1 || dy == 3 && dx >= -2 && dx <= 2):
		return c.buckle
	case c.tag == "heart" && (dy == 2 && (dx == -1 || dx == 1) || dy == 3 && dx >= -1 && dx <= 1 || dy == 4 && dx == 0):
		return c.buckle
	case c.tag == "diamond" && (dy == 2 && dx == 0 || dy == 3 && dx >= -1 && dx <= 1 || dy == 4 && dx == 0):
		return c.buckle
	}
	if c.style == "fabric" && dy == 1 {
		return c.primary
	}
	return base
}
