//go:build windows && (amd64 || arm64)

package front

import (
	"collar.pet/familiar/internal/familiar"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func wallpaperPath() string {
	var path [260]uint16
	api(user, "SystemParametersInfoW", 0x73, uintptr(len(path)), ptr(&path[0]), 0)
	return syscall.UTF16ToString(path[:])
}
func wallpaperPatches(path string, n int) ([]familiar.ImagePatch, error) {
	if !filepath.IsAbs(path) || path == "" || n < 4 || n > 32 {
		return nil, errors.New("wallpaper image is unavailable")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, errors.New("wallpaper image is unavailable")
	}
	defer f.Close()
	c, _, e := image.DecodeConfig(io.LimitReader(f, 20<<20))
	if e != nil || c.Width < 1 || c.Height < 1 || int64(c.Width)*int64(c.Height) > 24_000_000 {
		return nil, errors.New("select the wallpaper image from the dashboard if its format or size is unsupported")
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return nil, e
	}
	im, _, e := image.Decode(io.LimitReader(f, 20<<20))
	if e != nil {
		return nil, errors.New("wallpaper file could not be opened as an image")
	}
	b := im.Bounds()
	var patches []familiar.ImagePatch
	for i, p := range [][2]int{{16, 20}, {38, 72}, {78, 53}, {62, 18}, {88, 86}, {50, 50}} {
		px, py := b.Min.X+max(0, b.Dx()-n)*p[0]/100, b.Min.Y+max(0, b.Dy()-n)*p[1]/100
		raw := make([]byte, 0, n*n*3)
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				r, g, b0, _ := im.At(min(b.Max.X-1, px+x), min(b.Max.Y-1, py+y)).RGBA()
				raw = append(raw, byte(r>>8), byte(g>>8), byte(b0>>8))
			}
		}
		patches = append(patches, familiar.ImagePatch{RGB: hex.EncodeToString(raw), Size: n, X: 180 + i*110, Y: 420 + (i%3)*180})
	}
	return patches, nil
}
func (d *desk) selectWallpaper() {
	question := d.tr("Allow small samples from the current wallpaper image file?")
	if api(user, "MessageBoxW", d.main, ptr(u(question)), ptr(u(d.tr("Use current wallpaper"))), 0x124) != 6 {
		return
	}
	path := wallpaperPath()
	go func() {
		var view familiar.WorldView
		if e := d.request(familiar.Command{Action: "world", Value: "list"}, &view); e != nil {
			d.post(result{message: e.Error()})
			return
		}
		cfg := view.PixelCollection
		patches, e := wallpaperPatches(path, cfg.Size)
		if e != nil {
			d.post(result{message: e.Error()})
			return
		}
		raw, _ := json.Marshal(patches)
		e = d.request(familiar.Command{Action: "world", Value: "pixel-source", Name: "wallpaper", Text: string(raw), Reserve: true}, nil)
		if e == nil {
			cfg.Source, cfg.Enabled = "wallpaper", true
			raw, _ = json.Marshal(cfg)
			e = d.request(familiar.Command{Action: "world", Value: "pixel-config", Text: string(raw)}, nil)
		}
		if e != nil {
			d.post(result{message: e.Error()})
			return
		}
		d.post(result{message: "Wallpaper samples saved"})
	}()
}
