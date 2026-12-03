package main

import (
	legal "collar.pet/familiar"
	"collar.pet/familiar/internal/familiar"
	"collar.pet/familiar/internal/update"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"
)

func installResult(dir, message string) {
	_ = os.WriteFile(filepath.Join(dir, "update-result.txt"), []byte(message+"\n"), 0600)
}
func updateHook(dir, listener, admin string, stop chan struct{}) familiar.UpgradeHooks {
	return familiar.UpgradeHooks{Apply: func(stage, tag string, before familiar.UpgradeSnapshot) error {
		old, e := os.Executable()
		if e != nil {
			return e
		}
		if resolved, err := filepath.EvalSymlinks(old); err == nil && resolved != old {
			return errors.New("use the service manager for an executable installed through a symlink; verified files: " + stage)
		}
		unit, e := runningUserService()
		if e != nil {
			return fmt.Errorf("%w (verified files: %s)", e, stage)
		}
		if runtime.GOOS == "linux" {
			check, err := os.CreateTemp(filepath.Dir(old), ".familiar-write-check-")
			if err != nil {
				return fmt.Errorf("cannot write to the executable directory in this installation: %w", err)
			}
			check.Close()
			os.Remove(check.Name())
		}
		p := update.Plan{Old: old, Host: before.HostID, Residents: before.Residents, Directory: dir, Admin: admin, Expected: tag,
			Systemd: unit != "", Unit: unit, Previous: legal.Version(),
			Args: []string{"--dir", dir, "serve", "--listen", listener, "--admin", strings.TrimPrefix(admin, "http://")}}
		plan, e := update.StagePlan(p, stage)
		if e != nil {
			return e
		}
		if unit != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, "systemd-run", "--user", "--collect", "--unit", fmt.Sprintf("familiar-upgrade-%d", os.Getpid()), old, "update-handoff", plan).CombinedOutput()
			if err != nil {
				return fmt.Errorf("could not start the separate user upgrade service: %w (%s)", err, strings.TrimSpace(string(out)))
			}
		} else {
			if e = update.Launch(old, plan); e != nil {
				return e
			}
			// Allow the final HTTP response to reach the dashboard.
			time.AfterFunc(350*time.Millisecond, func() { close(stop) })
		}
		return nil
	}}
}

// A user unit can be named or instantiated differently on each device.
// Verify the cgroup's unit against systemd's MainPID before touching it.
func runningUserService() (string, error) {
	if runtime.GOOS != "linux" || os.Getenv("INVOCATION_ID") == "" {
		return "", nil
	}
	raw, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return "", fmt.Errorf("read the service control group: %w", err)
	}
	unit := serviceFromCgroup(string(raw))
	if unit == "" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "systemctl", "--user", "show", "--property=MainPID", "--value", "--", unit).CombinedOutput()
	if err != nil || strings.TrimSpace(string(b)) != fmt.Sprint(os.Getpid()) {
		return "", fmt.Errorf("cannot verify the user-owned systemd service %s (MainPID %s)", unit, strings.TrimSpace(string(b)))
	}
	return unit, nil
}

func serviceFromCgroup(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) != 3 {
			continue
		}
		unit := filepath.Base(strings.TrimRight(parts[2], "/"))
		if update.ValidUserUnit(unit) {
			return unit
		}
	}
	return ""
}

func writeExecutable(source, dest string) error {
	src, e := os.Open(source)
	if e != nil {
		return e
	}
	defer src.Close()
	f, e := os.CreateTemp(filepath.Dir(dest), ".familiar-install-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = io.Copy(f, src); e == nil {
		e = f.Chmod(0755)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), dest)
}

func readActive(dir string, delay time.Duration) (familiar.LocalEndpoint, familiar.Summary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), delay)
	defer cancel()
	ep, e := familiar.Endpoint(dir)
	var s familiar.Summary
	if e == nil {
		e = familiar.Control(ctx, ep, familiar.Command{Action: "status"}, &s)
	}
	return ep, s, e
}

func handoff(path string) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	var p update.Plan
	e = json.Unmarshal(b, &p)
	if e != nil || p.Directory == "" || p.Expected == "" || p.Host == "" || !filepath.IsAbs(p.Old) || !filepath.IsAbs(p.Next) {
		return errors.New("invalid upgrade handoff")
	}
	enter := func(action string) error {
		if !p.Systemd {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		unit := p.Unit
		if unit == "" {
			unit = "familiar.service"
		}
		if !update.ValidUserUnit(unit) {
			return errors.New("invalid systemd user unit in handoff")
		}
		b, err := exec.CommandContext(ctx, "systemctl", "--user", action, "--", unit).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s %s: %w (%s)", action, unit, err, strings.TrimSpace(string(b)))
		}
		return nil
	}
	start := func(exe string) (*exec.Cmd, error) {
		if p.Systemd {
			return nil, enter("start")
		}
		return update.StartProcess(exe, p.Args...)
	}
	if p.Systemd {
		if e = enter("stop"); e != nil {
			installResult(p.Directory, "Service did not stop. "+e.Error()+" Restart the old service and cancel the upgrade in About.")
			return e
		}
	}
	for n := 0; n < 65; n++ {
		if _, _, e = readActive(p.Directory, 250*time.Millisecond); e != nil {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if _, _, e = readActive(p.Directory, 400*time.Millisecond); e == nil {
		installResult(p.Directory, "Old host still active. Cancel the upgrade in About, then retry.")
		return errors.New("old runtime still active")
	}
	candidate := p.Next
	previous := filepath.Join(filepath.Dir(path), "previous-executable")
	installed := false
	var newProcess *exec.Cmd
	fail := func(reason error) error {
		if newProcess != nil {
			_ = newProcess.Process.Kill()
			_ = newProcess.Wait()
		}
		if p.Systemd {
			_ = enter("stop")
		}
		if installed {
			if ce := writeExecutable(previous, p.Old); ce != nil {
				installResult(p.Directory, "Update failed and the old executable could not be reactivated. Keep the current state directory and reinstall the previous executable.")
				return reason
			}
		}
		previousVersion := p.Previous
		if previousVersion == "" {
			previousVersion = legal.Version()
		}
		if _, ce := start(p.Old); ce == nil {
			for i := 0; i < 50; i++ {
				endpoint, s, ce := readActive(p.Directory, 350*time.Millisecond)
				if ce == nil && s.Host.ID == p.Host && s.Version == previousVersion {
					ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
					_ = familiar.Control(ctx, endpoint, familiar.Command{Action: "update-finish", Value: "cancel"}, nil)
					cancel()
					break
				}
				time.Sleep(150 * time.Millisecond)
			}
		}
		installResult(p.Directory, "Update failed. The previous executable was retained. Start it and open About if the host did not resume. The latest state file was kept. "+reason.Error())
		return reason
	}
	sha, e := update.FileSHA(p.Next)
	if e != nil || sha != p.Hash {
		return fail(errors.New("verified executable changed before activation"))
	}
	if runtime.GOOS == "windows" && p.GUIHash != "" {
		stage := filepath.Dir(p.Next)
		if guiSHA, err := update.FileSHA(filepath.Join(stage, "Familiar.exe")); err != nil || guiSHA != p.GUIHash {
			return fail(errors.New("verified Windows desktop launcher changed before activation"))
		}
		if err := update.VerifyWindowsPair(stage, p.Expected); err != nil {
			return fail(err)
		}
	}
	if runtime.GOOS == "linux" {
		if e = writeExecutable(p.Old, previous); e != nil {
			return fail(fmt.Errorf("could not stage old Linux executable: %w", e))
		}
		if e = writeExecutable(p.Next, p.Old); e != nil {
			return fail(fmt.Errorf("could not replace Linux executable: %w", e))
		}
		installed = true
		candidate = p.Old
	}
	newProcess, e = start(candidate)
	if e != nil {
		return fail(fmt.Errorf("updated runtime did not start: %w", e))
	}
	for i := 0; i < 65; i++ {
		endpoint, s, check := readActive(p.Directory, 400*time.Millisecond)
		if check != nil {
			time.Sleep(120 * time.Millisecond)
			continue
		}
		if cmp, e := update.Compare(s.Version, p.Expected); e != nil || cmp != 0 || s.Host.ID != p.Host {
			return fail(errors.New("updated host identity or version did not match"))
		}
		var ids []string
		for _, r := range s.Residents {
			ids = append(ids, fmt.Sprintf("%s/%d", r.ID, r.Epoch))
		}
		if !reflect.DeepEqual(ids, p.Residents) {
			return fail(errors.New("updated resident identity or epoch did not match"))
		}
		if e = update.SaveSelection(p); e != nil {
			return fail(errors.New("could not set the active executable"))
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		e = familiar.Control(ctx, endpoint, familiar.Command{Action: "update-finish", Value: "verified"}, nil)
		cancel()
		// The successful request may already have released the state. Never roll
		// back after this boundary; a resident could have migrated immediately.
		if e != nil {
			installResult(p.Directory, "The updated host is running. Open About and finish the pending upgrade check.")
			return e
		}
		if newProcess != nil {
			_ = newProcess.Process.Release()
		}
		if runtime.GOOS == "windows" {
			gui := filepath.Join(filepath.Dir(candidate), "Familiar.exe")
			if c, err := update.StartProcess(gui, "--dir", p.Directory, "gui", "--after-update"); err == nil {
				_ = c.Process.Release()
			} else if p.GUIHash != "" {
				installResult(p.Directory, "Update "+p.Expected+" verified the backend, but the desktop could not start. Open Digital Familiar from the Start menu or the new Windows package. "+err.Error())
				return nil
			}
		}
		installResult(p.Directory, "Update "+p.Expected+" completed. Host identity and resident UUIDs and epochs were verified.")
		return nil
	}
	return fail(errors.New("timed out waiting for the updated host"))
}
