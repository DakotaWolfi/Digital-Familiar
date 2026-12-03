package update

import "testing"

func TestWindowsPackageEditionOutput(t *testing.T) {
	for _, tc := range []struct{ output, expected string }{
		{"Digital Familiar 0.4.10.1 (Alpha) · repository\r\n", "0.4.10.1"},
		{"Digital Familiar 0.4.13 (Alpha) · repository\r\n", "0.4.13"},
		{"Digital Familiar Windows-x64.zip", ""},
		{"retrieved 0.4.13", ""},
	} {
		if got := windowsEdition(tc.output); got != tc.expected {
			t.Errorf("unexpected edition %q for %q", got, tc.output)
		}
	}
}
