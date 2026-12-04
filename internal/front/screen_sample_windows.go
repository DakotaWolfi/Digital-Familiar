//go:build windows && (amd64 || arm64)

package front

import (
	"encoding/hex"
	"encoding/json"
	"image"
	"strings"
	"syscall"
	"unsafe"

	"collar.pet/familiar/internal/familiar"
)

func windowBounds(win uintptr) image.Rectangle {
	var r rect
	if api(user, "GetWindowRect", win, ptr(&r)) == 0 {
		return image.Rectangle{}
	}
	return image.Rect(int(r.L), int(r.T), int(r.R), int(r.B))
}

func (d *desk) sampleScreen(request familiar.ScreenSampleRequest) {
	var samples []string
	if d.mode() == "free" {
		samples = d.screenTextures(request.Resident)
	}
	raw, _ := json.Marshal(samples)
	go func() {
		_ = d.request(familiar.Command{Action: "local-screen-sample", Value: "sample",
			ID: request.Resident, Other: request.Token, Text: string(raw)}, nil)
	}()
}

func (d *desk) screenTextures(resident string) []string {
	var pet *companion
	for _, p := range d.pets {
		if p.f.ID == resident && api(user, "IsWindowVisible", p.win) != 0 {
			pet = p
			break
		}
	}
	if pet == nil || len(d.displays) == 0 || d.displays[0].Device == "" {
		return nil
	}
	b := windowBounds(pet.win)
	at := b.Min.Add(image.Pt(b.Dx()/2, b.Dy()/2))
	var display image.Rectangle
	screens, ids := d.habitat(resident)
	for i, a := range screens {
		if d.local.Desktop != nil && len(d.local.Desktop.Residents[resident]) != 0 {
			allowed := d.local.Desktop.Residents[resident]
			match := false
			for _, name := range allowed {
				match = match || d.displayID(name) == ids[i]
			}
			if !match {
				continue
			}
		}
		box := image.Rect(int(a.Left), int(a.Top), int(a.Right), int(a.Bottom))
		if at.In(box) {
			display = box
			break
		}
	}
	if display.Empty() {
		return nil
	}
	var excluded []image.Rectangle
	add := func(win uintptr) {
		if win != 0 && api(user, "IsWindowVisible", win) != 0 {
			excluded = append(excluded, windowBounds(win))
		}
	}
	add(d.main)
	add(d.pen)
	for _, w := range d.displayLabels {
		add(w)
	}
	for w := range d.pets {
		add(w)
	}
	for w := range d.bubbles {
		add(w)
	}
	for w := range d.toys {
		add(w)
	}
	// The dashboard and virtual habitat may be hosted by an external browser.
	for win := api(user, "GetTopWindow", 0); win != 0; win = api(user, "GetWindow", win, 2) {
		var title [256]uint16
		if api(user, "GetWindowTextW", win, ptr(&title[0]), uintptr(len(title))) != 0 &&
			strings.HasPrefix(syscall.UTF16ToString(title[:]), "Digital Familiar") {
			add(win)
		}
	}
	return readScreenTextures(screenSampleRegions(at, display, excluded))
}

func readScreenTextures(regions []image.Rectangle) []string {
	if len(regions) == 0 {
		return nil
	}
	source := api(user, "GetDC", 0)
	if source == 0 {
		return nil
	}
	defer api(user, "ReleaseDC", 0, source)
	target := api(gdi, "CreateCompatibleDC", source)
	if target == 0 {
		return nil
	}
	defer api(gdi, "DeleteDC", target)
	info := bitmap{Size: uint32(unsafe.Sizeof(bitmap{})), Width: 8, Height: -8, Planes: 1, Bits: 32}
	var pixels *byte
	dib := api(gdi, "CreateDIBSection", target, ptr(&info), 0, ptr(&pixels), 0, 0)
	if dib == 0 || pixels == nil {
		return nil
	}
	defer api(gdi, "DeleteObject", dib)
	old := api(gdi, "SelectObject", target, dib)
	if old == 0 || old == ^uintptr(0) {
		return nil
	}
	defer api(gdi, "SelectObject", target, old)
	var samples []string
	for _, box := range regions {
		if api(gdi, "BitBlt", target, 0, 0, 8, 8, source, uintptr(box.Min.X), uintptr(box.Min.Y), 0x40cc0020) == 0 {
			continue
		}
		api(gdi, "GdiFlush")
		packed := unsafe.Slice(pixels, 64*4)
		var rgb [64 * 3]byte
		for i := range 64 {
			rgb[3*i], rgb[3*i+1], rgb[3*i+2] = packed[4*i+2], packed[4*i+1], packed[4*i]
		}
		samples = append(samples, hex.EncodeToString(rgb[:]))
	}
	return samples
}
