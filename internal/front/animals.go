package front

import (
	"image/color"
	"math"

	"collar.pet/familiar/internal/familiar"
)

// animalDesign holds the proportions of one species in 128ths of a cell.
type animalDesign struct {
	coat                                 [7]uint32 // primary, secondary, muzzle, ears, paws, tail tip, eyes
	chest, waist, hip, limb, height      float32
	head, muzzle, ear, tail, brush, gait float32
	tailLift, tailCurl                   float64
	ears, markings                       string
}

var illustratedAnimals = map[string]animalDesign{
	"wolf":         {[7]uint32{0x93a3b8, 0x596a84, 0xf1e6d0, 0xd29a96, 0x5c6a83, 0xdfe4e2, 0xe0a94f}, 13.6, 10.6, 11.4, 4.2, 32, 14, 11.5, 13, 37, 8.4, 1, .42, .1, "pointed", "ruff"},
	"fox":          {[7]uint32{0xe2874a, 0xb9573a, 0xfff0d6, 0xc98080, 0x4d3942, 0xfff0d6, 0xc98a3a}, 11, 8.6, 9.6, 3.3, 28, 13, 12, 16.5, 39, 9.2, 1.1, .2, -.25, "pointed", "bibs"},
	"cat":          {[7]uint32{0xb59276, 0x765548, 0xf6e2c6, 0xdca3a0, 0xd9bd9d, 0x6b4d45, 0x86b878}, 10.4, 9.2, 10.4, 3.3, 25, 13.6, 4.2, 11.5, 36, 3.5, .85, -.75, -.75, "pointed", "tabby"},
	"dragon":       {[7]uint32{0x62ab8e, 0x3f6f86, 0xeed99b, 0xe59a98, 0x3c747b, 0xe0a0a4, 0xf0b346}, 13, 11.4, 12.6, 4.4, 28, 14, 9.5, 10, 39, 6.6, .78, .5, -.95, "horned", "scales"},
	"sabertooth":   {[7]uint32{0xc9955f, 0x855f50, 0xf7e2c2, 0xc18680, 0xb88a62, 0x7e5a49, 0xe2a540}, 15.6, 12.6, 12.6, 5.4, 31, 14.6, 7, 6.4, 13, 4.6, .72, .2, -.6, "round", "saber"},
	"snow-leopard": {[7]uint32{0xd5dcdf, 0x68748a, 0xfaf5ea, 0xcf9fa6, 0xc1cbd2, 0x6d778c, 0x6fa9bd}, 12, 10.4, 11.4, 4.6, 27, 13.4, 5, 5.6, 39, 6.6, .88, .55, -1.2, "round", "rosettes"},
	"panther":      {[7]uint32{0x4b4a66, 0x2f3049, 0x7d7898, 0x94788f, 0x3c3a53, 0x37364f, 0xf0cd62}, 11.8, 9.6, 11, 4, 29, 13, 5.4, 5.4, 38, 3.5, .9, .5, -1.25, "round", "shadow"},
	"cheetah":      {[7]uint32{0xe9bb72, 0x67473c, 0xfdebc4, 0xcb8a7e, 0xdca964, 0x67473c, 0xb06f36}, 10.8, 8.2, 9.6, 3.2, 35, 11.8, 5, 5, 37, 3.4, 1.4, .5, -1.05, "round", "spots"},
	"dog":          {[7]uint32{0xd6a67d, 0x8a5c4c, 0xfaead0, 0xc08a86, 0xf6e4c4, 0xf6e4c4, 0x6e4637}, 12.4, 10.6, 11.4, 4.2, 28, 13.8, 7.6, 15, 27, 4.2, 1.05, -.6, -.55, "floppy", "patches"},
}

// animalPose places the joints. Paws are ordered near hind, near fore, far
// hind, far fore.
type animalPose struct {
	hip, waist, chest, head, tailRoot artPoint
	paws                              [4]artPoint
	limp                              float32
	tilt                              float64
	tailLift, tailCurl, tailWag       float64
	curled, closed, blush, smile      bool
	earBack                           float32
	grounded                          bool
	shadow                            float32
}

const artFloor = float32(111)

func (a animalDesign) stance() animalPose {
	y := artFloor - a.height
	p := animalPose{
		hip: pt(47, y+1), chest: pt(77, y), head: pt(92, y-a.chest*.55-a.head*.95),
		tailLift: a.tailLift, tailCurl: a.tailCurl, tailWag: .12, grounded: true, shadow: 37,
	}
	paw := artFloor - a.limb*.95
	p.paws = [4]artPoint{pt(43, paw), pt(80, paw), pt(53, paw-1), pt(88, paw-1)}
	p.waist = p.hip.to(p.chest, .5).add(pt(0, .5))
	return p
}

func posedAnimal(a animalDesign, k artKey) animalPose {
	p := a.stance()
	turn := float64(k.phase) / float64(k.phases)
	wave := func(speed, offset float64) float32 { return float32(math.Sin(2 * math.Pi * (turn*speed + offset))) }
	osc := wave(1, 0)
	paw := p.paws[0].y
	shift := func(dx, dy float32, points ...*artPoint) {
		for _, q := range points {
			*q = q.add(pt(dx, dy))
		}
	}
	lower := func(front, back float32) {
		shift(0, front, &p.chest, &p.head)
		shift(0, back, &p.hip)
	}
	p.closed = k.phases >= 8 && k.phase == k.phases-1
	switch k.action {
	case "walk", "carry", "run", "stalk":
		stride, beats := 8.5*a.gait, [4]float64{0, .25, .5, .75}
		if k.action == "run" {
			stride, beats = 14*a.gait, [4]float64{0, .5, .12, .62}
			stride = min(stride, 17)
		}
		if k.action == "stalk" {
			stride = 6
		}
		for i, beat := range beats {
			forward, lift := gaitStep(-turn, beat, stride)
			p.paws[i] = p.paws[i].add(pt(forward, -lift))
		}
		p.closed = false
		switch k.action {
		case "run":
			lower(-2-osc*2.2, -2+osc*2.2)
			shift(1+osc*1.5, 3, &p.head)
			shift(1+osc*1.5, 0, &p.chest)
			p.tailLift, p.tailCurl, p.tailWag = p.tailLift*.3-.1, p.tailCurl*.5, .12
			p.earBack, p.shadow = .7, 33
			p.smile = true
		case "stalk":
			lower(11+wave(2, 0)*.5, 8+wave(2, .25)*.7)
			shift(6, 7, &p.head)
			p.tilt = -.08
			p.tailLift, p.tailCurl, p.tailWag = .12, -.25, .2
			p.earBack = -.15
		default:
			lower(-wave(2, .1)*.8, -wave(2, .35)*.8)
			shift(0, -wave(2, 0)*.8, &p.head)
			p.tilt = float64(wave(2, .2)) * .03
		}
	case "sit", "greet":
		p.hip = pt(52, artFloor-a.hip-1)
		p.chest = pt(70, artFloor-a.height*.92-3+osc*.4)
		p.head = pt(79, p.chest.y-a.chest*.6-a.head*.9+osc*.7)
		p.paws = [4]artPoint{pt(66, paw), pt(79, paw), pt(62, paw-1), pt(85, paw-1)}
		p.tailLift, p.tailCurl, p.tailWag = .55, -.8, .08
		if k.action == "greet" {
			p.paws[1] = pt(97+osc*1.5, p.chest.y+2-wave(2, 0)*4)
			p.tilt, p.smile = .06, true
			p.tailWag = .35
		}
	case "rest":
		p.hip = pt(45, artFloor-a.hip+osc*.3)
		p.chest = pt(73, artFloor-a.chest-1-osc*.5)
		p.head = pt(87, p.chest.y-a.head*.95-3-osc*.6)
		p.paws = [4]artPoint{pt(60, paw+.5), pt(98, paw+.5), pt(58, paw), pt(104, paw-.5)}
		p.tailLift, p.tailCurl, p.tailWag = .5, -.7, .05
	case "sleep":
		breath := osc * .7
		p.hip = pt(49, artFloor-a.hip-1.5-breath)
		p.chest = pt(68, artFloor-a.chest*.95-1-breath*.6)
		p.head = pt(85, artFloor-a.head*1.08+osc*.25)
		if a.markings == "saber" {
			p.head.y -= 5 // Room for the fangs.
		}
		p.paws = [4]artPoint{pt(62, paw+.5), pt(90, paw+.8), pt(60, paw), pt(96, paw+.6)}
		p.tilt, p.earBack = -.1, .35
		p.closed, p.curled = true, true
	case "eat":
		chew := wave(3, 0)
		lower(5, 0)
		p.head = pt(94, artFloor-a.head*.95-6+chew*1.1)
		p.tilt = -.42 + float64(chew)*.05
		p.closed = chew > .2
		p.tailWag = .3
	case "collect", "work":
		lower(6, -1)
		p.head = pt(94, artFloor-a.head-13+osc*3)
		p.tilt = -.3
		p.paws[1] = p.paws[1].add(pt(6+osc*4, -max(0, osc)*7))
		p.paws[3] = p.paws[3].add(pt(5-osc*4, -max(0, -osc)*7))
	case "gift":
		lower(3, 0)
		shift(2, 5+osc*1.5, &p.head)
		p.tilt, p.tailWag, p.smile = -.12, .35, true
	case "play", "wiggle":
		hop := max(0, osc)
		if k.action == "wiggle" {
			hop = 0
		}
		lower(13-hop*7, -1-hop*3)
		shift(4, 6-hop*2, &p.head)
		p.paws[1], p.paws[3] = p.paws[1].add(pt(11, 0)), p.paws[3].add(pt(12, 0))
		p.tailLift, p.tailCurl, p.tailWag = -.75, .2, .4
		p.tilt, p.smile = .05, true
		if k.action == "wiggle" {
			shift(wave(2, 0)*2.6, 0, &p.hip)
			p.tailLift, p.tailWag, p.smile = -.25, .45, false
			p.tilt = -.04
		}
	case "pounce":
		p.hip, p.chest = pt(45, artFloor-a.height+2), pt(74, artFloor-a.height-14)
		p.head = pt(92, p.chest.y-a.head*.62-3)
		p.paws = [4]artPoint{pt(27, 104), pt(102, p.chest.y+13), pt(33, 107), pt(108, p.chest.y+5)}
		p.tilt, p.earBack, p.smile = -.08, .4, true
		p.tailLift, p.tailCurl = .35, -.3
		p.grounded = false
	case "held":
		p = a.dangling(float64(k.swing*swingSteps)*math.Pi/180+float64(osc)*.03, osc)
	case "happy":
		lower(-max(0, osc)*2, 0)
		p.tailLift, p.tailWag = p.tailLift-.35, .5
		p.closed, p.smile, p.blush = true, true, true
	case "purr":
		lower(2+osc*.5, 0)
		shift(1+osc*1.2, 1+osc*.8, &p.head)
		p.tilt = .16 + float64(osc)*.05
		p.closed, p.smile, p.blush = true, true, true
		p.tailLift, p.tailWag, p.earBack = p.tailLift-.3, .28, .45
	default:
		lower(osc*.45, osc*.2)
		shift(0, osc*.5, &p.head)
	}
	if k.action != "held" {
		p.waist = p.hip.to(p.chest, .5).add(pt(0, .5))
		if k.action == "run" {
			p.waist.y += osc * 2
		}
		p.tailRoot = p.hip.add(pt(-a.hip*.72, -a.hip*.3))
	}
	return p
}

// dangling hangs the whole skeleton from the scruff. Joints further down lag
// behind, so the body bends like something soft and slightly offended.
func (a animalDesign) dangling(swing float64, osc float32) animalPose {
	hang := func(from artPoint, length float32, angle float64) artPoint {
		return from.add(pt(float32(math.Sin(angle))*length, float32(math.Cos(angle))*length))
	}
	p := animalPose{earBack: 1, limp: 1, tailWag: .1}
	neck := hang(scruffAt, a.chest*.75+5, swing*.6)
	p.chest = hang(neck, 11, swing-.12)
	p.waist = hang(p.chest, 13.5, swing*1.15-.3)
	p.hip = hang(p.waist, 12.5, swing*1.3-.16)
	p.head = scruffAt.add(pt(a.head*.95+3, a.head*.5+4)).add(pt(float32(swing)*4, float32(swing)*-3))
	p.tilt = -.16 + swing*.35
	kick := osc * 2.4
	p.paws = [4]artPoint{
		hang(p.hip, a.limb*3+9, swing*1.2+.62).add(pt(kick, -max(0, kick))),
		hang(p.chest, a.limb*2+13, swing*.9+1.02).add(pt(-kick*.5, 0)),
		hang(p.hip, a.limb*3+8, swing*1.2+.95).add(pt(-kick, -max(0, -kick))),
		hang(p.chest, a.limb*2+13, swing*.9+1.32).add(pt(kick*.5, 0)),
	}
	p.tailRoot = p.hip.add(pt(-a.hip*.45, a.hip*.45))
	// Tail headings are measured from horizontal, pointing left.
	p.tailLift, p.tailCurl = 1.32-swing*1.2, .18
	return p
}

func renderAnimal(k artKey) artFrame {
	a := animalArt(k.species)
	colors := animalColors(a, familiar.Resident{Species: k.species, Appearance: k.appearance, Palette: k.palette})
	base, detail, cream, inner, sock, tip, iris := colors[0], colors[1], colors[2], colors[3], colors[4], colors[5], colors[6]
	p := posedAnimal(a, k)
	osc := math.Sin(2 * math.Pi * float64(k.phase) / float64(k.phases))
	d := illustration(k.size)
	g := &animalRig{d: d, w: k.size, painted: make([]float32, k.size*k.size),
		ink: tone(base, rgb(0x1c2033), 80), light: tone(base, rgb(0xfff6e0), 82)}
	if p.grounded && k.size >= 48 {
		for i := range 4 {
			d.oval(66, artFloor-.4, p.shadow+4-float32(i)*5, 3.6-float32(i)*.7, color.NRGBA{16, 20, 36, 17})
		}
	}
	far := tone(base, tone(detail, rgb(0x23263c), 35), 50)

	leg := func(i int, fill color.NRGBA) bodyPart {
		paw, hind := p.paws[i], i%2 == 0
		r := a.limb
		var joints []artPoint
		var radii []float32
		switch {
		case hind && p.limp > 0:
			root := p.hip.add(pt(2, 1))
			knee := root.to(paw, .5).add(pt(2.5, -2))
			joints, radii = []artPoint{root, knee, paw}, []float32{a.hip * .66, r * 1.25, r * .86}
		case hind:
			root := p.hip.add(pt(1, 2))
			knee := pt(root.to(paw, .45).x+4.5, root.to(paw, .5).y)
			hock := paw.add(pt(-3.4, -min(8.5, max(3, (paw.y-root.y)*.34))))
			if paw.x > root.x+8 {
				hock = root.to(paw, .72).add(pt(0, 1))
			}
			joints, radii = []artPoint{root, knee, hock, paw}, []float32{a.hip * .74, r * 1.55, r * .84, r * .86}
		default:
			root := p.chest.add(pt(3, a.chest*.28))
			elbow := root.to(paw, .5).add(pt(-1.6, 0))
			if p.limp > 0 {
				elbow = root.to(paw, .52).add(pt(1, 2.5))
			}
			joints, radii = []artPoint{root, elbow, paw}, []float32{r * 1.5, r * 1.05, r * .86}
		}
		toe := pt(r*.62, 0)
		if p.limp > 0 {
			toe = pt(r*.3, r*.6)
		}
		if !p.grounded && p.limp == 0 && hind {
			toe = pt(-r*.5, r*.3)
		}
		foot := blob{paw, paw.add(toe), r * .95, r * .88}
		part := bodyPart{blobs: append(tube(joints, radii), foot), fill: fill}
		s := sock
		if i >= 2 {
			s = tone(sock, g.ink, 26)
		}
		ankle := joints[len(joints)-2].to(paw, .55)
		part.markings = []marking{{[]blob{{ankle, paw, r * .7, r * 1.6}, ball(paw.add(toe), r*1.6)}, s, 1}}
		return part
	}

	tail := a.tailPart(p, float32(osc), base, detail, tip)
	neckR := a.chest * .74
	throat := p.chest.to(p.head, .55)
	body := bodyPart{fill: base, blobs: tube([]artPoint{p.hip, p.waist, p.chest}, []float32{a.hip, a.waist, a.chest})}
	body.blobs = append(body.blobs, tube([]artPoint{p.chest, throat, p.head.add(pt(-2, 1))}, []float32{a.chest * .92, neckR, a.head * .72})...)
	if p.limp > 0 {
		// Loose skin gathers in a little peak where it is being held.
		body.blobs = append(body.blobs, blob{scruffAt.add(pt(0, 1)), p.chest.to(scruffAt, .45), 2.4, a.chest * .7})
	}
	if a.markings == "ruff" || a.markings == "bibs" || a.markings == "rosettes" || a.markings == "saber" {
		front := p.chest.add(pt(a.chest*.62, a.chest*.1))
		body.blobs = append(body.blobs,
			blob{front.add(pt(-3, -6)), front.add(pt(a.chest*.34, 1)), 5, .7},
			blob{front.add(pt(-3, -1)), front.add(pt(a.chest*.22, 7)), 5, .7})
	}
	body.markings = a.coatMarkings(p, base, detail, cream)

	near := [2]bodyPart{leg(0, base), leg(1, base)}
	if a.markings == "ruff" {
		for i := range near {
			near[i].markings[0].alpha = .9
		}
	}
	parts := []bodyPart{tail, leg(2, far), leg(3, far), body}
	if a.markings == "scales" {
		parts = append(parts, a.wing(p, detail, inner, float32(osc)))
	}
	if p.curled {
		// Asleep, the brush wraps around in front of the paws.
		parts = append(parts[1:], near[0], near[1])
	} else {
		parts = append(parts, near[0], near[1])
	}
	head := a.headParts(p, k, base, detail, cream, inner)
	outlined := append(append([]bodyPart{}, parts...), head...)
	if p.curled {
		outlined = append(outlined, tail)
	}
	g.outline(outlined...)
	for _, part := range parts {
		g.paint(part)
	}
	g.collar(p, k.collar, neckR)
	for _, part := range head {
		g.paint(part)
	}
	mouth := a.face(g, p, k, cream, inner, iris, detail)
	if p.curled {
		g.paint(tail)
	}
	if k.action == "eat" {
		d.snack(min(114, mouth.x+2), artFloor+1, float32(max(0, osc)), rgb(0x4d3230))
	}
	return artFrame{d.finish(), mouth}
}

func (a animalDesign) tailPart(p animalPose, wave float32, base, detail, tip color.NRGBA) bodyPart {
	var points []artPoint
	if p.curled {
		reach := min(a.tail, 39)
		points = tubePoints([]artPoint{p.hip.add(pt(-a.hip*.75, 1)), pt(p.hip.x-a.hip*.75, artFloor-a.brush*.9-2),
			pt(p.hip.x+reach*.18, artFloor-a.brush*.85), pt(p.hip.x+reach*.6, artFloor-a.brush*.8+wave*.4)}, 4)
	} else {
		floor := artFloor
		if p.limp > 0 {
			floor = 129
		}
		// Curl a long tail tighter, then shorten it, until it fits the cell at
		// both ends of its wag.
		length, curl := a.tail, p.tailCurl
		room := float32(124) - a.brush*.75
		if a.markings == "scales" {
			room -= 9 // The arrow tip.
		}
		for range 24 {
			left, low := float32(128), float32(0)
			for _, side := range [...]float32{-1, 1} {
				for _, q := range tailSpine(p.tailRoot, floor, side, length, p.tailLift, curl, p.tailWag) {
					left, low = min(left, q.x), max(low, q.y)
				}
			}
			if left > a.brush*.75+5 && low < room {
				break
			}
			if curl > -2.6 && p.limp == 0 && a.brush < 8 {
				curl -= .22
			} else {
				length *= .95
			}
		}
		spine := tailSpine(p.tailRoot, floor, wave, length, p.tailLift, curl, p.tailWag)
		points = spine[:]
	}
	n := len(points)
	radius := func(i int) float32 {
		t := float32(i) / float32(n-1)
		switch a.markings {
		case "ruff", "bibs":
			// A brush: slim root, full middle and a soft point.
			return a.brush * (.42 + .62*float32(math.Sin(math.Pi*math.Pow(float64(t), .8)*.86))) * min(1, (1.03-t)*4.2)
		case "scales":
			return a.brush * (1.05 - .78*t)
		case "rosettes":
			return a.brush * (.78 + .22*float32(math.Sin(math.Pi*float64(t))))
		}
		return a.brush * (1.08 - .2*t)
	}
	part := bodyPart{fill: base}
	var end []blob
	for i := 1; i < n; i++ {
		b := blob{points[i-1], points[i], radius(i - 1), radius(i)}
		part.blobs = append(part.blobs, b)
		if i > n*7/10 {
			b.r, b.s = b.r+1, b.s+1
			end = append(end, b)
		}
	}
	if a.markings == "rosettes" || a.markings == "spots" || a.markings == "tabby" {
		for i := 3; i < n*7/10; i += 2 {
			part.markings = append(part.markings, marking{[]blob{{points[i], points[i].to(points[i+1], .45), a.brush, a.brush}}, detail, .8})
		}
	}
	if a.markings == "ruff" {
		part.markings = append(part.markings, marking{part.blobs[2 : n/2], tone(base, detail, 40), .7})
	}
	part.markings = append(part.markings, marking{end, tip, 1})
	if a.markings == "scales" {
		q, r := points[n-1], points[n-2]
		along := pt(q.x-r.x, q.y-r.y)
		side := pt(-along.y, along.x)
		part.sheets = [][]artPoint{{q.add(pt(along.x*2.4, along.y*2.4)), q.add(pt(side.x*1.7, side.y*1.7)), r, q.add(pt(-side.x*1.7, -side.y*1.7))}}
	}
	return part
}

func tubePoints(joints []artPoint, scale int) []artPoint {
	points := []artPoint{joints[0]}
	for i, b := range tube(joints, make([]float32, len(joints))) {
		if i%(6/max(1, scale)) == 0 {
			points = append(points, b.b)
		}
	}
	return points
}

func (a animalDesign) coatMarkings(p animalPose, base, detail, cream color.NRGBA) []marking {
	// Offsets follow the spine, so markings bend with the body.
	along := func(t, side float32) artPoint {
		from, to := p.hip, p.waist
		if t > .5 {
			from, to, t = p.waist, p.chest, t-.5
		}
		dx, dy := to.x-from.x, to.y-from.y
		length := max(1, float32(math.Hypot(float64(dx), float64(dy))))
		return from.to(to, t*2).add(pt(-dy/length*side, dx/length*side))
	}
	bellyTone := tone(base, cream, 62)
	belly := marking{tube([]artPoint{along(.02, a.hip*1.05), along(.5, a.waist*1.05), along(1, a.chest*.98)}, []float32{a.hip * .35, a.waist * .42, a.chest * .5}), bellyTone, .85}
	saddle := func(depth float32, alpha float32) marking {
		return marking{tube([]artPoint{along(-.1, -a.hip*.98), along(.3, -a.waist*1.12), along(.7, -a.waist*1.12), along(1, -a.chest*.98), p.chest.to(p.head, .5).add(pt(-a.chest*.75, -1))},
			[]float32{a.hip * depth, a.waist * depth, a.waist * depth, a.chest * depth, a.chest * .4}), detail, alpha}
	}
	bib := marking{[]blob{{p.chest.add(pt(a.chest*.95, a.chest*.35)), p.head.add(pt(a.head*.35, a.head*.9)), a.chest * .52, a.head * .42}}, cream, 1}
	switch a.markings {
	case "ruff":
		return []marking{belly, saddle(.5, .62), saddle(.26, .55), bib}
	case "bibs":
		return []marking{saddle(.28, .4), belly, bib}
	case "tabby":
		out := []marking{belly, saddle(.2, .8)}
		for i := range 4 {
			t := .1 + float32(i)*.24
			out = append(out, marking{[]blob{{along(t, -a.waist*1.2), along(t+.05, a.waist*.05), 2, .8}}, detail, .85})
		}
		return append(out, marking{bib.blobs, cream, .8})
	case "scales":
		out := []marking{{belly.blobs, cream, 1}, {bib.blobs, cream, 1}}
		return append(out, saddle(.25, .45))
	case "patches":
		return []marking{belly, {[]blob{ball(along(.22, -a.waist*.35), 8.6), ball(along(.42, -a.waist*.7), 6)}, detail, .95}, bib}
	case "saber":
		out := []marking{belly, saddle(.3, .5), bib}
		for i := range 5 {
			t := .06 + float32(i)*.2
			out = append(out, marking{[]blob{{along(t, -a.waist*.75), along(t+.03, -a.waist*.15), 1.4, .7}}, detail, .6})
		}
		return out
	}
	out := []marking{belly}
	if a.markings == "rosettes" {
		out = append(out, bib)
	}
	alpha, size := float32(.9), float32(1.75)
	if a.markings == "shadow" {
		alpha, size = .55, 1.9
		out[0].alpha = .35
	}
	if a.markings == "spots" {
		size = 1.3
		out = append(out, marking{bib.blobs, cream, .7})
	}
	for i, s := range [...][2]float32{{0, -.55}, {.02, .05}, {.17, -.75}, {.2, -.15}, {.33, .3}, {.36, -.5}, {.5, -.05}, {.53, -.75}, {.67, .32}, {.7, -.35}, {.84, -.72}, {.86, 0}, {1, -.45}, {1.02, .2}} {
		r := size + float32(i%3)*.35
		at := along(s[0], s[1]*a.waist)
		out = append(out, marking{[]blob{ball(at, r)}, detail, alpha})
		if a.markings == "rosettes" {
			out = append(out, marking{[]blob{ball(at.add(pt(.4, .3)), r*.48)}, tone(base, detail, 28), 1})
		}
	}
	return out
}

func (a animalDesign) wing(p animalPose, detail, inner color.NRGBA, osc float32) bodyPart {
	root := p.chest.add(pt(-6, -a.chest*.45))
	lean := float64(osc) * .05
	if p.limp > 0 {
		lean -= .75
	}
	at := func(x, y float32) artPoint { return root.add(pt(x, y).turned(lean)) }
	wrist, one, two, three := at(-7, -19), at(-25, -21), at(-27, -8), at(-17, 3)
	part := bodyPart{fill: detail,
		blobs:  append(tube([]artPoint{root, at(-1, -10), wrist}, []float32{3, 2.4, 1.8}), blob{wrist, one, 1.6, .7}),
		sheets: [][]artPoint{{root, wrist, one, at(-22, -12), two, at(-17, -4), three}},
	}
	part.markings = []marking{
		{[]blob{{at(-8, -13), at(-19, -16), 3.4, 2}, {at(-7, -7), at(-20, -8), 3.4, 1.8}, {at(-5, -2), at(-13, -.5), 2.4, 1.4}}, inner, .95},
		{tube([]artPoint{root, at(-1, -10), wrist, one}, []float32{2, 1.8, 1.4, .8}), detail, 1}}
	return part
}

// headParts returns the far ear, near ear and skull, in painting order.
func (a animalDesign) headParts(p animalPose, k artKey, base, detail, cream, inner color.NRGBA) []bodyPart {
	r := a.head
	at := func(x, y float32) artPoint { return p.head.add(pt(x*r, y*r).turned(p.tilt)) }
	twitch := float32(0)
	if k.phases >= 8 && (k.phase == 4 || k.phase == 5) && k.action != "held" {
		twitch = .12
	}
	skull := bodyPart{fill: base, blobs: []blob{
		ball(at(0, 0), r),
		{at(-.12, .3), at(.34, .3), r * .74, r * .62},
		{at(.3, .3), at(.62, .4).add(pt(a.muzzle, a.muzzle*.1).turned(p.tilt)), r * .56, r * .3},
	}}
	snout := at(.62, .4).add(pt(a.muzzle, a.muzzle*.1).turned(p.tilt))
	if a.markings == "ruff" || a.markings == "bibs" || a.markings == "saber" || a.markings == "rosettes" {
		// Cheek fur.
		skull.blobs = append(skull.blobs, blob{at(-.3, .45), at(-1.02, .86), r * .42, .7}, blob{at(-.15, .6), at(-.62, 1.22), r * .36, .7})
	}
	jaw := []blob{{at(.12, .78), snout.add(pt(0, r*.2)), r * .4, r * .3}, {at(-.35, .7), at(.2, .8), r * .34, r * .42}}
	switch a.markings {
	case "ruff":
		skull.markings = []marking{
			{[]blob{{at(-.75, -.75), at(.15, -.78), r * .62, r * .4}, {at(.1, -.62), at(.62, -.12), r * .3, r * .12}}, detail, .6},
			{append(jaw, blob{at(-.55, .75), at(-1, .9), r * .3, 1}), cream, 1},
			{[]blob{ball(at(.42, -.52), r*.13)}, cream, .9}}
	case "bibs":
		skull.markings = []marking{{append(jaw, blob{at(-.55, .72), at(-1, .9), r * .34, 1}), cream, 1}}
	case "tabby":
		skull.markings = []marking{{jaw, cream, 1}}
		for i := range 3 {
			x := -.38 + float32(i)*.32
			skull.markings = append(skull.markings, marking{[]blob{{at(x, -1), at(x+.08, -.55), 1.5, .8}}, detail, .85})
		}
		skull.markings = append(skull.markings, marking{[]blob{{at(-.95, .1), at(-.5, .16), 1.3, .7}, {at(-.9, .42), at(-.5, .4), 1.2, .6}}, detail, .7})
	case "scales":
		skull.markings = []marking{{jaw, cream, 1}, {[]blob{{at(-.7, -.8), at(.2, -.95), r * .4, r * .25}}, detail, .5}}
	case "patches":
		skull.markings = []marking{{[]blob{ball(at(.3, -.2), r*.5)}, detail, .85}, {jaw, cream, 1}, {[]blob{{at(.62, -.75), at(.85, .3), r * .12, r * .2}}, cream, 1}}
	case "shadow":
		skull.markings = []marking{{jaw, cream, .45}}
	default:
		skull.markings = []marking{{jaw, cream, 1}}
		for _, s := range [...]artPoint{{-.4, -.7}, {-.02, -.78}, {-.62, -.3}, {-.25, -.42}, {-.7, .12}} {
			skull.markings = append(skull.markings, marking{[]blob{ball(at(s.x, s.y), r*.09)}, detail, .85})
		}
	}

	ear := func(x, y, width, high float32, distant bool) bodyPart {
		fill, lining := base, inner
		if distant {
			fill, lining = tone(base, detail, 45), tone(inner, detail, 45)
		}
		back := p.earBack + twitch
		root := at(x, y)
		if a.ears == "round" {
			top := root.add(pt(-back*3, -high*(.55-.25*max(0, back))).turned(p.tilt))
			return bodyPart{fill: fill, blobs: []blob{{root, top, width, width * .92}}, markings: []marking{{[]blob{ball(top.add(pt(.7, .9)), width*.56)}, lining, 1}}}
		}
		lean := -.12 - back*.95
		top := root.add(pt(float32(math.Sin(float64(lean)))*high, -float32(math.Cos(float64(lean)))*high).turned(p.tilt))
		part := bodyPart{fill: fill, blobs: []blob{{root, root.to(top, .45), width, width * .7}, {root.to(top, .45), top, width * .7, .9}}}
		part.markings = []marking{{[]blob{{root.add(pt(1, 0)), root.to(top, .78).add(pt(.8, 0)), width * .56, .5}}, lining, 1}}
		if a.markings == "bibs" {
			part.markings = append(part.markings, marking{[]blob{{root.to(top, .82), top, width * .5, 3}}, rgb(0x4d3942), .9})
		}
		return part
	}
	horn := func(x, y float32, fill color.NRGBA) bodyPart {
		root := at(x, y)
		return bodyPart{fill: fill, blobs: tube([]artPoint{root, root.add(pt(-5, -8).turned(p.tilt)), root.add(pt(-13, -12).turned(p.tilt))}, []float32{3.2, 2.4, .8})}
	}
	switch a.ears {
	case "floppy":
		drop := p.earBack*2 + twitch*10
		root := at(-.42, -.5)
		flap := bodyPart{fill: detail, blobs: tube([]artPoint{root, at(-.78, -.12).add(pt(-drop, 0)), at(-.72, .62).add(pt(-drop, a.ear*.14))}, []float32{r * .3, r * .38, r * .34})}
		return []bodyPart{skull, flap}
	case "horned":
		return []bodyPart{horn(.12, -.78, tone(cream, detail, 30)), ear(-.72, -.4, r*.3, a.ear, false), skull, horn(-.32, -.78, cream)}
	case "round":
		return []bodyPart{ear(.3, -.78, r*.36, a.ear, true), skull, ear(-.5, -.72, r*.4, a.ear, false)}
	}
	return []bodyPart{ear(.28, -.6, r*.38, a.ear*1.05, true), skull, ear(-.42, -.56, r*.44, a.ear*1.12, false)}
}

func (a animalDesign) face(g *animalRig, p animalPose, k artKey, cream, inner, iris, detail color.NRGBA) artPoint {
	r := a.head
	at := func(x, y float32) artPoint { return p.head.add(pt(x*r, y*r).turned(p.tilt)) }
	ink := tone(g.ink, rgb(0x141626), 55)
	snout := at(.62, .4).add(pt(a.muzzle, a.muzzle*.1).turned(p.tilt))
	near := func(o artPoint, x, y float32) artPoint { return o.add(pt(x, y).turned(p.tilt)) }

	nose := near(snout, r*.18, -r*.14)
	g.spot(ink, blob{near(nose, -1.1, 0), near(nose, .7, 0), 2.1, 1.8})
	g.spot(color.NRGBA{255, 255, 255, 130}, ball(near(nose, -.3, -.9), .62))

	lip := near(snout, r*.08, r*.13)
	line := tone(ink, cream, 22)
	corner := at(.42, .72)
	if p.limp > 0 {
		// Mouth turned down, brow lowered.
		g.stroke(line, 1.15, lip, lip.to(corner, .5).add(pt(0, -.6)), corner.add(pt(0, 2.4)))
	} else if p.smile {
		g.stroke(line, 1.15, lip, lip.to(corner, .55).add(pt(0, 1.8)), corner.add(pt(-1, -1.6)))
	} else {
		g.stroke(line, 1.1, lip, lip.to(corner, .55).add(pt(0, 1.3)), corner)
	}
	if a.markings == "saber" {
		for _, x := range [...]float32{-5.4, -.8} {
			root := near(snout, x, r*.2)
			fang := []blob{{root, near(root, -.8, 9), 1.7, .5}}
			for i, v := range g.coverage(fang, nil, .9) {
				g.dab(i, ink, v)
			}
			g.spot(rgb(0xfff6e0), fang...)
		}
	}
	if a.markings == "tabby" || a.markings == "rosettes" || a.markings == "shadow" || a.markings == "spots" || a.markings == "saber" {
		if g.w >= 64 {
			whisker := color.NRGBA{255, 250, 240, 150}
			root := near(snout, -a.muzzle*.55, r*.02)
			g.stroke(whisker, .6, root, near(root, -7, -.6), near(root, -14, .8))
			g.stroke(whisker, .6, near(root, 0, 1.8), near(root, -7, 2.8), near(root, -13, 5))
		}
	}

	eye := at(.3, -.06)
	if a.markings == "spots" {
		g.stroke(detail, 1.7, near(eye, 2.6, 2), near(eye, 4, 5.5), near(snout, -a.muzzle*.45, r*.16))
	}
	if p.closed {
		bend := float32(-2.6)
		if k.action == "sleep" || k.action == "eat" {
			bend = 2.2
		}
		g.stroke(ink, 1.7, near(eye, -3.7, 0), near(eye, 0, bend), near(eye, 3.6, .2))
	} else {
		w, h := r*.225, r*.31
		if p.limp > 0 || k.action == "stalk" || k.action == "wiggle" {
			h *= .84
		}
		tall := func(at artPoint, w, h float32) blob {
			return blob{near(at, 0, -(h - w)), near(at, 0, h-w), w, w}
		}
		g.spot(ink, tall(eye, w+.95, h+.95))
		g.spot(iris, tall(eye, w, h))
		g.spot(tone(iris, ink, 45), blob{near(eye, 0, -h*.7), near(eye, 0, -h*.45), w * .8, w * .8})
		pupil := w * .62
		if a.markings == "tabby" || a.markings == "scales" {
			pupil = w * .4
		}
		g.spot(ink, tall(near(eye, w*.18, 0), pupil, h*.72))
		g.spot(color.NRGBA{255, 255, 255, 245}, ball(near(eye, -w*.12, -h*.42), 1.15))
		g.spot(color.NRGBA{255, 255, 255, 150}, ball(near(eye, w*.45, h*.42), .6))
		if p.limp > 0 {
			g.stroke(ink, 1.9, near(eye, -4.6, -h-1.4), near(eye, 0, -h+.5), near(eye, 4.4, -h+2.6))
		} else if k.action == "stalk" || k.action == "wiggle" || k.action == "pounce" {
			g.stroke(ink, 1.5, near(eye, -4, -h-1.6), near(eye, 0, -h-.4), near(eye, 3.8, -h+.8))
		}
	}
	if p.blush {
		g.spot(color.NRGBA{238, 112, 124, 105}, blob{at(.0, .42), at(.2, .44), 2.5, 2.5})
	}
	return near(snout, 0, r*.3)
}

func (g *animalRig) collar(p animalPose, worn familiar.Collar, neck float32) {
	c := makeCollar(worn)
	if c.style == "" || c.style == "none" {
		return
	}
	middle := p.chest.to(p.head, .5)
	dx, dy := p.head.x-p.chest.x, p.head.y-p.chest.y
	length := max(1, float32(math.Hypot(float64(dx), float64(dy))))
	side := pt(-dy/length, dx/length)
	back, front := middle.add(pt(-side.x*neck*1.25, -side.y*neck*1.25)), middle.add(pt(side.x*neck*1.25, side.y*neck*1.25))
	sag := middle.add(pt(-dx/length*2.4, -dy/length*2.4))
	band := func(c color.NRGBA, width, up float32) {
		lift := pt(dx/length*up, dy/length*up)
		for i, v := range g.coverage(tube([]artPoint{back.add(lift), sag.add(lift), front.add(lift)}, []float32{width, width, width}), nil, 0) {
			g.dab(i, c, v*g.painted[i])
		}
	}
	band(g.ink, 3.3, 0)
	band(c.primary, 2.4, 0)
	band(c.secondary, .75, .9)
	if c.style == "cyber" || c.style == "studded" {
		dot := c.glow
		if c.style == "studded" {
			dot = c.buckle
		}
		for i := range 4 {
			t := .22 + float32(i)*.19
			q := back.to(front, t)
			bow := float32(math.Sin(math.Pi * float64(t)))
			g.spot(dot, ball(q.add(pt(-dx/length*2.4*bow, -dy/length*2.4*bow)), 1.05))
		}
	}
	tag := back.to(front, .8).add(pt(0, 5))
	outline := func(blobs ...blob) {
		for i, v := range g.coverage(blobs, nil, .9) {
			g.dab(i, g.ink, v)
		}
		g.spot(c.buckle, blobs...)
	}
	switch c.tag {
	case "circle":
		outline(ball(tag, 2.9))
	case "diamond":
		outline(blob{tag, tag.add(pt(0, 3)), 2.4, .3}, blob{tag, tag.add(pt(0, -3)), 2.4, .3})
	case "heart":
		outline(blob{tag.add(pt(-1.5, -.8)), tag.add(pt(0, 3)), 1.8, .4}, blob{tag.add(pt(1.5, -.8)), tag.add(pt(0, 3)), 1.8, .4})
	}
}

// tailSpine integrates a chain of fixed-length segments so wagging bends
// around the rump and never stretches the tail. Headings point left; a
// positive lift angles down.
func tailSpine(root artPoint, floor, wave, length float32, lift, curl, wag float64) [13]artPoint {
	var points [13]artPoint
	points[0] = root
	step := float64(length) / float64(len(points)-1)
	for i := 1; i < len(points); i++ {
		u := (float64(i) - .5) / float64(len(points)-1)
		heading := lift + curl*u + float64(wave)*wag*(.3+u)
		last := points[i-1]
		heading = min(heading, math.Asin(max(-1, min(1, float64(floor-6-last.y)/step))))
		points[i] = last.add(pt(-float32(math.Cos(heading)*step), float32(math.Sin(heading)*step)))
	}
	return points
}
