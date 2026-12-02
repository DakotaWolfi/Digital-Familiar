package front

import (
	"collar.pet/familiar/internal/familiar"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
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

var classicExpanded sync.Once
var expandedPixels map[string][2]image.Image

func expandedClassic() map[string][2]image.Image {
	classicExpanded.Do(func() {
		expandedPixels = make(map[string][2]image.Image)
		for _, species := range familiar.Species[4:] {
			sprite, regions := image.NewNRGBA(sheet.Bounds()), image.NewNRGBA(sheet.Bounds())
			design := animalArt(species)
			colors := animalColors(design, familiar.Resident{Species: species})
			for activity, def := range poses.States {
				for frame := 0; frame < sprite.Bounds().Dx()/32; frame++ {
					k := artKey{species: species, action: animalAction(activity), phase: frame % def.Frames, phases: def.Frames, size: 32}
					src := renderAnimal(k).image
					for y := 0; y < 32; y++ {
						for x := 0; x < 32; x++ {
							c := src.NRGBAAt(x, y)
							if c.A < 145 {
								continue
							}
							c.A = 255
							at := image.Pt(frame*32+x, def.Row*32+y)
							sprite.SetNRGBA(at.X, at.Y, c)
							for i, original := range colors {
								if c == original {
									regions.SetNRGBA(at.X, at.Y, color.NRGBA{R: uint8(i + 1), A: 255})
									break
								}
							}
						}
					}
				}
			}
			expandedPixels[species] = [2]image.Image{sprite, regions}
		}
	})
	return expandedPixels
}

func artHex(value string) (color.NRGBA, bool) {
	if len(value) == 7 && value[0] == '#' {
		if code, err := strconv.ParseUint(value[1:], 16, 24); err == nil {
			return rgb(uint32(code)), true
		}
	}
	return color.NRGBA{}, false
}

func wolfPixel(x, y int, p familiar.Palette, appearance string) color.NRGBA {
	return animalPixel(x, y, p, appearance, "wolf")
}
func animalPixel(x, y int, p familiar.Palette, appearance, kind string) color.NRGBA {
	img, regions := sheet, mask
	if pair, ok := speciesImages[kind]; ok {
		img, regions = pair[0], pair[1]
	} else if kind != "" && kind != "wolf" {
		if _, known := illustratedAnimals[kind]; known {
			pair := expandedClassic()[kind]
			img, regions = pair[0], pair[1]
			appearance = ""
		}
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

func requestedAppearance(r *http.Request) (familiar.Resident, error) {
	q := r.URL.Query()
	f := familiar.Resident{Appearance: strings.ToLower(q.Get("appearance")), Species: q.Get("species")}
	if len(f.Appearance) > 64 || len(f.Species) > 16 {
		return f, fmt.Errorf("invalid appearance")
	}
	if values := q["rgb"]; len(values) != 0 {
		if len(values) != 7 {
			return f, fmt.Errorf("invalid palette")
		}
		for i, s := range values {
			if _, err := hex.DecodeString(s); len(s) != 6 || err != nil {
				return f, fmt.Errorf("invalid colour")
			}
			f.Palette[i] = "#" + s
		}
	}
	if v := q.Get("collar"); v != "" {
		c, e := familiar.ParseCollar(v)
		if e != nil {
			return f, e
		}
		f.Collar = c
	}
	return f, nil
}

func paletteDefaults(w http.ResponseWriter, r *http.Request) {
	f, err := requestedAppearance(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var p familiar.Palette
	for i, c := range animalColors(animalArt(f.Species), f) {
		p[i] = fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(p)
}

func illustratedImage(w http.ResponseWriter, r *http.Request) {
	f, err := requestedAppearance(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, ok := illustratedAnimals[f.Species]; !ok && f.Species != "" {
		http.Error(w, "unknown species", http.StatusBadRequest)
		return
	}
	q := r.URL.Query()
	size, phases := 64, 4
	if q.Get("mode") == "full" {
		size, phases = 128, 10
	}
	if q.Get("portrait") != "" {
		phases = 1
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	state := q.Get("pose")
	if phases == 1 {
		frame := illustratedFrame(f, state, 0, 1, size)
		_ = png.Encode(w, frame.image)
	} else {
		_ = png.Encode(w, illustratedAtlas(f, state, phases, size))
	}
}

func paletteImage(w http.ResponseWriter, r *http.Request) {
	f, err := requestedAppearance(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	q := r.URL.Query()
	a, p, collar := f.Appearance, f.Palette, f.Collar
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
