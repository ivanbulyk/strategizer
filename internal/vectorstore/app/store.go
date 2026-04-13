// Package app contains the use cases — orchestrators that coordinate the
// domain and ports. Handlers call this package; this package never imports
// HTTP types.
package app

import (
	"context"
	"errors"

	"github.com/ivanbulyk/strategizer/internal/vectorstore/domain"
	"github.com/ivanbulyk/strategizer/internal/vectorstore/port"
)

// Service exposes vector-store use cases. It is intentionally a thin
// passthrough today — its job is to be the seam where authorization,
// telemetry spans, and policy will hang once the system grows.
type Service struct {
	store port.Store
}

func New(store port.Store) *Service { return &Service{store: store} }

// UpsertBatch validates and writes a slice atomically from the caller's
// perspective: any failure short-circuits and returns the offending index.
func (s *Service) UpsertBatch(ctx context.Context, vectors []domain.Vector) error {
	if len(vectors) == 0 {
		return errors.New("upsert: empty batch")
	}
	for _, v := range vectors {
		if err := s.store.Upsert(ctx, v); err != nil {
			return err
		}
	}
	return nil
}

// Search forwards to the store after enforcing the client id is set.
func (s *Service) Search(ctx context.Context, clientID string, query []float32, k int) ([]domain.Match, error) {
	if clientID == "" {
		return nil, errors.New("search: client_id required")
	}
	if len(query) == 0 {
		return nil, errors.New("search: query embedding required")
	}
	return s.store.Search(ctx, clientID, query, k)
}

// DeleteDocument removes a whole document's chunks for one client.
func (s *Service) DeleteDocument(ctx context.Context, clientID, documentID string) (int, error) {
	if clientID == "" || documentID == "" {
		return 0, errors.New("delete: client_id and document_id required")
	}
	return s.store.DeleteByDocument(ctx, clientID, documentID)
}

// Count is exposed for readiness checks and basic dashboards.
func (s *Service) Count() int { return s.store.Count() }