package familiar

import (
	"bytes"
	"context"
	"reflect"
	"testing"
)

func TestConnectionsSquarePaintingRoundTrip(t *testing.T) {
	f := Familiar{ID: "artist"}
	titles := map[string]bool{}
	for _, size := range []int{64, 128, 256, 512, 1024} {
		for _, token := range []string{"river", "trees", "sky"} {
			plan := fallbackDrawing(&Durable{}, f, f.life(), PaintingDraft{Width: size, Height: size, Token: token})
			titles[plan.Title] = true
			raw, err := drawPainting(plan, size, size)
			require(t, err)
			pack, err := paintingPNG(raw, size, size)
			require(t, err)
			art := Toy{Kind: "painting", PixelSize: size, PixelHeight: size, PaintPNG: pack, PixelSource: "original painting"}
			actual, err := paintingRGB(art)
			require(t, err)
			if !bytes.Equal(actual, raw) {
				t.Fatal(size, "pixels changed")
			}
			budget := Pigment{12000, 24000, 48000}
			spent := fitPaintingCoverage(raw, budget, 64)
			art.PaintInvestment = &spent
			investment, err := paintingInvestment(art)
			require(t, err)
			if investment != spent {
				t.Fatal("investment changed")
			}
			for ch, n := range spent {
				if n > budget[ch] {
					t.Fatal("budget exceeded")
				}
			}
		}
	}
	if len(titles) < 3 {
		t.Fatal("procedural paintings repeated titles")
	}
}

func TestConnectionsPreviewDoesNotPersist(t *testing.T) {
	h := steppedMachine(t, "Preview fixture", "desktop")
	f := born(t, h, "Painter")
	var before Durable
	h.DB.view(func(d *Durable) { before = copyState(*d) })
	v, err := h.artPreview(context.Background(), Command{ID: f.ID, Value: "procedural", X: 1024, Y: 32, Name: "8899bb"})
	require(t, err)
	if v.Artwork.PixelSize != 1024 || len(v.Artwork.PaintPNG) == 0 {
		t.Fatal("no full-resolution preview")
	}
	h.DB.view(func(d *Durable) {
		if !reflect.DeepEqual(before, *d) {
			t.Fatal("preview modified durable state")
		}
	})
}
