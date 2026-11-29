package familiar

import (
	"encoding/json"
	"errors"
	"time"
)

type DisplayInfo struct {
	ID, Name, Device         string
	X, Y, Width, Height, DPI int
	ResolutionX, ResolutionY int `json:",omitempty"`
	Primary                  bool
}

type DesktopHabitat struct {
	Mode      string
	Displays  []string            `json:",omitempty"`
	Residents map[string][]string `json:",omitempty"`
}
type DesktopStatus struct {
	Habitat  DesktopHabitat
	Displays []DisplayInfo
}

func habitatDesktop(c Config) DesktopHabitat {
	if c.Desktop == nil {
		return DesktopHabitat{Mode: "all"}
	}
	return *c.Desktop
}
func validateDesktop(v DesktopHabitat) error {
	valid := func(names []string) bool {
		if len(names) > 16 {
			return false
		}
		for _, n := range names {
			if n == "" || len(n) > 64 {
				return false
			}
		}
		return true
	}
	if !contains([]string{"primary", "selected", "multiple", "all", "pen"}, v.Mode) ||
		!valid(v.Displays) || len(v.Residents) > 128 ||
		v.Mode == "selected" && len(v.Displays) != 1 || v.Mode == "multiple" && len(v.Displays) == 0 {
		return errors.New("invalid desktop habitat selection")
	}
	for id, ids := range v.Residents {
		if len(id) != 32 || !valid(ids) {
			return errors.New("invalid familiar display selection")
		}
	}
	return nil
}
func (h *Host) desktopCommand(c Command) (any, error) {
	switch c.Action {
	case "desktop-habitat":
		h.displayLock.Lock()
		displays := append([]DisplayInfo(nil), h.displays...)
		h.displayLock.Unlock()
		return DesktopStatus{Habitat: habitatDesktop(h.hostConfig()), Displays: displays}, nil
	case "desktop-identify":
		h.displayLock.Lock()
		defer h.displayLock.Unlock()
		if len(h.displays) == 0 {
			return nil, errors.New("Start the desktop companion interface to detect monitors.")
		}
		h.identifyDisplays = time.Now().UnixMilli()
		return nil, nil
	case "desktop-habitat-save":
		var v DesktopHabitat
		if json.Unmarshal([]byte(c.Text), &v) != nil {
			return nil, errors.New("invalid desktop habitat selection")
		}
		if e := validateDesktop(v); e != nil {
			return nil, e
		}
		return nil, h.DB.update(func(d *Durable) error { d.Config.Desktop = &v; return nil })
	case "desktop-displays":
		var ds []DisplayInfo
		if json.Unmarshal([]byte(c.Text), &ds) != nil || len(ds) > 16 {
			return nil, errors.New("invalid display topology")
		}
		for _, v := range ds {
			if len(v.ID) > 64 || len(v.Name) > 160 || v.Width < 1 || v.Height < 1 || v.DPI < 0 || v.DPI > 1000 {
				return nil, errors.New("invalid display topology")
			}
		}
		h.displayLock.Lock()
		h.displays = ds
		h.displayLock.Unlock()
		return nil, nil
	}
	return nil, errors.New("unknown desktop action")
}

type ExteriorExit struct {
	ID, House, Display string
	X, Y               int
	HouseX, HouseY     int
	FaceRight          bool
}

func houseExit(d *Durable, p Project, fid string) ExteriorExit {
	e := ExteriorExit{ID: id(), House: p.ID, Display: p.Display, HouseX: p.X, HouseY: p.Y, FaceRight: true}
	candidates := [][2]int{{86, 16}, {-86, 16}, {0, -85}, {0, 85}, {110, -55}, {-110, -55}}
	free := func(x, y int) bool {
		for _, t := range d.Projects {
			if !t.Hidden && t.ID != p.ID && t.Display == p.Display && absInt(t.X-x) < 45 && absInt(t.Y-y) < 45 {
				return false
			}
		}
		for _, t := range d.Objects {
			if !t.Hidden && t.Display == p.Display && t.House == "" && t.State == "available" && absInt(t.X-x) < 25 && absInt(t.Y-y) < 25 {
				return false
			}
		}
		for id, at := range d.Positions {
			if id != fid && d.HouseOccupants[id] == "" && absInt(at[0]-x) < 20 && absInt(at[1]-y) < 20 {
				return false
			}
		}
		return true
	}
	e.X, e.Y = min(1000, p.X+86), min(1000, p.Y+16)
	for _, o := range candidates {
		x, y := p.X+o[0], p.Y+o[1]
		if posValid(x, y) && free(x, y) {
			e.X, e.Y, e.FaceRight = x, y, o[0] >= 0
			break
		}
	}
	return e
}
