package familiar

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"sort"
	"strconv"
)

type PixelCollection struct {
	Enabled, ScreenConsent bool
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
	if json.Unmarshal([]byte(text), &v) != nil || !contains([]string{"procedural", "image", "wallpaper", "screen"}, v.Source) || v.Stored < 0 || v.Stored > 48 || v.Interval < 30 || v.Interval > 86400 || !(v.Size == 4 || v.Size == 8 || v.Size == 16 || v.Size == 32) {
		return v, errors.New("invalid pixel collection settings")
	}
	if v.Source == "screen" && v.ScreenConsent && v.Size != 8 {
		return v, errors.New("select the 8×8 fragment size for screen sampling")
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

type PixelStatus struct {
	Source, Reason           string
	Enabled, Available       bool
	ScreenSupported          bool
	ScreenPermission         bool
	ScreenConsent            bool
	Eligible, Count          int
	LastAttempt, LastSuccess int64
}

func pixelStatus(d *Durable) PixelStatus {
	v := d.PixelStatus
	cfg := pixelCollection(d)
	v.Source, v.Enabled = cfg.Source, cfg.Enabled
	v.Eligible, v.Count = 0, 0
	for _, p := range d.ImagePatches[cfg.Source] {
		if p.Size == cfg.Size && !pixelDuplicate(d, p.RGB) {
			v.Eligible++
		}
	}
	for _, t := range d.Objects {
		if t.Kind == "pixel" {
			v.Count++
		}
	}
	for _, p := range d.Projects {
		v.Count += len(p.Decoration)
	}
	for _, w := range d.Work {
		if w.Kind != "pixel-collect" {
			continue
		}
		switch w.Phase {
		case "pixel-approach":
			v.Reason = "Approaching the selected patch."
		case "pixel-inspect":
			v.Reason = "Inspecting the patch."
		case "pixel-copy":
			v.Reason = "Collecting the patch."
		}
		break
	}
	v.ScreenConsent = cfg.ScreenConsent
	if cfg.Source == "screen" && !cfg.ScreenConsent {
		v.Reason = "Screen sampling is off. Procedural textures are available."
	}
	v.ScreenSupported = screenSamplingPlatform()
	v.ScreenPermission = runtime.GOOS == "android" && v.ScreenSupported
	v.Available = cfg.Source == "procedural" || v.Eligible > 0
	return v
}
func startPixelWork(d *Durable, f *Familiar, l *Life) bool {
	return requestPixelWork(d, f, l, false) == nil
}
func requestPixelWork(d *Durable, f *Familiar, l *Life, manual bool) error {
	cfg := pixelCollection(d)
	cfg.Colour = fragmentPreference(cfg, *f, *l)
	fail := func(reason string) error {
		d.PixelStatus.Reason = reason
		return errors.New(reason)
	}
	switch {
	case !manual && (!cfg.Enabled || !worldSettings(d).Autonomous):
		return fail("Autonomous collection is disabled.")
	case worldSettings(d).Paused:
		return fail("The virtual world is paused.")
	case !manual && !ambientDesktopRoom(d, "pixel"):
		return fail("Desktop collection is waiting for existing objects to be used.")
	case !manual && (householdKind(d, "pixel") >= max(6, min(30, len(d.Residents)*4)) || collectionPressure(d).Overall >= 90):
		return fail("The household is using its existing fragments.")
	case !manual && d.LastPixel+int64(cfg.Interval) > now():
		return fail("Collection is waiting for its interval.")
	case l.Partner != "" || l.Session != "" || d.Work[f.ID].Kind != "":
		return fail("The familiar is busy.")
	case l.Energy < 35:
		return fail("The familiar needs rest.")
	case !manual && (cfg.Source == "procedural" && f.Schedule.Activity != "exploring" || !contains([]string{"exploring", "observing", "observing hardware", "sitting", "standing", "looking around", "thinking", "idle", "happy"}, f.Schedule.Activity)):
		return fail("Waiting for a suitable activity.")
	case !canCreateObject(d, "pixel"):
		return fail(looseCapacity(d, "pixel", "").Error())
	}
	for _, w := range d.Work {
		if w.Kind == "pixel-collect" {
			return fail("A collection is already in progress.")
		}
	}
	for _, t := range d.Objects {
		if t.Kind == "pixel" && d.Work[t.Actor].Kind == "tidy" {
			return fail("A fragment is being carried home.")
		}
	}
	d.PixelStatus.LastAttempt = now()
	candidates := append([]ImagePatch(nil), d.ImagePatches[cfg.Source]...)
	sort.SliceStable(candidates, func(i, j int) bool {
		return patchScore(candidates[i], cfg.Colour) > patchScore(candidates[j], cfg.Colour)
	})
	seed := seedOf(f.ID, f.Schedule.Steps)
	x, y := 180+int(seed%650), 400+int(seed/900%455)
	ref := ""
	if cfg.Source == "screen" && cfg.ScreenConsent && screenSamplingPlatform() {
		at, display := residentLocation(d, f.ID)
		d.Work[f.ID] = Work{Kind: "pixel-collect", Phase: "pixel-screen", Source: "screen", Object: id(),
			X: at[0], Y: at[1], ToX: at[0], ToY: at[1], Display: display, Expires: now() + 9}
		d.LastPixel = now()
		d.PixelStatus.Reason = "Looking for a nearby screen texture."
		f.Schedule.Next = now() + 3
		return nil
	}
	if cfg.Source != "procedural" && cfg.Source != "screen" {
		for _, p := range candidates {
			if p.Size == cfg.Size && !pixelDuplicate(d, p.RGB) {
				ref = digest([]byte(p.RGB))
				x, y = p.X, p.Y
				break
			}
		}
		if ref == "" {
			if len(candidates) == 0 {
				return fail("Approve an image or wallpaper first.")
			}
			return fail("No unused patches match the configured fragment size.")
		}
	}
	leaveHouse(d, f.ID)
	start := d.Positions[f.ID]
	d.Work[f.ID] = Work{Kind: "pixel-collect", Phase: "pixel-approach", Object: ref, Source: cfg.Source, CommunityArt: !manual && (cfg.Source == "procedural" || cfg.Source == "screen") && communityArtAcceptsLoose(d), X: start[0], Y: start[1], ToX: x, ToY: y}
	chooseActivity(f, l, "exploring", "notice an interesting texture", "I spotted a patch of colour.", 3)
	d.LastPixel = now()
	d.PixelStatus.Reason = "Approaching the selected patch."
	return nil
}

func collectPixelWork(d *Durable, f *Familiar, l *Life, w Work, host string) {
	if w.Phase == "pixel-screen" && w.Expires > now() {
		f.Schedule.Next = now() + 3
		return
	}
	if w.Phase == "pixel-screen" {
		w.Object = ""
	}
	if w.Phase == "pixel-approach" {
		var x, y bool
		w.X, x = approach(w.X, w.ToX)
		w.Y, y = approach(w.Y, w.ToY)
		d.Positions[f.ID] = [2]int{w.X, w.Y}
		if x && y {
			w.Phase = "pixel-inspect"
			d.PixelStatus.Reason = "Inspecting the patch."
			taskActivity(f, l, "inspecting object", "inspect the colours", "I am looking closely at a texture.")
		}
		d.Work[f.ID] = w
		return
	}
	if w.Phase == "pixel-inspect" {
		w.Phase = "pixel-copy"
		d.Work[f.ID] = w
		d.PixelStatus.Reason = "Collecting the patch."
		taskActivity(f, l, "gathering pixels", "copy the selected fragment", "I am collecting this pattern.")
		return
	}
	delete(d.Work, f.ID)
	cfg := pixelCollection(d)
	if !canCreateObject(d, "pixel") {
		d.PixelStatus.Reason = looseCapacity(d, "pixel", "").Error()
		return
	}
	if w.Source != "" && cfg.Source != w.Source {
		d.PixelStatus.Reason = "The selected source changed."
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
			d.PixelStatus.Reason = "The patch is unavailable or was already collected."
			return
		}
		c.Value, c.Reserve = "pixel-import", true
	}
	source := "procedural"
	if c.Value == "pixel-import" {
		source = cfg.Source
	}
	finishPixelWork(d, f, l, w, host, c, source)
}

func finishPixelWork(d *Durable, f *Familiar, l *Life, w Work, host string, c Command, source string) {
	cfg := pixelCollection(d)
	t, e := placePixel(d, c, host)
	if e != nil {
		return
	}
	if t.Pixels == "" {
		delete(d.Objects, t.ID)
		return
	}
	t.Discovered, t.FoundBy = now(), f.Name
	learn(l, "collect", 1)
	if t.Pixels != "" {
		palette := []string{"c96259", "d1ad55", "60a77e", "629bbd", "9876bd"}
		patch := ImagePatch{RGB: t.Pixels, Size: t.PixelSize}
		sort.SliceStable(palette, func(i, j int) bool { return patchScore(patch, palette[i]) > patchScore(patch, palette[j]) })
		learn(l, "colour/"+palette[0], 2)
	}
	d.PixelStatus.LastSuccess = t.Discovered
	d.PixelStatus.Reason = "A fragment was collected."
	t.PixelSource = source
	t.Display = w.Display
	if source == "screen" {
		t.ResourceOrigin = host
	}
	d.Objects[t.ID] = t
	d.Cycle.PixelFinds++
	f.remember("discovery", "Found a patch of colour.", t.ID, "private")
	chooseActivity(f, l, "happy", "collect the coloured fragment", "I found an interesting pattern.", 7)
	sayEvent(f, l, "That colour would look nice in my house.", "Diese Farbe würde gut in mein Haus passen.", true)
	p, ok := nearbyHouse(d, Toy{Owner: f.ID, X: t.X, Y: t.Y})
	if cfg.Stored > 0 && ok && !(w.CommunityArt && looseGalleryTile(t)) && storedRoom(d, p.ID, "pixel") {
		if beginWork(d, f, l, t, p.ID, "tidy") == nil {
			d.PixelStatus.Reason = "Carrying the fragment home."
		}
	}
}
func screenSamplingPlatform() bool {
	return runtime.GOOS == "windows" && (runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64") ||
		runtime.GOOS == "android" && os.Getenv("FAMILIAR_ANDROID_SCREEN_CAPTURE") == "1"
}

func fragmentPreference(cfg PixelCollection, f Familiar, l Life) string {
	if cfg.Colour != "" {
		return cfg.Colour
	}
	keys := []string{"c96259", "d1ad55", "60a77e", "629bbd", "9876bd"}
	colour, best := "", -1
	for _, key := range keys {
		score := l.Habits["colour/"+key]*3 + int(seedOf(f.ID+f.Personality+key, 0)%6)
		if score > best {
			best, colour = score, key
		}
	}
	return colour
}

type ScreenSampleRequest struct {
	Resident, Token string
	Allowed         bool
}

func (h *Host) screenSample(c Command) (any, error) {
	if !screenSamplingPlatform() {
		return nil, errors.New("screen sampling is unavailable on this platform")
	}
	if c.Value == "request" {
		var request ScreenSampleRequest
		h.DB.view(func(d *Durable) {
			cfg := pixelCollection(d)
			if !cfg.ScreenConsent || cfg.Source != "screen" {
				return
			}
			request.Allowed = true
			if worldSettings(d).Paused {
				return
			}
			for fid, w := range d.Work {
				if w.Phase == "pixel-screen" && w.Expires > now() {
					request = ScreenSampleRequest{Resident: fid, Token: w.Object, Allowed: true}
					break
				}
			}
		})
		if c.Reserve {
			h.screenCaptureSeen.Store(now())
		} else {
			h.screenCaptureSeen.Store(0)
		}
		return request, nil
	}
	var candidates []string
	if c.Value != "sample" || len(c.Text) > 3200 || json.Unmarshal([]byte(c.Text), &candidates) != nil || len(candidates) > 8 {
		return nil, errors.New("invalid screen sampling response")
	}
	for _, rgb := range candidates {
		if len(rgb) != 8*8*6 {
			return nil, errors.New("screen samples must contain 64 RGB pixels")
		}
		if _, err := hex.DecodeString(rgb); err != nil {
			return nil, errors.New("invalid screen RGB data")
		}
	}
	return nil, h.DB.update(func(d *Durable) error {
		cfg := pixelCollection(d)
		f, w := d.Residents[c.ID], d.Work[c.ID]
		if f.ID == "" || h.residentHeld(c.ID) || w.Phase != "pixel-screen" || w.Object != c.Other || w.Expires <= now() ||
			worldSettings(d).Paused || cfg.Source != "screen" || !cfg.ScreenConsent {
			return errors.New("screen sample request expired")
		}
		l := f.life()
		delete(d.Work, f.ID)
		command := Command{Value: "pixel-generate", Name: "8", X: w.ToX, Y: w.ToY}
		source := "procedural"
		if len(candidates) > 0 {
			rgb := chooseScreenSample(d, cfg, f, l, candidates)
			if rgb == "" {
				d.PixelStatus.Reason = "The familiar passed over these screen textures."
				return nil
			}
			command.Value, command.Text, command.Reserve = "pixel-import", rgb, true
			source = "screen"
		}
		finishPixelWork(d, &f, &l, w, h.ID, command, source)
		f.setLife(l)
		if !stateFits(d.Config, f) {
			return errors.New("collection exceeds resident state quota")
		}
		d.Residents[f.ID] = f
		return nil
	})
}

func chooseScreenSample(d *Durable, cfg PixelCollection, f Familiar, l Life, candidates []string) string {
	colour := fragmentPreference(cfg, f, l)
	best, chosen := 0, ""
	for _, rgb := range candidates {
		if pixelDuplicate(d, rgb) {
			continue
		}
		patch := ImagePatch{RGB: rgb, Size: 8}
		preference, contrast := patchScore(patch, colour), patchScore(patch, "")
		minPreference := 655 - 2*taste(f, "collect")
		if preference-contrast < minPreference && (contrast < 16 || !character(f, "curious", "neugierig", "creative", "kreativ")) {
			continue
		}
		if score := preference + contrast; score > best {
			best, chosen = score, rgb
		}
	}
	return chosen
}

func housePixelRoom(d *Durable, pid string) bool {
	return pixelSlotsAvailable(d, pid) > 0
}

func pixelSlotsAvailable(d *Durable, pid string) int {
	count := len(mosaicReservations(d, pid, ""))
	for _, t := range houseItems(d, pid, "") {
		if t.Kind == "pixel" {
			count++
		}
	}
	base := pixelCollection(d).Stored
	if base == 0 {
		return 0
	}
	p := d.Projects[pid]
	if gallery(p) {
		base = max(base, 12)
	}
	return max(0, min(32, base+benefitsFor(p, condition(p).Level).DecorSlots)-count)
}
