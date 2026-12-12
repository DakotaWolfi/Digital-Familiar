package familiar

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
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
	Width, Height        int
	Passes, Required     int
	Budget               Pigment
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
			reserved += project.Budget[i]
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
	if t.Kind != "painting" || t.PixelSource != "original painting" || !validCanvas(w, h) || len(t.Pixels) != 6*w*h {
		return Pigment{}, errors.New("choose a painting with a recorded pigment investment")
	}
	raw, err := hex.DecodeString(t.Pixels)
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
	balance := paintBalance(d)
	if balance[0]+balance[1]+balance[2] < pigmentCoverage*8*channelUnit || d.PaintingDrafts[f.ID].Canvas != "" {
		interruptWork(d, f.ID)
		return
	}
	w, h, passes := paintingCanvas(*f, balance)
	draft := PaintingDraft{House: p.ID, Canvas: canvas.ID, Token: id(), Width: w, Height: h, Required: passes, Next: now() + 3}
	for i := range balance {
		draft.Budget[i] = min(balance[i], int64(w*h*channelUnit))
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
	d.PaintingDrafts[f.ID] = draft
	setPaintBalance(d, balance)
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
	creditPaint(d, used)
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
	pigment := fitPainting(raw, draft.Budget)
	if pigment == (Pigment{}) {
		plan, provenance = fallbackDrawing(d, *f, *l, draft), "procedural plan"
		raw, _ = drawPainting(plan, draft.Width, draft.Height)
		pigment = fitPainting(raw, draft.Budget)
	}
	if pigment == (Pigment{}) {
		endPainting(d, f.ID, Pigment{})
		return false
	}
	t := Toy{ID: id(), Kind: "painting", Name: plan.Title, House: p.ID, State: "stored", Owner: f.ID,
		Pixels: hex.EncodeToString(raw), PixelSize: draft.Width, PixelHeight: draft.Height, PixelSource: "original painting",
		PaintInvestment: &pigment, ArtDescription: plan.Description, ResourceOrigin: provenance, CraftedBy: f.Name,
		Created: now(), X: p.X, Y: p.Y, Display: p.Display}.normal(host)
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
	plan := DrawingPlan{Title: "Hills after rain", Subject: "Hills", Description: "I wanted the hills to hold the last colour of the evening.",
		Palette: []string{"566983", "384860", colour, "ce9268"},
		Ops: []DrawingOp{
			{Kind: "gradient", Colour: 0, To: 1},
			{Kind: "circle", Colour: 3, Points: []int{w / 6, h / 8, w/6 + h/5, h/8 + h/5}},
			{Kind: "polygon", Colour: 2, Points: []int{0, h, 0, h * 3 / 4, w / 3, h / 2, w * 2 / 3, h * 3 / 4, w, h / 2, w, h}},
		},
	}
	if f.mind().Language == "de" {
		plan.Title, plan.Subject, plan.Description = "Hügel nach dem Regen", "Hügel", "Die Hügel sollten die letzte Farbe des Abends festhalten."
	}
	if taste(f, "engineering") >= 14 || seedOf(f.ID, int64(l.Habits["paint"]))%3 == 0 {
		plan.Title, plan.Subject, plan.Description = "Signals at dusk", "Circuits", "I arranged my favourite colour into the traces I like to follow."
		if f.mind().Language == "de" {
			plan.Title, plan.Subject, plan.Description = "Signale in der Dämmerung", "Schaltkreise", "Meine Lieblingsfarbe folgt den Leiterbahnen, die ich gerne betrachte."
		}
		plan.Ops = []DrawingOp{
			{Kind: "fill", Colour: 1},
			{Kind: "rectangle", Colour: 0, Points: []int{w / 9, h / 5, w * 8 / 9, h * 4 / 5}},
			{Kind: "line", Colour: 3, Points: []int{w / 9, h / 3, w * 8 / 9, h / 3}},
			{Kind: "line", Colour: 3, Points: []int{w / 9, h * 2 / 3, w * 8 / 9, h * 2 / 3}},
			{Kind: "shape", Shape: "diamond", Colour: 2, Points: []int{w / 3, h / 4, w * 2 / 3, h * 3 / 4}},
		}
	}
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
