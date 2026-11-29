package front

import (
	"collar.pet/familiar/internal/familiar"
	"testing"
)

func TestHouseExteriorShowsProgressiveWear(t *testing.T) {
	house := familiar.Toy{Kind: "den", IsHouse: true, Progress: 100, Condition: map[string]int{"roof": 100, "walls": 100}}
	marks := func() int {
		n := 0
		drawHouseWear(house, func(x, y, w, h int32, c uintptr) {
			n++
			if x < 0 || y < 0 || x+w > 16 || y+h > 16 {
				t.Fatal("wear outside sprite")
			}
		})
		return n
	}
	if marks() != 0 {
		t.Fatal("sound house has wear marks")
	}
	house.Condition["roof"] = 74
	n := marks()
	if n == 0 {
		t.Fatal("roof wear is invisible")
	}
	house.Condition["roof"] = 55
	house.Condition["walls"] = 50
	if marks() <= n {
		t.Fatal("progressive marks missing")
	}
}
