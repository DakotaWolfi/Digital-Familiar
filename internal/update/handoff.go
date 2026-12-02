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
func Selected(dir, fallback string) string {
	if runtime.GOOS != "windows" {
		return fallback
	}
	b, e := os.ReadFile(activeFile(dir))
	if e != nil {
		return fallback
	}
	var p Plan
	if json.Unmarshal(b, &p) != nil || (p.Old != fallback && p.Root != fallback && filepath.Dir(p.Root) != filepath.Dir(fallback)) {
		return fallback
	}
	if filepath.Base(fallback) == "Familiar.exe" {
		p.Next = filepath.Join(filepath.Dir(p.Next), "Familiar.exe")
	}
	if _, e = os.Stat(p.Next); e != nil {
		return fallback
	}
	return p.Next
}
func SaveSelection(p Plan) error {
	if runtime.GOOS != "windows" {
		return nil
	}
	// All supported installers are extracted to a private versioned directory.
	root := p.Old
	if b, e := os.ReadFile(activeFile(p.Directory)); e == nil {
		var old Plan
		if json.Unmarshal(b, &old) == nil && old.Next == p.Old && old.Root != "" {
			root = old.Root
		}
	}
	b, _ := json.Marshal(Plan{Old: p.Old, Root: root, Next: p.Next})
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
		if strings.EqualFold(filepath.Base(p.Old), "Familiar.exe") {
			p.Next = filepath.Join(stage, "Familiar.exe")
		}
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
