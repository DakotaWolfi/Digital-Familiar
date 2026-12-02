package main

import "testing"

func TestServiceUnitFromCgroup(t *testing.T) {
	for _, test := range []struct{ cgroup, unit string }{
		{"0::/user.slice/user-1000.slice/user@1000.service/app.slice/familiar.service\n", "familiar.service"},
		{"11:cpu:/\n1:name=systemd:/user.slice/user@1000.service/app.slice/pt35-familiar@living.service\n", "pt35-familiar@living.service"},
		{"0::/user.slice/user-1000.slice/session-3.scope", ""},
		{"0::/user.slice/evil;command.service", ""},
	} {
		if got := serviceFromCgroup(test.cgroup); got != test.unit {
			t.Errorf("%q resolved to %q, want %q", test.cgroup, got, test.unit)
		}
	}
}
