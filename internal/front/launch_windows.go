package front

import (
	legal "collar.pet/familiar"
	"collar.pet/familiar/internal/familiar"
	"collar.pet/familiar/internal/update"
	"errors"
	"fmt"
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
		cmp, e := update.Compare(s.Version, legal.Version())
		if e != nil {
			return errors.New("the running host reported an invalid version")
		}
		if cmp == 0 {
			return nil
		}
		if cmp > 0 {
			return errors.New("this state directory is already served by a newer version")
		}
	}
	msg := "An earlier background host is running. Save all residents and restart this host from the new installation?"
	if api(user, "MessageBoxW", 0, ptr(u(msg)), ptr(u("Digital Familiar upgrade")), 0x24) != 6 {
		return errors.New("existing host still running")
	}
	f, e := os.CreateTemp(dir, ".familiar-upgrade-*.ps1")
	if e != nil {
		return e
	}
	if _, e = f.Write(legal.LegacyWindowsUpgrade); e != nil {
		f.Close()
		os.Remove(f.Name())
		return e
	}
	if e = f.Close(); e != nil {
		os.Remove(f.Name())
		return e
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "RemoteSigned", "-File", f.Name(),
		"-StateDir", dir, "-ApplicationDir", filepath.Dir(exe), "-RemoveBootstrap")
	if e = cmd.Start(); e != nil {
		os.Remove(f.Name())
		return e
	}
	_ = cmd.Process.Release()
	return errors.New("the state-preserving upgrade helper is running")
}

func StartCompanion(dir, exe string, args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("use Windows companion preferences in the tray")
	}
	ep, e := Ensure(dir, exe)
	if e != nil {
		return e
	}
	return Companion(dir, exe, ep)
}
