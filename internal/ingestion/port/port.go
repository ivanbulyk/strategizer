package port

import "context"

// Embedder is the inbound contract toward the embedding service. Returns
// embeddings parallel to the input slice.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// VectorStore is the inbound contract toward the vector-store service.
type VectorStore interface {
	UpsertVectors(ctx context.Context, vectors []VectorRecord) error
	DeleteDocument(ctx context.Context, clientID, documentID string) (int, error)
}

// VectorRecord is the wire shape we send to the vector store. Defined here
// rather than importing the vector-store domain package, so the ingestion
// service does not become coupled to that internal package.
type VectorRecord struct {
	ID         string            `json:"id"`
	ClientID   string            `json:"client_id"`
	DocumentID string            `json:"document_id"`
	ChunkID    string            `json:"chunk_id"`
	Text       string            `json:"text"`
	Embedding  []float32         `json:"embedding"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}