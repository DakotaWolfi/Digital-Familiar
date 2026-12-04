package familiar

import (
	"reflect"
	"testing"
	"time"
)

func TestLocalLifecycleReportsAndFencesShutdown(t *testing.T) {
	h := machine(t, "Stop fixture", "desktop")
	f := born(t, h, "Juniper")
	ep, err := Endpoint(h.Dir)
	require(t, err)
	run := func(c Command, out any) error { return Control(t.Context(), ep, c, out) }
	var state LocalLifecycle
	require(t, run(Command{Action: "local-lifecycle"}, &state))
	if state.CanStop || state.Residents != 1 {
		t.Fatalf("unexpected supervisor state: %+v", state)
	}
	req := Command{Action: "local-stop", Text: "stop this runtime", Value: "ask"}
	if run(req, nil) == nil {
		t.Fatal("an embedded host cannot be stopped through the dashboard")
	}
	stopped := h.EnableLocalStop()
	if run(Command{Action: "local-stop", Value: "persist"}, nil) == nil {
		t.Fatal("ordinary requests must not stop the backend")
	}
	var r Report
	require(t, run(req, &r))
	if r.SafeShutdown || len(r.Items) != 1 || r.Items[0].ID != f.ID {
		t.Fatalf("missing shutdown blocker: %+v", r)
	}
	select {
	case <-stopped:
		t.Fatal("ask policy stopped the host")
	default:
	}
	req.Value = "persist"
	require(t, run(req, &r))
	if !r.SafeShutdown || !r.Ready {
		t.Fatalf("shutdown was not durably prepared: %+v", r)
	}
	select {
	case <-stopped:
	case <-t.Context().Done():
		t.Fatal("host supervisor did not receive shutdown request")
	}
	if _, ok := h.resident(f.ID); !ok {
		t.Fatal("shutdown discarded the resident")
	}
	if run(req, nil) == nil {
		t.Fatal("duplicate shutdown was accepted")
	}
}

func TestApplicationRestartKeepsDurableStateAndRejectsPendingHandover(t *testing.T) {
	h := steppedMachine(t, "Local restart", "desktop")
	f := born(t, h, "Staying home")
	done := h.EnableLocalStop()
	c := Command{Value: "restart", Text: "manage this local application"}
	require(t, h.DB.update(func(d *Durable) error {
		d.Staged["pending"] = Transfer{Familiar: f}
		return nil
	}))
	if _, err := h.prepareApplicationAction(c); err == nil {
		t.Fatal("restart interrupted a prepared transfer")
	}
	require(t, h.DB.update(func(d *Durable) error {
		delete(d.Staged, "pending")
		d.Pigments = Pigment{3, 7, 11}
		d.PigmentRemainder = Pigment{4, 2, 1}
		return nil
	}))
	var before Durable
	h.DB.view(func(d *Durable) { before = copyState(*d) })
	stop, err := h.prepareApplicationAction(c)
	require(t, err)
	if !h.LocalRestartRequested() {
		t.Fatal("supervisor lost restart intent")
	}
	h.DB.view(func(d *Durable) {
		if !reflect.DeepEqual(*d, before) {
			t.Fatal("ordinary restart changed household or travel state")
		}
	})
	stop()
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		t.Fatal("local supervisor did not receive restart")
	}
}
