package locale

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed de.json
var deutsch []byte
var dictionary map[string]string

func init() {
	if err := json.Unmarshal(deutsch, &dictionary); err != nil {
		panic(err)
	}
}
func German() []byte { return append([]byte(nil), deutsch...) }
func Text(lang, key string) string {
	if lang == "de" {
		if v := dictionary[key]; v != "" {
			return v
		}
		if v := dictionary[strings.ToLower(key)]; v != "" {
			return v
		}
	}
	return key
}
