//go:build familiar_sustainability

package familiar

import (
	"encoding/json"
	"fmt"
	"runtime"
	"testing"
	"time"
)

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
				existingGift := Toy{ID: "existing-gift", Kind: "component", Name: "Keepsake", Gift: true, Owner: residents[0].ID, State: "available", Created: start - cycleDay}
				d.Objects[existingGift.ID] = existingGift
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
					if v := d.Objects[existingGift.ID]; v.Owner != existingGift.Owner || !v.Gift || v.State != "available" {
						t.Fatal("existing gift changed", v)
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
					kinds, origins := map[string]int{}, map[string]int{}
					for _, item := range d.Objects {
						if !chargesLoose(d, item) {
							continue
						}
						kinds[item.Kind]++
						source := item.ResourceOrigin
						switch {
						case item.SupplyFor != "":
							source = "active project supply"
						case item.Gift:
							source = "gift"
						case item.Pinned || item.Favourite:
							source = "protected"
						case source == "":
							source = "ordinary"
						}
						origins[source]++
					}
					t.Logf("day=%d residents=%d looseKinds=%v looseOrigins=%v", day, n, kinds, origins)
					if day == 365 && n == 8 && loose >= looseLimit(d) {
						t.Fatalf("eight residents saturated desktop stock: %v (%v)", kinds, origins)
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
