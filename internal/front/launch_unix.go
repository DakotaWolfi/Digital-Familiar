//go:build !windows

package front

import (
	"collar.pet/familiar/internal/familiar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func quiet(*exec.Cmd)    {}
func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func Launch(dir, exe string, ep familiar.LocalEndpoint) error {
	return exec.Command("xdg-open", ep.URL+"/#key="+url.QueryEscape(ep.Token)).Start()
}
func Companion(dir, exe string, ep familiar.LocalEndpoint) error {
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
	cmd := exec.Command("python3", "-c", string(script), dir, sprite)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
