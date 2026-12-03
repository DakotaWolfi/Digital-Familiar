//go:build !windows

package front

import (
	"collar.pet/familiar/internal/familiar"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

func quiet(*exec.Cmd)    {}
func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func Launch(dir, exe string, ep familiar.LocalEndpoint, _ bool) error {
	return exec.Command("xdg-open", ep.URL+"/#key="+url.QueryEscape(ep.Token)).Start()
}
func Companion(dir, exe string, ep familiar.LocalEndpoint) error {
	return runCompanion(dir, ep, companionPrefs(dir), "auto")
}
func StartCompanion(dir, exe string, args []string) error {
	p, backend, hidden, e := companionOptions(dir, args)
	if e != nil || hidden {
		return e
	}
	ep, e := Ensure(dir, exe)
	if e != nil {
		return e
	}
	return runCompanion(dir, ep, p, backend)
}
func runCompanion(dir string, ep familiar.LocalEndpoint, p companionSettings, backend string) error {
	lock, e := os.OpenFile(filepath.Join(dir, "companion.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		if errors.Is(e, syscall.EWOULDBLOCK) {
			return nil
		}
		return e
	}
	if backend == "wayland" || backend == "auto" && (os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("XDG_SESSION_TYPE") == "wayland") {
		e = waylandCompanion(dir, ep, p)
		if e == nil || backend == "wayland" || os.Getenv("DISPLAY") == "" {
			return e
		}
	}
	return x11Companion(dir)
}
func x11Companion(dir string) error {
	script, e := assets.ReadFile("assets/companion.py")
	if e != nil {
		return e
	}
	b, e := assets.ReadFile("assets/wolf.png")
	if e != nil {
		return e
	}
	tmp, e := os.MkdirTemp("", "familiar-sprite-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	sprite := filepath.Join(tmp, "wolf.png")
	if e = os.WriteFile(sprite, b, 0600); e != nil {
		return e
	}
	for _, name := range []string{"wolves.png", "animations.json"} {
		data, err := assets.ReadFile("assets/" + name)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(tmp, name), data, 0600); err != nil {
			return err
		}
	}
	cmd := exec.Command("python3", "-c", string(script), dir, sprite)
	cmd.Stderr = os.Stderr
	if e := cmd.Start(); e != nil {
		return e
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case e := <-done:
			return e
		case <-tick.C:
			if companionPrefs(dir).Hidden {
				_ = cmd.Process.Kill()
				<-done
				return nil
			}
		}
	}
}

func checkEdition(dir, exe string, ep familiar.LocalEndpoint) error { return nil }

func InstallShortcut(_ string, _ string, _ bool) error {
	return errors.New("Windows shortcuts are unavailable on this platform")
}

func backendExecutable(exe string) string { return exe }

func ShowLaunchError(_ error) {}

var ErrUpgradeStarted = errors.New("state-preserving upgrade helper started")
