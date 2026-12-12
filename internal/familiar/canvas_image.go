package familiar

import (
	"bytes"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"slices"
)

const maxPaintingPNG = 128 * 1024

type CanvasSettings struct {
	MaxSquare, Coverage int
}

func canvasSettings(d *Durable) CanvasSettings {
	if d.CanvasSettings != nil {
		return *d.CanvasSettings
	}
	return CanvasSettings{MaxSquare: 256, Coverage: pigmentCoverage}
}

func (c CanvasSettings) valid() bool {
	return validCanvas(c.MaxSquare, c.MaxSquare) && c.MaxSquare >= 64 && slices.Contains([]int{8, 16, 32, 64}, c.Coverage)
}

func paintingPNG(raw []byte, w, h int) ([]byte, error) {
	if !validCanvas(w, h) || len(raw) != 3*w*h {
		return nil, errors.New("invalid painting raster")
	}
	raster := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		p, rgb := raster.Pix[4*i:4*i+4], raw[3*i:3*i+3]
		copy(p, rgb)
		p[3] = 255
	}
	var out bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, raster)
	if err != nil {
		return nil, err
	}
	if out.Len() > maxPaintingPNG {
		return nil, errors.New("painting exceeds its compressed storage budget")
	}
	return out.Bytes(), nil
}

func (t Toy) PaintingImage() (image.Image, error) {
	if t.Kind != "painting" || len(t.PaintPNG) == 0 || len(t.PaintPNG) > maxPaintingPNG {
		return nil, errors.New("invalid compressed artwork")
	}
	w, h := paintingDimensions(t)
	cfg, err := png.DecodeConfig(bytes.NewReader(t.PaintPNG))
	if err != nil || !validCanvas(w, h) || cfg.Width != w || cfg.Height != h {
		return nil, errors.New("invalid painting dimensions")
	}
	return png.Decode(bytes.NewReader(t.PaintPNG))
}

func paintingRGB(t Toy) ([]byte, error) {
	w, h := paintingDimensions(t)
	if !validCanvas(w, h) {
		return nil, errors.New("invalid painting dimensions")
	}
	if len(t.PaintPNG) == 0 {
		if len(t.Pixels) != 6*w*h {
			return nil, errors.New("invalid RGB length")
		}
		return hex.DecodeString(t.Pixels)
	}
	raster, err := t.PaintingImage()
	if err != nil {
		return nil, err
	}
	raw := make([]byte, 3*w*h)
	for y := range h {
		for x := range w {
			r, g, b, a := raster.At(x, y).RGBA()
			if a != 65535 {
				return nil, errors.New("painting must be opaque")
			}
			i := 3 * (y*w + x)
			raw[i], raw[i+1], raw[i+2] = byte(r>>8), byte(g>>8), byte(b>>8)
		}
	}
	return raw, nil
}

func paintAreaCost(value int64, coverage int) int64 {
	return (value*pigmentCoverage + int64(coverage) - 1) / int64(coverage)
}

func fitPaintingCoverage(raw []byte, balance Pigment, coverage int) Pigment {
	optical := balance
	for i := range optical {
		optical[i] = optical[i] * int64(coverage) / pigmentCoverage
	}
	cost := fitPainting(raw, optical)
	for i := range cost {
		cost[i] = paintAreaCost(cost[i], coverage)
	}
	return cost
}
