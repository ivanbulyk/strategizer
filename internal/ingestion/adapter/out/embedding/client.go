// Package embedding is the outbound HTTP client toward the embedding
// service. It exists so the use case can depend on a port, not on the wire
// format of another service.
package embedding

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
	cb := resilience.NewCircuitBreaker(resilience.CBConfig{Name: "ingestion->embedding"})
	return &Client{
		baseURL: baseURL,
		http:    httpx.NewClient(30*time.Second, cb, resilience.DefaultRetry),
	}
}

type embedReq struct {
	Texts []string `json:"texts"`
}

type embedResp struct {
	Embeddings [][]float32 `json:"embeddings"`
}

func (c *Client) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	var resp embedResp
	if err := c.http.DoJSON(ctx, "POST", c.baseURL+"/v1/embed",
		embedReq{Texts: texts}, &resp, nil); err != nil {
		return nil, err
	}
	return resp.Embeddings, nil
}