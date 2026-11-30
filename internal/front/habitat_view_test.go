package front

import (
	"bytes"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	"collar.pet/familiar/internal/familiar"
)

func TestBuildingSilhouettesVariantsAndTiers(t *testing.T) {
	handler := Web()
	picture := func(query string) []byte {
		dst := httptest.NewRecorder()
		handler.ServeHTTP(dst, httptest.NewRequest(http.MethodGet, "/building.png?"+query, nil))
		if dst.Code != 200 {
			t.Fatal(dst.Code)
		}
		if img, e := png.Decode(bytes.NewReader(dst.Body.Bytes())); e != nil || img.Bounds().Dx() != 32 {
			t.Fatal("invalid pixel sprite", e)
		}
		return dst.Body.Bytes()
	}
	unique := map[string]bool{}
	for _, kind := range []string{"den", "community+warehouse", "community+workshop", "community+cafe", "community+gallery", "playground"} {
		for _, variant := range []string{"1", "2", "3"} {
			pixels := string(picture("kind=" + kind + "&variant=" + variant + "&tier=1"))
			if unique[pixels] {
				t.Fatal("reused exact sprite", kind, variant)
			}
			unique[pixels] = true
		}
	}
	if bytes.Equal(picture("kind=den&tier=1"), picture("kind=den&tier=4")) {
		t.Fatal("tiers share same visual")
	}
}
func TestEmbeddedFrameUsesStoreSnapshot(t *testing.T) {
	s := familiar.Summary{Host: familiar.Peer{Name: "PT35"}, Residents: []familiar.Resident{{Name: "Aster", Activity: "sleeping", Position: [2]int{500, 500}}}, Objects: []familiar.Toy{{Kind: "den", State: "incorporated", Building: &familiar.BuildingAppearance{Type: "House", Title: "Aster's House", Variant: 2, Tier: 3}, X: 100, Y: 100}}}
	f := embeddedFrame(s, 640, 480)
	if f.Bounds().Dx() != 640 || f.Bounds().Dy() != 480 {
		t.Fatal(f.Bounds())
	}
	black := 0
	for _, value := range f.Pix {
		switch value {
		case 28:
			black++
		case 255:
		default:
			t.Fatalf("unexpected monochrome pixel %d", value)
		}
	}
	if black < 200 {
		t.Fatal("frame contains no usable habitat")
	}
}
