package front

import (
	"collar.pet/familiar/internal/familiar"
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

func TestScreenSampleMonitorDoesNotUsePresentationFallback(t *testing.T) {
	displays := []familiar.DisplayInfo{
		{ID: "primary", Primary: true, X: 0, Y: 0, Width: 1920, Height: 1080, DPI: 96},
		{ID: "left", Device: "display-2", X: -2560, Y: -240, Width: 2560, Height: 1430, DPI: 144},
	}
	cfg := &familiar.DesktopHabitat{Mode: "selected", Displays: []string{"left"}}
	if got := screenSampleMonitor(displays, cfg, "one", image.Pt(-1100, 500)); got != image.Rect(-2560, -240, 0, 1190) {
		t.Fatalf("physical DPI-scaled monitor coordinates changed: %v", got)
	}
	cfg.Displays = []string{"missing"}
	if got := screenSampleMonitor(displays, cfg, "one", image.Pt(500, 500)); !got.Empty() {
		t.Fatalf("captured primary after the selected monitor disconnected: %v", got)
	}
	cfg.Mode = "all"
	cfg.Residents = map[string][]string{"one": {"display-2"}}
	if got := screenSampleMonitor(displays, cfg, "one", image.Pt(500, 500)); !got.Empty() {
		t.Fatal("capture ignored a familiar’s monitor restriction")
	}
}
