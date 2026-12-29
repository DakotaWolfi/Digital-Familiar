//go:build windows && (amd64 || arm64)

package front

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
	"unsafe"

	"collar.pet/familiar/internal/familiar"
)

// Drives the real companion windows on a private, invisible Windows desktop
// with a scripted pointer. The signed-in user's screen is never touched.
func TestScruffStrokeAndHuntOnPrivateDesktop(t *testing.T) {
	if testing.Short() {
		t.Skip("needs several seconds of animation")
	}
	runtime.LockOSThread() // The thread and its desktop end with the test.
	private := api(user, "CreateDesktopW", ptr(u("familiar-touch-test")), 0, 0, 0, 0x10000000, 0)
	if private == 0 || api(user, "SetThreadDesktop", private) == 0 {
		t.Skip("this session cannot create a private desktop")
	}
	dir := t.TempDir()
	home, err := familiar.Start(dir, "127.0.0.1:0", "127.0.0.1:0", Web())
	if err != nil {
		t.Fatal(err)
	}
	defer home.Close()
	ep, err := familiar.Endpoint(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	v, err := home.Do(ctx, familiar.Command{Action: "create", Name: "Scruff check"})
	if err != nil {
		t.Fatal(err)
	}
	fid := v.(familiar.Familiar).ID
	if _, err = home.Do(ctx, familiar.Command{Action: "world", Value: "pause-world"}); err != nil {
		t.Fatal(err)
	}
	life := func() familiar.Life {
		v, err := home.Do(ctx, familiar.Command{Action: "inspect", ID: fid})
		if err != nil {
			t.Fatal(err)
		}
		return v.(familiar.Inspection).Life
	}

	pointer, pressed := spot{900, 300}, false
	oldMouse, oldButton, oldApp := mouseAt, leftHeld, app
	mouseAt, leftHeld = func() spot { return pointer }, func() bool { return pressed }
	d := &desk{placements: make(chan familiar.Command, 24), pendingToys: map[string]familiar.Toy{}, toys: map[uintptr]familiar.Toy{}, dir: t.TempDir(), ep: ep,
		pets: map[uintptr]*companion{}, ch: make(chan result, 64), done: make(chan struct{}), bubbles: map[uintptr]*companion{}, pelts: map[string][]byte{},
		settings: prefs{Companions: true, Top: true, TextMode: "changes", Movement: 1}, lastFrame: time.Now(), lastPoll: time.Now().Add(time.Hour)}
	app = d
	defer func() { mouseAt, leftHeld, app = oldMouse, oldButton, oldApp }()
	defer close(d.done)
	d.instance = api(kernel, "GetModuleHandleW", 0)
	for _, name := range []string{"Familiar.Main", "Familiar.Pet", "Familiar.Bubble", "Familiar.Object", "Familiar.Pen"} {
		cl := wc{Style: 8, Proc: windowCB, Instance: d.instance, Name: u(name)}
		cl.Size = uint32(unsafe.Sizeof(cl))
		if api(user, "RegisterClassExW", ptr(&cl)) == 0 {
			t.Fatal("window class registration failed")
		}
	}
	d.main = api(user, "CreateWindowExW", 0, ptr(u("Familiar.Main")), ptr(u("touch test")), 0x80000000, 0, 0, 10, 10, 0, 0, d.instance, 0)
	if d.main == 0 {
		t.Fatal("no main window")
	}
	d.screens()
	go d.placeLoop()
	state := home.Summary()
	state.Graphics, state.ReducedMotion, state.WorldPaused = "full", false, false
	d.local = state
	d.syncPets()
	if len(d.pets) != 1 {
		t.Fatalf("%d companion windows", len(d.pets))
	}
	var p *companion
	for _, v := range d.pets {
		p = v
	}
	p.f.Activity, p.f.Scene = "standing", familiar.Scene{}
	p.hunting.next = float64(time.Now().Unix()) + 1e6
	shots := os.Getenv("FAMILIAR_TOUCH_SHOTS")
	shoot := func(name string) {
		if shots == "" {
			return
		}
		f, err := os.Create(filepath.Join(shots, name+".png"))
		if err == nil {
			_ = png.Encode(f, p.look().now.image)
			f.Close()
		}
	}
	frame := func() {
		if d.drag.win != 0 {
			d.holdPointer()
		}
		d.animate()
		d.paintPet(p.win)
		if p.drawFailures != 0 {
			t.Fatal("Windows rejected the painted companion")
		}
		time.Sleep(16 * time.Millisecond)
	}
	onFur := func() bool { return p.opaque(int(pointer.X)-p.x, int(pointer.Y)-p.y) }
	middle := func() spot { return spot{float64(p.x) + float64(p.size)*.5, float64(p.y) + float64(p.size)*.64} }

	// Stroking.
	p.motion.Pos = spot{400, 300}
	frame()
	before := life().Affection
	for i := range 130 {
		pointer = middle()
		pointer.X += float64(i%12) - 6
		frame()
	}
	if !p.fond.active || p.motion.Pose != "being petted" {
		t.Fatalf("stroking ignored: %+v, pose %s, on fur %v, over %#x/%#x", p.fond, p.motion.Pose, onFur(), api(user, "WindowFromPoint", uintptr(uint32(pointer.X))|uintptr(uint32(pointer.Y))<<32), p.win)
	}
	shoot("stroke")
	for i := 0; life().Affection <= before; i++ {
		if i > 100 {
			t.Fatal("stroking did not reach the familiar")
		}
		frame()
	}

	// Carrying by the scruff.
	pointer, pressed = middle(), true
	d.startPointer(p.win, false)
	if d.drag.win != p.win {
		t.Fatal("pickup was refused")
	}
	swung := false
	for i := range 120 {
		if i < 45 {
			pointer.X += 9
			pointer.Y -= 2
		}
		frame()
		swung = swung || p.held.swing(p.motion.FaceRight) != 0
	}
	grip := scruffPoint(float64(p.size), p.motion.FaceRight)
	if distance(spot{float64(p.x) + grip.X, float64(p.y) + grip.Y}, pointer) > 2 || !swung || animalAction(p.motion.Pose) != "held" {
		t.Fatalf("not hanging by the scruff: window %d,%d pointer %v swung %v pose %s", p.x, p.y, pointer, swung, p.motion.Pose)
	}
	if !d.drag.protested || p.words == "" {
		t.Fatal("no complaint about being held")
	}
	shoot("held")
	pressed = false
	frame()
	if d.drag.win != 0 || p.held != (dangle{}) {
		t.Fatal("drop was not completed")
	}

	// Hunting.
	pointer = spot{p.motion.Pos.X - 260, p.motion.Pos.Y + 40}
	if pointer.X < 20 {
		pointer.X = p.motion.Pos.X + 340
	}
	p.motion.SettleUntil, p.motion.ExitUntil = 0, 0
	p.hunting = hunt{next: 1}
	seen := map[string]bool{}
	for start := time.Now(); time.Since(start) < 12*time.Second && p.hunting.stage != "caught"; {
		frame()
		if !seen[p.hunting.stage] {
			seen[p.hunting.stage] = true
			shoot("hunt-" + p.hunting.stage)
		}
	}
	if !seen["stalk"] || !seen["wiggle"] || !seen["pounce"] || p.hunting.stage != "caught" {
		t.Fatalf("hunt did not play out: %v, %+v, %+v", seen, p.hunting, p.f)
	}
	if onFur() {
		t.Fatal("the hunter is covering the pointer")
	}

	// Resizing keeps the paws where they were.
	p.hunting.stop(&p.motion, p.f, clockNow())
	p.motion.Pos = spot{700, 500}
	frame()
	small, paws := p.size, p.y+p.size
	for _, percent := range []int{200, 50, 100} {
		d.local.Scale = percent
		frame()
		var box rect
		api(user, "GetWindowRect", p.win, ptr(&box))
		if want := max(32, small*percent/100); p.size != want || int(box.R-box.L) != want || distance(spot{0, float64(p.y + p.size)}, spot{0, float64(paws)}) > 4 {
			t.Fatalf("%d%%: size %d, window %v, paws moved from %d to %d", percent, p.size, box, paws, p.y+p.size)
		}
	}
	// Familiars stand in front of objects, and objects in front of buildings,
	// whichever window was created or raised last.
	d.local.Objects = []familiar.Toy{
		{ID: "ball", Kind: "ball", Name: "Ball", State: "available", X: 300, Y: 800},
		{ID: "den", Kind: "den", Name: "Den", State: "incorporated", X: 400, Y: 800, Structure: true, Progress: 100, IsHouse: true},
	}
	d.syncToys()
	if len(d.toys) != 2 {
		t.Fatalf("%d object windows", len(d.toys))
	}
	stacked := func(when string) {
		t.Helper()
		var order []int
		for win := api(user, "GetTopWindow", 0); win != 0; win = api(user, "GetWindow", win, 2) {
			if depth := d.sceneDepth(win); depth > 0 {
				order = append(order, depth)
			}
		}
		if !slices.Equal(order, []int{3, 2, 1}) {
			t.Fatalf("%s: windows from front to back are %v", when, order)
		}
	}
	frame()
	stacked("new building")
	for _, top := range []bool{false, true} {
		d.settings.Top = top
		frame()
		stacked(fmt.Sprintf("always on top %t", top))
	}
	for win := range d.toys {
		api(user, "SetWindowPos", win, windowNotTopmost, 0, 0, 0, 0, layerFlags)
		api(user, "SetWindowPos", win, windowTopmost, 0, 0, 0, 0, layerFlags)
		front := api(user, "GetTopWindow", 0)
		for d.sceneDepth(front) == 0 {
			front = api(user, "GetWindow", front, 2)
		}
		if front != win {
			t.Fatal("the test could not raise an object")
		}
		d.stackScene()
		stacked("raised object")
	}
	for _, v := range d.pets {
		d.removePet(v)
	}
	api(user, "DestroyWindow", d.main)
}
