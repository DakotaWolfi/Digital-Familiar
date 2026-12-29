package front

import (
	"image/color"
	"math"
	"testing"

	"collar.pet/familiar/internal/familiar"
)

func TestScruffFollowsPointerAndSwings(t *testing.T) {
	const size = 100.0
	cursor := spot{500, 300}
	g := newDangle(cursor, spot{.5, .8}, 10)
	if at := g.topLeft(cursor, size, true, 10); at != (spot{450, 220}) {
		t.Fatalf("grip jumped at pickup: %v", at)
	}
	now, low, high := 10.0, 0.0, 0.0
	for range 40 {
		now += .016
		cursor.X += 12
		g.step(cursor, size, now)
		low = min(low, g.angle)
	}
	for range 60 {
		now += .016
		g.step(cursor, size, now)
		high = max(high, g.angle)
	}
	if low > -.1 || high < .05 || low < -.56 || high > .56 {
		t.Fatalf("body should trail and then swing through: %.2f to %.2f", low, high)
	}
	for _, right := range []bool{true, false} {
		at, grip := g.topLeft(cursor, size, right, now), scruffPoint(size, right)
		if math.Abs(at.X+grip.X-cursor.X) > .01 || math.Abs(at.Y+grip.Y-cursor.Y) > .01 {
			t.Fatalf("scruff is not under the pointer: %v", at)
		}
	}
	settled := g
	settled.kicked = now + 1000
	for range 300 {
		now += .016
		settled.step(cursor, size, now)
	}
	if math.Abs(settled.angle) > .01 {
		t.Fatalf("swing never settles: %f", settled.angle)
	}
	wriggle := 0.0
	for range 200 {
		now += .016
		g.step(cursor, size, now)
		wriggle = max(wriggle, math.Abs(g.angle))
	}
	if wriggle < .1 {
		t.Fatal("a familiar held for long should wriggle")
	}
}

func TestStrokingNeedsAttentionAndFades(t *testing.T) {
	var s fondness
	now, told := 0.0, 0
	frame := func(over bool, x float64) {
		now += .033
		if s.feel(over, spot{x, 0}, 80, now+100, .033) {
			told++
		}
	}
	for range 5 {
		frame(true, 0)
	}
	if s.active {
		t.Fatal("a passing pointer is not a stroke")
	}
	for i := range 90 {
		frame(true, float64(i%10)*4)
	}
	if !s.active || told != 1 {
		t.Fatalf("stroking was not noticed once: %v %d", s.active, told)
	}
	for range 60 {
		frame(false, 0)
	}
	if s.active {
		t.Fatal("contentment never faded")
	}
	// A pointer parked for a long time must not pin a familiar in place.
	for range 500 {
		frame(true, 5)
	}
	if s.active {
		t.Fatal("a parked pointer still counts as stroking")
	}
}

func huntScene() (*hunt, *motion, familiar.Resident, world) {
	m := &motion{Pos: spot{100, 700}, FaceRight: true}
	return &hunt{next: 1}, m, familiar.Resident{ID: "hunter", Activity: "standing"}, world{Screens: []area{{0, 0, 1600, 900}}, Size: 80}
}

func TestHuntStalksWigglesAndCatches(t *testing.T) {
	for _, cursor := range []spot{{900, 500}, {20, 200}, {1590, 880}, {140, 30}} {
		h, m, f, w := huntScene()
		stages, caught, frames := map[string]bool{}, 0, 0
		for now := 2.0; now < 40; now += .033 {
			active, got := h.step(m, f, w, quarry{cursor: cursor, size: 80}, now, .033)
			stages[m.Pose] = true
			if got {
				caught++
				if cursor.X >= m.Pos.X && cursor.X < m.Pos.X+80 {
					t.Fatalf("landed on the pointer at %v: %v", cursor, m.Pos)
				}
			}
			if !active && frames > 0 {
				break
			}
			frames++
		}
		if caught != 1 || !stages["stalking"] || !stages["wiggling"] || !stages["pouncing"] {
			t.Fatalf("incomplete hunt for %v: caught %d, %v", cursor, caught, stages)
		}
		if h.stage != "" || h.next < 200 {
			t.Fatalf("hunt did not wind down: %+v", h)
		}
	}
}

func TestHuntMissesAndRespectsLimits(t *testing.T) {
	h, m, f, w := huntScene()
	cursor, caught := spot{700, 500}, false
	for now := 2.0; now < 40; now += .033 {
		if h.stage == "pounce" {
			cursor = spot{1200, 100}
		}
		active, got := h.step(m, f, w, quarry{cursor: cursor, size: 80}, now, .033)
		caught = caught || got
		if !active && now > 3 {
			break
		}
	}
	if caught {
		t.Fatal("caught a pointer that got away")
	}
	for name, change := range map[string]func(*familiar.Resident, *quarry){
		"disabled": func(_ *familiar.Resident, q *quarry) { q.blocked = true },
		"working":  func(f *familiar.Resident, _ *quarry) { f.Scene.Work = "build" },
		"asleep":   func(f *familiar.Resident, _ *quarry) { f.Activity = "sleeping" },
		"visitor":  func(f *familiar.Resident, _ *quarry) { f.Guest = &familiar.GuestIdentity{} },
		"offscreen": func(_ *familiar.Resident, q *quarry) {
			q.cursor = spot{5000, 5000}
		},
	} {
		h, m, f, w := huntScene()
		q := quarry{cursor: spot{700, 500}, size: 80}
		change(&f, &q)
		for now := 2.0; now < 20; now += .1 {
			if active, _ := h.step(m, f, w, q, now, .1); active {
				t.Fatalf("%s familiar went hunting", name)
			}
		}
	}
}

// A paw on the ground carries the body, so it slides back under a familiar
// walking right. Only a lifted paw may travel forward.
func TestPawsPushForward(t *testing.T) {
	for _, action := range []string{"walk", "run", "stalk"} {
		stance := animalArt("wolf").stance()
		const phases = 48
		for paw := range 4 {
			var planted, lifted float32
			for i := range phases {
				at := posedAnimal(animalArt("wolf"), artKey{action: action, phase: i, phases: phases}).paws[paw]
				next := posedAnimal(animalArt("wolf"), artKey{action: action, phase: (i + 1) % phases, phases: phases}).paws[paw]
				if at.y < stance.paws[paw].y-.5 && next.y < stance.paws[paw].y-.5 {
					lifted += next.x - at.x
				} else if at.y == stance.paws[paw].y && next.y == at.y {
					planted += next.x - at.x
				}
			}
			if planted >= 0 || lifted <= 0 {
				t.Fatalf("%s paw %d walks backwards: planted %.1f, lifted %.1f", action, paw, planted, lifted)
			}
		}
	}
}

// Owners pick exact collar and coat colours; both must survive small portraits.
func TestChosenColoursShowOnSmallPortraits(t *testing.T) {
	collar, coat := color.NRGBA{255, 0, 153, 255}, color.NRGBA{18, 75, 175, 255}
	for _, species := range familiar.Species {
		f := familiar.Resident{Species: species, Collar: familiar.Collar{Style: "classic", Tag: "heart", Primary: "#ff0099", Secondary: "#665577", Buckle: "#eac577", Glow: "#66e4db"}}
		for i := range f.Palette {
			f.Palette[i] = "#124baf"
		}
		count := map[color.NRGBA]int{}
		art := illustratedFrame(f, "standing", 0, 1, 64).image
		for y := range 64 {
			for x := range 64 {
				count[art.NRGBAAt(x, y)]++
			}
		}
		if count[collar] < 4 || count[coat] < 40 {
			t.Errorf("%s: %d collar and %d coat pixels keep the chosen colour", species, count[collar], count[coat])
		}
	}
}

// Setting a familiar down leaves the pointer on its fur. That is not a stroke.
func TestLettingGoIsNotStroking(t *testing.T) {
	var s fondness
	at, clock := spot{100, 100}, 1000.0
	feel := func(over bool, seconds float64) (told bool) {
		for range int(seconds / .05) {
			clock += .05
			told = s.feel(over, at, 80, clock, .05) || told
		}
		return told
	}
	s.release(at)
	if feel(true, 6) || s.active {
		t.Fatal("a resting pointer rewarded the drop")
	}
	at.X += 20
	if !feel(true, 3) {
		t.Fatal("stroking after a drop was ignored")
	}
	s.release(at)
	feel(false, .1)
	if feel(true, 3); !s.active {
		t.Fatal("a new visit from the pointer was ignored")
	}
}
