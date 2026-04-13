package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/ivanbulyk/strategizer/internal/ingestion/chunker"
	"github.com/ivanbulyk/strategizer/internal/ingestion/domain"
	"github.com/ivanbulyk/strategizer/internal/ingestion/port"
	"github.com/ivanbulyk/strategizer/pkg/idgen"
)

// Service ties chunking → embedding → vector store storage. It is
// deliberately synchronous: ingestion is rare, observable, and benefits
// from immediate feedback to the caller. If we ever need fire-and-forget,
// the api-gateway will accept the request and enqueue.
type Service struct {
	embedder port.Embedder
	store    port.VectorStore
	chunkCfg chunker.Config
}

func New(embedder port.Embedder, store port.VectorStore, cfg chunker.Config) *Service {
	return &Service{embedder: embedder, store: store, chunkCfg: cfg}
}

// Result is what the API returns to the caller after a successful ingest.
type Result struct {
	DocumentID string `json:"document_id"`
	Chunks     int    `json:"chunks"`
}

// Ingest splits, embeds, and stores a document. Embedding is batched in
// fixed-size groups so a huge document does not blow past the embedding
// service's max-batch limit.
const embedBatch = 64

func (s *Service) Ingest(ctx context.Context, doc domain.Document) (Result, error) {
	if doc.ClientID == "" {
		return Result{}, errors.New("ingest: client_id required")
	}
	if doc.Text == "" {
		return Result{}, errors.New("ingest: text required")
	}
	if doc.ID == "" {
		doc.ID = idgen.New()
	}

	chunks := chunker.Split(doc, s.chunkCfg)
	if len(chunks) == 0 {
		return Result{}, errors.New("ingest: no chunks produced")
	}

	// Embed in batches and accumulate vector records.
	records := make([]port.VectorRecord, 0, len(chunks))
	for start := 0; start < len(chunks); start += embedBatch {
		end := start + embedBatch
		if end > len(chunks) {
			end = len(chunks)
		}
		batch := chunks[start:end]
		texts := make([]string, len(batch))
		for i, c := range batch {
			texts[i] = c.Text
		}
		vecs, err := s.embedder.Embed(ctx, texts)
		if err != nil {
			return Result{}, fmt.Errorf("embed batch %d-%d: %w", start, end, err)
		}
		if len(vecs) != len(batch) {
			return Result{}, fmt.Errorf("embed batch returned %d vectors for %d texts", len(vecs), len(batch))
		}
		for i, c := range batch {
			records = append(records, port.VectorRecord{
				ID:         c.ID,
				ClientID:   c.ClientID,
				DocumentID: c.DocumentID,
				ChunkID:    c.ID,
				Text:       c.Text,
				Embedding:  vecs[i],
				Metadata:   doc.Metadata,
			})
		}
	}

	if err := s.store.UpsertVectors(ctx, records); err != nil {
		return Result{}, fmt.Errorf("upsert vectors: %w", err)
	}
	return Result{DocumentID: doc.ID, Chunks: len(records)}, nil
}

// DeleteDocument removes a document's chunks from the vector store.
func (s *Service) DeleteDocument(ctx context.Context, clientID, documentID string) (int, error) {
	if clientID == "" || documentID == "" {
		return 0, errors.New("delete: client_id and document_id required")
	}
	return s.store.DeleteDocument(ctx, clientID, documentID)
}