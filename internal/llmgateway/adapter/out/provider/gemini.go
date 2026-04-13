package provider

import (
	"context"
	"errors"
	"time"

	"github.com/ivanbulyk/strategizer/internal/llmgateway/domain"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/resilience"
)

// Gemini talks to generativelanguage.googleapis.com. Gemini's chat shape is
// "contents" with "parts"; system instructions go in a separate field.
type Gemini struct {
	apiKey       string
	baseURL      string
	defaultModel string
	client       *httpx.Client
}

func NewGemini(apiKey, baseURL, defaultModel string) *Gemini {
	if baseURL == "" {
		baseURL = "https://generativelanguage.googleapis.com"
	}
	if defaultModel == "" {
		defaultModel = "gemini-1.5-flash"
	}
	cb := resilience.NewCircuitBreaker(resilience.CBConfig{
		Name:           "gemini-chat",
		Threshold:      0.5,
		MinRequests:    20,
		Cooldown:       30 * time.Second,
		WindowDuration: 60 * time.Second,
	})
	return &Gemini{
		apiKey:       apiKey,
		baseURL:      baseURL,
		defaultModel: defaultModel,
		client:       httpx.NewClient(60*time.Second, cb, resilience.DefaultRetry),
	}
}

func (g *Gemini) Name() string         { return "gemini" }
func (g *Gemini) DefaultModel() string { return g.defaultModel }

type geminiPart struct {
	Text string `json:"text"`
}
type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}
type geminiSystem struct {
	Parts []geminiPart `json:"parts"`
}
type geminiReq struct {
	Contents          []geminiContent `json:"contents"`
	SystemInstruction *geminiSystem   `json:"systemInstruction,omitempty"`
	GenerationConfig  *struct {
		Temperature     float64 `json:"temperature,omitempty"`
		MaxOutputTokens int     `json:"maxOutputTokens,omitempty"`
	} `json:"generationConfig,omitempty"`
}

type geminiResp struct {
	Candidates []struct {
		Content      geminiContent `json:"content"`
		FinishReason string        `json:"finishReason"`
	} `json:"candidates"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
	} `json:"usageMetadata"`
}

func (g *Gemini) Complete(ctx context.Context, req domain.CompletionRequest) (domain.CompletionResponse, error) {
	if g.apiKey == "" {
		return domain.CompletionResponse{}, errors.New("gemini: missing api key")
	}
	model := req.Model
	if model == "" {
		model = g.defaultModel
	}

	var system *geminiSystem
	contents := make([]geminiContent, 0, len(req.Messages))
	for _, m := range req.Messages {
		switch m.Role {
		case domain.RoleSystem:
			if system == nil {
				system = &geminiSystem{}
			}
			system.Parts = append(system.Parts, geminiPart{Text: m.Content})
		case domain.RoleAssistant:
			contents = append(contents, geminiContent{Role: "model", Parts: []geminiPart{{Text: m.Content}}})
		default:
			contents = append(contents, geminiContent{Role: "user", Parts: []geminiPart{{Text: m.Content}}})
		}
	}
	body := geminiReq{Contents: contents, SystemInstruction: system}
	if req.MaxTokens > 0 || req.Temperature > 0 {
		body.GenerationConfig = &struct {
			Temperature     float64 `json:"temperature,omitempty"`
			MaxOutputTokens int     `json:"maxOutputTokens,omitempty"`
		}{Temperature: req.Temperature, MaxOutputTokens: req.MaxTokens}
	}

	url := g.baseURL + "/v1beta/models/" + model + ":generateContent?key=" + g.apiKey
	var resp geminiResp
	if err := g.client.DoJSON(ctx, "POST", url, body, &resp, nil); err != nil {
		return domain.CompletionResponse{}, err
	}
	if len(resp.Candidates) == 0 || len(resp.Candidates[0].Content.Parts) == 0 {
		return domain.CompletionResponse{}, errors.New("gemini: empty candidate")
	}
	var content string
	for _, p := range resp.Candidates[0].Content.Parts {
		content += p.Text
	}
	return domain.CompletionResponse{
		Provider:     g.Name(),
		Model:        model,
		Content:      content,
		StopReason:   resp.Candidates[0].FinishReason,
		InputTokens:  resp.UsageMetadata.PromptTokenCount,
		OutputTokens: resp.UsageMetadata.CandidatesTokenCount,
	}, nil
}