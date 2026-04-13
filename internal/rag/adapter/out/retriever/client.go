// Package retriever calls the vector store search endpoint.
package retriever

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
	cb := resilience.NewCircuitBreaker(resilience.CBConfig{Name: "rag->vectorstore"})
	return &Client{
		baseURL: baseURL,
		http:    httpx.NewClient(10*time.Second, cb, resilience.DefaultRetry),
	}
}

type searchReq struct {
	ClientID  string    `json:"client_id"`
	Embedding []float32 `json:"embedding"`
	K         int       `json:"k"`
}

// vectorPayload mirrors the on-the-wire vector-store match. We map it to
// the rag-local Match shape so the rest of the service stays decoupled.
type vectorPayload struct {
	Vector struct {
		DocumentID string            `json:"document_id"`
		ChunkID    string            `json:"chunk_id"`
		Text       string            `json:"text"`
		Metadata   map[string]string `json:"metadata"`
	} `json:"vector"`
	Score float32 `json:"score"`
}

type searchResp struct {
	Matches []vectorPayload `json:"matches"`
}

func (c *Client) Search(ctx context.Context, clientID string, embedding []float32, k int) ([]port.Match, error) {
	var r searchResp
	err := c.http.DoJSON(ctx, "POST", c.baseURL+"/v1/search",
		searchReq{ClientID: clientID, Embedding: embedding, K: k}, &r, nil)
	if err != nil {
		return nil, err
	}
	out := make([]port.Match, len(r.Matches))
	for i, m := range r.Matches {
		out[i] = port.Match{
			DocumentID: m.Vector.DocumentID,
			ChunkID:    m.Vector.ChunkID,
			Text:       m.Vector.Text,
			Score:      m.Score,
			Metadata:   m.Vector.Metadata,
		}
	}
	return out, nil
}