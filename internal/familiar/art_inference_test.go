package familiar

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const studioDrawing = `{"title":"Sunlight","subject":"Sky","description":"I like the quiet blue sky.","palette":["4466aa","eef4ff"],"ops":[{"kind":"fill","colour":0},{"kind":"fill","shape":"ellipse","colour":1,"points":[[2,3],[14,15]]}]}`

type studioRequest struct {
	Tokens   int `json:"max_tokens"`
	Model    string
	Messages []inferenceMessage
}

func TestArtworkInferenceLMStudioCompatibility(t *testing.T) {
	h := steppedMachine(t, "Studio", "desktop")
	requests := make(chan studioRequest, 3)
	fullDrawing := " \n" + studioDrawing + strings.Repeat(" ", 140*1024)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/models" {
			_, _ = fmt.Fprint(w, `{"data":[{"id":"studio/art"},{"id":"studio/chat"}]}`)
			return
		}
		var req studioRequest
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		requests <- req
		if req.Tokens == 4096 {
			// Slower than the configured ordinary conversation deadline.
			<-time.After(1150 * time.Millisecond)
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q,"reasoning_content":"separate provider reasoning"},"finish_reason":"stop"}],"usage":{"prompt_tokens":720,"completion_tokens":875,"completion_tokens_details":{"reasoning_tokens":613}}}`, fullDrawing)
			return
		}
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"Hello!"},"finish_reason":"stop"}]}`)
	}))
	defer model.Close()
	require(t, h.DB.update(func(d *Durable) error {
		d.Config.Model = ModelConfig{Engine: "lm-studio", URL: model.URL + "/v1", Model: "reasoning-test", Workers: 1, Background: true,
			ReplyTokens: 512, TimeoutSeconds: 1, ContextBytes: 1024}
		return nil
	}))
	models, err := h.artworkInferenceModels(context.Background())
	require(t, err)
	if strings.Join(models, ",") != "studio/art,studio/chat" {
		t.Fatalf("unexpected artwork model discovery: %v", models)
	}
	_, err = h.artworkInferenceConfig(Command{Value: "save", Text: `{"OutputTokens":4096,"TimeoutSeconds":180,"MaxOperations":16,"Model":"studio/art","SystemPrompt":"Make a distinctive silhouette."}`})
	require(t, err)
	out, err := h.artPreview(context.Background(), Command{Value: "model", X: 64, Y: 8})
	require(t, err)
	d := out.Inference
	if out.Source != "model" || out.Artwork.Name != "Sunlight" || d == nil || d.RequestedTokens != 4096 ||
		d.GeneratedTokens == nil || *d.GeneratedTokens != 875 || d.PromptTokens == nil || *d.PromptTokens != 720 ||
		d.ReasoningTokens == nil || *d.ReasoningTokens != 613 || d.FinishReason != "stop" || d.RawResponse != fullDrawing ||
		d.FallbackReason != "" || d.Truncated || d.ElapsedMillis < 1000 {
		t.Fatalf("incomplete diagnostics or model fallback: source=%s, title=%q, elapsed=%d, finish=%q, error=%q, raw bytes=%d",
			out.Source, out.Artwork.Name, d.ElapsedMillis, d.FinishReason, d.ValidationError, len(d.RawResponse))
	}
	req := <-requests
	if req.Tokens != 4096 || len(req.Messages) != 2 || !strings.Contains(req.Messages[1].Content, "Favourite colour") ||
		!strings.Contains(req.Messages[1].Content, "1–16 operations") {
		t.Fatalf("artwork inference used a conversation cap: %+v", req)
	}
	if req.Model != "studio/art" || d.Model != req.Model || req.Messages[0].Content != "Make a distinctive silhouette." ||
		len(d.EffectivePrompt) != 2 || d.EffectivePrompt[0] != req.Messages[0] || d.EffectivePrompt[1] != req.Messages[1] {
		t.Fatalf("artwork model or effective prompt did not match the provider request: %+v", req)
	}
	out, err = h.artPreview(context.Background(), Command{Value: "model", X: 64, Y: 8,
		Text: `{"OutputTokens":4096,"TimeoutSeconds":180,"MaxOperations":8,"Model":"studio/manual","SystemPrompt":""}`})
	require(t, err)
	req = <-requests
	if out.Source != "model" || req.Model != "studio/manual" || req.Messages[0].Content != defaultArtworkSystemPrompt ||
		!strings.Contains(req.Messages[1].Content, "1–8 operations") {
		t.Fatalf("preview-only model and reset prompt were not applied: %+v", req)
	}
	cfg, err := h.artworkInferenceConfig(Command{})
	require(t, err)
	if cfg.Model != "studio/art" || cfg.SystemPrompt != "Make a distinctive silhouette." || cfg.MaxOperations != 16 {
		t.Fatalf("preview changed saved artwork settings: %+v", cfg)
	}
	chat, err := h.serveInference(context.Background(), inferenceRequest{Prompt: strings.Repeat("test ", 500)}, false)
	require(t, err)
	req = <-requests
	if req.Tokens != 512 || req.Model != "reasoning-test" || len(req.Messages[1].Content) > 256 || chat.Text != "Hello!" ||
		strings.Contains(req.Messages[0].Content, cfg.SystemPrompt) {
		t.Fatal("artwork settings changed normal conversation limits")
	}
}

func TestArtworkInferenceReportsFallback(t *testing.T) {
	cases := []struct {
		name, content, reason, wantError string
		generated                        int
		truncated, stall                 bool
	}{
		{name: "token exhaustion", content: `{"title":"Sunlight","ops":[{"kind":"fill"`, reason: "length", wantError: "output token limit", generated: 512, truncated: true},
		{name: "reasoning consumed budget", reason: "length", wantError: "output token limit", truncated: true},
		{name: "truncated without length", content: `{"title":"Sunlight","ops":[`, reason: "stop", wantError: "incomplete JSON", truncated: true},
		{name: "invalid schema", content: strings.Replace(studioDrawing, "14,15", "64,15", 1), reason: "stop", wantError: "leaves the canvas"},
		{name: "operation limit", content: studioDrawing, reason: "stop", wantError: "limit is 1"},
		{name: "provider timeout", stall: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := steppedMachine(t, "Studio", "desktop")
			generated := tc.generated
			if generated == 0 {
				generated = 16384
			}
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req studioRequest
				if json.NewDecoder(r.Body).Decode(&req) != nil || req.Tokens != 16384 {
					t.Error("artwork output token override was lost")
				}
				if tc.stall {
					// Exercise the timeout while reading the response body.
					w.WriteHeader(http.StatusOK)
					w.(http.Flusher).Flush()
					<-r.Context().Done()
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
					"message": map[string]string{"content": tc.content}, "finish_reason": tc.reason}}, "usage": map[string]int{"completion_tokens": generated}})
			}))
			defer model.Close()
			operations := 16
			if tc.name == "operation limit" {
				operations = 1
			}
			require(t, h.DB.update(func(d *Durable) error {
				d.Config.Model = ModelConfig{Engine: "lm-studio", URL: model.URL, Workers: 1, Background: true, TimeoutSeconds: 45}
				d.ArtworkInference = &ArtworkInferenceSettings{OutputTokens: 16384, TimeoutSeconds: 1, MaxOperations: operations}
				return nil
			}))
			out, err := h.artPreview(context.Background(), Command{Value: "model", X: 64, Y: 8})
			require(t, err)
			d := out.Inference
			if out.Source != "procedural" || len(out.Artwork.PaintPNG) == 0 || d == nil || d.FallbackReason == "" ||
				d.Truncated != tc.truncated || d.RawResponse != tc.content || d.RequestedTokens != 16384 ||
				!strings.Contains(d.ValidationError, tc.wantError) {
				t.Fatalf("unexpected preview outcome: source=%q diagnostics=%+v", out.Source, d)
			}
			if tc.stall {
				if !strings.Contains(d.FallbackReason, "deadline exceeded") || d.ElapsedMillis < 900 || d.GeneratedTokens != nil {
					t.Fatalf("the artwork timeout was not reported: %+v", d)
				}
			} else if d.FinishReason != tc.reason || d.GeneratedTokens == nil || *d.GeneratedTokens != generated {
				t.Fatalf("provider finish and usage were lost: %+v", d)
			}
		})
	}
}

func TestArtworkDrawingCoordinatesAndReasoningWrapper(t *testing.T) {
	plan, err := parseDrawingPlan("<think>Planning the scene.</think>\n```json\n" + studioDrawing + "\n```")
	require(t, err)
	raw, err := drawPainting(plan, 64, 64)
	require(t, err)
	if got := fmt.Sprintf("%x / %x", raw[:3], raw[(9*64+8)*3:(9*64+8)*3+3]); got != "4466aa / eef4ff" {
		t.Fatalf("wrong flattening or filled shape raster: %s", got)
	}
	for _, points := range []string{`[[2,3,4],[14,15]]`, `[[null,3],[14,15]]`, `[[2,3],14,15]`, `[null,3,14,15]`} {
		bad := strings.Replace(studioDrawing, "[[2,3],[14,15]]", points, 1)
		if _, err := parseDrawingPlan(bad); err == nil {
			t.Fatalf("accepted malformed coordinates %s", points)
		}
	}
}

func TestAutonomousPaintingSnapshotsArtworkInferenceSettings(t *testing.T) {
	clock := makingFriendsClock(t)
	h := steppedMachine(t, "Studio", "desktop")
	artist := born(t, h, "Cedar")
	gallery := completeHouse(t, h, artist, "community gallery", 500, 700)
	canvas := supply(t, h, "cloth", gallery.X, gallery.Y)
	settings := ArtworkInferenceSettings{OutputTokens: 8192, TimeoutSeconds: 600, MaxOperations: 24,
		Model: "studio/art", SystemPrompt: "Paint a woodland scene."}
	require(t, h.DB.update(func(d *Durable) error {
		d.Pigments = Pigment{1000, 1000, 1000}
		d.Config.Model = ModelConfig{Engine: "lm-studio", URL: "http://127.0.0.1:1234/v1", Background: true, TimeoutSeconds: 1}
		d.ArtworkInference = &settings
		worldInit(d)
		life := artist.life()
		d.Work[artist.ID] = Work{Object: canvas.ID, ReturnState: "available", Kind: paintingDelivery}
		startPainting(d, gallery, &artist, &life, canvas)
		return nil
	}))
	start := now()
	clock.Add(55)
	cfg, err := h.artworkInferenceConfig(Command{Value: "save", Text: `{"OutputTokens":4096,"TimeoutSeconds":180,"MaxOperations":16}`})
	require(t, err)
	if cfg.ArtworkInferenceSettings != (ArtworkInferenceSettings{OutputTokens: 4096, TimeoutSeconds: 180, MaxOperations: 16}) {
		t.Fatal("new artwork settings were not saved")
	}
	h.DB.view(func(d *Durable) {
		draft := d.PaintingDrafts[artist.ID]
		if draft.Inference == nil || *draft.Inference != settings || draft.PlanUntil != start+600 || draft.PlanUntil <= now() {
			t.Fatalf("pending autonomous painting lost its configured limits: %+v", draft)
		}
	})
	if _, err := h.artworkInferenceConfig(Command{Value: "save", Text: `{"OutputTokens":16385,"TimeoutSeconds":601,"MaxOperations":25}`}); err == nil {
		t.Fatal("accepted artwork settings beyond hard ceilings")
	}
}
