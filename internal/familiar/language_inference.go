package familiar

import (
	"strings"
	"time"
	"unicode"
)

func speechInstruction(lang string) string {
	if lang == "de" {
		return "Antworte ausschliesslich auf Deutsch, sofern der Benutzer nicht ausdrücklich eine andere Sprache verlangt. Bleibe in der Rolle des Familiars und berücksichtige deine Persönlichkeit, Erinnerungen, Beziehungen und aktuelle Tätigkeit."
	}
	return "Reply only in English unless the owner explicitly requests another language. Stay in character and consider your personality, memories, relationships and current activity."
}

func languageMismatch(text, lang, prompt string) bool {
	want := strings.ToLower(prompt)
	for _, phrase := range []string{"in english", "auf englisch", "auf deutsch", "in german", "en français", "auf französisch", "in french", "in spanish", "auf spanisch"} {
		if strings.Contains(want, phrase) {
			return false
		}
	}
	en, de := 0, 0
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		switch word {
		case "the", "and", "you", "your", "have", "with", "here", "would", "what", "hello", "found", "this", "are", "from", "was", "today":
			en++
		case "der", "die", "das", "und", "ich", "du", "mit", "einen", "habe", "dein", "hier", "hallo", "hast", "dich", "bin", "heute", "ist", "nicht":
			de++
		}
	}
	return lang == "de" && en >= 2 && en > de*2 || lang == "en" && de >= 2 && de > en*2
}

type InferenceDiagnostic struct {
	Provider, Model, Language, Route, Mode, LastFailure, Prompt string
	ContextBytes, ReplyTokens                                   int
	LatencyMS                                                   int64
	LastSuccess                                                 time.Time
}

func (h *Host) diagnostic(f Familiar) InferenceDiagnostic {
	c, m := h.hostConfig().Model, f.mind()
	out := InferenceDiagnostic{Provider: c.Engine, Model: c.Model, Language: m.Language, Route: "local", ContextBytes: c.ContextBytes, ReplyTokens: c.ReplyTokens, Prompt: speechInstruction(m.Language)}
	if out.ContextBytes == 0 {
		out.ContextBytes = 4096
	}
	if out.ReplyTokens == 0 {
		out.ReplyTokens = 96
	}
	if m.Model != "" {
		out.Model = m.Model
	}
	if m.Inference == "off" {
		out.Route = "offline"
	}
	if f.RemoteInference != "" && f.RemoteInference != h.ID && m.Inference != "local" && m.Inference != "off" {
		out.Route = "trusted peer"
	}
	if saved, ok := h.inferenceStats.Load(f.ID); ok {
		v := saved.(InferenceDiagnostic)
		out.LastFailure, out.LastSuccess, out.Mode, out.LatencyMS = v.LastFailure, v.LastSuccess, v.Mode, v.LatencyMS
		if strings.HasPrefix(v.Mode, "remote ") {
			out.Provider, out.Model = v.Provider, v.Model
		}
	}
	return out
}
