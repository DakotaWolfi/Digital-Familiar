package familiar

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
)

// Protocol v1 already preserves unknown preference entries through a handover.
// Keeping the extension here also preserves a v0.1 in-flight transfer hash.
const lifePreference = "digital-familiar/living/2"

type Life struct {
	Habits                                                map[string]int `json:",omitempty"`
	Personal                                              *PersonalGoal  `json:",omitempty"`
	SocialStatus                                          string         `json:",omitempty"`
	Call                                                  *ExteriorExit  `json:",omitempty"`
	Appetite                                              int            `json:",omitempty"`
	HungerAt                                              int64          `json:",omitempty"`
	FoodLikes                                             map[string]int `json:",omitempty"`
	AfterApproach                                         string         `json:",omitempty"`
	Energy, Interest, Affection                           int
	Since, Until, SpokenAt                                int64
	Goal, Reason, Partner, Session, Toy, Location, Speech string
	Cooldown                                              map[string]int64
	Turns                                                 uint64
}
type Toy struct {
	Flight                                *BallFlight   `json:",omitempty"`
	FragmentWear                          *FragmentWear `json:",omitempty"`
	LastUsed, LastMaintained, LastToyWear int64         `json:",omitempty"`

	Building                       *BuildingAppearance   `json:",omitempty"`
	ResourceRarity, ResourceOrigin string                `json:",omitempty"`
	Improvement                    *InstalledImprovement `json:",omitempty"`
	Interior                       *InteriorPlacement    `json:",omitempty"`
	ReservedFor                    string                `json:",omitempty"`
	SupplyFor                      string                `json:",omitempty"`
	Stack                          string                `json:",omitempty"`
	SupplyCache                    bool                  `json:",omitempty"`
	Condition                      map[string]int        `json:",omitempty"`
	FoundBy, CraftedBy             string                `json:",omitempty"`

	HomeProject                               bool     `json:",omitempty"`
	IsHouse                                   bool     `json:",omitempty"`
	House                                     string   `json:",omitempty"`
	Discovered, Touched, Moved                int64    `json:",omitempty"`
	Pinned                                    bool     `json:",omitempty"`
	Gift                                      bool     `json:",omitempty"`
	Favourite                                 bool     `json:",omitempty"`
	PixelHeight                               int      `json:",omitempty"`
	PaintInvestment                           *Pigment `json:",omitempty"`
	ArtDescription                            string   `json:",omitempty"`
	PixelSize                                 int      `json:",omitempty"`
	Pixels, PixelSource, Texture              string   `json:",omitempty"`
	PixelPortable                             bool     `json:",omitempty"`
	OwnerLabel                                string   `json:",omitempty"`
	Display                                   string   `json:",omitempty"`
	ID, Kind                                  string
	X, Y                                      int
	Name, Host, Owner, State, Material, Actor string
	Durability, Progress                      int
	Created                                   int64
	Locked, Hidden, Shared, Structure         bool
}
type Scene struct {
	Exit                                          *ExteriorExit `json:",omitempty"`
	Inside                                        string        `json:",omitempty"`
	DirtParticles                                 bool          `json:",omitempty"`
	TargetDisplay                                 string        `json:",omitempty"`
	X, Y                                          int
	HasTarget, Rendezvous                         bool
	Work                                          string
	Carry                                         *Toy
	Since, Until, SpokenAt                        int64
	Goal, Partner, Session, Location, Toy, Speech string
}

func sceneOf(f Familiar) Scene {
	l := f.life()
	return Scene{Since: l.Since, Until: l.Until, SpokenAt: l.SpokenAt, Goal: l.Goal, Partner: l.Partner, Session: l.Session, Location: l.Location, Toy: l.Toy, Speech: l.Speech}
}

type Inspection struct {
	WorldPaused    bool
	Familiar       Familiar
	Life           Life
	Residence      Peer
	Performance    Performance
	Budget         ResidentBudget
	StateBytes     int
	Objects        []Toy
	LocalResidents []Resident
}

func (f Familiar) life() Life {
	l := Life{Energy: 68, Interest: 55, Affection: 50, Location: "home", Cooldown: map[string]int64{}}
	if a := f.Preferences[lifePreference]; len(a) == 1 {
		_ = json.Unmarshal([]byte(a[0]), &l)
	}
	if l.Cooldown == nil {
		l.Cooldown = map[string]int64{}
	}
	return l
}
func (f *Familiar) setLife(l Life) {
	if f.Preferences == nil {
		f.Preferences = map[string][]string{}
	}
	b, _ := json.Marshal(l)
	f.Preferences[lifePreference] = []string{string(b)}
}
func chooseActivity(f *Familiar, l *Life, act, goal, reason string, duration int64) {
	f.Schedule.Activity = act
	l.AfterApproach = ""
	l.Call = nil
	l.Since = now()
	l.Until = l.Since + duration
	f.Schedule.Next = l.Until
	l.Goal, l.Reason, l.Partner, l.Session, l.Toy = goal, reason, "", "", ""
}
func boundNeed(v int) int         { return min(100, max(0, v)) }
func (l *Life) speak(text string) { l.Speech = text; l.SpokenAt = now(); l.Turns++ }
func character(f Familiar, words ...string) bool {
	for _, w := range words {
		if strings.Contains(strings.ToLower(f.Personality), w) {
			return true
		}
	}
	return false
}
func seedOf(id string, n int64) uint32 {
	h := fnv.New32a()
	fmt.Fprintf(h, "%s/%d", id, n)
	return h.Sum32()
}
func planActivity(f *Familiar, l *Life, perf Performance, peers int, toys []Toy) {
	f.Schedule.Steps++
	switch f.Schedule.Activity {
	case "sleeping", "resting", "sleep", "sitting":
		l.Energy = boundNeed(l.Energy + 18)
	case "playing", "play", "exploring", "following":
		l.Energy = boundNeed(l.Energy - 8)
	default:
		l.Energy = boundNeed(l.Energy - 2)
	}
	choices := []string{"standing", "sitting", "thinking", "observing hardware", "seeking attention", "looking around", "resting", "exploring"}
	if len(f.Memories) > 0 {
		choices = append(choices, "recalling a memory")
	}
	if peers > 1 {
		choices = append(choices, "socialising")
	}
	if len(toys) > 0 {
		choices = append(choices, "playing", "playing")
	}
	if character(*f, "quiet", "shy", "thoughtful", "ruhig") {
		choices = append(choices, "thinking", "recalling a memory", "resting", "sitting")
	}
	if character(*f, "curious", "neugierig", "bold") {
		choices = append(choices, "exploring", "looking around", "observing hardware")
	}
	if character(*f, "play", "energet", "verspielt") {
		choices = append(choices, "playing", "running", "playing", "exploring")
	}
	n := seedOf(f.ID, f.Schedule.Steps)
	toy := toyChoice(*f, *l, toys)
	last := f.Schedule.Activity
	weighted := make([]string, 0, len(choices)*2)
	for _, c := range choices {
		if c == last || c == "playing" && toy.ID == "" {
			continue
		}
		count := 1
		switch c {
		case "exploring":
			count += taste(*f, "explore")/5 + l.Habits["explore"]/8
		case "socialising":
			count += taste(*f, "social")/5 + l.Habits["social"]/8
		case "resting":
			count += taste(*f, "rest")/5 + (100-l.Energy)/30
		case "playing":
			count += taste(*f, "toy/"+toy.Kind) / 7
		case "seeking attention":
			if l.Affection > 36 || now()-l.Cooldown["attention request"] < 600 {
				continue
			}
		}
		for range count {
			weighted = append(weighted, c)
		}
	}
	act := weighted[int(n%uint32(len(weighted)))]
	if act == "seeking attention" {
		l.Cooldown["attention request"] = now()
	}
	if act == "exploring" {
		learn(l, "explore", 1)
	}
	if f.Schedule.Activity == "settling" && l.Goal == "reach my sleeping spot" {
		act = "sleeping"
	} else if l.Energy < 27 || perf.Tier == 0 && l.Energy < 43 {
		if f.Schedule.Activity == "sleeping" {
			act = "sleeping"
		} else {
			act = "settling"
		}
	} else if f.Schedule.Activity == "sleeping" {
		act = "waking up"
	} else if f.Schedule.Activity == "waking up" {
		act = "yawning"
	} else if f.Schedule.Activity == "yawning" {
		act = "stretching"
	} else if f.Schedule.Activity == "play bow" && toy.ID != "" {
		act = "playing"
	} else if act == "playing" && l.Energy > 45 && n%3 == 0 {
		act = "play bow"
	} else if act == "looking around" && n%3 == 0 {
		act = "ear twitch"
	}
	goals := map[string]string{"standing": "watch quietly", "sitting": "enjoy a quiet spot", "looking around": "notice my surroundings", "running": "take a brisk run", "settling": "reach my sleeping spot", "sleeping": "restore energy", "resting": "take a quiet break", "exploring": "visit a new spot", "observing hardware": "listen to this host", "thinking": "consider a discovery", "playing": "spend some energy", "recalling a memory": "revisit a remembered moment", "socialising": "look for a companion", "seeking attention": "spend time with the owner", "waking up": "get ready to move", "stretching": "loosen up"}
	dur := int64(max(25, perf.TickSeconds)) + int64(n%40)
	if act == "yawning" || act == "ear twitch" || act == "play bow" {
		dur = 4
	}
	if act == "sleeping" {
		dur = max(100, dur*2)
	} else if act == "waking up" || act == "stretching" {
		dur = 6
	}
	goals["yawning"], goals["ear twitch"], goals["play bow"] = "wake up fully", "listen for a moment", "invite play"
	reason := fmt.Sprintf("My %s personality, energy %d and the things around me led me here.", f.Personality, l.Energy)
	if act == "sleeping" {
		reason = "I used energy and chose to sleep."
	}
	chooseActivity(f, l, act, goals[act], reason, dur)
	if act == "playing" && toy.ID != "" {
		l.Toy = toy.ID
		l.Goal = "play with " + toy.Kind
		learn(l, "toy/"+toy.Kind, 1)
	}
}
func availableForPair(f Familiar, kind string) bool {
	l := f.life()
	if l.Until <= now() {
		return true
	}
	if l.Session != "" {
		return false
	}
	return kind == "sleep" || !(f.Schedule.Activity == "sleeping" || f.Schedule.Activity == "resting")
}
func coordinate(f, g *Familiar, kind string) {
	a, b := f.life(), g.life()
	act := map[string]string{"greet": "greeting", "play": "playing", "chase": "playing", "tag": "playing", "explore": "exploring", "sleep": "resting", "sit": "sitting", "welcome": "arriving", "goodbye": "saying goodbye", "observe": "looking around", "share": "thinking"}[kind]
	if act == "" {
		return
	}
	settle := ""
	if kind == "sit" || kind == "sleep" {
		settle = act
		if kind == "sleep" {
			settle = "sleeping"
		}
		act = "approaching"
	}
	session := id()
	duration := int64(45)
	if kind == "welcome" || kind == "goodbye" || kind == "greet" {
		duration = 10
	}
	if settle != "" {
		duration = 18
	}
	chooseActivity(f, &a, act, "spend time with "+g.Name, "We agreed to "+kind+" together.", duration)
	chooseActivity(g, &b, act, "spend time with "+f.Name, "We agreed to "+kind+" together.", duration)
	a.AfterApproach, b.AfterApproach = settle, settle
	a.Partner, b.Partner = g.ID, f.ID
	a.Session, b.Session = session, session
	f.setLife(a)
	g.setLife(b)
}

// End a mutually agreed approach together. A lost partner cannot move a sleeper.
func finishApproach(d *Durable, f Familiar, l Life) bool {
	if l.AfterApproach == "" || l.Session == "" || f.Schedule.Activity != "approaching" {
		return false
	}
	other, ok := d.Residents[l.Partner]
	if !ok {
		return false
	}
	b := other.life()
	if b.Session != l.Session || b.Partner != f.ID || b.AfterApproach != l.AfterApproach {
		return false
	}
	settled := []Familiar{f, other}
	for i, v := range settled {
		state := v.life()
		v.Schedule.Activity = state.AfterApproach
		state.AfterApproach = ""
		state.Goal = "rest together"
		state.Reason = "We reached the end of our approach."
		state.Since = now()
		state.Until = state.Since + 90
		v.Schedule.Next = state.Until
		v.setLife(state)
		if !stateFits(d.Config, v) {
			return false
		}
		settled[i] = v
	}
	for _, v := range settled {
		d.Residents[v.ID] = v
	}
	return true
}
func (h *Host) objects() []Toy {
	var out []Toy
	h.DB.view(func(d *Durable) { out = displayObjects(d, h.ID) })
	return out
}
func (h *Host) toy(c Command) (any, error) {
	if c.Value == "list" {
		return h.objects(), nil
	}
	if c.Value == "remove" && c.Text == "" {
		return nil, errors.New("confirm removal of this virtual object")
	}
	return h.world(c)
}
func (h *Host) inspect(f Familiar) Inspection {
	s := h.Summary()
	var budget ResidentBudget
	h.DB.view(func(d *Durable) { budget = d.Config.budgetFor(f.ID) })
	raw, _ := json.Marshal(f)
	return Inspection{WorldPaused: s.WorldPaused, Familiar: f, Life: f.life(), Residence: s.Host, Performance: s.Performance, Budget: budget, StateBytes: len(raw), Objects: s.Objects, LocalResidents: s.Companions()}
}
func (h *Host) engage(c Command) (string, error) {
	if c.Value == "stroke" || c.Value == "pounce" {
		return h.touch(c)
	}
	var reply string
	e := h.DB.update(func(d *Durable) error {
		f, ok := d.Residents[c.ID]
		if !ok {
			return errAbsent
		}
		l := f.life()
		verb := c.Value
		if l.Cooldown[verb] > now() {
			return fmt.Errorf("Give %s %d seconds before doing that again.", f.Name, l.Cooldown[verb]-now())
		}
		act, goal, reason := "", "", "The owner invited me."
		switch verb {
		case "pet", "attention":
			act = "being petted"
			goal = "enjoy attention"
			l.Affection = boundNeed(l.Affection + 6)
			f.Emotion = "happy"
			reply = []string{"That spot behind my ears!", "My ears were waiting for that!", "I'll stay close a little longer."}[l.Turns%3]
			if verb == "attention" {
				act = "greeting"
				reply = "I like having you here."
			}
		case "play":
			act = "playing"
			goal = "play with the owner"
			l.Energy = boundNeed(l.Energy - 5)
			f.Emotion = "excited"
			reply = "Your turn to chase me!"
		case "toy":
			t, ok := d.Objects[c.Other]
			if !ok {
				return errors.New("place or select a toy on the resident's host first")
			}
			act = "playing"
			goal = "investigate the " + t.Kind
			l.Interest = boundNeed(l.Interest + 7)
			learn(&l, "toy/"+t.Kind, 3)
			f.Emotion = "curious"
			reply = "Let's try the " + t.Kind + "."
			if t.Kind == "cushion" {
				act = "resting"
				reply = "A soft spot for a nap."
			}
			if t.Kind == "puzzle" || t.Kind == "component" {
				act = "thinking"
			}
			if t.Kind == "treat" {
				act = "happy"
				f.Emotion = "happy"
			}
		case "call":
			if !posValid(c.X, c.Y) || len(c.Name) > 64 {
				return errors.New("choose a valid call location")
			}
			act, goal, reply = "following", "walk to the owner", "Coming over!"
			if d.HouseOccupants[f.ID] != "" {
				leaveHouse(d, f.ID)
			}
		case "follow":
			act = "following"
			goal = "approach the invited cursor"
			f.Emotion = "curious"
			reply = "Lead the way."
		case "rest":
			act = "resting"
			goal = "rest where I am"
			reply = "I'll curl up here for a while."
			f.Emotion = "calm"
		case "sleep":
			act = "sleeping"
			goal = "restore energy"
			reply = "Wake me when it's time to go."
			f.Emotion = "calm"
		case "location":
			if !contains([]string{"home", "left", "right", "corner", "next monitor"}, c.Text) {
				return errors.New("unknown desktop location")
			}
			l.Location = c.Text
			act = "settling"
			goal = "walk to my preferred spot"
			reply = "I'll settle over there."
		case "recall":
			act = "recalling a memory"
			goal = "recall a private discovery"
			reply = lastMemory(f)
		case "mood":
			reply = fmt.Sprintf("I feel %s. My energy is %d out of 100.", f.Emotion, l.Energy)
		case "activity":
			reply = fmt.Sprintf("I'm %s. %s", f.Schedule.Activity, l.Reason)
		default:
			return errors.New("unknown interaction")
		}
		if act != "" {
			interruptWork(d, f.ID)
			if l.Partner != "" {
				releasePartner(d, f.ID, l.Partner, l.Session)
			}
			chooseActivity(&f, &l, act, goal, reason, 35)
			if verb == "call" {
				l.Call = &ExteriorExit{X: c.X, Y: c.Y, Display: c.Name}
			}
			if verb == "toy" {
				l.Toy = c.Other
				d.Objects[c.Other] = toyUsed(d.Objects[c.Other])
			}
			if verb == "sleep" || verb == "rest" {
				l.Until = now() + 120
				f.Schedule.Next = l.Until
			}
			f.remember(verb, goal, "", "private")
		}
		if verb != "activity" && verb != "mood" {
			l.Cooldown[verb] = now() + 3
		}
		if resting := verb == "sleep" || verb == "rest"; resting {
			if p, ok := preferredRest(d, f); ok {
				chooseActivity(&f, &l, "settling", "reach my sleeping spot", "I am heading to a comfortable spot.", 16)
				l.Toy = p.ID
			}
		}
		if f.mind().Language == "de" {
			reply = germanInteraction(verb, f, l, reply)
		}
		if f.mind().Speech != "disabled" {
			l.speak(reply)
		}
		f.setLife(l)
		if !fitRoutine(d.Config, d.Residents[f.ID], &f) {
			return errors.New("interaction exceeds the familiar's state quota")
		}
		d.Residents[f.ID] = f
		return nil
	})
	return reply, e
}
func releasePartner(d *Durable, id, other, session string) {
	f, ok := d.Residents[other]
	if !ok {
		return
	}
	l := f.life()
	if l.Partner == id && l.Session == session {
		l.Partner = ""
		l.Session = ""
		f.setLife(l)
		d.Residents[other] = f
	}
}
func lastMemory(f Familiar) string {
	for i := len(f.Memories) - 1; i >= 0; i-- {
		m := f.Memories[i]
		if m.Kind == "discovery" || m.Kind == "shared-discovery" {
			return m.Text
		}
	}
	if len(f.Memories) > 0 {
		return f.Memories[len(f.Memories)-1].Text
	}
	return "I'm ready for my first discovery."
}
func (h *Host) offline(f Familiar, msg string) string {
	if f.mind().Language == "de" {
		return h.offlineGerman(f, msg)
	}
	l := f.life()
	q := strings.ToLower(msg)
	if answer := h.offlineWorld(f, q, false); answer != "" {
		return answer
	}
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(q, w) {
				return true
			}
		}
		return false
	}
	s := h.Summary()
	switch {
	case has("remember", "memory", "erinner", "discover", "entdeckt"):
		if found := recall(f, msg, 48); found != "" {
			return "I remember " + found
		}
		return lastMemory(f)
	case has("tired", "feel", "müde", "fühl"):
		return fmt.Sprintf("I feel %s. My energy is %d/100 after %s.", f.Emotion, l.Energy, f.Schedule.Activity)
	case has("doing", "activity", "machst", "warum"):
		return fmt.Sprintf("I'm %s on %s. %s", f.Schedule.Activity, s.Host.Name, l.Reason)
	case has("friend", "freund", "who"):
		best := -1
		name := ""
		for _, r := range s.Residents {
			if n, ok := f.Relationships[r.ID]; ok && n > best {
				best = n
				name = r.Name
			}
		}
		if name != "" {
			return "I've been spending time with " + name + "."
		}
		for i := len(f.Memories) - 1; i >= 0; i-- {
			if f.Memories[i].Other != "" && f.Memories[i].Kind == "play" {
				return f.Memories[i].Text
			}
		}
		return "I'd like to meet another familiar."
	case has("where", "wohin", "travel", "reise", "pt35"):
		if len(f.History) > 0 {
			return fmt.Sprintf("I've made %d journeys. I remember arriving here after %s.", len(f.History), f.History[len(f.History)-1].Reason)
		}
		return "I like exploring from " + s.Host.Name + "."
	case has("hardware", "computer", "device"):
		return fmt.Sprintf("I can see %d CPU cores here on %s.", s.Hardware.Cores, s.Host.Name)
	case has("play", "spiel"):
		if l.Energy < 30 {
			return "A little rest first, then I'd love to play."
		}
		return "Yes! Offer me a ball or invite another wolf."
	}
	if v := recall(f, msg, s.Performance.MemoryWindow); v != "" {
		return "I remember: " + v
	}
	if l.SpokenAt > 0 && now()-l.SpokenAt < 180 && l.Turns%3 == 1 {
		return "I'm still thinking about our last interaction. " + l.Speech
	}
	return []string{"I've been " + f.Schedule.Activity + " on " + s.Host.Name + ".", "I feel " + f.Emotion + " here. What have you discovered?", "My " + f.Personality + " side wants to explore with you."}[l.Turns%3]
}
