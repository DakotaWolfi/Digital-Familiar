package familiar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type ArtPreview struct {
	Artwork            Toy
	Cost               Pigment
	GenerationMillis   int64
	Source, Diagnostic string
	Inference          *ArtworkInferenceDiagnostics `json:",omitempty"`
}

func (h *Host) canvasConfig(c Command) (CanvasSettings, error) {
	if c.Value == "" {
		var cfg CanvasSettings
		h.DB.view(func(d *Durable) { cfg = canvasSettings(d) })
		return cfg, nil
	}
	var cfg CanvasSettings
	if c.Value != "save" || json.Unmarshal([]byte(c.Text), &cfg) != nil || !cfg.valid() {
		return CanvasSettings{}, errors.New("choose a square size and coverage from the available settings")
	}
	return cfg, h.DB.update(func(d *Durable) error { d.CanvasSettings = &cfg; return nil })
}

func (h *Host) artPreview(ctx context.Context, c Command) (ArtPreview, error) {
	start := time.Now()
	out := ArtPreview{Source: "procedural"}
	if !validCanvas(c.X, c.X) || c.X < 64 || !(CanvasSettings{MaxSquare: c.X, Coverage: c.Y}).valid() ||
		(c.Value != "procedural" && c.Value != "model") {
		return out, errors.New("choose a supported square size, coverage and preview mode")
	}
	var settings ArtworkInferenceSettings
	if c.Value == "model" {
		if c.Text != "" {
			var err error
			settings, err = decodeArtworkInferenceSettings(c.Text)
			if err != nil {
				return out, err
			}
		} else {
			h.DB.view(func(d *Durable) { settings = artworkInferenceSettings(d) })
		}
	}
	if c.Name != "" {
		var cfg Durable
		if _, err := pixelCollectConfig(&cfg, fmt.Sprintf(`{"Source":"procedural","Size":8,"Interval":30,"Colour":%q}`, c.Name)); err != nil {
			return out, err
		}
	}
	if _, busy := h.activeJobs.LoadOrStore("local-art-preview", true); busy {
		return out, errors.New("one preview is already being generated")
	}
	defer h.activeJobs.Delete("local-art-preview")
	artist := Familiar{ID: "preview", Name: "Preview", Personality: "creative"}
	if c.ID != "" {
		var ok bool
		if artist, ok = h.resident(c.ID); !ok {
			return out, errors.New("choose a local familiar")
		}
	}
	l := artist.life()
	l.Habits = map[string]int{"paint": int(seedOf(id(), 0) % 30)}
	draft := PaintingDraft{Width: c.X, Height: c.X, Coverage: c.Y}
	cfg := Durable{PixelCollection: &PixelCollection{Colour: c.Name}}
	plan := fallbackDrawing(&cfg, artist, l, draft)
	var raw []byte
	if c.Value == "model" {
		out.Inference = &ArtworkInferenceDiagnostics{}
		if artProviderEnabled(h.hostConfig().Model, artist) {
			favourite := fragmentPreference(pixelCollection(&cfg), artist, l)
			proposed, pixels, err := h.generateDrawing(ctx, artist, draft, favourite, settings, out.Inference)
			if err == nil {
				plan, raw, out.Source = proposed, pixels, "model"
			}
		} else {
			out.Inference.FallbackReason = "Background inference is unavailable for this familiar."
		}
		out.Diagnostic = out.Inference.FallbackReason
	}
	if raw == nil {
		var err error
		raw, err = drawPainting(plan, c.X, c.X)
		if err != nil {
			return out, err
		}
	}
	picture, err := paintingPNG(raw, c.X, c.X)
	if err != nil {
		return out, err
	}
	out.Artwork = Toy{Kind: "painting", Name: plan.Title, ArtDescription: plan.Description, PixelSize: c.X, PixelHeight: c.X, PaintPNG: picture}
	out.Cost = imagePigment(raw)
	for i := range out.Cost {
		out.Cost[i] = paintAreaCost(out.Cost[i], c.Y)
	}
	out.GenerationMillis = time.Since(start).Milliseconds()
	return out, nil
}
