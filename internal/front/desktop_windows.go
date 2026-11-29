//go:build windows && (amd64 || arm64)

package front

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"collar.pet/familiar/internal/familiar"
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
	Companions, ClickThrough, Top, Quiet, Look bool
	FPS                                        int
}
type companion struct {
	f            familiar.Resident
	win          uintptr
	x, y, screen int
	age          int
	facing       bool
	words        string
	until        time.Time
}
type choice struct {
	f    familiar.Resident
	host familiar.Peer
}
type result struct {
	fleet    *familiar.Fleet
	local    *familiar.Summary
	report   *familiar.Report
	message  string
	shutdown bool
	refresh  bool
}
type desk struct {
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
	refreshing                    bool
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
func setText(h uintptr, s string) { api(user, "SetWindowTextW", h, ptr(u(s))) }
func (d *desk) button(label string, id, x, y, w int) {
	d.control("BUTTON", label, id, x, y, w, 34, 0x10000)
}
func (d *desk) control(class, label string, id, x, y, w, h int, style uintptr) uintptr {
	win := api(user, "CreateWindowExW", 0, ptr(u(class)), ptr(u(label)), 0x50000000|style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), d.main, uintptr(id), d.instance, 0)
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
	d.button("Shut down PC…", 106, 166, 132, 155)
	d.button("Companion options", 107, 329, 132, 249)
	d.status = d.control("STATIC", "Finding residents…", 0, 18, 185, 558, 70, 0)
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
	go func() {
		var s familiar.Summary
		var f familiar.Fleet
		e := d.request(familiar.Command{Action: "status"}, &s)
		if e == nil {
			e = d.request(familiar.Command{Action: "fleet"}, &f)
		}
		if e != nil {
			d.post(result{message: e.Error(), refresh: true})
			return
		}
		d.post(result{fleet: &f, local: &s, refresh: true})
	}()
}
func (d *desk) selected() *choice {
	n := int(send(d.combo, 0x147, 0, 0))
	if n < 0 || n >= len(d.menu) {
		return nil
	}
	return &d.menu[n]
}
func (d *desk) web(id string) {
	addr := d.ep.URL + "/"
	if id != "" {
		addr += "?id=" + url.QueryEscape(id)
	}
	addr += "#key=" + url.QueryEscape(d.ep.Token)
	api(shell, "ShellExecuteW", d.main, ptr(u("open")), ptr(u(addr)), 0, 0, 1)
}
func (d *desk) action(id int) {
	switch id {
	case 104, 105:
		d.web("")
		return
	case 106:
		if api(user, "MessageBoxW", d.main, ptr(u("Apply the configured evacuation policy, then shut down this PC if safe?")), ptr(u("Digital Familiar")), 0x124) != 6 {
			return
		}
		setText(d.status, "Checking residents and destinations…")
		go func() {
			var r familiar.Report
			e := d.request(familiar.Command{Action: "evacuate"}, &r)
			if e != nil {
				d.post(result{message: e.Error()})
				return
			}
			d.post(result{report: &r, shutdown: true})
		}()
		return
	case 107:
		d.popup(false)
		return
	case 200:
		api(user, "ShowWindow", d.main, 5)
		api(user, "SetForegroundWindow", d.main)
		return
	case 201:
		d.settings.Companions = !d.settings.Companions
	case 202:
		d.settings.ClickThrough = !d.settings.ClickThrough
	case 203:
		d.settings.Top = !d.settings.Top
	case 204:
		d.settings.Quiet = !d.settings.Quiet
	case 205:
		d.settings.Look = !d.settings.Look
	case 206, 207, 208, 213:
		d.settings.FPS = map[int]int{206: 6, 207: 18, 208: 30, 213: 0}[id]
	case 209, 210:
		args := []string{"add", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, "/v", "DigitalFamiliar", "/t", "REG_SZ", "/d", fmt.Sprintf(`"%s" --dir "%s" gui`, d.exe, d.dir), "/f"}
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
	d.save()
	for win := range d.pets {
		api(user, "DestroyWindow", win)
		delete(d.pets, win)
	}
	d.syncPets()
	d.timer()
}
func (d *desk) save() {
	b, _ := json.Marshal(d.settings)
	_ = os.WriteFile(filepath.Join(d.dir, "desktop.json"), b, 0600)
}
func (d *desk) popup(tray bool) {
	m := api(user, "CreatePopupMenu")
	defer api(user, "DestroyMenu", m)
	add := func(id int, txt string, on bool) {
		var flags uintptr
		if on {
			flags = 8
		}
		api(user, "AppendMenuW", m, flags, uintptr(id), ptr(u(txt)))
	}
	if tray {
		add(200, "Open Digital Familiar", false)
		add(212, "Return Home", false)
		add(102, "Prepare to Leave", false)
		add(105, "Evacuation…", false)
	}
	p := d.settings
	add(201, "Desktop companions", p.Companions)
	add(202, "Click through", p.ClickThrough)
	add(203, "Always on top", p.Top)
	add(204, "Distraction-free", p.Quiet)
	add(205, "Look toward cursor", p.Look)
	add(213, "Adaptive animation frequency", p.FPS == 0)
	add(206, "6 frames per second", p.FPS == 6)
	add(207, "18 frames per second", p.FPS == 18)
	add(208, "30 frames per second", p.FPS == 30)
	add(209, "Start with Windows", false)
	add(210, "Disable automatic startup", false)
	if tray {
		add(211, "Close desktop interface", false)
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
	if d.settings.Quiet {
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
	if r.refresh {
		d.refreshing = false
	}
	if r.message != "" {
		setText(d.status, r.message)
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
		if r.shutdown && r.report.SafeShutdown {
			cmd := exec.Command("shutdown.exe", "/s", "/t", "0")
			quiet(cmd)
			if e := cmd.Start(); e != nil {
				setText(d.status, e.Error())
			}
		}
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
	old := d.local
	d.local = *r.local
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
	if old.Host.ID == "" {
		setText(d.status, fmt.Sprintf("%s · %d local residents · %d available slots", d.local.Host.Name, d.local.Current, d.local.Available))
	} else if old.Current != d.local.Current {
		d.balloon(fmt.Sprintf("%d residents on %s", d.local.Current, d.local.Host.Name))
	}
	d.syncPets()
	d.timer()
}
func (d *desk) timer() {
	fps := d.settings.FPS
	if fps == 0 {
		fps = d.local.Performance.FPS
	}
	if len(d.pets) == 0 {
		fps = 1
	}
	api(user, "SetTimer", d.main, 1, uintptr(1000/max(1, min(60, fps))), 0)
}
func (d *desk) screens() {
	d.monitors = nil
	api(user, "EnumDisplayMonitors", 0, 0, monitorCB, 0)
	if len(d.monitors) == 0 {
		d.monitors = []rect{{0, 0, 800, 600}}
	}
}

var monitorCB = syscall.NewCallback(func(mon, dc, rc, data uintptr) uintptr {
	var info struct {
		Size          uint32
		Monitor, Work rect
		Flags         uint32
	}
	info.Size = uint32(unsafe.Sizeof(info))
	if api(user, "GetMonitorInfoW", mon, ptr(&info)) != 0 {
		app.monitors = append(app.monitors, info.Work)
	}
	return 1
})

func (d *desk) syncPets() {
	have := map[string]bool{}
	for hwnd, p := range d.pets {
		found := false
		for _, r := range d.local.Residents {
			if r.ID == p.f.ID {
				p.f = r
				found = true
				break
			}
		}
		if !found || !d.settings.Companions || d.settings.Quiet {
			api(user, "DestroyWindow", hwnd)
			delete(d.pets, hwnd)
		} else {
			have[p.f.ID] = true
		}
	}
	if !d.settings.Companions || d.settings.Quiet {
		return
	}
	for i, f := range d.local.Residents {
		if have[f.ID] {
			continue
		}
		r := d.monitors[i%len(d.monitors)]
		x := int(r.L) + 16 + (i*140)%max(1, int(r.R-r.L)-160)
		ex := uintptr(0x08080080)
		if d.settings.ClickThrough {
			ex |= 0x20
		}
		if d.settings.Top {
			ex |= 8
		}
		win := api(user, "CreateWindowExW", ex, ptr(u("Familiar.Pet")), ptr(u(f.Name)), 0x80000000, uintptr(x), uintptr(r.B-100), 156, 100, 0, 0, d.instance, 0)
		if win == 0 {
			continue
		}
		d.pets[win] = &companion{f: f, win: win, x: x, y: int(r.B) - 100, screen: i % len(d.monitors), facing: true}
		api(user, "SetLayeredWindowAttributes", win, 0xff00ff, 255, 1)
		api(user, "ShowWindow", win, 4)
	}
}
func (d *desk) animate() {
	if time.Since(d.lastPoll) > 5*time.Second {
		d.poll()
	}
	for _, p := range d.pets {
		p.age++
		p.screen %= len(d.monitors)
		r := d.monitors[p.screen]
		rest := strings.Contains(p.f.Activity, "rest") || p.f.Activity == "sleep"
		p.y = int(r.B) - 100
		if rest {
			target := int(r.R) - 157
			if p.x < target {
				p.x++
			} else if p.x > target {
				p.x--
			}
		} else {
			p.x++
			if p.x+45 > int(r.R) {
				p.screen = (p.screen + 1) % len(d.monitors)
				p.x = int(d.monitors[p.screen].L)
				p.y = int(d.monitors[p.screen].B) - 100
			}
		}
		p.x = max(int(d.monitors[p.screen].L), min(p.x, int(d.monitors[p.screen].R)-44))
		if d.settings.Look {
			var mouse point
			api(user, "GetCursorPos", ptr(&mouse))
			p.facing = int(mouse.X) >= p.x+40
		}
		if time.Now().After(p.until) && p.age%360 == 1 {
			p.words = p.f.Name + " · " + p.f.Activity
			p.until = time.Now().Add(3 * time.Second)
		}
		z := uintptr(0)
		flags := uintptr(0x15)
		api(user, "SetWindowPos", p.win, z, uintptr(p.x), uintptr(p.y), 0, 0, flags)
		api(user, "InvalidateRect", p.win, 0, 0)
	}
}
func (d *desk) paintPet(win uintptr) {
	var ps paint
	dc := api(user, "BeginPaint", win, ptr(&ps))
	defer api(user, "EndPaint", win, ptr(&ps))
	br := api(gdi, "CreateSolidBrush", 0xff00ff)
	box := rect{0, 0, 156, 100}
	api(user, "FillRect", dc, ptr(&box), br)
	api(gdi, "DeleteObject", br)
	p := d.pets[win]
	if p == nil {
		return
	}
	info := bitmap{Size: 40, Width: 24, Height: -24, Planes: 1, Bits: 32}
	x, w := int32(2), int32(72)
	if !p.facing {
		x, w = 74, -72
	}
	y := int32(25)
	if p.age%12 < 6 && p.f.Activity != "sleep" {
		y -= 2
	}
	api(gdi, "StretchDIBits", dc, uintptr(x), uintptr(y), uintptr(w), 72, 0, 0, 24, 24, ptr(&d.palette(p.f.Appearance)[0]), ptr(&info), 0, 0xcc0020)
	if time.Now().Before(p.until) {
		api(gdi, "SetBkColor", dc, 0xe6f0e7)
		api(gdi, "SetTextColor", dc, 0x344629)
		s := syscall.StringToUTF16(strings.ReplaceAll(p.words, "\x00", ""))
		if len(s) > 22 {
			s = s[:22]
		}
		api(gdi, "TextOutW", dc, 0, 4, ptr(&s[0]), uintptr(len(s)-1))
	}
}

var windowCB = syscall.NewCallback(func(hwnd, m, w, l uintptr) uintptr {
	d := app
	if d != nil {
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
				if d.settings.ClickThrough {
					return ^uintptr(0)
				}
			case 0x201:
				p := d.pets[hwnd]
				p.words = "Hello from " + p.f.Name
				p.until = time.Now().Add(3 * time.Second)
				return 0
			case 0x205:
				p := d.pets[hwnd]
				for i, v := range d.menu {
					if v.f.ID == p.f.ID {
						send(d.combo, 0x14e, uintptr(i), 0)
					}
				}
				d.popup(true)
				return 0
			}
		}
		if hwnd == d.main && hwnd != 0 {
			switch m {
			case 0x111:
				if w&0xffff >= 101 && w&0xffff <= 107 && w>>16 == 0 {
					d.action(int(w & 0xffff))
				}
				return 0
			case 0x113:
				d.animate()
				return 0
			case 0x7e, 0x1a:
				d.screens()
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
				api(shell, "Shell_NotifyIconW", 2, ptr(&d.tray))
				api(user, "PostQuitMessage", 0)
				return 0
			}
		}
	}
	return api(user, "DefWindowProcW", hwnd, m, w, l)
})

func Launch(dir, exe string, ep familiar.LocalEndpoint) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := &desk{dir: dir, exe: exe, ep: ep, pets: map[uintptr]*companion{}, ch: make(chan result, 16), done: make(chan struct{}), settings: prefs{Companions: true, ClickThrough: true, Top: true}}
	app = d
	defer close(d.done)
	b, _ := os.ReadFile(filepath.Join(dir, "desktop.json"))
	_ = json.Unmarshal(b, &d.settings)
	api(user, "SetProcessDPIAware")
	d.instance = api(kernel, "GetModuleHandleW", 0)
	d.screens()
	raw, e := assets.ReadFile("assets/wolf.png")
	if e != nil {
		return e
	}
	sprite, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		return e
	}
	for y := 0; y < 24; y++ {
		for x := 0; x < 24; x++ {
			r, g, b, a := sprite.At(x, y).RGBA()
			if a == 0 {
				r, g, b = 65535, 0, 65535
			}
			d.pixels = append(d.pixels, byte(b>>8), byte(g>>8), byte(r>>8), 0)
		}
	}
	for _, name := range []string{"Familiar.Main", "Familiar.Pet"} {
		cl := wc{Proc: windowCB, Instance: d.instance, Cursor: api(user, "LoadCursorW", 0, 32512), Icon: api(user, "LoadIconW", 0, 32512), Background: 6, Name: u(name)}
		cl.Size = uint32(unsafe.Sizeof(cl))
		if api(user, "RegisterClassExW", ptr(&cl)) == 0 {
			return fmt.Errorf("window class registration failed")
		}
	}
	d.main = api(user, "CreateWindowExW", 0, ptr(u("Familiar.Main")), ptr(u("Digital Familiar")), 0x00ca0000, 0x80000000, 0x80000000, 615, 305, 0, 0, d.instance, 0)
	if d.main == 0 {
		return fmt.Errorf("desktop window creation failed")
	}
	d.configureMain()
	d.tray = notify{H: d.main, ID: 1, Flags: 7, Callback: trayMsg, Icon: api(user, "LoadIconW", 0, 32512)}
	d.tray.Size = uint32(unsafe.Sizeof(d.tray))
	copy(d.tray.Tip[:], syscall.StringToUTF16("Digital Familiar"))
	api(shell, "Shell_NotifyIconW", 0, ptr(&d.tray))
	api(user, "ShowWindow", d.main, 5)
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
	return nil
}

func (d *desk) palette(appearance string) []byte {
	a := strings.ToLower(appearance)
	tone := "silver"
	for _, pair := range [][2]string{{"red", "rust"}, {"copper", "rust"}, {"rust", "rust"}, {"amber", "rust"}, {"black", "night"}, {"dark", "night"}, {"night", "night"}, {"white", "snow"}, {"snow", "snow"}} {
		if strings.Contains(a, pair[0]) {
			tone = pair[1]
			break
		}
	}
	if tone == "silver" {
		return d.pixels
	}
	if d.pelts == nil {
		d.pelts = map[string][]byte{}
	}
	if b, ok := d.pelts[tone]; ok {
		return b
	}
	b := append([]byte(nil), d.pixels...)
	for i := 0; i < len(b); i += 4 {
		if b[i+1] == 0 || b[i+1] < 70 || b[i+1] > 225 {
			continue
		}
		switch tone {
		case "rust":
			b[i] = byte(int(b[i]) * 2 / 3)
			b[i+2] = byte(min(255, int(b[i+2])+45))
		case "night":
			for k := 0; k < 3; k++ {
				b[i+k] = byte(int(b[i+k]) * 2 / 3)
			}
		case "snow":
			for k := 0; k < 3; k++ {
				b[i+k] = byte(min(255, int(b[i+k])+40))
			}
		}
	}
	d.pelts[tone] = b
	return b
}
