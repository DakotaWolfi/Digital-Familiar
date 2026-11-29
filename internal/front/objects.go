package front

import (
	"collar.pet/familiar/internal/familiar"
	"time"
)

func drawObject(t familiar.Toy, block func(x, y, w, h int32, c uintptr), ellipse func(uintptr)) {
	colors := map[string]uintptr{
		"ball": 0x5275d1, "component": 0x699154, "puzzle": 0xa37895, "cushion": 0x84acce, "treat": 0x6195be,
		"wood": 0x4d83a6, "stone": 0x869392, "metal": 0xb6aaa0, "board": 0x609d67, "crystal": 0xbca473,
		"unknown": 0x668096, "decoration": 0xca9180, "led": 0x73db92, "radio": 0x7f7880, "robot": 0x92a9a7, "sign": 0x98ccdf, "circuit": 0x6b9650,
	}
	body := colors[t.Kind]
	if body == 0 {
		body = 0x799989
	}
	if t.Structure {
		switch t.Kind {
		case "den", "shelter", "community warehouse", "community workshop", "playground", "community cafe", "community gallery":
			block(2, 12, 12, 3, 0x689fc1)
			if t.Progress >= 50 {
				for y := int32(1); y < 8; y++ {
					block(8-y, y, 2*y, 1, 0x526b83)
				}
				block(2, 8, 12, 7, 0x689fc1)
				block(6, 10, 4, 5, 0x293b47)
			} else {
				block(2, 6, 2, 8, 0x689fc1)
				block(12, 6, 2, 8, 0x689fc1)
				block(2, 6, 12, 2, 0x689fc1)
			}
		case "workbench":
			block(1, 7, 14, 2, 0x609b9c)
			block(2, 9, 2, 6, 0x5b797f)
			block(12, 9, 2, 6, 0x5b797f)
			block(4, 4, 8, 3, 0x769974)
		case "bed":
			block(1, 8, 14, 5, 0x8da4c3)
			block(2, 7, 4, 4, 0xcee7e4)
			block(1, 12, 13, 2, 0x586e89)
		case "chest":
			block(2, 6, 12, 8, 0x618caa)
			block(2, 8, 12, 1, 0x37566e)
			block(7, 8, 2, 3, 0x80cddf)
		default:
			block(3, 11, 10, 3, 0x8a988d)
			block(6, 6, 4, 5, body)
			block(7, 4, 2, 2, 0xccad8a)
		}
		if t.Progress < 100 {
			block(2, 13, 12, 2, 0x354c52)
			block(2, 13, max(1, 12*int32(t.Progress)/100), 2, 0x82daac)
			if t.Progress < 30 {
				block(3, 8, 1, 4, 0x82aeb9)
				block(12, 8, 1, 4, 0x82aeb9)
			}
		}
		drawHouseWear(t, block)
		return
	}
	switch t.Kind {
	case "chest", "shelf", "bench":
		block(2, 5, 12, 9, 0x618caa)
		block(2, 8, 12, 1, 0x37566e)
		block(7, 8, 2, 2, 0x80cddf)
	case "ball":
		ellipse(body)
		block(5, 4, 3, 2, 0xcfe7fc)
	case "component", "board", "circuit", "radio":
		for x := int32(2); x < 15; x += 4 {
			block(x, 3, 1, 10, 0xa0ada4)
		}
		block(1, 5, 14, 6, body)
		block(5, 6, 5, 3, 0x374839)
	case "cushion":
		block(1, 7, 14, 6, body)
		block(3, 5, 10, 3, body)
		block(3, 11, 10, 1, 0x6988a1)
	case "crystal", "led", "sign":
		block(4, 5, 8, 7, body)
		block(6, 3, 4, 3, body)
		if t.Kind == "crystal" || time.Now().UnixMilli()/550%2 == 0 {
			block(6, 5, 2, 5, 0xe2edcf)
		}
	default:
		block(2, 6, 12, 7, body)
		block(4, 4, 8, 2, body)
		block(4, 7, 5, 1, 0xd4dacf)
	}
	if t.Locked {
		block(11, 2, 3, 4, 0x72cfe7)
	}
}
