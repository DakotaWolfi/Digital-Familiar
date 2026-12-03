package familiar

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func machine(t *testing.T, name, role string) *Host {
	t.Helper()
	return fixtureMachine(t, name, role, true)
}

// steppedMachine lets a test advance the simulation without competing wall-time
// ticks. Its control API and authenticated peer connections work as usual.
func steppedMachine(t *testing.T, name, role string) *Host {
	t.Helper()
	return fixtureMachine(t, name, role, false)
}

func fixtureMachine(t *testing.T, name, role string, automaticMaintenance bool) *Host {
	t.Helper()
	h, e := startHost(t.TempDir(), "127.0.0.1:0", "127.0.0.1:0", nil, automaticMaintenance)
	if e != nil {
		t.Fatal(e)
	}
	h.Probe.mu.Lock()
	// Keep synthetic hardware readings stable across background refreshes.
	h.Probe.sample = func(*Probe) {}
	h.Probe.hw.FreeRAMMiB = 8192
	h.Probe.hw.DiskMiB = 4096
	h.Probe.hw.CPUPercent = 1
	h.Probe.hw.BatteryPercent = 88
	charging := false
	h.Probe.hw.Charging = &charging
	h.Probe.hw.TemperatureC = 32
	h.Probe.hw.HashMiBs = 200
	h.Probe.mu.Unlock()
	if e = h.DB.update(func(d *Durable) error {
		d.Config.Name = name
		d.Config.Role = role
		d.Config.AutoCapacity = false
		d.Config.Discover = false
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(h.Close)
	return h
}
func TestSyntheticHardwareSurvivesRefresh(t *testing.T) {
	h := machine(t, "collar", "collar")
	for _, battery := range []int{88, 3, -1, 75} {
		h.Probe.mu.Lock()
		h.Probe.hw.BatteryPercent = battery
		h.Probe.mu.Unlock()
		h.Probe.refresh()
		got := h.Probe.get()
		if got.BatteryPercent != battery || got.Charging == nil || *got.Charging ||
			got.FreeRAMMiB != 8192 || got.DiskMiB != 4096 ||
			got.CPUPercent != 1 || got.TemperatureC != 32 || got.HashMiBs != 200 {
			t.Fatalf("refresh replaced synthetic readings: %+v", got)
		}
	}
}

func enroll(t *testing.T, seed *Host, others ...*Host) {
	t.Helper()
	for _, v := range others {
		i, e := seed.invite()
		if e == nil {
			e = v.join(context.Background(), &i)
		}
		if e != nil {
			t.Fatal(e)
		}
	}
}
func born(t *testing.T, h *Host, name string) Familiar {
	t.Helper()
	f, e := h.create(name, "")
	if e != nil {
		t.Fatal(e)
	}
	return f
}
func require(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func activeCount(fid string, hs ...*Host) int {
	n := 0
	for _, h := range hs {
		if _, ok := h.resident(fid); ok {
			n++
		}
	}
	return n
}
func TestAcceptance(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(fmt.Sprint("interruption=", failure), func(t *testing.T) {
			ctx := context.Background()
			collar := machine(t, "Collar Pet", "collar")
			pc := machine(t, "Windows desktop", "desktop")
			pt := machine(t, "PT35", "portable")
			phone := machine(t, "Android phone", "portable")
			enroll(t, collar, pc, pt, phone)
			a, b := born(t, collar, "Aster"), born(t, pc, "Bramble")
			_, e := collar.onResident(ctx, Command{Action: "remember", ID: a.ID, Text: "blue pebble at the demo dock", Value: "private"})
			require(t, e)
			if failure {
				collar.fault = func(p, tx string) error {
					if p == "after-prepare" {
						return fmt.Errorf("prepare response lost")
					}
					return nil
				}
				if e = collar.move(ctx, a.ID, pc.ID, "exploration"); e == nil || activeCount(a.ID, collar, pc) != 1 {
					t.Fatal("unsafe predecision failure")
				}
				collar.fault = nil
			}
			require(t, collar.move(ctx, a.ID, pc.ID, "exploration"))
			if pc.Summary().Current != 2 {
				t.Fatal("coexistence")
			}
			_, e = pc.onResident(ctx, Command{Action: "interact", ID: a.ID, Other: b.ID, Value: "play"})
			require(t, e)
			if failure {
				pc.fault = func(p, tx string) error {
					if p == "after-commit" {
						return fmt.Errorf("lost commit acknowledgement")
					}
					return nil
				}
				if e = pc.move(ctx, a.ID, pt.ID, "exploration"); e == nil {
					t.Fatal("expected lost ack")
				}
				pc.fault = nil
				pc.Recover(ctx)
			} else {
				require(t, pc.move(ctx, a.ID, pt.ID, "exploration"))
			}
			if pc.Summary().Current != 1 || activeCount(a.ID, collar, pc, pt, phone) != 1 {
				t.Fatal("wrong residents")
			}
			r := collar.travel(ctx, []Job{{ID: a.ID}}, "return-home")
			if !r.Ready {
				t.Fatalf("return: %+v", r)
			}
			home, _ := collar.resident(a.ID)
			if home.Relationships[b.ID] < 1 || !strings.Contains(fmt.Sprint(home.Memories), "blue pebble at the demo dock") || len(home.History) != 3 {
				t.Fatalf("lost state: %+v", home)
			}
			_, _ = pc.Do(ctx, Command{Action: "fleet"})
			require(t, pc.move(ctx, b.ID, phone.ID, "leave"))
			s, e := pc.evacuate(ctx, "home", nil)
			require(t, e)
			if pc.Summary().Current != 0 || !s.SafeShutdown {
				t.Fatal(s)
			}
			for _, p := range []struct {
				h  *Host
				id string
			}{{collar, a.ID}, {phone, b.ID}} {
				f, ok := p.h.resident(p.id)
				if !ok {
					t.Fatal("lost familiar")
				}
				answer, e := p.h.chat(ctx, f, "hello")
				require(t, e)
				if answer.Residence != p.h.ID {
					t.Fatal(answer)
				}
			}
		})
	}
}
func TestConcurrentHandoverAndReservation(t *testing.T) {
	ctx := context.Background()
	a := machine(t, "a", "collar")
	b := machine(t, "b", "desktop")
	c := machine(t, "c", "portable")
	enroll(t, a, b, c)
	f, g := born(t, a, "one"), born(t, a, "two")
	var wg sync.WaitGroup
	for _, x := range []Familiar{f, g} {
		wg.Add(1)
		go func(x Familiar) {
			defer wg.Done()
			if e := a.move(ctx, x.ID, b.ID, "maintenance"); e != nil {
				t.Error(e)
			}
		}(x)
	}
	wg.Wait()
	if b.Summary().Current != 2 || len(a.Summary().Reserved) != 2 {
		t.Fatal("reservation loss")
	}
	require(t, a.DB.update(func(d *Durable) error { d.Config.MaxResidents = 2; return nil }))
	guest := born(t, c, "guest")
	if e := c.move(ctx, guest.ID, a.ID, "exploration"); e == nil {
		t.Fatal("guest occupied reserved home slot")
	}
	if e := b.move(ctx, g.ID, a.ID, "return-home"); e != nil {
		t.Fatal(e)
	}
	barrier := make(chan struct{})
	for _, dest := range []string{a.ID, c.ID} {
		wg.Add(1)
		go func(target string) { defer wg.Done(); <-barrier; _ = b.move(ctx, f.ID, target, "exploration") }(dest)
	}
	close(barrier)
	wg.Wait()
	if activeCount(f.ID, a, b, c) != 1 || activeCount(g.ID, a, b, c) != 1 {
		t.Fatal("identity confusion")
	}
}
func TestCapacityRace(t *testing.T) {
	ctx := context.Background()
	a := machine(t, "source", "general")
	b := machine(t, "target", "general")
	enroll(t, a, b)
	require(t, b.DB.update(func(d *Durable) error { d.Config.MaxResidents = 1; return nil }))
	f, g := born(t, a, "one"), born(t, a, "two")
	var wg sync.WaitGroup
	for _, x := range []Familiar{f, g} {
		wg.Add(1)
		go func(x Familiar) { defer wg.Done(); _ = a.move(ctx, x.ID, b.ID, "test") }(x)
	}
	wg.Wait()
	if a.Summary().Current != 1 || b.Summary().Current != 1 || activeCount(f.ID, a, b) != 1 || activeCount(g.ID, a, b) != 1 {
		t.Fatal("over-admission or identity loss")
	}
}
func TestIsolationAndSharing(t *testing.T) {
	h := machine(t, "desktop", "desktop")
	a, b := born(t, h, "A"), born(t, h, "B")
	ctx := context.Background()
	for _, cmd := range []Command{{Action: "remember", ID: a.ID, Text: "private phrase", Value: "private"}, {Action: "remember", ID: a.ID, Text: "public discovery", Value: "shareable"}, {Action: "interact", ID: a.ID, Other: b.ID, Value: "greet"}} {
		_, e := h.onResident(ctx, cmd)
		require(t, e)
	}
	_, e := h.onResident(ctx, Command{Action: "interact", ID: a.ID, Other: b.ID, Value: "share"})
	if e == nil {
		t.Fatal("default policy exposed memory")
	}
	_, e = h.onResident(ctx, Command{Action: "sharing", ID: a.ID, Value: "allowlist", Hosts: []string{b.ID}})
	require(t, e)
	_, e = h.onResident(ctx, Command{Action: "interact", ID: a.ID, Other: b.ID, Value: "share"})
	require(t, e)
	got, _ := h.resident(b.ID)
	v := fmt.Sprint(got.Memories)
	if strings.Contains(v, "private phrase") || !strings.Contains(v, "public discovery") {
		t.Fatal(v)
	}
}
func TestTravelAndFailedEvacuation(t *testing.T) {
	ctx := context.Background()
	a := machine(t, "collar", "collar")
	b := machine(t, "PC", "desktop")
	c := machine(t, "sanctuary", "sanctuary")
	enroll(t, a, b, c)
	f, g := born(t, b, "A"), born(t, b, "B")
	r := a.travel(ctx, []Job{{f.ID, a.ID}, {g.ID, c.ID}}, "leave")
	if !r.Ready {
		t.Fatal(r)
	}
	p := born(t, b, "C")
	require(t, c.DB.update(func(d *Durable) error { d.Draining = true; return nil }))
	r, e := b.evacuate(ctx, "sanctuary", nil)
	require(t, e)
	if r.SafeShutdown || r.Ready || activeCount(p.ID, b) != 1 {
		t.Fatal(r)
	}
	require(t, c.DB.update(func(d *Durable) error { d.Draining = false; return nil }))
	r, e = b.evacuate(ctx, "sanctuary", nil)
	require(t, e)
	if !r.SafeShutdown || activeCount(p.ID, c) != 1 {
		t.Fatal(r)
	}
}
func TestInferenceFailureAndTierTransition(t *testing.T) {
	ctx := context.Background()
	a := machine(t, "collar", "collar")
	b := machine(t, "compute", "desktop")
	enroll(t, a, b)
	f := born(t, a, "Rowan")
	var observed string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ps" {
			fmt.Fprint(w, `{"models":[{"name":"local","size_vram":65536}]}`)
			return
		}
		var x map[string]any
		_ = decode(r.Body, &x)
		observed = fmt.Sprint(x["prompt"])
		fmt.Fprint(w, `{"response":"Hello Rowan","eval_count":16,"eval_duration":1000000000}`)
	}))
	require(t, b.DB.update(func(d *Durable) error {
		d.Config.Model = ModelConfig{Engine: "ollama", URL: model.URL, Model: "local", Provide: true, Workers: 2, Accelerated: true}
		return nil
	}))
	_, e := a.onResident(ctx, Command{Action: "remember", ID: f.ID, Text: "never disclose", Value: "private"})
	require(t, e)
	_, e = a.onResident(ctx, Command{Action: "inference-privacy", ID: f.ID, Target: b.ID})
	require(t, e)
	before, _ := a.resident(f.ID)
	ans, e := a.chat(ctx, before, "hello")
	require(t, e)
	if ans.Provider != b.ID || ans.Residence != a.ID || ans.Tier < 2 || strings.Contains(observed, "never disclose") {
		t.Fatal(ans, observed)
	}
	model.Close()
	ans, e = a.chat(ctx, before, "hello")
	require(t, e)
	after, _ := a.resident(f.ID)
	if ans.Mode != "local behaviour" || !reflect.DeepEqual(before, after) {
		t.Fatal("failed fallback")
	}
	cfg := defaults("test")
	hw := a.Probe.get()
	hw.FreeRAMMiB = 100
	if resources(cfg, hw).Tier != 0 {
		t.Fatal("pressure did not reduce tier")
	}
}
func TestPersistenceAndLock(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	require(t, e)
	if s2, e := Open(dir); e == nil {
		s2.Close()
		t.Fatal("two writers")
	}
	initial := s.data.PrivateKey
	require(t, s.update(func(d *Durable) error { d.Config.Name = "restart"; return nil }))
	s.Close()
	s, e = Open(dir)
	require(t, e)
	defer s.Close()
	if s.data.PrivateKey != initial || s.data.Config.Name != "restart" {
		t.Fatal("state lost")
	}
}
func TestUnpairedDevices(t *testing.T) {
	a := machine(t, "owner", "general")
	b := machine(t, "other", "general")
	if e := a.call(context.Background(), b.Card(), "status", nil, nil); e == nil {
		t.Fatal("untrusted household accepted")
	}
	bad := b.Card()
	bad.ID = a.ID
	if e := a.call(context.Background(), bad, "status", nil, nil); e == nil {
		t.Fatal("wrong pin accepted")
	}
}
func TestCrashWorker(t *testing.T) {
	if os.Getenv("FAMILIAR_CRASH_CHILD") != "1" {
		return
	}
	dir := os.Getenv("FAMILIAR_TEST_DIR")
	h, e := Start(dir, "127.0.0.1:0", "127.0.0.1:0", nil)
	require(t, e)
	var p Peer
	f, e := os.Open(filepath.Join(dir, "peer.json"))
	require(t, e)
	require(t, decode(f, &p))
	f.Close()
	require(t, h.rememberPeer(p))
	var fid string
	h.DB.view(func(d *Durable) {
		for k := range d.Residents {
			fid = k
		}
	})
	h.fault = func(boundary, tx string) error {
		if boundary == os.Getenv("FAMILIAR_BOUNDARY") {
			os.Exit(72)
		}
		return nil
	}
	require(t, h.move(context.Background(), fid, p.ID, "crash-test"))
	t.Fatal("crash boundary missed")
}
func TestAbruptTermination(t *testing.T) {
	for _, point := range []string{"after-prepare", "after-release", "after-commit"} {
		t.Run(point, func(t *testing.T) {
			d := machine(t, "destination", "general")
			dir := t.TempDir()
			h, e := Start(dir, "127.0.0.1:0", "127.0.0.1:0", nil)
			require(t, e)
			enroll(t, d, h)
			f := born(t, h, "test")
			card := d.Card()
			require(t, os.WriteFile(filepath.Join(dir, "peer.json"), mustJSON(card), 0600))
			h.Close()
			c := exec.Command(os.Args[0], "-test.run=^TestCrashWorker$")
			c.Env = append(os.Environ(), "FAMILIAR_CRASH_CHILD=1", "FAMILIAR_TEST_DIR="+dir, "FAMILIAR_BOUNDARY="+point)
			out, e := c.CombinedOutput()
			if e == nil || c.ProcessState.ExitCode() != 72 {
				t.Fatalf("worker: %v %s", e, out)
			}
			h, e = Start(dir, "127.0.0.1:0", "127.0.0.1:0", nil)
			require(t, e)
			defer h.Close()
			ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			h.Recover(ctx)
			if activeCount(f.ID, h, d) != 1 {
				t.Fatal("crash produced loss or duplicate")
			}
			_, local := h.resident(f.ID)
			if local != (point == "after-prepare") {
				t.Fatal("wrong authority after restart")
			}
		})
	}
}
func mustJSON(v any) []byte {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return b
}
func TestTravelPowerAndRemoteOwner(t *testing.T) {
	ctx := context.Background()
	collar := machine(t, "home", "collar")
	remote := machine(t, "observer", "general")
	desktop := machine(t, "desktop", "desktop")
	enroll(t, collar, remote, desktop)
	a := born(t, collar, "Nova")
	collar.Probe.mu.Lock()
	collar.Probe.hw.BatteryPercent = 3
	collar.Probe.mu.Unlock()
	r := collar.travel(ctx, []Job{{a.ID, collar.ID}}, "leave")
	if r.Ready {
		t.Fatal("declared travel-ready on depleted collar")
	}
	collar.Probe.mu.Lock()
	collar.Probe.hw.BatteryPercent = 75
	collar.Probe.mu.Unlock()
	require(t, collar.move(ctx, a.ID, desktop.ID, "exploration"))
	raw, e := remote.Do(ctx, Command{Action: "return-home", Via: collar.ID, ID: a.ID})
	require(t, e)
	var result Report
	require(t, convert(raw, &result))
	if !result.Ready || activeCount(a.ID, collar) != 1 {
		t.Fatal(result)
	}
	r = remote.travel(ctx, []Job{{a.ID, remote.ID}, {a.ID, collar.ID}}, "leave")
	if r.Ready || activeCount(a.ID, collar) != 1 {
		t.Fatal("accepted conflicting itinerary")
	}
}
func TestDecisionOrderAndReplay(t *testing.T) {
	ctx := context.Background()
	a := machine(t, "source", "general")
	b := machine(t, "dest", "general")
	enroll(t, a, b)
	f := born(t, a, "Echo")
	tx := Transfer{id(), a.ID, b.ID, "test", f}
	require(t, b.decide(a.ID, tx.ID, false))
	if e := b.stage(a.ID, tx); e == nil {
		t.Fatal("prepared an aborted transaction")
	}
	if e := b.decide(a.ID, tx.ID, true); e == nil {
		t.Fatal("committed an aborted transaction")
	}
	require(t, a.move(ctx, f.ID, b.ID, "exploration"))
	resident, _ := b.resident(f.ID)
	receipt := resident.History[0].Tx
	require(t, b.decide(a.ID, receipt, true))
	if e := b.decide(a.ID, receipt, false); e == nil {
		t.Fatal("rolled back a commit")
	}
	require(t, b.move(ctx, f.ID, a.ID, "return-home"))
	if e := b.stage(a.ID, Transfer{id(), a.ID, b.ID, "test", f}); e == nil {
		t.Fatal("accepted an obsolete epoch")
	}
	require(t, b.decide(a.ID, receipt, true))
	if activeCount(f.ID, a, b) != 1 {
		t.Fatal("duplicate after replay")
	}
}
func TestProfilesReservationsAndUnknownHardware(t *testing.T) {
	h := machine(t, "A733", "collar")
	hw := h.Probe.get()
	c := defaults("home")
	hw.Arch = "arm64"
	hw.FreeRAMMiB = 2700
	hw.TotalRAMMiB = 4096
	if recommended(c, hw) < 2 {
		t.Fatal("arbitrary architecture cap")
	}
	hw.Arch = "amd64"
	x := recommended(c, hw)
	hw.Arch = "arm64"
	if x != recommended(c, hw) {
		t.Fatal("device-class performance tier")
	}
	for _, profile := range []string{"Battery Saver", "Balanced", "Performance", "Unrestricted", "Custom"} {
		c.Profile = profile
		require(t, validateConfig(c))
		p := resources(c, hw)
		if p.FPS < 1 || p.TickSeconds < 1 {
			t.Fatal(p)
		}
	}
	hw.FreeRAMMiB = -1
	if recommended(c, hw) != 0 {
		t.Fatal("unknown memory admitted resident")
	}
}
func TestSanctuaryUnavailableAndHomeChange(t *testing.T) {
	ctx := context.Background()
	a := machine(t, "source", "general")
	b := machine(t, "sanctuary", "sanctuary")
	enroll(t, a, b)
	f := born(t, a, "Vega")
	_, e := a.Do(ctx, Command{Action: "set-home", ID: f.ID, Target: b.ID, Reserve: true})
	require(t, e)
	s := b.Summary()
	if !contains(s.Reserved, f.ID) {
		t.Fatal("new home not reserved")
	}
	b.cancel()
	require(t, b.wire.Close())
	rep, e := a.evacuate(ctx, "sanctuary", nil)
	require(t, e)
	if rep.Ready || rep.SafeShutdown || activeCount(f.ID, a) != 1 {
		t.Fatal("unavailable sanctuary lost familiar")
	}
}
func TestPrivateSummaryAndResourceAwarePlanning(t *testing.T) {
	ctx := context.Background()
	h := machine(t, "test", "general")
	a := born(t, h, "Ada")
	b := born(t, h, "Beau")
	_, e := h.Do(ctx, Command{Action: "remember", ID: a.ID, Value: "private", Text: "Aster's private observation"})
	require(t, e)
	_, e = h.Do(ctx, Command{Action: "summarise", ID: a.ID})
	require(t, e)
	_, e = h.Do(ctx, Command{Action: "plan", ID: a.ID})
	require(t, e)
	f, _ := h.resident(a.ID)
	other, _ := h.resident(b.ID)
	if !strings.Contains(fmt.Sprint(f.Memories), "summary") || strings.Contains(fmt.Sprint(other.Memories), "private observation") {
		t.Fatal("private summarisation crossed residents")
	}
}
func TestSettledArrivalCanLeaveWithOldHostOffline(t *testing.T) {
	ctx := context.Background()
	a := machine(t, "collar", "collar")
	b := machine(t, "desktop", "desktop")
	enroll(t, a, b)
	f := born(t, a, "Lyn")
	require(t, a.move(ctx, f.ID, b.ID, "exploration"))
	require(t, b.move(ctx, f.ID, a.ID, "return-home"))
	b.cancel()
	require(t, b.wire.Close())
	rep := a.travel(ctx, []Job{{f.ID, a.ID}}, "leave")
	if !rep.Ready {
		t.Fatal(rep)
	}
}
func TestIndividualLimitsAndReservations(t *testing.T) {
	a := machine(t, "collar", "collar")
	b := machine(t, "desktop", "desktop")
	enroll(t, a, b)
	f := born(t, b, "expensive")
	require(t, a.DB.update(func(d *Durable) error {
		d.Config.ResidentLimits = map[string]ResidentBudget{f.ID: {RAMMiB: 8192, StateKiB: 128}}
		return nil
	}))
	if e := b.move(context.Background(), f.ID, a.ID, "exploration"); e == nil {
		t.Fatal("ignored individual RAM limit")
	}
	if activeCount(f.ID, a, b) != 1 {
		t.Fatal("active copy lost")
	}
}
func TestShutdownResumeOnRestart(t *testing.T) {
	dir := t.TempDir()
	h, e := Start(dir, "127.0.0.1:0", "127.0.0.1:0", nil)
	require(t, e)
	_, e = h.create("Rowan", "")
	require(t, e)
	r, e := h.evacuate(context.Background(), "persist", nil)
	require(t, e)
	if !r.SafeShutdown || !h.Summary().Draining {
		t.Fatal(r)
	}
	h.Close()
	h, e = Start(dir, "127.0.0.1:0", "127.0.0.1:0", nil)
	require(t, e)
	defer h.Close()
	if h.Summary().Draining || h.Summary().Current != 1 {
		t.Fatal("successful shutdown left admissions closed")
	}
}
func TestEvacuationHonoursChosenFallbacks(t *testing.T) {
	ctx := context.Background()
	a := machine(t, "source", "general")
	b := machine(t, "fallback", "desktop")
	enroll(t, a, b)
	f := born(t, a, "Terra")
	r, e := a.evacuate(ctx, "fallback", nil)
	require(t, e)
	if r.Ready || activeCount(f.ID, a) != 1 {
		t.Fatal("used an unlisted fallback")
	}
	_, e = a.Do(ctx, Command{Action: "preferences", ID: f.ID, Reason: "fallback", Hosts: []string{b.ID}})
	require(t, e)
	r, e = a.evacuate(ctx, "fallback", nil)
	require(t, e)
	if !r.SafeShutdown || activeCount(f.ID, b) != 1 {
		t.Fatal(r)
	}
}
