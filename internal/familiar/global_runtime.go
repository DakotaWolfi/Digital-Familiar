package familiar

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"time"
)

type guestActivity struct {
	Name, Display, Feedback string
	Encounter               visitorEncounter
	SocialAfter             int64
	Welcomed, Farewell      bool
	Deadline                time.Time
	Trip                    HubTrip
	Position                [2]int
	Scene                   Scene
	Until, Hold             int64
	Cooldown                int64
}

func (a guestActivity) active() bool {
	current := time.Now()
	return current.Before(a.Deadline) && current.UnixNano() < a.Deadline.UnixNano()
}

const globalPersonalKey = "digital-familiar/global-travel/v1"
const shutdownPreferenceKey = "digital-familiar/shutdown/v1"

type GlobalPreference struct {
	Enabled    bool
	LastWindow int64
}

func (h *Host) hubStatus() HubStatus {
	h.globalViewMu.RLock()
	s := h.globalView
	s.Guests = append([]HubTrip(nil), s.Guests...)
	s.Operations = maps.Clone(s.Operations)
	current := time.Now()
	if s.Connection == "connected" && current.Sub(h.globalConnectionAt) >= hubStatusFreshFor {
		s.Connection = "stale"
	}
	s.StatusFresh = s.Connection == "connected" && s.LastContact > 0 &&
		current.Sub(time.Unix(s.LastContact, 0)) < hubStatusFreshFor &&
		s.Operations["poll"].Category == "" && s.Operations["publish"].Category == ""
	s.DirectoryFresh = s.Connection == "connected" && s.DirectoryChecked &&
		current.Sub(time.Unix(s.DirectoryAt, 0)) < hubDirectoryFreshFor && s.Operations["directory"].Category == ""
	s.GuestActivities = make(map[string]string, len(h.globalActivities))
	for trip, a := range h.globalActivities {
		state := "paused"
		if a.active() {
			state = a.Name
		}
		s.GuestActivities[trip] = state
	}
	h.globalViewMu.RUnlock()
	link := h.hubLink()
	s.URL, s.Household, s.Accepting, s.Automatic = link.URL, link.Household, link.Accepting, link.Automatic
	if retry := time.Unix(0, h.globalRetryUntil.Load()); current.Before(retry) {
		s.RetryAt = retry.Unix()
		s.NextSyncAt = max(s.NextSyncAt, s.RetryAt)
		if s.Household != "" {
			s.Connection, s.StatusFresh, s.DirectoryFresh = "rate-limit", false, false
		}
	}
	h.DB.view(func(d *Durable) {
		s.Pending = hubPending(d)
		if d.Global == nil {
			return
		}
		for id, j := range d.Global.Out {
			s.Journals = append(s.Journals, HubJournal{id, j.Familiar.Name, "departure pending"})
		}
		for id, j := range d.Global.Returns {
			phase := "return staging"
			if j.Applied {
				phase = "return acknowledgement pending"
			}
			s.Journals = append(s.Journals, HubJournal{id, j.Familiar.Name, phase})
		}
	})
	sort.Slice(s.Journals, func(i, j int) bool { return s.Journals[i].ID < s.Journals[j].ID })
	return s
}

func (h *Host) globalTravel(ctx context.Context, c Command) (any, error) {
	switch c.Action {
	case "global-test":
		target := c.Target
		if target == "" {
			target = h.hubLink().URL
		}
		return testTravelHub(ctx, h.hubClient(), target), nil
	case "global-status":
		return h.hubStatus(), nil
	case "global-familiar-settings":
		f, ok := h.resident(c.ID)
		if !ok {
			return nil, errors.New("select a familiar on this host")
		}
		var preferences GlobalPreference
		var policy string
		readPreference(f, globalPersonalKey, &preferences)
		readPreference(f, shutdownPreferenceKey, &policy)
		return struct {
			Automatic bool
			Shutdown  string
		}{preferences.Enabled, policy}, nil
	case "global-visitor":
		return h.visitCommand(c)
	case "global-gesture":
		if c.Value == "met-residents" {
			c.Action, c.Value = "global-visitor", "meet"
			return h.visitCommand(c)
		}
	case "global-hospitality":
		return h.configureHospitality(c)
	case "global-settings":
		var automatic bool
		if c.Value == "both" {
			var err error
			automatic, err = strconv.ParseBool(c.Text)
			if err != nil {
				return nil, errors.New("invalid automatic travel setting")
			}
		} else if !contains([]string{"hosting", "automatic"}, c.Value) {
			return nil, errors.New("invalid travel setting")
		}
		return nil, h.DB.update(func(d *Durable) error {
			if d.Global == nil || d.Global.Link.Household == "" {
				return errors.New("enroll this host in the travel hub first")
			}
			if c.Value != "automatic" {
				d.Global.Link.Accepting = c.Reserve
			}
			if c.Value == "automatic" {
				d.Global.Link.Automatic = c.Reserve
			}
			if c.Value == "both" {
				d.Global.Link.Automatic = automatic
			}
			return nil
		})
	case "global-shutdown-default":
		if !contains([]string{"", "persist", "home", "fallback", "portable", "sanctuary"}, c.Value) {
			return nil, errors.New("invalid familiar shutdown default")
		}
		return nil, h.withFamiliar(c.ID, func(f *Familiar) error {
			writePreference(f, shutdownPreferenceKey, c.Value)
			return nil
		})
	case "global-personal":
		return nil, h.withFamiliar(c.ID, func(f *Familiar) error {
			v := GlobalPreference{}
			readPreference(*f, globalPersonalKey, &v)
			v.Enabled = c.Reserve
			writePreference(f, globalPersonalKey, v)
			return nil
		})
	}
	if !h.globalMu.TryLock() {
		return nil, hubBusyError{}
	}
	defer h.globalMu.Unlock()
	if retry := time.Unix(0, h.globalRetryUntil.Load()); time.Now().Before(retry) {
		return nil, hubRateLimited{retry}
	}
	if c.Action == "global-enroll" || c.Action == "global-pair-device" {
		return h.enrollHub(ctx, c)
	}
	link := h.hubLink()
	if link.Household == "" {
		return nil, errors.New("enroll this host in the travel hub first")
	}
	switch c.Action {
	case "global-directory":
		var result hubDirectory
		err := h.hubPost(ctx, link, link.Token, "directory", nil, &result)
		h.globalViewMu.Lock()
		if err == nil {
			h.globalView.Destinations = result.Destinations
			h.globalView.DirectoryChecked = true
			h.globalView.DirectoryAt = time.Now().Unix()
			h.globalView.EnrolledHomes = result.Homes
		}
		h.globalViewMu.Unlock()
		return result.Destinations, err
	case "global-sync":
		return nil, h.syncHub(ctx, link, false)
	case "global-depart":
		return h.departHub(ctx, link, c)
	case "global-recall", "global-retrieve":
		var trip HubTrip
		operation := "recall"
		params := map[string]any{"id": c.ID}
		if c.Action == "global-retrieve" {
			operation = "recover-at"
			params["target"] = h.ID
			if c.Target != "" {
				params["target"] = c.Target
			}
		}
		return trip, h.hubPost(ctx, link, link.Token, operation, params, &trip)
	case "global-gesture":
		return nil, h.guestGesture(ctx, link, c)
	case "global-cancel":
		var j hubDeparture
		h.DB.view(func(d *Durable) { j = d.Global.Out[c.ID] })
		if j.Familiar.ID == "" {
			return nil, errors.New("no frozen departure with that journal ID")
		}
		ok, e := h.cancelDeparture(ctx, link, c.ID, j)
		if e == nil && !ok {
			return nil, errors.New("departure accepted; use recall")
		}
		return ok, e
	}
	return nil, errors.New("unknown travel hub action")
}

const hubSyncInterval = 15 * time.Second
const hubRetryStart = 3 * time.Second

func (h *Host) maintainGlobalTravel() {
	delay, backoff := hubSyncInterval, hubRetryStart
	timer := time.NewTimer(delay)
	defer timer.Stop()
	for {
		h.globalViewMu.Lock()
		h.globalView.NextSyncAt = time.Now().Add(delay).Unix()
		h.globalViewMu.Unlock()
		select {
		case <-h.ctx.Done():
			return
		case <-timer.C:
		}

		delay = hubSyncInterval
		if link := h.hubLink(); link.Household != "" {
			delay = h.backgroundHubSync(link, &backoff)
		}
		timer.Reset(delay)
	}
}

func (h *Host) backgroundHubSync(link hubLink, backoff *time.Duration) time.Duration {
	if wait := time.Until(time.Unix(0, h.globalRetryUntil.Load())); wait > 0 {
		return wait
	}
	if !h.globalMu.TryLock() {
		return hubRetryStart
	}
	defer h.globalMu.Unlock()

	start := time.Now()
	ctx, stop := context.WithTimeout(h.ctx, 18*time.Second)
	defer stop()
	err := h.syncHub(ctx, link, false)
	if wait := time.Until(time.Unix(0, h.globalRetryUntil.Load())); wait > 0 {
		return wait
	}
	if err != nil && contains([]string{"dns", "dns-timeout", "refused", "timeout", "network", "api-unavailable"}, hubProblem(err).Category) {
		delay := *backoff
		*backoff = min(hubSyncInterval, delay*2)
		return delay
	}
	*backoff = hubRetryStart
	return max(time.Second, time.Until(start.Add(hubSyncInterval)))
}

func (h *Host) publishHub(ctx context.Context, link hubLink, offline bool) error {
	s := h.Summary()
	visits := 0
	h.DB.view(func(d *Durable) { visits = len(d.Global.Visits) })
	link = h.hubLink()
	admission := HubAdmission{Free: s.Available, Visitors: visits}
	switch {
	case offline || s.Draining:
		admission.Reason = "Host is paused or shutting down."
	case !link.Accepting:
		admission.Reason = "Guest hosting is turned off on this host."
	case s.AdmissionIssue != "":
		admission.Reason = s.AdmissionIssue
	case s.Available == 0:
		admission.Reason = "No guest slots are currently free."
	default:
		admission.Accepting = true
	}
	var result struct {
		Admission *HubAdmission `json:"admission"`
	}
	err := h.hubPost(ctx, link, link.Token, "publish", map[string]any{
		"label": s.Host.Name, "free": min(64, s.Available+visits),
		"accepting": link.Accepting && !s.Draining && s.AdmissionIssue == "", "offline": offline || s.Draining,
		"saved_accepting": link.Accepting, "admission_reason": admission.Reason,
	}, &result)
	if err == nil {
		admission.PublishedAt = now()
		if result.Admission != nil {
			admission.Accepting = result.Admission.Accepting
			admission.Free = min(admission.Free, max(0, result.Admission.Free))
			if admission.Reason == "" {
				// Only locally defined reason text is displayed. The response has a stable code.
				switch result.Admission.Reason {
				case "household-private":
					admission.Reason = "The portal household does not admit foreign visitors."
				case "household-full":
					admission.Reason = "The portal household has no guest slots free."
				case "host-full":
					admission.Reason = "No guest slots are currently free."
				}
			}
		}
		h.globalViewMu.Lock()
		h.globalView.Admission = admission
		h.globalViewMu.Unlock()
	}
	return err
}

func (h *Host) syncHub(ctx context.Context, link hubLink, shutdown bool) (err error) {
	start := time.Now()
	h.globalViewMu.Lock()
	h.globalView.Syncing = true
	h.globalViewMu.Unlock()
	defer func() { h.recordHubOperation("sync", start, err) }()
	if h.routes.contact(h.ID).Conflict {
		return hubResponseError("identity", "Host identity conflicted. Resolve the duplicate identity to resume global travel.")
	}
	if err := h.publishHub(ctx, link, shutdown); err != nil {
		return err
	}
	var poll hubPoll
	if err := h.hubPost(ctx, link, link.Token, "poll", nil, &poll); err != nil {
		return err
	}
	for i := range poll.Owned {
		poll.Owned[i].Appearance = poll.Owned[i].Appearance.localProjection()
		if poll.Owned[i].State == "done" {
			poll.Owned[i].Recall = false
		}
	}
	for i := range poll.Offers {
		poll.Offers[i].Appearance = poll.Offers[i].Appearance.localProjection()
	}
	h.globalViewMu.Lock()
	h.globalView.Owned = poll.Owned
	h.globalView.Guests = poll.Offers
	h.globalView.LastContact = time.Now().Unix()
	h.globalViewMu.Unlock()

	offers := map[string]HubTrip{}
	for _, t := range poll.Offers {
		if t.Destination == h.ID && hubIdentifier(t.ID, 32) {
			offers[t.ID] = t
		}
	}
	var visits map[string]hubGuest
	h.DB.view(func(d *Durable) { visits = copyState(d.Global.Visits) })
	for id, g := range visits {
		t, ok := offers[id]
		if !ok || t.State == "queued" && g.Instance != h.instance {
			if err := h.forgetGuest(id); err != nil {
				return err
			}
		}
	}
	var first error
	accepting := !shutdown && h.hubLink().Accepting
	for id, t := range offers {
		g, known := visits[id]
		if !accepting || t.Recall || g.Stopping {
			continue
		}
		if !known && t.State == "queued" {
			if err := h.stageGuest(t); err != nil {
				continue
			}
			g = hubGuest{Epoch: t.Epoch, Instance: h.instance}
			known = true
		}
		if known && g.Instance == h.instance {
			h.globalViewMu.RLock()
			current := h.globalActivities[id]
			h.globalViewMu.RUnlock()
			if time.Until(current.Deadline) > 20*time.Second {
				continue
			}
			first = errors.Join(first, h.renewGuest(ctx, link, t, g))
		}
	}

	// Renew active leases before replaying unrelated journals. Experience
	// receipts still precede surrender, when the portal can fence further writes.
	first = errors.Join(first, h.flushVisitorEvents(ctx, link))
	for id, t := range offers {
		if g, known := visits[id]; known && (!accepting || t.Recall || g.Stopping) {
			first = errors.Join(first, h.releaseGuest(ctx, link, t, g))
		}
	}
	var departures map[string]hubDeparture
	h.DB.view(func(d *Durable) { departures = copyState(d.Global.Out) })
	for tx, j := range departures {
		if _, err := h.flushDeparture(ctx, link, tx, j); err != nil {
			// An uncertain response leaves this same ID in the journal for retry.
			var pending bool
			h.DB.view(func(d *Durable) { _, pending = d.Global.Out[tx] })
			if pending {
				first = errors.Join(first, err)
				break
			}
		}
	}
	if shutdown {
		return first
	}

	trips := map[string]HubTrip{}
	for _, t := range poll.Owned {
		if hubIdentifier(t.ID, 32) && hubIdentifier(t.Familiar, 32) {
			trips[t.ID] = t
		}
	}
	var returns map[string]hubReturn
	var draining bool
	h.DB.view(func(d *Durable) {
		returns = copyState(d.Global.Returns)
		draining = d.Draining
	})
	for id, j := range returns {
		if j.Applied {
			first = errors.Join(first, h.ackHubReturn(ctx, link, id, j))
		} else if t, ok := trips[id]; ok && (t.State == "done" && t.ClaimedBy != h.ID || t.State == "waiting" && t.RetrieveAt != h.ID) {
			e := h.DB.update(func(d *Durable) error { delete(d.Global.Returns, id); return nil })
			first = errors.Join(first, e)
		}
	}
	if draining {
		return first
	}
	for id, t := range trips {
		if returns[id].Applied {
			continue
		}
		if t.State == "waiting" && t.RetrieveAt == h.ID || t.State == "done" && t.ClaimedBy == h.ID && !t.Acknowledged {
			first = errors.Join(first, h.retrieveHub(ctx, link, t))
		}
	}
	if first == nil && link.Automatic {
		h.maybeTravelGlobally(ctx, link)
	}
	return first
}

func (h *Host) stageGuest(t HubTrip) error {
	hw := h.Probe.get()
	return h.DB.update(func(d *Durable) error {
		if !d.Global.Link.Accepting {
			return errors.New("guest hosting disabled")
		}
		if err := capacity(d, hw, guestSlot(t.ID)); err != nil {
			return err
		}
		initHubState(d).Visits[t.ID] = hubGuest{Epoch: t.Epoch, Instance: h.instance}
		return nil
	})
}

func guestSlot(id string) string { return "guest-" + id }

func (h *Host) forgetGuest(id string) error {
	h.globalViewMu.Lock()
	if a, ok := h.globalActivities[id]; ok {
		h.cancelVisitorEncounter(&a, "The visitor left.")
	}
	delete(h.globalActivities, id)
	h.globalViewMu.Unlock()
	return h.DB.update(func(d *Durable) error {
		delete(d.Global.Visits, id)
		delete(d.Global.Gifts, id)
		delete(d.Global.Cargo, id)
		delete(d.Global.GuestOffers, id)
		return nil
	})
}

func (h *Host) renewGuest(ctx context.Context, link hubLink, t HubTrip, g hubGuest) error {
	if g.Stopping || g.Instance != h.instance {
		return nil
	}
	first := g.Serial == 0
	s := g.Serial + 1
	params := map[string]any{"id": t.ID, "instance": g.Instance, "epoch": g.Epoch, "serial": s}
	start := time.Now()
	var receipt HubTrip
	if err := h.hubPost(ctx, link, link.Token, "lease", params, &receipt); err != nil {
		return err
	}
	epoch := g.Epoch
	if first {
		epoch++
	}
	if receipt.ID != t.ID || receipt.State != "visiting" || receipt.Serial != s || receipt.Epoch != epoch ||
		receipt.Lease < receipt.Now || receipt.Lease-receipt.Now > 45 {
		return errors.New("invalid visitor lease receipt")
	}
	deadline := start.Add(time.Duration(receipt.Lease-receipt.Now-8) * time.Second)
	g.Epoch, g.Serial = receipt.Epoch, receipt.Serial
	if err := h.DB.update(func(d *Durable) error { initHubState(d).Visits[t.ID] = g; return nil }); err != nil {
		return err
	}
	if receipt.Recall || time.Until(deadline) < 4*time.Second {
		return h.releaseGuest(ctx, link, receipt, g)
	}
	h.globalViewMu.Lock()
	if h.globalActivities == nil {
		h.globalActivities = map[string]guestActivity{}
	}
	activity := h.globalActivities[t.ID]
	if activity.Trip.ID == "" {
		activity.Name, activity.Until = "arriving", now()+4
		activity.Position = [2]int{150 + int(seedOf(t.ID, 0)%700), 825}
	}
	receipt.Appearance = receipt.Appearance.localProjection()
	activity.Trip, activity.Deadline = receipt, deadline
	h.globalActivities[t.ID] = activity
	for i := range h.globalView.Guests {
		if h.globalView.Guests[i].ID == t.ID {
			h.globalView.Guests[i] = receipt
			break
		}
	}
	h.globalViewMu.Unlock()
	return nil
}

func (h *Host) releaseGuest(ctx context.Context, link hubLink, t HubTrip, g hubGuest) error {
	if t.State == "queued" {
		return h.forgetGuest(t.ID)
	}
	if g.Instance != h.instance {
		return errors.New("waiting for the previous visitor lease to expire")
	}
	g.Stopping = true
	if err := h.DB.update(func(d *Durable) error { initHubState(d).Visits[t.ID] = g; return nil }); err != nil {
		return err
	}
	h.globalViewMu.Lock()
	if a, ok := h.globalActivities[t.ID]; ok {
		h.cancelVisitorEncounter(&a, "The visitor left.")
	}
	delete(h.globalActivities, t.ID)
	h.globalViewMu.Unlock()
	var r struct {
		Waiting bool `json:"waiting"`
	}
	if err := h.hubPost(ctx, link, link.Token, "surrender", map[string]any{
		"id": t.ID, "instance": g.Instance, "epoch": t.Epoch, "event": "rested",
	}, &r); err != nil {
		return err
	}
	if !r.Waiting {
		return errors.New("guest custody was not acknowledged")
	}
	return h.forgetGuest(t.ID)
}

func (h *Host) guestGesture(ctx context.Context, link hubLink, c Command) error {
	if !contains([]string{"met-residents", "souvenir"}, c.Value) {
		return errors.New("choose a greeting or virtual keepsake")
	}
	f, ok := h.resident(c.Other)
	if !ok {
		return errors.New("choose a local familiar to greet the visitor")
	}
	var g hubGuest
	h.DB.view(func(d *Durable) { g = d.Global.Visits[c.ID] })
	h.globalViewMu.RLock()
	view := h.globalActivities[c.ID]
	h.globalViewMu.RUnlock()
	if g.Instance != h.instance || g.Stopping || !view.active() || view.Trip.Recall {
		return errors.New("this guest has no active lease")
	}
	var closeEnough bool
	h.DB.view(func(d *Durable) {
		closeEnough = guestHabitat(d, view, h.instance) == nil && visitorAtResident(d, view, f.ID)
	})
	if !closeEnough {
		return errors.New("Meet the visitor in the habitat before offering a keepsake.")
	}
	var out struct {
		Recorded bool `json:"recorded"`
	}
	err := h.hubPost(ctx, link, link.Token, "gesture", map[string]any{"id": c.ID, "epoch": g.Epoch, "instance": g.Instance,
		"event": c.Value, "event_id": id()}, &out)
	if err != nil {
		return err
	}
	if !out.Recorded {
		return errors.New("the travel hub did not checkpoint the interaction")
	}
	return h.withFamiliar(f.ID, func(v *Familiar) error {
		text := "Greeted a visitor from another household."
		if c.Value == "souvenir" {
			text = "Offered a virtual keepsake to a visitor."
		}
		v.remember("travel", text, "", "private")
		return nil
	})
}

func (h *Host) retrieveHub(ctx context.Context, link hubLink, t HubTrip) error {
	type returnData struct {
		HubTrip
		Snapshot    string            `json:"snapshot"`
		Events      []string          `json:"events"`
		Experiences []visitExperience `json:"experiences"`
	}
	var data returnData
	if e := h.hubPost(ctx, link, link.Token, "return-data", map[string]any{"id": t.ID}, &data); e != nil {
		return e
	}
	if data.ID != t.ID || data.Familiar != t.Familiar || data.Epoch < t.Epoch || len(data.Events) > 36 || len(data.Experiences) > 16 {
		return errors.New("retrieval checkpoint did not match the trip")
	}
	var key string
	h.DB.view(func(d *Durable) { key = d.RealmKey })
	f, e := openHubCheckpoint(key, data.HubTrip, data.Snapshot)
	if e != nil {
		return e
	}
	base := data.Epoch
	if data.State == "done" {
		if data.ClaimedBy != h.ID {
			return errors.New("return authority belongs to another host")
		}
		base--
	}
	hw := h.Probe.get()
	e = h.DB.update(func(d *Durable) error {
		if current := d.Global.Returns[t.ID]; current.Familiar.ID == f.ID && current.Epoch == base {
			return nil
		}
		if data.State == "done" {
			return errors.New("confirmed return journal missing; restore this host’s private state")
		}
		if d.Residents[f.ID].ID != "" || d.Seen[f.ID] >= base+1 || globalClaimed(d, f.ID) || d.Deletions[f.ID].Epoch > 0 {
			return errors.New("return would overwrite an existing or newer familiar")
		}
		for _, s := range d.Staged {
			if s.Familiar.ID == f.ID {
				return errors.New("local transfer pending for this familiar")
			}
		}
		if e := capacity(d, hw, f.ID); e != nil {
			return e
		}
		f.Epoch = base + 1
		f.History = append(f.History, Journey{t.ID, t.Source, h.ID, "global trip", f.Epoch, now()})
		for _, event := range data.Events {
			if event == "souvenir" && storageSlots(inventory(f)) < worldSettings(d).Storage {
				item := Toy{ID: t.ID, Kind: "ornament", Name: "Travel keepsake", Owner: f.ID, State: "stored", Durability: 100, Created: now()}
				items := inventory(f)
				if !slices.ContainsFunc(items, func(other Toy) bool { return other.ID == item.ID }) {
					setInventory(&f, append(items, item))
				}
			}
			if text := globalMemory(event); text != "" {
				f.remember("travel", text, "", "private")
			}
		}
		if e := applyVisitExperiences(d, &f, t, data.Experiences); e != nil {
			return e
		}
		recordGlobalVisit(&f, t.Destination, len(data.Experiences)+len(data.Events))
		f.remember("arrival", "Returned from a visit to another household.", "", "private")
		if !stateFits(d.Config, f) {
			return errors.New("returned familiar exceeds this host’s state limit")
		}
		initHubState(d).Returns[t.ID] = hubReturn{Familiar: f, Epoch: base}
		return nil
	})
	if e != nil {
		return e
	}
	var confirmed HubTrip
	if e = h.hubPost(ctx, link, link.Token, "commit-return", map[string]any{"id": t.ID, "epoch": base}, &confirmed); e != nil {
		return e
	}
	if confirmed.ID != t.ID || confirmed.ClaimedBy != h.ID || confirmed.State != "done" || confirmed.Epoch != base+1 {
		return errors.New("return has not transferred authority")
	}
	var receipt hubReturn
	e = h.DB.update(func(d *Durable) error {
		j := d.Global.Returns[t.ID]
		if j.Familiar.ID != f.ID || j.Epoch != base {
			return errors.New("local return journal changed")
		}
		if !j.Applied {
			if d.Residents[f.ID].ID != "" || d.Seen[f.ID] >= j.Familiar.Epoch {
				return errors.New("local return ownership conflict")
			}
			d.Residents[f.ID] = j.Familiar
			d.Seen[f.ID] = j.Familiar.Epoch
			j.Applied = true
			j.Familiar = Familiar{ID: f.ID}
			initHubState(d).Returns[t.ID] = j
		}
		receipt = j
		return nil
	})
	if e != nil {
		return e
	}
	h.cacheCommittedReturn(confirmed)
	return h.ackHubReturn(ctx, link, t.ID, receipt)
}

func globalMemory(event string) string {
	switch event {
	case "explored":
		return "Explored a guest habitat in another household."
	case "rested":
		return "Rested in a guest habitat."
	case "met-residents":
		return "Met residents of another household."
	case "shared-play":
		return "Played while visiting another household."
	case "souvenir":
		return "Received a virtual keepsake while visiting another household."
	}
	return ""
}

// Reconcile the poll snapshot with the authenticated receipt after the owner
// has committed the resident locally. Recording this observation does not
// change ownership or replace the durable acknowledgement journal.
func (h *Host) cacheCommittedReturn(committed HubTrip) {
	committed.Appearance = committed.Appearance.localProjection()
	committed.Recall = false
	h.globalViewMu.Lock()
	defer h.globalViewMu.Unlock()
	for i, previous := range h.globalView.Owned {
		if previous.ID == committed.ID && previous.Revision <= committed.Revision {
			h.globalView.Owned[i] = committed
			break
		}
	}
}

func (h *Host) ackHubReturn(ctx context.Context, link hubLink, id string, j hubReturn) error {
	var out struct {
		Acknowledged bool `json:"acknowledged"`
	}
	if err := h.hubPost(ctx, link, link.Token, "ack-return", map[string]any{"id": id, "epoch": j.Epoch + 1}, &out); err != nil {
		return err
	}
	if !out.Acknowledged {
		return errors.New("waiting for the hub’s return receipt")
	}
	if err := h.DB.update(func(d *Durable) error { delete(d.Global.Returns, id); return nil }); err != nil {
		return err
	}
	h.globalViewMu.Lock()
	defer h.globalViewMu.Unlock()
	for i, trip := range h.globalView.Owned {
		if trip.ID == id && trip.State == "done" && trip.ClaimedBy == h.ID && trip.Epoch == j.Epoch+1 {
			if !trip.Acknowledged {
				trip.Revision++
			}
			trip.Acknowledged, trip.Recall = true, false
			h.globalView.Owned[i] = trip
			break
		}
	}
	return nil
}

func (h *Host) maybeTravelGlobally(ctx context.Context, link hubLink) {
	period := now() / (2 * 3600)
	var candidates []string
	h.DB.view(func(d *Durable) {
		if d.Draining || worldSettings(d).Paused || travelSettings(d).Paused || len(d.Residents) < 2 || len(d.Global.Out)+len(d.Global.Returns) > 0 {
			return
		}
		for _, f := range d.Residents {
			p := GlobalPreference{}
			readPreference(f, globalPersonalKey, &p)
			odds := 1 + min(4, max(0, taste(f, "social"))/12) + min(2, max(0, taste(f, "explore"))/18)
			if p.Enabled && p.LastWindow != period && f.Home == h.ID &&
				seedOf(f.ID+"/global", period)%100 < uint32(odds) {
				candidates = append(candidates, f.ID)
			}
		}
	})
	if len(candidates) == 0 {
		return
	}
	sort.Strings(candidates)
	var dir struct {
		Destinations []HubDestination `json:"destinations"`
	}
	if h.hubPost(ctx, link, link.Token, "directory", nil, &dir) != nil {
		return
	}
	if f, ok := h.resident(candidates[0]); ok {
		var recent []VisitHistory
		readPreference(f, visitHistoryKey, &recent)
		preference := map[string]int{}
		for _, v := range recent {
			preference[v.Host] = min(8, v.Count)
			if now()-v.Last < 6*3600 {
				preference[v.Host] -= 20
			}
		}
		if taste(f, "social") >= 30 {
			sort.SliceStable(dir.Destinations, func(i, j int) bool {
				return preference[dir.Destinations[i].Host] > preference[dir.Destinations[j].Host]
			})
		}
	}
	for _, d := range dir.Destinations {
		if !d.Social {
			continue
		}
		fid := candidates[0]
		e := h.withFamiliar(fid, func(f *Familiar) error {
			writePreference(f, globalPersonalKey, GlobalPreference{true, period})
			return nil
		})
		if e == nil {
			_, _ = h.departHub(ctx, link, Command{ID: fid, Target: d.Host, Value: "20"})
		}
		break
	}
}

func (h *Host) globalEvacuation(ctx context.Context) ([]Progress, bool) {
	link := h.hubLink()
	remaining := 0
	h.DB.view(func(d *Durable) { remaining = hubPending(d) })
	if link.Household == "" {
		return nil, remaining == 0
	}
	if !h.globalMu.TryLock() {
		if remaining == 0 {
			return nil, true
		}
		return []Progress{{Phase: "hub", Detail: "Travel hub communication in progress. Retry shutdown preparation."}}, false
	}
	defer h.globalMu.Unlock()
	err := h.syncHub(ctx, link, true)
	h.DB.view(func(d *Durable) { remaining = hubPending(d) })
	if err != nil && remaining == 0 {
		return []Progress{{Phase: "hub heartbeat will expire", Detail: err.Error(), Ready: true}}, true
	}
	if err != nil || remaining > 0 {
		detail := fmt.Sprintf("%d travel journals require confirmation", remaining)
		if err != nil {
			detail += ". " + err.Error()
		}
		return []Progress{{Phase: "hub", Detail: detail}}, false
	}
	return []Progress{{Phase: "hub custody verified", Ready: true}}, true
}
