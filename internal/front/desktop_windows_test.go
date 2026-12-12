//go:build windows && (amd64 || arm64)

package front

import (
	"collar.pet/familiar/internal/familiar"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
	"unsafe"
)

// Opt-in so that ordinary test runs cannot manipulate a user's interactive desktop.
func TestNativeDesktop(t *testing.T) {
	exe := os.Getenv("FAMILIAR_GUI_TEST_EXE")
	if exe == "" {
		t.Skip("set FAMILIAR_GUI_TEST_EXE on an isolated interactive desktop")
	}
	find := func(class, title string) uintptr { return api(user, "FindWindowW", ptr(u(class)), ptr(u(title))) }
	if find("Familiar.Main", "Digital Familiar") != 0 {
		t.Skip("a desktop interface is already running")
	}
	dir := t.TempDir()
	home, e := familiar.Start(dir, "127.0.0.1:0", "127.0.0.1:0", Web())
	if e != nil {
		t.Fatal(e)
	}
	defer home.Close()
	away, e := familiar.Start(t.TempDir(), "127.0.0.1:0", "127.0.0.1:0", Web())
	if e != nil {
		t.Fatal(e)
	}
	defer away.Close()
	ctx := context.Background()
	inv, e := home.Do(ctx, familiar.Command{Action: "invite"})
	if e != nil {
		t.Fatal(e)
	}
	i := inv.(familiar.Invite)
	if _, e = away.Do(ctx, familiar.Command{Action: "join", Invitation: &i}); e != nil {
		t.Fatal(e)
	}
	v, e := home.Do(ctx, familiar.Command{Action: "create", Name: "Aster desktop check"})
	if e != nil {
		t.Fatal(e)
	}
	fid := v.(familiar.Familiar).ID
	v, e = home.Do(ctx, familiar.Command{Action: "migrate", ID: fid, Target: away.ID})
	if e != nil || !v.(familiar.Report).Ready {
		t.Fatal(v, e)
	}
	cmd := exec.Command(exe, "--dir", dir, "gui")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	wait := func(label string, probe func() bool) {
		t.Helper()
		end := time.Now().Add(22 * time.Second)
		for time.Now().Before(end) {
			if probe() {
				return
			}
			time.Sleep(120 * time.Millisecond)
		}
		t.Fatal("timed out: " + label)
	}
	var main uintptr
	wait("native resident selector", func() bool {
		main = find("Familiar.Main", "Digital Familiar")
		if main == 0 {
			return false
		}
		combo := api(user, "FindWindowExW", main, 0, ptr(u("COMBOBOX")), 0)
		return combo != 0 && send(combo, 0x146, 0, 0) == 1
	})
	button := api(user, "GetDlgItem", main, 101)
	if button == 0 {
		t.Fatal("Return Home button missing")
	}
	api(user, "PostMessageW", main, 0x111, 101, button)
	wait("empty home recalled remote familiar", func() bool { return home.Summary().Current == 1 && away.Summary().Current == 0 })
	var pet uintptr
	wait("companion window", func() bool { pet = find("Familiar.Pet", "Aster desktop check"); return pet != 0 })
	style := api(user, "GetWindowLongPtrW", pet, ^uintptr(19))
	if style&0x08080008 != 0x08080008 || style&0x20 != 0 {
		t.Fatalf("default sprite input or layered/nonactivating/topmost styles incorrect: %#x", style)
	}
	send(main, 0x111, 220, 0) // Keep the action caption visible through successive redraws.
	var bubble uintptr
	wait("visible companion caption", func() bool {
		bubble = api(user, "FindWindowW", ptr(u("Familiar.Bubble")), 0)
		return bubble != 0 && api(user, "IsWindowVisible", bubble) != 0
	})
	topmost := func(win uintptr) bool { return api(user, "GetWindowLongPtrW", win, ^uintptr(19))&exTopmost != 0 }
	precedes := func(front, back uintptr) bool {
		var frontSeen bool
		for win, i := api(user, "GetTopWindow", 0), 0; win != 0 && i < 4096; win, i = api(user, "GetWindow", win, 2), i+1 {
			if win == back {
				return frontSeen
			}
			frontSeen = frontSeen || win == front
		}
		return false
	}
	if !topmost(bubble) || !precedes(bubble, pet) {
		t.Fatal("caption does not follow the topmost familiar")
	}
	runtime.LockOSThread()
	cover := api(user, "CreateWindowExW", 0, ptr(u("STATIC")), ptr(u("Foreground test window")), 0x10cf0000,
		20, 20, 500, 400, 0, 0, 0, 0)
	if cover == 0 {
		runtime.UnlockOSThread()
		t.Fatal("could not create a covering test window")
	}
	closeCover := func() {
		if cover != 0 {
			api(user, "DestroyWindow", cover)
			cover = 0
			runtime.UnlockOSThread()
		}
	}
	defer closeCover()
	api(user, "SetWindowPos", cover, 0, 0, 0, 0, 0, 0x0043) // Show and activate the covering window.
	api(user, "SetForegroundWindow", cover)
	defer func() {
		if t.Failed() && cover != 0 {
			t.Logf("layer check: foreground=%#x cover=%#x pet=%#x bubble=%#x cover visible=%t pet visible=%t bubble visible=%t pet topmost=%t bubble topmost=%t cover above bubble=%t bubble above pet=%t",
				api(user, "GetForegroundWindow"), cover, pet, bubble, api(user, "IsWindowVisible", cover) != 0,
				api(user, "IsWindowVisible", pet) != 0, api(user, "IsWindowVisible", bubble) != 0, topmost(pet), topmost(bubble),
				precedes(cover, bubble), precedes(bubble, pet))
		}
	}()
	pumpCover := func() {
		var message msg
		for api(user, "PeekMessageW", ptr(&message), 0, 0, 0, 1) != 0 {
			api(user, "TranslateMessage", ptr(&message))
			api(user, "DispatchMessageW", ptr(&message))
		}
	}
	wait("covering test window is visible", func() bool {
		pumpCover()
		return api(user, "IsWindowVisible", cover) != 0
	})
	api(user, "PostMessageW", main, 0x111, 203, 0)
	bothBehind := func() bool {
		pumpCover()
		return find("Familiar.Pet", "Aster desktop check") == pet &&
			!topmost(pet) && !topmost(bubble) && precedes(cover, bubble) && precedes(bubble, pet)
	}
	wait("desktop layer lowers the companion and its caption behind the app", bothBehind)
	for range 6 {
		time.Sleep(50 * time.Millisecond)
		if !bothBehind() {
			t.Fatal("caption redraw changed its desktop layer")
		}
	}
	wait("caption does not outlive a hidden companion", func() bool {
		pumpCover()
		return api(user, "IsWindowVisible", pet) != 0 || api(user, "IsWindowVisible", bubble) == 0
	})
	closeCover()
	send(main, 0x111, 203, 0)
	wait("always-on-top restores both native overlays", func() bool {
		return find("Familiar.Pet", "Aster desktop check") == pet &&
			topmost(pet) && topmost(bubble) && precedes(bubble, pet) &&
			api(user, "IsWindowVisible", pet) != 0 && api(user, "IsWindowVisible", bubble) != 0
	})
	send(main, 0x111, 221, 0) // Restore the default changes-only caption.
	// External hiding and native window destruction should reconcile against
	// the local scene without a backend restart or an owner setting change.
	api(user, "ShowWindow", pet, 0)
	wait("unintentionally hidden HWND recovers", func() bool { return api(user, "IsWindowVisible", pet) != 0 })
	oldWindow := pet
	api(user, "PostMessageW", pet, 0x10, 0, 0)
	wait("lost native companion window is rebuilt", func() bool {
		pet = find("Familiar.Pet", "Aster desktop check")
		return pet != 0 && pet != oldWindow && api(user, "IsWindowVisible", pet) != 0
	})
	// Finish dispatching the display change before sending pointer input.
	send(main, 0x7e, 0, 0)
	wait("display change preserves eligibility", func() bool {
		return api(user, "IsWindowVisible", find("Familiar.Pet", "Aster desktop check")) != 0
	})
	// Query the real window using desktop coordinates, including transparent pixels.
	var original point
	api(user, "GetCursorPos", ptr(&original))
	defer api(user, "SetCursorPos", uintptr(original.X), uintptr(original.Y))
	var r rect
	api(user, "GetWindowRect", pet, ptr(&r))
	screen := func(x, y int32) uintptr { return uintptr(uint32(uint16(x)) | uint32(uint16(y))<<16) }
	if send(pet, 0x84, 0, screen(r.L, r.T)) != ^uintptr(0) {
		t.Fatal("transparent margin intercepted the click")
	}
	wait("opaque wolf hit region", func() bool {
		if api(user, "GetWindowRect", pet, ptr(&r)) == 0 || r.R-r.L != r.B-r.T {
			return false
		}
		for y := r.T + 8; y < r.B-2; y += 5 {
			for x := r.L + 8; x < r.R-2; x += 5 {
				if send(pet, 0x84, 0, screen(x, y)) == 1 {
					return true
				}
			}
		}
		return false
	})
	affection := func() int {
		v, e := home.Do(ctx, familiar.Command{Action: "inspect", ID: fid})
		if e != nil {
			t.Fatal(e)
		}
		return v.(familiar.Inspection).Life.Affection
	}
	if send(pet, 0x21, 0, 0) != 3 {
		t.Fatal("sprite would activate on click")
	}
	oldAffection := affection()
	position := func() [2]int {
		v, e := home.Do(ctx, familiar.Command{Action: "world", Value: "list", ID: fid})
		if e != nil {
			t.Fatal(e)
		}
		return v.(familiar.WorldView).Positions[fid]
	}
	oldPosition := position()
	api(user, "GetWindowRect", pet, ptr(&r))
	setMouse := func(x, y int32) { api(user, "SetCursorPos", uintptr(x), uintptr(y)) }
	x, y := r.L+(r.R-r.L)/2, r.T+(r.B-r.T)*3/5
	setMouse(x, y)
	send(pet, 0x201, 1, 0)
	send(pet, 0x200, 1, 0)
	setMouse(x+115, y-90)
	send(pet, 0x200, 1, 0)
	send(pet, 0x202, 0, 0)
	var dropped rect
	wait("sprite and authoritative world agree on the dropped familiar", func() bool {
		pet = find("Familiar.Pet", "Aster desktop check")
		return pet != 0 && api(user, "GetWindowRect", pet, ptr(&dropped)) != 0 && dropped.L > r.L && dropped.T < r.T && position() != oldPosition
	})
	time.Sleep(time.Duration(api(user, "GetDoubleClickTime")+160) * time.Millisecond)
	if affection() != oldAffection {
		t.Fatal("drag triggered petting")
	}
	setMouse(dropped.L+(dropped.R-dropped.L)/2, dropped.T+(dropped.B-dropped.T)*3/5)
	send(pet, 0x201, 1, 0)
	send(pet, 0x202, 0, 0)

	wait("direct click updates authoritative affection", func() bool {
		v, e := home.Do(ctx, familiar.Command{Action: "inspect", ID: fid})
		return e == nil && v.(familiar.Inspection).Life.Affection > oldAffection
	})
	v, e = home.Do(ctx, familiar.Command{Action: "create", Name: "Second window"})
	if e != nil {
		t.Fatal(e)
	}
	wait("two independent companion windows", func() bool {
		return find("Familiar.Pet", "Second window") != 0 && find("Familiar.Pet", "Aster desktop check") != 0
	})
	// Autonomous jobs and native pointer input both act on loose materials.
	// Use a stationary world to test the owner's gesture in isolation.
	if _, e = home.Do(ctx, familiar.Command{Action: "world", Value: "pause-world"}); e != nil {
		t.Fatal(e)
	}
	obj, e := home.Do(ctx, familiar.Command{Action: "world", Value: "place", Name: "component", X: 430, Y: 620})
	if e != nil {
		t.Fatal(e)
	}
	toy := obj.(familiar.Toy)
	var handle uintptr
	wait("native virtual object", func() bool {
		handle = find("Familiar.Object", "Electronic component")
		return handle != 0
	})
	api(user, "GetWindowRect", handle, ptr(&r))
	if send(handle, 0x84, 0, screen(r.L, r.T)) != ^uintptr(0) {
		t.Fatal("transparent pixels intercepted input")
	}
	if send(handle, 0x84, 0, screen((r.L+r.R)/2, (r.T+r.B)/2)) != 1 {
		t.Fatal("component wasn't interactive by default")
	}
	if send(handle, 0x21, 0, 0) != 3 {
		t.Fatal("component would activate on click")
	}
	// Inject actual button state so the non-activating sprite uses its native
	// capture and release-recovery path, including when the pointer leaves it.
	startX, startY := (r.L+r.R)/2, (r.T+r.B)/2
	moveCursor := func(x, y int32) {
		t.Helper()
		if api(user, "SetCursorPos", uintptr(x), uintptr(y)) == 0 || mouseAt() != (spot{float64(x), float64(y)}) {
			t.Fatalf("cursor could not reach %d,%d", x, y)
		}
	}
	moveCursor(startX, startY)
	packedPoint := uintptr(uint64(uint32(startX)) | uint64(uint32(startY))<<32)
	if hit := api(user, "WindowFromPoint", packedPoint); hit != handle {
		t.Fatalf("the component did not own the pointer target: object=%#x actual=%#x", handle, hit)
	}
	down, up := uint32(0x0002), uint32(0x0004) // Left button.
	if api(user, "GetSystemMetrics", 23) != 0 {
		down, up = 0x0008, 0x0010 // Swapped primary button.
	}
	inputButton := func(flags uint32) bool {
		// INPUT with its MOUSEINPUT union on Windows amd64 and arm64.
		input := struct {
			Kind              uint32
			_                 uint32
			X, Y              int32
			Data, Flags, Time uint32
			Extra             uintptr
		}{Flags: flags}
		return api(user, "SendInput", 1, ptr(&input), unsafe.Sizeof(input)) == 1
	}
	var inputHeld bool
	defer func() {
		if inputHeld {
			_ = inputButton(up)
		}
	}()
	if !inputButton(down) {
		t.Fatal("Windows rejected mouse-down input")
	}
	inputHeld = true
	thread := api(user, "GetWindowThreadProcessId", handle, 0)
	capture := func() uintptr {
		var state struct {
			Size, Flags                                        uint32
			Active, Focus, Capture, MenuOwner, MoveSize, Caret uintptr
			CaretRect                                          rect
		}
		state.Size = uint32(unsafe.Sizeof(state))
		if api(user, "GetGUIThreadInfo", thread, ptr(&state)) == 0 {
			return 0
		}
		return state.Capture
	}
	currentToy := func() familiar.Toy {
		for _, candidate := range home.Summary().Objects {
			if candidate.ID == toy.ID {
				return candidate
			}
		}
		return familiar.Toy{}
	}
	defer func() {
		if t.Failed() {
			o := currentToy()
			var window rect
			api(user, "GetWindowRect", handle, ptr(&window))
			t.Logf("object window=%+v capture=%#x persisted=%d,%d state=%q reserved=%t", window, capture(), o.X, o.Y, o.State, o.Actor != "" || o.ReservedFor != "" || o.SupplyFor != "")
		}
	}()
	wait("native object captures the pressed primary button", func() bool { return capture() == handle })
	moveCursor(startX+52, startY+34)
	wait("captured object follows the pointer outside its original window", func() bool {
		var preview rect
		return api(user, "GetWindowRect", handle, ptr(&preview)) != 0 && preview.L > r.L && preview.T > r.T
	})
	if o := currentToy(); o.X != toy.X || o.Y != toy.Y {
		t.Fatalf("the object was persisted before release: initial=%d,%d current=%d,%d", toy.X, toy.Y, o.X, o.Y)
	}
	if !inputButton(up) {
		t.Fatal("Windows rejected mouse-up input")
	}
	inputHeld = false
	wait("object capture ends on release", func() bool { return capture() != handle })
	wait(fmt.Sprintf("drag persisted virtual position from %d,%d", toy.X, toy.Y), func() bool {
		o := currentToy()
		return o.ID == toy.ID && o.X > toy.X && o.Y > toy.Y
	})
	send(main, 0x111, 231, 0)
	wait("native pen confines familiar", func() bool {
		pen := find("Familiar.Pen", "Familiar pen  ·  Drag or resize")
		p := find("Familiar.Pet", "Aster desktop check")
		if pen == 0 || p == 0 || api(user, "IsWindowVisible", pen) == 0 {
			return false
		}
		var rc, client rect
		var origin point
		api(user, "GetClientRect", pen, ptr(&client))
		api(user, "ClientToScreen", pen, ptr(&origin))
		api(user, "GetWindowRect", p, ptr(&rc))
		return rc.L >= origin.X && rc.R <= origin.X+client.R && rc.T >= origin.Y && rc.B <= origin.Y+client.B
	})
	send(main, 0x111, 233, 0)
	wait("temporary quiet hides native world", func() bool {
		return find("Familiar.Pet", "Aster desktop check") == 0 && find("Familiar.Object", "Electronic component") == 0
	})
	if home.Summary().Current != 2 {
		t.Fatal("quiet changed resident ownership")
	}
	send(main, 0x111, 233, 0)
	wait("pen restored after quiet", func() bool {
		p := find("Familiar.Pen", "Familiar pen  ·  Drag or resize")
		return p != 0 && api(user, "IsWindowVisible", p) != 0 && find("Familiar.Pet", "Aster desktop check") != 0
	})
	send(main, 0x111, 230, 0)
	api(user, "PostMessageW", main, 0x111, 202, 0)
	wait("full click-through", func() bool {
		p := find("Familiar.Pet", "Aster desktop check")
		return p != 0 && api(user, "GetWindowLongPtrW", p, ^uintptr(19))&0x20 != 0
	})
	api(user, "PostMessageW", main, 0x10, 0, 0)
	wait("close to tray", func() bool { return api(user, "IsWindowVisible", main) == 0 })
	wait("click-through includes objects", func() bool {
		h := find("Familiar.Object", "Electronic component")
		return h != 0 && api(user, "GetWindowLongPtrW", h, ^uintptr(19))&0x20 != 0
	})
	if home.Summary().Current != 2 {
		t.Fatal("closing window stopped resident")
	}
}
