package familiar

import (
	"context"
	"errors"
)

// LocalLifecycle describes what this supervisor can stop and what evacuation
// must account for. It is intentionally unavailable through the peer API.
type LocalLifecycle struct {
	CanStop                      bool
	Policy                       string
	Residents, Visitors, Pending int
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
	v := LocalLifecycle{CanStop: h.localStop != nil && !h.stopRequested}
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
	v.Visitors = len(h.Summary().Guests)
	return v
}

func (h *Host) prepareLocalStop(ctx context.Context, c Command) (Report, func(), error) {
	if c.Text != "stop this runtime" || c.Via != "" {
		return Report{}, nil, errors.New("confirm shutdown on the local host")
	}
	h.stopMu.Lock()
	defer h.stopMu.Unlock()
	if h.localStop == nil || h.stopRequested {
		return Report{}, nil, errors.New("stop this runtime from its service manager or supervising application")
	}
	h.updateMu.Lock()
	defer h.updateMu.Unlock()
	var upgrading bool
	h.DB.view(func(d *Durable) { upgrading = d.UpdateLocked })
	if upgrading {
		return Report{}, nil, errors.New("finish the pending update before stopping")
	}
	report, err := h.evacuate(ctx, c.Value, c.Jobs)
	if err != nil || !report.SafeShutdown {
		return report, nil, err
	}
	h.stopRequested = true
	return report, func() { close(h.localStop) }, nil
}
