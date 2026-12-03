package familiar

import (
	"testing"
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
