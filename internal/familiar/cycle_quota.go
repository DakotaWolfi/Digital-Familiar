package familiar

import "encoding/json"

// Compact only repeated private system observations, keeping their meaning,
// relationship, initial occurrence, most recent occurrence and total count.
func compactRoutineMemories(f *Familiar) {
	type key struct{ kind, text, other string }
	seen := map[key]int{}
	memories := make([]Memory, 0, len(f.Memories))
	for _, m := range f.Memories {
		switch m.Kind {
		case "greet", "play", "chase", "tag", "sit", "explore", "sleep", "pet", "rest", "toy", "fetch", "game", "conversation", "visit", "house maintenance":
			if m.Visibility == "private" {
				k := key{m.Kind, m.Text, m.Other}
				if i, ok := seen[k]; ok {
					memories[i].Repeated = min(1_000_000_000, max(1, memories[i].Repeated)+max(1, m.Repeated))
					memories[i].LastAt = max(memories[i].LastAt, max(m.At, m.LastAt))
					continue
				}
				seen[k] = len(memories)
			}
		}
		memories = append(memories, m)
	}
	f.Memories = memories
}

// Local simulation gets bounded working space above its admission quota. It
// cannot add memories into that space. Travel and inventory admission use the
// normal strict state check.
func fitRoutine(c Config, before Familiar, after *Familiar) bool {
	limit := c.budgetFor(after.ID).StateKiB * 1024
	b, err := json.Marshal(after)
	if err != nil {
		return false
	}
	if len(b) < 3*limit/4 {
		return true
	}
	compactRoutineMemories(after)
	if stateFits(c, *after) {
		return true
	}
	old, err := json.Marshal(before)
	if err != nil {
		return false
	}
	// Keep the previous history when the proposed change would overrun quota.
	after.Memories = before.Memories
	compactRoutineMemories(after)
	b, err = json.Marshal(after)
	return err == nil && len(b) <= max(limit+2048, len(old))
}
