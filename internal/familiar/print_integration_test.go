package familiar

import "testing"

func TestPrintIntegrationVisibilityPreservesExistingPermissions(t *testing.T) {
	h := machine(t, "Print settings fixture", "desktop")
	visible := func() bool {
		t.Helper()
		value, err := h.printIntegration(Command{})
		require(t, err)
		return value
	}
	if visible() {
		t.Fatal("an unconfigured installation shows experimental printing")
	}
	var original PrintSettings
	require(t, h.DB.update(func(d *Durable) error {
		original = printSettings(d)
		original.Enabled = true
		original.Autonomous = true
		d.Printing = &original // A saved deployment created before the visibility switch existed.
		return nil
	}))
	if !visible() {
		t.Fatal("the existing print integration disappeared")
	}
	for _, show := range []bool{false, true} {
		_, err := h.printIntegration(Command{Value: "set", Reserve: show})
		require(t, err)
		if visible() != show {
			t.Fatalf("expected integration visibility %t", show)
		}
		h.DB.view(func(d *Durable) {
			if printSettings(d) != original {
				t.Error("changing visibility altered the existing printing permissions")
			}
		})
	}
}
