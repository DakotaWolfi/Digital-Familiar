package familiar

import (
	"encoding/hex"
	"slices"
	"strings"
)

// Species contains the stable identifiers saved in familiar mind settings.
var Species = [...]string{"wolf", "fox", "cat", "dragon", "sabertooth", "snow-leopard", "panther", "cheetah", "dog"}

func validSpecies(kind string) bool { return contains(Species[:], kind) }

var travelCollarStyles = [...]string{"classic", "studded", "cyber", "fabric"}
var travelCollarTags = [...]string{"none", "heart", "circle", "diamond"}

func (p guestAppearance) portalProjection() guestAppearance {
	index := slices.Index(Species[:], p.Species)
	if index < 0 {
		p.Collar = nil
		return p
	}
	fallback := travelSpeciesFallback(p.Species)
	if p.Collar == nil && fallback == p.Species {
		return p
	}
	// V1 portals validate four species IDs, but round-trip a public label
	// of up to 96 bytes. The longest prefix leaves all 64 appearance bytes.
	tag := string(byte('0' + index))
	if c := p.Collar; c != nil {
		style, tagIndex := slices.Index(travelCollarStyles[:], c.Style), slices.Index(travelCollarTags[:], c.Tag)
		if style >= 0 && tagIndex >= 0 {
			tag += string([]byte{byte('0' + style), byte('0' + tagIndex)})
			for _, v := range []string{c.Primary, c.Secondary, c.Buckle, c.Glow} {
				tag += strings.TrimPrefix(v, "#")
			}
		}
	}
	p.Species, p.Appearance, p.Collar = fallback, "D49/"+tag+"/"+p.Appearance, nil
	return p
}

func (p guestAppearance) localProjection() guestAppearance {
	tagged, ok := strings.CutPrefix(p.Appearance, "D49/")
	tag, appearance, found := strings.Cut(tagged, "/")
	if !ok || !found || len(appearance) > 64 || len(tag) != 1 && len(tag) != 27 || tag[0] < '0' || int(tag[0]-'0') >= len(Species) {
		return p
	}
	kind := Species[tag[0]-'0']
	if travelSpeciesFallback(kind) != p.Species {
		return p
	}
	if len(tag) == 27 {
		if tag[1] < '0' || tag[1] > '3' || tag[2] < '0' || tag[2] > '3' {
			return p
		}
		if _, err := hex.DecodeString(tag[3:]); err != nil {
			return p
		}
		p.Collar = &Collar{Style: travelCollarStyles[tag[1]-'0'], Tag: travelCollarTags[tag[2]-'0'],
			Primary: "#" + tag[3:9], Secondary: "#" + tag[9:15], Buckle: "#" + tag[15:21], Glow: "#" + tag[21:27]}
	} else if kind == p.Species {
		return p
	}
	p.Species, p.Appearance = kind, appearance
	return p
}

func travelSpeciesFallback(kind string) string {
	switch kind {
	case "sabertooth", "snow-leopard", "panther", "cheetah":
		return "cat"
	case "dog":
		return "wolf"
	}
	return kind
}

func ValidGraphics(value string) bool {
	return value == "classic" || value == "eco" || value == "full"
}

const minScale, maxScale = 50, 250

// DesktopScale is the size of familiars and objects on the desktop in percent.
func (c Config) DesktopScale() int {
	if c.Scale == 0 {
		return 100
	}
	return max(minScale, min(maxScale, c.Scale))
}

func (c Config) GraphicsMode() string {
	if c.Graphics == "" {
		return "classic"
	}
	return c.Graphics
}
