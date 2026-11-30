package front

import "strings"

// Original 4 × 6 bitmap lettering keeps the overlay independent of fonts.
var menuGlyphs = map[rune]string{
	'A': "699F99", 'B': "E99E9E", 'C': "788887", 'D': "E9999E", 'E': "F8E88F", 'F': "F8E888",
	'G': "788B97", 'H': "99F999", 'I': "F6666F", 'J': "311197", 'K': "9ACCA9", 'L': "88888F",
	'M': "9FF999", 'N': "9DDBB9", 'O': "699996", 'P': "E99E88", 'Q': "6999B7", 'R': "E99EA9",
	'S': "78E11E", 'T': "F66666", 'U': "999996", 'V': "999966", 'W': "999FF9", 'X': "996699",
	'Y': "996666", 'Z': "F1248F", '0': "69BD96", '1': "262227", '2': "69124F", '3': "691196",
	'4': "26AF22", '5': "F8E11E", '6': "688E96", '7': "F11244", '8': "696996", '9': "697116",
	'-': "00F000", '.': "000006", '!': "666606", '?': "691406", ':': "066066", '/': "112488",
}

func walkLetterPixels(x, y int, s string, dot func(int, int), scale int) {
	for _, ch := range strings.ToUpper(s) {
		switch ch {
		case 'Ä':
			ch = 'A'
		case 'Ö':
			ch = 'O'
		case 'Ü':
			ch = 'U'
		case 'ẞ', 'ß':
			ch = 'S'
		}
		rows := menuGlyphs[ch]
		for j, v := range rows {
			n := int(v - '0')
			if v >= 'A' {
				n = int(v-'A') + 10
			}
			for i := 0; i < 4; i++ {
				if n&(8>>i) != 0 {
					dot(x+i*scale, y+j*scale)
				}
			}
		}
		x += 5 * scale
	}
}

func clampText(s string, n int) string {
	for len(s) > n {
		i := strings.LastIndexFunc(s, func(r rune) bool { return true })
		s = s[:max(0, i)]
	}
	return s
}
