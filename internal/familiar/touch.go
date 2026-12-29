package familiar

// Direct, physical interactions from the desktop. They colour the current
// activity instead of replacing it, so a stroke never interrupts work or sleep.
func (h *Host) touch(c Command) (string, error) {
	reply := ""
	err := h.DB.update(func(d *Durable) error {
		f, ok := d.Residents[c.ID]
		if !ok {
			return errAbsent
		}
		l := f.life()
		if l.Cooldown[c.Value] > now() {
			return nil
		}
		l.Cooldown[c.Value] = now() + 5
		en, de := "", ""
		switch c.Value {
		case "stroke":
			l.Affection = boundNeed(l.Affection + 2)
			f.Emotion = "happy"
			lines := [][2]string{{"Mmm… right there.", "Mmm … genau da."}, {"Don't stop!", "Nicht aufhören!"}, {"*happy rumble*", "*zufriedenes Brummen*"}}
			if asleep(f) {
				lines = [][2]string{{"*sleepy sigh*", "*schläfriges Seufzen*"}}
			}
			line := lines[l.Turns%uint64(len(lines))]
			en, de = line[0], line[1]
			touchMemory(&f, &l, "pet", "Enjoyed being stroked.")
		case "pounce":
			l.Interest = boundNeed(l.Interest + 6)
			l.Energy = boundNeed(l.Energy - 2)
			f.Emotion = "excited"
			en, de = "Got it!", "Erwischt!"
			touchMemory(&f, &l, "play", "Caught the cursor.")
		}
		if l.Cooldown["touch speech"] <= now() && f.mind().Speech != "disabled" {
			l.Cooldown["touch speech"] = now() + 25
			reply = en
			if f.mind().Language == "de" {
				reply = de
			}
			l.speak(reply)
		}
		f.setLife(l)
		if !fitRoutine(d.Config, d.Residents[f.ID], &f) {
			return nil
		}
		d.Residents[f.ID] = f
		return nil
	})
	return reply, err
}

func asleep(f Familiar) bool { return f.Schedule.Activity == "sleeping" || f.Schedule.Activity == "sleep" }

func touchMemory(f *Familiar, l *Life, kind, text string) {
	if l.Cooldown["touch memory"] <= now() {
		l.Cooldown["touch memory"] = now() + 900
		f.remember(kind, text, "", "private")
	}
}

// Being carried by the scruff is tolerated, not enjoyed.
func resentScruff(f *Familiar, l *Life) {
	if l.Cooldown["scruff"] > now() {
		return
	}
	l.Cooldown["scruff"] = now() + 20
	l.Affection = boundNeed(l.Affection - 1)
	f.Emotion = "grumpy"
	sayEvent(f, l, "Hmph. Paws on the ground, please.", "Hmpf. Pfoten bitte auf dem Boden lassen.", true)
}
