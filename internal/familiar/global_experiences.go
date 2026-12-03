package familiar

import (
	"context"
	"errors"
	"sort"
)

// Only these public facts cross household boundaries. The resident snapshot
// remains owner-encrypted and is never loaded by a visitor host.
type visitExperience struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Peer string `json:"peer,omitempty"`
	Item string `json:"item,omitempty"`
	Type string `json:"type,omitempty"`
}

type visitEvent struct {
	Trip, Instance string
	Epoch          uint64
	Experience     visitExperience
	Escrow         *Toy
}

type visitGift struct{ Owner, Object string }

const visitHistoryKey = "digital-familiar/global-visits/1"

type VisitHistory struct {
	Host        string
	Count       int
	Last        int64
	Experiences int
}

func recordGlobalVisit(f *Familiar, host string, experiences int) {
	var recent []VisitHistory
	readPreference(*f, visitHistoryKey, &recent)
	entry := VisitHistory{Host: host, Count: 1, Last: now(), Experiences: experiences}
	for i, old := range recent {
		if old.Host == host {
			entry.Count = min(999, old.Count+1)
			recent = append(recent[:i], recent[i+1:]...)
			break
		}
	}
	recent = append([]VisitHistory{entry}, recent...)
	writePreference(f, visitHistoryKey, recent[:min(12, len(recent))])
}

func portableVisitKind(kind string) bool {
	return contains([]string{"ball", "toy", "puzzle", "ornament", "component", "wood", "cloth", "metal", "wire", "paper", "crystal"}, kind)
}

func availableVisitObject(t Toy) bool {
	return hubIdentifier(t.ID, 32) && portableVisitKind(t.Kind) && !t.Pinned && !t.Hidden && !t.Locked && !t.Structure && t.House == "" &&
		t.Actor == "" && t.ReservedFor == "" && t.SupplyFor == "" && !t.Favourite && t.Improvement == nil && (t.State == "available" || t.State == "placed" || t.State == "dropped")
}

func queueVisitEvent(d *Durable, a guestActivity, kind, peer string, escrow *Toy) error {
	experience := visitExperience{ID: id(), Kind: kind, Peer: peer}
	if escrow != nil {
		experience.Item, experience.Type = escrow.ID, escrow.Kind
	}
	return queueVisitRecord(d, a, experience, escrow)
}

func queueVisitRecord(d *Durable, a guestActivity, experience visitExperience, escrow *Toy) error {
	if !a.Trip.Experiences {
		return errors.New("the travel hub has not enabled persistent visitor experiences")
	}
	state := initHubState(d)
	g := state.Visits[a.Trip.ID]
	if g.Instance == "" || g.Stopping || g.Epoch != a.Trip.Epoch {
		return errors.New("visitor custody changed")
	}
	if len(state.Events) >= 48 {
		return errors.New("wait for the travel hub to checkpoint pending experiences")
	}
	if escrow != nil {
		count := len(state.Cargo[a.Trip.ID])
		for _, v := range state.Events {
			if v.Trip == a.Trip.ID && v.Escrow != nil {
				count++
			}
		}
		if count >= 4 {
			return errors.New("the visitor is carrying the maximum number of items")
		}
	}
	for _, v := range state.Events {
		if v.Trip == a.Trip.ID && v.Experience.Kind == experience.Kind && v.Experience.Peer == experience.Peer && v.Experience.Item == experience.Item {
			return nil
		}
	}
	if state.Events == nil {
		state.Events = map[string]visitEvent{}
	}
	state.Events[experience.ID] = visitEvent{Trip: a.Trip.ID, Instance: g.Instance, Epoch: g.Epoch, Experience: experience, Escrow: escrow}
	if escrow != nil {
		delete(d.Objects, escrow.ID)
	}
	return nil
}

func (h *Host) flushVisitorEvents(ctx context.Context, link hubLink) error {
	var events map[string]visitEvent
	h.DB.view(func(d *Durable) { events = copyState(d.Global.Events) })
	ids := make([]string, 0, len(events))
	for id := range events {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var first error
	for _, id := range ids[:min(4, len(ids))] {
		e := events[id]
		params := map[string]any{"id": e.Trip, "event_id": id, "instance": e.Instance, "epoch": e.Epoch, "kind": e.Experience.Kind}
		if e.Experience.Peer != "" {
			params["peer"] = e.Experience.Peer
		}
		if e.Experience.Item != "" {
			params["item"], params["type"] = e.Experience.Item, e.Experience.Type
		}
		var receipt struct{ Recorded, Final bool }
		err := h.hubPost(ctx, link, link.Token, "experience", params, &receipt)
		if err != nil {
			var rejected hubOperationError
			if !errors.As(err, &rejected) {
				return errors.Join(first, err)
			}
			if rejected.Reason == "unknown-operation" {
				first = errors.Join(first, err)
				continue
			}
			if err = h.hubPost(ctx, link, link.Token, "experience-status", params, &receipt); err != nil {
				return errors.Join(first, err)
			}
			// These authenticated refusal codes cannot succeed on retry under the
			// same request and may release an uncommitted reservation.
			if rejected.Reason == "duplicate-visit-item" {
				first = errors.Join(first, err)
				continue
			}
			if contains([]string{"visit-journal-full", "guest-interaction-disabled", "invalid-guest-event", "guest-item-unavailable"}, rejected.Reason) {
				receipt.Final = true
			}
		}
		if !receipt.Final {
			continue
		}
		if err := h.DB.update(func(d *Durable) error {
			pending, ok := d.Global.Events[id]
			if !ok {
				return nil
			}
			if !receipt.Recorded && pending.Escrow != nil {
				if _, present := d.Objects[pending.Escrow.ID]; present {
					return errors.New("unresolved visitor object identity conflict")
				}
				worldInit(d)
				d.Objects[pending.Escrow.ID] = *pending.Escrow
			}
			if receipt.Recorded && pending.Escrow != nil && d.Global.Visits[pending.Trip].Instance != "" {
				if d.Global.Cargo == nil {
					d.Global.Cargo = map[string]map[string]visitExperience{}
				}
				if d.Global.Cargo[pending.Trip] == nil {
					d.Global.Cargo[pending.Trip] = map[string]visitExperience{}
				}
				d.Global.Cargo[pending.Trip][pending.Experience.Item] = pending.Experience
			}
			if receipt.Recorded && pending.Experience.Kind == "gift-out" {
				v := pending.Experience
				if _, present := d.Objects[v.Item]; present {
					return errors.New("unresolved visitor gift identity conflict")
				}
				worldInit(d)
				at, display := residentLocation(d, v.Peer)
				d.Objects[v.Item] = Toy{ID: v.Item, Kind: v.Type, Gift: true, Owner: v.Peer, Created: now(), Display: display, X: at[0], Y: at[1]}.normal(h.ID)
				delete(d.Global.Cargo[pending.Trip], v.Item)
			}
			delete(d.Global.Events, id)
			return nil
		}); err != nil {
			first = errors.Join(first, err)
		} else {
			h.showVisitorReceipt(e, receipt.Recorded)
		}
	}
	return first
}

func applyVisitExperiences(d *Durable, f *Familiar, trip HubTrip, entries []visitExperience) error {
	seen := map[string]bool{}
	items := inventory(*f)
	owned := map[string]bool{}
	for _, item := range items {
		owned[item.ID] = true
	}
	given := map[string]bool{}
	for _, e := range entries {
		if e.Kind == "gift-out" && hubIdentifier(e.Item, 32) && hubIdentifier(e.Peer, 32) {
			given[e.Item] = true
		}
	}
	acquired := 0
	for _, e := range entries {
		if !hubIdentifier(e.ID, 32) || seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		if contains([]string{"met", "played", "hosted", "gift", "gift-out"}, e.Kind) {
			if !hubIdentifier(e.Peer, 32) || e.Peer == f.ID {
				continue
			}
			if f.Relationships == nil {
				f.Relationships = map[string]int{}
			}
			if _, exists := f.Relationships[e.Peer]; exists || len(f.Relationships) < 128 {
				f.Relationships[e.Peer] = min(100, f.Relationships[e.Peer]+3)
			}
		}
		message := ""
		switch e.Kind {
		case "met":
			message = "Met a familiar while travelling."
		case "played":
			message = "Played with a familiar in another household."
		case "hosted":
			message = "Was welcomed into a resident’s house."
		case "maintained":
			message = "Helped care for a communal building."
		case "gift-out":
			message = "Gave a travelling keepsake to a friend."
		case "collected", "gift":
			if !hubIdentifier(e.Item, 32) || !portableVisitKind(e.Type) || owned[e.Item] || given[e.Item] {
				continue
			}
			// The hub accepts at most four acquired objects per trip. Keep those
			// actual IDs even if the ordinary inventory has filled during travel.
			// Claiming fails closed if the resulting familiar exceeds its quota.
			if acquired >= 4 {
				return errors.New("return needs room for acquired visitor possessions")
			}
			acquired++
			owned[e.Item] = true
			items = append(items, Toy{ID: e.Item, Kind: e.Type, Gift: e.Kind == "gift", Name: e.Type, Owner: f.ID, State: "stored", Durability: 100, Created: now()})
			message = "Brought home a " + e.Type + " from a visit."
		}
		if message != "" {
			f.remember("travel", message, trip.Destination, "private")
		}
	}
	setInventory(f, items)
	return nil
}

func availableGuestCargo(d *Durable, trip, item string) visitExperience {
	for _, pending := range d.Global.Events {
		if pending.Trip == trip && pending.Experience.Kind == "gift-out" && pending.Experience.Item == item {
			return visitExperience{}
		}
	}
	return d.Global.Cargo[trip][item]
}

func (h *Host) showVisitorReceipt(e visitEvent, recorded bool) {
	if !contains([]string{"gift", "gift-out", "collected", "maintained"}, e.Experience.Kind) {
		return
	}
	h.globalViewMu.Lock()
	defer h.globalViewMu.Unlock()
	a := h.globalActivities[e.Trip]
	if !a.active() || a.Trip.Epoch != e.Epoch || a.Encounter.Kind != "" && a.Encounter.Complete == 0 {
		return
	}
	if !recorded {
		a.Feedback = "The Travel Hub declined the interaction. No item changed hands."
	} else {
		a.Feedback = map[string]string{"gift": "Gift received by the visitor.", "gift-out": "Gift received by the resident.", "collected": "The visitor collected the object.", "maintained": "The visitor helped maintain the building."}[e.Experience.Kind]
		if e.Experience.Kind == "gift" || e.Experience.Kind == "gift-out" {
			a.Scene.Speech, a.Scene.SpokenAt = "Thank you!", now()
			if a.Encounter.Complete != 0 {
				a.Name = "greeting"
			}
		}
	}
	h.globalActivities[e.Trip] = a
}
