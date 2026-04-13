package port

import (
	"context"

	"github.com/ivanbulyk/strategizer/internal/llmgateway/domain"
)

// Provider is the contract every chat backend implements. Adapters live
// under adapter/out/provider and are wired by the registry at startup.
type Provider interface {
	Name() string
	DefaultModel() string
	Complete(ctx context.Context, req domain.CompletionRequest) (domain.CompletionResponse, error)
}