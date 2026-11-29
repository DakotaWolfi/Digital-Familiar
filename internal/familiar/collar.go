package familiar

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
)

const collarKey = "digital-familiar/accessories/collar/1"

type Collar struct {
	Style, Primary, Secondary, Buckle, Tag, Glow string
}

func ParseCollar(s string) (Collar, error) {
	var c Collar
	if len(s) > 320 || json.Unmarshal([]byte(s), &c) != nil {
		return Collar{}, errors.New("invalid collar settings")
	}
	if c.Style == "none" || c.Style == "" {
		return Collar{}, nil
	}
	if !contains([]string{"classic", "studded", "cyber", "fabric"}, c.Style) ||
		!contains([]string{"none", "heart", "circle", "diamond"}, c.Tag) {
		return Collar{}, errors.New("choose a collar style and tag")
	}
	for _, v := range []*string{&c.Primary, &c.Secondary, &c.Buckle, &c.Glow} {
		if len(*v) != 7 || (*v)[0] != '#' {
			return Collar{}, errors.New("colours must use #RRGGBB")
		}
		if _, e := hex.DecodeString((*v)[1:]); e != nil {
			return Collar{}, errors.New("colours must use #RRGGBB")
		}
		*v = strings.ToLower(*v)
	}
	return c, nil
}

func CollarOf(f Familiar) Collar {
	if v := f.Preferences[collarKey]; len(v) == 1 {
		c, _ := ParseCollar(v[0])
		return c
	}
	return Collar{}
}
func saveCollar(f *Familiar, s string) error {
	c, e := ParseCollar(s)
	if e != nil {
		return e
	}
	if c.Style == "" {
		delete(f.Preferences, collarKey)
		return nil
	}
	b, _ := json.Marshal(c)
	f.Preferences[collarKey] = []string{string(b)}
	return nil
}
