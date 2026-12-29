package familiar

import (
	legal "collar.pet/familiar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

func claimed(d *Durable) map[string]bool {
	m := map[string]bool{}
	if d.Global != nil {
		for id := range d.Global.Visits {
			m[guestSlot(id)] = true
		}
		for _, j := range d.Global.Returns {
			m[j.Familiar.ID] = true
		}
		for _, j := range d.Global.Out {
			m[j.Familiar.ID] = true
		}
	}
	for k := range d.Reservations {
		m[k] = true
	}
	for k := range d.Residents {
		m[k] = true
	}
	for _, t := range d.Staged {
		m[t.Familiar.ID] = true
	}
	for _, o := range d.Out {
		if o.Phase == "offering" {
			m[o.Transfer.Familiar.ID] = true
		}
	}
	for fid := range d.Trips {
		if d.Deletions[fid].Epoch == 0 {
			m[fid] = true
		}
	}
	return m
}
func limit(c Config, hw Hardware) int {
	n := c.MaxResidents
	if c.AutoCapacity {
		n = min(n, recommended(c, hw))
	}
	return n
}
func capacity(d *Durable, hw Hardware, fid string) error {
	if d.BackupHold {
		return errors.New("activate the restored identity before accepting arrivals")
	}
	if d.Retirement != nil {
		return errors.New("this host is retired")
	}
	if d.UpdateLocked {
		return errors.New("host update in progress")
	}
	if d.Draining {
		return errors.New("host is evacuating")
	}
	if m := resourceFault(d.Config, hw); m != "" {
		return errors.New(m)
	}
	m := claimed(d)
	m[fid] = true
	n := len(m) + d.Config.ReservedSlots
	if n > limit(d.Config, hw) {
		return errors.New("no resident slot available")
	}
	ram, disk := commitments(d.Config, m)
	if hw.FreeRAMMiB-d.Config.ReserveRAMMiB < ram {
		return errors.New("reserved RAM or per-familiar budget exceeded")
	}
	if (hw.DiskMiB-d.Config.ReserveDiskMiB)*1024 < disk {
		return errors.New("state storage budget exceeded")
	}
	return nil
}
func (h *Host) Summary() Summary {
	h.displayLock.Lock()
	identify := h.identifyDisplays
	h.displayLock.Unlock()
	hw := h.Probe.get()
	var s Summary
	h.DB.view(func(d *Durable) {
		c := d.Config
		s = Summary{IdentifyDisplays: identify, Desktop: c.Desktop, Language: c.Language, Theme: c.Theme, Graphics: c.GraphicsMode(), ReducedMotion: c.ReducedMotion, Scale: c.DesktopScale(), Version: legal.Version(), ReturnPath: true, Stages: h.stages(), Host: h.card(d), Owner: realm(d), Protocol: Protocol, Hardware: hw, Performance: resources(c, hw), Capacity: c.MaxResidents, Recommended: recommended(c, hw), Current: len(d.Residents), ReservedSlots: c.ReservedSlots, ReserveRAMMiB: c.ReserveRAMMiB, PerFamiliarMiB: c.PerFamiliarMiB, PerStateKiB: c.PerStateKiB, Profile: c.Profile, Draining: d.Draining, LowPower: c.LowPower, Residents: []Resident{}, Outgoing: map[string]string{}}
		for _, v := range d.Deletions {
			s.Deletions = append(s.Deletions, v)
		}
		m := claimed(d)
		ram, disk := commitments(c, m)
		if !d.Draining && resourceFault(c, hw) == "" {
			s.Available = max(0, min(limit(c, hw)-len(m)-c.ReservedSlots, (hw.FreeRAMMiB-c.ReserveRAMMiB-ram)/c.PerFamiliarMiB, ((hw.DiskMiB-c.ReserveDiskMiB)*1024-disk)/(3*c.PerStateKiB)))
		}
		s.ResidentLimits = copyState(c.ResidentLimits)
		s.AdmissionIssue = resourceFault(c, hw)
		s.SupportedInference = []string{"cpu-behaviour"}
		if c.Model.Engine != "" {
			s.SupportedInference = append(s.SupportedInference, c.Model.Engine)
			s.ModelReady = hw.InferenceTokensPerSecond > 0
		}
		visitors := visitorSummary(d)
		s.Travel, s.HabitatResources = &visitors, visitorResources(d, "")
		s.Identity = h.identity(d)
		for _, r := range d.Revoked {
			s.HostRevocations = append(s.HostRevocations, r)
		}
		s.Draining = s.Draining || d.BackupHold || d.Retirement != nil || h.routes.contact(h.ID).Conflict
		if s.Draining {
			s.Available = 0
		}
		s.Objects = displayObjects(d, h.ID)
		s.WorldPaused = worldSettings(d).Paused
		for _, f := range d.Residents {
			s.Residents = append(s.Residents, Resident{Position: d.Positions[f.ID], SpeechMode: f.mind().Speech, Species: f.mind().Species, ID: f.ID, Name: f.Name, Home: f.Home, Appearance: f.Appearance, Activity: f.Schedule.Activity, Emotion: f.Emotion, Epoch: f.Epoch, Personality: f.Personality, Scene: worldScene(d, f, h.ID), Expedition: visibleTrip(f), Palette: PaletteOf(f), Collar: CollarOf(f)})
		}
		for id, st := range d.Staged {
			s.Transfers = append(s.Transfers, Handover{id, st.Familiar.ID, st.Source, st.Target, "prepared"})
		}
		for id, o := range d.Out {
			s.Transfers = append(s.Transfers, Handover{id, o.Transfer.Familiar.ID, o.Transfer.Source, o.Transfer.Target, o.Phase})
			if o.Phase != "cancelled" {
				s.Outgoing[o.Transfer.Familiar.ID] = o.Phase
			}
		}
		for k := range d.Reservations {
			s.Reserved = append(s.Reserved, k)
		}
		for _, p := range d.Peers {
			s.Peers = append(s.Peers, p)
		}
	})
	s.Guests = h.visitingCompanions()
	sort.Slice(s.Residents, func(i, j int) bool { return s.Residents[i].ID < s.Residents[j].ID })
	sort.Strings(s.Reserved)
	return s
}
func (h *Host) reserve(fid string, on bool) error {
	if len(fid) != 32 {
		return errors.New("invalid familiar identity")
	}
	hw := h.Probe.get()
	return h.DB.update(func(d *Durable) error {
		if !on {
			delete(d.Reservations, fid)
			return nil
		}
		if d.Deletions[fid].Epoch > 0 {
			return errors.New("familiar has been deleted")
		}
		if _, ok := d.Reservations[fid]; ok {
			return nil
		}
		if e := capacity(d, hw, fid); e != nil {
			return e
		}
		d.Reservations[fid] = realm(d)
		return nil
	})
}
func (h *Host) create(name, appearance string) (Familiar, error) {
	if h.routes.contact(h.ID).Conflict {
		return Familiar{}, errors.New("duplicate host identity quarantined")
	}
	name, err := nameFor(name)
	if err != nil || len(appearance) > 64 {
		return Familiar{}, errors.New("name or appearance invalid")
	}
	hw := h.Probe.get()
	var f Familiar
	e := h.DB.update(func(d *Durable) error {
		species := appearance
		if appearance == "" || validSpecies(appearance) {
			appearance = "silver wolf"
		}
		f = Familiar{ID: id(), Owner: realm(d), Name: name, Appearance: appearance, Personality: "curious", Emotion: "content", Home: h.ID, Epoch: 1, Relationships: map[string]int{}, Preferences: map[string][]string{}, Sharing: "none", Schedule: Scheduler{Activity: "observing", Next: now() + 35}}
		if species != "wolf" && validSpecies(species) {
			m := f.mind()
			m.Species = species
			f.setMind(m)
		}
		if e := capacity(d, hw, f.ID); e != nil {
			return e
		}
		f.remember("birth", "First woke up on "+d.Config.Name, "", "private")
		d.Residents[f.ID] = f
		d.Seen[f.ID] = 1
		if d.Config.Role == "collar" {
			d.Reservations[f.ID] = f.Owner
		}
		return nil
	})
	return f, e
}
func transferHash(t Transfer) string { b, _ := json.Marshal(t); return digest(b) }
func (t Transfer) receipt(phase string) Receipt {
	return Receipt{Source: t.Source, Target: t.Target, Familiar: t.Familiar.ID, Hash: transferHash(t), Phase: phase, Epoch: t.Familiar.Epoch + 1}
}
func arrival(t Transfer) Familiar {
	f := copyState(t.Familiar)
	f.Epoch++
	f.History = append(f.History, Journey{t.ID, t.Source, t.Target, t.Reason, f.Epoch, now()})
	f.remember("arrival", "Arrived after "+t.Reason, t.Source, "private")
	l := f.life()
	chooseActivity(&f, &l, "arriving", "get to know this host", "I have just arrived.", 12)
	f.setLife(l)
	return f
}
func (h *Host) stage(from string, t Transfer) error {
	if t.Source != from || t.Target != h.ID || from == h.ID || len(t.ID) != 32 || len(t.Familiar.ID) != 32 || t.Familiar.Epoch == 0 || len(t.Reason) > 80 || t.Familiar.Relationships == nil || t.Familiar.Preferences == nil {
		return errors.New("invalid transfer envelope")
	}
	hw := h.Probe.get()
	return h.DB.update(func(d *Durable) error {
		if t.Familiar.Owner != realm(d) {
			return errors.New("owner mismatch")
		}
		if r, ok := d.Receipts[t.ID]; ok {
			if (r.Phase == "committed" || r.Phase == "prepared") && r.Source == from && r.Hash == transferHash(t) {
				return nil
			}
			return errors.New("transaction already decided or mismatched")
		}
		fid := t.Familiar.ID
		if d.Deletions[fid].Epoch > 0 {
			return errors.New("familiar was deleted")
		}
		if _, ok := d.Residents[fid]; ok || globalClaimed(d, fid) || d.Seen[fid] >= t.Familiar.Epoch+1 {
			return errors.New("duplicate or stale ownership epoch")
		}
		for _, x := range d.Staged {
			if x.Familiar.ID == fid {
				return errors.New("another handover is staged")
			}
		}
		for _, o := range d.Out {
			if o.Transfer.Familiar.ID == fid && o.Phase == "offering" {
				return errors.New("familiar is frozen at source")
			}
		}
		if t.Reason == expeditionDeparture {
			trip := tripOf(t.Familiar)
			if trip.Origin != from || trip.Destination != h.ID || trip.Phase != "Planned" || trip.ReturnAt <= now() {
				return errors.New("invalid resource expedition")
			}
			if !expeditionAvailable(d, t.Familiar) {
				return errors.New("destination opportunity is unavailable")
			}
		} else if t.Reason == expeditionReturn && d.Trips[fid].Destination != from {
			return errors.New("return source differs from the expedition destination")
		}
		if e := budget(d, hw, fid, t.Reason); e != nil {
			return e
		}
		if !stateFits(d.Config, arrival(t)) {
			return errors.New("state exceeds destination quota")
		}
		d.Staged[t.ID] = t
		d.Receipts[t.ID] = t.receipt("prepared")
		return nil
	})
}
func (h *Host) decide(from, tx string, commit bool) error {
	if len(tx) != 32 {
		return errors.New("invalid transaction")
	}
	return h.DB.update(func(d *Durable) error {
		r, ok := d.Receipts[tx]
		if ok && r.Source != from {
			return errors.New("transaction sender mismatch")
		}
		if !commit {
			if r.Phase == "committed" {
				return errors.New("already committed")
			}
			delete(d.Staged, tx)
			r.Source = from
			r.Phase = "aborted"
			d.Receipts[tx] = r
			return nil
		}
		if r.Phase == "committed" {
			return nil
		}
		t, ok := d.Staged[tx]
		if !ok || r.Phase != "prepared" {
			return errors.New("missing durable prepare")
		}
		f := arrival(t)
		noteExpeditionArrival(d, &f, t, h.ID)
		updated := copyState(f)
		recognizeHomeRepairs(d, &updated)
		if stateFits(d.Config, updated) {
			f = updated
		}
		d.Residents[f.ID] = f
		d.Seen[f.ID] = f.Epoch
		delete(d.Staged, tx)
		r.Phase = "committed"
		d.Receipts[tx] = r
		for k, other := range d.Residents {
			if k != f.ID {
				eventPair(d, f.ID, other.ID, "welcome", "")
			}
		}
		return nil
	})
}
func rollback(d *Durable, tx string, o Outbox) {
	if o.Transfer.Reason == expeditionDeparture {
		delete(d.Trips, o.Transfer.Familiar.ID)
	}
	d.Residents[o.Transfer.Familiar.ID] = o.Transfer.Familiar
	o.Phase = "cancelled"
	o.Transfer.Familiar = Familiar{ID: o.Transfer.Familiar.ID}
	d.Out[tx] = o
}
func (h *Host) checkFault(point, tx string) error {
	if h.fault != nil {
		return h.fault(point, tx)
	}
	return nil
}
func (h *Host) move(ctx context.Context, fid, to, reason string) error {
	return h.moveExpedition(ctx, fid, to, reason, nil)
}
func (h *Host) moveExpedition(ctx context.Context, fid, to, reason string, trip *Expedition) error {
	if h.stopRequested.Load() {
		return errors.New("the runtime is shutting down")
	}
	if h.routes.contact(h.ID).Conflict {
		return errors.New("duplicate host identity quarantined")
	}
	if to == h.ID {
		var ok bool
		h.DB.view(func(d *Durable) { _, ok = d.Residents[fid] })
		if !ok {
			return errAbsent
		}
		return nil
	}
	if reason == "" {
		reason = "exploration"
	}
	if len(reason) > 80 {
		return errors.New("reason too long")
	}
	p, e := h.resolve(ctx, to)
	if e != nil {
		return e
	}
	h.recordStage(fid, h.ID, to, "Connecting")
	var dest Summary
	if e = h.call(ctx, p, "status", nil, &dest); e != nil {
		return e
	}
	h.recordStage(fid, h.ID, to, "Authenticating")
	if dest.Protocol != Protocol {
		return errors.New("incompatible protocol")
	}
	h.recordStage(fid, h.ID, to, "Preparing familiar")
	var t Transfer
	e = h.DB.update(func(d *Durable) error {
		f, ok := d.Residents[fid]
		if !ok {
			return errAbsent
		}
		if globalClaimed(d, fid) {
			return errors.New("settle the global travel receipt before migrating")
		}
		if (reason == "home" || reason == "return-home") && f.Home != to {
			return errors.New("designated home changed before handover")
		}
		if reason == expeditionDeparture {
			if trip == nil || !readyToDepart(d, f, *trip) || h.residentHeld(fid) {
				return errors.New("expedition is no longer eligible")
			}
			writePreference(&f, expeditionKey, *trip)
			if !stateFits(d.Config, f) {
				return errors.New("expedition would exceed the state quota")
			}
			if d.Trips == nil {
				d.Trips = map[string]Expedition{}
			}
			d.Trips[fid] = *trip
		}
		if reason == expeditionReturn && (!travelSettings(d).AutoReturn || tripOf(f).Origin != to || h.residentHeld(fid)) {
			return errors.New("automatic return is paused")
		}
		recordHomeTrust(d, f)
		h.desktopHolds.Delete(fid)
		cancelDialogue(d, fid)
		cancelFetch(d, fid)
		f = d.Residents[fid]
		leaveHouse(d, fid)
		delete(d.HouseExits, fid)
		interruptWork(d, fid)
		delete(d.Positions, fid)
		t = Transfer{id(), h.ID, to, reason, f}
		delete(d.Residents, fid)
		d.Out[t.ID] = Outbox{t, "offering"}
		return nil
	})
	if e != nil {
		return e
	}
	h.minds.cancel(fid)
	h.recordStage(fid, h.ID, to, "Transferring state")
	e = h.call(ctx, p, "prepare", t, nil)
	if e == nil {
		e = h.checkFault("after-prepare", t.ID)
	}
	if e == nil && (reason == expeditionDeparture || reason == expeditionReturn) {
		e = h.checkDestination(ctx, p, fid, reason)
	}
	if e != nil {
		re := h.DB.update(func(d *Durable) error {
			o := d.Out[t.ID]
			if o.Phase != "offering" {
				return errors.New("source phase changed")
			}
			rollback(d, t.ID, o)
			return nil
		})
		if re != nil {
			return re
		}
		_ = h.settle(ctx, t.ID)
		return e
	}
	paused := false
	if e = h.DB.update(func(d *Durable) error {
		o, ok := d.Out[t.ID]
		if !ok || o.Phase != "offering" {
			return errors.New("source phase changed")
		}
		if reason == expeditionDeparture {
			if !departurePolicy(d, t.Familiar, *trip) {
				paused = true
				rollback(d, t.ID, o)
				return nil
			}
		}
		if reason == expeditionReturn && !travelSettings(d).AutoReturn {
			paused = true
			rollback(d, t.ID, o)
			return nil
		}
		o.Phase = "released"
		d.Out[t.ID] = o
		for k, other := range d.Residents {
			l := other.life()
			if l.Partner == fid || l.Session == "" {
				chooseActivity(&other, &l, "saying goodbye", "wave goodbye", "My companion is moving to another host.", 9)
				other.setLife(l)
			}
			other.remember("goodbye", "Said goodbye to "+t.Familiar.Name, fid, "private")
			if stateFits(d.Config, other) {
				d.Residents[k] = other
			}
		}
		return nil
	}); e != nil {
		return e
	}
	if paused {
		_ = h.settle(ctx, t.ID)
		return errors.New("autonomous travel permissions changed before release")
	}
	h.recordStage(fid, h.ID, to, "Transferring ownership")
	if e = h.checkFault("after-release", t.ID); e != nil {
		return e
	}
	return h.settle(ctx, t.ID)
}
func (h *Host) settle(ctx context.Context, tx string) error {
	var o Outbox
	h.DB.view(func(d *Durable) { o = d.Out[tx] })
	if o.Phase == "" {
		return nil
	}
	action := "commit"
	if o.Phase == "cancelled" {
		action = "abort"
	} else if o.Phase != "released" {
		return errors.New("transaction still offering")
	}
	p, e := h.peer(o.Transfer.Target)
	if e != nil {
		return e
	}
	if action == "commit" {
		h.recordStage(o.Transfer.Familiar.ID, h.ID, p.ID, "Activating destination")
	}
	if e = h.call(ctx, p, action, tx, nil); e != nil {
		return fmt.Errorf("%s pending for %s: %w", action, tx, e)
	}
	if e = h.checkFault("after-"+action, tx); e != nil {
		return e
	}
	e = h.DB.update(func(d *Durable) error {
		if rec, ok := d.Out[tx]; ok && rec.Phase == o.Phase {
			delete(d.Out, tx)
			if action == "commit" {
				d.Receipts[tx] = o.Transfer.receipt("sent")
			}
		}
		return nil
	})
	if e == nil && action == "commit" {
		_ = h.finish(ctx, tx)
	}
	return e
}
func (h *Host) Recover(ctx context.Context) {
	var ids, confirmations []string
	h.DB.view(func(d *Durable) {
		for tx, r := range d.Receipts {
			if r.Phase == "sent" && !r.Finalized {
				confirmations = append(confirmations, tx)
			}
		}
		for k, o := range d.Out {
			if o.Phase != "offering" {
				ids = append(ids, k)
			}
		}
	})
	for _, k := range ids {
		if ctx.Err() != nil {
			return
		}
		_ = h.settle(ctx, k)
	}
	for _, tx := range confirmations {
		if ctx.Err() != nil {
			return
		}
		_ = h.finish(ctx, tx)
	}
}

func budget(d *Durable, hw Hardware, id, reason string) error {
	if err := travelAdmit(d, hw, id, reason); err != nil {
		return err
	}
	if reason == "leave" && (d.Config.Role == "collar" || d.Config.Role == "portable") && hw.BatteryPercent < 0 && (hw.Charging == nil || !*hw.Charging) {
		return errors.New("travel device power reading unavailable")
	}
	return capacity(d, hw, id)
}
func (h *Host) admission(id, reason string) error {
	hw := h.Probe.get()
	var e error
	h.DB.view(func(d *Durable) { e = budget(d, hw, id, reason) })
	return e
}
func (h *Host) checkDestination(ctx context.Context, p Peer, id, reason string) error {
	if p.ID == h.ID {
		return h.admission(id, reason)
	}
	return h.call(ctx, p, "admit", Command{ID: id, Reason: reason}, nil)
}

func commitments(c Config, ids map[string]bool) (ram, disk int) {
	ram = c.ReservedSlots * c.PerFamiliarMiB
	disk = 3 * c.ReservedSlots * c.PerStateKiB
	for id := range ids {
		b := c.budgetFor(id)
		ram += b.RAMMiB
		disk += 3 * b.StateKiB
	}
	return
}
func (h *Host) finish(ctx context.Context, tx string) error {
	var r Receipt
	h.DB.view(func(d *Durable) { r = d.Receipts[tx] })
	if r.Phase != "sent" || r.Finalized {
		return nil
	}
	p, e := h.peer(r.Target)
	if e != nil {
		return e
	}
	if e = h.call(ctx, p, "finish", tx, nil); e != nil {
		return e
	}
	return h.DB.update(func(d *Durable) error { r := d.Receipts[tx]; r.Finalized = true; d.Receipts[tx] = r; return nil })
}
func (h *Host) finishIncoming(from, tx string) error {
	return h.DB.update(func(d *Durable) error {
		r, ok := d.Receipts[tx]
		if !ok || r.Source != from || r.Phase != "committed" {
			return errors.New("no matching committed receipt")
		}
		r.Finalized = true
		d.Receipts[tx] = r
		return nil
	})
}
func (h *Host) closed(tx string) (ok bool) {
	h.DB.view(func(d *Durable) { r := d.Receipts[tx]; ok = r.Phase == "committed" && r.Finalized })
	return
}
