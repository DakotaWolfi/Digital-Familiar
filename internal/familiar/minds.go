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
	"unicode"
)

const mindKey = "digital-familiar/mind/1"

type MindSettings struct {
	SpeechInterval                                         int `json:",omitempty"`
	Species, Language, Inference, Model, Speech, Verbosity string
	History                                                bool
}

type ConversationLine struct {
	Role, Text string
	At         int64
}

type mindState struct {
	MindSettings
	Recent []ConversationLine `json:",omitempty"`
}

func (f Familiar) mind() mindState {
	v := mindState{MindSettings: MindSettings{Species: "wolf", Language: "en", Inference: "inherit", Speech: "always", Verbosity: "brief"}}
	if p := f.Preferences[mindKey]; len(p) == 1 {
		_ = json.Unmarshal([]byte(p[0]), &v)
	}
	return v
}
func (f *Familiar) setMind(v mindState) {
	if f.Preferences == nil {
		f.Preferences = map[string][]string{}
	}
	b, _ := json.Marshal(v)
	f.Preferences[mindKey] = []string{string(b)}
}
func (h *Host) setMind(c Command) (MindSettings, error) {
	var v MindSettings
	if json.Unmarshal([]byte(c.Text), &v) != nil ||
		!contains([]string{"wolf", "cat", "fox", "dragon"}, v.Species) ||
		!contains([]string{"en", "de"}, v.Language) ||
		!contains([]string{"inherit", "off", "local", "remote"}, v.Inference) ||
		!contains([]string{"always", "important", "interaction", "disabled"}, v.Speech) ||
		!contains([]string{"brief", "normal"}, v.Verbosity) || len(v.Model) > 120 || v.SpeechInterval < 0 || v.SpeechInterval > 3600 || v.SpeechInterval > 0 && v.SpeechInterval < 15 {
		return v, errors.New("invalid familiar mind settings")
	}
	err := h.withFamiliar(c.ID, func(f *Familiar) error {
		m := f.mind()
		m.MindSettings = v
		if !v.History {
			m.Recent = nil
		}
		f.setMind(m)
		return nil
	})
	if err == nil {
		h.minds.cancel(c.ID)
	}
	return v, err
}

type conversationContext struct {
	Name, Species, Personality, Activity, Mood, Host, Language, Goal string
	Energy, Interest, Affection                                      int
	Memories, Relationships, Inventory, Nearby, Projects             []string
	Recent                                                           []ConversationLine
}

func (h *Host) dialogueContext(f Familiar, q string, private bool) conversationContext {
	m, l := f.mind(), f.life()
	v := conversationContext{Name: f.Name, Species: m.Species, Personality: f.Personality, Activity: f.Schedule.Activity, Mood: f.Emotion, Language: m.Language, Goal: l.Goal, Energy: l.Energy, Interest: l.Interest, Affection: l.Affection}
	h.DB.view(func(d *Durable) {
		v.Host = d.Config.Name
		ids := make([]string, 0, len(f.Relationships))
		for id := range f.Relationships {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool {
			a, b := f.Relationships[ids[i]], f.Relationships[ids[j]]
			if a == b {
				return ids[i] < ids[j]
			}
			return a > b
		})
		for _, id := range ids {
			if other, ok := d.Residents[id]; ok && len(v.Relationships) < 4 {
				v.Relationships = append(v.Relationships, fmt.Sprintf("%s (%d)", other.Name, f.Relationships[id]))
			}
		}
		if !private {
			return
		}
		p := d.Positions[f.ID]
		var objects []Toy
		for _, o := range d.Objects {
			if !o.Hidden && o.State == "available" {
				objects = append(objects, o.normal(h.ID))
			}
		}
		sort.Slice(objects, func(i, j int) bool {
			a, b := absInt(objects[i].X-p[0])+absInt(objects[i].Y-p[1]), absInt(objects[j].X-p[0])+absInt(objects[j].Y-p[1])
			if a == b {
				return objects[i].ID < objects[j].ID
			}
			return a < b
		})
		for _, o := range objects[:min(5, len(objects))] {
			v.Nearby = append(v.Nearby, bounded(o.Name, 60))
		}
		for _, o := range inventory(f) {
			if len(v.Inventory) < 6 {
				v.Inventory = append(v.Inventory, bounded(o.Name, 60))
			}
		}
		var projects []string
		for _, p := range d.Projects {
			if p.Owner == f.ID || contains(p.Helpers, f.ID) {
				projects = append(projects, bounded(p.Name, 60))
			}
		}
		sort.Strings(projects)
		v.Projects = projects[:min(len(projects), 4)]
	})
	if private {
		v.Memories = relevantMemories(f, q)
		v.Recent = append(v.Recent, m.Recent[max(0, len(m.Recent)-4):]...)
	}
	return v
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
func relevantMemories(f Familiar, q string) []string {
	type scored struct {
		text  string
		match int
	}
	var found []scored
	words := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	for i := len(f.Memories) - 1; i >= 0; i-- {
		m := f.Memories[i]
		txt := strings.ToLower(m.Text)
		score := 0
		for _, w := range words {
			if len([]rune(w)) > 3 && strings.Contains(txt, w) {
				score++
			}
		}
		if score > 0 || i >= len(f.Memories)-2 {
			found = append(found, scored{bounded(m.Text, 180), score})
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].match > found[j].match })
	var out []string
	for _, m := range found[:min(5, len(found))] {
		out = append(out, m.text)
	}
	return out
}

type mindJob struct {
	ID, Status string
	Answer     Answer
}
type queuedMind struct {
	mindJob
	fid   string
	epoch uint64
	until time.Time
	stop  context.CancelFunc
}
type mindQueue struct {
	sync.Mutex
	jobs    map[string]*queuedMind
	history map[string][]time.Time
	waiting chan struct{}
}

func (q *mindQueue) cancel(fid string) {
	q.Lock()
	defer q.Unlock()
	for _, j := range q.jobs {
		if j.fid == fid && j.Status == "pending" {
			j.stop()
			j.Status = "cancelled"
		}
	}
}
func (h *Host) mindCommand(f Familiar, c Command) (any, error) {
	switch c.Action {
	case "inference-diagnostics":
		return h.diagnostic(f), nil
	case "mind-settings":
		return f.mind(), nil
	case "mind-configure":
		return h.setMind(c)
	case "chat-start", "language-test":
		originalSettings := f.mind().MindSettings
		test := c.Action == "language-test"
		if test {
			if !contains([]string{"", "de", "en"}, c.Value) {
				return nil, errors.New("choose English or German")
			}
			m := f.mind()
			if c.Value != "" {
				m.Language = c.Value
			}
			f.setMind(m)
			c.Text = "Describe in one short sentence what you are doing today."
		}
		if strings.TrimSpace(c.Text) == "" || len(c.Text) > 4096 {
			return nil, errors.New("enter a message up to 4096 bytes")
		}
		q := &h.minds
		q.Lock()
		if q.jobs == nil {
			q.jobs = map[string]*queuedMind{}
			q.history = map[string][]time.Time{}
			q.waiting = make(chan struct{}, 2)
		}
		current := time.Now()
		if len(q.jobs) >= 128 {
			for k, j := range q.jobs {
				if current.After(j.until) {
					delete(q.jobs, k)
				}
			}
			if len(q.jobs) >= 128 {
				q.Unlock()
				return nil, errors.New("conversation queue is full")
			}
		}
		for _, j := range q.jobs {
			if j.fid == f.ID && j.Status == "pending" {
				q.Unlock()
				return nil, errors.New("this familiar already has a pending reply")
			}
		}
		for k, times := range q.history {
			if len(times) == 0 || current.Sub(times[len(times)-1]) > time.Minute {
				delete(q.history, k)
			}
		}
		recent := q.history[f.ID]
		for len(recent) > 0 && current.Sub(recent[0]) > time.Minute {
			recent = recent[1:]
		}
		allow := len(recent) < 6
		if allow {
			q.history[f.ID] = append(recent, current)
		}
		ctx, stop := context.WithTimeout(h.ctx, h.chatTimeout())
		j := &queuedMind{mindJob: mindJob{ID: id(), Status: "pending"}, fid: f.ID, epoch: f.Epoch, until: current.Add(time.Minute), stop: stop}
		q.jobs[j.ID] = j
		initial := j.mindJob
		q.Unlock()
		h.goRun(func() {
			defer stop()
			var a Answer
			if allow {
				select {
				case q.waiting <- struct{}{}:
					a, _ = h.chat(ctx, f, c.Text)
					<-q.waiting
				case <-ctx.Done():
					a = h.offlineAnswer(f, c.Text)
				}
			} else {
				a = h.offlineAnswer(f, c.Text)
			}
			q.Lock()
			defer q.Unlock()
			if j.Status != "pending" {
				return
			}
			e := h.withFamiliar(f.ID, func(v *Familiar) error {
				if v.Epoch != j.epoch || v.Schedule.Activity != f.Schedule.Activity || v.mind().MindSettings != originalSettings {
					return errors.New("familiar context changed")
				}
				if !test {
					h.recordDialogue(v, c.Text, a.Text)
				}
				return nil
			})
			if e != nil {
				j.Status = "cancelled"
				return
			}
			j.Status, j.Answer = "complete", a
		})
		return initial, nil
	case "chat-poll", "chat-cancel":
		q := &h.minds
		q.Lock()
		defer q.Unlock()
		j := q.jobs[c.Other]
		if j == nil || j.fid != f.ID || j.epoch != f.Epoch || time.Now().After(j.until) {
			return nil, errors.New("reply expired or familiar moved")
		}
		if c.Action == "chat-cancel" && j.Status == "pending" {
			j.stop()
			j.Status = "cancelled"
		}
		return j.mindJob, nil
	}
	return nil, errors.New("unknown conversation action")
}

func (h *Host) recordDialogue(f *Familiar, prompt, response string) {
	m, l := f.mind(), f.life()
	l.Turns++
	if m.Speech != "disabled" {
		limit := 360
		if m.Verbosity == "brief" {
			limit = 240
		}
		l.Speech, l.SpokenAt = bounded(response, limit), now()
	}
	f.setLife(l)
	if m.History {
		m.Recent = append(m.Recent, ConversationLine{"owner", bounded(prompt, 280), now()}, ConversationLine{"familiar", bounded(response, 480), now()})
		m.Recent = m.Recent[max(0, len(m.Recent)-16):]
		f.setMind(m)
	}
}

func (h *Host) backgroundObservation(fid string) {
	f, ok := h.resident(fid)
	if !ok || f.mind().Inference == "off" || f.mind().Inference == "remote" || f.mind().Speech == "disabled" {
		return
	}
	c := h.hostConfig()
	if !c.Model.Background || c.Model.Engine == "" || !loopbackModel(c.Model.URL) && !c.Model.SharePrivateContext {
		return
	}
	key := "observation/" + fid
	if _, active := h.activeJobs.LoadOrStore(key, true); active {
		return
	}
	l := f.life()
	if l.Cooldown["observation"] > now() {
		h.activeJobs.Delete(key)
		return
	}
	if e := h.withFamiliar(fid, func(v *Familiar) error {
		l := v.life()
		l.Cooldown["observation"] = now() + int64(max(180, v.mind().SpeechInterval))
		v.setLife(l)
		return nil
	}); e != nil {
		h.activeJobs.Delete(key)
		return
	}
	h.goRun(func() {
		defer h.activeJobs.Delete(key)
		ctx, stop := context.WithTimeout(h.ctx, h.chatTimeout())
		defer stop()
		a, e := h.serveInference(ctx, h.requestFor(f, "Rephrase this familiar's observation in one short sentence: "+bounded(l.Speech, 200), true), false)
		if e != nil {
			return
		}
		_ = h.withFamiliar(fid, func(v *Familiar) error {
			state := v.life()
			if v.Epoch != f.Epoch || state.SpokenAt != l.SpokenAt || v.Schedule.Activity != f.Schedule.Activity || v.mind().MindSettings != f.mind().MindSettings {
				return errors.New("familiar context changed")
			}
			state.speak(bounded(a.Text, 180))
			v.setLife(state)
			return nil
		})
	})
}
