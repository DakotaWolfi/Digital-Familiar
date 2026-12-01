package familiar

import (
	"errors"
	"sort"
)

type FetchGame struct {
	ID, Ball, Mode string
	Residents      []string
	Turn, Round    int
	Ends           int64
}

func startFetch(d *Durable, c Command, host string) (FetchGame, error) {
	worldInit(d)
	var game FetchGame
	ball := d.Objects[c.Other].normal(host)
	mode := c.Name
	if mode == "" {
		mode = "fetch"
	}
	if !contains([]string{"fetch", "pass", "investigate", "puzzle"}, mode) {
		return game, errors.New("unknown shared game")
	}
	if mode == "fetch" && ball.Kind != "ball" || mode == "puzzle" && ball.Kind != "puzzle" {
		return game, errors.New("select the right object for this game")
	}
	if ball.ID == "" || ball.Hidden || ball.Locked || ball.State != "available" || ball.Actor != "" || ball.SupplyFor != "" || ball.ReservedFor != "" || (ball.Owner != "" && ball.Owner != c.ID && !ball.Shared) {
		return game, errors.New("choose an available game object")
	}
	if worldSettings(d).Paused || worldSettings(d).Carry == 0 {
		return game, errors.New("fetch is unavailable in this world")
	}
	residents := []string{c.ID}
	for _, id := range c.Hosts {
		if !contains(residents, id) {
			residents = append(residents, id)
		}
	}
	if len(residents) < 2 || len(residents) > 4 {
		return game, errors.New("choose two to four local players")
	}
	for _, id := range residents {
		f, ok := d.Residents[id]
		_, busy := d.Work[id]
		l := f.life()
		if !ok || busy || l.Energy < 28 || l.Session != "" && l.Until > now() || contains([]string{"sleeping", "resting"}, f.Schedule.Activity) {
			return game, errors.New("a participant is busy or needs rest")
		}
	}
	for _, fid := range residents {
		leaveHouse(d, fid)
	}
	game = FetchGame{ID: id(), Ball: ball.ID, Mode: mode, Residents: residents, Ends: now() + 130}
	if d.Fetch == nil {
		d.Fetch = map[string]FetchGame{}
	}
	d.Fetch[game.ID] = game
	if e := launchFetch(d, game, ball); e != nil {
		return FetchGame{}, e
	}
	return game, nil
}
func launchFetch(d *Durable, g FetchGame, t Toy) error {
	for _, fid := range g.Residents {
		f := d.Residents[fid]
		l := f.life()
		chooseActivity(&f, &l, "looking around", "watch "+t.Name, "We agreed to play together.", 5)
		l.Session, l.Toy = g.ID, t.ID
		if fid == g.Residents[g.Turn] {
			start := d.Positions[fid]
			t.State, t.Actor = "reserved", fid
			d.Objects[t.ID] = t
			d.Work[fid] = Work{Object: t.ID, Kind: "fetch", Project: g.ID, Phase: "approach", X: start[0], Y: start[1], ToX: t.X, ToY: t.Y}
			f.Schedule.Activity, l.Goal = "collecting", "approach "+t.Name
		}
		f.setLife(l)
		if !stateFits(d.Config, f) {
			return errors.New("fetch state exceeds resident quota")
		}
		d.Residents[fid] = f
	}
	return nil
}
func stopFetch(d *Durable, g FetchGame, finished bool) {
	delete(d.Fetch, g.ID)
	for _, fid := range g.Residents {
		if w, ok := d.Work[fid]; ok && w.Kind == "fetch" && w.Project == g.ID {
			interruptWork(d, fid)
		}
		f, ok := d.Residents[fid]
		if !ok {
			continue
		}
		l := f.life()
		if l.Session != g.ID {
			continue
		}
		chooseActivity(&f, &l, "resting", "take a break from play", "We finished playing together.", 20)
		if finished {
			for _, other := range g.Residents {
				if other != fid {
					f.Relationships[other] = min(100, f.Relationships[other]+1)
				}
			}
			if g.Mode == "fetch" {
				f.remember("fetch", "Played fetch together.", g.Ball, "private")
			} else {
				f.remember("game", "Played together: "+g.Mode+".", g.Ball, "private")
			}
			sayEvent(&f, &l, "Good game!", "Das war ein gutes Spiel!", false)
		}
		f.setLife(l)
		if stateFits(d.Config, f) {
			d.Residents[fid] = f
		}
	}
}
func fetchTick(d *Durable, f *Familiar, l *Life, host string) bool {
	g, ok := d.Fetch[l.Session]
	if !ok {
		return false
	}
	ball, there := d.Objects[g.Ball]
	runner := g.Residents[g.Turn]
	w, active := d.Work[runner]
	if !there || !active || w.Object != ball.ID || ball.Actor != runner || now() >= g.Ends {
		stopFetch(d, g, false)
		*f = d.Residents[f.ID]
		*l = f.life()
		return true
	}
	for _, fid := range g.Residents {
		v, ok := d.Residents[fid]
		if !ok || v.life().Session != g.ID {
			stopFetch(d, g, false)
			*f = d.Residents[f.ID]
			*l = f.life()
			return true
		}
	}
	if f.ID != runner {
		f.Schedule.Next = now() + 3
		return true
	}
	var x, y bool
	if w.Phase == "approach" {
		w.ToX, w.ToY = ball.X, ball.Y
	}
	w.X, x = approach(w.X, w.ToX)
	w.Y, y = approach(w.Y, w.ToY)
	d.Positions[f.ID] = [2]int{w.X, w.Y}
	d.Work[f.ID] = w
	f.Schedule.Next = now() + 3
	if w.Phase == "return" {
		ball.X, ball.Y = w.X, w.Y
		d.Objects[ball.ID] = ball
	}
	if !x || !y {
		return true
	}
	if w.Phase == "approach" && (g.Mode == "investigate" || g.Mode == "puzzle") {
		w.Phase = "study"
		d.Work[f.ID] = w
		f.Schedule.Activity, l.Goal = "thinking", "inspect "+ball.Name
		f.Schedule.Next = now() + 6
		return true
	}
	if w.Phase == "approach" {
		w.Phase = "return"
		goal := d.Positions[g.Residents[(g.Turn+1)%len(g.Residents)]]
		if goal == [2]int{} {
			goal = [2]int{500, 800}
		}
		w.ToX, w.ToY = goal[0], goal[1]
		d.Work[f.ID] = w
		ball.State = "carried"
		d.Objects[ball.ID] = ball
		f.Schedule.Activity, l.Goal = "carrying", "pass "+ball.Name+" to my companion"
		return true
	}
	delete(d.Work, f.ID)
	g.Round++
	ball.Actor, ball.State = "", "available"
	d.Objects[ball.ID] = ball
	rounds := 2 * len(g.Residents)
	if g.Mode == "investigate" || g.Mode == "puzzle" {
		rounds = len(g.Residents)
	}
	if g.Round >= rounds {
		stopFetch(d, g, true)
		*f = d.Residents[f.ID]
		*l = f.life()
		return true
	}
	g.Turn = (g.Turn + 1) % len(g.Residents)
	d.Fetch[g.ID] = g
	roll := seedOf(g.ID, int64(g.Round))
	if g.Mode == "fetch" {
		ball.X, ball.Y = 220+int(roll%560), 560+int(roll/700%290)
	}
	d.Objects[ball.ID] = ball
	f.setLife(*l)
	d.Residents[f.ID] = *f
	if e := launchFetch(d, g, ball); e != nil {
		stopFetch(d, g, false)
	}
	*f = d.Residents[f.ID]
	*l = f.life()
	return true
}

func socialSpeech(d *Durable, c Command) ([]ConversationLine, error) {
	a, ok := d.Residents[c.ID]
	b, okB := d.Residents[c.Other]
	if !ok || !okB || a.ID == b.ID {
		return nil, errors.New("select a second local familiar")
	}
	if a.life().Cooldown["conversation"] > now() || b.life().Cooldown["conversation"] > now() {
		return nil, errors.New("the familiars are taking a break from conversation")
	}
	if a.Schedule.Activity == "sleeping" || b.Schedule.Activity == "sleeping" {
		return nil, errors.New("let the sleeping familiar rest")
	}
	for _, id := range []string{a.ID, b.ID} {
		if _, busy := d.Work[id]; busy {
			return nil, errors.New("a familiar is busy")
		}
	}
	topic := ""
	var names []string
	for _, p := range d.Projects {
		if p.Shared || contains(p.Helpers, a.ID) && p.Owner == b.ID || contains(p.Helpers, b.ID) && p.Owner == a.ID {
			names = append(names, p.Name)
		}
	}
	sort.Strings(names)
	if len(names) > 0 {
		topic = names[0]
	}
	if e := eventPair(d, a.ID, b.ID, "greet", ""); e != nil {
		return nil, e
	}
	var lines []ConversationLine
	residents := []string{a.ID, b.ID}
	english := []string{"Nice to see you!", "Hello! Shall we explore later?", "I'd like that. See you soon!"}
	deutsch := []string{"Schön, dich zu sehen!", "Hallo! Wollen wir später etwas erkunden?", "Sehr gern. Bis später!"}
	for turn := 0; turn < 3; turn++ {
		f := d.Residents[residents[turn%2]]
		line := english[turn]
		m := f.mind()
		if m.Language == "de" {
			line = deutsch[turn]
		}
		if topic != "" && turn == 1 {
			line = "Let's visit " + topic + " later."
			if m.Language == "de" {
				line = "Lass uns später dorthin gehen: " + german(topic) + "."
			}
		}
		lines = append(lines, ConversationLine{f.Name, line, now() + int64(turn*3)})
	}
	session := DialogueSession{Participants: residents, Lines: lines, Until: now() + 18}
	if d.Dialogue == nil {
		d.Dialogue = map[string]DialogueSession{}
	}
	sessionID := id()
	session.Turn = 1
	d.Dialogue[sessionID] = session
	for i, fid := range residents {
		f := d.Residents[fid]
		l, m := f.life(), f.mind()
		l.Cooldown["conversation"] = now() + 90
		l.Session, l.Partner = sessionID, residents[1-i]
		f.Schedule.Next = now() + 1
		if i == 0 {
			sayEvent(&f, &l, lines[0].Text, lines[0].Text, true)
		}
		f.setLife(l)
		f.remember("conversation", "Chatted with "+d.Residents[residents[1-i]].Name+".", residents[1-i], "private")
		if m.History {
			m.Recent = append(m.Recent, lines...)
			m.Recent = m.Recent[max(0, len(m.Recent)-16):]
			f.setMind(m)
		}
		if !stateFits(d.Config, f) {
			return nil, errors.New("conversation exceeds resident quota")
		}
		d.Residents[fid] = f
	}
	return lines, nil
}

type DialogueSession struct {
	Participants []string
	Lines        []ConversationLine
	Until        int64
	Turn         int
}

func dialogueTick(d *Durable, f *Familiar, l *Life) bool {
	q, ok := d.Dialogue[l.Session]
	if !ok {
		return false
	}
	valid := q.Turn < len(q.Lines) && now() < q.Until
	for _, id := range q.Participants {
		v, ok := d.Residents[id]
		if !ok || v.life().Session != l.Session {
			valid = false
		}
	}
	if !valid {
		delete(d.Dialogue, l.Session)
		l.Session, l.Partner = "", ""
		return false
	}
	line := q.Lines[q.Turn]
	if f.ID == q.Participants[q.Turn%len(q.Participants)] && now() >= line.At {
		m := f.mind()
		if m.Speech == "always" || m.Speech == "important" {
			l.speak(line.Text)
		}
		q.Turn++
		d.Dialogue[l.Session] = q
	}
	f.Schedule.Next = now() + 2
	return true
}
func cancelDialogue(d *Durable, fid string) {
	for id, session := range d.Dialogue {
		if contains(session.Participants, fid) {
			delete(d.Dialogue, id)
		}
	}
}
