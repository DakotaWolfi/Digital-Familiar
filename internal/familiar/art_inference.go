package familiar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxDrawingOperations = 24
const maxDrawingResponse = 2 * 1024 * 1024
const defaultArtworkSystemPrompt = "You are a pixel artist. Compose a clear focal subject with a readable silhouette, intentional contrast and a palette that suits the familiar. Use layering and negative space to give the scene depth. Make each drawing operation contribute to the composition."

type ArtworkInferenceSettings struct {
	OutputTokens, TimeoutSeconds, MaxOperations int
	Model, SystemPrompt                         string `json:",omitempty"`
}

func artworkInferenceSettings(d *Durable) ArtworkInferenceSettings {
	if d.ArtworkInference != nil && d.ArtworkInference.valid() {
		return *d.ArtworkInference
	}
	return ArtworkInferenceSettings{OutputTokens: 4096, TimeoutSeconds: 180, MaxOperations: 16}
}

func (s ArtworkInferenceSettings) valid() bool {
	return s.OutputTokens >= 1 && s.OutputTokens <= 16384 &&
		s.TimeoutSeconds >= 1 && s.TimeoutSeconds <= 600 &&
		s.MaxOperations >= 1 && s.MaxOperations <= maxDrawingOperations
}

func (s ArtworkInferenceSettings) timeout() time.Duration {
	return time.Duration(s.TimeoutSeconds) * time.Second
}

func decodeArtworkInferenceSettings(raw string) (ArtworkInferenceSettings, error) {
	var cfg ArtworkInferenceSettings
	if json.Unmarshal([]byte(raw), &cfg) != nil || !cfg.valid() {
		return cfg, errors.New("artwork inference needs 1–16384 output tokens, 1–600 seconds and 1–24 operations")
	}
	cfg.Model = strings.TrimSpace(cfg.Model)
	if !validArtworkModelID(cfg.Model) {
		return cfg, errors.New("artwork model ID must be at most 120 bytes with no control characters")
	}
	if utf8.RuneCountInString(cfg.SystemPrompt) > 4096 || strings.ContainsRune(cfg.SystemPrompt, 0) {
		return cfg, errors.New("artwork system prompt must be at most 4096 characters and contain no NUL")
	}
	if strings.TrimSpace(cfg.SystemPrompt) == "" || cfg.SystemPrompt == defaultArtworkSystemPrompt {
		cfg.SystemPrompt = ""
	}
	return cfg, nil
}

func validArtworkModelID(id string) bool {
	return len(id) <= 120 && strings.IndexFunc(id, unicode.IsControl) == -1
}

type artworkInferencePanel struct {
	ArtworkInferenceSettings
	DefaultSystemPrompt string
}

func (h *Host) artworkInferenceConfig(c Command) (artworkInferencePanel, error) {
	panel := artworkInferencePanel{DefaultSystemPrompt: defaultArtworkSystemPrompt}
	switch c.Value {
	case "":
		h.DB.view(func(d *Durable) { panel.ArtworkInferenceSettings = artworkInferenceSettings(d) })
		return panel, nil
	case "save":
		cfg, err := decodeArtworkInferenceSettings(c.Text)
		if err != nil {
			return panel, err
		}
		panel.ArtworkInferenceSettings = cfg
		return panel, h.DB.update(func(d *Durable) error { d.ArtworkInference = &cfg; return nil })
	default:
		return panel, errors.New("unknown artwork inference settings action")
	}
}

type inferenceMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ArtworkInferenceDiagnostics struct {
	Model           string
	EffectivePrompt []inferenceMessage `json:",omitempty"`
	RequestedTokens int
	GeneratedTokens *int `json:",omitempty"`
	PromptTokens    *int `json:",omitempty"`
	ReasoningTokens *int `json:",omitempty"`
	FinishReason    string
	ElapsedMillis   int64
	RawResponse     string
	ValidationError string
	FallbackReason  string
	Truncated       bool
}

type artworkInference struct {
	settings ArtworkInferenceSettings
	debug    *ArtworkInferenceDiagnostics
}

func (h *Host) generateDrawing(ctx context.Context, artist Familiar, draft PaintingDraft, favourite string, settings ArtworkInferenceSettings, debug *ArtworkInferenceDiagnostics) (DrawingPlan, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, settings.timeout())
	defer cancel()
	prompt := fmt.Sprintf(`Design an original painting on a %d×%d RGB canvas as this familiar. Return exactly one complete JSON object, with no commentary or markdown. Example (choose your own scene):
{"title":"Evening","subject":"A lake","description":"I remembered the quiet shore.","palette":["204060","91aec4"],"ops":[{"kind":"fill","colour":0}]}
Use 1–12 six-digit RGB hex colours without #. "colour" and "to" are zero-based palette indices. Use 1–%d operations in back-to-front order. Coordinates are integer x,y pairs in [0,%d] × [0,%d]. "points" is a flat list [x1,y1,x2,y2,...].
Operations and their required fields (besides "kind" and "colour"):
- fill paints the entire canvas and takes no points. Use rectangle, ellipse or polygon to fill an area.
- gradient paints the entire canvas vertically, takes "to" as its ending colour and no points.
- pixel takes one point. line takes two endpoints.
- rectangle, circle and ellipse are filled and take two opposite bounding corners. A circle needs a square bounding box.
- polygon is filled and takes 3–12 vertices in order.
- shape takes two opposite bounding corners and "shape" equal to "diamond" or "leaf".
Omit unused fields. Use a title of at most 56 characters, a subject of at most 60 and a description of at most 160, in the familiar's language.
Favourite colour: %s. Painting experience: %d.`, draft.Width, draft.Height, settings.MaxOperations, draft.Width-1, draft.Height-1, favourite, artist.life().Habits["paint"])
	if draft.Budget != (Pigment{}) {
		prompt += fmt.Sprintf(" Available RGB channel budgets: %v at paint coverage %d.", draft.Budget, draft.Coverage)
	}
	req := h.requestFor(artist, prompt, true)
	if settings.Model != "" {
		req.Model = settings.Model
	}
	req.Artwork, req.Structured, req.Concise = &artworkInference{settings, debug}, true, false
	start := time.Now()
	answer, err := h.serveInference(ctx, req, false)
	debug.ElapsedMillis = time.Since(start).Milliseconds()
	if err != nil {
		debug.FallbackReason = err.Error()
		return DrawingPlan{}, nil, err
	}
	if debug.FinishReason == "length" || debug.FinishReason == "limit" || debug.FinishReason == "max_tokens" {
		debug.Truncated = true
		err = errors.New("truncated drawing JSON: provider stopped at its output token limit")
	} else if strings.TrimSpace(answer.Text) == "" {
		err = errors.New("provider returned no drawing JSON")
	}
	var plan DrawingPlan
	var raw []byte
	if err == nil {
		plan, err = parseDrawingPlan(answer.Text)
		debug.Truncated = errors.Is(err, errTruncatedDrawing)
	}
	if err == nil && len(plan.Ops) > settings.MaxOperations {
		err = fmt.Errorf("drawing has %d operations, limit is %d", len(plan.Ops), settings.MaxOperations)
	}
	if err == nil && languageMismatch(plan.Title+". "+plan.Description, artist.mind().Language, "") {
		err = errors.New("artwork text did not match the familiar’s language")
	}
	if err == nil {
		raw, err = drawPainting(plan, draft.Width, draft.Height)
	}
	if err != nil {
		debug.ValidationError = err.Error()
		debug.FallbackReason = "The model did not return a valid drawing plan."
		if debug.Truncated {
			debug.FallbackReason = "The model returned truncated drawing JSON."
		}
	}
	if err == nil && ctx.Err() != nil {
		err = fmt.Errorf("artwork inference: %w", ctx.Err())
		debug.FallbackReason = err.Error()
	}
	return plan, raw, err
}
