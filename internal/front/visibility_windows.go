//go:build windows && (amd64 || arm64)

package front

import (
	"collar.pet/familiar/internal/familiar"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func (d *desk) writeVisibility() {
	now := time.Now()
	if d.local.Host.ID == "" || now.Sub(d.lastVisibilityLog) < 1200*time.Millisecond {
		return
	}
	d.lastVisibilityLog = now
	mode := d.mode()
	report := familiar.DesktopReport{At: now.Unix(), Mode: mode, WindowFaults: d.windowFaults}
	for _, r := range d.monitors {
		report.Displays = append(report.Displays, [4]int{int(r.L), int(r.T), int(r.R - r.L), int(r.B - r.T)})
	}
	for _, resident := range d.local.Companions() {
		report.Residents++
		switch {
		case mode != "free" && mode != "pen" || d.settings.HiddenFamiliars[resident.ID]:
			report.Hidden++
		case resident.Scene.Inside != "":
			report.Indoors++
		default:
			areas, _ := d.habitat(resident.ID)
			if len(areas) == 0 {
				report.NoDisplay++
			} else {
				report.Expected++
			}
		}
	}
	for _, p := range d.pets {
		if p.leaving.IsZero() && p.drawFailures == 0 && api(user, "IsWindowVisible", p.win) != 0 {
			report.Actual++
		}
	}
	f, err := os.CreateTemp(d.dir, ".desktop-renderer-")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(report)
	if closeErr := f.Close(); err == nil && closeErr == nil {
		_ = os.Rename(f.Name(), filepath.Join(d.dir, "desktop-renderer.json"))
	}
}

func (d *desk) stopFromTray() {
	go func() {
		var state familiar.LocalLifecycle
		if err := d.request(familiar.Command{Action: "local-lifecycle"}, &state); err != nil {
			d.post(result{message: err.Error()})
			return
		}
		if !state.CanStop {
			d.post(result{message: "Use the service manager or supervising application to stop this runtime."})
			return
		}
		message := fmt.Sprintf("%s\n\n%d %s · %d %s · %d %s\n%s: %s\n\n%s",
			d.tr("Prepare this host using saved shutdown preferences, then stop the application and runtime?"),
			state.Residents, d.tr("residents"), state.Visitors, d.tr("visitors"), state.Pending, d.tr("pending transfers"),
			d.tr("Default shutdown policy"), d.tr(state.Policy),
			d.tr("If a transfer cannot complete safely, the runtime will stay open."))
		if api(user, "MessageBoxW", d.main, ptr(u(message)), ptr(u("Digital Familiar")), 0x124) != 6 {
			return
		}
		var report familiar.Report
		c := familiar.Command{Action: "local-stop", Text: "stop this runtime"}
		if err := d.request(c, &report); err != nil {
			d.post(result{message: err.Error()})
			return
		}
		d.post(result{report: &report, stopRuntime: report.SafeShutdown})
	}()
}
