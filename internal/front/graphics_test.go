package front

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"net/http/httptest"
	"strings"
	"testing"

	"collar.pet/familiar/internal/familiar"
)

func TestGraphicsSpeciesAndClassicFallback(t *testing.T) {
	seen := map[[32]byte]string{}
	for _, mode := range []string{"classic", "eco", "full"} {
		t.Run(mode, func(t *testing.T) {
			for _, kind := range familiar.Species {
				path := "/illustrated.png?mode=" + mode + "&pose=standing&portrait=1&species=" + kind
				if mode == "classic" {
					path = "/palette.png?portrait=standing&species=" + kind
				}
				w := httptest.NewRecorder()
				Web().ServeHTTP(w, httptest.NewRequest("GET", path, nil))
				pic, err := png.Decode(bytes.NewReader(w.Body.Bytes()))
				if err != nil {
					t.Fatalf("%s %s: %v", mode, kind, err)
				}
				if pic.Bounds().Dx() != map[string]int{"classic": 32, "eco": 64, "full": 128}[mode] {
					t.Fatal("unexpected portrait resolution")
				}
				var transparent, partial, opaque bool
				for y := 0; y < pic.Bounds().Dy(); y++ {
					for x := 0; x < pic.Bounds().Dx(); x++ {
						_, _, _, a := pic.At(x, y).RGBA()
						transparent = transparent || a == 0
						partial = partial || (a > 0 && a < 65535)
						opaque = opaque || a == 65535
					}
				}
				if !transparent || !opaque || partial != (mode != "classic") {
					t.Fatalf("%s %s alpha profile invalid", mode, kind)
				}
				sum := sha256.Sum256(w.Body.Bytes())
				if previous := seen[sum]; previous != "" {
					t.Fatalf("%s and %s share the same portrait", kind, previous)
				}
				seen[sum] = kind
			}
		})
	}
}

func TestArtworkRespectsActivitiesAndCustomization(t *testing.T) {
	f := familiar.Resident{Species: "snow-leopard"}
	idle := illustratedFrame(f, "standing", 0, 10, 128)
	for _, pose := range []string{"running", "sitting", "sleeping", "being petted", "carried", "playing", "socialising", "carrying object", "collecting", "building", "receiving gift"} {
		if bytes.Equal(idle.image.Pix, illustratedFrame(f, pose, 3, 10, 128).image.Pix) {
			t.Fatalf("%s reused idle artwork", pose)
		}
	}
	f.Palette = familiar.Palette{"#824746", "#6c3e69", "#ffdfbb", "#ee9999", "#452941", "#6d3377", "#123456"}
	painted := illustratedFrame(f, "standing", 0, 10, 128)
	if bytes.Equal(idle.image.Pix, painted.image.Pix) {
		t.Fatal("palette had no effect")
	}
	f.Collar = familiar.Collar{Style: "cyber", Tag: "heart", Primary: "#ae5252", Secondary: "#644979", Buckle: "#eac577", Glow: "#66e4db"}
	dressed := illustratedFrame(f, "standing", 0, 10, 128)
	if bytes.Equal(dressed.image.Pix, painted.image.Pix) {
		t.Fatal("collar had no effect")
	}
	for _, point := range []image.Point{{0, 0}, {95, 51}, {40, 72}} {
		if dressed.at(point.X, point.Y, 128, true) != dressed.at(127-point.X, point.Y, 128, false) {
			t.Fatal("art and pointer mask disagree on facing")
		}
	}
	scaffold := familiar.Toy{Kind: "community workshop", Structure: true, Progress: 34}
	completed := scaffold
	completed.Progress = 100
	if bytes.Equal(illustratedObject(scaffold).Pix, illustratedObject(completed).Pix) {
		t.Fatal("construction stage art does not change")
	}
}

func BenchmarkGraphicsHabitat(b *testing.B) {
	// Four residents and two visiting silhouettes. Measure warm frame selection
	// and raster upload in the same fixed-size buffer for each graphics mode.
	species := []string{"wolf", "fox", "dog", "dragon", "snow-leopard", "cheetah"}
	for _, activity := range []string{"standing", "walking"} {
		for _, mode := range []string{"classic", "eco", "full"} {
			b.Run(activity+"/"+mode, func(b *testing.B) {
				p := make([]byte, 80*80*4)
				for _, kind := range species {
					f := familiar.Resident{Species: kind}
					if mode == "classic" {
						_ = animalPixel(0, 0, f.Palette, "", kind)
						continue
					}
					for i := range 40 {
						m := motion{Pose: activity, ArtTime: float64(i) / 20}
						_ = artMotion(f, m, mode, false)
					}
				}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					for _, kind := range species {
						f := familiar.Resident{Species: kind}
						if mode == "classic" {
							def := poses.States[activity]
							for y := 0; y < 32; y++ {
								for x := 0; x < 32; x++ {
									uploadedPixel(p[4*(y*32+x):], animalPixel(i%def.Frames*32+x, def.Row*32+y, f.Palette, "", kind))
								}
							}
						} else {
							m := motion{Pose: activity, ArtTime: float64(i%40) / 20}
							frame := artMotion(f, m, mode, false)
							for y := 0; y < 80; y++ {
								for x := 0; x < 80; x++ {
									uploadedPixel(p[4*(y*80+x):], frame.at(x, y, 80, true))
								}
							}
						}
					}
				}
			})
		}
	}
}

func TestPixelFragmentRetainsEverySourceCell(t *testing.T) {
	var raw strings.Builder
	for i := range 64 {
		fmt.Fprintf(&raw, "%02x%02x%02x", 4*i, 255-i, i)
	}
	obj := familiar.Toy{Kind: "pixel", PixelSize: 8, Pixels: raw.String()}
	sprite := objectFrame(obj).image
	if sprite.Bounds() != image.Rect(0, 0, 8, 8) {
		t.Fatalf("fragment used generic object art: %v", sprite.Bounds())
	}
	for _, size := range []int{8, 16, 24, 30} {
		area := image.Rect(2, 4, size+2, size+4)
		screen := image.NewNRGBA(area)
		fragmentCells(sprite, area, func(box image.Rectangle, c color.NRGBA) {
			draw.Draw(screen, box, image.NewUniform(c), image.Point{}, draw.Src)
		})
		for i := range 64 {
			x, y := i%8, i/8
			for py := y * size / 8; py < (y+1)*size/8; py++ {
				for px := x * size / 8; px < (x+1)*size/8; px++ {
					got := screen.NRGBAAt(px+2, py+4)
					want := color.NRGBA{R: byte(4 * i), G: byte(255 - i), B: byte(i), A: 255}
					if got != want {
						t.Fatalf("%d px fragment cell (%d,%d) = %v, want %v", size, x, y, got, want)
					}
				}
			}
		}
	}
}

func TestIllustratedBuildingStagesAndTypes(t *testing.T) {
	seen := map[[32]byte]string{}
	for _, kind := range []string{"den", "community warehouse", "community workshop"} {
		for _, stage := range []int{50, 75, 100} {
			pixels := illustratedObject(familiar.Toy{Kind: kind, Progress: stage, Structure: true}).Pix
			sum := sha256.Sum256(pixels)
			label := fmt.Sprintf("%s at %d%%", kind, stage)
			if prev := seen[sum]; prev != "" {
				t.Fatalf("%s and %s share their artwork", label, prev)
			}
			seen[sum] = label
		}
	}
}

func TestIllustratedCompanionFramesFitDesktopCell(t *testing.T) {
	for _, kind := range familiar.Species {
		f := familiar.Resident{Species: kind}
		for _, activity := range []string{"standing", "walking", "running", "resting", "sleeping", "carried", "sitting", "greeting", "eating", "being petted", "playing", "happy", "stalking", "wiggling", "pouncing", "digging"} {
			for phase := range 10 {
				frame := illustratedFrame(f, activity, phase, 10, 128)
				for i := range 128 {
					if frame.image.NRGBAAt(0, i).A > 20 || frame.image.NRGBAAt(127, i).A > 20 ||
						frame.image.NRGBAAt(i, 0).A > 20 || frame.image.NRGBAAt(i, 127).A > 20 {
						t.Fatalf("%s %s phase %d reaches frame edge at %d", kind, activity, phase, i)
					}
				}
			}
		}
	}
}

func TestWolfTailWagsAroundFixedRoot(t *testing.T) {
	root := pt(44, 55)
	for _, action := range []string{"idle", "walk", "run", "rest", "greet", "held"} {
		p := posedAnimal(animalArt("wolf"), artKey{action: action, phases: 14})
		a := tailSpine(root, 107, -1, 39, p.tailLift, p.tailCurl, p.tailWag)
		b := tailSpine(root, 107, 1, 39, p.tailLift, p.tailCurl, p.tailWag)
		if a[0] != root || b[0] != root || a[len(a)-1] == b[len(b)-1] {
			t.Fatalf("%s did not wag around the fixed root", action)
		}
		for _, chain := range [][13]artPoint{a, b} {
			for i, p := range chain {
				if i == 0 {
					continue
				}
				q := chain[i-1]
				length := math.Hypot(float64(p.x-q.x), float64(p.y-q.y))
				if math.Abs(length-39.0/12) > 1e-4 {
					t.Fatalf("%s stretched a tail segment to %g", action, length)
				}
			}
		}
	}
}
