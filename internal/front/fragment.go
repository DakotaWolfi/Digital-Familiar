package front

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/draw"
	"strconv"
	"strings"
	"sync"

	"collar.pet/familiar/internal/familiar"
)

var paintingCache struct {
	sync.Mutex
	key    [4][32]byte
	raster [4]*image.NRGBA
	next   int
}

func cachedPainting(t familiar.Toy) *image.NRGBA {
	key := sha256.Sum256(t.PaintPNG)
	paintingCache.Lock()
	defer paintingCache.Unlock()
	for i, k := range paintingCache.key {
		if key == k {
			r := paintingCache.raster[i]
			if r != nil && r.Bounds().Dx() == t.PixelSize && r.Bounds().Dy() == t.PixelHeight {
				return r
			}
			break
		}
	}
	raster, err := t.PaintingImage()
	if err != nil {
		return nil
	}
	src := image.NewNRGBA(raster.Bounds())
	draw.Draw(src, src.Bounds(), raster, raster.Bounds().Min, draw.Src)
	i := paintingCache.next
	paintingCache.key[i], paintingCache.raster[i] = key, src
	paintingCache.next = (i + 1) % len(paintingCache.key)
	return src
}

func fragmentImage(t familiar.Toy) *image.NRGBA {
	if len(t.PaintPNG) != 0 {
		return cachedPainting(t)
	}
	w, h, raw := t.PixelSize, t.PixelHeight, t.Pixels
	if h == 0 {
		h = w
	}
	if size, data, ok := strings.Cut(t.Texture, ":"); ok {
		w, _ = strconv.Atoi(size)
		h = w
		raw = data
	}
	if w < 4 || w > 64 || h < 4 || h > 64 || len(raw) != w*h*6 {
		return nil
	}
	data, err := hex.DecodeString(raw)
	if err != nil {
		return nil
	}
	var mask []byte
	if t.FragmentWear != nil && t.Texture == "" {
		mask, _ = hex.DecodeString(t.FragmentWear.Missing)
	}
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		pixel := color.NRGBA{R: data[i*3], G: data[i*3+1], B: data[i*3+2], A: 255}
		if i/8 < len(mask) && mask[i/8]&(1<<uint(i%8)) != 0 {
			pixel = color.NRGBA{R: 44, G: 46, B: 47, A: 255}
		}
		src.SetNRGBA(i%w, i/w, pixel)
	}
	return src
}

func fragmentCells(src *image.NRGBA, box image.Rectangle, paint func(image.Rectangle, color.NRGBA)) {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	w, h := box.Dx(), box.Dy()
	if w < sw || h < sh {
		for y := range h {
			for x := range w {
				p := image.Pt(x, y).Add(box.Min)
				paint(image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))}, src.NRGBAAt(x*sw/w, y*sh/h))
			}
		}
		return
	}
	for y := 0; y < sh; y++ {
		for x := 0; x < sw; x++ {
			cell := image.Rect(x*w/sw, y*h/sh, (x+1)*w/sw, (y+1)*h/sh)
			if !cell.Empty() {
				paint(cell.Add(box.Min), src.NRGBAAt(x, y))
			}
		}
	}
}

func fitFragmentBox(src *image.NRGBA, box image.Rectangle) image.Rectangle {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	factor := min(box.Dx()/w, box.Dy()/h)
	if factor >= 1 {
		w, h = w*factor, h*factor
	} else if box.Dx()*h < box.Dy()*w {
		w, h = box.Dx(), max(1, box.Dx()*h/w)
	} else {
		w, h = max(1, box.Dy()*w/h), box.Dy()
	}
	left, top := box.Min.X+(box.Dx()-w)/2, box.Min.Y+(box.Dy()-h)/2
	return image.Rect(left, top, left+w, top+h)
}
