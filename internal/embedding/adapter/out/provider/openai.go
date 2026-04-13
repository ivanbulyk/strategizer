package provider

import (
	"context"
	"errors"
	"time"

	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/resilience"
)

// OpenAI embeds text via the /v1/embeddings endpoint. We hard-code two
// model dimensions; passing any other model returns 0 from Dimension and
// the use case will reject it.
type OpenAI struct {
	apiKey  string
	baseURL string
	client  *httpx.Client
	model   string
}

// NewOpenAI builds the provider with a per-provider circuit breaker. The
// breaker scope is intentionally one-per-instance — sharing it across
// providers would let one bad upstream poison the others.
func NewOpenAI(apiKey, baseURL, defaultModel string) *OpenAI {
	if baseURL == "" {
		baseURL = "https://api.openai.com"
	}
	if defaultModel == "" {
		defaultModel = "text-embedding-3-small"
	}
	cb := resilience.NewCircuitBreaker(resilience.CBConfig{
		Name:           "openai-embeddings",
		Threshold:      0.5,
		MinRequests:    20,
		Cooldown:       30 * time.Second,
		WindowDuration: 60 * time.Second,
	})
	return &OpenAI{
		apiKey:  apiKey,
		baseURL: baseURL,
		model:   defaultModel,
		client:  httpx.NewClient(20*time.Second, cb, resilience.DefaultRetry),
	}
}

func (o *OpenAI) Name() string         { return "openai" }
func (o *OpenAI) DefaultModel() string { return o.model }

func (o *OpenAI) Dimension(model string) int {
	switch model {
	case "text-embedding-3-small":
		return 1536
	case "text-embedding-3-large":
		return 3072
	case "text-embedding-ada-002":
		return 1536
	}
	return 0
}

type openaiReq struct {
	Input []string `json:"input"`
	Model string   `json:"model"`
}

type openaiResp struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
		Index     int       `json:"index"`
	} `json:"data"`
}

func (o *OpenAI) Embed(ctx context.Context, model string, texts []string) ([][]float32, error) {
	if o.apiKey == "" {
		return nil, errors.New("openai: missing api key")
	}
	if model == "" {
		model = o.model
	}
	var resp openaiResp
	err := o.client.DoJSON(ctx, "POST", o.baseURL+"/v1/embeddings",
		openaiReq{Input: texts, Model: model}, &resp,
		map[string]string{"Authorization": "Bearer " + o.apiKey},
	)
	if err != nil {
		return nil, err
	}
	out := make([][]float32, len(resp.Data))
	for _, d := range resp.Data {
		if d.Index >= 0 && d.Index < len(out) {
			out[d.Index] = d.Embedding
		}
	}
	return out, nil
}