package familiar

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"
)

const (
	expeditionKey       = "digital-familiar/expedition/1"
	travelKey           = "digital-familiar/travel/1"
	knowledgeKey        = "digital-familiar/host-knowledge/1"
	expeditionDeparture = "resource expedition"
	expeditionReturn    = "expedition return"
	expeditionRecall    = "expedition recall"
)

type TravelSettings struct {
	Social, Explore, AcceptLeisure                                      bool `json:",omitempty"`
	Enabled, Paused, Resources, Accept, AllowUnknownBattery, AutoReturn bool
	MaximumVisitors, MinimumBattery, DurationMinutes, CooldownSeconds   int
	Allowed                                                             []string
}
type PersonalTravel struct {
	Social, Explore    bool `json:",omitempty"`
	Enabled, Resources bool
	Allowed            []string
}
type VisitorSummary struct {
	Leisure                           bool `json:",omitempty"`
	Accept                            bool
	Visitors, Maximum, MinimumBattery int
}
type Expedition struct {
	Kind, Friend                                             string `json:",omitempty"`
	Origin, Destination, Project, Motivation, Phase, Blocked string
	Need, Collected                                          map[string]int
	Started, ReturnAt, RetryAt, Completed                    int64
}
type HostKnowledge struct {
	Host, Name string
	Visited    int64
	Resources  []string
}
type TravelView struct {
	Settings  TravelSettings
	Profile   ResourceProfile
	Personal  PersonalTravel
	Knowledge []HostKnowledge
}

func tripOf(f Familiar) Expedition {
	var v Expedition
	readPreference(f, expeditionKey, &v)
	return v
}

func personalTravel(f Familiar) PersonalTravel {
	var v PersonalTravel
	readPreference(f, travelKey, &v)
	return v
}

func readPreference(f Familiar, key string, target any) {
	if data := f.Preferences[key]; len(data) == 1 {
		_ = json.Unmarshal([]byte(data[0]), target)
	}
}

func writePreference(f *Familiar, key string, value any) {
	raw, _ := json.Marshal(value)
	f.Preferences[key] = []string{string(raw)}
}

func travelSettings(d *Durable) TravelSettings {
	if d.Travel != nil {
		return *d.Travel
	}
	return TravelSettings{MaximumVisitors: 1, MinimumBattery: 30, DurationMinutes: 5, CooldownSeconds: 300, AutoReturn: true}
}

func validTravelHosts(d *Durable, hosts []string) bool {
	if len(hosts) > 32 {
		return false
	}
	for _, host := range hosts {
		if _, ok := d.Peers[host]; !ok {
			return false
		}
	}
	return true
}

func configureTravel(d *Durable, text string) error {
	var cfg TravelSettings
	if json.Unmarshal([]byte(text), &cfg) != nil || !validTravelHosts(d, cfg.Allowed) || cfg.MaximumVisitors < 0 || cfg.MaximumVisitors > 12 || cfg.MinimumBattery < 0 || cfg.MinimumBattery > 100 || cfg.DurationMinutes < 1 || cfg.DurationMinutes > 60 || cfg.CooldownSeconds < 30 || cfg.CooldownSeconds > 86400 {
		return errors.New("invalid travel settings")
	}
	d.Travel = &cfg
	return nil
}

func (h *Host) travelInfo(fid string) TravelView {
	var result TravelView
	h.DB.view(func(d *Durable) {
		f := d.Residents[fid]
		result.Settings, result.Profile, result.Personal = copyState(travelSettings(d)), copyState(resourceProfile(d)), personalTravel(f)
		readPreference(f, knowledgeKey, &result.Knowledge)
	})
	return result
}

func visibleTrip(f Familiar) *Expedition {
	trip := tripOf(f)
	if trip.Phase == "" {
		return nil
	}
	return &trip
}

func visitorCount(d *Durable, exclude string) int {
	count := 0
	for _, f := range d.Residents {
		if trip := tripOf(f); f.ID != exclude && trip.Phase == "Visiting" {
			count++
		}
	}
	for _, t := range d.Staged {
		if t.Familiar.ID != exclude && t.Reason == expeditionDeparture {
			count++
		}
	}
	return count
}

func visitorResources(d *Durable, exclude string) []ResourceOffer {
	offers := resourceOffers(d)
	reserved := map[string]int{}
	for _, f := range d.Residents {
		if trip := tripOf(f); f.ID != exclude && trip.Phase == "Visiting" && trip.ReturnAt > now() {
			for kind, count := range trip.Need {
				reserved[kind] += max(0, count-trip.Collected[kind])
			}
		}
	}
	for _, t := range d.Staged {
		if t.Familiar.ID != exclude && t.Reason == expeditionDeparture {
			for kind, count := range tripOf(t.Familiar).Need {
				reserved[kind] += count
			}
		}
	}
	for i := range offers {
		offers[i].Available = max(0, offers[i].Available-reserved[offers[i].Kind])
	}
	return offers
}

func suppliesAdvertised(offers []ResourceOffer, need map[string]int) bool {
	for kind, count := range need {
		supplied := false
		for _, offer := range offers {
			supplied = supplied || offer.Kind == kind && offer.Available >= count
		}
		if !supplied {
			return false
		}
	}
	return len(need) > 0
}

func visitorSummary(d *Durable) VisitorSummary {
	v := travelSettings(d)
	return VisitorSummary{Accept: v.Accept && !v.Paused, Leisure: v.AcceptLeisure, Visitors: visitorCount(d, ""), Maximum: v.MaximumVisitors, MinimumBattery: v.MinimumBattery}
}

func travelAdmit(d *Durable, hw Hardware, fid, reason string) error {
	if reason == expeditionReturn {
		if _, ok := d.Trips[fid]; !ok {
			return errors.New("the originating host has no matching expedition")
		}
		return nil
	}
	if reason != expeditionDeparture {
		return nil
	}
	cfg := travelSettings(d)
	switch {
	case !cfg.Accept || cfg.Paused:
		return errors.New("destination is closed to autonomous visitors")
	case visitorCount(d, fid) >= cfg.MaximumVisitors:
		return errors.New("destination visitor capacity reached")
	case hw.CPUPercent < 0 || hw.FreeRAMMiB < 0 || hw.DiskMiB < 0 || now()-hw.MeasuredAt > 120:
		return errors.New("destination hardware readings are unavailable")
	}
	for _, stage := range d.Staged {
		if stage.Familiar.ID == fid && stage.Reason == expeditionDeparture && !expeditionAvailable(d, stage.Familiar) {
			return errors.New("destination opportunity is no longer available")
		}
	}
	portable := d.Config.Role == "portable" || d.Config.Role == "collar" || hw.BatteryPercent >= 0
	if portable {
		if hw.BatteryPercent < 0 && !cfg.AllowUnknownBattery {
			return errors.New("destination battery reading is unavailable")
		}
		if hw.BatteryPercent >= 0 && hw.BatteryPercent < cfg.MinimumBattery {
			return errors.New("destination battery is below the visitor minimum")
		}
	}
	return nil
}

func allowedDestination(allow []string, host string) bool {
	return len(allow) == 0 || contains(allow, host)
}

func specialisedLighting(d *Durable, p Project, f Familiar) bool {
	t, local := travelSettings(d), personalTravel(f)
	return p.Owner == f.ID && t.Enabled && !t.Paused && t.Resources && local.Enabled && local.Resources
}

func expeditionPlan(d *Durable, f Familiar, host string) Expedition {
	t, personal := travelSettings(d), personalTravel(f)
	if !t.Enabled || t.Paused || !personal.Enabled || len(d.Trips) != 0 || len(d.Residents) < 2 || worldSettings(d).Paused || !worldSettings(d).Autonomous ||
		d.Draining || d.UpdateLocked || d.Work[f.ID].Kind != "" || f.life().Session != "" || f.life().Energy < 38 || tripOf(f).RetryAt > now() {
		return Expedition{}
	}
	for _, out := range d.Out {
		if out.Transfer.Familiar.ID == f.ID && out.Phase != "cancelled" {
			return Expedition{}
		}
	}
	var result Expedition
	busyAtHome := false
	for _, p := range d.Projects {
		if p.Owner != f.ID || !isHouse(p) {
			continue
		}
		if _, condition := worstRepair(d, p); condition < wearSettings(d).Urgent {
			return Expedition{}
		}
		busyAtHome = busyAtHome || p.Improvement != nil
		if !t.Resources || !personal.Resources || p.Improvement == nil || p.Improvement.Goal != "lighting" {
			continue
		}
		need := remainingImprovement(d, p)
		if need["led chip"] <= 0 || resourceProfile(d).Rules["led chip"].Capacity > 0 || storageSlots(inventory(f)) >= worldSettings(d).Storage {
			continue
		}
		if len(missingKinds(need)) > 1 || hasImprovementMaterials(d, p, f.ID, map[string]int{"led chip": 1}) {
			continue
		}
		found := false
		for _, item := range inventory(f) {
			found = found || item.Kind == "led chip"
		}
		if !found && (result.Project == "" || p.ID < result.Project) {
			result = Expedition{Origin: host, Project: p.ID, Motivation: "Collect lighting supplies", Phase: "Planned", Need: map[string]int{"led chip": 1}}
		}
	}
	if result.Project != "" || busyAtHome || f.life().Energy < 55 || contains([]string{"resting", "sleeping", "eating"}, f.Schedule.Activity) {
		return result
	}
	for _, p := range d.Projects {
		if p.Owner == f.ID && p.Finished == 0 && !p.Paused {
			return Expedition{}
		}
	}
	if t.Social && personal.Social && leisureDue(f, "social") {
		return Expedition{Kind: "social", Origin: host, Phase: "Planned", Motivation: "Visit a friend"}
	}
	if t.Explore && personal.Explore && leisureDue(f, "explore") {
		return Expedition{Kind: "explore", Origin: host, Phase: "Planned", Motivation: "Explore a trusted habitat"}
	}
	return result
}

func leisureDue(f Familiar, kind string) bool {
	// One stable opportunity per half-hour. Personality changes the odds,
	// without turning the runtime's 15-second retry into another lottery draw.
	interest := "explore"
	if kind == "social" {
		interest = "social"
	}
	odds := 1 + min(4, max(0, taste(f, interest))/12)
	return seedOf(f.ID+"/visit/"+kind, now()/1800)%100 < uint32(odds)
}

func hasExpeditionPlan(trip Expedition) bool { return trip.Project != "" || trip.Kind != "" }

func departurePolicy(d *Durable, f Familiar, trip Expedition) bool {
	cfg, personal := travelSettings(d), personalTravel(f)
	if !cfg.Enabled || cfg.Paused || !personal.Enabled || worldSettings(d).Paused || !allowedDestination(cfg.Allowed, trip.Destination) || !allowedDestination(personal.Allowed, trip.Destination) {
		return false
	}
	switch trip.Kind {
	case "social":
		return cfg.Social && personal.Social
	case "explore":
		return cfg.Explore && personal.Explore
	default:
		return cfg.Resources && personal.Resources
	}
}

func readyToDepart(d *Durable, f Familiar, trip Expedition) bool {
	plan := expeditionPlan(d, f, trip.Origin)
	return hasExpeditionPlan(plan) && plan.Kind == trip.Kind && plan.Project == trip.Project && departurePolicy(d, f, trip)
}

func expeditionAvailable(d *Durable, f Familiar) bool {
	trip := tripOf(f)
	switch trip.Kind {
	case "social":
		friend := d.Residents[trip.Friend]
		return len(trip.Need) == 0 && travelSettings(d).AcceptLeisure && friend.ID != "" && f.Relationships[friend.ID] >= 10 && friend.Relationships[f.ID] >= 10
	case "explore":
		return len(trip.Need) == 0 && travelSettings(d).AcceptLeisure
	case "":
		return len(trip.Need) == 1 && trip.Need["led chip"] == 1 && suppliesAdvertised(visitorResources(d, f.ID), trip.Need)
	default:
		return false
	}
}

func visitFriend(f Familiar, dest Summary) string {
	for _, friend := range dest.Residents {
		if f.Relationships[friend.ID] >= 10 {
			return friend.ID
		}
	}
	return ""
}

func (h *Host) advanceExpeditions(ctx context.Context) {
	var targets []string
	h.DB.view(func(d *Durable) {
		for _, f := range d.Residents {
			if trip := tripOf(f); trip.Phase == "Visiting" || hasExpeditionPlan(expeditionPlan(d, f, h.ID)) {
				targets = append(targets, f.ID)
			}
		}
	})
	sort.Strings(targets)
	for _, fid := range targets {
		if ctx.Err() != nil {
			break
		}
		if _, occupied := h.activeJobs.LoadOrStore(fid, true); occupied {
			continue
		}
		h.expeditionStep(ctx, fid)
		h.activeJobs.Delete(fid)
	}
}

func (h *Host) expeditionStep(ctx context.Context, fid string) {
	f, ok := h.resident(fid)
	if !ok {
		return
	}
	trip := tripOf(f)
	if trip.Phase == "Visiting" {
		var cfg TravelSettings
		h.DB.view(func(d *Durable) { cfg = travelSettings(d) })
		if cfg.AutoReturn && trip.RetryAt <= now() && (tripSatisfied(trip) || trip.ReturnAt <= now()) {
			if e := h.move(ctx, fid, trip.Origin, expeditionReturn); e != nil {
				h.expeditionBlocked(fid, trip, "Return host unavailable", 30)
			}
		}
		return
	}

	var cfg TravelSettings
	h.DB.view(func(d *Durable) { cfg, trip = travelSettings(d), expeditionPlan(d, f, h.ID) })
	if !hasExpeditionPlan(trip) {
		return
	}
	fleet := h.Fleet(ctx)
	reason := "No trusted host has the required resource"
	if trip.Kind != "" {
		reason = "No eligible leisure destination"
	}
	for _, dest := range fleet.Online {
		if dest.Host.ID == h.ID || dest.Travel == nil || !allowedDestination(cfg.Allowed, dest.Host.ID) || !allowedDestination(personalTravel(f).Allowed, dest.Host.ID) {
			continue
		}
		switch trip.Kind {
		case "social":
			trip.Friend = visitFriend(f, dest)
			if !dest.Travel.Leisure || trip.Friend == "" {
				continue
			}
		case "explore":
			if !dest.Travel.Leisure {
				continue
			}
		default:
			if !suppliesAdvertised(dest.HabitatResources, trip.Need) {
				continue
			}
		}
		if !dest.ReturnPath || !dest.Travel.Accept {
			reason = "Destination is closed to autonomous visitors"
			continue
		}
		if e := h.checkDestination(ctx, dest.Host, fid, expeditionDeparture); e != nil {
			reason = bounded(e.Error(), 150)
			continue
		}
		trip.Destination, trip.Started = dest.Host.ID, now()
		trip.ReturnAt = now() + int64(cfg.DurationMinutes)*60
		if e := h.moveExpedition(ctx, fid, trip.Destination, expeditionDeparture, &trip); e == nil {
			return
		} else {
			reason = bounded(e.Error(), 150)
		}
		break
	}
	delay := int64(45)
	if trip.Kind != "" {
		delay = 600
	}
	h.expeditionBlocked(fid, trip, reason, delay)
}

func (h *Host) expeditionBlocked(fid string, trip Expedition, why string, delay int64) {
	_ = h.withFamiliar(fid, func(f *Familiar) error {
		if current := tripOf(*f); current.Phase == "Cancelled" && current.RetryAt > now() {
			return nil
		}
		trip.Blocked, trip.RetryAt = why, now()+delay
		writePreference(f, expeditionKey, trip)
		return nil
	})
}

func tripSatisfied(trip Expedition) bool {
	for kind, count := range trip.Need {
		if trip.Collected[kind] < count {
			return false
		}
	}
	return len(trip.Need) > 0
}

func planExpeditionSearch(d *Durable, f *Familiar, l *Life, host string) bool {
	trip := tripOf(*f)
	if trip.Phase != "Visiting" || trip.Destination != host || now() >= trip.ReturnAt || !worldSettings(d).Autonomous || l.Energy < 32 {
		return false
	}
	if trip.Kind != "" {
		return planLeisureVisit(d, f, l, trip)
	}
	if tripSatisfied(trip) || worldSettings(d).Discovery == 0 || worldSettings(d).Carry == 0 || l.Cooldown["expedition search"] > now() {
		return false
	}
	if storageSlots(inventory(*f)) >= worldSettings(d).Storage {
		trip.Blocked = "Portable inventory is full"
		writePreference(f, expeditionKey, trip)
		return false
	}
	for _, offer := range resourceOffers(d) {
		if offer.Available <= 0 || trip.Need[offer.Kind] <= trip.Collected[offer.Kind] || !canCreateObject(d, offer.Kind) {
			continue
		}
		key := seedOf(f.ID, now())
		at := d.Positions[f.ID]
		d.Work[f.ID] = Work{Kind: "expedition search", Phase: "dig-approach", Source: offer.Kind, X: at[0], Y: at[1], ToX: 140 + int(key%700), ToY: 320 + int(key/700%520)}
		l.Cooldown["expedition search"] = now() + 25
		taskActivity(f, l, "exploring", "find "+offer.Kind, "I am exploring for supplies to bring home.")
		return true
	}
	trip.Blocked = "Waiting for destination supplies"
	writePreference(f, expeditionKey, trip)
	l.Cooldown["expedition search"] = now() + 45
	return false
}

func planLeisureVisit(d *Durable, f *Familiar, l *Life, trip Expedition) bool {
	const key = "expedition welcome"
	if l.Cooldown[key] > trip.Started {
		return false
	}
	if trip.Kind == "social" {
		friend := d.Residents[trip.Friend]
		if friend.ID == "" || d.Work[friend.ID].Kind != "" || !availableForPair(friend, "greet") {
			return false
		}
		if eventPair(d, f.ID, friend.ID, "greet", "") != nil {
			return false
		}
		*f = d.Residents[f.ID]
		*l = f.life()
		f.remember("expedition", "Greeted "+friend.Name+" during a visit.", friend.ID, "private")
	} else {
		taskActivity(f, l, "exploring", "explore the visiting habitat", "I am looking around this trusted device.")
		f.remember("expedition", "Explored "+d.Config.Name+".", trip.Destination, "private")
	}
	l.Cooldown[key] = now()
	return true
}

func tickExpeditionSearch(d *Durable, f *Familiar, l *Life, w Work, host string) {
	trip := tripOf(*f)
	if trip.Phase != "Visiting" || trip.Destination != host || now() >= trip.ReturnAt || storageSlots(inventory(*f)) >= worldSettings(d).Storage || worldSettings(d).Discovery == 0 {
		delete(d.Work, f.ID)
		return
	}
	var x, y bool
	w.X, x = approach(w.X, w.ToX)
	w.Y, y = approach(w.Y, w.ToY)
	d.Positions[f.ID] = [2]int{w.X, w.Y}
	if !x || !y {
		d.Work[f.ID] = w
		return
	}
	delete(d.Work, f.ID)
	item, ok := resourceDraw(d, w.Source, [2]int{w.X, w.Y}, host, f.Name)
	if !ok {
		return
	}
	candidate := copyState(*f)
	if trip.Collected == nil {
		trip.Collected = map[string]int{}
	}
	trip.Collected[item.Kind]++
	trip.Blocked = ""
	writePreference(&candidate, expeditionKey, trip)
	if err := storePossession(d, &candidate, item); err != nil {
		trip.Collected[item.Kind]--
		trip.Blocked = "Portable inventory is full"
		writePreference(f, expeditionKey, trip)
		return
	}
	*f = candidate
	f.remember("expedition", "Collected "+item.Name+" to bring home for the project.", item.ID, "private")
	if !stateFits(d.Config, *f) {
		*f = candidate
	}
	taskActivity(f, l, "happy", "pack "+item.Name, "I found a component for the project at home.")
}

func rememberVisitedHost(d *Durable, f *Familiar, host string) {
	var seen []HostKnowledge
	readPreference(*f, knowledgeKey, &seen)
	place := HostKnowledge{Host: host, Name: d.Config.Name, Visited: now()}
	for _, resource := range resourceOffers(d) {
		place.Resources = append(place.Resources, resource.Kind)
	}
	for i, previous := range seen {
		if previous.Host == host {
			seen = append(seen[:i], seen[i+1:]...)
			break
		}
	}
	seen = append(seen, place)
	writePreference(f, knowledgeKey, seen[max(0, len(seen)-12):])
}

func noteExpeditionArrival(d *Durable, f *Familiar, tx Transfer, host string) {
	trip := tripOf(*f)
	if trip.Origin == host && (trip.Phase == "Visiting" || trip.Phase == "Interrupted") {
		trip.Phase, trip.Blocked, trip.Completed = "Returned", "", now()
		cooldown := travelSettings(d).CooldownSeconds
		if trip.Kind != "" {
			cooldown = max(cooldown, 3*3600)
		}
		trip.RetryAt = now() + int64(cooldown)
		delete(d.Trips, f.ID)
		writePreference(f, expeditionKey, trip)
		if candidate := copyState(*f); stateFits(d.Config, candidate) {
			if trip.Kind != "" {
				candidate.remember("expedition", "Returned after a "+trip.Kind+" visit.", trip.Destination, "private")
			} else {
				candidate.remember("expedition", "Returned with "+expeditionCargo(trip)+".", trip.Project, "private")
			}
			if stateFits(d.Config, candidate) {
				*f = candidate
			}
		}
	} else if tx.Reason == expeditionDeparture && trip.Destination == host {
		trip.Phase, trip.Blocked = "Visiting", ""
		writePreference(f, expeditionKey, trip)
	} else if trip.Phase == "Visiting" && trip.Destination != host {
		trip.Phase, trip.Blocked = "Interrupted", "Moved during the expedition"
		writePreference(f, expeditionKey, trip)
	}
	knowledge := copyState(*f)
	rememberVisitedHost(d, &knowledge, host)
	if stateFits(d.Config, knowledge) {
		*f = knowledge
	}
}

func expeditionCargo(trip Expedition) string {
	if tripSatisfied(trip) {
		return "the collected project supplies"
	}
	return "an unfinished supply search"
}

func (h *Host) recallExpedition(ctx context.Context, c Command) (any, error) {
	if _, locked := h.activeJobs.LoadOrStore(c.ID, true); locked {
		return nil, errors.New("another owner operation is in progress")
	}
	defer h.activeJobs.Delete(c.ID)
	f, ok := h.resident(c.ID)
	if !ok {
		return nil, errAbsent
	}
	trip := tripOf(f)
	if trip.Phase == "Planned" && trip.Origin == h.ID {
		trip.Phase, trip.RetryAt, trip.Blocked = "Cancelled", now()+900, ""
		return nil, h.withFamiliar(f.ID, func(v *Familiar) error { writePreference(v, expeditionKey, trip); return nil })
	}
	if (trip.Phase != "Visiting" && trip.Phase != "Interrupted") || c.Value == "cancel" {
		return nil, errors.New("there is no eligible expedition to recall")
	}
	return nil, h.move(ctx, f.ID, trip.Origin, expeditionRecall)
}

func (h *Host) runExpeditions() {
	if _, running := h.activeJobs.LoadOrStore("expedition scheduler", true); running {
		return
	}
	h.goRun(func() {
		defer h.activeJobs.Delete("expedition scheduler")
		ctx, cancel := context.WithTimeout(h.ctx, 12*time.Second)
		defer cancel()
		h.advanceExpeditions(ctx)
	})
}
