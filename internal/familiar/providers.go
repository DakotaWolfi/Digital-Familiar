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
	Language        string `json:",omitempty"`
	Drawing         bool   `json:"-"`
	Structured      bool   `json:",omitempty"`
	Concise         bool   `json:",omitempty"`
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
	res, e := client.Do(req)
	if e != nil {
		return errors.New("inference endpoint unreachable or timed out")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("inference endpoint returned HTTP %d", res.StatusCode)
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
	if len(in.Prompt) > 4096 {
		in.Prompt = bounded(in.Prompt, 1000)
	}
	in.Prompt = bounded(in.Prompt, min(1200, limit/4))
	tokens := c.ReplyTokens
	if tokens == 0 {
		tokens = 96
	}
	if in.Drawing && c.ReplyTokens == 0 {
		tokens = 512
	}
	if in.Concise {
		tokens = min(tokens, 72)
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
		for len(raw) > limit {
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
	messages := []map[string]string{{"role": "system", "content": instruction}, {"role": "user", "content": in.Prompt}}
	path := "/v1/chat/completions"
	body := map[string]any{"model": model, "messages": messages, "stream": false, "max_tokens": tokens}
	switch c.Engine {
	case "ollama":
		path = "/api/generate"
		body = map[string]any{"model": model, "system": instruction, "prompt": in.Prompt, "stream": false, "options": map[string]int{"num_predict": tokens}}
	case "llama.cpp":
		if model == "" {
			path = "/completion"
			body = map[string]any{"prompt": instruction + "\n" + in.Prompt, "n_predict": tokens, "stream": false}
		}
	}
	var a struct {
		Response, Content string
		Choices           []struct{ Message struct{ Content string } }
		Count             int   `json:"eval_count"`
		Duration          int64 `json:"eval_duration"`
		Timings           struct {
			Rate float64 `json:"predicted_per_second"`
		}
		Usage struct {
			Completion int `json:"completion_tokens"`
		}
	}
	t := time.Now()
	if e := modelHTTP(ctx, c, "POST", path, body, &a); e != nil {
		return "", 0, e
	}
	line, rate := a.Response, a.Timings.Rate
	if len(a.Choices) > 0 {
		line = a.Choices[0].Message.Content
	}
	if a.Content != "" {
		line = a.Content
	}
	if a.Duration > 0 {
		rate = float64(a.Count) * 1e9 / float64(a.Duration)
	}
	if rate == 0 && a.Usage.Completion > 0 {
		rate = float64(a.Usage.Completion) / max(.001, time.Since(t).Seconds())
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
	if in.Drawing {
		if len(line) > 8192 {
			return "", 0, errors.New("drawing response exceeds size limit")
		}
		return strings.TrimSpace(line), rate, nil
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
	path := "/v1/models"
	if c.Model.Engine == "ollama" {
		path = "/api/tags"
	}
	var v struct {
		Data   []struct{ ID string }
		Models []struct{ Name string }
	}
	if e := modelHTTP(ctx, c.Model, "GET", path, nil, &v); e != nil {
		return nil, e
	}
	names := []string{}
	for _, x := range v.Data {
		if x.ID != "" && len(names) < 256 {
			names = append(names, bounded(x.ID, 120))
		}
	}
	for _, x := range v.Models {
		if x.Name != "" && len(names) < 256 {
			names = append(names, bounded(x.Name, 120))
		}
	}
	return names, nil
}
