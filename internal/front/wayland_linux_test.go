//go:build linux && !android

package front

import (
	"image"
	"image/color"
	"testing"
	"time"

	"collar.pet/familiar/internal/familiar"
)

func TestWaylandInputAlphaAndOutputRestrictions(t *testing.T) {
	under := overlayImage{data: make([]byte, 640*480*4), width: 640, height: 480}
	under.fill(image.Rect(200, 200, 280, 280), color.NRGBA{R: 20, A: 255})
	sprite := overlayImage{data: make([]byte, 64*64*4), width: 64, height: 64}
	m := motion{FaceRight: true}
	m.setPose("walking", 0)
	sprite.sprite(image.Rect(0, 0, 64, 64), m, familiar.Resident{Species: "fox"})
	r := under.blit(&sprite, image.Rect(200, 200, 264, 264))
	if len(r) == 0 || len(r) > 200 {
		t.Fatal("unbounded or empty input region", len(r))
	}
	var hit bool
	for _, rect := range r {
		if image.Pt(201, 201).In(rect) {
			t.Fatal("transparent input picked the object underneath")
		}
		if image.Pt(232, 242).In(rect) {
			hit = true
		}
	}
	if !hit {
		t.Fatal("body pixel is not interactive")
	}
	ds := []familiar.DisplayInfo{{ID: "display-a", Width: 640, Height: 480, Primary: true}, {ID: "display-b", X: 640, Width: 640, Height: 480}}
	o := overlay{prefs: companionSettings{Output: "display-b"}}
	o.summary.Desktop = &familiar.DesktopHabitat{Mode: "primary"}
	if a, _ := o.allowed(ds, "a"); len(a) != 0 {
		t.Fatal("launcher escaped the host habitat")
	}
	o.summary.Desktop.Mode = "all"
	if a, ids := o.allowed(ds, "a"); len(a) != 1 || ids[0] != "display-b" || a[0].Left != 640 {
		t.Fatal(a, ids)
	}
	o.summary.Desktop.Mode = "pen"
	o.prefs.Output = ""
	if a, _ := o.allowed(ds, "a"); len(a) != 1 || a[0].Right-a[0].Left >= 640 {
		t.Fatal("pen did not contain the habitat")
	}
}

func TestWaylandMessagePackingAndPreferences(t *testing.T) {
	args := words(19).string("zwlr_layer_shell_v1")
	args = append(args, words(4, 55)...)
	name, off := args.str(4)
	if name != "zwlr_layer_shell_v1" || args.u(off) != 4 || args.u(off+4) != 55 {
		t.Fatal(args, off, name)
	}
	d := t.TempDir()
	p, b, h, e := companionOptions(d, []string{"--backend", "wayland", "--fps", "8", "--size", "52", "--hide"})
	if e != nil || !h || b != "wayland" || p.Size != 52 || companionCadence(p, 24) != 125*time.Millisecond {
		t.Fatal(p, b, h, e)
	}
	_, _, hidden, e := companionOptions(d, []string{"--toggle"})
	if hidden || e != nil || companionPrefs(d).FPS != 8 {
		t.Fatal("toggle lost rendering preferences")
	}
}
