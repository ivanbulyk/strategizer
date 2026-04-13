package provider

import (
	"context"
	"errors"
	"time"

	"github.com/ivanbulyk/strategizer/internal/llmgateway/domain"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/resilience"
)

// OpenAI talks to /v1/chat/completions. The role names line up 1:1 with our
// domain (system/user/assistant) so the translation is trivial.
type OpenAI struct {
	apiKey       string
	baseURL      string
	defaultModel string
	client       *httpx.Client
}

func NewOpenAI(apiKey, baseURL, defaultModel string) *OpenAI {
	if baseURL == "" {
		baseURL = "https://api.openai.com"
	}
	if defaultModel == "" {
		defaultModel = "gpt-4o-mini"
	}
	cb := resilience.NewCircuitBreaker(resilience.CBConfig{
		Name:           "openai-chat",
		Threshold:      0.5,
		MinRequests:    20,
		Cooldown:       30 * time.Second,
		WindowDuration: 60 * time.Second,
	})
	return &OpenAI{
		apiKey:       apiKey,
		baseURL:      baseURL,
		defaultModel: defaultModel,
		client:       httpx.NewClient(60*time.Second, cb, resilience.DefaultRetry),
	}
}

func (o *OpenAI) Name() string         { return "openai" }
func (o *OpenAI) DefaultModel() string { return o.defaultModel }

type openaiMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openaiReq struct {
	Model       string      `json:"model"`
	Messages    []openaiMsg `json:"messages"`
	MaxTokens   int         `json:"max_tokens,omitempty"`
	Temperature float64     `json:"temperature,omitempty"`
}

type openaiResp struct {
	Model   string `json:"model"`
	Choices []struct {
		Message      openaiMsg `json:"message"`
		FinishReason string    `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

func (o *OpenAI) Complete(ctx context.Context, req domain.CompletionRequest) (domain.CompletionResponse, error) {
	if o.apiKey == "" {
		return domain.CompletionResponse{}, errors.New("openai: missing api key")
	}
	model := req.Model
	if model == "" {
		model = o.defaultModel
	}
	msgs := make([]openaiMsg, 0, len(req.Messages))
	for _, m := range req.Messages {
		msgs = append(msgs, openaiMsg{Role: string(m.Role), Content: m.Content})
	}
	body := openaiReq{
		Model:       model,
		Messages:    msgs,
		MaxTokens:   req.MaxTokens,
		Temperature: req.Temperature,
	}
	var resp openaiResp
	err := o.client.DoJSON(ctx, "POST", o.baseURL+"/v1/chat/completions", body, &resp,
		map[string]string{"Authorization": "Bearer " + o.apiKey},
	)
	if err != nil {
		return domain.CompletionResponse{}, err
	}
	if len(resp.Choices) == 0 {
		return domain.CompletionResponse{}, errors.New("openai: empty choices")
	}
	c := resp.Choices[0]
	return domain.CompletionResponse{
		Provider:     o.Name(),
		Model:        resp.Model,
		Content:      c.Message.Content,
		StopReason:   c.FinishReason,
		InputTokens:  resp.Usage.PromptTokens,
		OutputTokens: resp.Usage.CompletionTokens,
	}, nil
}