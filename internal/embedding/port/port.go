package port

import "context"

// Provider abstracts a single embedding backend (OpenAI, Cohere, Voyage,
// HuggingFace, local). The use case is provider-agnostic and routes via the
// service's configured default.
type Provider interface {
	Name() string
	DefaultModel() string
	Dimension(model string) int
	Embed(ctx context.Context, model string, texts []string) ([][]float32, error)
}