package provider

import (
	"context"
	"strings"

	"github.com/ivanbulyk/strategizer/internal/llmgateway/domain"
)

// Local is a deterministic stub provider for offline development. It echoes
// the last user message prefixed with the assembled system prompt and a
// canned acknowledgement, so the RAG pipeline can be exercised without
// any API key.
type Local struct{}

func NewLocal() *Local { return &Local{} }

func (l *Local) Name() string         { return "local" }
func (l *Local) DefaultModel() string { return "local-echo-1" }

func (l *Local) Complete(_ context.Context, req domain.CompletionRequest) (domain.CompletionResponse, error) {
	var sys, lastUser string
	for _, m := range req.Messages {
		switch m.Role {
		case domain.RoleSystem:
			sys = m.Content
		case domain.RoleUser:
			lastUser = m.Content
		}
	}
	var b strings.Builder
	b.WriteString("[local-stub] received query.\n")
	if sys != "" {
		b.WriteString("system_prompt_chars=")
		b.WriteString(itoa(len(sys)))
		b.WriteString("\n")
	}
	b.WriteString("answer: based on the provided context, here is a synthetic response to: ")
	b.WriteString(lastUser)
	return domain.CompletionResponse{
		Provider:     l.Name(),
		Model:        l.DefaultModel(),
		Content:      b.String(),
		StopReason:   "stop",
		InputTokens:  len(sys) + len(lastUser),
		OutputTokens: b.Len(),
	}, nil
}

// itoa is a tiny helper that avoids importing strconv just for one call.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}