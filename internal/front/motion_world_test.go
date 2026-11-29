package front

import (
	"collar.pet/familiar/internal/familiar"
	"encoding/json"
	"testing"
)

func TestStableCornerAndDisplayResize(t *testing.T) {
	a := area{0, 0, 600, 480}
	w := world{Screens: []area{a}, Size: 80, Rate: 1, Others: map[string]spot{}}
	f := familiar.Resident{ID: "puppy", Activity: "settling", Scene: familiar.Scene{HasTarget: true, X: 1000, Y: 1000, Work: "route"}}
	m := motion{Pos: spot{480, 370}, FaceRight: true}
	for i := 0; i < 400; i++ {
		m.step(f, w, 1+float64(i)*.03, .03)
	}
	p, turn := m.Pos, m.FaceRight
	if distance(p, spot{520, 400}) > 8 || !m.Arrived {
		t.Fatal("did not settle at corner", m)
	}
	for i := 0; i < 100; i++ {
		// Thousands-to-pixels rounding around the arrival tolerance cannot turn it.
		f.Scene.X = 1000 - i%5
		m.step(f, w, 14+float64(i)*.03, .03)
		if m.Pos != p || m.FaceRight != turn {
			t.Fatal("corner oscillation", m)
		}
	}
	w.Screens = []area{{-420, 15, -50, 300}}
	m.step(f, w, 18, .05)
	if !hitSafe(m, w) {
		t.Fatal("position outside changed monitor", m)
	}
}
func TestBlockedIntentWaitsBeforeReplanning(t *testing.T) {
	a := area{0, 0, 640, 480}
	m := motion{Pos: spot{20, 25}}
	m.aim(a, spot{620, 450}, 80, 1)
	// A frozen viewport or blocked path produces no progress.
	if m.travel(a, 80, 4, .04, 0) || !m.Arrived {
		t.Fatal("stuck movement was not stopped")
	}
	old := m.Target
	m.aim(a, spot{120, 90}, 80, 4.5)
	if m.Target != old {
		t.Fatal("replanned in cooldown")
	}
	m.aim(a, spot{120, 90}, 80, 6.5)
	if m.Target == old || m.Arrived {
		t.Fatal("cannot recover with reachable waypoint")
	}
}
func TestPenPersistenceAndGeometry(t *testing.T) {
	input := presentation{Mode: "pen", Pen: [4]int{2025, 150, 500, 330}, QuietUntil: 120, HiddenFamiliars: map[string]bool{"resident": true}}
	b, e := json.Marshal(input)
	if e != nil {
		t.Fatal(e)
	}
	var out presentation
	if e = json.Unmarshal(b, &out); e != nil {
		t.Fatal(e)
	}
	if out.mode(100, true, false) != "quiet" || out.mode(200, true, false) != "pen" || !out.HiddenFamiliars["resident"] {
		t.Fatal(out)
	}
	screen := area{0, 0, 800, 480}
	pen := penBounds(screen, out.Pen)
	if pen != (area{300, 150, 800, 480}) {
		t.Fatal(pen)
	}
	w := world{Screens: []area{pen}, Size: 72, Rate: 1, Toys: []familiar.Toy{{ID: "a", X: 1000, Y: 1000}, {ID: "b", X: 1000, Y: 1000}}}
	f := familiar.Resident{ID: "resident", Activity: "playing", Scene: familiar.Scene{Toy: "a"}}
	m := motion{Pos: spot{-60, -50}}
	for i := 0; i < 300; i++ {
		f.Scene.Toy = []string{"a", "b"}[(i/50)%2]
		m.step(f, w, 1+float64(i)*.08, .08)
		if !hitSafe(m, w) {
			t.Fatal("overlap or activity transition moved outside pen", m)
		}
	}
}
