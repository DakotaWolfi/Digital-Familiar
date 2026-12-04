package familiar

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestProceduralPixelsUseNativeResolution(t *testing.T) {
	for _, size := range []int{4, 8, 16, 32} {
		for _, seed := range []uint32{0, 1, 2, 98342, 0xffffffff} {
			raw := proceduralPixels(size, seed)
			if len(raw) != size*size*3 || !bytes.Equal(raw, proceduralPixels(size, seed)) {
				t.Fatalf("%d × %d fragment is invalid or nondeterministic for seed %d", size, size, seed)
			}
			for y := 0; y < size; y += 2 {
				for x := 0; x < size; x += 2 {
					i := 3 * (y*size + x)
					j := i + 3*size
					if bytes.Equal(raw[i:i+3], raw[i+3:i+6]) && bytes.Equal(raw[i:i+3], raw[j:j+3]) && bytes.Equal(raw[i:i+3], raw[j+3:j+6]) {
						t.Fatalf("seed %d produced a macro-pixel at %d,%d in a %d × %d fragment", seed, x, y, size, size)
					}
				}
			}
		}
	}
}

func TestScreenSamplingRequiresConsentAndPreservesExactPatch(t *testing.T) {
	d := Durable{}
	if _, err := pixelCollectConfig(&d, `{"Source":"screen","Size":16,"Interval":30,"ScreenConsent":true}`); err == nil {
		t.Fatal("non-native screen sample size was accepted")
	}
	consent, err := pixelCollectConfig(&d, `{"Source":"screen","Size":8,"Interval":30,"ScreenConsent":true}`)
	require(t, err)
	if !consent.ScreenConsent {
		t.Fatal("valid screen consent was not saved")
	}
	revoke, err := pixelCollectConfig(&d, `{"Source":"screen","Size":8,"Interval":30}`)
	require(t, err)
	if revoke.ScreenConsent || pixelStatus(&d).ScreenConsent || pixelStatus(&d).Available {
		t.Fatal("screen sampler ignored consent revocation")
	}
	worldInit(&d)
	f := Familiar{ID: "artist"}
	l := f.life()
	rgb := hex.EncodeToString(proceduralPixels(8, 2468))
	cfg := pixelCollection(&d)
	cfg.Colour = "a08658"
	if got := chooseScreenSample(&d, cfg, f, l, []string{rgb}); got != rgb {
		t.Fatalf("accepted patch changed or was rejected: %q", got)
	}
	finishPixelWork(&d, &f, &l, Work{}, "local-host", Command{Value: "pixel-import", Name: "8", Text: rgb, Reserve: true, X: 10, Y: 10}, "screen")
	for _, object := range d.Objects {
		if object.Pixels != rgb || object.PixelSource != "screen" || object.ResourceOrigin != "local-host" || object.PixelPortable {
			t.Fatalf("wrong pixel provenance or portability: %#v", object)
		}
		if storePossession(&d, &f, object) == nil {
			t.Fatal("a screen fragment entered portable inventory without approval")
		}
	}
	if len(d.Objects) != 1 {
		t.Fatal("missing screen fragment")
	}
}

func TestAutomaticCleanupKeepsLooseArtworkAtCapacity(t *testing.T) {
	old := now() - 3*3600
	d := Durable{Clutter: &Clutter{Automatic: true, RetentionHours: 1}, Objects: map[string]Toy{
		"art":  {ID: "art", Kind: "pixel", State: "available", PixelSize: 8, Pixels: hex.EncodeToString(proceduralPixels(8, 234)), Created: old},
		"wood": {ID: "wood", Kind: "wood", State: "available", Created: old},
	}}
	pruneAbandoned(&d)
	if d.Objects["art"].ID == "" || d.Objects["wood"].ID != "" {
		t.Fatal("automatic cleanup discarded artwork or retained abandoned scrap")
	}
}
