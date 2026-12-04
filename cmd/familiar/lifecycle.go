package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"collar.pet/familiar/internal/update"
)

func restartLocalRuntime(dir, wire, admin string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = update.Selected(dir, exe)
	if err != nil {
		return err
	}
	args := []string{"--dir", dir, "serve", "--listen", wire, "--admin", strings.TrimPrefix(admin, "http://")}
	if runtime.GOOS == "windows" {
		args = append(args, "--reopen-frontend")
	}
	process, err := update.StartProcess(exe, args...)
	if err != nil {
		return err
	}
	return process.Process.Release()
}

func reopenWindowsFrontend(dir string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	gui := filepath.Join(filepath.Dir(exe), "Familiar.exe")
	if info, err := os.Stat(gui); err == nil && info.Mode().IsRegular() {
		exe = gui
	}
	process, err := update.StartProcess(exe, "--dir", dir, "gui", "--after-update")
	if err != nil {
		return err
	}
	return process.Process.Release()
}
