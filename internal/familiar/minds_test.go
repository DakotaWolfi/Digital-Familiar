package familiar

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func mindSetting(t *testing.T, h *Host, f Familiar, lang, kind string) {
	t.Helper()
	m := f.mind().MindSettings
	m.Language, m.Species, m.History = lang, kind, true
	raw, e := json.Marshal(m)
	require(t, e)
	_, e = h.Do(context.Background(), Command{Action: "mind-configure", ID: f.ID, Text: string(raw)})
	require(t, e)
}
func askQueued(t *testing.T, h *Host, f Familiar, msg string) mindJob {
	t.Helper()
	v, e := h.Do(context.Background(), Command{Action: "chat-start", ID: f.ID, Text: msg})
	require(t, e)
	return v.(mindJob)
}
func finishQueued(t *testing.T, h *Host, f Familiar, j mindJob) mindJob {
	t.Helper()
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
		v, e := h.Do(context.Background(), Command{Action: "chat-poll", ID: f.ID, Other: j.ID})
		require(t, e)
		if result := v.(mindJob); result.Status != "pending" {
			return result
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("conversation job did not exit")
	return mindJob{}
}

func TestIndependentContextAndLanguageAcrossOneModel(t *testing.T) {
	h := machine(t, "Conversation", "desktop")
	f, g := born(t, h, "Frost"), born(t, h, "Kestrel")
	mindSetting(t, h, f, "de", "fox")
	mindSetting(t, h, g, "en", "cat")
	requests := make(chan string, 3)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"test-model"}]}`)
			return
		}
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var x struct {
			Messages []struct{ Role, Content string }
		}
		if json.NewDecoder(r.Body).Decode(&x) != nil || len(x.Messages) != 2 {
			w.WriteHeader(400)
			return
		}
		content := x.Messages[0].Content
		requests <- content
		line := "Hello, Kestrel!"
		if strings.Contains(content, "German") {
			line = "Hallo, Frost!"
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": line}}}})
	}))
	defer model.Close()
	require(t, h.DB.update(func(d *Durable) error {
		d.Config.Model = ModelConfig{Engine: "lm-studio", URL: model.URL + "/v1", Model: "test-model", Workers: 2}
		return nil
	}))
	for _, v := range []struct {
		f    Familiar
		text string
	}{{f, "amber telescope clue"}, {g, "cobalt bicycle clue"}} {
		_, e := h.Do(context.Background(), Command{Action: "remember", ID: v.f.ID, Text: v.text, Value: "private"})
		require(t, e)
	}
	v, e := h.Do(context.Background(), Command{Action: "inference-models"})
	require(t, e)
	if got := v.([]string); len(got) != 1 || got[0] != "test-model" {
		t.Fatal(got)
	}
	j := askQueued(t, h, f, "Do you remember the telescope?")
	if a := finishQueued(t, h, f, j); a.Answer.Text != "Hallo, Frost!" {
		t.Fatal(a)
	}
	j = askQueued(t, h, g, "Do you remember the bicycle?")
	if a := finishQueued(t, h, g, j); a.Answer.Text != "Hello, Kestrel!" {
		t.Fatal(a)
	}
	a, b := <-requests, <-requests
	if !strings.Contains(a, "amber telescope clue") || strings.Contains(a, "cobalt bicycle clue") || strings.Contains(b, "amber telescope clue") || !strings.Contains(b, "cobalt bicycle clue") {
		t.Fatal(a, b)
	}
	active, _ := h.resident(f.ID)
	if active.ID != f.ID || active.Name != f.Name || active.Personality != f.Personality || active.mind().Species != "fox" || len(active.mind().Recent) != 2 {
		t.Fatal(active)
	}
}

func TestMovingCancelsPendingGeneration(t *testing.T) {
	ctx := context.Background()
	a, b := machine(t, "Source", "desktop"), machine(t, "Dest", "portable")
	enroll(t, a, b)
	f := born(t, a, "Wölfchen")
	mindSetting(t, a, f, "de", "dragon")
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	defer close(release)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		started <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-release:
		case <-time.After(4 * time.Second):
		}
		fmt.Fprint(w, `{"response":"stale reply"}`)
	}))
	defer model.Close()
	require(t, a.DB.update(func(d *Durable) error {
		d.Config.Model = ModelConfig{Engine: "ollama", URL: model.URL, Model: "dummy", Workers: 1}
		return nil
	}))
	old, _ := a.resident(f.ID)
	_ = askQueued(t, a, old, "Was machst du?")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("model did not receive job")
	}
	require(t, a.move(ctx, f.ID, b.ID, "test"))
	current, ok := b.resident(f.ID)
	if !ok || current.mind().Species != "dragon" || len(current.mind().Recent) != 0 || current.Name != "Wölfchen" || activeCount(f.ID, a, b) != 1 {
		t.Fatal(current)
	}
	j := askQueued(t, b, current, "Was machst du?")
	if a := finishQueued(t, b, current, j); a.Answer.Mode != "local behaviour" || !strings.Contains(a.Answer.Text, "Meine aktuelle Aktivität") {
		t.Fatal(a)
	}
}

func TestTimedOutProviderFallsBack(t *testing.T) {
	h := machine(t, "Desk", "desktop")
	f := born(t, h, "Fox")
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(2500 * time.Millisecond):
		}
	}))
	defer model.Close()
	require(t, h.DB.update(func(d *Durable) error {
		d.Config.Model = ModelConfig{Engine: "ollama", URL: model.URL, Workers: 1, TimeoutSeconds: 1}
		return nil
	}))
	before := time.Now()
	j := askQueued(t, h, f, "are you tired")
	v := finishQueued(t, h, f, j)
	if v.Answer.Mode != "local behaviour" || v.Answer.Text == "" || time.Since(before) > 2200*time.Millisecond {
		t.Fatal(v)
	}
}
