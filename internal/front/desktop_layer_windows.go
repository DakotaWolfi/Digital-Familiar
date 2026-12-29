//go:build windows && (amd64 || arm64)

package front

import (
	"sort"
	"syscall"
)

var dwm = syscall.NewLazyDLL("dwmapi.dll")

const (
	windowTopmost    = ^uintptr(0)
	windowNotTopmost = ^uintptr(1)
	exTopmost        = 8
	layerFlags       = 0x0213 // no move, size, activation or owner reorder
)

type desktopLayer struct {
	foreground, shell uintptr
	mode              string
	top               bool
}

func shellBackground(win uintptr) bool {
	var name [80]uint16
	api(user, "GetClassNameW", win, ptr(&name[0]), uintptr(len(name)))
	switch syscall.UTF16ToString(name[:]) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
		return true
	}
	return false
}

func desktopWindow(win uintptr) bool {
	var name [80]uint16
	api(user, "GetClassNameW", win, ptr(&name[0]), uintptr(len(name)))
	class := syscall.UTF16ToString(name[:])
	return class == "Progman" || class == "WorkerW"
}

// sceneDepth ranks the windows of the scene; higher ones are drawn in front.
func (d *desk) sceneDepth(win uintptr) int {
	if d.pets[win] != nil {
		return 3
	}
	t, ok := d.toys[win]
	switch {
	case !ok:
		return 0
	case t.Structure || t.Building != nil:
		return 1
	}
	return 2
}

// stackScene keeps familiars in front of loose objects and those in front of
// buildings. It leaves the windows alone while their order is already right.
func (d *desk) stackScene() {
	if d.drag.win != 0 {
		return // Whatever the owner is holding stays on top until released.
	}
	scene := make([]uintptr, 0, len(d.pets)+len(d.toys))
	for win, visited := api(user, "GetTopWindow", 0), 0; win != 0 && visited < 4096; win, visited = api(user, "GetWindow", win, 2), visited+1 {
		if d.sceneDepth(win) > 0 {
			scene = append(scene, win)
		}
	}
	nearer := func(i, j int) bool { return d.sceneDepth(scene[i]) > d.sceneDepth(scene[j]) }
	if sort.SliceIsSorted(scene, nearer) {
		return
	}
	sort.SliceStable(scene, nearer)
	for i := 1; i < len(scene); i++ {
		api(user, "SetWindowPos", scene[i], scene[i-1], 0, 0, 0, 0, layerFlags)
	}
}

// Place the non-activating popup group after the lowest ordinary application.
// Foreground and Explorer changes trigger a reorder; drawing frames never raise it.
func (d *desk) updateDesktopLayer(force bool) {
	next := desktopLayer{api(user, "GetForegroundWindow"), api(user, "GetShellWindow"), d.mode(), d.settings.Top}
	if !force && next == d.layer {
		return
	}
	d.layer = next
	defer d.stackScene()
	group := make([]uintptr, 0, len(d.pets)+len(d.toys)+1)
	for win := range d.pets {
		group = append(group, win)
	}
	for win := range d.toys {
		group = append(group, win)
	}
	if next.mode == "pen" && d.pen != 0 {
		group = append(group, d.pen)
	}
	if len(group) == 0 {
		return
	}
	if next.top {
		for _, win := range group {
			if api(user, "GetWindowLongPtrW", win, ^uintptr(19))&exTopmost == 0 {
				api(user, "SetWindowPos", win, windowTopmost, 0, 0, 0, 0, layerFlags)
			}
		}
		return
	}
	for _, win := range group {
		if api(user, "GetWindowLongPtrW", win, ^uintptr(19))&exTopmost != 0 {
			api(user, "SetWindowPos", win, windowNotTopmost, 0, 0, 0, 0, layerFlags)
		}
	}
	if next.mode != "free" {
		return
	}
	desktopFront := next.foreground != 0 && (next.foreground == next.shell || desktopWindow(next.foreground))
	var below uintptr
	for win, visited := api(user, "GetTopWindow", 0), 0; win != 0 && visited < 4096; win, visited = api(user, "GetWindow", win, 2), visited+1 {
		if desktopFront && win == next.foreground {
			break
		}
		if d.pets[win] != nil || d.toys[win].ID != "" || d.bubbles[win] != nil || win == next.shell ||
			api(user, "IsWindowVisible", win) == 0 || api(user, "IsIconic", win) != 0 || shellBackground(win) {
			continue
		}
		style := api(user, "GetWindowLongPtrW", win, ^uintptr(19))
		if style&(exTopmost|0x08000000) != 0 {
			continue
		}
		var cloaked uint32
		api(dwm, "DwmGetWindowAttribute", win, 14, ptr(&cloaked), 4)
		if cloaked == 0 {
			below = win
		}
	}
	for _, win := range group {
		if desktopFront {
			if api(user, "IsIconic", win) != 0 {
				api(user, "ShowWindow", win, 4)
			}
		}
		api(user, "SetWindowPos", win, below, 0, 0, 0, 0, layerFlags)
	}
}
