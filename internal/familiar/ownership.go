package familiar

import (
	"sort"
	"strings"
)

func ownershipLabel(d *Durable, owner string, helpers []string, shared bool) string {
	var names []string
	if f, ok := d.Residents[owner]; ok {
		names = append(names, f.Name)
	}
	if shared {
		var others []string
		for _, id := range helpers {
			if f, ok := d.Residents[id]; ok && id != owner {
				others = append(others, f.Name)
			}
		}
		sort.Strings(others)
		names = append(names, others...)
	}
	return strings.Join(names, " · ")
}
