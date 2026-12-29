package front

import (
	"bytes"
	"collar.pet/familiar/internal/familiar"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"strings"
	"unicode"
)

type pose struct {
	Row, Frames, MS int
	Fallback        string
	Anchors         []map[string][2]int
}
type library struct {
	Size    int
	States  map[string]pose
	Aliases map[string]string
}

var poses library
var sheet image.Image

func init() {
	b, e := assets.ReadFile("assets/animations.json")
	if e != nil {
		panic(e)
	}
	if e = json.Unmarshal(b, &poses); e != nil {
		panic(e)
	}
	// Hunting poses reuse the closest classic sprites.
	for name, sprite := range map[string]string{"stalking": "slow walking", "wiggling": "play bow"} {
		poses.Aliases[name] = sprite
	}
	b, e = assets.ReadFile("assets/wolves.png")
	if e != nil {
		panic(e)
	}
	sheet, e = png.Decode(bytes.NewReader(b))
	if e != nil {
		panic(e)
	}
}
func poseOf(act, mood string) string {
	if (act == "standing" || act == "idle") && (mood == "happy" || mood == "excited" || mood == "curious" || mood == "confused") {
		return mood
	}
	switch act {
	case "collecting", "carrying":
		return "walking"
	case "inspecting object":
		return "thinking"
	case "building":
		return "playing"
	}
	if v := poses.Aliases[act]; v != "" {
		return v
	}
	if _, ok := poses.States[act]; ok {
		return act
	}
	if _, ok := poses.States[mood]; ok {
		return mood
	}
	return "standing"
}

type spot struct{ X, Y float64 }
type area struct{ Left, Top, Right, Bottom float64 }

func (a area) clamp(p spot, size float64) spot {
	return spot{max(a.Left, min(p.X, a.Right-size)), max(a.Top, min(p.Y, a.Bottom-size))}
}

type motion struct {
	Pos, Target                        spot
	Monitor, Frame                     int
	Display, ExitSeen                  string
	ExitUntil                          float64
	Destination                        int
	Pose, Activity                     string
	Previous                           string
	PreviousFrame, Mix                 int
	Since, Next, ArtTime               float64
	ArtSince, ArtBeforeSince           float64
	ArtBefore                          string
	FaceRight                          bool
	GaitScale                          float64
	WasMoving                          bool
	Serial                             uint32
	Intent                             string
	Bounds                             area
	Replan, Deadline, Progress, Turned float64
	LastProgress                       spot
	Arrived                            bool
	PlacedIntent                       string
	SettleUntil                        float64
}

func (m *motion) random(id string) float64 {
	if m.Serial == 0 {
		m.Serial = 2166136261
		for _, v := range id {
			m.Serial = (m.Serial ^ uint32(v)) * 16777619
		}
	}
	m.Serial = 1664525*m.Serial + 1013904223
	return float64(m.Serial) / 4294967296
}

type world struct {
	Screens      []area
	DisplayNames []string
	Others       map[string]spot
	Cursor       *spot
	Toys         []familiar.Toy
	Size, Rate   float64
}

func (a area) point(x, y int, size float64) spot {
	return a.clamp(spot{a.Left + float64(x)*max(0, a.Right-a.Left-size)/1000,
		a.Top + float64(y)*max(0, a.Bottom-a.Top-size)/1000}, size)
}

func distance(a, b spot) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

func (m *motion) aim(a area, p spot, size, now float64) {
	p = a.clamp(p, size)
	if m.Deadline != 0 && (now < m.Replan || distance(m.Target, p) < max(14, size*.24)) {
		return
	}
	m.Target = p
	m.Replan = now + .8
	m.Deadline = now + max(9, distance(m.Pos, p)/15+8)
	m.LastProgress = m.Pos
	m.Progress = now
	m.Arrived = false
}

func (m *motion) travel(a area, size, now, dt, speed float64) bool {
	if m.Deadline == 0 || m.Arrived {
		return false
	}
	if distance(m.Pos, m.LastProgress) > 3 {
		m.LastProgress = m.Pos
		m.Progress = now
	}
	dx, dy := m.Target.X-m.Pos.X, m.Target.Y-m.Pos.Y
	d := math.Hypot(dx, dy)
	if d <= max(4, size*.09) {
		m.Arrived = true
		return false
	}
	if now > m.Deadline || now-m.Progress > 2.4 {
		m.Arrived = true
		m.Replan = now + 2
		m.Next = max(m.Next, m.Replan)
		return false
	}
	step := min(d, dt*speed*min(1, .45+d/32))
	m.Pos = a.clamp(spot{m.Pos.X + dx/d*step, m.Pos.Y + dy/d*step}, size)
	if math.Abs(dx) > max(9, size*.14) && now >= m.Turned && m.FaceRight != (dx > 0) {
		m.FaceRight = dx > 0
		m.Turned = now + .52
	}
	return true
}

func movementIntent(f familiar.Resident) string {
	return f.Activity + "|" + f.Scene.Toy + "|" + f.Scene.Partner + "|" + f.Scene.Session + "|" + f.Scene.Location + "|" + f.Scene.Work
}
func (m *motion) putDown(at spot, f familiar.Resident, now float64) {
	m.Pos, m.Target = at, at
	m.Deadline, m.Replan, m.Next = 0, 0, 0
	m.Arrived = false
	m.PlacedIntent = movementIntent(f)
	m.Intent = m.PlacedIntent
	m.SettleUntil = now + .85
	m.setPose("landing", now)
}
func (m *motion) setPose(state string, now float64) {
	m.ArtTime = now
	if m.Pose != state {
		// Related poses share one drawing, so its stride continues unbroken.
		if m.ArtSince == 0 || animalAction(m.Pose) != animalAction(state) {
			m.ArtBefore, m.ArtBeforeSince, m.ArtSince = m.Pose, m.ArtSince, now
		}
		m.Previous, m.PreviousFrame = m.Pose, m.Frame
		m.Pose = state
		m.Since = now
	}
	m.Mix = min(16, max(0, int((now-m.Since)*16/.18)))
	if m.Mix == 16 {
		m.Previous = ""
	}
	def := poses.States[poseOf(m.Pose, "")]
	m.Frame = int((now-m.Since)*1000/float64(def.MS)*max(.6, m.GaitScale)) % def.Frames
	if m.Frame < 0 {
		m.Frame = 0
	}
}

func (w world) display(name string) int {
	if name != "" {
		for i, v := range w.DisplayNames {
			if v == name && i < len(w.Screens) {
				return i
			}
		}
	}
	return 0
}

func heldPose(f familiar.Resident) string {
	if f.Activity == "sleeping" || f.Activity == "sleep" {
		return "held sleepy"
	}
	p := strings.ToLower(f.Personality)
	if strings.Contains(p, "shy") || strings.Contains(p, "quiet") {
		return "held cautious"
	}
	return "held"
}

func (m *motion) step(f familiar.Resident, w world, now, dt float64) {
	if len(w.Screens) == 0 {
		return
	}
	m.reconcile(w)
	m.useExit(f, w, now)
	a := w.Screens[m.Monitor]
	size := w.Size
	activity := f.Activity
	intent := movementIntent(f)
	if m.Intent != intent {
		m.Intent, m.Bounds = intent, a
		m.Deadline, m.Replan = 0, 0
		m.Arrived = false
		m.Activity = activity
		m.Since = now
		m.Next, m.Destination = 0, -1
		m.Target = m.Pos
	}
	if now < m.ExitUntil {
		m.setPose("arriving", now)
		return
	}
	state := poseOf(activity, f.Emotion)
	if now < m.SettleUntil {
		m.Pos = a.clamp(m.Pos, size)
		m.setPose("landing", now)
		return
	}
	if m.PlacedIntent != intent {
		m.PlacedIntent = ""
	}
	if m.PlacedIntent != "" && !f.Scene.HasTarget && (activity == "settling" || (activity == "playing" && f.Scene.Toy == "")) {
		m.Pos = a.clamp(m.Pos, size)
		m.setPose("standing", now)
		return
	}
	dt = min(.15, max(0, dt))
	speed := 42.0
	if strings.Contains(strings.ToLower(f.Personality), "quiet") {
		speed *= .6
	}
	if strings.Contains(strings.ToLower(f.Personality), "energet") {
		speed *= 1.35
	}
	if w.Rate > 0 {
		speed *= w.Rate
	}
	// Longer legs cover more ground, so paws keep their grip at any size.
	ratio := 1.0
	if size > 0 {
		ratio = size / 80
	}
	speed *= ratio
	moving := false
	var target spot
	dest := m.Monitor
	if f.Scene.HasTarget {
		dest = w.display(f.Scene.TargetDisplay)
		target = w.Screens[dest].point(f.Scene.X, f.Scene.Y, size)
		speed = max(speed, math.Max(a.Right-a.Left, a.Bottom-a.Top)*.045)
		if f.Scene.Rendezvous {
			speed = max(speed, math.Max(a.Right-a.Left, a.Bottom-a.Top)*.12)
		}
		moving = f.Scene.Rendezvous || activity == "collecting" || activity == "carrying" || activity == "settling" || activity == "exploring" || activity == "approaching" || activity == "following" || activity == "digging"
	} else if other, ok := w.Others[f.Scene.Partner]; ok && f.Scene.Session != "" && activity != "sleeping" && activity != "resting" && activity != "sitting" && activity != "recalling a memory" {
		side := 1.0
		if f.ID < f.Scene.Partner {
			side = -1
		}
		for i, s := range w.Screens {
			if other.X >= s.Left && other.X < s.Right && other.Y >= s.Top && other.Y < s.Bottom {
				dest = i
				break
			}
		}
		target = spot{other.X + side*(size+6), other.Y}
		moving = dest == m.Monitor
		if activity == "approaching" {
			state = "walking"
		}
		if activity == "playing" || activity == "exploring" {
			turn := int(now/5)%2 == 0
			if (f.ID < f.Scene.Partner) == turn {
				target = spot{a.Left + (a.Right-a.Left-size)*(.2+.6*float64(int(now/5)%2)), a.Bottom - size - 12}
				speed *= 1.4
			}
		}
	} else {
		switch activity {
		case "following":
			if w.Cursor != nil {
				for i, s := range w.Screens {
					if w.Cursor.X >= s.Left && w.Cursor.X < s.Right && w.Cursor.Y >= s.Top && w.Cursor.Y < s.Bottom {
						dest = i
						break
					}
				}
				target = spot{w.Cursor.X - size/2, w.Cursor.Y + 12}
				moving = true
			}
		case "settling":
			if f.Scene.Location == "next monitor" && m.Next == 0 {
				m.Destination = (m.Monitor + 1) % len(w.Screens)
				m.Next = now + 300
			}
			offset := .18
			if f.Scene.Location == "right" || f.Scene.Location == "corner" || f.Scene.Goal == "reach my sleeping spot" && f.Scene.Location == "home" {
				offset = .85
			}
			if f.Scene.Location == "next monitor" && m.Destination >= 0 && m.Destination < len(w.Screens) {
				dest = m.Destination
			}
			goal := w.Screens[dest]
			target = spot{goal.Left + (goal.Right-goal.Left-size)*offset, goal.Bottom - size}
			moving = true
		case "walking", "running", "exploring", "play", "playing", "explore":
			if m.PlacedIntent != "" && m.Next == 0 {
				m.Next = now + 3
			}
			if now >= m.Next {
				target = spot{a.Left + (.10+.8*m.random(f.ID))*max(0, a.Right-a.Left-size), a.Bottom - size - m.random(f.ID)*math.Min(75, (a.Bottom-a.Top)/5)}
				m.Next = now + 5 + m.random(f.ID)*14
			} else {
				target = m.Target
			}
			for _, t := range w.Toys {
				if t.ID == f.Scene.Toy {
					dest = w.display(t.Display)
					target = w.Screens[dest].point(t.X, t.Y, size)
					break
				}
			}
			moving = true
			if activity == "running" || activity == "playing" {
				speed *= 1.7
			}
		}
	}
	if moving && dest != m.Monitor {
		hop := nextScreen(w, m.Monitor, dest, m.Pos)
		if hop < 0 {
			moving = false
		} else {
			last, first, _ := seam(a, w.Screens[hop], m.Pos, size)
			if distance(m.Pos, last) <= max(5, size*.10) {
				m.selectScreen(w, hop)
				a = w.Screens[hop]
				m.Pos = a.clamp(first, size)
				if hop != dest {
					target = m.Pos
				}
			} else {
				target = last
			}
		}
	}
	m.Pos = a.clamp(m.Pos, size)
	m.GaitScale = 1
	walking := false
	if moving {
		m.aim(a, target, size, now)
		previous := m.Pos
		if m.travel(a, size, now, dt, speed) {
			walking = true
			actual := distance(previous, m.Pos) / max(.001, dt)
			m.GaitScale = max(.65, min(1.45, actual/max(20*ratio, speed)))
			actual /= ratio
			switch {
			case f.Scene.Carry != nil:
				state = "carrying object"
			case !m.WasMoving:
				state = "starting"
			case now < m.Turned-.34:
				state = "turning"
			case activity == "playing" && f.Species == "cat" && actual >= 50 && distance(m.Pos, m.Target) < 85*ratio:
				state = "pouncing"
			case activity == "running":
				state = "running"
			case actual >= 65:
				state = "trotting"
			case actual <= 26:
				state = "slow walking"
			default:
				state = "walking"
			}
		} else if m.WasMoving {
			state = "stopping"
		} else if m.Pose == "stopping" && now-m.Since < .35 {
			state = "stopping"
		} else if state == "walking" || state == "running" || state == "exploring" {
			state = "looking around"
		}
	}
	m.WasMoving = walking

	m.setPose(state, now)
}

// Blend the alpha-keyed Win32 sprite with ordered coverage. Hit testing uses
// exactly the same frame at each source pixel throughout a posture change.
var coverage = [16]int{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}

func (m motion) source(x, y int) (pose, int) {
	if m.Previous != "" && coverage[(y%4)*4+x%4] >= m.Mix {
		return poses.States[poseOf(m.Previous, "")], m.PreviousFrame
	}
	return poses.States[poseOf(m.Pose, "")], m.Frame
}
func (m motion) opaque(x, y, size int) bool { return m.opaqueSpecies(x, y, size, "wolf") }
func (m motion) opaqueSpecies(x, y, size int, species string) bool {
	if size < 1 || x < 0 || y < 0 || x >= size || y >= size {
		return false
	}
	sx, sy := x*poses.Size/size, y*poses.Size/size
	if !m.FaceRight {
		sx = poses.Size - 1 - sx
	}
	v, n := m.source(sx, sy)
	alpha := animalPixel(n*poses.Size+sx, v.Row*poses.Size+sy, familiar.Palette{}, "", species).A
	return alpha != 0
}
func hit(state string, frame, x, y, size int, right bool) bool {
	if size <= 0 || x < 0 || y < 0 || x >= size || y >= size {
		return false
	}
	sx, sy := x*poses.Size/size, y*poses.Size/size
	if !right {
		sx = poses.Size - 1 - sx
	}
	v := poses.States[poseOf(state, "")]
	_, _, _, alpha := sheet.At((frame%v.Frames)*poses.Size+sx, v.Row*poses.Size+sy).RGBA()
	return alpha != 0
}

// Measure glyphs with the renderer's actual font. Hard-wrap long compounds.
func wrapText(s string, width int, measure func(string) int) []string {
	var lines []string
	for _, paragraph := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.FieldsFunc(paragraph, unicode.IsSpace) {
			if line != "" && measure(line+" "+word) <= width {
				line += " " + word
				continue
			}
			if line != "" {
				lines = append(lines, line)
				line = ""
			}
			for _, r := range word {
				if line != "" && measure(line+string(r)) > width {
					lines = append(lines, line)
					line = ""
				}
				line += string(r)
			}
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func placeCaption(bounds, wanted image.Rectangle, others []image.Rectangle) (image.Rectangle, bool) {
	w, h := wanted.Dx(), wanted.Dy()
	if w < 1 || h < 1 || w > bounds.Dx() || h > bounds.Dy() {
		return image.Rectangle{}, false
	}
	x := max(bounds.Min.X, min(bounds.Max.X-w, wanted.Min.X))
	step := h + 3
	for _, offset := range [...]int{0, step, -step, 2 * step, -2 * step, 3 * step, -3 * step} {
		y := max(bounds.Min.Y, min(bounds.Max.Y-h, wanted.Min.Y+offset))
		box := image.Rect(x, y, x+w, y+h)
		free := true
		for _, other := range others {
			if box.Inset(-2).Overlaps(other) {
				free = false
				break
			}
		}
		if free {
			return box, true
		}
	}
	return image.Rectangle{}, false
}

func (m motion) anchor(name string) (int, int) {
	v := poses.States[poseOf(m.Pose, "")]
	p := [2]int{16, 18}
	if len(v.Anchors) > 0 {
		if a, ok := v.Anchors[m.Frame%len(v.Anchors)][name]; ok {
			p = a
		}
	}
	if !m.FaceRight {
		p[0] = 31 - p[0]
	}
	return p[0], p[1]
}
