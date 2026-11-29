package front

import (
	"collar.pet/familiar/internal/familiar"
	"os/exec"
	"syscall"
)

func quiet(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
func detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000200}
}
func Companion(dir, exe string, ep familiar.LocalEndpoint) error { return Launch(dir, exe, ep) }
