package front

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/png"
	"net/http/httptest"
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
