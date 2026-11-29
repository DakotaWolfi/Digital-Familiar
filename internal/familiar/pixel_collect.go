package familiar

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
)

type PixelCollection struct {
	Enabled                bool
	Source, Colour         string
	Interval, Size, Stored int
}
type ImagePatch struct {
	RGB        string
	Size, X, Y int
}

func pixelCollection(d *Durable) PixelCollection {
	if d.PixelCollection != nil {
		return *d.PixelCollection
	}
	return PixelCollection{Enabled: true, Source: "procedural", Size: 8, Stored: 12, Interval: 300}
}
func pixelCollectConfig(d *Durable, text string) (PixelCollection, error) {
	var v PixelCollection
	if json.Unmarshal([]byte(text), &v) != nil || !contains([]string{"procedural", "image", "wallpaper"}, v.Source) || v.Stored < 0 || v.Stored > 48 || v.Interval < 30 || v.Interval > 86400 || !(v.Size == 4 || v.Size == 8 || v.Size == 16 || v.Size == 32) {
		return v, errors.New("invalid pixel collection settings")
	}
	if v.Colour != "" {
		if raw, e := hex.DecodeString(v.Colour); e != nil || len(raw) != 3 {
			return v, errors.New("enter a six-digit RGB colour")
		}
	}
	d.PixelCollection = &v
	return v, nil
}
func addImagePatches(d *Durable, c Command) error {
	if !c.Reserve || !contains([]string{"image", "wallpaper"}, c.Name) {
		return errors.New("confirm the selected image source")
	}
	var patches []ImagePatch
	if json.Unmarshal([]byte(c.Text), &patches) != nil || len(patches) == 0 || len(patches) > 8 {
		return errors.New("choose up to eight small image patches")
	}
	for _, p := range patches {
		if !posValid(p.X, p.Y) || !(p.Size == 4 || p.Size == 8 || p.Size == 16 || p.Size == 32) || len(p.RGB) != p.Size*p.Size*6 {
			return errors.New("invalid image patch")
		}
		if _, e := hex.DecodeString(p.RGB); e != nil {
			return errors.New("invalid image colours")
		}
	}
	if d.ImagePatches == nil {
		d.ImagePatches = map[string][]ImagePatch{}
	}
	d.ImagePatches[c.Name] = patches
	return nil
}
func patchScore(p ImagePatch, colour string) int {
	raw, _ := hex.DecodeString(p.RGB)
	if len(raw) == 0 {
		return 0
	}
	pref, _ := hex.DecodeString(colour)
	var sum [3]int
	v := 0
	for i, n := range raw {
		sum[i%3] += int(n)
		if i >= 3 {
			v += absInt(int(n) - int(raw[i-3]))
		}
	}
	score := v / len(raw)
	if len(pref) == 3 {
		for i, n := range pref {
			score += 255 - absInt(sum[i]/(len(raw)/3)-int(n))
		}
	}
	return score
}
func pixelDuplicate(d *Durable, rgb string) bool {
	for _, t := range d.Objects {
		if t.Kind == "pixel" && t.Pixels == rgb {
			return true
		}
	}
	for _, p := range d.Projects {
		for _, t := range p.Decoration {
			if t.RGB == rgb {
				return true
			}
		}
	}
	return false
}
func startPixelWork(d *Durable, f *Familiar, l *Life) bool {
	cfg := pixelCollection(d)
	if !cfg.Enabled || !worldSettings(d).Autonomous || d.LastPixel+int64(cfg.Interval) > now() || f.Schedule.Activity != "exploring" || l.Partner != "" || l.Session != "" || l.Energy < 35 || !canCreateObject(d, "pixel") {
		return false
	}
	candidates := append([]ImagePatch(nil), d.ImagePatches[cfg.Source]...)
	sort.SliceStable(candidates, func(i, j int) bool {
		return patchScore(candidates[i], cfg.Colour) > patchScore(candidates[j], cfg.Colour)
	})
	seed := seedOf(f.ID, f.Schedule.Steps)
	x, y := 180+int(seed%650), 400+int(seed/900%455)
	ref := ""
	if cfg.Source != "procedural" {
		for _, p := range candidates {
			if p.Size == cfg.Size && !pixelDuplicate(d, p.RGB) {
				ref = digest([]byte(p.RGB))
				x, y = p.X, p.Y
				break
			}
		}
		if ref == "" {
			return false
		}
	}
	leaveHouse(d, f.ID)
	start := d.Positions[f.ID]
	d.Work[f.ID] = Work{Kind: "pixel-collect", Phase: "pixel-approach", Object: ref, X: start[0], Y: start[1], ToX: x, ToY: y}
	chooseActivity(f, l, "exploring", "notice an interesting texture", "I spotted a patch of colour.", 3)
	d.LastPixel = now()
	return true
}

func collectPixelWork(d *Durable, f *Familiar, l *Life, w Work, host string) {
	if w.Phase == "pixel-approach" {
		var x, y bool
		w.X, x = approach(w.X, w.ToX)
		w.Y, y = approach(w.Y, w.ToY)
		d.Positions[f.ID] = [2]int{w.X, w.Y}
		if x && y {
			w.Phase = "pixel-inspect"
			taskActivity(f, l, "inspecting object", "inspect the colours", "I am looking closely at a texture.")
		}
		d.Work[f.ID] = w
		return
	}
	delete(d.Work, f.ID)
	cfg := pixelCollection(d)
	if !cfg.Enabled || !canCreateObject(d, "pixel") {
		return
	}
	c := Command{Value: "pixel-generate", Name: strconv.Itoa(cfg.Size), X: w.ToX, Y: w.ToY}
	if w.Object != "" {
		for _, p := range d.ImagePatches[cfg.Source] {
			if p.Size == cfg.Size && digest([]byte(p.RGB)) == w.Object {
				c.Text = p.RGB
				break
			}
		}
		if c.Text == "" || pixelDuplicate(d, c.Text) {
			return
		}
		c.Value, c.Reserve = "pixel-import", true
	}
	t, e := placePixel(d, c, host)
	if e != nil {
		return
	}
	if t.Pixels == "" {
		delete(d.Objects, t.ID)
		return
	}
	t.Discovered = now()
	if c.Value == "pixel-import" {
		t.PixelSource = cfg.Source
	}
	d.Objects[t.ID] = t
	f.remember("discovery", "Found a patch of colour.", t.ID, "private")
	chooseActivity(f, l, "happy", "collect the coloured fragment", "I found an interesting pattern.", 7)
	sayEvent(f, l, "That colour would look nice in my house.", "Diese Farbe würde gut in mein Haus passen.", true)
	p, ok := nearbyHouse(d, Toy{Owner: f.ID, X: t.X, Y: t.Y})
	if cfg.Stored > 0 && ok && storedRoom(d, p.ID) && housePixelRoom(d, p.ID) {
		_ = beginWork(d, f, l, t, p.ID, "tidy")
	}
}
func housePixelRoom(d *Durable, pid string) bool {
	count := 0
	for _, t := range d.Objects {
		if t.House == pid && t.Kind == "pixel" {
			count++
		}
	}
	return count < pixelCollection(d).Stored
}
