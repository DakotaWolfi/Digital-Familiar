package familiar

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
)

const worldFrontendVersion = 1

var worldFrontendCapabilities = []string{"world.delta", "building.inspect", "resident.pet", "resident.greet", "resident.play"}

type worldFrontendRequest struct {
	Version int               `json:"version"`
	Op      string            `json:"op"`
	Host    string            `json:"host,omitempty"`
	Known   map[string]string `json:"known,omitempty"`
	ID      string            `json:"id,omitempty"`
	Verb    string            `json:"verb,omitempty"`
}

type worldFrontendEntity struct {
	ID       string             `json:"id"`
	Type     string             `json:"type"`
	Name     string             `json:"name"`
	Kind     string             `json:"kind"`
	Point    *[2]int            `json:"point,omitempty"`
	Target   *[2]int            `json:"target,omitempty"`
	Inside   string             `json:"inside,omitempty"`
	Activity string             `json:"activity,omitempty"`
	Speech   string             `json:"speech,omitempty"`
	SpokenAt int64              `json:"spoken_at,omitempty"`
	Guest    bool               `json:"guest,omitempty"`
	Palette  *Palette           `json:"palette,omitempty"`
	Collar   *Collar            `json:"collar,omitempty"`
	Variant  int                `json:"variant,omitempty"`
	Tier     int                `json:"tier,omitempty"`
	Progress int                `json:"progress,omitempty"`
	Carrying *worldFrontendItem `json:"carrying,omitempty"`
}

type worldFrontendItem struct {
	ID, Name, Kind, State string
	Owner                 string             `json:",omitempty"`
	Interior              *InteriorPlacement `json:",omitempty"`
	PixelSize             int                `json:",omitempty"`
	Pixels                string             `json:",omitempty"`
}

func frontendItem(t Toy) worldFrontendItem {
	return worldFrontendItem{t.ID, t.Name, t.Kind, t.State, t.OwnerLabel, t.Interior, t.PixelSize, t.Pixels}
}

type worldFrontendChange struct {
	Key   string              `json:"key"`
	Stamp string              `json:"stamp"`
	Value worldFrontendEntity `json:"value"`
}

type worldFrontendDelta struct {
	Version      int                   `json:"version"`
	Capabilities []string              `json:"capabilities"`
	Host         string                `json:"host"`
	Name         string                `json:"name"`
	Runtime      string                `json:"runtime"`
	Paused       bool                  `json:"paused"`
	Reset        bool                  `json:"reset"`
	Changes      []worldFrontendChange `json:"changes"`
	Removed      []string              `json:"removed"`
}

func (h *Host) worldFrontendSnapshot(c worldFrontendRequest) worldFrontendDelta {
	s := h.Summary()
	reset := c.Host != h.ID || c.Known == nil
	out := worldFrontendDelta{worldFrontendVersion, worldFrontendCapabilities, h.ID, s.Host.Name, s.Version,
		s.WorldPaused, reset, []worldFrontendChange{}, []string{}}
	present := make(map[string]bool)
	positioned := make(map[string]bool, len(s.Residents))
	h.DB.view(func(d *Durable) {
		for _, f := range s.Residents {
			_, positioned[f.ID] = d.Positions[f.ID]
		}
	})
	add := func(v worldFrontendEntity) {
		key := v.Type + ":" + v.ID
		if present[key] {
			return
		}
		present[key] = true
		raw, _ := json.Marshal(v)
		sum := sha256.Sum256(raw)
		stamp := hex.EncodeToString(sum[:12])
		if reset || c.Known[key] != stamp {
			out.Changes = append(out.Changes, worldFrontendChange{key, stamp, v})
		}
	}
	for _, f := range s.Companions() {
		v := worldFrontendEntity{ID: f.ID, Type: "familiar", Name: f.Name, Kind: f.Species,
			Inside: f.Scene.Inside, Activity: f.Activity, Guest: f.Guest != nil, Palette: &f.Palette}
		if f.Guest != nil || positioned[f.ID] {
			v.Point = &f.Position
		}
		if f.Collar.Style != "" {
			v.Collar = &f.Collar
		}
		if f.Scene.HasTarget {
			v.Target = &[2]int{f.Scene.X, f.Scene.Y}
		}
		if f.SpeechMode != "disabled" {
			v.Speech, v.SpokenAt = f.Scene.Speech, f.Scene.SpokenAt
		}
		if f.Scene.Carry != nil {
			t := frontendItem(*f.Scene.Carry)
			// A carried object is already visible. Its storage and owner fields are not needed here.
			t.Owner, t.Interior = "", nil
			v.Carrying = &t
		}
		add(v)
	}
	for _, t := range s.Objects {
		if t.Hidden || contains([]string{"stored", "buried", "carried"}, t.State) {
			continue
		}
		v := worldFrontendEntity{ID: t.ID, Type: "object", Name: t.Name, Kind: t.Kind, Point: &[2]int{t.X, t.Y}}
		if t.Building != nil {
			v.Type, v.Name = "building", t.Building.Title
			v.Variant, v.Tier, v.Progress = t.Building.Variant, t.Building.Tier, t.Progress
		}
		if t.Kind == "pixel" {
			item := frontendItem(t)
			item.Owner, item.Interior = "", nil
			v.Carrying = &item
		}
		add(v)
	}
	if !reset {
		for key := range c.Known {
			if !present[key] {
				out.Removed = append(out.Removed, key)
			}
		}
		sort.Strings(out.Removed)
	}
	return out
}

func (h *Host) handleWorldFrontend(w http.ResponseWriter, r *http.Request) {
	if !h.localOwner(w, r) {
		return
	}
	raw, err := readRequest(w, r)
	var c worldFrontendRequest
	if err != nil || json.Unmarshal(raw, &c) != nil {
		writeReply(w, nil, errors.New("invalid world presentation request"))
		return
	}
	if c.Version != worldFrontendVersion {
		writeReply(w, nil, errors.New("unsupported world presentation version; this runtime supports v1"))
		return
	}
	if c.Op == "snapshot" && len(c.Known) <= worldObjectLimit+512 {
		writeReply(w, h.worldFrontendSnapshot(c), nil)
		return
	}
	if c.Host != h.ID || len(c.ID) != 32 || !hubIdentifier(c.ID, 32) {
		writeReply(w, nil, errors.New("select an entity on this runtime"))
		return
	}
	switch c.Op {
	case "inspect":
		view, err := h.houseView(c.ID)
		if err != nil || view.Structure.Hidden {
			writeReply(w, nil, errors.New("building is unavailable"))
			return
		}
		items := make([]worldFrontendItem, 0, len(view.Items))
		for _, t := range view.Items {
			items = append(items, frontendItem(t))
		}
		writeReply(w, struct {
			Items     []worldFrontendItem `json:"items"`
			Used      int                 `json:"used"`
			Capacity  int                 `json:"capacity"`
			Condition int                 `json:"condition"`
			Occupants []InteriorOccupant  `json:"occupants"`
		}{items, view.Space.Stored, view.Space.Storage, view.Overall, view.OccupantPositions}, nil)
	case "interact":
		verb := c.Verb
		if !contains([]string{"pet", "greet", "play"}, verb) {
			writeReply(w, nil, errors.New("unsupported world interaction"))
			return
		}
		if verb == "greet" {
			verb = "attention"
		}
		v, err := h.onResident(r.Context(), Command{Action: "engage", ID: c.ID, Value: verb})
		writeReply(w, v, err)
	default:
		writeReply(w, nil, errors.New("unsupported world presentation operation"))
	}
}
