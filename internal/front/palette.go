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
}

func wolfPixel(x, y int, p familiar.Palette, appearance string) color.NRGBA {
	base := color.NRGBAModel.Convert(sheet.At(x, y)).(color.NRGBA)
	region, _, _, _ := mask.At(x, y).RGBA()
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
	out := image.NewNRGBA(sheet.Bounds())
	for y := 0; y < out.Bounds().Dy(); y++ {
		for x := 0; x < out.Bounds().Dx(); x++ {
			out.SetNRGBA(x, y, wolfPixel(x, y, p, appearance))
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
	w.Header().Set("Content-Type", "image/png")
	_ = drawWolf(w, p, a)
}
