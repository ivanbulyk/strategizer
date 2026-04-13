// Package domain is the inner ring of the vector store: pure data and
// behavior with no dependencies on HTTP, storage, or transport. The cosine
// similarity helper lives here because it is part of the domain — vector
// math is what makes a "vector" useful.
package domain

import (
	"errors"
	"math"
)

// Vector is a single record in the index. ClientID isolates tenants — every
// query MUST be scoped by it. DocumentID + ChunkID let RAG cite the source.
type Vector struct {
	ID         string            `json:"id"`
	ClientID   string            `json:"client_id"`
	DocumentID string            `json:"document_id"`
	ChunkID    string            `json:"chunk_id"`
	Text       string            `json:"text"`
	Embedding  []float32         `json:"embedding"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

// Match is a search hit ranked by cosine similarity (higher is better).
type Match struct {
	Vector Vector  `json:"vector"`
	Score  float32 `json:"score"`
}

// Validate enforces the invariants the storage layer relies on.
func (v Vector) Validate() error {
	if v.ID == "" {
		return errors.New("vector: id required")
	}
	if v.ClientID == "" {
		return errors.New("vector: client_id required")
	}
	if len(v.Embedding) == 0 {
		return errors.New("vector: embedding required")
	}
	return nil
}

// CosineSimilarity returns the cosine of the angle between a and b.
// Inputs of differing length return 0 — the caller is responsible for
// ensuring all vectors in an index share the same dimensionality.
func CosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		ai, bi := float64(a[i]), float64(b[i])
		dot += ai * bi
		na += ai * ai
		nb += bi * bi
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return float32(dot / (math.Sqrt(na) * math.Sqrt(nb)))
}