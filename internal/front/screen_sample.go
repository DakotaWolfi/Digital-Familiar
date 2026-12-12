package front

import (
	"image"
	"slices"

	"collar.pet/familiar/internal/familiar"
)

func screenSampleMonitor(displays []familiar.DisplayInfo, cfg *familiar.DesktopHabitat, resident string, at image.Point) image.Rectangle {
	for _, d := range displays {
		allowed := cfg == nil || d.Primary
		if cfg != nil {
			switch cfg.Mode {
			case "all":
				allowed = true
			case "selected", "multiple":
				allowed = screenAllowed(cfg.Displays, d)
			case "pen":
				allowed = false
			}
			if ids := cfg.Residents[resident]; len(ids) != 0 {
				allowed = allowed && screenAllowed(ids, d)
			}
		}
		box := image.Rect(d.X, d.Y, d.X+d.Width, d.Y+d.Height)
		if allowed && at.In(box) {
			return box
		}
	}
	return image.Rectangle{}
}

func screenAllowed(ids []string, d familiar.DisplayInfo) bool {
	return slices.Contains(ids, d.ID) || d.Device != "" && slices.Contains(ids, d.Device)
}

// screenSampleRegions searches the current physical monitor around the
// familiar. A whole patch must fit inside it and outside Familiar windows.
func screenSampleRegions(at image.Point, display image.Rectangle, excluded []image.Rectangle) []image.Rectangle {
	if display.Dx() < 8 || display.Dy() < 8 || !at.In(display) {
		return nil
	}
	var regions []image.Rectangle
	for _, offset := range []image.Point{
		{X: 52}, {X: -52}, {Y: 52}, {Y: -52}, {X: 84, Y: 68}, {X: -84, Y: 68}, {X: 84, Y: -68}, {X: -84, Y: -68},
	} {
		x := min(max(display.Min.X, at.X+offset.X-4), display.Max.X-8)
		y := min(max(display.Min.Y, at.Y+offset.Y-4), display.Max.Y-8)
		box := image.Rect(x, y, x+8, y+8)
		clear := true
		for _, other := range excluded {
			if box.Overlaps(other) {
				clear = false
				break
			}
		}
		if clear {
			regions = append(regions, box)
		}
	}
	return regions
}

func desktopScale(percent int) int {
	if percent < 50 || percent > 200 {
		return 100
	}
	return percent
}
