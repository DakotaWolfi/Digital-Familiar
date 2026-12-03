package familiar

import (
	legal "collar.pet/familiar"
	"collar.pet/familiar/internal/update"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"time"
)

type UpgradeHooks struct {
	Apply func(stage, tag string, before UpgradeSnapshot) error
}
type UpgradeSnapshot struct {
	HostID, StateBackup string
	Residents           []string
}

func snapshot(h *Host, d *Durable) UpgradeSnapshot {
	s := UpgradeSnapshot{HostID: h.ID}
	for _, f := range d.Residents {
		s.Residents = append(s.Residents, fmt.Sprintf("%s/%d", f.ID, f.Epoch))
	}
	sort.Strings(s.Residents)
	return s
}
func (h *Host) upgradeCheckpoint(expected string) (UpgradeSnapshot, error) {
	h.stopMu.Lock()
	defer h.stopMu.Unlock()
	if h.stopRequested.Load() {
		return UpgradeSnapshot{}, errors.New("the runtime is shutting down")
	}
	h.updateMu.Lock()
	defer h.updateMu.Unlock()
	var s UpgradeSnapshot
	e := h.DB.change(func(d *Durable) error {
		if d.UpdateLocked {
			return errors.New("an upgrade is already holding the state lock")
		}
		if len(d.Staged) > 0 || hubPending(d) > 0 {
			return errors.New("complete staged migrations before updating")
		}
		for _, o := range d.Out {
			if o.Phase != "cancelled" {
				return errors.New("recover outgoing migrations before updating")
			}
		}
		for _, r := range d.Receipts {
			if (r.Phase == "sent" || r.Phase == "committed") && !r.Finalized {
				return errors.New("complete outstanding migration receipts before updating")
			}
		}
		s = snapshot(h, d)
		directory := filepath.Join(h.Dir, "update-backups")
		if e := os.MkdirAll(directory, 0700); e != nil {
			return e
		}
		s.StateBackup = filepath.Join(directory, time.Now().UTC().Format("20060102T150405")+"-"+id()[:8]+".json")
		raw, e := os.ReadFile(h.DB.path)
		if e != nil {
			return e
		}
		if e = atomicWrite(s.StateBackup, raw); e != nil {
			return e
		}
		d.UpdateLocked = true
		d.UpdateExpected = expected
		d.UpdateHost = h.ID
		d.UpdateResidents = s.Residents
		d.UpdateOriginal = legal.Version()
		d.UpdateWasDraining = d.Draining
		d.Draining = true
		return nil
	}, true)
	return s, e
}
func (h *Host) endUpdate(success bool) (any, error) {
	return nil, h.DB.change(func(d *Durable) error {
		if !d.UpdateLocked {
			return nil
		}
		expect, original := d.UpdateExpected, d.UpdateOriginal
		current := legal.Version()
		eg, ee := update.Compare(expect, current)
		og, oe := update.Compare(original, current)
		if success && (ee != nil || eg != 0) || !success && (oe != nil || og != 0) {
			return errors.New("running build does not match the upgrade operation")
		}
		if success {
			s := snapshot(h, d)
			if d.UpdateHost != s.HostID || !slices.Equal(s.Residents, d.UpdateResidents) {
				return errors.New("host or resident identities differ from the upgrade checkpoint")
			}
			migrateHouseStorage(d)
		}
		d.UpdateHost = ""
		d.UpdateResidents = nil
		d.Draining = d.UpdateWasDraining
		d.UpdateLocked = false
		d.UpdateWasDraining = false
		d.UpdateExpected = ""
		d.UpdateOriginal = ""
		return nil
	}, true)
}
func (h *Host) SetUpgrade(hooks UpgradeHooks) {
	h.updateMu.Lock()
	defer h.updateMu.Unlock()
	h.upgradeHooks = hooks
}
func (h *Host) updateCommand(c Command) (any, error) {
	switch c.Action {
	case "about":
		return legal.About(), nil
	case "update-status":
		status := h.updater.Status()
		type report struct {
			update.Status
			Result string
			Locked bool
		}
		x := report{Status: status}
		if b, e := os.ReadFile(filepath.Join(h.Dir, "update-result.txt")); e == nil && len(b) < 4096 {
			x.Result = string(b)
		}
		h.DB.view(func(d *Durable) { x.Locked = d.UpdateLocked })
		return x, nil
	case "update-check":
		return nil, h.updater.Check(h.ctx)
	case "update-download":
		return nil, h.updater.Download(h.ctx)
	case "update-preferences":
		settings := update.Preferences{}
		if e := json.Unmarshal([]byte(c.Text), &settings); e != nil {
			return nil, errors.New("invalid update preferences")
		}
		return nil, h.updater.Configure(settings)
	case "update-install":
		if c.Value != "install" {
			return nil, errors.New("confirm the runtime restart to install")
		}
		if runtime.GOOS == "android" {
			return nil, errors.New("use the Android installer from the app")
		}
		h.updateMu.Lock()
		apply := h.upgradeHooks.Apply
		h.updateMu.Unlock()
		if apply == nil {
			return nil, errors.New("this host cannot restart itself")
		}
		stage, tag, e := h.updater.Take()
		if e != nil {
			return nil, e
		}
		s, e := h.upgradeCheckpoint(tag)
		if e == nil {
			os.Remove(filepath.Join(h.Dir, "update-result.txt"))
			e = apply(stage, tag, s)
			if e != nil {
				_, _ = h.endUpdate(false)
			}
		}
		if e != nil {
			h.updater.Failed(e)
		}
		return nil, e
	case "update-finish":
		return h.endUpdate(c.Value == "verified")
	case "update-android-prepare":
		if runtime.GOOS != "android" || c.Value != "install" {
			return nil, errors.New("Android install confirmation required")
		}
		stage, tag, e := h.updater.Take()
		if e != nil {
			return nil, e
		}
		if filepath.Base(stage) != "ready.apk" {
			e = errors.New("verified Android package unavailable")
		} else {
			_, e = h.upgradeCheckpoint(tag)
		}
		if e != nil {
			h.updater.Failed(e)
		}
		return nil, e
	case "update-android-cancel":
		if runtime.GOOS != "android" {
			return nil, errors.New("Android installer action unavailable")
		}
		_, e := h.endUpdate(false)
		if e == nil {
			h.updater.Failed(errors.New("Android installation cancelled"))
		}
		return nil, e
	}
	return nil, errors.New("unknown update action")
}
