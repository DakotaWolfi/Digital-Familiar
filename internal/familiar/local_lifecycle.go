package familiar

import (
	"context"
	"errors"
	"runtime"
	"time"
)

// LocalLifecycle describes what this supervisor can stop and what evacuation
// must account for. It is intentionally unavailable through the peer API.
type LocalLifecycle struct {
	CanStop, CanRestartFrontend       bool
	ApplicationAction, StorageFailure string
	Policy                            string
	Residents, Visitors, Pending      int
}

// EnableLocalStop is called only by a directly managed command-line runtime.
// A service or the Android application owns its own process lifecycle.
func (h *Host) EnableLocalStop() <-chan struct{} {
	h.stopMu.Lock()
	defer h.stopMu.Unlock()
	if h.localStop == nil {
		h.localStop = make(chan struct{})
	}
	return h.localStop
}

func (h *Host) lifecycle() LocalLifecycle {
	h.stopMu.Lock()
	v := LocalLifecycle{CanStop: h.localStop != nil && !h.stopRequested.Load(), CanRestartFrontend: runtime.GOOS == "windows", ApplicationAction: h.applicationAction}
	h.stopMu.Unlock()
	h.DB.view(func(d *Durable) {
		v.Policy = d.Config.ShutdownPolicy
		v.Residents = len(d.Residents)
		v.Pending = len(d.Staged) + hubPending(d)
		for _, transfer := range d.Out {
			if transfer.Phase != "cancelled" {
				v.Pending++
			}
		}
	})
	v.StorageFailure = h.DB.persistenceFailure()
	v.Visitors = len(h.Summary().Guests)
	return v
}

func (h *Host) prepareLocalStop(ctx context.Context, c Command) (Report, func(), error) {
	if c.Text != "stop this runtime" || c.Via != "" {
		return Report{}, nil, errors.New("confirm shutdown on the local host")
	}
	h.stopMu.Lock()
	defer h.stopMu.Unlock()
	if h.localStop == nil || h.stopRequested.Load() {
		return Report{}, nil, errors.New("stop this runtime from its service manager or supervising application")
	}
	h.updateMu.Lock()
	defer h.updateMu.Unlock()
	var upgrading bool
	h.DB.view(func(d *Durable) { upgrading = d.UpdateLocked })
	if upgrading {
		return Report{}, nil, errors.New("finish the pending update before stopping")
	}
	h.stopPreparing.Store(true)
	defer h.stopPreparing.Store(false)
	report, err := h.evacuate(ctx, c.Value, c.Jobs)
	if err != nil || !report.SafeShutdown {
		return report, nil, err
	}
	h.DB.view(func(d *Durable) {
		for _, receipt := range d.Receipts {
			if (receipt.Phase == "sent" || receipt.Phase == "committed") && !receipt.Finalized {
				report.Ready, report.SafeShutdown = false, false
				report.Items = append(report.Items, Progress{ID: receipt.Familiar, Source: receipt.Source,
					Destination: receipt.Target, Phase: "Recovery required", Detail: "Complete outstanding migration receipts before stopping."})
			}
		}
		if report.SafeShutdown {
			h.stopRequested.Store(true)
		}
	})
	if !report.SafeShutdown {
		return report, nil, nil
	}
	return report, func() { close(h.localStop) }, nil
}

func (h *Host) LocalRestartRequested() bool {
	h.stopMu.Lock()
	defer h.stopMu.Unlock()
	return h.applicationAction == "restart" || h.applicationAction == "recover"
}

func (h *Host) prepareApplicationAction(c Command) (func(), error) {
	if c.Via != "" {
		return nil, errors.New("manage the application on this device")
	}
	h.stopMu.Lock()
	defer h.stopMu.Unlock()
	if c.Value == "frontend-ack" && runtime.GOOS == "windows" {
		if h.applicationAction == "restart-frontend" {
			h.applicationAction = ""
			return nil, nil
		}
		return nil, errors.New("no pending frontend restart")
	}
	if c.Text != "manage this local application" || !contains([]string{"restart-frontend", "restart", "stop", "recover"}, c.Value) {
		return nil, errors.New("confirm the application action")
	}
	if c.Value == "restart-frontend" {
		if runtime.GOOS != "windows" {
			return nil, errors.New("this frontend is managed externally")
		}
		h.applicationAction = c.Value
		time.AfterFunc(10*time.Second, func() {
			h.stopMu.Lock()
			defer h.stopMu.Unlock()
			if h.applicationAction == "restart-frontend" {
				h.applicationAction = ""
			}
		})
		return nil, nil
	}
	if h.localStop == nil || h.stopRequested.Load() {
		return nil, errors.New("use the service manager or supervising application")
	}
	h.updateMu.Lock()
	defer h.updateMu.Unlock()
	if !h.globalMu.TryLock() {
		return nil, errors.New("a Travel Hub operation is active; retry after it settles")
	}
	defer h.globalMu.Unlock()
	var blocked bool
	h.DB.view(func(d *Durable) {
		blocked = d.UpdateLocked || (c.Value != "recover" && applicationTransferPending(d))
	})
	if blocked {
		return nil, errors.New("a transfer or update needs to settle before the application can stop")
	}
	failed := h.DB.persistenceFailure() != ""
	if failed != (c.Value == "recover") {
		if failed {
			return nil, errors.New("use the restart-from-disk recovery control after checking storage")
		}
		return nil, errors.New("storage recovery is available only after a persistence failure")
	}
	h.applicationAction = c.Value
	h.stopRequested.Store(true)
	done := h.localStop
	return func() {
		// Give the attached Windows frontend time to close its native windows.
		delay := 150 * time.Millisecond
		if runtime.GOOS == "windows" {
			delay = 2700 * time.Millisecond
		}
		time.AfterFunc(delay, func() { close(done) })
	}, nil
}

func applicationTransferPending(d *Durable) bool {
	if len(d.Staged) != 0 || hubPending(d) != 0 {
		return true
	}
	for _, transfer := range d.Out {
		if transfer.Phase != "cancelled" {
			return true
		}
	}
	for _, receipt := range d.Receipts {
		if (receipt.Phase == "sent" || receipt.Phase == "committed") && !receipt.Finalized {
			return true
		}
	}
	return false
}
