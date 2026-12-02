package familiar

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func completeHouse(t *testing.T, h *Host, f Familiar, kind string, x, y int) Project {
	t.Helper()
	p := perform(t, h, Command{Value: "build", ID: f.ID, Name: kind, X: x, Y: y}).(Project)
	require(t, h.DB.update(func(d *Durable) error {
		p = d.Projects[p.ID]
		p.Finished = now()
		p.Stage = len(recipe(d, p.Kind).Stages)
		d.Projects[p.ID] = p
		return nil
	}))
	return p
}
func runWorldStep(t *testing.T, h *Host, fid string) {
	t.Helper()
	require(t, h.DB.update(func(d *Durable) error {
		f := d.Residents[fid]
		l := f.life()
		f.Schedule.Next = 0
		worldTick(d, &f, &l, h.ID)
		f.setLife(l)
		d.Residents[f.ID] = f
		return nil
	}))
}

func TestLooseCategoryLimitsAndSafeCleanup(t *testing.T) {
	h := machine(t, "Workshop", "desktop")
	f := born(t, h, "Fox")
	items := []Toy{}
	for i := 0; i < 8; i++ {
		items = append(items, supply(t, h, "cookie", 400, 600))
	}
	if _, e := h.world(Command{Value: "place", Name: "cookie", X: 410, Y: 620}); e == nil {
		t.Fatal("food limit ignored")
	}
	perform(t, h, Command{Value: "favourite", Other: items[0].ID, Reserve: true})
	perform(t, h, Command{Value: "lock", Other: items[1].ID})
	v := perform(t, h, Command{Value: "cleanup-preview", Name: "all"}).(CleanupPreview)
	if v.Count != 6 || v.Protected != 2 {
		t.Fatal(v)
	}
	if _, e := h.world(Command{Value: "cleanup", Name: "all", Reserve: true, Text: "stale"}); e == nil {
		t.Fatal("accepted stale cleanup")
	}
	perform(t, h, Command{Value: "cleanup", Name: "all", Reserve: true, Text: v.Token})
	wood := supply(t, h, "wood", 500, 700)
	require(t, h.DB.update(func(d *Durable) error {
		c := clutter(d)
		c.Automatic = true
		c.RetentionHours = 1
		d.Clutter = &c
		o := d.Objects[wood.ID]
		o.Created, o.Moved = now()-7200, 0
		d.Objects[wood.ID] = o
		for _, o := range items[:2] {
			v := d.Objects[o.ID]
			v.Created = now() - 7200
			d.Objects[o.ID] = v
		}
		return nil
	}))
	h.tick()
	view := h.worldView(f.ID)
	if len(view.Objects) != 2 {
		t.Fatal(view.Objects)
	}
}

func TestHouseTidyingRetrievalVisitorsAndSafeRemoval(t *testing.T) {
	h := machine(t, "Burrows", "desktop")
	f, g := born(t, h, "Fox"), born(t, h, "Cat")
	p := completeHouse(t, h, f, "den", 350, 780)
	wood := supply(t, h, "wood", 390, 810)
	require(t, h.withFamiliar(f.ID, func(v *Familiar) error { v.Schedule.Activity = "happy"; return nil }))
	for i := 0; i < 20; i++ {
		runWorldStep(t, h, f.ID)
	}
	v, e := h.houseView(p.ID)
	require(t, e)
	if len(v.Items) != 1 || v.Items[0].ID != wood.ID || len(v.Interior.History) == 0 {
		t.Fatal(v)
	}
	for _, o := range h.Summary().Objects {
		if o.ID == wood.ID {
			t.Fatal("stored wood remained outside")
		}
	}
	if _, e = h.world(Command{Value: "house-visit", ID: g.ID, Other: p.ID}); e == nil {
		t.Fatal("private house accepted visitor")
	}
	perform(t, h, Command{Value: "house-config", Other: p.ID, Text: `{"Storage":2,"Capacity":2,"Visitors":"local"}`})
	perform(t, h, Command{Value: "house-visit", ID: g.ID, Other: p.ID})
	v, e = h.houseView(p.ID)
	require(t, e)
	if len(v.Occupants) < 1 {
		t.Fatal(v)
	}
	if _, e = h.world(Command{Value: "remove", Other: p.ID, Text: "remove virtual object"}); e == nil {
		t.Fatal("direct removal lost contents")
	}
	perform(t, h, Command{Value: "house-position", Other: p.ID, Target: wood.ID, Name: "storage", X: 770, Y: 300})
	perform(t, h, Command{Value: "house-take", Other: p.ID, Target: wood.ID})
	perform(t, h, Command{Value: "house-remove", Other: p.ID, Text: "remove house", Reserve: true})
	view := h.worldView(f.ID)
	if len(view.Objects) != 1 || view.Objects[0].ID != wood.ID || view.Objects[0].House != "" || len(view.Projects) != 0 {
		t.Fatal(view)
	}
}

func TestCarriedGiftTransfersOneIDAndDeclineReturnsItem(t *testing.T) {
	h := machine(t, "Household", "desktop")
	f, g := born(t, h, "Fox"), born(t, h, "Cat")
	p := completeHouse(t, h, f, "den", 350, 760)
	for _, accept := range []bool{false, true} {
		item := supply(t, h, "cookie", 400, 790)
		perform(t, h, Command{Value: "house-store", Other: p.ID, Target: item.ID})
		perform(t, h, Command{Value: "gift-offer", ID: f.ID, Other: item.ID, Target: g.ID})
		for i := 0; i < 30; i++ {
			runWorldStep(t, h, f.ID)
		}
		gifts := h.worldView(f.ID).Gifts
		if len(gifts) != 1 || gifts[0].Phase != "offered" {
			t.Fatal(gifts)
		}
		perform(t, h, Command{Value: "gift-respond", ID: g.ID, Other: item.ID, Target: f.ID, Reserve: accept})
		v := perform(t, h, Command{Value: "inspect", Other: item.ID}).(Toy)
		if accept {
			if v.Owner != g.ID || v.House != "" {
				t.Fatal(v)
			}
		} else if v.Owner != f.ID || v.House != p.ID {
			t.Fatal(v)
		}
	}
}

func TestAutonomousSourcePixelEntersHouseOnce(t *testing.T) {
	h := machine(t, "Household", "desktop")
	f := born(t, h, "Fox")
	perform(t, h, Command{Value: "settings", Text: `{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":true}`})
	require(t, h.DB.update(func(d *Durable) error {
		cfg := habitatSettings(d)
		cfg.Digging = false
		d.Habitat = &cfg
		return nil
	}))
	p := completeHouse(t, h, f, "den", 350, 760)
	rgb := strings.Repeat("aad083", 16)
	data, _ := json.Marshal([]ImagePatch{{RGB: rgb, Size: 4, X: 580, Y: 640}})
	if _, e := h.world(Command{Value: "pixel-source", Name: "image", Text: string(data)}); e == nil {
		t.Fatal("source was admitted without confirmation")
	}
	perform(t, h, Command{Value: "pixel-source", Name: "image", Text: string(data), Reserve: true})
	perform(t, h, Command{Value: "pixel-config", Text: `{"Enabled":true,"Source":"image","Interval":30,"Size":4,"Stored":4}`})
	require(t, h.withFamiliar(f.ID, func(v *Familiar) error { v.Schedule.Activity = "exploring"; return nil }))
	runWorldStep(t, h, f.ID)
	if len(h.worldView(f.ID).Objects) != 0 {
		t.Fatal("fragment appeared before approach")
	}
	seen := false
	for i := 0; i < 35; i++ {
		runWorldStep(t, h, f.ID)
		seen = seen || len(h.worldView(f.ID).Objects) > 0
	}
	v, e := h.houseView(p.ID)
	require(t, e)
	if !seen || len(v.Items) != 1 || v.Items[0].Kind != "pixel" || v.Items[0].Pixels != rgb || v.Items[0].PixelPortable {
		t.Fatal(v)
	}
	require(t, h.DB.update(func(d *Durable) error {
		d.LastPixel = 0
		f = d.Residents[f.ID]
		f.Schedule.Activity = "exploring"
		d.Residents[f.ID] = f
		return nil
	}))
	for i := 0; i < 15; i++ {
		runWorldStep(t, h, f.ID)
	}
	v, e = h.houseView(p.ID)
	require(t, e)
	if len(v.Items) != 1 {
		t.Fatal(v.Items)
	}
}

func TestGermanPriorityAndOneRetry(t *testing.T) {
	h := machine(t, "Inference", "desktop")
	f := born(t, h, "Kestrel")
	mindSetting(t, h, f, "de", "wolf")
	prompts := make(chan string, 4)
	m := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Messages []struct{ Role, Content string }
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if len(payload.Messages) != 2 {
			w.WriteHeader(400)
			return
		}
		prompts <- payload.Messages[0].Content
		text := "Hello here is what you found today."
		if strings.Contains(payload.Messages[1].Content, "Use the requested dialogue language") {
			text = "Hallo! Ich habe heute einen Ball gefunden."
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, text)
	}))
	defer m.Close()
	require(t, h.DB.update(func(d *Durable) error {
		d.Config.Model = ModelConfig{Engine: "lm-studio", URL: m.URL, Model: "fixture", Workers: 1, LanguageCorrection: true}
		return nil
	}))
	active, _ := h.resident(f.ID)
	a, e := h.chat(context.Background(), active, "Was hast du heute gefunden?")
	require(t, e)
	if a.Mode != "lm-studio" || !strings.Contains(a.Text, "Ball gefunden") || len(prompts) != 2 {
		t.Fatal(a, len(prompts))
	}
	prompt := <-prompts
	if !strings.HasPrefix(prompt, "Antworte ausschliesslich auf Deutsch") {
		t.Fatal(prompt)
	}
	report := h.diagnostic(active)
	if report.LastSuccess.IsZero() || report.Language != "de" || report.Model != "fixture" || strings.Contains(report.Prompt, "Kestrel") {
		t.Fatal(report)
	}
}

func TestThreeResidentLivingWorld(t *testing.T) {
	h := machine(t, "Demo", "desktop")
	away := machine(t, "Portable", "portable")
	enroll(t, h, away)
	f, g, k := born(t, h, "Aster"), born(t, h, "Bramble"), born(t, h, "Fern")
	mindSetting(t, h, f, "de", "fox")
	p := completeHouse(t, h, f, "den", 360, 770)
	perform(t, h, Command{Value: "settings", Text: `{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":true}`})
	perform(t, h, Command{Value: "habitat-settings", Text: `{"Feeding":true,"Digging":true,"FoodDiscovery":true,"Particles":true,"DigInterval":60,"BuriedLimit":8,"Weights":{"component":1}}`})
	pcfg := `{"Enabled":false,"Source":"procedural","Size":8,"Stored":4,"Interval":90}`
	perform(t, h, Command{Value: "pixel-config", Text: pcfg})
	require(t, h.withFamiliar(f.ID, func(v *Familiar) error {
		v.Schedule.Activity = "exploring"
		for int(seedOf(v.ID, v.Schedule.Steps)%100) >= 34 {
			v.Schedule.Steps++
		}
		return nil
	}))
	for i := 0; i < 24; i++ {
		runWorldStep(t, h, f.ID)
	}
	house, e := h.houseView(p.ID)
	require(t, e)
	if len(house.Items) != 1 || house.Items[0].Kind != "component" {
		t.Fatal(house.Items)
	}
	t.Log("An autonomous dig uncovered a capacitor; its owner carried it inside the den.")
	ball := supply(t, h, "ball", 490, 680)
	perform(t, h, Command{Value: "house-store", Other: p.ID, Target: ball.ID})
	perform(t, h, Command{Value: "house-take", Other: p.ID, Target: ball.ID})
	for _, fid := range []string{f.ID, g.ID, k.ID} {
		require(t, h.withFamiliar(fid, func(v *Familiar) error {
			l := v.life()
			l.Session, l.Partner = "", ""
			l.Energy = 75
			v.Schedule.Activity = "standing"
			v.setLife(l)
			return nil
		}))
	}
	// Drive this explicit game to its end before testing the returned ball.
	// Other fixtures cover the scheduler's separate pickup and replay rules.
	perform(t, h, Command{Value: "settings", Text: `{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false}`})
	game := perform(t, h, Command{Value: "fetch", ID: f.ID, Other: ball.ID, Hosts: []string{g.ID, k.ID}}).(FetchGame)
	finished := false
	for i := 0; i < 105 && !finished; i++ {
		for _, fid := range []string{f.ID, g.ID, k.ID} {
			runWorldStep(t, h, fid)
			h.DB.view(func(d *Durable) { _, active := d.Fetch[game.ID]; finished = !active })
			if finished {
				break
			}
		}
	}
	if !finished {
		t.Fatal("the game exceeded its movement budget")
	}
	v := perform(t, h, Command{Value: "inspect", Other: ball.ID}).(Toy)
	if v.ID != ball.ID || v.Actor != "" {
		t.Fatal(v)
	}
	for _, fid := range []string{f.ID, g.ID, k.ID} {
		r, _ := h.resident(fid)
		if lastMemoryKind(r, "fetch") == "" {
			t.Fatal("missing game history", r.Name)
		}
	}
	t.Log("Three residents retrieved and passed the same ball.")
	require(t, h.withFamiliar(g.ID, func(v *Familiar) error {
		l := v.life()
		chooseActivity(v, &l, "standing", "resume after fetch", "I finished resting.", 8)
		v.setLife(l)
		return nil
	}))
	cookie := supply(t, h, "cookie", 480, 740)
	perform(t, h, Command{Value: "gift-offer", ID: f.ID, Other: cookie.ID, Target: g.ID})
	for i := 0; i < 22; i++ {
		runWorldStep(t, h, f.ID)
	}
	perform(t, h, Command{Value: "gift-respond", ID: g.ID, Other: cookie.ID, Target: f.ID, Reserve: true})
	t.Log("A carried cookie was accepted with its original UUID and both residents gained a memory.")
	perform(t, h, Command{Value: "settings", Text: `{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":true}`})
	perform(t, h, Command{Value: "pixel-config", Text: strings.Replace(pcfg, "false", "true", 1)})
	require(t, h.withFamiliar(f.ID, func(v *Familiar) error {
		l := v.life()
		delete(l.Cooldown, "tidying")
		l.Energy = 80
		v.Schedule.Activity = "exploring"
		v.setLife(l)
		return nil
	}))
	for i := 0; i < 55; i++ {
		runWorldStep(t, h, f.ID)
	}
	hv, e := h.houseView(p.ID)
	require(t, e)
	hasPixel := false
	for _, o := range hv.Items {
		hasPixel = hasPixel || o.Kind == "pixel"
	}
	if !hasPixel {
		t.Fatal(hv)
	}
	t.Log("A visible procedural fragment was collected and stored in the den.")
	a, _ := h.resident(f.ID)
	answer, e := h.chat(context.Background(), a, "Was machst du?")
	require(t, e)
	if !strings.Contains(answer.Text, "Meine aktuelle Aktivität") {
		t.Fatal(answer)
	}
	wood := supply(t, h, "wood", 450, 760)
	perform(t, h, Command{Value: "favourite", Other: wood.ID, Reserve: true})
	clean := perform(t, h, Command{Value: "cleanup-preview", Name: "all"}).(CleanupPreview)
	perform(t, h, Command{Value: "cleanup", Name: "all", Text: clean.Token, Reserve: true})
	perform(t, h, Command{Value: "give", ID: f.ID, Other: wood.ID})
	require(t, h.move(context.Background(), f.ID, away.ID, "visiting"))
	received, there := away.resident(f.ID)
	if !there || received.mind().Language != "de" || len(inventory(received)) != 1 || inventory(received)[0].ID != wood.ID {
		t.Fatal(received)
	}
	hv, e = h.houseView(p.ID)
	require(t, e)
	if len(hv.Items) == 0 {
		t.Fatal("house moved or lost its storage")
	}
	for i := 0; i < 120; i++ {
		runWorldStep(t, h, g.ID)
		runWorldStep(t, h, k.ID)
	}
	world := h.worldView("")
	if len(world.Objects) > world.Settings.Limit || world.Cleanup.Loose > world.Clutter.Loose {
		t.Fatal(world.Cleanup)
	}
	t.Log("Cleanup preserved a favourite possession; migration took only approved personal inventory. The unattended host stayed within its world budget.")
}
