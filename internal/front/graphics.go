package front

import (
	"image"
	"image/color"
	"time"

	"collar.pet/familiar/internal/familiar"
)

func artMotion(f familiar.Resident, m motion, mode string, reduced bool) artFrame {
	return artMotionAt(f, m, mode, reduced, 0, 0)
}

// artMotionAt can draw at the exact desktop cell size, which avoids resampling
// the finished sprite, and can swing a carried familiar around its scruff.
func artMotionAt(f familiar.Resident, m motion, mode string, reduced bool, native, swing int) artFrame {
	size, phases, interval := 64, 4, 125*time.Millisecond
	if mode == "full" {
		size, phases, interval = 128, 14, 42*time.Millisecond
		if native > 0 {
			size = min(native, 256)
		}
	} else if native > 96 {
		size = 128 // Enlarged eco artwork stays readable.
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
	if animalAction(state) == "idle" || animalAction(state) == "sleep" || animalAction(state) == "rest" || animalAction(state) == "purr" || animalAction(state) == "sit" {
		duration *= 4
	}
	frame := 0
	if !reduced {
		frame = int(max(0, m.ArtTime-m.ArtSince)/duration) % phases
	}
	if animalAction(state) != "held" {
		swing = 0
	}
	return swungFrame(f, state, frame, phases, size, swing)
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

// overlayPixel draws over an uploaded, premultiplied BGRA pixel.
func overlayPixel(b []byte, c color.NRGBA) {
	a := uint16(c.A)
	for i, v := range [...]uint8{c.B, c.G, c.R, 255} {
		b[i] = uint8((uint16(v)*a + uint16(b[i])*(255-a)) / 255)
	}
}

func strokedPose(f familiar.Resident) string {
	switch animalAction(f.Activity) {
	case "sleep", "rest":
		return poseOf(f.Activity, "")
	}
	return "being petted"
}

func objectFrame(t familiar.Toy) artFrame {
	if t.Kind == "pixel" || t.Pixels != "" {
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
		return min(30, configured)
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
