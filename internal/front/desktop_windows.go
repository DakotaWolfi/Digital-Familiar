//go:build windows && (amd64 || arm64)

package front

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"

	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	legal "collar.pet/familiar"
	"collar.pet/familiar/internal/familiar"
	"collar.pet/familiar/internal/locale"
	"collar.pet/familiar/internal/update"
)

var user = syscall.NewLazyDLL("user32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")
var shell = syscall.NewLazyDLL("shell32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")

func api(d *syscall.LazyDLL, n string, args ...uintptr) uintptr {
	r, _, _ := d.NewProc(n).Call(args...)
	return r
}
func u(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}
func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }
type msg struct {
	H       uintptr
	M       uint32
	W, L    uintptr
	Time    uint32
	Pt      point
	Private uint32
}
type wc struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}
type notify struct {
	Size                uint32
	H                   uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	Title               [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	Balloon             uintptr
}
type paint struct {
	DC                   uintptr
	Erase                int32
	Paint                rect
	Restore, Incremental int32
	Reserved             [32]byte
}
type bitmap struct {
	Size               uint32
	Width, Height      int32
	Planes, Bits       uint16
	Compression, Bytes uint32
	X, Y               int32
	Used, Important    uint32
}
type prefs struct {
	presentation
	TextMode                                   string
	Movement                                   float64
	DesktopScale                               int
	Companions, ClickThrough, Top, Quiet, Look bool
	FPS                                        int
}
type companion struct {
	reducedMotion                       bool
	drawFailures                        int
	artMode                             string
	motion                              motion
	bubble, font                        uintptr
	label, lastActivity                 string
	layoutWidth, fontSize, size, bw, bh int
	lines                               []string
	changed, leaving                    time.Time
	petAt                               time.Time
	f                                   familiar.Resident
	win                                 uintptr
	x, y, screen                        int
	age                                 int
	facing                              bool
	words                               string
	until                               time.Time
}
type choice struct {
	f    familiar.Resident
	host familiar.Peer
}
type result struct {
	screenSample      *familiar.ScreenSampleRequest
	applicationAction string
	scene             *familiar.Summary
	newUpdate         string
	placed            string
	pet, speech       string
	fleet             *familiar.Fleet
	local             *familiar.Summary
	report            *familiar.Report
	message           string
	refresh           bool
	fleetDone         bool
	stopRuntime       bool
}
type desk struct {
	layer                         desktopLayer
	bubbleBoxes                   []image.Rectangle
	language                      string
	blink                         int64
	pen                           uintptr
	drag                          desktopDrag
	placements                    chan familiar.Command
	pendingToys                   map[string]familiar.Toy
	displays                      []familiar.DisplayInfo
	displayLabels                 []uintptr
	lastIdentify                  int64
	lastUpdateCheck               time.Time
	notifiedUpdate                string
	toys                          map[uintptr]familiar.Toy
	bubbles                       map[uintptr]*companion
	lastFrame                     time.Time
	pelts                         map[string][]byte
	main, combo, status, instance uintptr
	dir, exe                      string
	ep                            familiar.LocalEndpoint
	ch                            chan result
	done                          chan struct{}
	settings                      prefs
	menu                          []choice
	local                         familiar.Summary
	pets                          map[uintptr]*companion
	monitors                      []rect
	tray                          notify
	pixels                        []byte
	refreshing, fleetRefreshing   bool
	lastVisibilityLog             time.Time
	windowFaults                  int
	restart                       bool
	lastPoll                      time.Time
	sessionEnding                 bool
}

var app *desk

const (
	ownerMsg = 0x8000 + 41
	trayMsg  = ownerMsg + 1
)

func send(h uintptr, m uint32, w, l uintptr) uintptr {
	return api(user, "SendMessageW", h, uintptr(m), w, l)
}
func setText(h uintptr, s string)    { api(user, "SetWindowTextW", h, ptr(u(s))) }
func (d *desk) tr(key string) string { return locale.Text(d.language, key) }
func (d *desk) button(label string, id, x, y, w int) {
	d.control("BUTTON", label, id, x, y, w, 34, 0x10000)
}
func (d *desk) control(class, label string, id, x, y, w, h int, style uintptr) uintptr {
	win := api(user, "CreateWindowExW", 0, ptr(u(class)), ptr(u(d.tr(label))), 0x50000000|style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), d.main, uintptr(id), d.instance, 0)
	send(win, 0x30, api(gdi, "GetStockObject", 17), 1)
	return win
}
func (d *desk) configureMain() {
	d.control("STATIC", "Familiar and current residence", 0, 18, 15, 580, 24, 0)
	d.combo = d.control("COMBOBOX", "", 0, 18, 40, 560, 270, 0x10003|0x200000)
	d.button("Return Home", 101, 18, 88, 140)
	d.button("Prepare to Leave", 102, 166, 88, 155)
	d.button("Interact", 103, 329, 88, 105)
	d.button("Dashboard", 104, 442, 88, 136)
	d.button("Evacuation", 105, 18, 132, 140)
	d.button("Companion options", 107, 329, 132, 249)
	d.button("About", 229, 18, 225, 100)
	d.button("Virtual workspace", 238, 128, 225, 153)
	d.status = d.control("STATIC", "Finding residents…", 0, 18, 175, 558, 45, 0)
}
func (d *desk) post(r result) {
	select {
	case d.ch <- r:
		api(user, "PostMessageW", d.main, ownerMsg, 0, 0)
	case <-d.done:
	}
}
func (d *desk) request(c familiar.Command, out any) error {
	ctx, stop := context.WithTimeout(context.Background(), 55*time.Second)
	defer stop()
	return familiar.Control(ctx, d.ep, c, out)
}
func (d *desk) poll() {
	if d.refreshing {
		return
	}
	d.refreshing = true
	d.lastPoll = time.Now()
	screenReady := d.mode() == "free" && len(d.pets) > 0 && len(d.displays) > 0 && d.displays[0].Device != ""
	if time.Since(d.lastUpdateCheck) > 15*time.Second {
		d.lastUpdateCheck = time.Now()
		go func() {
			var report update.Status
			if d.request(familiar.Command{Action: "update-status"}, &report) == nil && report.Preferences.Notify && report.Latest != nil {
				d.post(result{newUpdate: report.Latest.Version})
			}
		}()
	}
	go func() {
		var state familiar.Summary
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		if err := familiar.Control(ctx, d.ep, familiar.Command{Action: "status"}, &state); err != nil {
			d.post(result{message: err.Error(), refresh: true})
			return
		}
		d.post(result{local: &state, refresh: true})
		var lifecycle familiar.LocalLifecycle
		if d.request(familiar.Command{Action: "local-lifecycle"}, &lifecycle) == nil && lifecycle.ApplicationAction != "" {
			if lifecycle.ApplicationAction != "restart-frontend" || d.request(familiar.Command{Action: "local-application", Value: "frontend-ack"}, nil) == nil {
				d.post(result{applicationAction: lifecycle.ApplicationAction})
			}
			return
		}
		var request familiar.ScreenSampleRequest
		if d.request(familiar.Command{Action: "local-screen-sample", Value: "request", Reserve: screenReady}, &request) == nil && request.Token != "" {
			d.post(result{screenSample: &request})
		}
	}()
	if d.fleetRefreshing {
		return
	}
	d.fleetRefreshing = true
	go func() {
		var fleet familiar.Fleet
		if d.request(familiar.Command{Action: "fleet"}, &fleet) != nil {
			d.post(result{fleetDone: true})
			return
		}
		d.post(result{fleet: &fleet, fleetDone: true})
	}()
}
func (d *desk) selected() *choice {
	n := int(send(d.combo, 0x147, 0, 0))
	if n < 0 || n >= len(d.menu) {
		return nil
	}
	return &d.menu[n]
}
func (d *desk) web(id string) { d.webPage(id, "") }
func (d *desk) webPage(id, page string) {
	addr := "/"
	if id != "" {
		addr += "?id=" + url.QueryEscape(id)
	}
	if page != "" {
		if id == "" {
			addr += "?"
		} else {
			addr += "&"
		}
		addr += page
	}
	d.openDashboardPath(addr)
}
func (d *desk) openDashboardPath(path string) {
	addr := d.ep.URL + path + "#key=" + url.QueryEscape(d.ep.Token)
	api(shell, "ShellExecuteW", d.main, ptr(u("open")), ptr(u(addr)), 0, 0, 1)
}
func (d *desk) action(id int) {
	switch id {
	case 104, 200:
		d.web("")
		return
	case 105:
		d.webPage("", "page=travel&shutdown=1")
		return
	case 250, 251, 252, 253, 254, 255, 256:
		d.settings.DesktopScale = 50 + (id-250)*25
		d.save()
		d.syncToys()
		d.animate()
		return
	case 242:
		d.screens()
		for _, p := range d.pets {
			d.removePet(p)
		}
		d.syncPets()
		d.timer()
		d.poll()
		setText(d.status, d.tr("Desktop visibility checked. Hidden settings were kept."))
		return
	case 243:
		d.restart = true
		api(user, "DestroyWindow", d.main)
		return
	case 244:
		d.stopFromTray()
		return
	case 245:
		d.webPage("", "page=diagnostics")
		return
	case 246, 247:
		message := "Install a stable launcher and Start menu shortcut? Existing executables and familiar data will be kept."
		if id == 247 {
			message = "Install a stable launcher with Start menu and desktop shortcuts? Existing executables and familiar data will be kept."
		}
		if api(user, "MessageBoxW", d.main, ptr(u(d.tr(message))), ptr(u("Digital Familiar")), 0x124) != 6 {
			return
		}
		go func(desktop bool) {
			message := "Windows shortcuts are ready."
			if err := InstallShortcut(d.dir, d.exe, desktop); err != nil {
				message = err.Error()
			}
			d.post(result{message: message})
		}(id == 247)
		return
	case 107:
		d.popup(false)
		return
	case 220, 221, 222, 223, 224:
		d.settings.TextMode = []string{"always", "changes", "hover", "speech", "hidden"}[id-220]
	case 225, 226, 227:
		d.settings.Movement = []float64{.55, 1, 1.6}[id-225]
	case 230, 231, 232:
		d.settings.Mode = map[int]string{230: "free", 231: "pen", 232: "hidden"}[id]
		d.settings.Companions = true
		d.settings.Quiet = false
		d.settings.QuietUntil = 0
	case 233:
		if d.settings.QuietUntil > time.Now().Unix() {
			d.settings.QuietUntil = 0
		} else {
			d.settings.QuietUntil = time.Now().Add(10 * time.Minute).Unix()
		}
	case 234:
		setText(d.status, "Drag visible familiars and virtual objects. Click-through makes overlays passive.")
		return
	case 235:
		if s := d.selected(); s != nil {
			d.togglePet(s.f.ID)
		}
		return
	case 236:
		d.settings.HiddenFamiliars = nil
	case 237:
		value := "pause-world"
		if d.local.WorldPaused {
			value = "resume-world"
		}
		d.worldCommand(familiar.Command{Value: value})
		return
	case 239:
		d.webPage("", "cleanup=1")
		return
	case 241:
		d.webPage("", "habitat=1")
		return
	case 240:
		d.selectWallpaper()
		return
	case 238:
		d.webPage("", "world=1")
		return
	case 229:
		d.webPage("", "about=1")
		return
	case 228:
		d.web("")
		return
	case 201:
		d.settings.Companions = !d.settings.Companions
	case 202:
		d.settings.ClickThrough = !d.settings.ClickThrough
	case 203:
		d.settings.Top = !d.settings.Top
		d.save()
		d.updateDesktopLayer(true)
		return
	case 204:
		d.settings.Quiet = !d.settings.Quiet
	case 205:
		d.settings.Look = !d.settings.Look
	case 206, 207, 208, 213:
		d.settings.FPS = map[int]int{206: 6, 207: 18, 208: 30, 213: 0}[id]
	case 209, 210:
		launcher := update.WindowsLauncher(d.dir)
		if id == 209 {
			if _, err := os.Stat(launcher); err != nil {
				setText(d.status, d.tr("Install the Start menu shortcut before enabling automatic startup."))
				return
			}
		}
		args := []string{"add", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "DigitalFamiliar", "/t", "REG_SZ", "/d", fmt.Sprintf(`"%s" --dir "%s" gui`, launcher, d.dir), "/f"}
		if id == 210 {
			args = []string{"delete", args[1], "/v", "DigitalFamiliar", "/f"}
		}
		cmd := exec.Command("reg.exe", args...)
		quiet(cmd)
		if e := cmd.Run(); e != nil {
			setText(d.status, "Startup setting: "+e.Error())
		} else {
			setText(d.status, "Startup setting saved.")
		}
		return
	case 211:
		api(user, "DestroyWindow", d.main)
		return
	case 212:
		if s := d.selected(); s != nil {
			d.action(101)
		} else {
			d.action(200)
		}
		return
	default:
		s := d.selected()
		if s == nil {
			d.action(200)
			setText(d.status, "Select a familiar on a paired host first.")
			return
		}
		if id == 103 {
			d.web(s.f.ID)
			return
		}
		action := "return-home"
		if id == 102 {
			action = "prepare-to-leave"
		}
		setText(d.status, "Locating "+s.f.Name+" and checking the destination…")
		go func(fid, action string) {
			var r familiar.Report
			e := d.request(familiar.Command{Action: action, ID: fid}, &r)
			if e != nil {
				d.post(result{message: e.Error()})
				return
			}
			d.post(result{report: &r})
		}(s.f.ID, action)
		return
	}
	d.endPointer(false)
	d.save()
	for _, p := range d.pets {
		d.removePet(p)
	}
	d.syncPets()
	d.timer()
}
func (d *desk) save() {
	b, _ := json.Marshal(d.settings)
	f, e := os.CreateTemp(d.dir, ".desktop-prefs-")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil && closeErr == nil {
		_ = os.Rename(f.Name(), filepath.Join(d.dir, "desktop.json"))
	}
}
func (d *desk) popup(tray bool) {
	m := api(user, "CreatePopupMenu")
	defer api(user, "DestroyMenu", m)
	add := func(id int, txt string, on bool) {
		var flags uintptr
		if on {
			flags = 8
		}
		api(user, "AppendMenuW", m, flags, uintptr(id), ptr(u(d.tr(txt))))
	}
	if tray {
		add(200, "Open Digital Familiar", false)
		add(212, "Return Home", false)
		add(102, "Prepare to Leave", false)
		add(105, "Evacuation…", false)
	}
	p := d.settings
	for i, v := range []string{"Always show activity", "Show activity changes", "Show on hover", "Speech only", "Hide all text"} {
		add(220+i, v, p.TextMode == []string{"always", "changes", "hover", "speech", "hidden"}[i])
	}
	for i, v := range []string{"Gentle movement", "Balanced movement", "Lively movement"} {
		add(225+i, v, p.Movement == []float64{.55, 1, 1.6}[i])
	}
	add(229, "About Digital Familiar…", false)
	add(228, "Network diagnostics and host controls…", false)
	add(230, "Free roam", d.mode() == "free")
	add(231, "Confined pen", d.mode() == "pen")
	add(232, "Hide desktop world", d.mode() == "hidden")
	label := "Quiet for 10 minutes"
	if d.mode() == "quiet" {
		label = "End temporary quiet"
	}
	add(233, label, d.mode() == "quiet")
	add(234, "Desktop mouse controls", false)
	add(235, "Show or hide selected familiar", false)
	add(236, "Show all familiars", false)
	if d.local.WorldPaused {
		add(237, "Resume simulation", false)
	} else {
		add(237, "Pause simulation", false)
	}
	add(238, "Virtual workspace and inventory…", false)
	add(239, "Desktop cleanup", false)
	add(240, "Use current wallpaper", false)
	add(241, "Desktop monitor habitat", false)
	add(202, "Click through", p.ClickThrough)
	add(203, "Always on top", p.Top)
	scale := api(user, "CreatePopupMenu")
	for i := 0; i < 7; i++ {
		percent := 50 + i*25
		flags := uintptr(0)
		if percent == desktopScale(p.DesktopScale) {
			flags = 8
		}
		api(user, "AppendMenuW", scale, flags, uintptr(250+i), ptr(u(fmt.Sprintf("%d%%", percent))))
	}
	api(user, "AppendMenuW", m, 0x10, scale, ptr(u(d.tr("Desktop visual scale"))))
	add(204, "Distraction-free", p.Quiet)
	add(205, "Look toward cursor", p.Look)
	add(213, "Adaptive animation frequency", p.FPS == 0)
	add(206, "6 frames per second", p.FPS == 6)
	add(207, "18 frames per second", p.FPS == 18)
	add(208, "30 frames per second", p.FPS == 30)
	add(246, "Install Start menu shortcut…", false)
	add(247, "Install Start menu and desktop shortcuts…", false)
	add(209, "Start with Windows", false)
	add(210, "Disable automatic startup", false)
	if tray {
		add(242, "Repair desktop visibility", false)
		add(245, "Desktop diagnostics", false)
		add(243, "Restart desktop interface", false)
		add(211, "Close desktop interface", false)
		add(244, "Stop application and runtime…", false)
	}
	var pt point
	api(user, "GetCursorPos", ptr(&pt))
	api(user, "SetForegroundWindow", d.main)
	n := api(user, "TrackPopupMenu", m, 0x102, uintptr(pt.X), uintptr(pt.Y), 0, d.main, 0)
	if n != 0 {
		d.action(int(n))
	}
}
func (d *desk) balloon(s string) {
	if d.mode() == "quiet" || d.settings.Quiet {
		return
	}
	d.tray.Flags = 16
	d.tray.Info = [256]uint16{}
	copy(d.tray.Info[:], syscall.StringToUTF16(strings.ReplaceAll(s, "\x00", "")))
	copy(d.tray.Title[:], syscall.StringToUTF16("Digital Familiar"))
	d.tray.InfoFlags = 1
	api(shell, "Shell_NotifyIconW", 1, ptr(&d.tray))
}
func (d *desk) update(r result) {
	if r.pet != "" {
		for _, p := range d.pets {
			if p.f.ID == r.pet {
				p.words = r.speech
				p.until = time.Now().Add(time.Duration(readingTime(r.speech)) * time.Second)
			}
		}
		d.lastPoll = time.Time{}
		return
	}
	if r.refresh {
		d.refreshing = false
	}
	if r.fleetDone {
		d.fleetRefreshing = false
	}
	if r.local != nil {
		d.applyScene(*r.local)
	}
	if r.screenSample != nil {
		d.sampleScreen(*r.screenSample)
	}
	if r.applicationAction != "" {
		d.restart = r.applicationAction == "restart-frontend"
		api(user, "DestroyWindow", d.main)
		return
	}
	if r.stopRuntime {
		api(user, "DestroyWindow", d.main)
		return
	}
	if r.message != "" {
		setText(d.status, d.tr(r.message))
		return
	}
	if r.report != nil {
		lines := []string{}
		for _, p := range r.report.Items {
			line := p.Phase
			if p.Detail != "" {
				line += ": " + p.Detail
			}
			lines = append(lines, line)
		}
		status := "Transfer incomplete"
		if r.report.Ready {
			status = "Ready"
		}
		if r.report.SafeShutdown {
			status = "Safe to shut down"
		}
		s := status + "  " + strings.Join(lines, " / ")
		setText(d.status, s)
		d.balloon(s)
		d.poll()
		return
	}
	if r.fleet == nil {
		return
	}
	prev := ""
	if s := d.selected(); s != nil {
		prev = s.f.ID
	}
	send(d.combo, 0x14b, 0, 0)
	d.menu = nil
	for _, s := range r.fleet.Online {
		for _, f := range s.Residents {
			d.menu = append(d.menu, choice{f, s.Host})
		}
	}
	sort.Slice(d.menu, func(i, j int) bool { return d.menu[i].f.Name < d.menu[j].f.Name })
	sel := 0
	for i, v := range d.menu {
		send(d.combo, 0x143, 0, ptr(u(v.f.Name+"  —  "+v.host.Name)))
		if v.f.ID == prev {
			sel = i
		}
	}
	send(d.combo, 0x14e, uintptr(sel), 0)
}

func (d *desk) applyScene(state familiar.Summary) {
	old := d.local
	if !reflect.DeepEqual(old.Desktop, state.Desktop) {
		d.endPointer(false)
	}
	if old.Theme != state.Theme {
		for hwnd := range d.bubbles {
			api(user, "InvalidateRect", hwnd, 0, 0)
		}
	}
	d.local = state
	d.showDisplayLabels(state.IdentifyDisplays)
	d.language = state.Language
	if old.Host.ID == "" {
		setText(d.status, fmt.Sprintf("%s · %d local residents · %d available slots", d.local.Host.Name, d.local.Current, d.local.Available))
	} else if old.Current != d.local.Current {
		d.balloon(fmt.Sprintf("%d residents on %s", d.local.Current, d.local.Host.Name))
	}
	d.syncPets()
	if old.Graphics != d.local.Graphics {
		for win := range d.toys {
			api(user, "InvalidateRect", win, 0, 0)
		}
	}
	d.timer()
}
func (d *desk) timer() {
	fps := d.settings.FPS
	if fps == 0 {
		fps = d.local.Performance.FPS
	}
	fps = artworkFPS(d.local.Graphics, fps)
	if len(d.pets) == 0 {
		fps = 1
	}
	api(user, "SetTimer", d.main, 1, uintptr(1000/max(1, min(60, fps))), 0)
}
func (d *desk) screens() {
	d.displays = nil
	api(user, "EnumDisplayMonitors", 0, 0, monitorCB, 0)
	if len(d.displays) == 0 {
		d.displays = []familiar.DisplayInfo{{ID: "primary", Name: "Primary", Width: 800, Height: 600, DPI: 96, Primary: true}}
	}
	sort.Slice(d.displays, func(i, j int) bool {
		if d.displays[i].Primary != d.displays[j].Primary {
			return d.displays[i].Primary
		}
		return d.displays[i].ID < d.displays[j].ID
	})
	d.monitors = d.monitors[:0]
	for _, v := range d.displays {
		d.monitors = append(d.monitors, rect{int32(v.X), int32(v.Y), int32(v.X + v.Width), int32(v.Y + v.Height)})
	}
	raw, _ := json.Marshal(d.displays)
	go func() { _ = d.request(familiar.Command{Action: "desktop-displays", Text: string(raw)}, nil) }()
}

var monitorDPI = syscall.NewLazyDLL("shcore.dll").NewProc("GetDpiForMonitor")
var monitorCB = syscall.NewCallback(func(mon, dc, rc, data uintptr) uintptr {
	var info struct {
		Size          uint32
		Monitor, Work rect
		Flags         uint32
		Device        [32]uint16
	}
	info.Size = uint32(unsafe.Sizeof(info))
	if api(user, "GetMonitorInfoW", mon, ptr(&info)) != 0 {
		legacy := syscall.UTF16ToString(info.Device[:])
		id, name := legacy, legacy
		var device struct {
			Size    uint32
			Name    [32]uint16
			Label   [128]uint16
			Flags   uint32
			ID, Key [128]uint16
		}
		device.Size = uint32(unsafe.Sizeof(device))
		if api(user, "EnumDisplayDevicesW", ptr(&info.Device[0]), 0, ptr(&device), 1) != 0 {
			if path := syscall.UTF16ToString(device.ID[:]); path != "" {
				id = fmt.Sprintf("display-%x", sha256.Sum256([]byte(path)))[:32]
			}
			if label := syscall.UTF16ToString(device.Label[:]); label != "" {
				name = label
			}
		}
		var dpi, dy uint32
		if monitorDPI.Find() == nil {
			monitorDPI.Call(mon, 0, ptr(&dpi), ptr(&dy))
		}
		app.displays = append(app.displays, familiar.DisplayInfo{ID: id, Name: name, Device: legacy, X: int(info.Work.L), Y: int(info.Work.T), Width: int(info.Work.R - info.Work.L), Height: int(info.Work.B - info.Work.T), DPI: int(dpi), ResolutionX: int(info.Monitor.R - info.Monitor.L), ResolutionY: int(info.Monitor.B - info.Monitor.T), Primary: info.Flags&1 != 0})
	}
	return 1
})

func (d *desk) displayID(name string) string {
	for _, m := range d.displays {
		if name != "" && name == m.Device {
			return m.ID
		}
	}
	return name
}

func (d *desk) localDisplayResident(f familiar.Resident) familiar.Resident {
	f.Scene.TargetDisplay = d.displayID(f.Scene.TargetDisplay)
	if f.Scene.Exit != nil {
		e := *f.Scene.Exit
		e.Display = d.displayID(e.Display)
		f.Scene.Exit = &e
	}
	return f
}

func (d *desk) clearDisplayLabels() {
	api(user, "KillTimer", d.main, 3)
	for _, win := range d.displayLabels {
		api(user, "DestroyWindow", win)
	}
	d.displayLabels = nil
}

func (d *desk) showDisplayLabels(at int64) {
	if at <= d.lastIdentify || time.Now().UnixMilli()-at > 7500 {
		return
	}
	d.lastIdentify = at
	d.clearDisplayLabels()
	for i, m := range d.displays {
		label := fmt.Sprintf("%d   %s", i+1, m.Name)
		win := api(user, "CreateWindowExW", 0x080800a8, ptr(u("STATIC")), ptr(u(label)), 0x80000001,
			uintptr(m.X+12), uintptr(m.Y+12), uintptr(min(440, m.Width-24)), 48, 0, 0, d.instance, 0)
		if win != 0 {
			d.displayLabels = append(d.displayLabels, win)
			api(user, "SetLayeredWindowAttributes", win, 0, 230, 2)
			api(user, "ShowWindow", win, 4)
		}
	}
	api(user, "SetTimer", d.main, 3, 3500, 0)
}

func (d *desk) syncPets() {
	pets, toys := len(d.pets), len(d.toys)
	defer func() { d.updateDesktopLayer(pets != len(d.pets) || toys != len(d.toys)) }()
	d.updatePen()
	mode := d.mode()
	visible := mode == "free" || mode == "pen"
	d.syncToys()
	have := map[string]bool{}
	companions := d.local.Companions()
	retired := map[string]bool{}
	for _, marker := range d.local.Deletions {
		retired[marker.ID] = true
	}
	for _, p := range d.pets {
		areas, _ := d.habitat(p.f.ID)
		lost := api(user, "IsWindow", p.win) == 0 || p.drawFailures >= 3
		if lost {
			d.windowFaults++
		}
		if lost || len(areas) == 0 ||
			api(user, "GetWindow", p.win, 4) != d.penOwner() || retired[p.f.ID] || d.settings.HiddenFamiliars[p.f.ID] {
			d.removePet(p)
			continue
		}
		found := false
		for _, r := range companions {
			if r.ID == p.f.ID && r.Scene.Inside == "" {
				if p.f.Name != r.Name {
					setText(p.win, r.Name)
				}
				p.f = d.localDisplayResident(r)
				p.reducedMotion = d.local.ReducedMotion
				p.setArtwork(d.local.Graphics)
				p.leaving = time.Time{}
				found = true
				break
			}
		}
		if !found && visible && p.leaving.IsZero() {
			seen := d.local.Outgoing[p.f.ID] != ""
			for _, e := range d.local.Stages {
				if e.Familiar == p.f.ID && e.Source == d.local.Host.ID && e.Stage == "Transferring ownership" && time.Now().UnixMilli()-e.At < 6000 {
					seen = true
				}
			}
			if seen {
				p.leaving = time.Now().Add(900 * time.Millisecond)
				p.f.Activity = "migrating"
				p.f.Scene = familiar.Scene{}
				continue
			}
		}
		if !found || !visible {
			d.removePet(p)
		} else {
			have[p.f.ID] = true
			if api(user, "IsWindowVisible", p.win) == 0 {
				api(user, "ShowWindow", p.win, 4)
			}
		}
	}
	defer d.writeVisibility()
	if !visible {
		return
	}
	for i, f := range companions {
		if have[f.ID] || retired[f.ID] || d.settings.HiddenFamiliars[f.ID] || f.Scene.Inside != "" {
			continue
		}
		areas, names := d.habitat(f.ID)
		if len(areas) == 0 {
			continue
		}
		screen := i % len(areas)
		w := world{Screens: areas, DisplayNames: names, Size: 80}
		f = d.localDisplayResident(f)
		if f.Scene.Exit != nil {
			screen = w.display(f.Scene.Exit.Display)
		}
		a := areas[screen]
		r := rect{int32(a.Left), int32(a.Top), int32(a.Right), int32(a.Bottom)}
		x := int(r.L) + 16 + (i*140)%max(1, int(r.R-r.L)-160)
		ex := uintptr(0x08080080)
		if d.settings.ClickThrough {
			ex |= 0x20
		}
		if d.settings.Top {
			ex |= 8
		}
		win := api(user, "CreateWindowExW", ex, ptr(u("Familiar.Pet")), ptr(u(f.Name)), 0x80000000, uintptr(x), uintptr(r.B-100), 156, 100, d.penOwner(), 0, d.instance, 0)
		if win == 0 {
			d.windowFaults++
			continue
		}
		p := &companion{f: f, win: win, size: 80, motion: motion{Pos: spot{float64(x), float64(r.B - 80)}, Monitor: screen, Display: names[screen], FaceRight: true}}
		d.pets[win] = p
		d.layer = desktopLayer{}
		p.size = fitSprite(a, scalePet(win))
		p.motion.Pos = a.clamp(spot{float64(x), a.Bottom - float64(p.size)}, float64(p.size))
		w.Size = float64(p.size)
		p.motion.useExit(f, w, clockNow())
		d.positionPet(p)
		p.bubble = api(user, "CreateWindowExW", ex|0x20, ptr(u("Familiar.Bubble")), 0, 0x80000000, 0, 0, 1, 1, d.penOwner(), 0, d.instance, 0)
		if p.bubble != 0 {
			d.bubbles[p.bubble] = p
			api(user, "SetLayeredWindowAttributes", p.bubble, 0, 245, 2)
		}
		p.reducedMotion = d.local.ReducedMotion
		p.setArtwork(d.local.Graphics)
		api(user, "ShowWindow", win, 4)
		have[f.ID] = true
	}
}

var windowCB = syscall.NewCallback(func(hwnd, m, w, l uintptr) uintptr {
	d := app
	if d != nil {
		if v, ok := d.penMessage(hwnd, m); ok {
			return v
		}
		if t, ok := d.toys[hwnd]; ok {
			if v, handled := d.toyMessage(hwnd, m, l, t); handled {
				return v
			}
		}

		if p := d.bubbles[hwnd]; p != nil {
			switch m {
			case 0xf:
				d.paintBubble(hwnd, p)
				return 0
			case 0x84:
				return ^uintptr(0)
			case 0x21:
				return 3
			}
		}
		if _, ok := d.pets[hwnd]; ok {
			switch m {
			case 0xf:
				d.paintPet(hwnd)
				return 0
			case 0x14:
				return 1
			case 0x21:
				return 3
			case 0x84:
				p := d.pets[hwnd]
				pt := clientPoint(hwnd, l)
				if !p.leaving.IsZero() || d.settings.ClickThrough || !p.opaque(int(pt.X), int(pt.Y)) {
					return ^uintptr(0)
				}
				return 1
			case 0x201, 0x203:
				p := d.pets[hwnd]
				if p.leaving.IsZero() && !d.settings.ClickThrough {
					double := m == 0x203 && !p.petAt.IsZero()
					p.petAt = time.Time{}
					d.startPointer(hwnd, double)
				}
				return 0
			case 0x200:
				if d.drag.win == hwnd {
					d.movePointer(mouseAt())
				}
				return 0
			case 0x202:
				if d.drag.win == hwnd {
					d.movePointer(mouseAt())
					d.endPointer(true)
				}
				return 0
			case 0x1f, 0x215:
				captureChanged(d, hwnd)
				return 0
			case 0x205:
				d.endPointer(false)
				if d.pets[hwnd].leaving.IsZero() && !d.settings.ClickThrough {
					d.petMenu(d.pets[hwnd])
				}
				return 0
			}
		}
		if hwnd == d.main && hwnd != 0 {
			switch m {
			case 0x111:
				if w>>16 == 0 && ((w&0xffff >= 101 && w&0xffff <= 107) || (w&0xffff >= 200 && w&0xffff <= 248)) {
					d.action(int(w & 0xffff))
				}
				return 0
			case 0x113:
				if w == 3 {
					d.clearDisplayLabels()
				} else if w == 2 {
					d.holdPointer()
				} else {
					d.animate()
				}
				return 0
			case 0x7e, 0x1a:
				d.clearDisplayLabels()
				d.endPointer(false)
				d.screens()
				if d.pen != 0 {
					api(user, "ShowWindow", d.pen, 0)
				}
				d.syncPets()
				return 0
			case 0x11:
				if !d.sessionEnding {
					d.sessionEnding = true
					go func() {
						ctx, c := context.WithTimeout(context.Background(), 1500*time.Millisecond)
						defer c()
						_ = familiar.Control(ctx, d.ep, familiar.Command{Action: "evacuate"}, nil)
					}()
				}
				return 1
			case 0x16:
				if w == 0 {
					d.sessionEnding = false
				}
				return 0
			case ownerMsg:
				select {
				case r := <-d.ch:
					if r.placed != "" {
						delete(d.pendingToys, r.placed)
						if r.message != "" {
							setText(d.status, d.tr(r.message))
						}
					}
					if r.scene != nil {
						d.applyScene(*r.scene)
						return 0
					}
					if r.newUpdate != "" && r.newUpdate != d.notifiedUpdate {
						d.notifiedUpdate = r.newUpdate
						d.balloon("Digital Familiar " + r.newUpdate + " is available. Open About.")
					}
					if r.local != nil && r.local.Version != "" && r.local.Version != legal.Version() {
						api(user, "DestroyWindow", d.main)
						return 0
					}
					d.update(r)
				default:
				}
				return 0
			case trayMsg:
				if l == 0x205 {
					d.popup(true)
				} else if l == 0x203 {
					d.action(200)
				}
				return 0
			case 0x10:
				api(user, "ShowWindow", hwnd, 0)
				return 0
			case 2:
				for _, p := range d.pets {
					d.removePet(p)
				}
				api(shell, "Shell_NotifyIconW", 2, ptr(&d.tray))
				api(user, "PostQuitMessage", 0)
				return 0
			}
		}
	}
	return api(user, "DefWindowProcW", hwnd, m, w, l)
})

func Launch(dir, exe string, ep familiar.LocalEndpoint, afterUpdate bool) error {
	identity, err := filepath.EvalSymlinks(dir)
	if err != nil {
		identity = dir
	}
	name := fmt.Sprintf("Local\\DigitalFamiliarDesktop-%x", sha256.Sum256([]byte(strings.ToLower(identity))))
	var lock uintptr
	deadline := time.Now().Add(8 * time.Second)
	for {
		var err error
		lock, _, err = kernel.NewProc("CreateMutexW").Call(0, 0, ptr(u(name)))
		if lock == 0 {
			return fmt.Errorf("reserve desktop interface: %w", err)
		}
		if err != syscall.ERROR_ALREADY_EXISTS {
			break
		}
		api(kernel, "CloseHandle", lock)
		if !afterUpdate {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the previous desktop interface is still closing; reopen Digital Familiar")
		}
		time.Sleep(180 * time.Millisecond)
	}
	defer func() {
		if lock != 0 {
			api(kernel, "CloseHandle", lock)
		}
	}()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := &desk{placements: make(chan familiar.Command, 24), pendingToys: map[string]familiar.Toy{}, toys: map[uintptr]familiar.Toy{}, dir: dir, exe: exe, ep: ep, pets: map[uintptr]*companion{}, ch: make(chan result, 16), done: make(chan struct{}), bubbles: map[uintptr]*companion{}, pelts: map[string][]byte{}, settings: prefs{Companions: true, ClickThrough: false, Top: true, TextMode: "changes", Movement: 1}}
	app = d
	defer close(d.done)
	b, _ := os.ReadFile(filepath.Join(dir, "desktop.json"))
	_ = json.Unmarshal(b, &d.settings)
	if p := user.NewProc("SetProcessDpiAwarenessContext"); p.Find() == nil {
		p.Call(^uintptr(3))
	} else {
		api(user, "SetProcessDPIAware")
	}
	d.instance = api(kernel, "GetModuleHandleW", 0)
	d.screens()
	for _, name := range []string{"Familiar.Main", "Familiar.Pet", "Familiar.Bubble", "Familiar.Object", "Familiar.Pen"} {
		cl := wc{Style: 8, Proc: windowCB, Instance: d.instance, Cursor: api(user, "LoadCursorW", 0, 32512), Icon: api(user, "LoadIconW", 0, 32512), Background: 6, Name: u(name)}
		cl.Size = uint32(unsafe.Sizeof(cl))
		if api(user, "RegisterClassExW", ptr(&cl)) == 0 {
			return fmt.Errorf("window class registration failed")
		}
	}
	d.main = api(user, "CreateWindowExW", 0, ptr(u("Familiar.Main")), ptr(u("Digital Familiar")), 0x00ca0000, 0x80000000, 0x80000000, 615, 305, 0, 0, d.instance, 0)
	if d.main == 0 {
		return fmt.Errorf("desktop window creation failed")
	}
	var initial familiar.Summary
	if d.request(familiar.Command{Action: "status"}, &initial) == nil {
		d.language = initial.Language
	}
	d.configureMain()
	go d.placeLoop()
	d.tray = notify{H: d.main, ID: 1, Flags: 7, Callback: trayMsg, Icon: api(user, "LoadIconW", 0, 32512)}
	d.tray.Size = uint32(unsafe.Sizeof(d.tray))
	copy(d.tray.Tip[:], syscall.StringToUTF16("Digital Familiar"))
	api(shell, "Shell_NotifyIconW", 0, ptr(&d.tray))
	d.web("")
	d.timer()
	d.poll()
	var m msg
	for {
		v := int32(api(user, "GetMessageW", ptr(&m), 0, 0, 0))
		if v <= 0 {
			break
		}
		api(user, "TranslateMessage", ptr(&m))
		api(user, "DispatchMessageW", ptr(&m))
	}
	_ = os.Remove(filepath.Join(dir, "desktop-renderer.json"))
	if d.restart {
		api(kernel, "CloseHandle", lock)
		lock = 0
		process, err := update.StartProcess(exe, "--dir", dir, "gui")
		if err != nil {
			return err
		}
		return process.Process.Release()
	}
	return nil
}
