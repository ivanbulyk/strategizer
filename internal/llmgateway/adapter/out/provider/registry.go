package provider

import (
	"errors"
	"sync"

	"github.com/ivanbulyk/strategizer/internal/llmgateway/port"
)

// Registry is a name → provider lookup populated at startup. The use case
// resolves a request's Provider field through this; if empty, the default
// provider is used.
type Registry struct {
	mu        sync.RWMutex
	providers map[string]port.Provider
	def       string
}

func NewRegistry(defaultName string) *Registry {
	return &Registry{providers: map[string]port.Provider{}, def: defaultName}
}

func (r *Registry) Add(p port.Provider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[p.Name()] = p
}

func (r *Registry) Default() string { return r.def }

// Get returns the named provider, falling back to the default if name is
// empty. ErrUnknown is returned if neither resolves.
func (r *Registry) Get(name string) (port.Provider, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if name == "" {
		name = r.def
	}
	p, ok := r.providers[name]
	if !ok {
		return nil, errors.New("llm gateway: unknown provider: " + name)
	}
	return p, nil
}

// Names returns the list of registered providers — used by /v1/providers.
func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.providers))
	for n := range r.providers {
		out = append(out, n)
	}
	return out
}