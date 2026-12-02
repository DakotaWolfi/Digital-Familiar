package front

import (
	"collar.pet/familiar/internal/familiar"
	"image"
	"math"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestIndependentActivityAndFrameBounds(t *testing.T) {
	w := world{Screens: []area{{-800, 0, 0, 460}, {0, -120, 1200, 760}}, Others: map[string]spot{}, Size: 80, Rate: 1}
	resting := familiar.Resident{ID: "sleep", Activity: "sleeping"}
	playing := familiar.Resident{ID: "walk", Activity: "running", Personality: "energetic"}
	a := motion{Pos: spot{-600, 312}}
	b := motion{Pos: spot{140, 200}, Monitor: 1}
	start := a.Pos
	old := b.Pos
	for i := 0; i < 500; i++ {
		a.step(resting, w, float64(i)/30, 1.0/30)
		b.step(playing, w, float64(i)/30, 1.0/30)
		if !hitSafe(b, w) {
			t.Fatal(b)
		}
	}
	if a.Pos != start || b.Pos == old || a.Pose != "sleeping" {
		t.Fatal("incorrect activity movement", a, b)
	}
	resting.Activity = "recalling a memory"
	a.step(resting, w, 20, .1)
	if a.Pos != start || a.Pose != "recalling a memory" {
		t.Fatal(a)
	}
	w.Cursor = &spot{1180, 740}
	resting.Activity = "following"
	for i := range 700 {
		a.step(resting, w, 21+float64(i)*.1, .1)
	}
	if a.Monitor != 1 || !hitSafe(a, w) {
		t.Fatal(a)
	}
	a.Pos = spot{1500, 1000}
	a.step(resting, w, 92, .1)
	if !hitSafe(a, w) {
		t.Fatal("monitor removal or resizing escaped boundaries")
	}
}
func hitSafe(m motion, w world) bool {
	return m.Pos == w.Screens[m.Monitor].clamp(m.Pos, w.Size) && !math.IsNaN(m.Pos.X)
}
func TestPoseMasksAndMeasuredWrap(t *testing.T) {
	for name, def := range poses.States {
		var solid, clear bool
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				on := hit(name, 1, x, y, 32, true)
				solid = solid || on
				clear = clear || !on
				if on != hit(name, 1, 31-x, y, 32, false) {
					t.Fatal("mirror", name)
				}
			}
		}
		if !solid || !clear || def.MS < 1 || def.Frames < 2 {
			t.Fatal(name)
		}
	}
	for _, s := range []string{"Ich erinnere mich an den Taschencomputer und unsere Entdeckungsreise.", "Resting in the corner near my favourite cushion."} {
		lines := wrapText(s, 12, utf8.RuneCountInString)
		for _, line := range lines {
			if utf8.RuneCountInString(line) > 12 {
				t.Fatal(line)
			}
		}
		if strings.ReplaceAll(strings.Join(lines, ""), " ", "") != strings.ReplaceAll(s, " ", "") {
			t.Fatal("lost characters")
		}
	}
}
func TestPairedMovementSeparates(t *testing.T) {
	a := familiar.Resident{ID: "a", Activity: "playing", Scene: familiar.Scene{Partner: "b", Session: "t"}}
	b := a
	b.ID = "b"
	b.Scene.Partner = "a"
	x, y := motion{Pos: spot{210, 350}}, motion{Pos: spot{210, 350}}
	w := world{Screens: []area{{0, 0, 800, 460}}, Size: 72, Rate: 1}
	for i := 0; i < 350; i++ {
		w.Others = map[string]spot{"a": x.Pos, "b": y.Pos}
		x.step(a, w, float64(i)/30, 1.0/30)
		y.step(b, w, float64(i)/30, 1.0/30)
	}
	if x.Pos == y.Pos || !hitSafe(x, w) || !hitSafe(y, w) {
		t.Fatal(x, y)
	}
}
func TestPostureTransitionPreservesStationaryHitRegion(t *testing.T) {
	w := world{Screens: []area{{0, 0, 640, 480}}, Size: 64, Rate: 1}
	f := familiar.Resident{ID: "wolf", Activity: "standing"}
	m := motion{Pos: spot{50, 70}, FaceRight: true}
	m.step(f, w, 1, .05)
	f.Activity = "sleeping"
	f.Scene = familiar.Scene{Partner: "friend", Session: "old"}
	w.Others = map[string]spot{"friend": {500, 300}}
	m.step(f, w, 2, .05)
	m.step(f, w, 2.09, .09)
	if m.Previous != "standing" || m.Mix < 1 || m.Mix > 15 || m.Pos != (spot{50, 70}) {
		t.Fatal("invalid transition", m)
	}
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			v, n := m.source(x, y)
			_, _, _, a := sheet.At(n*32+x, v.Row*32+y).RGBA()
			if m.opaque(x, y, 32) != (a != 0) {
				t.Fatal("render and input disagree")
			}
		}
	}
	m.step(f, w, 2.3, .1)
	if m.Previous != "" || m.Pose != "sleeping" || m.Pos != (spot{50, 70}) {
		t.Fatal(m)
	}
}

func TestHeadFirstLocomotionAndMirroredMouth(t *testing.T) {
	for _, species := range []string{"wolf", "fox", "cat", "dragon"} {
		m := motion{Pose: "walking", FaceRight: true}
		head, tail := 0, 0
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				if !m.opaqueSpecies(x, y, 32, species) {
					continue
				}
				if x < 6 {
					tail++
				}
				if x > 23 && y < 22 {
					head++
				}
			}
		}
		if tail == 0 || head <= tail {
			t.Fatal(species, "profile should place the head ahead of the narrower tail", head, tail)
		}
		x, y := m.anchor("mouth")
		m.FaceRight = false
		mx, my := m.anchor("mouth")
		if x < 23 || x+mx != 31 || y != my {
			t.Fatal(species, x, y, mx, my)
		}
	}
	a := area{0, 0, 900, 500}
	m := motion{Pos: spot{260, 200}, FaceRight: false}
	m.aim(a, spot{720, 200}, 80, 10)
	if !m.travel(a, 80, 10.1, .1, 42) || !m.FaceRight {
		t.Fatal(m)
	}
	m.Deadline = 0
	m.aim(a, spot{80, 200}, 80, 11)
	if !m.travel(a, 80, 11.1, .1, 42) || m.FaceRight {
		t.Fatal(m)
	}
}

func TestVisitorRendezvousKeepsVisibleContact(t *testing.T) {
	w := world{Screens: []area{{0, 0, 640, 480}}, Size: 64, Rate: 1}
	guest := familiar.Resident{ID: "guest", Activity: "approaching", Scene: familiar.Scene{X: 640, Y: 800, HasTarget: true, Rendezvous: true, Session: "visit-1", Partner: "resident"}}
	resident := familiar.Resident{ID: "resident", Activity: "approaching", Scene: familiar.Scene{X: 750, Y: 800, HasTarget: true, Rendezvous: true, Session: "visit-1", Partner: "guest"}}
	a, b := motion{Pos: spot{24, 80}}, motion{Pos: spot{550, 340}}
	for i := range 850 {
		if i == 520 {
			guest.Activity, resident.Activity = "playing", "playing"
		}
		w.Others = map[string]spot{"guest": a.Pos, "resident": b.Pos}
		a.step(guest, w, float64(i)/30, 1./30)
		b.step(resident, w, float64(i)/30, 1./30)
	}
	if distance(a.Pos, b.Pos) < 48 || distance(a.Pos, b.Pos) > 80 || !hitSafe(a, w) || !hitSafe(b, w) || a.Pose != "playing" || b.Pose != "playing" {
		t.Fatal(a, b)
	}
}

func TestCaptionPlacementStaysVisibleWithoutOverlap(t *testing.T) {
	bounds := image.Rect(-640, 0, 0, 480)
	want := image.Rect(-100, 449, 130, 472)
	first, ok := placeCaption(bounds, want, nil)
	if !ok || !first.In(bounds) {
		t.Fatal(first)
	}
	second, ok := placeCaption(bounds, want, []image.Rectangle{first})
	if !ok || !second.In(bounds) || second.Overlaps(first) {
		t.Fatal(first, second)
	}
	if _, ok := placeCaption(bounds, want, []image.Rectangle{bounds}); ok {
		t.Fatal("caption should be skipped when no position fits")
	}
}
