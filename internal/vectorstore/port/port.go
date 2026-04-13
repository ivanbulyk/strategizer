// Package port lists the interfaces the vector store's use cases depend
// on. Adapters (file_store, in-memory, future pgvector) implement these.
package port

import (
	"context"

	"github.com/ivanbulyk/strategizer/internal/vectorstore/domain"
)

// Store is the persistence contract. All methods are scoped by client id
// at the use-case layer; the store itself just trusts what it gets.
type Store interface {
	Upsert(ctx context.Context, v domain.Vector) error
	Search(ctx context.Context, clientID string, query []float32, k int) ([]domain.Match, error)
	DeleteByDocument(ctx context.Context, clientID, documentID string) (int, error)
	Count() int
}