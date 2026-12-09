package familiar

import (
	"errors"
	"sort"
)

type FetchGame struct {
	ID, Ball, Mode        string
	Residents             []string
	Turn, Round, Receiver int
	FlightTicks           int
	Ends                  int64
}

func startFetch(d *Durable, c Command, host string) (FetchGame, error) {
	worldInit(d)
	var game FetchGame
	ball := d.Objects[c.Other].normal(host)
	mode := c.Name
	if mode == "" {
		mode = "fetch"
	}
	if !contains([]string{"fetch", "pass", "investigate", "puzzle", "chase"}, mode) {
		return game, errors.New("unknown shared game")
	}
	if (mode == "fetch" || mode == "chase") && ball.Kind != "ball" || mode == "puzzle" && ball.Kind != "puzzle" {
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
		_, display := residentLocation(d, id)
		if !ok || busy || (display != "" && ball.Display != "" && display != ball.Display) || l.Energy < 28 || l.Session != "" && l.Until > now() || contains([]string{"sleeping", "resting"}, f.Schedule.Activity) {
			return game, errors.New("a participant is busy or needs rest")
		}
	}
	game = FetchGame{ID: id(), Ball: ball.ID, Mode: mode, Residents: residents, Ends: now() + 130}
	if e := launchFetch(d, game, ball); e != nil {
		return FetchGame{}, e
	}
	for _, fid := range residents {
		leaveHouse(d, fid)
	}
	if d.Fetch == nil {
		d.Fetch = map[string]FetchGame{}
	}
	d.Fetch[game.ID] = game
	return game, nil
}
func launchFetch(d *Durable, g FetchGame, t Toy) error {
	players := make([]Familiar, 0, len(g.Residents))
	runner := g.Residents[g.Turn]
	for _, fid := range g.Residents {
		f := d.Residents[fid]
		l := f.life()
		chooseActivity(&f, &l, "looking around", "watch "+t.Name, "We agreed to play together.", 5)
		l.Session, l.Toy = g.ID, t.ID
		if fid == runner {
			f.Schedule.Activity, l.Goal = "collecting", "approach "+t.Name
		}
		f.setLife(l)
		if !fitRoutine(d.Config, d.Residents[fid], &f) {
			return errors.New("fetch state exceeds resident quota")
		}
		players = append(players, f)
	}
	for _, f := range players {
		d.Residents[f.ID] = f
	}
	at, _ := residentLocation(d, runner)
	t.State, t.Actor = "reserved", runner
	d.Objects[t.ID] = t
	d.Work[runner] = Work{Object: t.ID, Kind: "fetch", Project: g.ID, Phase: "approach", X: at[0], Y: at[1], ToX: t.X, ToY: t.Y}
	return nil
}
func stopFetch(d *Durable, g FetchGame, finished bool) {
	delete(d.Fetch, g.ID)
	if finished {
		d.Cycle.FinishedGames++
	}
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
			if f.Relationships == nil {
				f.Relationships = map[string]int{}
			}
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
		if fitRoutine(d.Config, d.Residents[fid], &f) {
			d.Residents[fid] = f
		}
	}
}
func cancelFetch(d *Durable, fid string) {
	for _, g := range d.Fetch {
		if fid == "" || contains(g.Residents, fid) {
			stopFetch(d, g, false)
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
		if !ok || v.life().Session != g.ID || contains([]string{"sleeping", "resting"}, v.Schedule.Activity) || d.HouseOccupants[fid] != "" {
			stopFetch(d, g, false)
			*f = d.Residents[f.ID]
			*l = f.life()
			return true
		}
	}
	if f.ID != runner {
		if ball.Flight != nil && (f.ID == g.Residents[g.Receiver] || g.Mode == "chase") {
			at, _ := residentLocation(d, f.ID)
			at[0], _ = approach(at[0], ball.Flight.To[0])
			at[1], _ = approach(at[1], ball.Flight.To[1])
			d.Positions[f.ID] = at
			f.Schedule.Activity, l.Goal = "playing", "run toward "+ball.Name
		}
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
		g.Receiver = (g.Turn + 1) % len(g.Residents)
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
		g.Receiver = (g.Turn + 1 + g.Round%(len(g.Residents)-1)) % len(g.Residents)
		g.FlightTicks = 0
		goal, _ := residentLocation(d, g.Residents[g.Receiver])
		roll := g.Round%3 == 2 || g.Mode == "chase"
		if g.Round%3 == 1 || g.Mode == "chase" {
			if goal[0] < 500 {
				goal[0] += 300
			} else {
				goal[0] -= 300
			}
			goal[1] = min(930, max(525, goal[1]-85))
		}
		w.Phase = "flight"
		d.Work[f.ID] = w
		ball = toyUsed(ball)
		ball.State = "flying"
		ball.Flight = &BallFlight{From: [2]int{ball.X, ball.Y}, To: goal, Starts: now(), Ends: now() + 5, Roll: roll}
		d.Objects[ball.ID], d.Fetch[g.ID] = ball, g
		f.Schedule.Activity, l.Goal = "playing", "throw "+ball.Name+" to my companion"
		return true
	}
	if ball.Flight != nil {
		g.FlightTicks++
		if now() < ball.Flight.Ends && g.FlightTicks < 2 {
			d.Fetch[g.ID] = g
			return true
		}
		ball.X, ball.Y = ball.Flight.To[0], ball.Flight.To[1]
		at, _ := residentLocation(d, g.Residents[g.Receiver])
		if nearby(at, ball.Flight.To, 38) {
			d.Cycle.CaughtThrows++
			f.Schedule.Activity, l.Goal = "playing", "cheer for the catch"
		} else {
			d.Cycle.MissedThrows++
		}
		ball.Flight = nil
	}
	delete(d.Work, f.ID)
	g.Round++
	ball.Actor, ball.State = "", "available"
	d.Objects[ball.ID] = ball
	rounds := 2 * len(g.Residents)
	if g.Mode == "investigate" || g.Mode == "puzzle" {
		rounds = len(g.Residents)
		g.Receiver = (g.Turn + 1) % len(g.Residents)
	}
	if g.Round >= rounds {
		stopFetch(d, g, true)
		*f = d.Residents[f.ID]
		*l = f.life()
		return true
	}
	g.Turn = g.Receiver
	d.Fetch[g.ID] = g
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
		if !fitRoutine(d.Config, d.Residents[fid], &f) {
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
