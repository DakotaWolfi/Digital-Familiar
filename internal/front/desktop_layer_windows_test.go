//go:build windows && (amd64 || arm64)

package front

import (
	"os"
	"runtime"
	"testing"
	"time"
)

func TestNativeDesktopOverlayLayer(t *testing.T) {
	if os.Getenv("FAMILIAR_GUI_TEST_EXE") == "" {
		t.Skip("set FAMILIAR_GUI_TEST_EXE on an isolated interactive desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	makeWindow := func(ex, style uintptr, title string) uintptr {
		t.Helper()
		win := api(user, "CreateWindowExW", ex, ptr(u("STATIC")), ptr(u(title)), style,
			20, 20, 160, 120, 0, 0, 0, 0)
		if win == 0 {
			t.Fatalf("could not create %s", title)
		}
		return win
	}
	pet := makeWindow(0x08000080, 0x80000000, "Overlay test familiar")
	defer api(user, "DestroyWindow", pet)
	bubble := makeWindow(0x080000a0, 0x80000000, "Overlay test caption")
	defer api(user, "DestroyWindow", bubble)
	cover := makeWindow(0, 0x00cf0000, "Overlay test covering window")
	defer api(user, "DestroyWindow", cover)
	for _, win := range []uintptr{pet, bubble, cover} {
		if api(user, "SetWindowPos", win, 0, 0, 0, 0, 0, 0x53) == 0 {
			t.Fatal("could not show native test window")
		}
	}
	visible := func(win uintptr) bool { return api(user, "IsWindowVisible", win) != 0 }
	topmost := func(win uintptr) bool { return api(user, "GetWindowLongPtrW", win, ^uintptr(19))&exTopmost != 0 }
	isBehindCover := func(win uintptr) bool {
		for candidate, count := api(user, "GetWindow", win, 3), 0; candidate != 0 && count < 4096; candidate, count = api(user, "GetWindow", candidate, 3), count+1 {
			if candidate == cover {
				return true
			}
		}
		return false
	}

	p := &companion{win: pet, bubble: bubble}
	d := desk{pets: map[uintptr]*companion{pet: p}, bubbles: map[uintptr]*companion{bubble: p}}
	layer := desktopLayer{foreground: cover, shell: api(user, "GetShellWindow"), mode: "free", top: true}
	d.applyDesktopLayer(layer)
	if !topmost(pet) || !topmost(bubble) {
		t.Fatal("Always on Top should apply to both overlays")
	}
	layer.top = false
	d.applyDesktopLayer(layer)
	if topmost(pet) || topmost(bubble) || !isBehindCover(pet) || !isBehindCover(bubble) {
		t.Fatalf("layer mismatch: pet topmost=%t behind cover=%t, caption topmost=%t behind cover=%t",
			topmost(pet), isBehindCover(pet), topmost(bubble), isBehindCover(bubble))
	}
	api(user, "ShowWindow", pet, 0)
	if visible(pet) || !visible(bubble) {
		t.Fatal("could not set up a hidden familiar and visible caption")
	}
	d.bubble(p, false, time.Now())
	if visible(bubble) {
		t.Fatal("caption remained visible after the familiar was hidden")
	}
}
