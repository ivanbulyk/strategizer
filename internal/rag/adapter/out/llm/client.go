// Package llm calls the LLM gateway. The wire shape mirrors the gateway's
// domain.CompletionRequest exactly; defining it here keeps the dependency
// direction clean.
package llm

import (
	"context"
	"time"

	"github.com/ivanbulyk/strategizer/internal/rag/port"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/resilience"
)

type Client struct {
	baseURL string
	http    *httpx.Client
}

func New(baseURL string) *Client {
	cb := resilience.NewCircuitBreaker(resilience.CBConfig{Name: "rag->llm-gateway"})
	return &Client{
		baseURL: baseURL,
		http:    httpx.NewClient(60*time.Second, cb, resilience.DefaultRetry),
	}
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type completionReq struct {
	Provider    string    `json:"provider,omitempty"`
	Model       string    `json:"model,omitempty"`
	Messages    []message `json:"messages"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Temperature float64   `json:"temperature,omitempty"`
}

type completionResp struct {
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	Content      string `json:"content"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
}

func (c *Client) Complete(ctx context.Context, in port.Completion) (port.CompletionResult, error) {
	body := completionReq{
		Provider:    in.Provider,
		Model:       in.Model,
		MaxTokens:   in.MaxTokens,
		Temperature: in.Temperature,
		Messages: []message{
			{Role: "system", Content: in.System},
			{Role: "user", Content: in.User},
		},
	}
	var r completionResp
	if err := c.http.DoJSON(ctx, "POST", c.baseURL+"/v1/complete", body, &r, nil); err != nil {
		return port.CompletionResult{}, err
	}
	return port.CompletionResult{
		Provider:     r.Provider,
		Model:        r.Model,
		Content:      r.Content,
		InputTokens:  r.InputTokens,
		OutputTokens: r.OutputTokens,
	}, nil
}