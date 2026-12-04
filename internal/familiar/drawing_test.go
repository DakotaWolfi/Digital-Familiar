package familiar

import (
	"encoding/hex"
	"testing"
)

func TestDrawingPrimitivesAndCanvasBounds(t *testing.T) {
	plan := DrawingPlan{Title: "Lines", Description: "I followed the lines.", Subject: "Traces", Palette: []string{"000000", "ff00ff", "010203"},
		Ops: []DrawingOp{
			{Kind: "gradient", Colour: 2, To: 0},
			{Kind: "rectangle", Colour: 1, Points: []int{13, 10, 14, 11}},
			{Kind: "circle", Colour: 1, Points: []int{2, 1, 6, 5}},
			{Kind: "ellipse", Colour: 1, Points: []int{10, 1, 14, 3}},
			{Kind: "polygon", Colour: 2, Points: []int{2, 9, 4, 6, 7, 11}},
			{Kind: "shape", Shape: "diamond", Colour: 2, Points: []int{8, 9, 12, 13}},
			{Kind: "line", Colour: 1, Points: []int{0, 12, 3, 15}},
			{Kind: "pixel", Colour: 2, Points: []int{15, 15}},
		},
	}
	for _, size := range [][2]int{{16, 16}, {32, 32}, {48, 32}, {64, 48}} {
		rgb, err := drawPainting(plan, size[0], size[1])
		require(t, err)
		if len(rgb) != 3*size[0]*size[1] {
			t.Fatal("wrong canvas size")
		}
		check := func(x, y int, want string) {
			index := (y*size[0] + x) * 3
			if got := hex.EncodeToString(rgb[index : index+3]); got != want {
				t.Errorf("%dx%d pixel (%d,%d) = %s, want %s", size[0], size[1], x, y, got, want)
			}
		}
		check(4, 3, "ff00ff")
		check(10, 11, "010203")
		check(15, 15, "010203")
		check(2, 14, "ff00ff")
	}
	for _, raw := range []string{
		`{"title":"A","ops":[]}{}`,
		`{"title":"A","ops":[{"kind":"line","execute":"open file"}]}`,
		"\x00",
	} {
		if _, err := parseDrawingPlan(raw); err == nil {
			t.Fatalf("accepted invalid model response: %q", raw)
		}
	}
	for _, op := range []DrawingOp{
		{Kind: "line", Points: []int{0, 0, 16, 0}},
		{Kind: "line", Points: []int{0, 0, -1, 0}},
		{Kind: "fill", Colour: 3},
		{Kind: "shape", Shape: "unknown", Points: []int{2, 2, 4, 4}},
		{Kind: "circle", Points: []int{2, 2, 4, 5}},
		{Kind: "script"},
	} {
		plan.Ops = []DrawingOp{op}
		if _, err := drawPainting(plan, 16, 16); err == nil {
			t.Errorf("accepted invalid operation: %+v", op)
		}
	}
	plan.Ops = make([]DrawingOp, 25)
	if _, err := drawPainting(plan, 16, 16); err == nil {
		t.Fatal("accepted too many primitives")
	}
}
