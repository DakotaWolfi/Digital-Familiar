package familiar

import (
	"bytes"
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
	phrases := map[string]string{"greet": "Greeted", "play": "Played with", "share": "Shared a discovery with", "observe": "Watched", "sit": "Sat beside", "explore": "Explored with", "sleep": "Curled up beside", "goodbye": "Said goodbye to", "welcome": "Welcomed"}
	verb, ok := phrases[kind]
	if !ok {
		return errors.New("unknown interaction")
	}
	if (kind == "play" || kind == "explore" || kind == "sit" || kind == "sleep") && (!availableForPair(f, kind) || !availableForPair(g, kind)) {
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
	if kind == "play" || kind == "sleep" || kind == "explore" {
		f.Schedule.Activity = kind
		g.Schedule.Activity = kind
	}
	if f.life().Partner == "" || f.life().Partner == b || f.life().Until <= now() {
		if g.life().Partner == "" || g.life().Partner == a || g.life().Until <= now() {
			coordinate(&f, &g, kind)
		}
	}
	if !stateFits(d.Config, f) || !stateFits(d.Config, g) {
		return errors.New("interaction exceeds state quota")
	}
	d.Residents[a], d.Residents[b] = f, g
	return nil
}
func (h *Host) tick() {
	hw := h.Probe.get()
	due := false
	h.DB.view(func(d *Durable) {
		if worldSettings(d).Paused {
			return
		}
		for _, f := range d.Residents {
			if f.Schedule.Next <= now() && !h.residentHeld(f.ID) {
				due = true
				break
			}
		}
	})
	if !due {
		return
	}
	_ = h.DB.update(func(d *Durable) error {
		if worldSettings(d).Paused {
			return nil
		}
		perf := resources(d.Config, hw)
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
		for i, k := range ids {
			f := d.Residents[k]
			if f.Schedule.Next > now() || h.residentHeld(k) {
				continue
			}
			l := f.life()
			if worldTick(d, &f, &l, h.ID) {
				f.setLife(l)
				if stateFits(d.Config, f) {
					d.Residents[k] = f
				} else {
					// A resident's quota also caps new construction memories.
					original := d.Residents[k]
					f.Memories = original.Memories
					if stateFits(d.Config, f) {
						d.Residents[k] = f
					}
				}
				continue
			}
			if finishApproach(d, f, l) {
				continue
			}
			if l.Partner != "" {
				releasePartner(d, k, l.Partner, l.Session)
			}
			planActivity(&f, &l, perf, len(ids), toys)
			f.setLife(l)
			if !stateFits(d.Config, f) {
				continue
			}
			d.Residents[k] = f
			if len(ids) > 1 && (f.Schedule.Activity == "socialising" || f.Schedule.Steps%5 == 0) {
				mate := ids[(i+1)%len(ids)]
				kind := []string{"greet", "play", "explore", "sit", "sleep"}[(f.Schedule.Steps/5)%5]
				if availableForPair(f, kind) && availableForPair(d.Residents[mate], kind) {
					_ = eventPair(d, k, mate, kind, "")
				}
			}
		}
		return nil
	})
}
func (h *Host) maintenance() {
	temperatures := time.NewTicker(45 * time.Second)
	defer temperatures.Stop()
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	recovery := time.NewTicker(5 * time.Second)
	defer recovery.Stop()
	sampling := time.NewTicker(5 * time.Second)
	defer sampling.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-tick.C:
			h.tick()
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

type inferenceRequest struct{ Prompt, Persona string }
type Answer struct {
	Text, Mode, Residence, Provider string
	Tier                            int
	TokensPerSecond                 float64
}
type Provider interface {
	Generate(context.Context, ModelConfig, inferenceRequest) (string, float64, error)
}
type localHTTP struct{}

func (localHTTP) Generate(ctx context.Context, c ModelConfig, in inferenceRequest) (string, float64, error) {
	path := "/api/generate"
	prompt := "Speak briefly as " + in.Persona + ". " + in.Prompt
	var body any = map[string]any{"model": c.Model, "prompt": prompt, "stream": false, "options": map[string]int{"num_predict": 96}}
	if c.Engine == "llama.cpp" {
		path = "/completion"
		body = map[string]any{"prompt": prompt, "n_predict": 96, "stream": false}
	}
	b, _ := json.Marshal(body)
	req, e := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.URL, "/")+path, bytes.NewReader(b))
	if e != nil {
		return "", 0, e
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return "", 0, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", 0, fmt.Errorf("inference service returned %s", res.Status)
	}
	var a struct {
		Response, Content string
		Count             int   `json:"eval_count"`
		Duration          int64 `json:"eval_duration"`
		Timings           struct {
			Rate float64 `json:"predicted_per_second"`
		}
	}
	if e = decode(io.LimitReader(res.Body, 128*1024), &a); e != nil {
		return "", 0, e
	}
	text := a.Response
	speed := a.Timings.Rate
	if c.Engine == "llama.cpp" {
		text = a.Content
	} else if a.Duration > 0 {
		speed = float64(a.Count) * 1e9 / float64(a.Duration)
	}
	if strings.TrimSpace(text) == "" {
		return "", 0, errors.New("empty inference response")
	}
	return text, speed, nil
}
func (h *Host) serveInference(ctx context.Context, in inferenceRequest, remote bool) (Answer, error) {
	var c Config
	h.DB.view(func(d *Durable) { c = d.Config })
	hw := h.Probe.get()
	perf := resources(c, hw)
	if c.Model.Engine == "" || (remote && !c.Model.Provide) {
		return Answer{}, errors.New("inference service disabled")
	}
	if len(in.Prompt) > 8192 || len(in.Persona) > 256 {
		return Answer{}, errors.New("inference request too long")
	}
	if resourceFault(c, hw) != "" || hw.FreeRAMMiB < c.ReserveRAMMiB+c.Model.MinimumRAMMiB || perf.Tier == 0 {
		return Answer{}, errors.New("inference resource budget unavailable")
	}
	h.busyMu.Lock()
	if h.busy >= perf.Workers {
		h.busyMu.Unlock()
		return Answer{}, errors.New("inference service busy")
	}
	h.busy++
	h.busyMu.Unlock()
	defer func() { h.busyMu.Lock(); h.busy--; h.busyMu.Unlock() }()
	var provider Provider = localHTTP{}
	s, rate, e := provider.Generate(ctx, c.Model, in)
	if e != nil {
		h.Probe.rate(0)
		return Answer{}, e
	}
	h.Probe.rate(rate)
	if c.Model.Accelerated {
		observed := gpuActive(ctx, c.Model)
		h.Probe.mu.Lock()
		h.Probe.hw.ModelGPUActive = observed
		h.Probe.mu.Unlock()
	}
	tier := resources(c, h.Probe.get()).Tier
	return Answer{Text: s, Mode: c.Model.Engine, Provider: h.ID, Tier: tier, TokensPerSecond: rate}, nil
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
func (h *Host) chat(ctx context.Context, f Familiar, msg string) (Answer, error) {
	if len(msg) > 4096 {
		return Answer{}, errors.New("message too long")
	}
	var c Config
	h.DB.view(func(d *Durable) { c = d.Config })
	perf := resources(c, h.Probe.get())
	in := inferenceRequest{msg, f.Personality + " familiar named " + f.Name}
	if f.RemoteInference != "" && f.RemoteInference != h.ID {
		if p, e := h.peer(f.RemoteInference); e == nil {
			var a Answer
			c, stop := context.WithTimeout(ctx, 4*time.Second)
			e = h.call(c, p, "infer", in, &a)
			stop()
			if e == nil {
				a.Residence = h.ID
				a.Mode = "remote " + a.Mode
				return a, nil
			}
		}
	}
	assoc := recall(f, msg, perf.MemoryWindow)
	if c.Model.Engine != "" {
		local := in
		if assoc != "" {
			local.Prompt += "\nA memory: " + assoc
		}
		if a, e := h.serveInference(ctx, local, false); e == nil {
			a.Residence = h.ID
			return a, nil
		}
	}
	line := h.offline(f, msg)
	if f.RemoteInference == "" && c.Model.Engine == "" {
		_ = h.withFamiliar(f.ID, func(v *Familiar) error { l := v.life(); l.Turns++; v.setLife(l); return nil })
	}
	return Answer{Text: line, Mode: "local behaviour", Residence: h.ID, Provider: h.ID, Tier: min(1, perf.Tier)}, nil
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
		if c.Model.Engine != "" {
			if a, e := h.serveInference(ctx, inferenceRequest{Prompt: bounded(prompt, 8000), Persona: f.Personality}, false); e == nil {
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
			a, e := h.serveInference(ctx, inferenceRequest{Prompt: "Choose one next activity: observe, explore, rest, play. Current mood: " + f.Emotion, Persona: f.Personality}, false)
			if e == nil {
				for _, v := range activities {
					if strings.Contains(strings.ToLower(a.Text), v) {
						choice = v
						break
					}
				}
			}
		}
		e := h.withFamiliar(f.ID, func(v *Familiar) error {
			v.Schedule.Activity = choice
			v.Schedule.Next = now() + int64(perf.TickSeconds)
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
		a, e := h.serveInference(ctx, inferenceRequest{Prompt: "Offer a friendly greeting to " + g.Name + ".", Persona: f.Name + ", " + f.Personality}, false)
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
