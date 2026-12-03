//go:build windows && (amd64 || arm64)

package front

import (
	legal "collar.pet/familiar"
	"collar.pet/familiar/internal/familiar"
	"collar.pet/familiar/internal/update"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// InstallShortcut registers a per-user launcher. The launcher stays in place
// while verified GUI and CLI packages are activated in separate directories.
func InstallShortcut(dir, exe string, desktop bool) error {
	ep, err := familiar.Endpoint(dir)
	if err != nil {
		return errors.New("start this host before installing shortcuts")
	}
	ctx, cancel := shortContext()
	var state familiar.Summary
	err = familiar.Control(ctx, ep, familiar.Command{Action: "status"}, &state)
	cancel()
	if err != nil || state.Version != legal.Version() {
		return errors.New("start the matching Windows application and runtime before installing shortcuts")
	}
	source := filepath.Dir(exe)
	if err = update.VerifyWindowsPair(source, state.Version); err != nil {
		return err
	}
	anchor := update.WindowsLauncher(dir)
	if err = os.MkdirAll(filepath.Dir(anchor), 0700); err != nil {
		return err
	}
	cli := filepath.Join(source, "familiar-cli.exe")
	old, err := update.FileSHA(cli)
	if err != nil {
		return err
	}
	gui := filepath.Join(source, "Familiar.exe")
	guiSHA, err := update.FileSHA(gui)
	if err != nil {
		return err
	}
	if _, err = os.Stat(anchor); errors.Is(err, os.ErrNotExist) {
		if err = copyLauncher(gui, anchor); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if err = update.SaveSelection(update.Plan{Old: cli, Next: cli, Directory: dir, Expected: state.Version, Hash: old, GUIHash: guiSHA}); err != nil {
		return err
	}
	// Use Windows' special folders, including redirected desktops, and pass
	// paths as data. The command text does not interpolate private paths.
	const script = `$ErrorActionPreference = 'Stop'
$wsh = New-Object -ComObject WScript.Shell
$folders = @([Environment]::GetFolderPath('Programs'))
if ($env:DF_SHORTCUT_DESKTOP -eq 'yes') { $folders += [Environment]::GetFolderPath('DesktopDirectory') }
foreach ($folder in $folders) {
    if ([string]::IsNullOrWhiteSpace($folder)) { throw 'Windows shortcut folder is unavailable' }
    $link = $wsh.CreateShortcut((Join-Path $folder 'Digital Familiar.lnk'))
    $link.TargetPath = $env:DF_SHORTCUT_APPLICATION
    $link.Arguments = '--dir "' + $env:DF_SHORTCUT_STATE + '" gui'
    $link.WorkingDirectory = [IO.Path]::GetDirectoryName($env:DF_SHORTCUT_APPLICATION)
    $link.Description = 'Digital Familiar'
    $link.Save()
}`
	ctx, cancel = context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	quiet(cmd)
	cmd.Env = append(os.Environ(), "DF_SHORTCUT_APPLICATION="+anchor, "DF_SHORTCUT_STATE="+dir)
	if desktop {
		cmd.Env = append(cmd.Env, "DF_SHORTCUT_DESKTOP=yes")
	} else {
		cmd.Env = append(cmd.Env, "DF_SHORTCUT_DESKTOP=no")
	}
	if b, e := cmd.CombinedOutput(); e != nil {
		return fmt.Errorf("could not create Windows shortcuts: %w (%s)", e, b)
	}
	return nil
}

func copyLauncher(source, target string) error {
	opened, err := os.Open(source)
	if err != nil {
		return err
	}
	defer opened.Close()
	file, err := os.CreateTemp(filepath.Dir(target), ".launcher-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = io.Copy(file, opened)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), target)
}
