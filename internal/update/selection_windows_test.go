package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsStableLauncherAcrossVersionedPaths(t *testing.T) {
	dir := t.TempDir()
	fill := func(folder, content string) string {
		t.Helper()
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"Familiar.exe", "familiar-cli.exe"} {
			if err := os.WriteFile(filepath.Join(folder, name), []byte(content+name), 0600); err != nil {
				t.Fatal(err)
			}
		}
		return filepath.Join(folder, "familiar-cli.exe")
	}
	root := fill(filepath.Join(dir, "Portable files"), "previous")
	first := fill(filepath.Join(dir, "version-142450178"), "first")
	second := fill(filepath.Join(dir, "version-3286362472"), "second")
	stable := WindowsLauncher(dir)
	activate := func(old, next string) {
		t.Helper()
		g, err := FileSHA(filepath.Join(filepath.Dir(next), "Familiar.exe"))
		if err != nil {
			t.Fatal(err)
		}
		h, err := FileSHA(next)
		if err != nil {
			t.Fatal(err)
		}
		if err := SaveSelection(Plan{Directory: dir, Old: old, Next: next, Hash: h, GUIHash: g}); err != nil {
			t.Fatal(err)
		}
	}
	activate(root, first)
	activate(filepath.Join(filepath.Dir(first), "Familiar.exe"), second)
	gui := filepath.Join(filepath.Dir(second), "Familiar.exe")
	for _, path := range []string{stable, filepath.Join(filepath.Dir(root), "familiar.EXE")} {
		if chosen, err := Selected(dir, path); err != nil || chosen != gui {
			t.Fatalf("stable launch selected %q: %v", chosen, err)
		}
	}
	if chosen, err := Selected(dir, root); err != nil || chosen != second {
		t.Fatalf("portable CLI selected %q: %v", chosen, err)
	}
	if err := os.WriteFile(gui, []byte("old executable with a new filename"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Selected(dir, stable); err == nil {
		t.Fatal("stable launcher accepted corrupted GUI or silently downgraded")
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal("portable executable was removed")
	}
}
