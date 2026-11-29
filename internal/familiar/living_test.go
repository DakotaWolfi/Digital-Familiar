package familiar

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestV01StoreUpgrade(t *testing.T) {
	dir := t.TempDir()
	a, e := Open(dir)
	require(t, e)
	before := copyState(a.data)
	f := Familiar{ID: id(), Name: "Fixture", Owner: realm(&before), Epoch: 5, Home: "remembered home", Personality: "quiet", Relationships: map[string]int{"old friend": 8}, Preferences: map[string][]string{"leave": {"portable"}}}
	f.remember("discovery", "test keepsake", "", "private")
	f.History = []Journey{{Tx: id(), Epoch: 5}}
	before.Residents[f.ID] = f
	before.Seen[f.ID] = 5
	before.Edition = 0
	key := id()
	before.Receipts[key] = Receipt{Phase: "sent", Epoch: 4}
	b, _ := json.Marshal(before)
	require(t, a.Close())
	require(t, os.WriteFile(filepath.Join(dir, "host.json"), b, 0600))
	a, e = Open(dir)
	require(t, e)
	require(t, a.Close())
	backup, e := os.ReadFile(filepath.Join(dir, "host.pre-v020.json"))
	require(t, e)
	if string(b) != string(backup) || a.data.Edition != 2 {
		t.Fatal("original snapshot missing")
	}
	before.Edition = 2
	if !reflect.DeepEqual(before, a.data) {
		t.Fatal("upgrade changed v0.1 authority")
	}
	a, e = Open(dir)
	require(t, e)
	require(t, a.Close())
	again, _ := os.ReadFile(filepath.Join(dir, "host.pre-v020.json"))
	if string(again) != string(b) {
		t.Fatal("overwritten backup")
	}
}
func TestLivingActionsAndOldWire(t *testing.T) {
	a, b := machine(t, "A", "desktop"), machine(t, "B", "portable")
	enroll(t, a, b)
	f := born(t, a, "Ash")
	g := born(t, a, "Reed")
	c := Command{ID: f.ID, Value: "pet"}
	_, e := a.engage(c)
	require(t, e)
	_, e = a.engage(c)
	if e == nil {
		t.Fatal("pet cooldown")
	}
	f, _ = a.resident(f.ID)
	if f.Emotion != "happy" || f.life().Affection <= 50 || f.Schedule.Activity != "being petted" {
		t.Fatal(f)
	}
	v, e := a.toy(Command{Value: "place", Name: "puzzle", X: 500, Y: 650})
	require(t, e)
	toy := v.(Toy)
	_, e = a.engage(Command{ID: f.ID, Value: "toy", Other: toy.ID})
	require(t, e)
	f, _ = a.resident(f.ID)
	if f.life().Toy != toy.ID || f.Schedule.Activity != "thinking" {
		t.Fatal("toy had no effect")
	}
	_, e = a.onResident(context.Background(), Command{Action: "interact", ID: f.ID, Other: g.ID, Value: "play"})
	require(t, e)
	f, _ = a.resident(f.ID)
	g, _ = a.resident(g.ID)
	if f.life().Partner != g.ID || g.life().Session != f.life().Session || f.Relationships[g.ID] == 0 {
		t.Fatal("uncoordinated pair")
	}
	_, e = a.engage(Command{ID: f.ID, Value: "rest"})
	require(t, e)
	g, _ = a.resident(g.ID)
	if g.life().Partner != "" {
		t.Fatal("orphaned partnership")
	}
	require(t, a.move(context.Background(), f.ID, b.ID, "exploration"))
	m, _ := b.resident(f.ID)
	if m.life().Affection != f.life().Affection || len(m.Memories) < len(f.Memories) {
		t.Fatal("lost living state")
	}
	ans, e := b.chat(context.Background(), m, "What are you doing?")
	require(t, e)
	if ans.Mode != "local behaviour" || !strings.Contains(ans.Text, "arriving") {
		t.Fatal(ans)
	}
}
