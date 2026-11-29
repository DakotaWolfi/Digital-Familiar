//go:build windows && (amd64 || arm64)

package front

import (
	"collar.pet/familiar/internal/familiar"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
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
	if style&0x08080028 != 0x08080028 {
		t.Fatalf("companion lacks layered, nonactivating, topmost or click-through style: %#x", style)
	}
	api(user, "PostMessageW", main, 0x10, 0, 0)
	wait("close to tray", func() bool { return api(user, "IsWindowVisible", main) == 0 })
	if home.Summary().Current != 1 {
		t.Fatal("closing window stopped resident")
	}
}
