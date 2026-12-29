//go:build windows && (amd64 || arm64)

package front

import (
	"collar.pet/familiar/internal/familiar"
	"fmt"
	"image"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"
)

// scalePet applies the owner's size setting to the display's natural size.
func scalePet(win uintptr) int {
	percent := 100
	if app != nil && app.local.Scale > 0 {
		percent = app.local.Scale
	}
	return max(32, naturalSize(win)*percent/100)
}
func naturalSize(win uintptr) int {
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

// petTouch reports a stroke or a catch. Unlike a menu choice it stays silent
// when the familiar has nothing to say, so earlier words remain readable.
func (d *desk) petTouch(p *companion, verb string) {
	fid := p.f.ID
	go func() {
		var speech string
		if d.request(familiar.Command{Action: "engage", ID: fid, Value: verb}, &speech) == nil && speech != "" {
			d.post(result{pet: fid, speech: speech})
		}
	}()
}

// touching is true when the pointer is on the fur and no other window covers it.
func (d *desk) touching(p *companion, at point) bool {
	if !p.opaque(int(at.X)-p.x, int(at.Y)-p.y) {
		return false
	}
	return d.settings.ClickThrough || api(user, "WindowFromPoint", uintptr(uint32(at.X))|uintptr(uint32(at.Y))<<32) == p.win
}

func (d *desk) hunts(p *companion, w world, cursor spot, clock, dt float64) bool {
	blocked := d.settings.NoHunt || p.reducedMotion || d.local.WorldPaused || d.drag.win != 0 || !p.leaving.IsZero() || leftHeld()
	for _, other := range d.pets {
		blocked = blocked || other != p && other.hunting.stage != ""
	}
	active, caught := p.hunting.step(&p.motion, p.f, w, quarry{cursor, float64(p.size), blocked}, clock, dt)
	if caught {
		d.petTouch(p, "pounce")
	}
	return active
}

func (p *companion) look() artBlend {
	return blendMotion(p.f, p.motion, p.artMode, p.reducedMotion, p.size, p.held.swing(p.motion.FaceRight))
}

func (d *desk) petMenu(p *companion) {
	m := api(user, "CreatePopupMenu")
	defer api(user, "DestroyMenu", m)
	entries := []string{"Pet", "Play", "Give attention", "Follow cursor", "Let it rest", "Talk, toys and memories…", "Migrate…", "Return Home", "Familiar settings…", "Rename familiar…", "Hide this familiar", "Send to pen", "Give a snack"}
	if p.f.Guest != nil {
		entries = []string{"Pet", "Play", "Give attention", "Follow cursor", "Let it rest", "Inspect visitor"}
	}
	for i, s := range entries {
		api(user, "AppendMenuW", m, 0, uintptr(i+1), ptr(u(d.tr(s))))
	}
	var pt point
	api(user, "GetCursorPos", ptr(&pt))
	selection := api(user, "TrackPopupMenu", m, 0x102, uintptr(pt.X), uintptr(pt.Y), 0, d.main, 0)
	switch selection {
	case 1, 2, 3, 4, 5:
		d.petAction(p, []string{"pet", "play", "attention", "follow", "rest"}[selection-1])
	case 13:
		fid := p.f.ID
		go func() {
			r := result{message: "The snack is on its way."}
			if e := d.request(familiar.Command{Action: "world", ID: fid, Value: "feed", Name: "treat"}, nil); e != nil {
				r = result{pet: fid, speech: e.Error()}
			}
			d.post(r)
		}()
	case 11:
		d.togglePet(p.f.ID)
	case 12:
		delete(d.settings.HiddenFamiliars, p.f.ID)
		d.action(231)
	case 10:
		d.webPage(p.f.ID, "rename=1")
	case 6, 7, 9:
		d.inspectCompanion(p.f)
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
func (d *desk) inspectCompanion(f familiar.Resident) {
	if f.Guest != nil {
		d.openDashboardPath("/habitat.html?guest=" + f.Guest.Trip)
		return
	}
	d.web(f.ID)
}
func (d *desk) pixelsFor(p *companion) []byte {
	state := poseOf(p.motion.Pose, p.f.Emotion)
	v := poses.States[state]
	frame := p.motion.Frame % v.Frames
	key := fmt.Sprintf("%s/%d/%s/%s/%v/%v", state, frame, p.f.Species, p.f.Appearance, p.f.Palette, p.f.Collar)
	if p.motion.Previous != "" {
		key += fmt.Sprintf("/%s/%d/%d", p.motion.Previous, p.motion.PreviousFrame, p.motion.Mix)
	}
	if b := d.pelts[key]; b != nil {
		return b
	}
	b := make([]byte, 32*32*4)
	a := strings.ToLower(p.f.Appearance)
	collar := makeCollar(p.f.Collar)
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			v, n := p.motion.source(x, y)
			rgb := collar.apply(animalPixel(n*32+x, v.Row*32+y, p.f.Palette, a, p.f.Species), v, n, x, y, p.f.Species)
			if rgb.A == 0 {
				rgb.R, rgb.G, rgb.B = 255, 0, 255
			}
			if rgb.A != 0 && rgb.R == 255 && rgb.G == 0 && rgb.B == 255 {
				rgb.B = 254
			}
			i := (y*32 + x) * 4
			b[i], b[i+1], b[i+2] = rgb.B, rgb.G, rgb.R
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
	if p.artMode != "classic" {
		if paintIllustratedPet(dc, p) {
			p.drawFailures = 0
		} else {
			p.drawFailures++
		}
		return
	}
	fill(dc, rect{0, 0, int32(s), int32(s)}, 0xff00ff)
	info := bitmap{Size: 40, Width: 32, Height: -32, Planes: 1, Bits: 32}
	x, width := 0, s
	if !p.motion.FaceRight {
		x = s - 1
		width = -s
	}
	pixels := d.pixelsFor(p)
	api(gdi, "StretchDIBits", dc, uintptr(x), 0, uintptr(width), uintptr(s), 0, 0, 32, 32, ptr(&pixels[0]), ptr(&info), 0, 0xcc0020)
	if p.motion.Pose == "digging" && p.f.Scene.DirtParticles {
		for i := 0; i < 5; i++ {
			x, y := int32(s*(4+i*3)/32), int32(s*(19+(i+p.motion.Frame)%4)/32)
			fill(dc, rect{x, y, x + 2, y + 2}, 0x527b96)
		}
	}
	if t := p.f.Scene.Carry; t != nil {
		paintObject(dc, p.carryRect(), *t)
	}
}
func (p *companion) setArtwork(mode string) {
	if mode != "eco" && mode != "full" {
		mode = "classic"
	}
	if mode == p.artMode {
		return
	}
	if p.artMode == "classic" {
		// A window that has used a color key must reset WS_EX_LAYERED before
		// switching to UpdateLayeredWindow's per-pixel alpha.
		style := api(user, "GetWindowLongPtrW", p.win, ^uintptr(19))
		api(user, "SetWindowLongPtrW", p.win, ^uintptr(19), style&^uintptr(0x80000))
		api(user, "SetWindowLongPtrW", p.win, ^uintptr(19), style)
	}
	p.artMode = mode
	if mode == "classic" {
		api(user, "SetLayeredWindowAttributes", p.win, 0xff00ff, 255, 1)
	}
}

func paintIllustratedPet(dc uintptr, p *companion) bool {
	s := p.size
	if s <= 0 {
		return false
	}
	mem := api(gdi, "CreateCompatibleDC", dc)
	if mem == 0 {
		return false
	}
	defer api(gdi, "DeleteDC", mem)
	info := bitmap{Size: 40, Width: int32(s), Height: -int32(s), Planes: 1, Bits: 32}
	var data unsafe.Pointer
	dib := api(gdi, "CreateDIBSection", mem, ptr(&info), 0, ptr(&data), 0, 0)
	if dib == 0 || data == nil {
		return false
	}
	defer api(gdi, "DeleteObject", dib)
	previous := api(gdi, "SelectObject", mem, dib)
	defer api(gdi, "SelectObject", mem, previous)
	pixels := unsafe.Slice((*byte)(data), s*s*4)
	frame := p.look()
	for y := 0; y < s; y++ {
		for x := 0; x < s; x++ {
			uploadedPixel(pixels[4*(y*s+x):], frame.at(x, y, s, p.motion.FaceRight))
		}
	}
	if t := p.f.Scene.Carry; t != nil {
		b := p.carryRect()
		n := int(b.R - b.L)
		carried := objectFrame(*t)
		for y := int(b.T); y < int(b.B); y++ {
			for x := int(b.L); x < int(b.R); x++ {
				c := carried.at(x-int(b.L), y-int(b.T), n, true)
				if c.A > 0 {
					uploadedPixel(pixels[4*(y*s+x):], c)
				}
			}
		}
	}
	if p.fond.active && p.held.began == 0 {
		phase := heartPhases / 3
		if !p.reducedMotion {
			phase = int(p.motion.ArtTime*14) % heartPhases
		}
		love := artFrame{image: hearts(s, phase)}
		for y := 0; y < s*2/3; y++ {
			for x := 0; x < s; x++ {
				if c := love.at(x, y, s, p.motion.FaceRight); c.A > 0 {
					overlayPixel(pixels[4*(y*s+x):], c)
				}
			}
		}
	}
	size, origin := point{int32(s), int32(s)}, point{}
	blend := uint32(0x01ff0000)
	return api(user, "UpdateLayeredWindow", p.win, 0, 0, ptr(&size), mem, ptr(&origin), 0, ptr(&blend), 2) != 0
}

func (d *desk) animate() {
	d.updateDesktopLayer(false)
	for win, t := range d.toys {
		if t.Flight != nil {
			d.placeToy(win, t)
		}
	}
	blink := time.Now().UnixMilli() / 550
	if blink != d.blink {
		d.blink = blink
		for win, t := range d.toys {
			if t.Kind == "led" || t.Kind == "sign" {
				api(user, "InvalidateRect", win, 0, 0)
			}
		}
	}
	if time.Since(d.lastPoll) > 2*time.Second {
		d.stackScene()
		d.poll()
	}
	now := time.Now()
	clock := float64(now.UnixMilli()) / 1000
	dt := now.Sub(d.lastFrame).Seconds()
	d.lastFrame = now
	if d.settings.QuietUntil != 0 && d.settings.QuietUntil <= now.Unix() {
		d.settings.QuietUntil = 0
		d.save()
		d.syncPets()
		d.timer()
	}

	others := map[string]spot{}
	for _, p := range d.pets {
		others[p.f.ID] = p.motion.Pos
	}
	cursor := mouseAt()
	pt := point{int32(cursor.X), int32(cursor.Y)}
	d.bubbleBoxes = d.bubbleBoxes[:0]
	ordered := make([]*companion, 0, len(d.pets))
	for _, p := range d.pets {
		ordered = append(ordered, p)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].f.ID < ordered[j].f.ID })
	toys := append([]familiar.Toy(nil), d.local.Objects...)
	for i, t := range toys {
		toys[i].Display = d.displayID(t.Display)
	}
	for _, p := range ordered {
		if p.f.Guest != nil && now.UnixMilli() >= p.f.Guest.LeaseAt {
			d.removePet(p)
			continue
		}
		if !p.leaving.IsZero() && now.After(p.leaving) {
			d.removePet(p)
			continue
		}
		screens, names := d.habitat(p.f.ID)
		if len(screens) == 0 {
			continue
		}
		s := scalePet(p.win)
		if d.mode() == "pen" {
			s = min(s, int(min(screens[0].Right-screens[0].Left, screens[0].Bottom-screens[0].Top)))
		}
		if s < 16 {
			continue
		}
		if p.size > 0 && p.size != s && d.drag.win != p.win {
			// Resize around the paws instead of the window corner.
			p.motion.Pos.X += float64(p.size-s) / 2
			p.motion.Pos.Y += float64(p.size - s)
		}
		p.size, p.text = s, naturalSize(p.win)
		if !p.petAt.IsZero() && now.After(p.petAt) {
			p.petAt = time.Time{}
			d.petAction(p, "pet")
		}
		w := world{Screens: screens, DisplayNames: names, Others: others, Cursor: &cursor, Toys: toys, Size: float64(s), Rate: d.settings.Movement}
		held := d.drag.win == p.win
		over := !held && p.leaving.IsZero() && d.touching(p, pt)
		if p.fond.feel(over, cursor, float64(s), clock, dt) && p.f.Guest == nil && !d.local.WorldPaused {
			d.petTouch(p, "stroke")
		}
		if held || !p.leaving.IsZero() {
			p.fond.stop()
		}
		if held && d.drag.gesture.dragging {
			p.motion.setPose(heldPose(p.f), clock)
		} else if !held && p.fond.active {
			p.hunting.stop(&p.motion, p.f, clock)
			p.motion.reconcile(w)
			p.motion.WasMoving = false
			p.motion.setPose(strokedPose(p.f), clock)
		} else if !held && d.hunts(p, w, cursor, clock, dt) {
		} else if !held && (!d.local.WorldPaused || clock < p.motion.SettleUntil) {
			p.motion.step(p.f, w, clock, dt)
		} else {
			p.motion.reconcile(w)
		}

		if !held && p.hunting.stage == "" && d.settings.Look && !d.local.WorldPaused && (p.motion.Pose == "standing" || p.motion.Pose == "looking around") {
			delta := int(pt.X) - (p.x + s/2)
			if (delta < -12 || delta > 12) && p.motion.FaceRight != (delta > 0) && clock >= p.motion.Turned {
				p.motion.FaceRight = delta > 0
				p.motion.Turned = clock + .52
			}
		}
		d.positionPet(p)
		hovered := p.opaque(int(pt.X)-p.x, int(pt.Y)-p.y)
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
	activity := p.f.Activity
	if d.drag.win == p.win && d.drag.gesture.dragging {
		activity = "being carried"
	}
	if p.lastActivity != activity {
		p.lastActivity = activity
		p.changed = now
	}
	speech := p.words
	if now.After(p.until) {
		speech = ""
		if p.f.Scene.SpokenAt > now.Unix()-readingTime(p.f.Scene.Speech) && p.f.SpeechMode != "disabled" {
			speech = p.f.Scene.Speech
		}
	}
	label := ""
	if mode == "always" || mode == "changes" && now.Sub(p.changed) < 5*time.Second || mode == "hover" && hover {
		label = p.f.Name + " · " + d.tr(activity)
	}
	if p.f.SpeechMode == "disabled" {
		speech = ""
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
	areas, _ := d.habitat(p.f.ID)
	if len(areas) == 0 {
		return
	}
	a := areas[p.motion.Monitor%len(areas)]
	work := rect{int32(a.Left), int32(a.Top), int32(a.Right), int32(a.Bottom)}
	width := min(int(work.R-work.L)-12, 4*p.text)
	pad := max(4, p.text/13)
	if label != p.label || p.layoutWidth != width || p.fontSize != p.text {
		if p.font != 0 {
			api(gdi, "DeleteObject", p.font)
		}
		p.fontSize = p.text
		p.font = api(gdi, "CreateFontW", uintptr(-int32(max(12, p.text/5))), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, ptr(u("Segoe UI")))
		dc := api(user, "GetDC", p.bubble)
		old := api(gdi, "SelectObject", dc, p.font)
		measure := func(s string) int {
			encoded := syscall.StringToUTF16(strings.ReplaceAll(s, "\x00", ""))
			var extent point
			api(gdi, "GetTextExtentPoint32W", dc, ptr(&encoded[0]), uintptr(len(encoded)-1), ptr(&extent))
			return int(extent.X)
		}
		p.lines = wrapText(label, max(1, width-pad*2), measure)
		lineH := max(15, p.text/4)
		if len(p.lines)*lineH+2*pad > min(int(work.B-work.T)/2, 8*lineH) {
			capacity := max(1, min(8, (int(work.B-work.T)/2-2*pad)/lineH))
			p.lines = p.lines[:min(capacity, len(p.lines))]
			p.lines[len(p.lines)-1] = p.lines[len(p.lines)-1] + "…"
			for measure(p.lines[len(p.lines)-1]) > width-pad*2 && len([]rune(p.lines[len(p.lines)-1])) > 1 {
				r := []rune(p.lines[len(p.lines)-1])
				p.lines[len(p.lines)-1] = string(r[:len(r)-2]) + "…"
			}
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
	candidate, visible := placeCaption(image.Rect(int(work.L), int(work.T), int(work.R), int(work.B)),
		image.Rect(x, y, x+p.bw, y+p.bh), d.bubbleBoxes)
	if !visible {
		api(user, "ShowWindow", p.bubble, 0)
		return
	}
	d.bubbleBoxes = append(d.bubbleBoxes, candidate)
	x, y = candidate.Min.X, candidate.Min.Y
	alpha := uintptr(245)
	if speech != "" && p.f.Scene.SpokenAt > 0 {
		elapsed := now.UnixMilli() - p.f.Scene.SpokenAt*1000
		alpha = uintptr(max(115, min(245, 115+int(elapsed)*130/300)))
	}
	api(user, "SetLayeredWindowAttributes", p.bubble, 0, alpha, 2)
	api(user, "SetWindowPos", p.bubble, 0, uintptr(x), uintptr(y), uintptr(p.bw), uintptr(p.bh), 0x54)
}
func readingTime(s string) int64 { return int64(max(5, min(28, 3+utf8.RuneCountInString(s)/15))) }
func (d *desk) useDarkTheme() bool {
	if d.local.Theme == "light" || d.local.Theme == "dark" {
		return d.local.Theme == "dark"
	}
	var key syscall.Handle
	path, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, syscall.KEY_QUERY_VALUE, &key) != nil {
		return false
	}
	defer syscall.RegCloseKey(key)
	name, _ := syscall.UTF16PtrFromString("AppsUseLightTheme")
	var value uint32
	n := uint32(4)
	return syscall.RegQueryValueEx(key, name, nil, nil, (*byte)(unsafe.Pointer(&value)), &n) == nil && value == 0
}

func (d *desk) paintBubble(hwnd uintptr, p *companion) {
	var ps paint
	dc := api(user, "BeginPaint", hwnd, ptr(&ps))
	defer api(user, "EndPaint", hwnd, ptr(&ps))
	background, ink, rim := uintptr(0xeef8f3), uintptr(0x333e26), uintptr(0x7b8b6d)
	if d.useDarkTheme() {
		background, ink, rim = 0x2b321e, 0xedf6ec, 0xaeb99c
	}
	fill(dc, rect{0, 0, int32(p.bw), int32(p.bh)}, rim)
	fill(dc, rect{1, 1, int32(p.bw - 1), int32(p.bh - 1)}, background)
	old := api(gdi, "SelectObject", dc, p.font)
	defer api(gdi, "SelectObject", dc, old)
	api(gdi, "SetBkMode", dc, 1)
	api(gdi, "SetTextColor", dc, ink)
	pad := max(4, p.text/13)
	for i, s := range p.lines {
		b := syscall.StringToUTF16(strings.ReplaceAll(s, "\x00", ""))
		api(gdi, "TextOutW", dc, uintptr(pad), uintptr(pad+i*max(15, p.text/4)), ptr(&b[0]), uintptr(len(b)-1))
	}
}
func (d *desk) removePet(p *companion) {
	captureChanged(d, p.win)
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

func (p *companion) carryRect() rect {
	s := int32(p.size)
	n := s / 4
	mx, my := p.motion.anchor("mouth")
	if p.artMode != "classic" && p.artMode != "" {
		at := artMouth(p.look().now, p.size, p.motion.FaceRight)
		mx, my = 32*at.X/p.size, 32*at.Y/p.size
	}
	x := max(0, min(s-n, int32(mx)*s/32-n/2))
	y := max(0, min(s-n, int32(my)*s/32-n/4))
	return rect{x, y, x + n, y + n}
}
func (p *companion) opaque(x, y int) bool {
	if p.artMode != "classic" && p.artMode != "" {
		if p.look().touchable(x, y, p.size, p.motion.FaceRight) {
			return true
		}
	} else if p.motion.opaqueSpecies(x, y, p.size, p.f.Species) {
		return true
	}
	if t := p.f.Scene.Carry; t != nil {
		b := p.carryRect()
		return objectOpaque(*t, int(b.R-b.L), x-int(b.L), y-int(b.T))
	}
	return false
}
