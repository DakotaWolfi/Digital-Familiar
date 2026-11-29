package familiar

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDigFeedingStashAndSharing(t *testing.T) {
	h := machine(t, "Burrows", "desktop")
	f, g := born(t, h, "Fox"), born(t, h, "Cat")
	mindSetting(t, h, f, "de", "fox")
	perform(t, h, Command{Value: "settings", Text: `{"Limit":40,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false}`})
	perform(t, h, Command{Value: "habitat-settings", Text: `{"Feeding":true,"FoodDiscovery":true,"Digging":true,"Particles":true,"DigInterval":15,"BuriedLimit":4,"Weights":{"cookie":1}}`})
	perform(t, h, Command{Value: "dig", ID: f.ID, X: 400, Y: 700})
	perform(t, h, Command{Value: "dig-help", ID: f.ID, Other: g.ID})
	advance(t, h, 18)
	objects := h.worldView("").Objects
	if len(objects) != 1 || objects[0].Kind != "cookie" {
		t.Fatal(objects)
	}
	o := objects[0]
	found, _ := h.resident(f.ID)
	if !strings.Contains(found.life().Speech, "Keks") {
		t.Fatal(found.life().Speech)
	}
	perform(t, h, Command{Value: "bury", ID: f.ID, Other: o.ID})
	if _, e := h.world(Command{Value: "retrieve", ID: g.ID, Other: o.ID}); e == nil {
		t.Fatal("a private stash was opened")
	}
	raw, e := os.ReadFile(filepath.Join(h.Dir, "host.json"))
	require(t, e)
	var d Durable
	require(t, json.Unmarshal(raw, &d))
	if d.Objects[o.ID].State != "buried" {
		t.Fatal(d.Objects[o.ID])
	}
	perform(t, h, Command{Value: "retrieve", ID: f.ID, Other: o.ID})
	perform(t, h, Command{Value: "eat", ID: f.ID, Other: o.ID})
	advance(t, h, 12)
	active, _ := h.resident(f.ID)
	if len(h.worldView("").Objects) != 0 || active.life().FoodLikes["cookie"] != 1 {
		t.Fatal(active.life(), h.worldView("").Objects)
	}
}

func TestFetchRotatesThreeParticipantsWithoutCopyingBall(t *testing.T) {
	h := machine(t, "Play", "desktop")
	f, g, k := born(t, h, "One"), born(t, h, "Two"), born(t, h, "Three")
	perform(t, h, Command{Value: "settings", Text: `{"Limit":40,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false}`})
	ball := supply(t, h, "ball", 640, 700)
	perform(t, h, Command{Value: "fetch", ID: f.ID, Other: ball.ID, Hosts: []string{g.ID, k.ID}})
	moved := perform(t, h, Command{Value: "desktop-move", Other: ball.ID, X: 850, Y: 500}).(Toy)
	if moved.Actor != f.ID {
		t.Fatal(moved)
	}
	advance(t, h, 110)
	o := h.worldView("").Objects
	if len(o) != 1 || o[0].ID != ball.ID || o[0].Actor != "" {
		t.Fatal(o)
	}
	for _, id := range []string{f.ID, g.ID, k.ID} {
		resident, _ := h.resident(id)
		if len(resident.Relationships) != 2 || !strings.Contains(lastMemoryKind(resident, "fetch"), "Played fetch") {
			t.Fatal(resident)
		}
	}
}
func lastMemoryKind(f Familiar, kind string) string {
	for _, m := range f.Memories {
		if m.Kind == kind {
			return m.Text
		}
	}
	return ""
}

func TestPillowBuildRestMoveAndLabel(t *testing.T) {
	h := machine(t, "Home", "desktop")
	f := born(t, h, "Old name")
	perform(t, h, Command{Value: "settings", Text: `{"Limit":40,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false}`})
	supply(t, h, "cloth", 420, 650)
	supply(t, h, "cushion", 440, 675)
	p := perform(t, h, Command{Value: "build", ID: f.ID, Name: "pillow", X: 510, Y: 650}).(Project)
	advance(t, h, 65)
	view := h.worldView(f.ID)
	if len(view.Projects) != 1 || view.Projects[0].Finished == 0 {
		t.Fatal(view.Projects)
	}
	_, e := h.Do(context.Background(), Command{Action: "rename", ID: f.ID, Name: "Jenna"})
	require(t, e)
	perform(t, h, Command{Value: "rest-den", ID: f.ID, Other: p.ID})
	advance(t, h, 1)
	r, _ := h.resident(f.ID)
	if r.Schedule.Activity != "sleeping" {
		t.Fatal(r.Schedule)
	}
	perform(t, h, Command{Value: "desktop-move", Other: p.ID, X: 820, Y: 710, Name: "display"})
	s := h.Summary()
	if s.Residents[0].Activity != "settling" || s.Residents[0].Scene.X != 820 || s.Objects[0].OwnerLabel != "Jenna" {
		t.Fatal(s.Residents, s.Objects)
	}
}

func TestPixelRequiresExplicitImportAndPortablePermission(t *testing.T) {
	h := machine(t, "Art", "desktop")
	f := born(t, h, "Artist")
	if _, e := h.world(Command{Value: "pixel-screen", Reserve: true, Name: "4"}); e == nil {
		t.Fatal("screen capture enabled")
	}
	input := Command{Value: "pixel-import", Name: "4", Text: strings.Repeat("334455", 16), X: 550, Y: 700}
	if _, e := h.world(input); e == nil {
		t.Fatal("import succeeded without consent")
	}
	input.Reserve = true
	o := perform(t, h, input).(Toy)
	if len(o.Pixels) != 96 || o.PixelPortable || o.PixelSource != "owner image" {
		t.Fatal(o)
	}
	var v any
	v, e := h.dispatch(context.Background(), "probe", "status", nil)
	require(t, e)
	if v.(Summary).Objects[0].Pixels != "" {
		t.Fatal("private pixel transmitted to a peer")
	}
	if _, e = h.world(Command{Value: "give", ID: f.ID, Other: o.ID}); e == nil {
		t.Fatal("private fragment entered portable inventory")
	}
	perform(t, h, Command{Value: "pixel-transfer", Other: o.ID, Reserve: true})
	perform(t, h, Command{Value: "give", ID: f.ID, Other: o.ID})
	if objects := h.worldView(f.ID); len(objects.Objects) != 0 || len(objects.Inventory) != 1 || objects.Inventory[0].ID != o.ID {
		t.Fatal(objects)
	}
}

func TestMosaicUsesEachTileWithoutLosingIdentity(t *testing.T) {
	p := Project{}
	for n, col := range []string{"aa0000", "00bb00"} {
		mosaicTile(&p, Toy{ID: string(rune('a' + n)), Kind: "pixel", PixelSize: 4, Pixels: strings.Repeat(col, 16)})
	}
	texture := strings.TrimPrefix(tileTexture(p), "16:")
	if len(p.Decoration) != 2 || p.Decoration[0].ID == p.Decoration[1].ID || len(texture) != 16*16*6 || texture[:6] != "aa0000" || texture[8*6:9*6] != "00bb00" {
		t.Fatal(p.Decoration, texture)
	}
}

func TestSharedConversationKeepsPrivateMemoriesOutOfSpeech(t *testing.T) {
	h := machine(t, "Room", "desktop")
	f, g := born(t, h, "First"), born(t, h, "Second")
	mindSetting(t, h, f, "en", "wolf")
	mindSetting(t, h, g, "de", "cat")
	_, e := h.Do(context.Background(), Command{Action: "remember", ID: f.ID, Text: "separate personal keepsake", Value: "private"})
	require(t, e)
	raw := perform(t, h, Command{Value: "conversation", ID: f.ID, Other: g.ID}).([]ConversationLine)
	if len(raw) != 3 || !strings.Contains(raw[1].Text, "Hallo") || raw[0].At >= raw[1].At || raw[1].At >= raw[2].At {
		t.Fatal(raw)
	}
	for _, line := range raw {
		if strings.Contains(line.Text, "keepsake") {
			t.Fatal(line)
		}
	}
}
