package front

import (
	"image"
	"image/color"
	"time"

	"collar.pet/familiar/internal/familiar"
)

func artMotion(f familiar.Resident, m motion, mode string, reduced bool) artFrame {
	size, phases, interval := 64, 4, 125*time.Millisecond
	if mode == "full" {
		size, phases, interval = 128, 10, 52*time.Millisecond
	}
	state := m.Pose
	switch {
	case m.WasMoving && f.Scene.Carry != nil:
		state = "carrying object"
	case !m.WasMoving && (state == "playing" || state == "thinking" || state == "standing"):
		switch animalAction(f.Activity) {
		case "work", "collect", "gift", "greet":
			state = f.Activity
		}
	}
	// The native position and elapsed phase are already owned by the desktop
	// motion model. Illustrated frames never choose a target or change state.
	duration := interval.Seconds()
	if animalAction(state) == "idle" || animalAction(state) == "sleep" || animalAction(state) == "rest" {
		duration *= 4
	}
	frame := 0
	if !reduced {
		frame = int(max(0, m.ArtTime-m.Since)/duration) % phases
	}
	return illustratedFrame(f, state, frame, phases, size)
}

func (f artFrame) at(x, y, size int, right bool) color.NRGBA {
	if size <= 0 || x < 0 || y < 0 || x >= size || y >= size {
		return color.NRGBA{}
	}
	if !right {
		x = size - 1 - x
	}
	w := f.image.Bounds().Dx()
	return f.image.NRGBAAt(x*w/size, y*w/size)
}

func uploadedPixel(b []byte, c color.NRGBA) {
	a := uint16(c.A)
	b[0] = uint8(uint16(c.B) * a / 255)
	b[1] = uint8(uint16(c.G) * a / 255)
	b[2] = uint8(uint16(c.R) * a / 255)
	b[3] = c.A
}

func objectFrame(t familiar.Toy) artFrame {
	if t.Kind == "pixel" || t.Pixels != "" || len(t.PaintPNG) != 0 {
		if img := fragmentImage(t); img != nil {
			return artFrame{image: img}
		}
	}
	return artFrame{image: illustratedObject(t)}
}

func artworkFPS(mode string, configured int) int {
	switch mode {
	case "eco":
		return min(8, configured)
	case "full":
		return min(24, configured)
	default:
		return configured
	}
}

func artMouth(frame artFrame, size int, right bool) image.Point {
	x, y := frame.mouth.x, frame.mouth.y
	if !right {
		x = 128 - x
	}
	return image.Pt(int(x*float32(size)/128), int(y*float32(size)/128))
}
