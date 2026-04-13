package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/ivanbulyk/strategizer/internal/embedding/domain"
	"github.com/ivanbulyk/strategizer/internal/embedding/port"
)

// Service routes embedding requests to the configured provider. Adding a
// second provider tomorrow means injecting it here and letting clients pick
// via request field — no other layer changes.
type Service struct {
	provider port.Provider
}

func New(p port.Provider) *Service {
	return &Service{provider: p}
}

// Embed validates input and delegates to the provider. We cap batch size
// to keep individual provider calls bounded — large batches should be
// split by the caller (the ingestion service does this).
const maxBatch = 256

func (s *Service) Embed(ctx context.Context, req domain.Request) (domain.Result, error) {
	if len(req.Texts) == 0 {
		return domain.Result{}, errors.New("embed: empty texts")
	}
	if len(req.Texts) > maxBatch {
		return domain.Result{}, fmt.Errorf("embed: batch size %d exceeds max %d", len(req.Texts), maxBatch)
	}
	model := req.Model
	if model == "" {
		model = s.provider.DefaultModel()
	}
	vecs, err := s.provider.Embed(ctx, model, req.Texts)
	if err != nil {
		return domain.Result{}, err
	}
	dim := 0
	if len(vecs) > 0 {
		dim = len(vecs[0])
	}
	return domain.Result{
		Provider:   s.provider.Name(),
		Model:      model,
		Dimension:  dim,
		Embeddings: vecs,
	}, nil
}