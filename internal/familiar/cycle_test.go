package familiar

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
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

func TestLivingCycleSustainability(t *testing.T) {
	for _, n := range []int{1, 3, 8} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			clock := makingFriendsClock(t)
			start := clock.Load()
			h := steppedMachine(t, "Accelerated household", "desktop")
			residents := make([]Familiar, n)
			for i := range residents {
				residents[i] = born(t, h, fmt.Sprintf("Resident %d", i+1))
			}
			home := completeHouse(t, h, residents[0], "den", 420, 750)
			depot := completeHouse(t, h, residents[0], "community warehouse", 580, 720)
			hw := h.Probe.get()
			elapsed := time.Now()
			require(t, h.DB.update(func(d *Durable) error {
				worldInit(d)
				room := houseSettings(d.Projects[depot.ID])
				for i := range room.Storage + 4 {
					id := fmt.Sprintf("legacy-%d", i)
					d.Objects[id] = Toy{ID: id, Kind: "stone", Owner: residents[0].ID, House: depot.ID, State: "stored", Pinned: true, Created: start - cycleDay}
				}
				for i := range 6 {
					id := fmt.Sprintf("ball-%d", i)
					d.Objects[id] = Toy{ID: id, Kind: "ball", State: "available", Created: start - 3*cycleDay, Durability: 42, X: 460, Y: 760}
				}
				tile := cycleFragment("protected", "8273a1")
				tile.Owner, tile.Pinned = residents[0].ID, true
				d.Objects[tile.ID] = tile
				looseTile := cycleFragment("old", "8273a1")
				looseTile.Created = start - 3*cycleDay
				d.Objects[looseTile.ID] = looseTile
				p := d.Projects[home.ID]
				parts := condition(p)
				parts.Parts["roof"] = 63
				p.Condition = &parts
				d.Projects[home.ID] = p
				work := map[string]int{}
				var ms runtime.MemStats
				for day := 1; day <= 365; day++ {
					for window := 0; window < 4; window++ {
						clock.Store(start + int64(day)*cycleDay + int64(window)*6*cycleHour)
						advanceHouseWear(d, 6*time.Hour)
						ticks := 12
						if window == 3 && (day == 7 || day == 30 || day == 90 || day == 365) {
							ticks = 100
						}
						for range ticks {
							clock.Add(3)
							h.advanceResidents(d, hw)
							for _, f := range d.Residents {
								work[f.Schedule.Activity]++
							}
						}
					}
					if day != 7 && day != 30 && day != 90 && day != 365 {
						continue
					}
					if v := d.Objects[tile.ID]; v.Owner != tile.Owner || v.Pixels != tile.Pixels || !v.Pinned {
						t.Fatal("protected fragment lost or changed")
					}
					for i := range room.Storage + 4 {
						if v := d.Objects[fmt.Sprintf("legacy-%d", i)]; v.Owner != residents[0].ID || v.House != depot.ID {
							t.Fatal("legacy overfill possession changed", i, v)
						}
					}
					loose, _ := looseUsage(d, "")
					if day == 365 && d.Cycle.HouseRepairs == 0 {
						t.Fatal("house maintenance stalled")
					}
					if loose > looseLimit(d) || len(d.Objects) > room.Storage+450 || len(d.FragmentColours) > maxColourKinds {
						t.Fatal("unbounded economy", loose, len(d.Objects), len(d.FragmentColours))
					}
					maxState, colourUnits, relationships := 0, 0, 0
					for _, f := range d.Residents {
						b, _ := json.Marshal(f)
						maxState = max(maxState, len(b))
						relationships += len(f.Relationships)
					}
					for _, v := range d.FragmentColours {
						colourUnits += v
					}
					runtime.ReadMemStats(&ms)
					t.Logf("day=%d residents=%d loose=%d objects=%d pressure=%+v cycle=%+v exactColours=%d exactPixels=%d maxStateBytes=%d relationships=%d playSamples=%d organisingSamples=%d repairSamples=%d roof=%d wall=%s heapMiB=%.2f", day, n, loose, len(d.Objects), collectionPressure(d), d.Cycle, len(d.FragmentColours), colourUnits, maxState, relationships, work["playing"], work["organising"], work["repairing"], condition(d.Projects[home.ID]).Parts["roof"], time.Since(elapsed).Round(time.Millisecond), float64(ms.HeapAlloc)/1048576)
				}
				return nil
			}))
		})
	}
}
