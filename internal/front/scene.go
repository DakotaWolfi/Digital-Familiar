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
	Pos, Target        spot
	Monitor, Frame     int
	Pose, Activity     string
	Previous           string
	PreviousFrame, Mix int
	Since, Next        float64
	FaceRight          bool
	Serial             uint32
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
	Screens    []area
	Others     map[string]spot
	Cursor     *spot
	Toys       []familiar.Toy
	Size, Rate float64
}

func (m *motion) step(f familiar.Resident, w world, now, dt float64) {
	if len(w.Screens) == 0 {
		return
	}
	m.Monitor %= len(w.Screens)
	if m.Monitor < 0 {
		m.Monitor = 0
	}
	a := w.Screens[m.Monitor]
	size := w.Size
	activity := f.Activity
	if m.Activity != activity {
		m.Activity = activity
		m.Since = now
		m.Next = 0
		m.Target = m.Pos
	}
	state := poseOf(activity, f.Emotion)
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
	moving := false
	if other, ok := w.Others[f.Scene.Partner]; ok && f.Scene.Session != "" && activity != "sleeping" && activity != "resting" && activity != "sitting" && activity != "recalling a memory" {
		side := 1.0
		if f.ID < f.Scene.Partner {
			side = -1
		}
		for i, s := range w.Screens {
			if other.X >= s.Left && other.X < s.Right && other.Y >= s.Top && other.Y < s.Bottom {
				m.Monitor = i
				a = s
				break
			}
		}
		m.Target = spot{other.X + side*(size+6), other.Y}
		moving = true
		if activity == "approaching" {
			state = "walking"
		}
		if activity == "playing" || activity == "exploring" {
			turn := int(now/5)%2 == 0
			if (f.ID < f.Scene.Partner) == turn {
				m.Target = spot{a.Left + (a.Right-a.Left-size)*(.2+.6*float64(int(now/5)%2)), a.Bottom - size - 12}
				speed *= 1.4
			}
		}
	} else {
		switch activity {
		case "following":
			if w.Cursor != nil {
				for i, s := range w.Screens {
					if w.Cursor.X >= s.Left && w.Cursor.X < s.Right && w.Cursor.Y >= s.Top && w.Cursor.Y < s.Bottom {
						m.Monitor = i
						a = s
						break
					}
				}
				m.Target = spot{w.Cursor.X - size/2, w.Cursor.Y + 12}
				moving = true
			}
		case "settling":
			if f.Scene.Location == "next monitor" && m.Next == 0 {
				m.Monitor = (m.Monitor + 1) % len(w.Screens)
				a = w.Screens[m.Monitor]
				m.Next = now + 300
			}
			offset := .18
			if f.Scene.Location == "right" || f.Scene.Location == "corner" || f.Scene.Goal == "reach my sleeping spot" && f.Scene.Location == "home" {
				offset = .85
			}
			m.Target = spot{a.Left + (a.Right-a.Left-size)*offset, a.Bottom - size}
			moving = true
		case "walking", "running", "exploring", "play", "playing", "explore":
			if now >= m.Next {
				if activity == "exploring" && m.random(f.ID) < .18 {
					m.Monitor = (m.Monitor + 1) % len(w.Screens)
					a = w.Screens[m.Monitor]
				}
				m.Target = spot{a.Left + m.random(f.ID)*(a.Right-a.Left-size), a.Bottom - size - m.random(f.ID)*math.Min(75, (a.Bottom-a.Top)/5)}
				m.Next = now + 5 + m.random(f.ID)*14
			}
			for _, t := range w.Toys {
				if t.ID == f.Scene.Toy {
					m.Monitor = 0
					a = w.Screens[0]
					m.Target = spot{a.Left + float64(t.X)/1000*(a.Right-a.Left-size), a.Top + float64(t.Y)/1000*(a.Bottom-a.Top-size)}
					break
				}
			}
			moving = true
			if activity == "running" || activity == "playing" {
				speed *= 1.7
			}
		}
	}
	m.Pos = a.clamp(m.Pos, size)
	m.Target = a.clamp(m.Target, size)
	dx, dy := m.Target.X-m.Pos.X, m.Target.Y-m.Pos.Y
	dist := math.Hypot(dx, dy)
	if moving && dist > 3 {
		d := math.Min(dist, dt*speed*math.Min(1, .25+dist/35))
		m.Pos = spot{m.Pos.X + dx/dist*d, m.Pos.Y + dy/dist*d}
		if math.Abs(dx) > 2 {
			m.FaceRight = dx > 0
		}
		if state == "lying down" || state == "sitting" || activity == "following" || activity == "settling" {
			state = "walking"
		}
	} else if moving && (state == "walking" || state == "running" || state == "exploring") {
		state = "looking around"
	}
	m.Pos = a.clamp(m.Pos, size)
	if m.Pose != state {
		m.Previous, m.PreviousFrame = m.Pose, m.Frame
		m.Pose = state
		m.Since = now
	}
	m.Mix = min(16, max(0, int((now-m.Since)*16/.18)))
	if m.Mix == 16 {
		m.Previous = ""
	}
	def := poses.States[m.Pose]
	m.Frame = int((now-m.Since)*1000/float64(def.MS)) % def.Frames
	if m.Frame < 0 {
		m.Frame = 0
	}
}

// Blend the alpha-keyed Win32 sprite with ordered coverage. Hit testing uses
// exactly the same frame at each source pixel throughout a posture change.
var coverage = [16]int{0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5}

func (m motion) source(x, y int) (pose, int) {
	if m.Previous != "" && coverage[(y%4)*4+x%4] >= m.Mix {
		return poses.States[m.Previous], m.PreviousFrame
	}
	return poses.States[poseOf(m.Pose, "")], m.Frame
}
func (m motion) opaque(x, y, size int) bool {
	if size < 1 || x < 0 || y < 0 || x >= size || y >= size {
		return false
	}
	sx, sy := x*poses.Size/size, y*poses.Size/size
	if !m.FaceRight {
		sx = poses.Size - 1 - sx
	}
	v, n := m.source(sx, sy)
	_, _, _, alpha := sheet.At(n*poses.Size+sx, v.Row*poses.Size+sy).RGBA()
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
