// Package embedder calls the embedding service. Same shape as the
// ingestion service's outbound client; duplicated rather than shared so
// each service owns its wire types and can evolve independently.
package embedder

import (
	"context"
	"time"

	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/resilience"
)

type Client struct {
	baseURL string
	http    *httpx.Client
}

func New(baseURL string) *Client {
	cb := resilience.NewCircuitBreaker(resilience.CBConfig{Name: "rag->embedding"})
	return &Client{
		baseURL: baseURL,
		http:    httpx.NewClient(15*time.Second, cb, resilience.DefaultRetry),
	}
}

type req struct {
	Texts []string `json:"texts"`
}
type resp struct {
	Embeddings [][]float32 `json:"embeddings"`
}

func (c *Client) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	var r resp
	if err := c.http.DoJSON(ctx, "POST", c.baseURL+"/v1/embed",
		req{Texts: texts}, &r, nil); err != nil {
		return nil, err
	}
	return r.Embeddings, nil
}