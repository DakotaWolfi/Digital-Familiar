package familiar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type Fleet struct {
	Online  []Summary
	Offline []Peer
}

// A second hop also finds enrolled hosts when multicast is unavailable.
func (h *Host) Fleet(ctx context.Context) Fleet {
	fleet := Fleet{Online: []Summary{h.Summary()}}
	seen := map[string]bool{h.ID: true}
	next := h.peers()
	for round := 0; round < 2 && len(next) > 0; round++ {
		var wg sync.WaitGroup
		var mu sync.Mutex
		var more []Peer
		for _, p := range next {
			if seen[p.ID] || len(seen) >= 256 {
				continue
			}
			seen[p.ID] = true
			wg.Add(1)
			go func(p Peer) {
				defer wg.Done()
				c, stop := context.WithTimeout(ctx, 2500*time.Millisecond)
				defer stop()
				var s Summary
				e := h.call(c, p, "status", nil, &s)
				mu.Lock()
				defer mu.Unlock()
				if e != nil || s.Protocol != Protocol || s.Host.ID != p.ID {
					fleet.Offline = append(fleet.Offline, p)
					return
				}
				_ = h.learnRetirements(s.HostRevocations)
				if h.revokedPeer(p.ID) {
					return
				}
				if c := h.routes.contact(p.ID); c.Verified != "" && c.Transport == "direct TLS" {
					s.Host.Address = c.Verified
				} else if c.Observed != "" {
					s.Host.Address = c.Observed
				}
				fleet.Online = append(fleet.Online, s)
				_ = h.rememberPeer(s.Host)
				h.rememberIdentity(s)
				for _, v := range s.Peers {
					if v.ID != h.ID && !h.revokedPeer(v.ID) {
						more = append(more, v)
						if _, err := h.peer(v.ID); err != nil {
							_ = h.rememberPeer(v)
						}
					}
				}
			}(p)
		}
		wg.Wait()
		next = more
	}
	for _, s := range fleet.Online {
		_ = h.learnDeletions(s.Deletions)
		if s.Host.ID != h.ID && !h.revokedPeer(s.Host.ID) {
			h.learnBuildingOwners(s.Residents)
		}
	}
	online := fleet.Online[:0]
	for _, s := range fleet.Online {
		if !h.revokedPeer(s.Host.ID) {
			online = append(online, s)
		}
	}
	fleet.Online = online
	offline := fleet.Offline[:0]
	for _, p := range fleet.Offline {
		if !h.revokedPeer(p.ID) {
			offline = append(offline, p)
		}
	}
	fleet.Offline = offline
	fleet.Online[0] = h.Summary()
	deleted := map[string]uint64{}
	for _, s := range fleet.Online[0].Deletions {
		deleted[s.ID] = s.Epoch
	}
	for i := range fleet.Online {
		r := fleet.Online[i].Residents[:0]
		for _, f := range fleet.Online[i].Residents {
			if deleted[f.ID] < f.Epoch {
				r = append(r, f)
			}
		}
		fleet.Online[i].Residents = r
	}
	sort.Slice(fleet.Online, func(i, j int) bool { return fleet.Online[i].Host.ID < fleet.Online[j].Host.ID })
	return fleet
}
func locate(fleet Fleet, id string) (Summary, Resident, error) {
	var a Summary
	var r Resident
	for _, s := range fleet.Online {
		for _, f := range s.Residents {
			if f.ID == id {
				if r.ID != "" {
					return a, r, errors.New("conflicting authority; operation halted")
				}
				a, r = s, f
			}
		}
	}
	if r.ID == "" {
		return a, r, errors.New("authoritative host unavailable or transfer in progress")
	}
	return a, r, nil
}
func contains(a []string, s string) bool {
	for _, v := range a {
		if v == s {
			return true
		}
	}
	return false
}
func findHost(f Fleet, id string) (Summary, bool) {
	for _, s := range f.Online {
		if s.Host.ID == id {
			return s, true
		}
	}
	return Summary{}, false
}
func eligible(s Summary, id, reason string) bool {
	if s.Draining || s.AdmissionIssue != "" {
		return false
	}
	if reason == "leave" && (s.Host.Role == "collar" || s.Host.Role == "portable") && s.Hardware.BatteryPercent < 0 && (s.Hardware.Charging == nil || !*s.Hardware.Charging) {
		return false
	}
	return s.Available > 0 || contains(s.Reserved, id)
}
func destinations(f Familiar, all Fleet, src, reason, sanctuary string) []Peer {
	order := append([]string{}, f.Preferences[reason]...)
	switch reason {
	case "return-home", "home":
		order = append([]string{f.Home}, order...)
	case "fallback":
		order = append(f.Preferences["maintenance"], order...)
	case "sanctuary":
		if sanctuary != "" {
			order = append([]string{sanctuary}, order...)
		}
	case "leave", "portable":
		for _, s := range all.Online {
			if s.Host.Role == "collar" {
				order = append(order, s.Host.ID)
			}
		}
		for _, s := range all.Online {
			if s.Host.Role == "portable" {
				order = append(order, s.Host.ID)
			}
		}
	case "low-battery":
		for _, s := range all.Online {
			if s.Hardware.Charging != nil && *s.Hardware.Charging {
				order = append(order, s.Host.ID)
			}
		}
	}
	order = append(order, f.Preferences["fallback"]...)
	rest := append([]Summary{}, all.Online...)
	sort.SliceStable(rest, func(i, j int) bool { return rest[i].Hardware.FreeRAMMiB > rest[j].Hardware.FreeRAMMiB })
	for _, s := range rest {
		order = append(order, s.Host.ID)
	}
	var a []Peer
	seen := map[string]bool{src: true}
	for _, id := range order {
		if seen[id] {
			continue
		}
		seen[id] = true
		s, ok := findHost(all, id)
		if !ok || !eligible(s, f.ID, reason) {
			continue
		}
		if reason == "fallback" && !contains(f.Preferences["fallback"], id) && !contains(f.Preferences["maintenance"], id) {
			continue
		}
		if reason == "sanctuary" && sanctuary != "" && id != sanctuary {
			continue
		}
		if reason == "sanctuary" && s.Host.Role != "sanctuary" && id != sanctuary {
			continue
		}
		if reason == "portable" && s.Host.Role != "portable" && s.Host.Role != "collar" {
			continue
		}
		a = append(a, s.Host)
	}
	return a
}
func (h *Host) ownerAt(ctx context.Context, p Peer, c Command, out any) error {
	if p.ID != h.ID {
		return h.call(ctx, p, "owner", c, out)
	}
	v, e := h.onResident(ctx, c)
	if e != nil || out == nil {
		return e
	}
	return convert(v, out)
}
func (h *Host) one(ctx context.Context, j Job, reason string) (p Progress) {
	p = Progress{ID: j.ID, Destination: j.Destination, Phase: "locate"}
	defer func() {
		if !p.Ready {
			h.failed(p.Detail)
			if p.Phase == "migration" || p.Phase == "verify" {
				stage := "Recovery required"
				var current Familiar
				if src, e := h.peer(p.Source); e == nil && h.ownerAt(ctx, src, Command{Action: "get", ID: j.ID}, &current) == nil && current.ID == j.ID {
					stage = "Source retained"
				}
				h.recordStage(j.ID, p.Source, p.Destination, stage)
			}
			p.Detail = strings.TrimSpace(p.Detail + " " + help(p.Detail))
		}
	}()
	all := h.Fleet(ctx)
	src, r, e := locate(all, j.ID)
	if e != nil {
		p.Detail = e.Error()
		return p
	}
	p.Source = src.Host.ID
	var f Familiar
	if e = h.ownerAt(ctx, src.Host, Command{Action: "get", ID: r.ID}, &f); e != nil {
		p.Detail = e.Error()
		return p
	}
	var sanctuary string
	h.DB.view(func(d *Durable) { sanctuary = d.Config.Sanctuary })
	p.Alternatives = destinations(f, all, p.Source, reason, sanctuary)
	if reason == "return-home" || reason == "home" {
		p.Destination = f.Home
	}
	if p.Destination == "" {
		if reason == "leave" {
			for _, id := range f.Preferences["leave"] {
				if s, ok := findHost(all, id); ok && eligible(s, f.ID, "leave") {
					p.Destination = id
					break
				}
			}
			if p.Destination == "" {
				for _, s := range all.Online {
					if s.Host.Role == "collar" && (p.Destination == "" || s.Host.ID == f.Home) {
						p.Destination = s.Host.ID
					}
				}
			}
		} else if len(p.Alternatives) > 0 {
			p.Destination = p.Alternatives[0].ID
		}
	}
	h.recordStage(j.ID, p.Source, p.Destination, "Checking destination")
	p.Phase = "preflight"
	dst, ok := findHost(all, p.Destination)
	if !ok {
		p.Detail = "destination is unavailable"
		return p
	}
	if p.Destination != p.Source || reason == "leave" {
		if e = h.checkDestination(ctx, dst.Host, j.ID, reason); e != nil {
			p.Detail = e.Error()
			return p
		}
	}
	if p.Destination != p.Source {
		if dst.Draining {
			p.Detail = "destination has no usable capacity"
			return p
		}
		p.Phase = "migration"
		if e = h.ownerAt(ctx, src.Host, Command{Action: "move", ID: j.ID, Target: p.Destination, Reason: reason}, nil); e != nil {
			p.Detail = e.Error()
			return p
		}
	} else if reason == "home" || reason == "portable" || reason == "sanctuary" || reason == "fallback" {
		p.Detail = "evacuation destination is the current host"
		return p
	}
	p.Phase = "verify"
	after := h.Fleet(ctx)
	at, rr, e := locate(after, j.ID)
	if e != nil || at.Host.ID != p.Destination || rr.Epoch < r.Epoch {
		p.Detail = "destination activation not confirmed"
		return p
	}
	original := p.Source
	if original == p.Destination && len(f.History) > 0 {
		last := f.History[len(f.History)-1]
		complete := false
		if at.Host.ID == h.ID {
			complete = h.closed(last.Tx)
		} else {
			_ = h.call(ctx, at.Host, "closed", last.Tx, &complete)
		}
		if !complete {
			original = last.From
		}
	}
	if original != p.Destination {
		old, ok := findHost(after, original)
		if !ok || old.Outgoing[j.ID] != "" {
			p.Detail = "source release not confirmed"
			return p
		}
		for _, resident := range old.Residents {
			if resident.ID == j.ID {
				p.Detail = "source still active"
				return p
			}
		}
	}
	h.recordStage(j.ID, p.Source, p.Destination, "Completed")
	p.Phase = "ready"
	p.Ready = true
	return p
}
func (h *Host) travel(ctx context.Context, jobs []Job, reason string) Report {
	rep := Report{Ready: len(jobs) > 0, Items: make([]Progress, 0, len(jobs))}
	seen := map[string]bool{}
	for _, j := range jobs {
		if j.ID == "" || seen[j.ID] {
			return Report{Items: []Progress{{ID: j.ID, Phase: "selection", Detail: "each selected familiar needs one destination"}}}
		}
		seen[j.ID] = true
	}
	for _, j := range jobs {
		p := h.one(ctx, j, reason)
		rep.Items = append(rep.Items, p)
		rep.Ready = rep.Ready && p.Ready
	}
	if rep.Ready && len(jobs) > 1 {
		final := h.Fleet(ctx)
		for i := range rep.Items {
			p := &rep.Items[i]
			s, _, e := locate(final, p.ID)
			if e != nil || s.Host.ID != p.Destination {
				p.Phase = "verify"
				p.Detail = "residence changed before group departure"
				p.Ready = false
				rep.Ready = false
			}
		}
	}

	return rep
}
func (h *Host) evacuate(ctx context.Context, policy string, jobs []Job) (Report, error) {
	var c Config
	h.DB.view(func(d *Durable) { c = d.Config })
	if policy == "" {
		policy = "preferences"
	}
	if !contains([]string{"ask", "persist", "home", "fallback", "portable", "sanctuary", "selected", "preferences"}, policy) {
		return Report{}, errors.New("unknown evacuation policy")
	}
	if policy == "ask" {
		r := Report{}
		for _, f := range h.Summary().Residents {
			r.Items = append(r.Items, Progress{ID: f.ID, Source: h.ID, Destination: f.Home, Phase: "awaiting owner decision"})
		}
		return r, nil
	}
	e := h.DB.update(func(d *Durable) error { d.Draining = true; d.ResumeOnRestart = false; return nil })
	if e != nil {
		return Report{}, e
	}
	s := h.Summary()
	r := Report{Ready: true}
	selected := map[string]string{}
	for _, j := range jobs {
		selected[j.ID] = j.Destination
	}
	persisted := 0
	for _, f := range s.Residents {
		action := policy
		if action == "preferences" {
			action = c.ShutdownPolicy
			if v, ok := h.resident(f.ID); ok {
				var saved string
				readPreference(v, shutdownPreferenceKey, &saved)
				if saved != "" {
					action = saved
				}
			}
		}
		target := selected[f.ID]
		if target != "" && policy == "preferences" {
			action = "selected"
		}
		if action == "persist" || action == "home" && f.Home == h.ID {
			persisted++
			r.Items = append(r.Items, Progress{ID: f.ID, Source: h.ID, Destination: h.ID, Phase: "persisted", Ready: true})
			continue
		}
		if action == "ask" || action == "selected" && target == "" {
			r.Items = append(r.Items, Progress{ID: f.ID, Phase: "select destination"})
			r.Ready = false
			continue
		}
		p := h.one(ctx, Job{f.ID, target}, action)
		if !p.Ready && target == "" && contains([]string{"fallback", "portable", "sanctuary"}, action) {
			for _, v := range p.Alternatives {
				if v.ID == p.Destination {
					continue
				}
				if _, ok := h.resident(f.ID); !ok {
					break
				}
				p = h.one(ctx, Job{f.ID, v.ID}, action)
				if p.Ready {
					break
				}
			}
		}
		r.Items = append(r.Items, p)
		r.Ready = r.Ready && p.Ready
	}
	global, safe := h.globalEvacuation(ctx)
	r.Items = append(r.Items, global...)
	r.Ready = r.Ready && safe
	e = h.DB.update(func(d *Durable) error {
		pending := len(d.Staged) > 0 || hubPending(d) > 0
		for _, o := range d.Out {
			pending = pending || o.Phase != "cancelled"
		}
		r.SafeShutdown = r.Ready && !pending && len(d.Residents) == persisted
		r.Ready = r.Ready && r.SafeShutdown
		d.ResumeOnRestart = r.SafeShutdown
		return nil
	})
	if e != nil {
		r.Ready = false
		r.SafeShutdown = false
		return r, e
	}
	return r, nil
}
func (h *Host) resident(id string) (Familiar, bool) {
	var f Familiar
	var ok bool
	h.DB.view(func(d *Durable) {
		f, ok = d.Residents[id]
		if ok {
			f = copyState(f)
		}
	})
	return f, ok
}
func (h *Host) withFamiliar(id string, fn func(*Familiar) error) error {
	return h.DB.update(func(d *Durable) error {
		f, ok := d.Residents[id]
		if !ok {
			return errAbsent
		}
		if e := fn(&f); e != nil {
			return e
		}
		if !stateFits(d.Config, f) {
			return errors.New("state quota reached")
		}
		d.Residents[id] = f
		return nil
	})
}
func (h *Host) slot(ctx context.Context, to, id string, on bool) error {
	if to == h.ID {
		return h.reserve(id, on)
	}
	p, e := h.resolve(ctx, to)
	if e != nil {
		return e
	}
	op := "unreserve"
	if on {
		op = "reserve"
	}
	return h.call(ctx, p, op, id, nil)
}
func (h *Host) onResident(ctx context.Context, c Command) (any, error) {
	if c.Action == "delete" {
		return h.deleteResident(ctx, c)
	}
	if c.Action == "rename" || c.Action == "palette" {
		return nil, h.customise(c)
	}
	f, ok := h.resident(c.ID)
	if !ok {
		return nil, errAbsent
	}
	switch c.Action {
	case "get":
		return f, nil
	case "inspect":
		return h.inspect(f), nil
	case "engage":
		return h.engage(c)
	case "object":
		return h.toy(c)
	case "world":
		return h.world(c)
	case "travel-recall":
		return h.recallExpedition(ctx, c)
	case "move", "set-home":
		if _, loaded := h.activeJobs.LoadOrStore(c.ID, true); loaded {
			return nil, errors.New("another owner operation is in progress")
		}
		defer h.activeJobs.Delete(c.ID)
		if c.Action == "move" {
			return nil, h.move(ctx, c.ID, c.Target, c.Reason)
		}
		f, ok = h.resident(c.ID)
		if !ok {
			return nil, errAbsent
		}
		if _, e := h.resolve(ctx, c.Target); e != nil {
			return nil, e
		}
		if h.revokedPeer(c.Target) || h.routes.contact(c.Target).Conflict {
			return nil, errors.New("the selected home is retired or has a conflicting identity")
		}
		if c.Reserve && c.Target == h.ID {
			hw := h.Probe.get()
			if e := h.DB.update(func(d *Durable) error {
				v, ok := d.Residents[c.ID]
				if !ok {
					return errAbsent
				}
				if _, exists := d.Reservations[c.ID]; !exists {
					if e := capacity(d, hw, c.ID); e != nil {
						return e
					}
					d.Reservations[c.ID] = realm(d)
				}
				v.Home = h.ID
				if !stateFits(d.Config, v) {
					return errors.New("state quota reached")
				}
				d.Residents[c.ID] = v
				return nil
			}); e != nil {
				return nil, e
			}
		} else {
			if c.Reserve {
				if e := h.slot(ctx, c.Target, c.ID, true); e != nil {
					return nil, e
				}
			}
			if e := h.withFamiliar(c.ID, func(v *Familiar) error { v.Home = c.Target; return nil }); e != nil {
				return nil, e
			}
		}
		if f.Home != "" && f.Home != c.Target && !h.revokedPeer(f.Home) {
			if e := h.slot(ctx, f.Home, c.ID, false); e != nil {
				return nil, fmt.Errorf("home changed; old reservation still held: %w", e)
			}
		}
		return nil, nil
	case "preferences":
		if !contains([]string{"leave", "low-battery", "maintenance", "fallback", "exploration", "home", "portable", "sanctuary"}, c.Reason) {
			return nil, errors.New("invalid preference reason")
		}
		return nil, h.withFamiliar(c.ID, func(f *Familiar) error { f.Preferences[c.Reason] = c.Hosts; return nil })
	case "remember":
		if len(c.Text) == 0 || len(c.Text) > 4096 || !contains([]string{"private", "shareable"}, c.Value) {
			return nil, errors.New("specify private or shareable memory and text")
		}
		return nil, h.withFamiliar(c.ID, func(f *Familiar) error { f.remember("discovery", c.Text, "", c.Value); return nil })
	case "sharing":
		if !contains([]string{"none", "friends", "allowlist"}, c.Value) {
			return nil, errors.New("unknown memory policy")
		}
		return nil, h.withFamiliar(c.ID, func(f *Familiar) error { f.Sharing = c.Value; f.ShareWith = c.Hosts; return nil })
	case "persona":
		if c.Name != "" {
			var e error
			c.Name, e = nameFor(c.Name)
			if e != nil {
				return nil, e
			}
		}
		if len(c.Name) > 96 || len(c.Text) > 128 || len(c.Value) > 64 {
			return nil, errors.New("description too long")
		}
		return nil, h.withFamiliar(c.ID, func(f *Familiar) error {
			if c.Name != "" {
				f.Name = c.Name
			}
			if c.Text != "" {
				f.Personality = c.Text
			}
			if c.Value != "" {
				f.Appearance = c.Value
			}
			return nil
		})
	case "inference-privacy":
		if c.Target != "" {
			if _, e := h.resolve(ctx, c.Target); e != nil {
				return nil, e
			}
		}
		return nil, h.withFamiliar(c.ID, func(f *Familiar) error { f.RemoteInference = c.Target; return nil })
	case "mind-settings", "mind-configure", "inference-diagnostics", "language-test", "chat-start", "chat-poll", "chat-cancel":
		return h.mindCommand(f, c)

	case "summarise", "plan", "social-dialogue":
		return h.reflective(ctx, f, c.Action, c.Other)
	case "chat":
		a, e := h.chat(ctx, f, c.Text)
		if e == nil && a.Mode == "local behaviour" && f.RemoteInference == "" && h.hostConfig().Model.Engine == "" {
			_ = h.withFamiliar(f.ID, func(v *Familiar) error { l := v.life(); l.Turns++; v.setLife(l); return nil })
		}
		return a, e
	case "interact":
		return nil, h.DB.update(func(d *Durable) error { return eventPair(d, c.ID, c.Other, c.Value, c.Text) })
	}
	return nil, errors.New("unknown resident action")
}
func remoteAction(a string) bool {
	return contains([]string{"status", "fleet", "return-home", "prepare-to-leave", "evacuate", "resume", "home-availability", "config", "configure", "recover", "reserve", "unreserve", "locate", "travel-host"}, a)
}
func (h *Host) Do(ctx context.Context, c Command) (any, error) {
	if c.Via != "" && c.Via != h.ID {
		if !remoteAction(c.Action) {
			return nil, errors.New("unsupported remote owner operation")
		}
		p, e := h.resolve(ctx, c.Via)
		if e != nil {
			return nil, e
		}
		c.Via = ""
		var result any
		e = h.call(ctx, p, "control", c, &result)
		return result, e
	}

	if strings.HasPrefix(c.Action, "global-") {
		return h.globalTravel(ctx, c)
	}
	switch c.Action {
	case "desktop-habitat", "desktop-habitat-save", "desktop-displays", "desktop-identify":
		return h.desktopCommand(c)
	case "print-status":
		return h.printStatus(ctx), nil
	case "print-config":
		return nil, h.DB.update(func(d *Durable) error { return configurePrinting(d, c.Text) })
	case "print-consent":
		return nil, h.withFamiliar(c.ID, func(f *Familiar) error {
			if c.Reserve {
				f.Preferences[printConsentKey] = []string{"yes"}
			} else {
				delete(f.Preferences, printConsentKey)
			}
			return nil
		})
	case "print-novelty":
		return nil, h.manualNovelty(ctx, c)
	case "identity-backup":
		return backupIdentity(h, c.Reason)
	case "identity-restore":
		return nil, h.restoreIdentity(c)
	case "identity-activate":
		return nil, h.activateRestored(ctx, c.Text)
	case "host-management":
		return h.hostManagement(ctx), nil
	case "host-identity":
		return nil, h.setHostIdentity(c)
	case "host-revoke":
		return nil, h.revokeHost(ctx, c)
	case "host-prune-offline":
		return nil, h.pruneOfflineHost(ctx, c)
	case "host-retire-local":
		if c.Text != "retire "+h.ID {
			return nil, errors.New("confirm retirement of this host ID")
		}
		return h.retire()
	case "host-revoke-ticket":
		var r HostRevocation
		if json.Unmarshal([]byte(c.Text), &r) != nil {
			return nil, errors.New("invalid retirement proof")
		}
		return nil, h.importRetirement(r)
	case "host-replacement-invite":
		if !h.revokedPeer(c.ID) || c.Text != "replace "+c.ID {
			return nil, errors.New("select and confirm a retired host identity")
		}
		return h.invite()
	case "status":
		return h.Summary(), nil
	case "fleet":
		return h.Fleet(ctx), nil
	case "invite":
		return h.invite()
	case "join":
		if c.Invitation != nil && c.Target != "" {
			a, e := addressAt(c.Target)
			if e != nil {
				return nil, e
			}
			v := *c.Invitation
			v.Host.Address = a
			c.Invitation = &v
		}
		return nil, h.join(ctx, c.Invitation)
	case "diagnostics":
		return h.diagnostics(ctx, false), nil
	case "diagnostic-export":
		return h.diagnostics(ctx, true), nil
	case "test-connection":
		return h.directTest(ctx, c.ID, c.Target)
	case "destinations":
		return h.destinationList(ctx, c.ID), nil
	case "objects":
		return h.toy(c)
	case "stages":
		return h.stages(), nil
	case "peer":
		if c.Card == nil {
			return nil, errors.New("peer card required")
		}
		var s Summary
		if e := h.call(ctx, *c.Card, "status", nil, &s); e != nil {
			return nil, e
		}
		return nil, h.rememberPeer(s.Host)
	case "config":
		var v Config
		h.DB.view(func(d *Durable) { v = d.Config })
		return v, nil
	case "configure":
		if c.Settings == nil {
			return nil, errors.New("settings required")
		}
		v := *c.Settings
		if e := validateConfig(v); e != nil {
			return nil, e
		}
		e := h.DB.update(func(d *Durable) error {
			if len(claimed(d))+v.ReservedSlots > v.MaxResidents {
				return errors.New("capacity below current commitments")
			}
			for _, f := range d.Residents {
				if !stateFits(v, f) {
					return errors.New("quota below resident size")
				}
			}
			if len(d.Staged)+len(d.Out) > 0 {
				return errors.New("finish transfers before changing resource limits")
			}
			d.Config = v
			return nil
		})
		if e == nil {
			h.Probe.rate(0)
		}
		return v, e
	case "create":
		return h.create(c.Name, c.Value)
	case "return-home":
		jobs := c.Jobs
		if len(jobs) == 0 {
			jobs = []Job{{ID: c.ID}}
		}
		return h.travel(ctx, jobs, "return-home"), nil
	case "prepare-to-leave":
		if len(c.Jobs) == 0 && c.ID != "" {
			c.Jobs = []Job{{c.ID, c.Target}}
		}
		return h.travel(ctx, c.Jobs, "leave"), nil
	case "migrate":
		if c.Reason == "" {
			c.Reason = "exploration"
		}
		return h.travel(ctx, []Job{{c.ID, c.Target}}, c.Reason), nil
	case "evacuate":
		return h.evacuate(ctx, c.Value, c.Jobs)
	case "resume":
		return nil, h.DB.update(func(d *Durable) error {
			if h.stopPreparing.Load() || h.stopRequested.Load() {
				return errors.New("the runtime is shutting down")
			}
			d.Draining = false
			d.ResumeOnRestart = false
			return nil
		})
	case "recover":
		h.Recover(ctx)
		return h.Summary(), nil
	case "reserve", "unreserve":
		if c.Target == "" {
			c.Target = h.ID
		}
		return nil, h.slot(ctx, c.Target, c.ID, c.Action == "reserve")
	case "travel-host":
		switch c.Value {
		case "", "travel":
			return h.travelInfo(""), nil
		case "travel-settings", "resource-profile":
			return h.world(c)
		case "pause":
			return nil, h.DB.update(func(d *Durable) error {
				cfg := travelSettings(d)
				cfg.Paused = c.Reserve
				d.Travel = &cfg
				return nil
			})
		}
		return nil, errors.New("unknown travel host action")
	case "graphics":
		if !ValidGraphics(c.Value) {
			return nil, errors.New("Choose Classic, Illustrated Eco, or Illustrated Full.")
		}
		return nil, h.DB.update(func(d *Durable) error {
			d.Config.Graphics = c.Value
			if c.Text == "motion" {
				d.Config.ReducedMotion = c.Reserve
			}
			return nil
		})
	case "desktop-scale":
		if c.X < minScale || c.X > maxScale {
			return nil, errors.New("choose a desktop size between 50 and 250 percent")
		}
		return nil, h.DB.update(func(d *Durable) error { d.Config.Scale = c.X; return nil })
	case "interface-theme":
		if !contains([]string{"system", "light", "dark"}, c.Value) {
			return nil, errors.New("choose a valid interface theme")
		}
		return nil, h.DB.update(func(d *Durable) error { d.Config.Theme = c.Value; return nil })
	case "interface-language":
		if !contains([]string{"en", "de"}, c.Value) {
			return nil, errors.New("choose English or German")
		}
		return nil, h.DB.update(func(d *Durable) error { d.Config.Language = c.Value; return nil })
	case "inference-models", "inference-test":
		return h.inferenceOptions(ctx, c.Action)
	case "benchmark":
		return h.serveInference(ctx, inferenceRequest{Prompt: "Count to ten."}, false)
	case "locate", "home-availability":
		all := h.Fleet(ctx)
		s, f, e := locate(all, c.ID)
		if e != nil {
			return nil, e
		}
		if c.Action == "locate" {
			return s.Host, nil
		}
		v, ok := findHost(all, f.Home)
		return map[string]any{"Home": f.Home, "Retired": h.revokedPeer(f.Home), "Online": ok, "Available": ok && (s.Host.ID == f.Home || h.checkDestination(ctx, v.Host, f.ID, "return-home") == nil), "Summary": v}, nil
	case "inspect", "engage", "object", "world", "travel-recall", "get", "rename", "palette", "delete", "set-home", "preferences", "remember", "sharing", "persona", "inference-privacy", "mind-settings", "mind-configure", "inference-diagnostics", "language-test", "chat-start", "chat-poll", "chat-cancel", "chat", "interact", "summarise", "plan", "social-dialogue":
		if c.Action == "world" && c.ID == "" {
			return h.world(c)
		}
		if c.Action == "interact" && h.isGlobalVisitor(c.Other) {
			c.ID, c.Other = c.Other, c.ID
			return h.visitorInteraction(c)
		}
		if _, ok := h.resident(c.ID); ok {
			return h.onResident(ctx, c)
		}
		if h.isGlobalVisitor(c.ID) {
			if c.Action == "interact" {
				return h.visitorInteraction(c)
			}
			return h.visitCommand(c)
		}
		s, _, e := locate(h.Fleet(ctx), c.ID)
		if e != nil {
			return nil, e
		}
		var v any
		e = h.call(ctx, s.Host, "owner", c, &v)
		return v, e
	}
	return nil, errors.New("unknown action " + strings.TrimSpace(c.Action))
}

func (h *Host) resolve(ctx context.Context, id string) (Peer, error) {
	p, e := h.peer(id)
	if e == nil {
		return p, nil
	}
	h.Fleet(ctx)
	return h.peer(id)
}
