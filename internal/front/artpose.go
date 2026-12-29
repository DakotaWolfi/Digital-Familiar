package front

import (
	"image/color"
	"math"
)

// gaitStep gives a paw its place in the stride: planted while the body passes
// over it, lifted while it swings forward.
func gaitStep(cycle, offset float64, stride float32) (forward, lift float32) {
	a := 2 * math.Pi * (cycle - offset)
	return float32(math.Cos(a)) * stride, float32(max(0, -math.Sin(a))) * stride * .62
}

// The scruff sits here in every illustrated carried frame, so the desktop can
// pin exactly that point to the pointer.
var scruffAt = pt(57, 25)

func scruffPoint(size float64, right bool) spot {
	x := float64(scruffAt.x)
	if !right {
		x = 128 - x
	}
	return spot{x * size / 128, float64(scruffAt.y) * size / 128}
}

const swingSteps = 5 // degrees per rendered swing step

func swingStep(radians float64) int {
	return max(-6, min(6, int(math.Round(radians*180/math.Pi/swingSteps))))
}

func (d *drawing) snack(x, floor, bite float32, ink color.NRGBA) {
	d.oval(x, floor-4, 8.5, 5.4, ink)
	d.oval(x, floor-4.5, 7.2, 4.2, rgb(0xd9a05f))
	d.oval(x-1, floor-5.8, 4.8, 2, rgb(0xecc07f))
	d.oval(x-3, floor-5, 1.1, .9, rgb(0x6d4433))
	d.oval(x+2.6, floor-4, 1.1, .9, rgb(0x6d4433))
	if bite > 0 {
		d.oval(x-8, floor-8*bite, 1.1, 1, rgb(0xd9a05f))
		d.oval(x+8, floor-11*bite, .9, .8, rgb(0xecc07f))
	}
}
