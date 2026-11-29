package front

import (
	"collar.pet/familiar/internal/familiar"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
)

var mask image.Image
var speciesImages = map[string][2]image.Image{}

func init() {
	f, e := assets.Open("assets/regions.png")
	if e != nil {
		panic(e)
	}
	defer f.Close()
	mask, e = png.Decode(f)
	if e != nil {
		panic(e)
	}
	for _, kind := range []string{"cat", "fox", "dragon"} {
		var pair [2]image.Image
		for i, name := range []string{kind, kind + "-regions"} {
			input, err := assets.Open("assets/" + name + ".png")
			if err != nil {
				panic(err)
			}
			pair[i], err = png.Decode(input)
			input.Close()
			if err != nil {
				panic(err)
			}
		}
		speciesImages[kind] = pair
	}
}

func wolfPixel(x, y int, p familiar.Palette, appearance string) color.NRGBA {
	return animalPixel(x, y, p, appearance, "wolf")
}
func animalPixel(x, y int, p familiar.Palette, appearance, kind string) color.NRGBA {
	img, regions := sheet, mask
	if pair, ok := speciesImages[kind]; ok {
		img, regions = pair[0], pair[1]
	}
	base := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	region, _, _, _ := regions.At(x, y).RGBA()
	i := int(region>>8) - 1
	if i >= 0 && i < len(p) && len(p[i]) == 7 {
		v, e := hex.DecodeString(p[i][1:])
		if e == nil {
			return color.NRGBA{v[0], v[1], v[2], base.A}
		}
	}
	if base.A == 0 || base.G <= 70 || base.G >= 225 {
		return base
	}
	switch {
	case strings.Contains(appearance, "rust") || strings.Contains(appearance, "red") || strings.Contains(appearance, "copper") || strings.Contains(appearance, "amber"):
		base.R = uint8(min(255, int(base.R)+39))
		base.B = uint8(int(base.B) * 2 / 3)
	case strings.Contains(appearance, "night") || strings.Contains(appearance, "black") || strings.Contains(appearance, "dark"):
		base.R = uint8(int(base.R) * 2 / 3)
		base.G = uint8(int(base.G) * 2 / 3)
		base.B = uint8(int(base.B) * 2 / 3)
	case strings.Contains(appearance, "white") || strings.Contains(appearance, "snow"):
		base.R = uint8(min(255, int(base.R)+31))
		base.G = uint8(min(255, int(base.G)+31))
		base.B = uint8(min(255, int(base.B)+31))
	}
	return base
}

func drawWolf(w io.Writer, p familiar.Palette, appearance string) error {
	return drawAnimal(w, p, appearance, "wolf", familiar.Collar{})
}
func drawAnimal(w io.Writer, p familiar.Palette, appearance, kind string, collar familiar.Collar) error {
	out := image.NewNRGBA(sheet.Bounds())
	paint := makeCollar(collar)
	for _, def := range poses.States {
		for yy := 0; yy < 32; yy++ {
			for x := 0; x < out.Bounds().Dx(); x++ {
				y := def.Row*32 + yy
				base := animalPixel(x, y, p, appearance, kind)
				out.SetNRGBA(x, y, paint.apply(base, def, x/32, x%32, yy, kind))
			}
		}
	}
	return png.Encode(w, out)
}

func paletteImage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	a := strings.ToLower(q.Get("appearance"))
	if len(a) > 64 {
		http.Error(w, "invalid appearance", 400)
		return
	}
	fields := q["rgb"]
	var p familiar.Palette
	if len(fields) != 0 && len(fields) != len(p) {
		http.Error(w, "invalid palette", 400)
		return
	}
	for i, s := range fields {
		if _, e := hex.DecodeString(s); len(s) != 6 || e != nil {
			http.Error(w, "invalid colour", 400)
			return
		}
		p[i] = "#" + s
	}
	var collar familiar.Collar
	if v := q.Get("collar"); v != "" {
		var e error
		if collar, e = familiar.ParseCollar(v); e != nil {
			http.Error(w, "invalid collar", 400)
			return
		}
	}
	w.Header().Set("Content-Type", "image/png")
	kind := q.Get("species")
	if state := q.Get("portrait"); state != "" {
		def, ok := poses.States[state]
		if !ok {
			def = poses.States["standing"]
		}
		frame := image.NewNRGBA(image.Rect(0, 0, 32, 32))
		paint := makeCollar(collar)
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				base := animalPixel(x, def.Row*32+y, p, a, kind)
				frame.SetNRGBA(x, y, paint.apply(base, def, 0, x, y, kind))
			}
		}
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_ = png.Encode(w, frame)
		return
	}
	_ = drawAnimal(w, p, a, kind, collar)
}
