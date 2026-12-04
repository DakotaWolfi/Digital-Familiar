package familiar

import (
	"bytes"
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
