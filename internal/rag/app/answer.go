package app

import (
	"context"
	"errors"
	"strings"

	"github.com/ivanbulyk/strategizer/internal/rag/domain"
	"github.com/ivanbulyk/strategizer/internal/rag/port"
)

// Service is the heart of the RAG pipeline:
//   1. embed the question
//   2. search the per-client vector store
//   3. assemble a prompt with the retrieved chunks numbered for citation
//   4. call the LLM gateway
//   5. return the answer with the citations that grounded it
type Service struct {
	embedder port.Embedder
	retriever port.Retriever
	llm      port.LLM
}

func New(e port.Embedder, r port.Retriever, l port.LLM) *Service {
	return &Service{embedder: e, retriever: r, llm: l}
}

// systemPromptTemplate is the instruction we send to every model. The
// "If the answer is not in the context, say so" line is the most important
// one — it is what makes the difference between RAG that helps and RAG
// that confidently fabricates.
const systemPromptTemplate = `You are an internal assistant for Moon Light marketing agency.
You answer questions about a specific client using ONLY the provided context.
Each context chunk is numbered. When you use a fact from a chunk, cite it inline like [#1].
If the answer is not in the context, reply "I don't have that information in the client's knowledge base."
Do not invent campaigns, metrics, or guidelines that are not present in the context.

Client ID: %s

Context:
%s`

const defaultTopK = 6

func (s *Service) Answer(ctx context.Context, q domain.Query) (domain.Answer, error) {
	if q.ClientID == "" {
		return domain.Answer{}, errors.New("answer: client_id required")
	}
	if strings.TrimSpace(q.Question) == "" {
		return domain.Answer{}, errors.New("answer: question required")
	}
	k := q.TopK
	if k <= 0 {
		k = defaultTopK
	}

	// 1. Embed the question.
	vecs, err := s.embedder.Embed(ctx, []string{q.Question})
	if err != nil {
		return domain.Answer{}, err
	}
	if len(vecs) == 0 {
		return domain.Answer{}, errors.New("answer: empty embedding")
	}

	// 2. Retrieve top-k chunks for this client.
	matches, err := s.retriever.Search(ctx, q.ClientID, vecs[0], k)
	if err != nil {
		return domain.Answer{}, err
	}

	// 3. Build the system prompt with numbered context.
	var ctxBuf strings.Builder
	citations := make([]domain.Citation, 0, len(matches))
	for i, m := range matches {
		// Citations are 1-indexed in the prompt for human-friendly numbering.
		ctxBuf.WriteString("[#")
		writeInt(&ctxBuf, i+1)
		ctxBuf.WriteString("] (doc=")
		ctxBuf.WriteString(m.DocumentID)
		ctxBuf.WriteString(", score=")
		writeFloat(&ctxBuf, m.Score)
		ctxBuf.WriteString(")\n")
		ctxBuf.WriteString(m.Text)
		ctxBuf.WriteString("\n\n")

		citations = append(citations, domain.Citation{
			DocumentID: m.DocumentID,
			ChunkID:    m.ChunkID,
			Score:      m.Score,
			Snippet:    snippet(m.Text, 240),
		})
	}
	system := formatSystem(q.ClientID, ctxBuf.String())

	// 4. Ask the model.
	res, err := s.llm.Complete(ctx, port.Completion{
		Provider:    q.Provider,
		Model:       q.Model,
		System:      system,
		User:        q.Question,
		Temperature: q.Temperature,
		MaxTokens:   q.MaxTokens,
	})
	if err != nil {
		return domain.Answer{}, err
	}

	return domain.Answer{
		Content:      res.Content,
		Provider:     res.Provider,
		Model:        res.Model,
		Citations:    citations,
		InputTokens:  res.InputTokens,
		OutputTokens: res.OutputTokens,
	}, nil
}

// formatSystem fills the system prompt template. Inlined to avoid pulling
// in fmt for one Sprintf — the template is small and stable.
func formatSystem(clientID, context string) string {
	out := systemPromptTemplate
	out = strings.Replace(out, "%s", clientID, 1)
	out = strings.Replace(out, "%s", context, 1)
	return out
}

// snippet returns at most n runes of text, breaking on a word boundary.
func snippet(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := n
	for cut > 0 && r[cut] != ' ' {
		cut--
	}
	if cut == 0 {
		cut = n
	}
	return strings.TrimSpace(string(r[:cut])) + "…"
}

func writeInt(b *strings.Builder, n int) {
	if n == 0 {
		b.WriteByte('0')
		return
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	b.Write(buf[i:])
}

func writeFloat(b *strings.Builder, f float32) {
	// 3 decimals is plenty for cosine scores.
	n := int(f * 1000)
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	whole := n / 1000
	frac := n % 1000
	b.WriteString(sign)
	writeInt(b, whole)
	b.WriteByte('.')
	if frac < 100 {
		b.WriteByte('0')
	}
	if frac < 10 {
		b.WriteByte('0')
	}
	writeInt(b, frac)
}