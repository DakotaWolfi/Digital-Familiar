package front

import (
	"collar.pet/familiar/internal/familiar"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func quiet(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
func detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000200}
}
func Companion(dir, exe string, ep familiar.LocalEndpoint) error { return Launch(dir, exe, ep) }

func checkEdition(dir, exe string, ep familiar.LocalEndpoint) error {
	ctx, stop := shortContext()
	defer stop()
	var s familiar.Summary
	if e := familiar.Control(ctx, ep, familiar.Command{Action: "status"}, &s); e != nil {
		return e
	}
	if s.Version != "" {
		return nil
	}
	msg := "An earlier background host is running. The upgrade will persist all residents, verify their IDs and restart this host. Close the old tray interface after upgrading."
	script := filepath.Join(filepath.Dir(exe), "Upgrade-Familiar.ps1")
	if _, e := os.Stat(script); e == nil {
		if api(user, "MessageBoxW", 0, ptr(u(msg+" Run the included upgrade now?")), ptr(u("Digital Familiar upgrade")), 0x24) == 6 {
			cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "RemoteSigned", "-File", script, "-StateDir", dir)
			if e = cmd.Start(); e != nil {
				return e
			}
			_ = cmd.Process.Release()
		}
	} else {
		api(user, "MessageBoxW", 0, ptr(u(msg+" Extract the complete release ZIP first.")), ptr(u("Digital Familiar upgrade")), 0x40)
	}
	return errors.New("existing v0.1 host requires the state-preserving upgrade")
}
