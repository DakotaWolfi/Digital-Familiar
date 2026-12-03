package update

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func WindowsLauncher(dir string) string { return filepath.Join(dir, "launcher", "Familiar.exe") }

func windowsEdition(output string) string {
	fields := strings.Fields(output)
	if len(fields) >= 3 && fields[0] == "Digital" && fields[1] == "Familiar" && version(fields[2]) != nil {
		return fields[2]
	}
	return ""
}

// VerifyWindowsPair checks actual executable versions after checksums are
// verified. A ZIP label and valid SHA do not establish which binary it contains.
func VerifyWindowsPair(directory, expected string) error {
	for _, name := range []string{"familiar-cli.exe", "Familiar.exe"} {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		cmd := exec.CommandContext(ctx, filepath.Join(directory, name), "--version")
		detach(cmd)
		raw, err := cmd.Output()
		cancel()
		if err != nil {
			return fmt.Errorf("could not read the packaged %s version: %w", name, err)
		}
		observed := windowsEdition(string(raw))
		if observed == "" {
			return errors.New("unrecognised Windows executable version for " + name)
		}
		if cmp, err := Compare(observed, expected); err != nil || cmp != 0 {
			return fmt.Errorf("%s is %s but release %s was requested", name, observed, expected)
		}
	}
	return nil
}
