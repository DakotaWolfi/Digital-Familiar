//go:build windows && (amd64 || arm64)

package front

import (
	"collar.pet/familiar/internal/familiar"
	"fmt"
	"math"
	"strings"
	"syscall"
	"time"
)

func scalePet(win uintptr) int {
	proc := user.NewProc("GetDpiForWindow")
	dpi := uintptr(96)
	if proc.Find() == nil {
		if v, _, _ := proc.Call(win); v > 0 {
			dpi = v
		}
	}
	return max(48, int(80*dpi/96))
}
func (d *desk) petAction(p *companion, verb string) {
	fid := p.f.ID
	go func() {
		var speech string
		e := d.request(familiar.Command{Action: "engage", ID: fid, Value: verb}, &speech)
		if e != nil {
			speech = e.Error()
		}
		d.post(result{pet: fid, speech: speech})
	}()
}
func (d *desk) petMenu(p *companion) {
	m := api(user, "CreatePopupMenu")
	defer api(user, "DestroyMenu", m)
	entries := []string{"Pet", "Play", "Give attention", "Follow cursor", "Let it rest", "Talk, toys and memories…", "Migrate…", "Return Home", "Familiar settings…"}
	for i, s := range entries {
		api(user, "AppendMenuW", m, 0, uintptr(i+1), ptr(u(s)))
	}
	var pt point
	api(user, "GetCursorPos", ptr(&pt))
	selection := api(user, "TrackPopupMenu", m, 0x102, uintptr(pt.X), uintptr(pt.Y), 0, d.main, 0)
	switch selection {
	case 1, 2, 3, 4, 5:
		d.petAction(p, []string{"pet", "play", "attention", "follow", "rest"}[selection-1])
	case 6, 7, 9:
		d.web(p.f.ID)
	case 8:
		fid := p.f.ID
		go func() {
			var r familiar.Report
			e := d.request(familiar.Command{Action: "return-home", ID: fid}, &r)
			if e != nil {
				d.post(result{message: e.Error()})
			} else {
				d.post(result{report: &r})
			}
		}()
	}
}
func (d *desk) pixelsFor(p *companion) []byte {
	state := poseOf(p.motion.Pose, p.f.Emotion)
	v := poses.States[state]
	frame := p.motion.Frame % v.Frames
	key := fmt.Sprintf("%s/%d/%s", state, frame, p.f.Appearance)
	if p.motion.Previous != "" {
		key += fmt.Sprintf("/%s/%d/%d", p.motion.Previous, p.motion.PreviousFrame, p.motion.Mix)
	}
	if b := d.pelts[key]; b != nil {
		return b
	}
	b := make([]byte, 32*32*4)
	a := strings.ToLower(p.f.Appearance)
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			v, n := p.motion.source(x, y)
			r, g, bl, alpha := sheet.At(n*32+x, v.Row*32+y).RGBA()
			if alpha == 0 {
				r, g, bl = 65535, 0, 65535
			} else if g>>8 > 70 && g>>8 < 225 {
				switch {
				case strings.Contains(a, "rust") || strings.Contains(a, "red") || strings.Contains(a, "copper") || strings.Contains(a, "amber"):
					r = min(65535, r+10000)
					bl = bl * 2 / 3
				case strings.Contains(a, "black") || strings.Contains(a, "night") || strings.Contains(a, "dark"):
					r = r * 2 / 3
					g = g * 2 / 3
					bl = bl * 2 / 3
				case strings.Contains(a, "snow") || strings.Contains(a, "white"):
					r = min(65535, r+8000)
					g = min(65535, g+8000)
					bl = min(65535, bl+8000)
				}
			}
			i := (y*32 + x) * 4
			b[i] = byte(bl >> 8)
			b[i+1] = byte(g >> 8)
			b[i+2] = byte(r >> 8)
		}
	}
	if len(d.pelts) > 768 {
		d.pelts = make(map[string][]byte)
	}
	d.pelts[key] = b
	return b
}
func fill(dc uintptr, box rect, color uintptr) {
	br := api(gdi, "CreateSolidBrush", color)
	api(user, "FillRect", dc, ptr(&box), br)
	api(gdi, "DeleteObject", br)
}
func (d *desk) paintPet(win uintptr) {
	var ps paint
	dc := api(user, "BeginPaint", win, ptr(&ps))
	defer api(user, "EndPaint", win, ptr(&ps))
	p := d.pets[win]
	if p == nil {
		return
	}
	s := p.size
	fill(dc, rect{0, 0, int32(s), int32(s)}, 0xff00ff)
	info := bitmap{Size: 40, Width: 32, Height: -32, Planes: 1, Bits: 32}
	x, width := 0, s
	if !p.motion.FaceRight {
		x = s - 1
		width = -s
	}
	pixels := d.pixelsFor(p)
	api(gdi, "StretchDIBits", dc, uintptr(x), 0, uintptr(width), uintptr(s), 0, 0, 32, 32, ptr(&pixels[0]), ptr(&info), 0, 0xcc0020)
}
func (d *desk) animate() {
	if time.Since(d.lastPoll) > 2*time.Second {
		d.poll()
	}
	now := time.Now()
	clock := float64(now.UnixMilli()) / 1000
	dt := now.Sub(d.lastFrame).Seconds()
	d.lastFrame = now
	screens := make([]area, 0, len(d.monitors))
	for _, r := range d.monitors {
		screens = append(screens, area{float64(r.L), float64(r.T), float64(r.R), float64(r.B)})
	}
	if len(screens) == 0 {
		return
	}
	others := map[string]spot{}
	for _, p := range d.pets {
		others[p.f.ID] = p.motion.Pos
	}
	var pt point
	api(user, "GetCursorPos", ptr(&pt))
	cursor := spot{float64(pt.X), float64(pt.Y)}
	for _, p := range d.pets {
		if !p.leaving.IsZero() && now.After(p.leaving) {
			d.removePet(p)
			continue
		}
		s := scalePet(p.win)
		p.size = s
		w := world{Screens: screens, Others: others, Cursor: &cursor, Toys: d.local.Objects, Size: float64(s), Rate: d.settings.Movement}
		p.motion.step(p.f, w, clock, dt)
		p.x, p.y = int(math.Round(p.motion.Pos.X)), int(math.Round(p.motion.Pos.Y))
		if d.settings.Look && (p.motion.Pose == "standing" || p.motion.Pose == "looking around") {
			p.motion.FaceRight = int(pt.X) > p.x+s/2
		}
		api(user, "SetWindowPos", p.win, 0, uintptr(p.x), uintptr(p.y), uintptr(s), uintptr(s), 0x14)
		api(user, "InvalidateRect", p.win, 0, 0)
		hovered := p.motion.opaque(int(pt.X)-p.x, int(pt.Y)-p.y, s)
		d.bubble(p, hovered, now)
	}
}
func (d *desk) bubble(p *companion, hover bool, now time.Time) {
	if p.bubble == 0 {
		return
	}
	mode := d.settings.TextMode
	if mode == "" {
		mode = "changes"
	}
	if p.lastActivity != p.f.Activity {
		p.lastActivity = p.f.Activity
		p.changed = now
	}
	speech := p.words
	if now.After(p.until) {
		speech = ""
		if p.f.Scene.SpokenAt > now.Unix()-8 {
			speech = p.f.Scene.Speech
		}
	}
	label := ""
	if mode == "always" || mode == "changes" && now.Sub(p.changed) < 5*time.Second || mode == "hover" && hover {
		label = p.f.Name + " · " + p.f.Activity
	}
	if mode == "hidden" {
		label = ""
		speech = ""
	}
	if speech != "" {
		if label != "" {
			label += "\n"
		}
		label += speech
	}
	if label == "" {
		api(user, "ShowWindow", p.bubble, 0)
		return
	}
	work := d.monitors[p.motion.Monitor]
	width := min(int(work.R-work.L)-12, 4*p.size)
	pad := max(4, p.size/13)
	if label != p.label || p.layoutWidth != width || p.fontSize != p.size {
		if p.font != 0 {
			api(gdi, "DeleteObject", p.font)
		}
		p.fontSize = p.size
		p.font = api(gdi, "CreateFontW", uintptr(-int32(max(12, p.size/5))), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, ptr(u("Segoe UI")))
		dc := api(user, "GetDC", p.bubble)
		old := api(gdi, "SelectObject", dc, p.font)
		measure := func(s string) int {
			encoded := syscall.StringToUTF16(strings.ReplaceAll(s, "\x00", ""))
			var extent point
			api(gdi, "GetTextExtentPoint32W", dc, ptr(&encoded[0]), uintptr(len(encoded)-1), ptr(&extent))
			return int(extent.X)
		}
		p.lines = wrapText(label, max(1, width-pad*2), measure)
		lineH := max(15, p.size/4)
		if len(p.lines)*lineH+2*pad > min(int(work.B-work.T)/2, 8*lineH) {
			p.lines = []string{p.f.Name, "Open the familiar window", "to read the full memory."}
		}
		p.bw = 2 * pad
		for _, l := range p.lines {
			p.bw = max(p.bw, measure(l)+2*pad)
		}
		p.bh = len(p.lines)*lineH + 2*pad
		api(gdi, "SelectObject", dc, old)
		api(user, "ReleaseDC", p.bubble, dc)
		p.label, p.layoutWidth = label, width
		api(user, "InvalidateRect", p.bubble, 0, 0)
	}
	x := max(int(work.L), min(p.x+(p.size-p.bw)/2, int(work.R)-p.bw))
	y := p.y - p.bh + 3
	if y < int(work.T) {
		y = min(int(work.B)-p.bh, p.y+p.size)
	}
	api(user, "SetWindowPos", p.bubble, 0, uintptr(x), uintptr(y), uintptr(p.bw), uintptr(p.bh), 0x54)
}
func paintBubble(hwnd uintptr, p *companion) {
	var ps paint
	dc := api(user, "BeginPaint", hwnd, ptr(&ps))
	defer api(user, "EndPaint", hwnd, ptr(&ps))
	fill(dc, rect{0, 0, int32(p.bw), int32(p.bh)}, 0xdef0e8)
	old := api(gdi, "SelectObject", dc, p.font)
	defer api(gdi, "SelectObject", dc, old)
	api(gdi, "SetBkMode", dc, 1)
	api(gdi, "SetTextColor", dc, 0x3d3924)
	pad := max(4, p.size/13)
	for i, s := range p.lines {
		b := syscall.StringToUTF16(strings.ReplaceAll(s, "\x00", ""))
		api(gdi, "TextOutW", dc, uintptr(pad), uintptr(pad+i*max(15, p.size/4)), ptr(&b[0]), uintptr(len(b)-1))
	}
}
func (d *desk) removePet(p *companion) {
	if p.bubble != 0 {
		delete(d.bubbles, p.bubble)
		api(user, "DestroyWindow", p.bubble)
	}
	if p.font != 0 {
		api(gdi, "DeleteObject", p.font)
	}
	api(user, "DestroyWindow", p.win)
	delete(d.pets, p.win)
}
