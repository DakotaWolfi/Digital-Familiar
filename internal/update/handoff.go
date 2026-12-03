package update

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

type Plan struct {
	Old, Root, Next, Expected, Directory, Host, Result, Admin string
	Args, Residents                                           []string
	Systemd                                                   bool
	Hash, GUIHash, Unit, Previous                             string
}

var userUnitPattern = regexp.MustCompile(`^[a-zA-Z0-9_:][a-zA-Z0-9_:.-]*(?:@[a-zA-Z0-9_:.\\-]+)?\.service$`)

func ValidUserUnit(name string) bool { return len(name) <= 255 && userUnitPattern.MatchString(name) }

func activeFile(dir string) string { return filepath.Join(dir, "active-update.json") }
func sameWindowsPath(a, b string) bool {
	return a != "" && b != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func sameWindowsDirectory(a, b string) bool {
	return a != "" && b != "" && sameWindowsPath(filepath.Dir(a), filepath.Dir(b))
}

func windowsSelection(dir string) (Plan, error) {
	b, err := os.ReadFile(activeFile(dir))
	if err != nil {
		return Plan{}, err
	}
	var p Plan
	if len(b) > 16384 || json.Unmarshal(b, &p) != nil || !filepath.IsAbs(p.Next) {
		return Plan{}, errors.New("invalid active Windows installation record")
	}
	return p, nil
}

func Selected(dir, fallback string) (string, error) {
	if runtime.GOOS != "windows" {
		return fallback, nil
	}
	stable := sameWindowsPath(WindowsLauncher(dir), fallback)
	unavailable := func() (string, error) {
		if stable {
			return "", errors.New("the active Windows installation is missing or changed; launch the matching verified Windows package and reinstall its shortcuts")
		}
		return fallback, nil
	}
	p, err := windowsSelection(dir)
	if err != nil || !(sameWindowsDirectory(p.Old, fallback) || sameWindowsDirectory(p.Root, fallback) ||
		stable) {
		return unavailable()
	}
	selected, hash := p.Next, p.Hash
	if strings.EqualFold(filepath.Base(fallback), "Familiar.exe") {
		selected, hash = filepath.Join(filepath.Dir(p.Next), "Familiar.exe"), p.GUIHash
	} else if strings.EqualFold(filepath.Base(fallback), "familiar-cli.exe") {
		selected = filepath.Join(filepath.Dir(p.Next), "familiar-cli.exe")
		if !strings.EqualFold(filepath.Base(p.Next), "familiar-cli.exe") {
			hash = "" // Legacy selection records sometimes named the GUI instead.
		}
	}
	if sameWindowsPath(selected, fallback) {
		return fallback, nil
	}
	if fi, err := os.Stat(selected); err != nil || !fi.Mode().IsRegular() {
		return unavailable()
	}
	if hash != "" {
		if actual, err := FileSHA(selected); err != nil || actual != hash {
			return unavailable()
		}
	}
	if stable && p.Hash != "" && strings.EqualFold(filepath.Base(p.Next), "familiar-cli.exe") {
		if actual, err := FileSHA(p.Next); err != nil || actual != p.Hash {
			return unavailable()
		}
	}
	return selected, nil
}

func SaveSelection(p Plan) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	root := p.Old
	if old, err := windowsSelection(p.Directory); err == nil && sameWindowsDirectory(old.Next, p.Old) && old.Root != "" {
		root = old.Root
	}
	b, _ := json.Marshal(Plan{Old: p.Old, Root: root, Next: p.Next, Expected: p.Expected, Hash: p.Hash, GUIHash: p.GUIHash})
	f, e := os.CreateTemp(p.Directory, ".active-update-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	c := f.Close()
	if e != nil {
		return e
	}
	if c != nil {
		return c
	}
	return os.Rename(f.Name(), activeFile(p.Directory))
}
func StagePlan(p Plan, stage string) (string, error) {
	if runtime.GOOS == "windows" {
		p.Next = filepath.Join(stage, "familiar-cli.exe")
	} else {
		p.Next = filepath.Join(stage, "familiar-linux-"+runtime.GOARCH)
		if s, e := os.Lstat(p.Old); e != nil || !s.Mode().IsRegular() {
			return "", errors.New("managed or symlinked executable; install the verified files with your service manager")
		}
	}
	digest, e := FileSHA(p.Next)
	if e != nil {
		return "", e
	}
	p.Hash = digest
	if runtime.GOOS == "windows" {
		p.GUIHash, e = FileSHA(filepath.Join(stage, "Familiar.exe"))
		if e != nil {
			return "", e
		}
		if e = VerifyWindowsPair(stage, p.Expected); e != nil {
			return "", e
		}
	}
	dest := filepath.Join(stage, "handoff.json")
	b, _ := json.Marshal(p)
	if e = os.WriteFile(dest, b, 0600); e != nil {
		return "", e
	}
	return dest, nil
}
func Launch(helper, plan string) error {
	cmd := exec.Command(helper, "update-handoff", plan)
	detach(cmd)
	if e := cmd.Start(); e != nil {
		return e
	}
	return cmd.Process.Release()
}

func StartProcess(exe string, args ...string) (*exec.Cmd, error) {
	cmd := exec.Command(exe, args...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}
