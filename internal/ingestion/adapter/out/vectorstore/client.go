// Package vectorstore is the outbound HTTP client toward the vector store.
package vectorstore

import (
	"context"
	"net/url"
	"time"

	"github.com/ivanbulyk/strategizer/internal/ingestion/port"
	"github.com/ivanbulyk/strategizer/pkg/httpx"
	"github.com/ivanbulyk/strategizer/pkg/resilience"
)

type Client struct {
	baseURL string
	http    *httpx.Client
}

func New(baseURL string) *Client {
	cb := resilience.NewCircuitBreaker(resilience.CBConfig{Name: "ingestion->vectorstore"})
	return &Client{
		baseURL: baseURL,
		http:    httpx.NewClient(15*time.Second, cb, resilience.DefaultRetry),
	}
}

type upsertReq struct {
	Vectors []port.VectorRecord `json:"vectors"`
}

func (c *Client) UpsertVectors(ctx context.Context, vectors []port.VectorRecord) error {
	return c.http.DoJSON(ctx, "POST", c.baseURL+"/v1/vectors",
		upsertReq{Vectors: vectors}, nil, nil)
}

func (c *Client) DeleteDocument(ctx context.Context, clientID, documentID string) (int, error) {
	u := c.baseURL + "/v1/documents/" + url.PathEscape(clientID) + "/" + url.PathEscape(documentID)
	var resp struct {
		Deleted int `json:"deleted"`
	}
	if err := c.http.DoJSON(ctx, "DELETE", u, nil, &resp, nil); err != nil {
		return 0, err
	}
	return resp.Deleted, nil
}