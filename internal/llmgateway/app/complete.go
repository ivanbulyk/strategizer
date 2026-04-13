package app

import (
	"context"
	"errors"

	"github.com/ivanbulyk/strategizer/internal/llmgateway/adapter/out/provider"
	"github.com/ivanbulyk/strategizer/internal/llmgateway/domain"
)

// Service is the LLM gateway use case layer. The registry is the only
// dependency — adding a new provider is one constructor call in main.go,
// no app-layer changes.
type Service struct {
	reg *provider.Registry
}

func New(reg *provider.Registry) *Service { return &Service{reg: reg} }

func (s *Service) Complete(ctx context.Context, req domain.CompletionRequest) (domain.CompletionResponse, error) {
	if len(req.Messages) == 0 {
		return domain.CompletionResponse{}, errors.New("complete: empty messages")
	}
	p, err := s.reg.Get(req.Provider)
	if err != nil {
		return domain.CompletionResponse{}, err
	}
	return p.Complete(ctx, req)
}

// Providers exposes the registered backend names.
func (s *Service) Providers() []string { return s.reg.Names() }