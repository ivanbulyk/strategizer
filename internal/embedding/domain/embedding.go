// Package domain holds the embedding service's value types. Embeddings
// are dimensionally heterogeneous across providers (OpenAI text-embedding-
// 3-small is 1536, voyage-2 is 1024, local stub is 384), so the dimension
// is part of the response.
package domain

// Request is one batch of texts to embed.
type Request struct {
	Texts []string `json:"texts"`
	Model string   `json:"model,omitempty"` // optional override
}

// Result is the parallel response: Embeddings[i] is the vector for Texts[i].
type Result struct {
	Provider   string      `json:"provider"`
	Model      string      `json:"model"`
	Dimension  int         `json:"dimension"`
	Embeddings [][]float32 `json:"embeddings"`
}