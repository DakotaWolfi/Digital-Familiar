package front

import (
	"image"
	"testing"
)

func TestScreenSamplesStayInsideNegativeMonitorAndAvoidOverlay(t *testing.T) {
	display := image.Rect(-2560, -1080, 0, 360)
	at := image.Pt(-18, -1062)
	excluded := []image.Rectangle{image.Rect(-112, -1080, -55, -1010)}
	regions := screenSampleRegions(at, display, excluded)
	if len(regions) == 0 || len(regions) >= 8 {
		t.Fatalf("expected some, but not all, candidates: %v", regions)
	}
	for _, patch := range regions {
		if !patch.In(display) || patch.Overlaps(excluded[0]) || patch.Size() != image.Pt(8, 8) {
			t.Fatalf("invalid physical screen patch: %v", patch)
		}
	}
	if got := screenSampleRegions(image.Pt(30, 0), display, nil); len(got) != 0 {
		t.Fatalf("sample crossed to a restricted monitor: %v", got)
	}
}
