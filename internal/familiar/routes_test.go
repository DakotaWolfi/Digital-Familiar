package familiar

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"
)

func TestEmptyPhoneRepeatedRoundTrip(t *testing.T) {
	ctx := context.Background()
	pc := machine(t, "PC", "desktop")
	phone := machine(t, "Phone", "portable")
	inv, e := pc.invite()
	require(t, e)
	real := inv.Host.Address
	inv.Host.Address = "127.0.0.1:1"
	_, e = phone.Do(ctx, Command{Action: "join", Target: real, Invitation: &inv})
	require(t, e)
	born(t, pc, "one")
	born(t, pc, "two")
	f := born(t, phone, "traveller")
	original := f.Memories[0]
	for n := 0; n < 3; n++ {
		require(t, phone.move(ctx, f.ID, pc.ID, "exploration"))
		if pc.Summary().Current != 3 || phone.Summary().Current != 0 {
			t.Fatal("outbound ownership")
		}
		// A v0.1 phone can advertise an unusable host part. Its authenticated
		// status request exposes the actual IP; the source port is ephemeral.
		p := phone.Card()
		_, port, _ := net.SplitHostPort(p.Address)
		p.Address = "192.0.2.1:" + port
		require(t, pc.rememberPeer(p))
		pc.routes.change(phone.ID, func(c *peerContact) { c.Verified = ""; c.Observed = "" })
		_, e = phone.direct(ctx, pc.Card(), "status", nil, nil)
		require(t, e)
		v := pc.Fleet(ctx)
		s, ok := findHost(v, phone.ID)
		if !ok || s.Current != 0 || s.Available < 1 {
			t.Fatal("empty phone missing", s)
		}
		report := pc.travel(ctx, []Job{{f.ID, phone.ID}}, "return-home")
		if !report.Ready {
			t.Fatal(report)
		}
		got, _ := phone.resident(f.ID)
		if got.Epoch != uint64(3+n*2) || got.Memories[0] != original || activeCount(f.ID, pc, phone) != 1 || pc.Summary().Current != 2 {
			t.Fatal("lost lineage")
		}
	}
	r := pc.diagnostics(ctx, true)
	b, _ := json.Marshal(r)
	for _, secret := range []string{pc.ID, phone.ID, original.Text, real, "traveller"} {
		if strings.Contains(string(b), secret) {
			t.Fatal("report leaked private fields")
		}
	}
}
func TestOnlyPhoneCanConnect(t *testing.T) {
	pc, phone := machine(t, "Desktop", "desktop"), machine(t, "Phone", "portable")
	enroll(t, pc, phone)
	fid := born(t, pc, "Zephyr").ID
	// Close only the phone's inbound TLS listener. The authenticated return
	// channel must remain usable for every step, including a large state.
	require(t, phone.wire.Close())
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	defer stop()
	go phone.returnWorker(ctx, pc.Card())
	go phone.returnWorker(ctx, pc.Card())
	for pc.routes.contact(phone.ID).Callback == 0 && ctx.Err() == nil {
		time.Sleep(10 * time.Millisecond)
	}
	rep := pc.travel(ctx, []Job{{fid, phone.ID}}, "exploration")
	if !rep.Ready {
		t.Fatal(rep)
	}
	if activeCount(fid, phone, pc) != 1 || phone.Summary().Current != 1 {
		t.Fatal("lost migrant")
	}
}
