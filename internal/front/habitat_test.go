package front

import (
	"collar.pet/familiar/internal/familiar"
	"slices"
	"testing"
)

func TestHabitatPrimaryRestrictionsDisconnectedAndMixedDPI(t *testing.T) {
	displays := []familiar.DisplayInfo{
		{ID: "primary", Width: 1000, Height: 680, DPI: 96, Primary: true},
		{ID: "left", X: -1300, Y: -350, Width: 1300, Height: 1300, DPI: 144},
		{ID: "right", X: 1000, Y: 310, Width: 1500, Height: 840, DPI: 120},
		{ID: "above", X: 200, Y: -830, Width: 780, Height: 830, DPI: 192},
		{ID: "below", X: 175, Y: 680, Width: 800, Height: 550, DPI: 96},
		{ID: "disconnected", X: -3000, Y: -2100, Width: 850, Height: 580, DPI: 96},
	}
	cfg := &familiar.DesktopHabitat{Mode: "primary"}
	_, names := habitatScreens(displays, cfg, "a")
	if !slices.Equal(names, []string{"primary"}) {
		t.Fatal(names)
	}
	cfg = &familiar.DesktopHabitat{Mode: "multiple", Displays: []string{"primary", "above", "left"}, Residents: map[string][]string{"a": {"left"}}}
	_, names = habitatScreens(displays, cfg, "a")
	if !slices.Equal(names, []string{"left"}) {
		t.Fatal(names)
	}
	_, names = habitatScreens(append(displays[:1:1], displays[2:]...), cfg, "a")
	if !slices.Equal(names, []string{"primary"}) {
		t.Fatal(names)
	}

	screens, names := habitatScreens(displays, nil, "a")
	for _, name := range []string{"left", "right", "above", "below", "disconnected"} {
		t.Run(name, func(t *testing.T) {
			w := world{Screens: screens, DisplayNames: names, Size: 80}
			m := motion{Pos: spot{470, 300}, FaceRight: true}
			f := familiar.Resident{Activity: "exploring", Scene: familiar.Scene{HasTarget: true, TargetDisplay: name, X: 500, Y: 500}}
			transitions := 0
			for step := range 1000 {
				i := m.Monitor
				before := m.Pos
				m.step(f, w, 10+float64(step)*.1, .1)
				if !hitSafe(m, w) || distance(before, m.Pos) > w.Size+13 {
					t.Fatal(step, m)
				}
				if i != m.Monitor {
					transitions++
					w.Size = float64(80 * displays[m.Monitor].DPI / 96)
				}
			}
			want := name
			wantTransitions := 1
			if name == "disconnected" {
				want = "primary"
				wantTransitions = 0
			}
			if m.Display != want || transitions != wantTransitions {
				t.Fatal(m.Display, transitions, want)
			}
			// The only remaining monitor is now primary. Reconcile once and stay in its work area.
			w.Screens, w.DisplayNames = w.Screens[:1], names[:1]
			for step := range 20 {
				m.step(f, w, 200+float64(step)*.1, .1)
				if !hitSafe(m, w) || m.Display != "primary" {
					t.Fatal(m)
				}
			}
		})
	}
}

func TestSocialMotionDoesNotSwapDesktopCorners(t *testing.T) {
	w := world{Screens: []area{{0, 0, 900, 600}, {-1100, -100, 0, 850}}, DisplayNames: []string{"primary", "left"}, Others: map[string]spot{}, Size: 80}
	a, b := motion{Pos: spot{820, 520}}, motion{Pos: spot{-1100, 770}, Monitor: 1}
	f, g := familiar.Resident{ID: "a", Activity: "approaching", Scene: familiar.Scene{Partner: "b", Session: "same"}}, familiar.Resident{ID: "b", Activity: "approaching", Scene: familiar.Scene{Partner: "a", Session: "same"}}
	A, B := a.Pos, b.Pos
	for i := range 180 {
		w.Others["a"], w.Others["b"] = a.Pos, b.Pos
		a.step(f, w, 5+float64(i)*.1, .1)
		b.step(g, w, 5+float64(i)*.1, .1)
	}
	if a.Pos != A || b.Pos != B {
		t.Fatal(a, b)
	}
	f.Activity = "settling"
	f.Scene = familiar.Scene{Location: "next monitor"}
	for i := range 1000 {
		a.step(f, w, 30+float64(i)*.1, .1)
		if !hitSafe(a, w) {
			t.Fatal(a)
		}
	}
	if a.Display != "left" {
		t.Fatal(a)
	}
}

func TestHouseExitAndCollarAlignmentAllFrames(t *testing.T) {
	w := world{Screens: []area{{0, 0, 900, 650}, {-900, 0, 0, 650}}, DisplayNames: []string{"primary", "left"}, Size: 80}
	m := motion{Pos: spot{900, 650}}
	r := familiar.Resident{Activity: "sitting", Scene: familiar.Scene{Exit: &familiar.ExteriorExit{ID: "exit", House: "den", Display: "left", HouseX: 800, HouseY: 680, X: 910, Y: 680}}}
	m.step(r, w, 10, .1)
	if m.Display != "left" || m.Pose != "arriving" || m.Pos != w.Screens[1].point(910, 680, 80) {
		t.Fatal(m)
	}
	m.step(r, w, 12, .1)
	if m.Pose != "sitting" {
		t.Fatal(m)
	}
	prefs := familiar.Collar{Style: "cyber", Primary: "#010203", Secondary: "#040506", Buckle: "#070809", Tag: "heart", Glow: "#f3e200"}
	paint := makeCollar(prefs)
	for _, kind := range []string{"wolf", "cat", "fox", "dragon"} {
		for name, def := range poses.States {
			for n := range def.Frames {
				changed := 0
				for y := range 32 {
					for x := range 32 {
						base := animalPixel(n*32+x, def.Row*32+y, familiar.Palette{}, "", kind)
						pixel := paint.apply(base, def, n, x, y, kind)
						if pixel.A != base.A {
							t.Fatal("collar changed hit mask", kind, name, x, y)
						}
						if pixel != base {
							changed++
						}
					}
				}
				if changed < 4 {
					t.Fatal("collar missing at neck", kind, name, n, changed)
				}
			}
		}
	}
}
