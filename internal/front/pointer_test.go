package front

import (
	"testing"

	"collar.pet/familiar/internal/familiar"
)

func TestPointerThresholdAndDisplayGeometry(t *testing.T) {
	g := newPointer(spot{110, 120}, spot{90, 80}, 80, 8)
	if g.move(spot{115, 125}) {
		t.Fatal("small motion became a drag")
	}
	if !g.move(spot{118, 120}) || !g.move(spot{110, 120}) {
		t.Fatal("drag was not latched after crossing threshold")
	}
	if p := g.topLeft(spot{110, 120}, 160); p != (spot{70, 40}) {
		t.Fatal("DPI change lost the cursor anchor", p)
	}
	monitors := []area{{0, 0, 800, 600}, {-900, -100, -100, 620}}
	if viewportFor(monitors, spot{-450, 300}) != 1 || viewportFor(monitors, spot{-95, 300}) != 1 {
		t.Fatal("negative coordinates or display gap")
	}
	a := area{600, 30, 980, 300}
	p := a.clamp(g.topLeft(spot{1200, 510}, 80), 80)
	x, y := a.normalized(p, 80)
	if x != 1000 || y != 1000 || a.point(x, y, 80) != p {
		t.Fatal("drop escaped the pen", p)
	}
}

func TestLandingClearsStaleNavigation(t *testing.T) {
	f := familiar.Resident{ID: "resident", Activity: "settling", Scene: familiar.Scene{Location: "corner"}}
	w := world{Screens: []area{{0, 0, 1000, 800}, {-400, 0, 0, 420}}, DisplayNames: []string{"primary", "other"}, Size: 80, Rate: 1}
	m := motion{Monitor: 1, Pos: spot{-160, 340}}
	at := spot{-375, 40}
	m.putDown(at, f, 10)
	m.step(f, w, 10.3, .15)
	if m.Pose != "landing" || m.Pos != at {
		t.Fatal("autonomous movement interrupted the landing", m)
	}
	m.step(f, w, 12, .15)
	if m.Pos != at {
		t.Fatal("resumed an obsolete corner target", m)
	}
	f.Activity = "collecting"
	f.Scene = familiar.Scene{HasTarget: true, TargetDisplay: "other", X: 500, Y: 100}
	m.step(f, w, 13, .15)
	if m.Pos == at || m.Monitor != 1 || m.Target != w.Screens[1].point(500, 100, 80) {
		t.Fatal("new work did not resume", m)
	}
}

func TestHeldArtworkPreservesSilhouettesAndExpressions(t *testing.T) {
	for _, state := range []string{"held", "held cautious", "held sleepy", "landing"} {
		a, ok := poses.States[state]
		if !ok || a.Frames < 4 {
			t.Fatal("missing animation", state)
		}
		different := false
		for y := 0; y < poses.Size; y++ {
			for x := 0; x < poses.Size; x++ {
				if hit(state, 0, x, y, poses.Size, true) != hit(state, 1, x, y, poses.Size, true) {
					different = true
				}
			}
		}
		if !different {
			t.Fatal("motion lacks distinct silhouette", state)
		}
	}
	if heldPose(familiar.Resident{Personality: "quiet"}) != "held cautious" ||
		heldPose(familiar.Resident{Activity: "sleeping"}) != "held sleepy" {
		t.Fatal("missing personality or wake expression")
	}
}

func TestSpeciesArtworkIncludesDiggingEatingAndPickup(t *testing.T) {
	for _, name := range []string{"cat", "fox", "dragon"} {
		for _, pose := range []string{"digging", "eating", "held", "sleeping", "playing"} {
			state := poses.States[pose]
			var opaque, originalDifferences int
			m := motion{Pose: pose, Frame: 1, FaceRight: true}
			for y := 0; y < 32; y++ {
				for x := 0; x < 32; x++ {
					if m.opaqueSpecies(x, y, 32, name) {
						opaque++
					}
					if animalPixel(32+x, state.Row*32+y, familiar.Palette{}, "", name) != wolfPixel(32+x, state.Row*32+y, familiar.Palette{}, "") {
						originalDifferences++
					}
				}
			}
			if opaque < 30 || originalDifferences < 30 {
				t.Fatalf("%s %s: %d visible pixels, %d differences", name, pose, opaque, originalDifferences)
			}
		}
	}
}
