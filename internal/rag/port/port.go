package port

import "context"

// Embedder is the contract for embedding the user's question.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// Match is what the retriever returns. We re-define it here (rather than
// importing the vector-store domain) to keep services decoupled.
type Match struct {
	DocumentID string            `json:"document_id"`
	ChunkID    string            `json:"chunk_id"`
	Text       string            `json:"text"`
	Score      float32           `json:"score"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

// Retriever is the contract for searching the vector store.
type Retriever interface {
	Search(ctx context.Context, clientID string, embedding []float32, k int) ([]Match, error)
}

// Completion is the unified shape we send to the LLM gateway.
type Completion struct {
	Provider     string
	Model        string
	System       string
	User         string
	Temperature  float64
	MaxTokens    int
}

// CompletionResult is what we get back from the LLM gateway.
type CompletionResult struct {
	Provider     string
	Model        string
	Content      string
	InputTokens  int
	OutputTokens int
}

// LLM is the contract for asking a model to generate an answer.
type LLM interface {
	Complete(ctx context.Context, c Completion) (CompletionResult, error)
}