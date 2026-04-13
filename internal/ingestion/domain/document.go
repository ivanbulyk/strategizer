// Package domain models the ingestion side: a Document is a unit of source
// material for one client, and a Chunk is the embedding-sized slice we
// store in the vector database.
package domain

// Document is one piece of source material — a brand guideline PDF, a
// meeting transcript, a campaign brief, etc. We store the raw text only;
// extraction from binary formats is the caller's job (or a future
// extractor service).
type Document struct {
	ID       string            `json:"id"`
	ClientID string            `json:"client_id"`
	Title    string            `json:"title"`
	Source   string            `json:"source,omitempty"` // url, drive id, etc.
	Text     string            `json:"text"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

// Chunk is a sub-region of a document. ChunkIndex preserves order so a
// future ranker can reconstruct neighborhoods.
type Chunk struct {
	ID         string
	DocumentID string
	ClientID   string
	ChunkIndex int
	Text       string
}