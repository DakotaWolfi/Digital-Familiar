package front

import (
	"encoding/hex"
	"image"
	"image/color"
	"strconv"
	"strings"

	"collar.pet/familiar/internal/familiar"
)

func fragmentImage(t familiar.Toy) *image.NRGBA {
	n, raw := t.PixelSize, t.Pixels
	if size, data, ok := strings.Cut(t.Texture, ":"); ok {
		n, _ = strconv.Atoi(size)
		raw = data
	}
	if n < 4 || n > 32 || len(raw) != n*n*6 {
		return nil
	}
	data, err := hex.DecodeString(raw)
	if err != nil {
		return nil
	}
	src := image.NewNRGBA(image.Rect(0, 0, n, n))
	for i := 0; i < n*n; i++ {
		src.SetNRGBA(i%n, i/n, color.NRGBA{R: data[i*3], G: data[i*3+1], B: data[i*3+2], A: 255})
	}
	return src
}

func fragmentCells(src *image.NRGBA, box image.Rectangle, paint func(image.Rectangle, color.NRGBA)) {
	n, w, h := src.Bounds().Dx(), box.Dx(), box.Dy()
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			cell := image.Rect(x*w/n, y*h/n, (x+1)*w/n, (y+1)*h/n)
			if !cell.Empty() {
				paint(cell.Add(box.Min), src.NRGBAAt(x, y))
			}
		}
	}
}
