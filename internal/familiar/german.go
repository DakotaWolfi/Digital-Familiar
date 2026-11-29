package familiar

import (
	"fmt"
	"strings"

	"collar.pet/familiar/internal/locale"
)

func german(key string) string { return locale.Text("de", key) }

func (h *Host) offlineGerman(f Familiar, msg string) string {
	l, q := f.life(), strings.ToLower(msg)
	if answer := h.offlineWorld(f, q, true); answer != "" {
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
	case has("erinner", "entdeck", "remember", "memory"):
		if m := recall(f, msg, 48); m != "" {
			return "Ich erinnere mich daran: " + m
		}
		if len(f.Memories) > 0 {
			return "Meine letzte Erinnerung: " + f.Memories[len(f.Memories)-1].Text
		}
		return "Wir können noch viele Erinnerungen sammeln."
	case has("müde", "fühl", "tired", "feel"):
		return fmt.Sprintf("Ich bin %s und habe %d von 100 Energiepunkten.", german(f.Emotion), l.Energy)
	case has("machst", "tust", "warum", "doing", "activity"):
		return "Meine aktuelle Aktivität: " + german(f.Schedule.Activity) + ". Ich bin auf " + s.Host.Name + "."
	case has("freund", "friend"):
		for _, p := range s.Residents {
			if f.Relationships[p.ID] > 0 {
				return "Ich verbringe gern Zeit mit " + p.Name + "."
			}
		}
		return "Ich würde gern andere Gefährten kennenlernen."
	case has("wohin", "reise", "pt35", "travel"):
		return fmt.Sprintf("Ich bin gerade auf %s und habe schon %d Reisen erlebt.", s.Host.Name, len(f.History))
	case has("hardware", "computer", "gerät"):
		return fmt.Sprintf("Auf %s sehe ich %d CPU-Kerne.", s.Host.Name, s.Hardware.Cores)
	case has("spiel", "play"):
		if l.Energy < 30 {
			return "Erst eine kurze Pause, dann spiele ich gern."
		}
		return "Gerne! Holst du einen Ball oder einen anderen Gefährten?"
	}
	return []string{"Ich bin gerade auf " + s.Host.Name + ". Was gibt es Neues?", "Ich bin " + german(f.Emotion) + ". Hast du etwas entdeckt?", "Wollen wir zusammen etwas erkunden?"}[l.Turns%3]
}

func germanInteraction(verb string, f Familiar, l Life, prior string) string {
	switch verb {
	case "activity":
		return "Meine aktuelle Aktivität: " + german(f.Schedule.Activity) + "."
	case "mood":
		return fmt.Sprintf("Ich bin %s und habe %d von 100 Energiepunkten.", german(f.Emotion), l.Energy)
	case "recall":
		return "Das fällt mir dazu ein: " + prior
	case "pet":
		return []string{"Genau da, hinter den Ohren!", "Meine Ohren haben sich schon darauf gefreut!", "Ich bleibe noch einen Moment bei dir."}[l.Turns%3]
	case "call":
		return "Ich komme zu dir!"
	case "toy":
		return "Das probiere ich gern aus!"
	}
	phrases := map[string]string{"pet": "Genau da, hinter den Ohren!", "attention": "Schön, dass du da bist.", "play": "Jetzt darfst du mich jagen!", "follow": "Geh voraus.", "rest": "Ich mache es mir gemütlich.", "sleep": "Weck mich, wenn es Zeit ist.", "location": "Ich mache es mir dort bequem."}
	if line := phrases[verb]; line != "" {
		return line
	}
	return prior
}
