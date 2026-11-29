//go:build !windows

package front

import (
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"time"
)

type companionSettings struct {
	Hidden, Through bool
	Size, FPS       int
	Output          string
	Profile         string
}

func companionPrefs(dir string) companionSettings {
	p := companionSettings{Size: 64, Profile: "balanced"}
	b, e := os.ReadFile(filepath.Join(dir, "companion.json"))
	if e == nil {
		_ = json.Unmarshal(b, &p)
	}
	return p
}
func saveCompanion(dir string, p companionSettings) error {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, "companion-settings-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(p)
	if c := f.Close(); e == nil {
		e = c
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), filepath.Join(dir, "companion.json"))
}
func companionOptions(dir string, args []string) (companionSettings, string, bool, error) {
	p := companionPrefs(dir)
	fs := flag.NewFlagSet("companion", flag.ContinueOnError)
	size := fs.Int("size", p.Size, "Wayland sprite size in logical pixels (32–128)")
	fps := fs.Int("fps", p.FPS, "override animation frames per second (0–24, 0 uses profile)")
	profile := fs.String("profile", p.Profile, "Wayland rendering profile (economy, balanced, smooth)")
	out := fs.String("output", p.Output, "confine to this Wayland output when permitted by the desktop habitat")
	through := fs.Bool("click-through", p.Through, "pass through all pointer input")
	backend := fs.String("backend", "auto", "desktop backend (auto, wayland, x11)")
	show := fs.Bool("show", false, "enable and run companions")
	hide := fs.Bool("hide", false, "hide companions and leave the host running")
	toggle := fs.Bool("toggle", false, "toggle companions")
	if e := fs.Parse(args); e != nil {
		return p, "", false, e
	}
	if fs.NArg() != 0 || *size < 32 || *size > 128 || *fps < 0 || *fps > 24 || len(*out) > 64 ||
		(*profile != "economy" && *profile != "balanced" && *profile != "smooth") ||
		(*backend != "auto" && *backend != "wayland" && *backend != "x11") {
		return p, "", false, errors.New("invalid companion options")
	}
	if (*show && *hide) || (*show || *hide) && *toggle {
		return p, "", false, errors.New("choose show, hide or toggle")
	}
	p.Size, p.FPS, p.Profile, p.Output, p.Through = *size, *fps, *profile, *out, *through
	switch {
	case *show:
		p.Hidden = false
	case *hide:
		p.Hidden = true
	case *toggle:
		p.Hidden = !p.Hidden
	}
	if fs.NFlag() > 0 {
		if e := saveCompanion(dir, p); e != nil {
			return p, "", false, e
		}
	}
	return p, *backend, p.Hidden, nil
}
func companionCadence(p companionSettings, target int) time.Duration {
	fps := p.FPS
	if fps == 0 {
		fps = map[string]int{"economy": 6, "balanced": 12, "smooth": 24}[p.Profile]
	}
	if target > 0 && p.FPS == 0 {
		fps = min(fps, max(4, target))
	}
	return time.Second / time.Duration(max(1, fps))
}
