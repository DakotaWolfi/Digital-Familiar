package familiar

import "errors"

type BallFlight struct {
	From, To     [2]int
	Starts, Ends int64
	Roll         bool
}

func (f BallFlight) Position(at float64) (int, int) {
	if f.Ends <= f.Starts {
		return f.To[0], f.To[1]
	}
	r := min(1.0, max(0.0, (at-float64(f.Starts))/float64(f.Ends-f.Starts)))
	x := float64(f.From[0]) + r*float64(f.To[0]-f.From[0])
	y := float64(f.From[1]) + r*float64(f.To[1]-f.From[1])
	height := 155.0
	if f.Roll {
		height = 12
	}
	return int(x), max(40, int(y-4*r*(1-r)*height))
}

func canJoinFetch(d *Durable, fid string, t Toy) bool {
	f, ok := d.Residents[fid]
	if !ok || d.Work[fid].Kind != "" {
		return false
	}
	l := f.life()
	_, display := residentLocation(d, fid)
	return l.Energy >= 28 && l.Session == "" && !contains([]string{"sleeping", "resting"}, f.Schedule.Activity) && (display == "" || t.Display == "" || display == t.Display)
}

func modifyFetch(d *Durable, c Command) error {
	g, ok := d.Fetch[c.Other]
	if !ok {
		return errors.New("shared game has ended")
	}
	ball := d.Objects[g.Ball]
	if c.Value == "fetch-join" {
		if contains(g.Residents, c.ID) || len(g.Residents) >= 4 || !canJoinFetch(d, c.ID, ball) {
			return errors.New("this familiar cannot join the game")
		}
		leaveHouse(d, c.ID)
		f := d.Residents[c.ID]
		l := f.life()
		chooseActivity(&f, &l, "looking around", "watch "+ball.Name, "We agreed to play together.", 5)
		l.Session, l.Toy = g.ID, ball.ID
		f.setLife(l)
		if !fitRoutine(d.Config, d.Residents[c.ID], &f) {
			return errors.New("fetch state exceeds resident quota")
		}
		d.Residents[c.ID] = f
		g.Residents = append(append([]string{}, g.Residents...), c.ID)
		d.Fetch[g.ID] = g
		return nil
	}
	if !contains(g.Residents, c.ID) {
		return errors.New("this familiar is not part of the game")
	}
	stopFetch(d, g, false)
	remaining := []string{}
	for _, fid := range g.Residents {
		if fid != c.ID {
			remaining = append(remaining, fid)
		}
	}
	if len(remaining) < 2 {
		return nil
	}
	g.Residents, g.Turn, g.Receiver = remaining, 0, 0
	d.Fetch[g.ID] = g
	return launchFetch(d, g, d.Objects[g.Ball])
}
