package front

import "collar.pet/familiar/internal/familiar"

func drawHouseWear(t familiar.Toy, block func(x, y, w, h int32, c uintptr)) {
	if len(t.Condition) == 0 || !t.IsHouse || t.Progress < 100 {
		return
	}
	const weathered = 0x718d8c
	const crack = 0x4a4944
	if n := t.Condition["roof"]; n > 0 && n <= 80 {
		block(8, 5, 3, 1, weathered)
		if n <= 60 {
			block(7, 4, 2, 1, crack)
			block(8, 5, 1, 2, crack)
		}
	}
	if n := t.Condition["walls"]; n > 0 && n <= 80 {
		block(3, 10, 2, 1, weathered)
		if n <= 60 {
			block(4, 10, 1, 2, crack)
			block(4, 12, 2, 1, crack)
		}
	}
	if n := t.Condition["floor"]; n > 0 && n <= 70 {
		block(10, 13, 3, 1, crack)
	}
	if n := t.Condition["supports"]; n > 0 && n <= 70 {
		block(2, 11, 1, 2, crack)
	}
	if n := t.Condition["entrance"]; n > 0 && n <= 70 {
		block(8, 12, 2, 1, weathered)
	}
	if n := t.Condition["equipment"]; n > 0 && n <= 80 && t.Kind == "workbench" {
		block(6, 5, 3, 1, crack)
	}
}
