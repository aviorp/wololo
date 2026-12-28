package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"google.golang.org/genai"
)

const (
	DEFAULT_TIMEOUT  = 30 * time.Second
	JSON_MIME        = "application/json"
	CALL_TEMPERATURE = 0.3
)

type Gemini struct {
	client  *genai.Client
	model   string
	timeout time.Duration
	// Set after the API rejects the thinking level, so later calls skip it.
	plainThinking atomic.Bool
}

var _ Client = (*Gemini)(nil)

func NewGemini(ctx context.Context, apiKey, model string, timeout time.Duration) (*Gemini, error) {
	if apiKey == "" {
		return nil, errors.New("llm: empty API key")
	}
	if timeout <= 0 {
		timeout = DEFAULT_TIMEOUT
	}
	c, err := genai.NewClient(ctx, &genai.ClientConfig{APIKey: apiKey, Backend: genai.BackendGeminiAPI})
	if err != nil {
		return nil, fmt.Errorf("creating gemini client: %w", err)
	}
	return &Gemini{client: c, model: model, timeout: timeout}, nil
}

func (g *Gemini) Generate(ctx context.Context, req Request) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()

	parts := []*genai.Part{genai.NewPartFromText(req.Prompt)}
	if len(req.Image) > 0 {
		parts = append(parts, genai.NewPartFromBytes(req.Image, req.ImageMIME))
	}
	temp := float32(CALL_TEMPERATURE)
	cfg := &genai.GenerateContentConfig{
		ResponseMIMEType: JSON_MIME,
		Temperature:      &temp,
	}
	if req.System != "" {
		cfg.SystemInstruction = genai.NewContentFromText(req.System, genai.RoleUser)
	}
	if req.Schema != nil {
		cfg.ResponseSchema = toGenai(req.Schema)
	}

	contents := []*genai.Content{genai.NewContentFromParts(parts, genai.RoleUser)}
	if !g.plainThinking.Load() {
		cfg.ThinkingConfig = &genai.ThinkingConfig{ThinkingLevel: genai.ThinkingLevelMinimal}
	}
	resp, err := g.client.Models.GenerateContent(ctx, g.model, contents, cfg)
	if err != nil && cfg.ThinkingConfig != nil && isBadRequest(err) {
		g.plainThinking.Store(true)
		cfg.ThinkingConfig = nil
		resp, err = g.client.Models.GenerateContent(ctx, g.model, contents, cfg)
	}
	if err != nil {
		return "", fmt.Errorf("gemini generate: %w", err)
	}
	text := resp.Text()
	if text == "" {
		return "", errors.New("gemini returned no text")
	}
	return text, nil
}

func isBadRequest(err error) bool {
	var apiErr genai.APIError
	return errors.As(err, &apiErr) && apiErr.Code == http.StatusBadRequest
}

func toGenai(s *Schema) *genai.Schema {
	if s == nil {
		return nil
	}
	out := &genai.Schema{
		Type:     genai.Type(s.Type),
		Enum:     s.Enum,
		Required: s.Required,
		Items:    toGenai(s.Items),
	}
	if s.Nullable {
		n := true
		out.Nullable = &n
	}
	if len(s.Properties) > 0 {
		out.Properties = make(map[string]*genai.Schema, len(s.Properties))
		for k, v := range s.Properties {
			out.Properties[k] = toGenai(v)
		}
	}
	return out
}
