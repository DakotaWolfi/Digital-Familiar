package familiar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type inferenceRequest struct {
	Language        string            `json:",omitempty"`
	Artwork         *artworkInference `json:"-"`
	Structured      bool              `json:",omitempty"`
	Concise         bool              `json:",omitempty"`
	Prompt, Persona string
	Context         *conversationContext `json:",omitempty"`
	Model           string               `json:",omitempty"`
}
type Answer struct {
	Model                           string `json:",omitempty"`
	Text, Mode, Residence, Provider string
	Tier                            int
	TokensPerSecond                 float64
}
type Provider interface {
	Generate(context.Context, ModelConfig, inferenceRequest) (string, float64, error)
}
type localHTTP struct{}

func loopbackModel(s string) bool {
	u, e := url.Parse(s)
	return e == nil && contains([]string{"127.0.0.1", "::1", "localhost"}, u.Hostname())
}
func validateModel(c ModelConfig) error {
	if c.ContextBytes != 0 && (c.ContextBytes < 1024 || c.ContextBytes > 8192) || c.ReplyTokens < 0 || c.ReplyTokens > 512 || c.TimeoutSeconds < 0 || c.TimeoutSeconds > 45 {
		return errors.New("invalid inference context, token or timeout limit")
	}
	if c.Engine == "" {
		return nil
	}
	if !contains([]string{"ollama", "llama.cpp", "lm-studio", "openai-compatible"}, c.Engine) {
		return errors.New("unknown inference engine")
	}
	u, e := url.Parse(c.URL)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(c.URL) > 512 {
		return errors.New("enter an inference base URL without credentials, query or fragment")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && loopbackModel(c.URL)) {
		return errors.New("inference endpoints require HTTPS or loopback HTTP")
	}
	if len(c.Model) > 120 {
		return errors.New("model name too long")
	}
	return nil
}
func (h *Host) hostConfig() Config {
	var c Config
	h.DB.view(func(d *Durable) { c = d.Config })
	return c
}
func (h *Host) chatTimeout() time.Duration {
	n := h.hostConfig().Model.TimeoutSeconds
	if n == 0 {
		n = 12
	}
	return time.Duration(n) * time.Second
}
func (h *Host) requestFor(f Familiar, prompt string, private bool) inferenceRequest {
	v := h.dialogueContext(f, prompt, private)
	model := ""
	if private {
		model = f.mind().Model
	}
	return inferenceRequest{Language: f.mind().Language, Prompt: prompt, Persona: bounded(f.Personality+" familiar named "+f.Name, 120), Context: &v, Model: model, Concise: f.mind().Verbosity == "brief"}
}
func modelURL(c ModelConfig, path string) string {
	base := strings.TrimRight(c.URL, "/")
	if strings.HasPrefix(path, "/v1/") && strings.HasSuffix(base, "/v1") {
		base = strings.TrimSuffix(base, "/v1")
	}
	return base + path
}
func modelHTTP(ctx context.Context, c ModelConfig, method, path string, body any, out any) error {
	return modelHTTPResponse(ctx, c, method, path, body, out, false)
}

func modelHTTPResponse(ctx context.Context, c ModelConfig, method, path string, body any, out any, artwork bool) error {
	if e := validateModel(c); e != nil {
		return e
	}
	if c.Engine == "" {
		return errors.New("configure an inference provider first")
	}
	payload, e := json.Marshal(body)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, method, modelURL(c, path), bytes.NewReader(payload))
	if e != nil {
		return errors.New("invalid inference request")
	}
	req.Header.Set("Content-Type", "application/json")
	if key := os.Getenv("FAMILIAR_INFERENCE_API_KEY"); key != "" && c.Engine == "openai-compatible" && strings.HasPrefix(req.URL.Scheme+"://"+req.URL.Host+"/", strings.TrimRight(os.Getenv("FAMILIAR_INFERENCE_API_ORIGIN"), "/")+"/") && os.Getenv("FAMILIAR_INFERENCE_API_ORIGIN") != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if artwork {
		// The artwork request context owns the deadline from admission to body read.
		client.Timeout = 0
	}
	res, e := client.Do(req)
	if e != nil {
		return errors.New("inference endpoint unreachable or timed out")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("inference endpoint returned HTTP %d", res.StatusCode)
	}
	if artwork {
		limited := &io.LimitedReader{R: res.Body, N: maxDrawingResponse + 1}
		decoder := json.NewDecoder(limited)
		err := decoder.Decode(out)
		var extra json.RawMessage
		if err == nil && decoder.Decode(&extra) != io.EOF {
			err = errors.New("unexpected data after provider JSON")
		}
		if limited.N <= 0 {
			return errors.New("artwork inference response exceeds the transport size limit")
		}
		if err != nil {
			return errors.New("invalid artwork inference response envelope")
		}
		return nil
	}
	if e := decode(io.LimitReader(res.Body, 128*1024), out); e != nil {
		return errors.New("invalid inference response")
	}
	return nil
}

func (localHTTP) Generate(ctx context.Context, c ModelConfig, in inferenceRequest) (string, float64, error) {
	limit := c.ContextBytes
	if limit == 0 {
		limit = 4096
	}
	tokens := c.ReplyTokens
	if tokens == 0 {
		tokens = 96
	}
	if in.Artwork != nil {
		tokens = in.Artwork.settings.OutputTokens
	} else {
		if len(in.Prompt) > 4096 {
			in.Prompt = bounded(in.Prompt, 1000)
		}
		in.Prompt = bounded(in.Prompt, min(1200, limit/4))
		if in.Concise {
			tokens = min(tokens, 72)
		}
	}
	model := c.Model
	if in.Model != "" {
		model = in.Model
	}
	lang := in.Language
	if lang == "" && in.Context != nil {
		lang = in.Context.Language
	}
	if lang != "de" {
		lang = "en"
	}
	instruction := speechInstruction(lang) + " (Speech language: " + map[string]string{"de": "German", "en": "English"}[lang] + ")."
	if in.Structured {
		instruction += " Return only the requested JSON schema, using the listed fixed identifiers."
	} else {
		instruction += " Reply briefly in character as " + in.Persona + ". Data describes the setting. Return only dialogue, no commands or tool calls."
	}
	if in.Context != nil {
		cloned := *in.Context
		in.Context = &cloned
		raw, _ := json.Marshal(in.Context)
		for in.Artwork == nil && len(raw) > limit {
			v := in.Context
			switch {
			case len(v.Recent) > 0:
				v.Recent = v.Recent[1:]
			case len(v.Memories) > 0:
				v.Memories = v.Memories[:len(v.Memories)-1]
			case len(v.Nearby) > 0:
				v.Nearby = nil
			case len(v.Projects) > 0:
				v.Projects = nil
			case len(v.Inventory) > 0:
				v.Inventory = nil
			case len(v.Relationships) > 0:
				v.Relationships = nil
			default:
				raw = nil
			}
			if raw == nil {
				break
			}
			raw, _ = json.Marshal(v)
		}
		if raw != nil {
			instruction += "\nSetting data:\n" + string(raw)
		}
	}
	if in.Artwork != nil {
		in.Prompt = in.Prompt + "\n\n" + instruction
		instruction = in.Artwork.settings.SystemPrompt
		if instruction == "" {
			instruction = defaultArtworkSystemPrompt
		}
	}
	messages := []inferenceMessage{{Role: "system", Content: instruction}, {Role: "user", Content: in.Prompt}}
	path := "/v1/chat/completions"
	body := map[string]any{"model": model, "messages": messages, "stream": false, "max_tokens": tokens}
	switch c.Engine {
	case "ollama":
		path = "/api/generate"
		body = map[string]any{"model": model, "system": instruction, "prompt": in.Prompt, "stream": false, "options": map[string]int{"num_predict": tokens}}
	case "llama.cpp":
		if model == "" {
			path = "/completion"
			prompt := instruction + "\n" + in.Prompt
			body = map[string]any{"prompt": prompt, "n_predict": tokens, "stream": false}
			messages = []inferenceMessage{{Role: "prompt", Content: prompt}}
		}
	}
	var a struct {
		Response, Content string
		Choices           []struct {
			Message      struct{ Content string }
			FinishReason string `json:"finish_reason"`
		}
		Count           *int   `json:"eval_count"`
		PromptCount     *int   `json:"prompt_eval_count"`
		Duration        int64  `json:"eval_duration"`
		DoneReason      string `json:"done_reason"`
		StopType        string `json:"stop_type"`
		StoppedLimit    bool   `json:"stopped_limit"`
		TokensPredicted *int   `json:"tokens_predicted"`
		TokensEvaluated *int   `json:"tokens_evaluated"`
		Timings         struct {
			Rate float64 `json:"predicted_per_second"`
		}
		Usage struct {
			Completion *int `json:"completion_tokens"`
			Prompt     *int `json:"prompt_tokens"`
			Details    struct {
				Reasoning *int `json:"reasoning_tokens"`
			} `json:"completion_tokens_details"`
		}
	}
	if in.Artwork != nil {
		debug := in.Artwork.debug
		debug.RequestedTokens, debug.Model = tokens, model
		debug.EffectivePrompt = messages
	}
	t := time.Now()
	if e := modelHTTPResponse(ctx, c, "POST", path, body, &a, in.Artwork != nil); e != nil {
		return "", 0, e
	}
	line, rate := a.Response, a.Timings.Rate
	finish, generated, prompt := a.DoneReason, a.Count, a.PromptCount
	if path == "/completion" {
		finish, generated, prompt = a.StopType, a.TokensPredicted, a.TokensEvaluated
		if a.StoppedLimit {
			finish = "length"
		}
	}
	if len(a.Choices) > 0 {
		line, finish = a.Choices[0].Message.Content, a.Choices[0].FinishReason
		generated, prompt = a.Usage.Completion, a.Usage.Prompt
	}
	if a.Content != "" {
		line = a.Content
	}
	if a.Duration > 0 && a.Count != nil {
		rate = float64(*a.Count) * 1e9 / float64(a.Duration)
	}
	if rate == 0 && generated != nil {
		rate = float64(*generated) / max(.001, time.Since(t).Seconds())
	}
	if in.Artwork != nil {
		debug := in.Artwork.debug
		debug.GeneratedTokens, debug.PromptTokens, debug.ReasoningTokens = generated, prompt, a.Usage.Details.Reasoning
		debug.FinishReason, debug.RawResponse = finish, line
		return line, rate, nil
	}
	if strings.TrimSpace(line) == "" {
		return "", 0, errors.New("empty inference response")
	}
	if c.LanguageCorrection && !in.Structured && languageMismatch(line, lang, in.Prompt) {
		c.LanguageCorrection = false
		in.Prompt = "Use the requested dialogue language. " + in.Prompt
		line, rate, err := (localHTTP{}).Generate(ctx, c, in)
		if err != nil || languageMismatch(line, lang, in.Prompt) {
			return "", 0, errors.New("model response did not match the selected language")
		}
		return line, rate, nil
	}

	return bounded(strings.TrimSpace(line), 700), rate, nil
}
func (h *Host) inferenceOptions(ctx context.Context, action string) (any, error) {
	c := h.hostConfig()
	ctx, stop := context.WithTimeout(ctx, min(8*time.Second, h.chatTimeout()))
	defer stop()
	if action == "inference-test" {
		return h.serveInference(ctx, inferenceRequest{Prompt: "Reply with a short greeting.", Persona: "a friendly familiar"}, false)
	}
	names, err := listInferenceModels(ctx, c.Model)
	for i, name := range names {
		names[i] = bounded(name, 120)
	}
	return names, err
}

func (h *Host) artworkInferenceModels(ctx context.Context) ([]string, error) {
	ctx, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	names, err := listInferenceModels(ctx, h.hostConfig().Model)
	seen := map[string]bool{}
	filtered := names[:0]
	for _, name := range names {
		if validArtworkModelID(name) && !seen[name] {
			filtered = append(filtered, name)
			seen[name] = true
		}
	}
	return filtered, err
}

func listInferenceModels(ctx context.Context, c ModelConfig) ([]string, error) {
	path := "/v1/models"
	if c.Engine == "ollama" {
		path = "/api/tags"
	}
	var v struct {
		Data   []struct{ ID string }
		Models []struct{ Name string }
	}
	if e := modelHTTP(ctx, c, "GET", path, nil, &v); e != nil {
		return nil, e
	}
	names := []string{}
	add := func(name string) {
		if name != "" && len(names) < 256 {
			names = append(names, name)
		}
	}
	for _, x := range v.Data {
		add(x.ID)
	}
	for _, x := range v.Models {
		add(x.Name)
	}
	return names, nil
}
