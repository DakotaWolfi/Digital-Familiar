package familiar

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func cycleFragment(id, colour string) Toy {
	return Toy{ID: id, Kind: "pixel", PixelSize: 8, Pixels: strings.Repeat(colour, 64), State: "available", Created: now()}
}

func TestLivingCycleExactColourConservationAndReload(t *testing.T) {
	clock := makingFriendsClock(t)
	from := now()
	original := cycleFragment("original", "8273a1")
	d := Durable{Objects: map[string]Toy{}}
	a := ageFragment(original, 16, from+90*cycleDay)
	if a.FragmentWear == nil || a.FragmentWear.Missing != "" {
		t.Fatal("old save aged retrospectively")
	}
	a = ageFragment(a, 16, from+455*cycleDay)
	a = ageFragment(a, 16, from)
	a = copyState(a)
	status, err := fragmentCondition(&d, a)
	require(t, err)
	if status.Intact != 4 || status.Integrity < 5 || a.Pixels != original.Pixels || a.ID != original.ID {
		t.Fatal(status, a)
	}
	d.Objects[a.ID] = a
	blue := cycleFragment("unrelated", "0000ff")
	d.Objects[blue.ID] = blue
	require(t, addPigment(&d, blue))
	blueBalance := paintBalance(&d)
	if d.FragmentColours["0000ff"] != 64 {
		t.Fatal(d.FragmentColours)
	}
	if _, err := restoreFragment(&d, a, ""); err == nil || paintBalance(&d) != blueBalance {
		t.Fatal("used the wrong colour")
	}
	donor := ageFragment(cycleFragment("donor", "8273a1"), 16, from)
	donor = ageFragment(donor, 16, from+365*cycleDay)
	clock.Store(from + 455*cycleDay)
	d.Objects[donor.ID] = donor
	require(t, addPigment(&d, donor))
	if n := d.FragmentColours["8273a1"]; n != 4 {
		t.Fatal("recycled missing pixels", n)
	}
	a, err = restoreFragment(&d, a, "")
	require(t, err)
	status, err = fragmentCondition(&d, a)
	require(t, err)
	if a.Pixels != original.Pixels || status.Intact != 8 || d.FragmentColours["8273a1"] != 0 || paintBalance(&d) != blueBalance {
		t.Fatal("colour duplicated or RGB changed", status, d.FragmentColours)
	}
	a.ReservedFor = "travel"
	if _, err := restoreFragment(&d, a, ""); err == nil {
		t.Fatal("restored a reserved fragment")
	}
}

func TestLivingCycleQuotaKeepsNotesAndAdmissionLimits(t *testing.T) {
	c := defaults("Living Cycle")
	c.PerStateKiB = 8
	f := Familiar{ID: "resident", Relationships: map[string]int{"friend": 9}}
	for range 200 {
		f.remember("greet", "Greeted friend", "friend", "private")
	}
	f.remember("owner note", strings.Repeat("x", 9000), "friend", "private")
	before := copyState(f)
	f.Schedule.Activity = "playing"
	if !fitRoutine(c, before, &f) || stateFits(c, f) || f.Schedule.Activity != "playing" {
		t.Fatal("routine blocked or admission quota bypassed")
	}
	if len(f.Memories) != 2 || f.Memories[0].Repeated != 200 || f.Memories[1] != before.Memories[200] || f.Relationships["friend"] != 9 {
		t.Fatal("lost distinct history or relationship")
	}
}

func TestLivingCycleFirefoxOriginAndOwnerToken(t *testing.T) {
	h := steppedMachine(t, "Firefox", "desktop")
	var token string
	h.DB.view(func(d *Durable) { token = d.Token })
	for _, c := range []struct{ name, origin, site, mode, token, denial string }{
		{"old Firefox", "null", "same-origin", "same-origin", token, ""},
		{"current Firefox", "http://127.0.0.1:8000", "same-origin", "same-origin", token, ""},
		{"CLI", "", "", "", token, ""},
		{"sandbox", "null", "cross-site", "cors", token, "local-origin"},
		{"null without metadata", "null", "", "", token, "local-origin"},
		{"foreign port", "http://127.0.0.1:9000", "same-site", "cors", token, "local-origin"},
		{"token required", "null", "same-origin", "same-origin", "bad", "local-token"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8000/local", strings.NewReader(`{"Action":"status"}`))
			r.Header.Set("Origin", c.origin)
			r.Header.Set("Sec-Fetch-Site", c.site)
			r.Header.Set("Sec-Fetch-Mode", c.mode)
			r.Header.Set("Authorization", "Bearer "+c.token)
			w := httptest.NewRecorder()
			h.handleLocal(w, r)
			if c.denial == "" && w.Code != 200 || c.denial != "" && (w.Code != 403 || !strings.Contains(w.Body.String(), c.denial)) {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}

func TestLivingCycleGameCatchLeaveAndCustody(t *testing.T) {
	clock := makingFriendsClock(t)
	d := Durable{Config: defaults("Living Cycle"), Residents: map[string]Familiar{}, Objects: map[string]Toy{}, Positions: map[string][2]int{}}
	worldInit(&d)
	for i, fid := range []string{"a", "b", "c", "d"} {
		d.Residents[fid] = Familiar{ID: fid, Relationships: map[string]int{}}
		d.Positions[fid] = [2]int{400 + 100*i, 800}
	}
	d.Objects["ball"] = Toy{ID: "ball", Kind: "ball", Owner: "a", State: "available", X: 400, Y: 800}
	g, err := startFetch(&d, Command{ID: "a", Other: "ball", Hosts: []string{"b", "c"}}, "")
	require(t, err)
	require(t, modifyFetch(&d, Command{Value: "fetch-join", ID: "d", Other: g.ID}))
	runner := d.Residents["a"]
	l := runner.life()
	fetchTick(&d, &runner, &l, "")
	runner.setLife(l)
	d.Residents[runner.ID] = runner
	ball := d.Objects["ball"]
	if ball.Flight == nil || ball.State != "flying" {
		t.Fatal(ball)
	}
	_, y := ball.Flight.Position(float64(now()) + 2)
	if y >= 800 {
		t.Fatal("no continuous arc", y)
	}
	clock.Add(2)
	d = copyState(d)
	require(t, modifyFetch(&d, Command{Value: "fetch-leave", ID: "d", Other: g.ID}))
	if d.Objects["ball"].Flight != nil || len(d.Fetch[g.ID].Residents) != 3 {
		t.Fatal("left while in flight", d.Fetch, d.Objects)
	}
	stopFetch(&d, d.Fetch[g.ID], false)
	if len(d.Objects) != 1 || d.Objects["ball"].Owner != "a" || d.Objects["ball"].Actor != "" || len(d.Work) > 0 || len(d.Fetch) > 0 {
		t.Fatal("interruption broke custody")
	}
}

func TestLivingCyclePortableSalvagePreservesGift(t *testing.T) {
	f := Familiar{ID: "owner", Preferences: map[string][]string{}}
	d := Durable{Config: defaults("Living Cycle"), Residents: map[string]Familiar{f.ID: f}}
	items := []Toy{}
	for _, id := range []string{"gift", "spare", "play", "other"} {
		items = append(items, Toy{ID: id, Owner: f.ID, Kind: "ball", Gift: id == "gift", State: "stored", Created: now() - 3*cycleDay})
	}
	setInventory(&f, items)
	d.Residents[f.ID] = f
	l := f.life()
	if !recyclePortableSpare(&d, &f, &l) {
		t.Fatal("did not salvage a redundant toy")
	}
	contents := inventory(f)
	if len(contents) != len(items) || !reflect.DeepEqual(contents[0], items[0]) || contents[1].ID != "spare" || contents[1].Owner != f.ID || contents[1].Kind != "cloth" {
		t.Fatal("lost custody or protected gift", contents)
	}
}

func TestLivingCycleAutonomousGiftNeedsStorage(t *testing.T) {
	h := steppedMachine(t, "Gift storage", "desktop")
	giver, recipient := born(t, h, "Giver"), born(t, h, "Recipient")
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		d.Positions[recipient.ID] = [2]int{500, 700}
		sample := Toy{
			ID: "gift-candidate", Kind: "component", Owner: giver.ID,
			State: "carried", Actor: giver.ID, X: 500, Y: 700,
		}
		d.Objects[sample.ID] = sample
		d.Work[giver.ID] = Work{
			Object: sample.ID, Kind: "gift", Phase: "offered", Project: recipient.ID,
			Source: "autonomous", Expires: now() + 20, X: 500, Y: 700,
		}
		accept := Command{ID: recipient.ID, Target: giver.ID, Other: sample.ID, Reserve: true}
		if err := respondGift(d, accept); err == nil || !reflect.DeepEqual(d.Objects[sample.ID], sample) || d.Work[giver.ID].Object != sample.ID {
			t.Fatalf("autonomous gift without storage changed custody: %+v, %v", d.Objects[sample.ID], err)
		}
		// Owner-confirmed gifts can still use a loose slot, as in earlier saves.
		w := d.Work[giver.ID]
		w.Source = ""
		d.Work[giver.ID] = w
		require(t, respondGift(d, accept))
		if result := d.Objects[sample.ID]; result.Owner != recipient.ID || !result.Gift || result.State != "available" {
			t.Fatal("manual gift lost", result)
		}
		return nil
	}))
}

func TestLivingCycleLooseRepairsUseSpareMaterial(t *testing.T) {
	h := steppedMachine(t, "Repair storage", "desktop")
	owner := born(t, h, "Owner")
	home := completeHouse(t, h, owner, "den", 450, 700)
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		cfg := clutter(d)
		cfg.Loose = 4
		d.Clutter = &cfg
		for i, key := range []string{"pin", "gift", "spare"} {
			d.Objects[key] = Toy{ID: key, Kind: "stone", Pinned: i == 0, Gift: i == 1, State: "available", X: 500, Y: 750}
		}
		d.Objects["a-stored"] = Toy{ID: "a-stored", Kind: "stone", Owner: owner.ID, House: home.ID, State: "stored"}
		p := d.Projects[home.ID]
		c := condition(p)
		c.Parts["roof"] = 40
		p.Condition = &c
		d.Projects[p.ID] = p
		f := d.Residents[owner.ID]
		require(t, startHouseWork(d, p, owner.ID, "roof"))
		l := f.life()
		if !workOnImprovement(d, d.Projects[home.ID], &f, &l, h.ID, true) || d.Work[f.ID].Object != "spare" {
			t.Fatal("repair did not select the unprotected loose material", d.Work)
		}
		if d.Objects["pin"].Actor != "" || d.Objects["gift"].Actor != "" || d.Objects["a-stored"].State != "stored" {
			t.Fatal("repair disturbed protected or already-stored possessions")
		}
		return nil
	}))
}
