package familiar

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorldFrontendProjectionAndAuthority(t *testing.T) {
	h := machine(t, "World view", "desktop")
	f := born(t, h, "Fern")
	p := completeHouse(t, h, f, "den", 310, 420)
	loose := supply(t, h, "ball", 500, 530)
	shelf := supply(t, h, "shelf", 400, 450)
	perform(t, h, Command{Value: "house-store", Other: p.ID, Target: shelf.ID, ID: f.ID})
	perform(t, h, Command{Value: "house-install", Other: p.ID, Target: shelf.ID, X: 500, Y: 200})
	if _, err := h.Do(t.Context(), Command{Action: "remember", ID: f.ID, Text: "Private World API test", Value: "private"}); err != nil {
		t.Fatal(err)
	}
	require(t, h.DB.update(func(d *Durable) error {
		worldInit(d)
		d.Positions[f.ID] = [2]int{0, 0} // The corner is a valid assigned location.
		return nil
	}))
	var token string
	h.DB.view(func(d *Durable) { token = d.Token })
	post := func(c worldFrontendRequest, key string, origin string, status int, out any) string {
		t.Helper()
		raw, err := json.Marshal(c)
		require(t, err)
		req := httptest.NewRequest(http.MethodPost, h.admin+"/world/v1", bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		h.local.Handler.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("got HTTP %d for %s, expected %d: %s", rec.Code, c.Op, status, rec.Body)
		}
		if out != nil {
			require(t, readReply(rec.Result(), out))
		}
		return rec.Body.String()
	}
	request := worldFrontendRequest{Version: 1, Op: "snapshot"}
	post(request, "", "", http.StatusForbidden, nil)
	post(request, token, "http://not-the-runtime.invalid", http.StatusForbidden, nil)
	post(worldFrontendRequest{Version: 2, Op: "snapshot"}, token, "", http.StatusConflict, nil)
	var full worldFrontendDelta
	raw := post(request, token, "", http.StatusOK, &full)
	for _, forbidden := range []string{"Private World API test", "Memories", "RealmKey", "PrivateKey", token} {
		if strings.Contains(raw, forbidden) {
			t.Fatal("snapshot includes a private field")
		}
	}
	request.Host = full.Host
	request.Known = map[string]string{}
	for _, change := range full.Changes {
		request.Known[change.Key] = change.Stamp
		if change.Value.ID == shelf.ID {
			t.Fatal("installed furniture leaked into outdoor view")
		}
		if change.Value.ID == f.ID && (change.Value.Point == nil || *change.Value.Point != [2]int{0, 0}) {
			t.Fatal("the authoritative habitat corner was not retained")
		}
	}
	if !full.Reset || full.Host != h.ID || !contains(full.Capabilities, "world.delta") ||
		request.Known["familiar:"+f.ID] == "" || request.Known["building:"+p.ID] == "" || request.Known["object:"+loose.ID] == "" {
		t.Fatalf("invalid initial world: %+v", full)
	}
	var same worldFrontendDelta
	post(request, token, "", http.StatusOK, &same)
	if same.Reset || len(same.Changes)+len(same.Removed) != 0 {
		t.Fatal("unchanged entities were resent")
	}
	var inside struct {
		Items []worldFrontendItem `json:"items"`
	}
	post(worldFrontendRequest{Version: 1, Op: "inspect", Host: h.ID, ID: p.ID}, token, "", http.StatusOK, &inside)
	if len(inside.Items) != 1 || inside.Items[0].ID != shelf.ID || inside.Items[0].State != "installed" {
		t.Fatalf("wrong building inventory: %+v", inside)
	}
	before, ok := h.resident(f.ID)
	if !ok {
		t.Fatal("missing test familiar")
	}
	interact := worldFrontendRequest{Version: 1, Op: "interact", Host: h.ID, ID: f.ID, Verb: "delete"}
	post(interact, token, "", http.StatusConflict, nil)
	interact.Host, interact.Verb = "different host", "pet"
	post(interact, token, "", http.StatusConflict, nil)
	interact.Host = h.ID
	post(interact, token, "", http.StatusOK, nil)
	require(t, h.DB.update(func(d *Durable) error { delete(d.Objects, loose.ID); return nil }))
	var delta worldFrontendDelta
	post(request, token, "", http.StatusOK, &delta)
	after, ok := h.resident(f.ID)
	if !ok || after.ID != before.ID || after.Epoch != before.Epoch || after.Schedule.Activity != "being petted" {
		t.Fatal("interaction changed custody or did not use resident activity")
	}
	if len(delta.Changes) != 1 || delta.Changes[0].Value.ID != f.ID || len(delta.Removed) != 1 || delta.Removed[0] != "object:"+loose.ID {
		t.Fatalf("wrong incremental changes: %+v", delta)
	}
}
