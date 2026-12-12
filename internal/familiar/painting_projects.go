package familiar

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const pigmentCoverage = 8

type PaintingProgress struct {
	Artist                             string
	Width, Height, Completed, Required int
	Planning                           bool
}

type PaintingDraft struct {
	House, Canvas, Token string
	Reserve              string `json:",omitempty"`
	Width, Height        int
	Coverage             int `json:",omitempty"`
	Passes, Required     int
	Budget               Pigment
	Colours              map[string]int `json:",omitempty"`
	PlanUntil, Next      int64
	Plan                 *DrawingPlan `json:",omitempty"`
}

func paintingDimensions(t Toy) (int, int) {
	if t.PixelHeight == 0 {
		return t.PixelSize, t.PixelSize
	}
	return t.PixelSize, t.PixelHeight
}

// The existing ledger holds whole channel units. The remainder holds eighths,
// allowing old households and older backups to retain their original balance.
func paintBalance(d *Durable) (balance Pigment) {
	for i, value := range d.Pigments {
		balance[i] = value*pigmentCoverage + d.PigmentRemainder[i]
	}
	return balance
}

func setPaintBalance(d *Durable, balance Pigment) {
	reconcileColours(d, balance)
	for i, value := range balance {
		d.Pigments[i], d.PigmentRemainder[i] = value/pigmentCoverage, value%pigmentCoverage
	}
}

func creditPaint(d *Durable, credit Pigment) bool {
	balance := paintBalance(d)
	for i, amount := range credit {
		reserved := int64(0)
		for _, project := range d.PaintingDrafts {
			if project.Reserve == "" {
				reserved += project.Budget[i]
			}
		}
		if amount < 0 || balance[i] < 0 || balance[i]+reserved > pigmentCoverage*pigmentLimit-amount {
			return false
		}
		balance[i] += amount
	}
	setPaintBalance(d, balance)
	return true
}

func paintingInvestment(t Toy) (Pigment, error) {
	w, h := paintingDimensions(t)
	if t.Kind != "painting" || t.PixelSource != "original painting" || !validCanvas(w, h) {
		return Pigment{}, errors.New("choose a painting with a recorded pigment investment")
	}
	raw, err := paintingRGB(t)
	if err != nil {
		return Pigment{}, errors.New("invalid painting image")
	}
	raster := imagePigment(raw)
	if t.PaintInvestment != nil {
		for _, value := range *t.PaintInvestment {
			if value < 0 || value > int64(w*h*channelUnit*pigmentCoverage) {
				return Pigment{}, errors.New("invalid painting pigment investment")
			}
		}
		return *t.PaintInvestment, nil
	}
	if w != paintSize || h != paintSize || t.PixelHeight != 0 {
		return Pigment{}, errors.New("unrecorded pigment investment")
	}
	// v0.4.13 only produced 16×16 paintings and debited their exact
	// displayed RGB channel sums at onefold coverage.
	for i := range raster {
		raster[i] *= pigmentCoverage
	}
	return raster, nil
}

func paintingCanvas(f Familiar, balance Pigment) (width, height, passes int) {
	supply := balance[0] + balance[1] + balance[2]
	switch {
	case supply >= 64*48*360 && (taste(f, "collect") >= 14 || character(f, "ambitious", "ehrgeizig")):
		return 64, 48, 6
	case supply >= 48*32*360 && character(f, "outdoor", "nature", "natur", "curious", "neugierig"):
		return 48, 32, 4
	case supply >= 32*32*360:
		return 32, 32, 3
	default:
		return 16, 16, 2
	}
}

func artProviderEnabled(cfg ModelConfig, f Familiar) bool {
	return cfg.Background && cfg.Engine != "" && f.mind().Inference != "off" && f.mind().Inference != "remote" &&
		(loopbackModel(cfg.URL) || cfg.SharePrivateContext)
}

func startPainting(d *Durable, p Project, f *Familiar, l *Life, canvas Toy) {
	for _, draft := range d.PaintingDrafts {
		if draft.House == p.ID {
			interruptWork(d, f.ID)
			return
		}
	}
	scope := ""
	if canUsePigments(d, f.ID, p.ID) {
		v := pigmentReserve(d, p.ID).Balance
		if v[0]+v[1]+v[2] >= pigmentCoverage*8*channelUnit {
			scope = p.ID
		}
	}
	ledger := reserveWithDrafts(d, scope)
	balance := paintBalance(&ledger)
	if balance[0]+balance[1]+balance[2] < pigmentCoverage*8*channelUnit || d.PaintingDrafts[f.ID].Canvas != "" {
		interruptWork(d, f.ID)
		return
	}
	w, h, passes := paintingCanvas(*f, balance)
	settings := canvasSettings(d)
	supply := balance[0] + balance[1] + balance[2]
	for _, side := range []int{64, 128, 256, 512, 1024} {
		if side <= settings.MaxSquare && supply >= paintAreaCost(int64(side*side*180), settings.Coverage) {
			w, h, passes = side, side, 6+side/128
		}
	}
	draft := PaintingDraft{House: p.ID, Reserve: scope, Canvas: canvas.ID, Token: id(), Width: w, Height: h, Required: passes, Coverage: settings.Coverage, Next: now() + 3}
	for i := range balance {
		draft.Budget[i] = min(balance[i], paintAreaCost(int64(w*h*channelUnit), settings.Coverage))
		balance[i] -= draft.Budget[i]
	}
	if artProviderEnabled(d.Config.Model, *f) {
		draft.PlanUntil = now() + 50
	}
	interruptWork(d, f.ID)
	canvas = d.Objects[canvas.ID]
	canvas.ReservedFor = draft.Token
	d.Objects[canvas.ID] = canvas
	if d.PaintingDrafts == nil {
		d.PaintingDrafts = map[string]PaintingDraft{}
	}
	exactBefore := maps.Clone(ledger.FragmentColours)
	setPaintBalance(&ledger, balance)
	for key, n := range exactBefore {
		if reserved := n - ledger.FragmentColours[key]; reserved > 0 {
			if draft.Colours == nil {
				draft.Colours = map[string]int{}
			}
			draft.Colours[key] = reserved
		}
	}
	d.PaintingDrafts[f.ID] = draft
	_ = setPigmentReserve(d, scope, reserveResult(&ledger))
	taskActivity(f, l, "thinking", "plan a gallery painting", "I have set aside cloth and colours.")
	logHouse(d, p.ID, f.ID, "planned painting", p.Name)
}

func endPainting(d *Durable, fid string, used Pigment) {
	draft := d.PaintingDrafts[fid]
	delete(d.PaintingDrafts, fid)
	for i := range used {
		used[i] = draft.Budget[i] - used[i]
	}
	// The reserved balance is accounted for by creditPaint, so refunds fit.
	ledger := reserveWithDrafts(d, draft.Reserve)
	if len(draft.Colours) > 0 && ledger.FragmentColours == nil {
		ledger.FragmentColours = map[string]int{}
	}
	for key, n := range draft.Colours {
		ledger.FragmentColours[key] += n
	}
	if creditPaint(&ledger, used) {
		_ = setPigmentReserve(d, draft.Reserve, reserveResult(&ledger))
	}
	if canvas := d.Objects[draft.Canvas]; canvas.ID != "" && canvas.ReservedFor == draft.Token {
		canvas.ReservedFor = ""
		d.Objects[canvas.ID] = canvas
	}
}

func prunePaintings(d *Durable) {
	for fid, draft := range d.PaintingDrafts {
		if d.Residents[fid].ID == "" || d.Projects[draft.House].ID == "" || d.Objects[draft.Canvas].ReservedFor != draft.Token {
			endPainting(d, fid, Pigment{})
		}
	}
}

func advancePainting(d *Durable, f *Familiar, l *Life, host string) bool {
	draft := d.PaintingDrafts[f.ID]
	p := d.Projects[draft.House]
	if draft.Canvas == "" || !paintingVenue(p, f.ID) || draft.Next > now() || draft.Plan == nil && draft.PlanUntil > now() ||
		l.Energy < 42 || l.Session != "" || contains([]string{"eating", "resting", "sleeping"}, f.Schedule.Activity) {
		return false
	}
	if len(houseArt(d, p.ID)) >= displayLimit(p) || !canStore(d, p.ID, Toy{Kind: "painting"}) {
		return false
	}
	draft.Passes++
	if draft.Passes < draft.Required {
		draft.Next = now() + 8
		d.PaintingDrafts[f.ID] = draft
		taskActivity(f, l, "building", "paint a gallery canvas", "I am adding another layer of colour.")
		return true
	}
	plan := fallbackDrawing(d, *f, *l, draft)
	provenance := "procedural plan"
	if draft.Plan != nil {
		plan = *draft.Plan
		provenance = "model drawing plan"
	}
	raw, err := drawPainting(plan, draft.Width, draft.Height)
	if err != nil {
		endPainting(d, f.ID, Pigment{})
		return false
	}
	coverage := draft.Coverage
	if !slices.Contains([]int{8, 16, 32, 64}, coverage) {
		coverage = pigmentCoverage
	}
	pigment := fitPaintingCoverage(raw, draft.Budget, coverage)
	if pigment == (Pigment{}) {
		plan, provenance = fallbackDrawing(d, *f, *l, draft), "procedural plan"
		raw, _ = drawPainting(plan, draft.Width, draft.Height)
		pigment = fitPaintingCoverage(raw, draft.Budget, coverage)
	}
	if pigment == (Pigment{}) {
		endPainting(d, f.ID, Pigment{})
		return false
	}
	title := plan.Title
	for suffix := 2; ; suffix++ {
		found := false
		for _, other := range d.Objects {
			if other.Kind == "painting" && other.Owner == f.ID && strings.EqualFold(other.Name, title) {
				found = true
				break
			}
		}
		if !found {
			break
		}
		title = fmt.Sprintf("%s · %d", bounded(plan.Title, 48), suffix)
	}
	t := Toy{ID: id(), Kind: "painting", Name: title, House: p.ID, State: "stored", Owner: f.ID,
		PaintCoverage: coverage, PixelSize: draft.Width, PixelHeight: draft.Height, PixelSource: "original painting",
		PaintInvestment: &pigment, ArtDescription: plan.Description, ResourceOrigin: provenance, CraftedBy: f.Name,
		Created: now(), X: p.X, Y: p.Y, Display: p.Display}.normal(host)
	if draft.Width >= 64 && draft.Width == draft.Height {
		t.PaintPNG, err = paintingPNG(raw, draft.Width, draft.Height)
		if err != nil {
			endPainting(d, f.ID, Pigment{})
			return false
		}
	} else {
		t.Pixels = hex.EncodeToString(raw)
	}
	delete(d.Objects, draft.Canvas)
	endPainting(d, f.ID, pigment)
	d.Objects[t.ID] = t
	saveArtwork(d, Artwork{ID: id(), House: p.ID, Owner: f.ID, Name: t.Name, Painting: t.ID, Exhibition: true,
		Artists: []string{f.ID}, Created: now(), Pigment: pigment})
	logHouse(d, p.ID, f.ID, "finished a painting", t.Name)
	taskActivity(f, l, "building", "paint a gallery canvas", t.ArtDescription)
	f.remember("achievement", "Painted "+t.Name+".", t.ID, "private")
	learn(l, "paint", 1)
	l.Cooldown[paintingDelivery] = now() + 180
	return true
}

func fitPainting(raw []byte, balance Pigment) Pigment {
	demand := imagePigment(raw)
	for i, value := range raw {
		channel := i % 3
		if demand[channel] > balance[channel] {
			raw[i] = byte(int64(value) * max(0, balance[channel]) / demand[channel])
		}
	}
	return imagePigment(raw)
}

func fallbackDrawing(d *Durable, f Familiar, l Life, draft PaintingDraft) DrawingPlan {
	colour := fragmentPreference(pixelCollection(d), f, l)
	w, h := draft.Width-1, draft.Height-1
	seed := int(seedOf(f.ID+"/"+draft.Token, int64(l.Habits["paint"])) % 10007)
	de := f.mind().Language == "de"
	plan := DrawingPlan{Palette: []string{"293346", "627b9c", colour, "edb574", "204f49", "ece1bb"}}
	var titles, adjectives []string
	form := seed % 6
	if taste(f, "engineering") >= 14 && seed%4 == 0 {
		form = 1
	}
	shift := w * (2 + seed%4) / 8
	switch form {
	case 0:
		titles = []string{"Hills", "Hügel"}
		plan.Ops = []DrawingOp{
			{Kind: "gradient", Colour: 0, To: 1},
			{Kind: "circle", Colour: 3, Points: []int{shift, h / 8, shift + h/6, h/8 + h/6}},
			{Kind: "polygon", Colour: 2, Points: []int{0, h, 0, h * 3 / 4, w / 3, h / 2, w * 2 / 3, h * 3 / 4, w, h / 2, w, h}},
			{Kind: "polygon", Colour: 4, Points: []int{0, h, w / 3, h * 2 / 3, w * 3 / 4, h * 7 / 8, w, h * 2 / 3, w, h}},
		}
	case 1:
		titles = []string{"Signals", "Signale"}
		plan.Ops = []DrawingOp{{Kind: "fill", Colour: 0}}
		for i := 1; i <= 5; i++ {
			y := i * h / 6
			left := w * (1 + (seed+i)%3) / 10
			right := w - left
			plan.Ops = append(plan.Ops, DrawingOp{Kind: "line", Colour: 1 + (seed+i)%5, Points: []int{left, y, right, y}},
				DrawingOp{Kind: "shape", Shape: "diamond", Colour: 2, Points: []int{left, y - h/12, left + w/7, y + h/12}})
		}
	case 2:
		titles = []string{"Tide pools", "Gezeitentümpel"}
		plan.Ops = []DrawingOp{{Kind: "gradient", Colour: 4, To: 1}}
		for i := range 5 {
			x, y := w*(1+(seed+i*3)%6)/10, h*(1+(seed+i*5)%6)/10
			plan.Ops = append(plan.Ops, DrawingOp{Kind: "ellipse", Colour: 1 + (i+seed)%5, Points: []int{x, y, x + w/4, y + h/5}})
		}
	case 3:
		titles = []string{"Garden windows", "Gartenfenster"}
		plan.Ops = []DrawingOp{{Kind: "fill", Colour: 4}, {Kind: "rectangle", Colour: 0, Points: []int{w / 8, h / 8, 7 * w / 8, 7 * h / 8}}}
		for i := range 4 {
			x, y := w/5+(i%2)*w/3, h/5+(i/2)*h/3
			plan.Ops = append(plan.Ops, DrawingOp{Kind: "shape", Shape: "leaf", Colour: 1 + (i+seed)%5, Points: []int{x, y, x + w/4, y + h/4}})
		}
	case 4:
		titles = []string{"Constellation", "Sternbild"}
		plan.Ops = []DrawingOp{{Kind: "gradient", Colour: 0, To: 4}}
		x, y := w/8, h/2
		for i := range 5 {
			nx, ny := w*(2+i)/8, h*(1+(seed+i*3)%6)/8
			plan.Ops = append(plan.Ops, DrawingOp{Kind: "line", Colour: 2, Points: []int{x, y, nx, ny}},
				DrawingOp{Kind: "circle", Colour: 5, Points: []int{nx, ny, nx + h/12, ny + h/12}})
			x, y = nx, ny
		}
	default:
		titles = []string{"Folded ribbons", "Gefaltete Bänder"}
		plan.Ops = []DrawingOp{{Kind: "fill", Colour: 0}}
		for i := range 5 {
			y := h * (1 + i) / 7
			plan.Ops = append(plan.Ops, DrawingOp{Kind: "polygon", Colour: 1 + (seed+i)%5, Points: []int{0, y, shift, y + h/7, w, y - h/10, w, y, shift, y + h/4, 0, y + h/10}})
		}
	}
	adjectives = []string{"Evening", "Quiet", "Copper", "Rainlit", "Early", "Faraway", "Small", "Silver", "Still", "Amber", "Hidden", "Winter"}
	plan.Subject = titles[0]
	plan.Description = "I followed my favourite colours and shapes."
	if de {
		adjectives = []string{"Abend", "Ruhe", "Kupfer", "Regen", "Morgen", "Ferne", "Nähe", "Silber", "Stille", "Bernstein", "Schatten", "Winter"}
		plan.Subject = titles[1]
		plan.Description = "Ich bin meinen Lieblingsfarben und Formen gefolgt."
	}
	plan.Title = adjectives[(seed/6)%len(adjectives)] + " · " + plan.Subject
	return plan
}

func (h *Host) queuePaintingPlans() {
	type job struct {
		artist Familiar
		draft  PaintingDraft
	}
	var jobs []job
	h.DB.view(func(d *Durable) {
		for fid, draft := range d.PaintingDrafts {
			f := d.Residents[fid]
			if f.ID != "" && draft.Plan == nil && draft.PlanUntil > now() && artProviderEnabled(d.Config.Model, f) {
				jobs = append(jobs, job{f, draft})
			}
		}
	})
	for _, j := range jobs {
		key := "painting/" + j.draft.Token
		if _, running := h.activeJobs.LoadOrStore(key, true); running {
			continue
		}
		h.goRun(func() {
			defer h.activeJobs.Delete(key)
			h.planPainting(j.artist, j.draft)
		})
	}
}

func (h *Host) planPainting(f Familiar, draft PaintingDraft) {
	ctx, cancel := context.WithTimeout(h.ctx, h.chatTimeout())
	defer cancel()
	prompt := fmt.Sprintf("Plan an original drawing on a %dx%d RGB grid. Use this JSON: {title,subject,description,palette:[hexRRGGBB],ops:[{kind,colour,to,shape,points:[x,y,...]}]}. Use 2-8 ops: fill or gradient (no points; to is end palette index), line, rectangle, circle, ellipse, shape (diamond or leaf) take two corners, pixel one point, polygon 3-12 vertices. Colour and to are zero-based palette indices. Points are inside the grid. Title and description use your language. Available RGB channel budgets: %v. Painting experience: %d.", draft.Width, draft.Height, draft.Budget, f.life().Habits["paint"])
	req := h.requestFor(f, prompt, true)
	cfg := PixelCollection{}
	h.DB.view(func(d *Durable) { cfg = pixelCollection(d) })
	palette := fragmentPreference(cfg, f, f.life())
	req.Prompt = strings.TrimSpace(req.Prompt) + " Favourite colour: " + palette + "."
	req.Drawing, req.Structured, req.Concise = true, true, false
	answer, e := h.serveInference(ctx, req, false)
	var plan DrawingPlan
	if e == nil {
		plan, e = parseDrawingPlan(answer.Text)
		if e == nil {
			_, e = drawPainting(plan, draft.Width, draft.Height)
		}
		if e == nil && languageMismatch(plan.Title+". "+plan.Description, f.mind().Language, "") {
			e = errors.New("artwork text did not match the familiar’s language")
		}
	}
	_ = h.DB.update(func(d *Durable) error {
		current := d.PaintingDrafts[f.ID]
		resident := d.Residents[f.ID]
		if current.Token != draft.Token || current.PlanUntil <= now() ||
			resident.Epoch != f.Epoch || resident.mind().MindSettings != f.mind().MindSettings {
			return errors.New("painting project changed")
		}
		current.PlanUntil = 0
		if e == nil && artProviderEnabled(d.Config.Model, resident) {
			current.Plan = &plan
		}
		d.PaintingDrafts[f.ID] = current
		return nil
	})
}
