package provider

import (
	"context"
	"errors"
	"time"

	"github.com/ivanbulyk/strategizer/internal/llmgateway/domain"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/resilience"
)

// Anthropic implements the /v1/messages API. The Messages API treats the
// system prompt as a top-level field rather than a message, so we lift any
// system messages out before serializing.
type Anthropic struct {
	apiKey       string
	baseURL      string
	defaultModel string
	apiVersion   string
	client       *httpx.Client
}

func NewAnthropic(apiKey, baseURL, defaultModel string) *Anthropic {
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	if defaultModel == "" {
		defaultModel = "claude-sonnet-4-6"
	}
	cb := resilience.NewCircuitBreaker(resilience.CBConfig{
		Name:           "anthropic-messages",
		Threshold:      0.5,
		MinRequests:    20,
		Cooldown:       30 * time.Second,
		WindowDuration: 60 * time.Second,
	})
	return &Anthropic{
		apiKey:       apiKey,
		baseURL:      baseURL,
		defaultModel: defaultModel,
		apiVersion:   "2023-06-01",
		client:       httpx.NewClient(60*time.Second, cb, resilience.DefaultRetry),
	}
}

func (a *Anthropic) Name() string         { return "anthropic" }
func (a *Anthropic) DefaultModel() string { return a.defaultModel }

type anthropicMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicReq struct {
	Model       string         `json:"model"`
	System      string         `json:"system,omitempty"`
	Messages    []anthropicMsg `json:"messages"`
	MaxTokens   int            `json:"max_tokens"`
	Temperature float64        `json:"temperature,omitempty"`
}

type anthropicResp struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Model      string `json:"model"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

func (a *Anthropic) Complete(ctx context.Context, req domain.CompletionRequest) (domain.CompletionResponse, error) {
	if a.apiKey == "" {
		return domain.CompletionResponse{}, errors.New("anthropic: missing api key")
	}
	model := req.Model
	if model == "" {
		model = a.defaultModel
	}
	maxTok := req.MaxTokens
	if maxTok <= 0 {
		maxTok = 1024
	}

	var system string
	msgs := make([]anthropicMsg, 0, len(req.Messages))
	for _, m := range req.Messages {
		if m.Role == domain.RoleSystem {
			if system != "" {
				system += "\n\n"
			}
			system += m.Content
			continue
		}
		msgs = append(msgs, anthropicMsg{Role: string(m.Role), Content: m.Content})
	}
	if len(msgs) == 0 {
		return domain.CompletionResponse{}, errors.New("anthropic: at least one user message required")
	}

	body := anthropicReq{
		Model:       model,
		System:      system,
		Messages:    msgs,
		MaxTokens:   maxTok,
		Temperature: req.Temperature,
	}
	var resp anthropicResp
	err := a.client.DoJSON(ctx, "POST", a.baseURL+"/v1/messages", body, &resp,
		map[string]string{
			"x-api-key":         a.apiKey,
			"anthropic-version": a.apiVersion,
		},
	)
	if err != nil {
		return domain.CompletionResponse{}, err
	}
	var content string
	for _, c := range resp.Content {
		if c.Type == "text" {
			content += c.Text
		}
	}
	return domain.CompletionResponse{
		Provider:     a.Name(),
		Model:        resp.Model,
		Content:      content,
		StopReason:   resp.StopReason,
		InputTokens:  resp.Usage.InputTokens,
		OutputTokens: resp.Usage.OutputTokens,
	}, nil
}