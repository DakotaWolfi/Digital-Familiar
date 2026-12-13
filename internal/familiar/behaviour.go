package familiar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

func eventPair(d *Durable, a, b, kind, specific string) error {
	f, ok := d.Residents[a]
	g, other := d.Residents[b]
	if !ok || !other || a == b {
		return errors.New("two distinct local residents required")
	}
	phrases := map[string]string{"greet": "Greeted", "play": "Played with", "chase": "Chased", "tag": "Played tag with", "share": "Shared a discovery with", "observe": "Watched", "sit": "Sat beside", "explore": "Explored with", "sleep": "Curled up beside", "goodbye": "Said goodbye to", "welcome": "Welcomed"}
	verb, ok := phrases[kind]
	if !ok {
		return errors.New("unknown interaction")
	}
	if d.Fetch[f.life().Session].ID != "" || d.Fetch[g.life().Session].ID != "" {
		return errors.New("a familiar is playing fetch")
	}
	if (kind == "play" || kind == "tag" || kind == "chase" || kind == "explore" || kind == "sit" || kind == "sleep") && (!availableForPair(f, kind) || !availableForPair(g, kind)) {
		// A welcome can be followed by an owner's invitation with the same partner.
		if (f.life().Session != "" && f.life().Partner != b) || (g.life().Session != "" && g.life().Partner != a) || kind != "sleep" && (f.Schedule.Activity == "sleeping" || g.Schedule.Activity == "sleeping" || f.Schedule.Activity == "resting" || g.Schedule.Activity == "resting") {
			return errors.New("one familiar is resting or already doing something with another companion")
		}
	}
	if _, busy := d.Work[a]; busy && kind != "welcome" {
		return errors.New("a familiar is working with an object")
	}
	if _, busy := d.Work[b]; busy && kind != "welcome" {
		return errors.New("a familiar is working with an object")
	}
	f, g = copyState(f), copyState(g)
	if kind == "share" {
		allowed := f.Sharing == "allowlist" && contains(f.ShareWith, b) || f.Sharing == "friends" && f.Relationships[b] >= 3
		if !allowed {
			return errors.New("memory sharing not permitted")
		}
		found := false
		for i := len(f.Memories) - 1; i >= 0; i-- {
			m := f.Memories[i]
			if m.Visibility == "shareable" && (specific == "" || m.ID == specific) {
				g.remember("shared-discovery", m.Text, f.ID, "private")
				found = true
				break
			}
		}
		if !found {
			return errors.New("no eligible discovery")
		}
	}
	f.remember(kind, verb+" "+g.Name, g.ID, "private")
	g.remember(kind, f.Name+" came to "+kind, f.ID, "private")
	f.Relationships[b] = min(100, f.Relationships[b]+1)
	g.Relationships[a] = min(100, g.Relationships[a]+1)
	f.Emotion = "friendly"
	g.Emotion = "friendly"
	if kind == "chase" || kind == "tag" {
		f.Schedule.Activity, g.Schedule.Activity = "playing", "playing"
	}
	if kind == "play" || kind == "sleep" || kind == "explore" {
		f.Schedule.Activity = kind
		g.Schedule.Activity = kind
	}
	if f.life().Partner == "" || f.life().Partner == b || f.life().Until <= now() {
		if g.life().Partner == "" || g.life().Partner == a || g.life().Until <= now() {
			coordinate(&f, &g, kind)
		}
	}
	if !fitRoutine(d.Config, d.Residents[a], &f) || !fitRoutine(d.Config, d.Residents[b], &g) {
		return errors.New("interaction exceeds state quota")
	}
	d.Residents[a], d.Residents[b] = f, g
	return nil
}
func (h *Host) tick() {
	if h.stopRequested.Load() || h.routes.contact(h.ID).Conflict {
		return
	}
	hw := h.Probe.get()
	due := false
	h.DB.view(func(d *Durable) {
		if worldSettings(d).Paused {
			return
		}
		due = len(d.Objects) > 0 && now()-d.LastItemCycle >= cycleHour
		for _, f := range d.Residents {
			if f.Schedule.Next <= now() && !h.residentHeld(f.ID) {
				due = true
				break
			}
		}
	})
	h.DB.view(func(d *Durable) {
		if clutter(d).Automatic && now()-d.LastCleanup >= 3600 {
			due = true
		}
	})
	if !due {
		return
	}
	var observations []Familiar
	_ = h.DB.update(func(d *Durable) error {
		pruneAbandoned(d)
		if worldSettings(d).Paused {
			return nil
		}

		observations = h.advanceResidents(d, hw)

		return nil
	})
	h.queuePaintingPlans()
	for _, f := range observations {
		h.backgroundObservation(f.ID)
	}
}
func (h *Host) advanceResidents(d *Durable, hw Hardware) []Familiar {
	var observations []Familiar
	perf := resources(d.Config, hw)
	advanceItemCycle(d)
	pruneMosaics(d)
	prunePaintings(d)
	replenishProjects(d, h.ID)
	ids := make([]string, 0, len(d.Residents))
	for k := range d.Residents {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	toys := make([]Toy, 0, len(d.Objects))
	for _, v := range d.Objects {
		if t := v.normal(h.ID); t.State == "available" && !t.Hidden {
			toys = append(toys, t)
		}
	}
	sort.Slice(toys, func(i, j int) bool { return toys[i].ID < toys[j].ID })
	for _, k := range ids {
		f := d.Residents[k]
		if f.Schedule.Next > now() || h.residentHeld(k) {
			continue
		}
		l := f.life()
		if worldTick(d, &f, &l, h.ID) {
			if d.Config.Model.Background && l.SpokenAt > 0 && l.SpokenAt != d.Residents[k].life().SpokenAt {
				observations = append(observations, copyState(f))
			}
			f.setLife(l)
			if fitRoutine(d.Config, d.Residents[k], &f) {
				d.Residents[k] = f
			}
			continue
		}
		if finishApproach(d, f, l) {
			continue
		}
		if l.Partner != "" {
			releasePartner(d, k, l.Partner, l.Session)
		}
		rhythm := worldSettings(d).Rhythm
		localPerf := perf
		if rhythm == "relaxed" {
			localPerf.TickSeconds = max(localPerf.TickSeconds, 65)
		}
		planActivity(&f, &l, localPerf, len(ids), toys)
		if rhythm == "lively" && f.Schedule.Activity != "sleeping" {
			f.Schedule.Next = now() + max(8, (f.Schedule.Next-now())*3/4)
			l.Until = f.Schedule.Next
		}
		f.setLife(l)
		if !fitRoutine(d.Config, d.Residents[k], &f) {
			continue
		}
		d.Residents[k] = f
		if t := d.Objects[l.Toy]; f.Schedule.Activity == "playing" && t.State == "available" && isPlayToy(t) {
			d.Objects[t.ID] = toyUsed(t)
		}
		if len(ids) > 1 && worldSettings(d).Autonomous && f.Schedule.Activity == "socialising" {
			mate := preferredFriend(d, f, func(g Familiar) bool { return d.Work[g.ID].Kind == "" && availableForPair(g, "sit") })
			if mate.ID != "" {
				kind := []string{"greet", "sit", "explore", "sleep"}[seedOf(f.ID, f.Schedule.Steps)%4]
				if l.Energy < 55 {
					kind = "sleep"
				}
				_ = eventPair(d, k, mate.ID, kind, "")
			}
		}
	}
	return observations
}
func (h *Host) maintenance() {
	temperatures := time.NewTicker(45 * time.Second)
	defer temperatures.Stop()
	wear := time.NewTicker(time.Minute)
	defer wear.Stop()
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	recovery := time.NewTicker(5 * time.Second)
	defer recovery.Stop()
	printTick := time.NewTicker(time.Minute)
	defer printTick.Stop()
	travel := time.NewTicker(15 * time.Second)
	defer travel.Stop()
	sampling := time.NewTicker(5 * time.Second)
	defer sampling.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-tick.C:
			h.updateVisitors()
			h.tick()
		case <-wear.C:
			active := false
			h.DB.view(func(d *Durable) {
				if !worldSettings(d).Paused && wearSettings(d).Speed > 0 && len(d.Residents) > 0 {
					for _, p := range d.Projects {
						if isHouse(p) {
							active = true
							break
						}
					}
				}
			})
			if active {
				_ = h.DB.update(func(d *Durable) error {
					if !worldSettings(d).Paused {
						advanceHouseWear(d, time.Minute)
					}
					return nil
				})
			}
		case <-printTick.C:
			var enabled bool
			h.DB.view(func(d *Durable) { enabled = printSettings(d).Autonomous })
			if !enabled {
				continue
			}
			h.goRun(func() {
				ctx, cancel := context.WithTimeout(h.ctx, 5*time.Second)
				defer cancel()
				_ = h.submitNovelty(ctx, NoveltyPrint{}, stationRequest)
			})
		case <-travel.C:
			h.runExpeditions()
		case <-temperatures.C:
			h.goRun(h.Probe.thermal)
		case <-sampling.C:
			h.Probe.refresh()
		case <-recovery.C:
			if _, running := h.activeJobs.LoadOrStore("recovery", true); !running {
				h.goRun(func() {
					defer h.activeJobs.Delete("recovery")
					ctx, c := context.WithTimeout(h.ctx, 12*time.Second)
					defer c()
					h.Recover(ctx)
				})
			}
		}
	}
}

func (h *Host) serveInference(ctx context.Context, in inferenceRequest, remote bool) (Answer, error) {
	var c Config
	h.DB.view(func(d *Durable) { c = d.Config })
	hw := h.Probe.get()
	perf := resources(c, hw)
	if c.Model.Engine == "" || (remote && !c.Model.Provide) {
		return Answer{}, errors.New("inference service disabled")
	}
	if in.Artwork != nil && (remote || !c.Model.Background || !loopbackModel(c.Model.URL) && !c.Model.SharePrivateContext) {
		return Answer{}, errors.New("background artwork inference is unavailable")
	}
	if len(in.Prompt) > 8192 || len(in.Persona) > 256 {
		return Answer{}, errors.New("inference request too long")
	}
	if resourceFault(c, hw) != "" || hw.FreeRAMMiB < c.ReserveRAMMiB+c.Model.MinimumRAMMiB || perf.Tier == 0 {
		return Answer{}, errors.New("inference resource budget unavailable")
	}
	h.busyMu.Lock()
	if h.busy >= min(c.Model.Workers, max(1, hw.Cores/2)) {
		h.busyMu.Unlock()
		return Answer{}, errors.New("inference service busy")
	}
	h.busy++
	h.busyMu.Unlock()
	defer func() { h.busyMu.Lock(); h.busy--; h.busyMu.Unlock() }()
	if in.Artwork == nil {
		timeout := time.Duration(c.Model.TimeoutSeconds) * time.Second
		if timeout == 0 {
			timeout = 12 * time.Second
		}
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(ctx, timeout)
		defer stop()
	}
	s, rate, e := (localHTTP{}).Generate(ctx, c.Model, in)
	if in.Artwork != nil && ctx.Err() != nil {
		h.Probe.rate(0)
		return Answer{}, fmt.Errorf("artwork inference: %w", ctx.Err())
	}
	if e != nil {
		h.Probe.rate(0)
		return Answer{}, e
	}
	h.Probe.rate(rate)
	if c.Model.Accelerated && in.Artwork == nil {
		observed := gpuActive(ctx, c.Model)
		h.Probe.mu.Lock()
		h.Probe.hw.ModelGPUActive = observed
		h.Probe.mu.Unlock()
	}
	tier := resources(c, h.Probe.get()).Tier
	model := c.Model.Model
	if in.Model != "" {
		model = in.Model
	}
	return Answer{Text: s, Model: model, Mode: c.Model.Engine, Provider: h.ID, Tier: tier, TokensPerSecond: rate}, nil
}
func recall(f Familiar, question string, window int) string {
	words := strings.Fields(strings.ToLower(question))
	best := ""
	score := 0
	for i := len(f.Memories) - 1; i >= 0 && i >= len(f.Memories)-window; i-- {
		m := f.Memories[i]
		n := 0
		for _, w := range words {
			if len(w) > 2 && strings.Contains(strings.ToLower(m.Text), w) {
				n++
			}
		}
		if n > score {
			score = n
			best = m.Text
		}
	}
	return best
}
func (h *Host) offlineAnswer(f Familiar, msg string) Answer {
	return Answer{Text: h.offline(f, msg), Mode: "local behaviour", Residence: h.ID, Provider: h.ID, Tier: min(1, resources(h.hostConfig(), h.Probe.get()).Tier)}
}
func (h *Host) chat(ctx context.Context, f Familiar, msg string) (a Answer, err error) {
	start := time.Now()
	status := h.diagnostic(f)
	defer func() {
		status.Mode, status.LatencyMS, status.Prompt = a.Mode, time.Since(start).Milliseconds(), ""
		if a.Model != "" {
			status.Model = a.Model
		}
		if a.Mode != "" && a.Mode != "local behaviour" {
			status.LastSuccess = time.Now()
			status.Provider = strings.TrimPrefix(a.Mode, "remote ")
		}
		h.inferenceStats.Store(f.ID, status)
	}()
	if len(msg) > 4096 {
		return Answer{}, errors.New("message too long")
	}
	c, mind := h.hostConfig(), f.mind()
	if mind.Inference == "off" {
		return h.offlineAnswer(f, msg), nil
	}
	if mind.Inference != "local" && f.RemoteInference != "" && f.RemoteInference != h.ID {
		if p, e := h.peer(f.RemoteInference); e == nil {
			var a Answer
			c, stop := context.WithTimeout(ctx, 5*time.Second)
			e = h.call(c, p, "infer", h.requestFor(f, msg, false), &a)
			stop()
			if e == nil {
				a.Residence = h.ID
				a.Mode = "remote " + a.Mode
				return a, nil
			}
			status.LastFailure = "trusted peer generation failed"
		}
	}
	if mind.Inference != "remote" && c.Model.Engine != "" {
		request := h.requestFor(f, msg, loopbackModel(c.Model.URL) || c.Model.SharePrivateContext)
		request.Model = mind.Model
		if a, e := h.serveInference(ctx, request, false); e == nil {
			a.Residence = h.ID
			return a, nil
		} else {
			status.LastFailure = e.Error()
		}
	}
	return h.offlineAnswer(f, msg), nil
}

// Research and planning always run at the resident host. A local model may assist
// without sending private memories to a remote provider.
func (h *Host) reflective(ctx context.Context, f Familiar, action, other string) (string, error) {
	var c Config
	h.DB.view(func(d *Durable) { c = d.Config })
	perf := resources(c, h.Probe.get())
	switch action {
	case "summarise":
		start := max(0, len(f.Memories)-perf.MemoryWindow)
		texts := []string{}
		for _, m := range f.Memories[start:] {
			if m.Kind != "summary" {
				texts = append(texts, m.Text)
			}
		}
		if len(texts) == 0 {
			return "", errors.New("no memories to summarise")
		}
		summary := strings.Join(texts[max(0, len(texts)-3):], ". ")
		prompt := "Summarise these memories in two short sentences: " + strings.Join(texts, "\n")
		if c.Model.Engine != "" && (loopbackModel(c.Model.URL) || c.Model.SharePrivateContext) {
			if a, e := h.serveInference(ctx, h.requestFor(f, bounded(prompt, 8000), true), false); e == nil {
				summary = bounded(a.Text, 1500)
			}
		}
		e := h.withFamiliar(f.ID, func(v *Familiar) error { v.remember("summary", bounded(summary, 1500), "", "private"); return nil })
		return summary, e
	case "plan":
		activities := []string{"observe", "explore", "rest", "play"}
		choice := activities[f.Schedule.Steps%4]
		if perf.Tier == 0 {
			choice = "rest"
		} else if c.Model.Engine != "" {
			a, e := h.serveInference(ctx, inferenceRequest{Language: f.mind().Language, Structured: true, Prompt: `Return one JSON object exactly in this format: {"activity":"observe"}. Allowed activity values: observe, explore, rest, play. Current mood: ` + f.Emotion, Persona: f.Personality}, false)
			if e == nil {
				var suggestion struct {
					Activity string `json:"activity"`
				}
				if json.Unmarshal([]byte(a.Text), &suggestion) == nil && contains(activities, suggestion.Activity) {
					choice = suggestion.Activity
				}
			}
		}
		e := h.DB.update(func(d *Durable) error {
			v, ok := d.Residents[f.ID]
			if !ok || v.Epoch != f.Epoch {
				return errAbsent
			}
			l := v.life()
			if _, busy := d.Work[f.ID]; busy || l.Session != "" || h.residentHeld(f.ID) || worldSettings(d).Paused {
				return errors.New("finish the current activity before accepting a new plan")
			}
			act := map[string]string{"observe": "observing", "explore": "exploring", "rest": "resting", "play": "playing"}[choice]
			if l.Energy < 25 && choice != "rest" {
				choice, act = "rest", "resting"
			}
			chooseActivity(&v, &l, act, "try a suggested activity", "I considered a new activity.", int64(perf.TickSeconds))
			v.setLife(l)
			d.Residents[f.ID] = v
			return nil
		})
		return choice, e
	case "social-dialogue":
		g, ok := h.resident(other)
		if !ok || g.ID == f.ID {
			return "", errors.New("select a second local familiar")
		}
		if !c.Model.SocialDialogue {
			return "", errors.New("AI social dialogue is disabled")
		}
		a, e := h.serveInference(ctx, h.requestFor(f, "Offer a friendly greeting to "+g.Name+".", false), false)
		if e != nil {
			return "", e
		}
		line := bounded(a.Text, 480)
		e = h.DB.update(func(d *Durable) error {
			if e := eventPair(d, f.ID, g.ID, "greet", ""); e != nil {
				return e
			}
			for _, fid := range []string{f.ID, g.ID} {
				v := d.Residents[fid]
				v.remember("conversation", line, f.ID, "private")
				if !stateFits(d.Config, v) {
					return errors.New("state quota reached")
				}
				d.Residents[fid] = v
			}
			return nil
		})
		return line, e
	}
	return "", errors.New("unknown activity")
}
func bounded(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) > maxRunes {
		return string(r[:maxRunes])
	}
	return s
}

func gpuActive(ctx context.Context, c ModelConfig) bool {
	if c.Engine != "ollama" {
		return false
	}
	ctx, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	req, e := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(c.URL, "/")+"/api/ps", nil)
	if e != nil {
		return false
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	var v struct {
		Models []struct {
			Name, Model string
			VRAM        int64 `json:"size_vram"`
		}
	}
	if res.StatusCode != 200 || decode(io.LimitReader(res.Body, 128*1024), &v) != nil {
		return false
	}
	for _, m := range v.Models {
		if (m.Model == c.Model || m.Name == c.Model || m.Name == c.Model+":latest") && m.VRAM > 0 {
			return true
		}
	}
	return false
}
