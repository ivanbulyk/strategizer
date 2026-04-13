// Package domain models the RAG service: a Query is a question scoped to
// a client, an Answer is the LLM response with the citations that grounded
// it. Citations are mandatory — an answer without citations is a guess.
package domain

// Query is one question against a client's knowledge base.
type Query struct {
	ClientID    string  `json:"client_id"`
	Question    string  `json:"question"`
	TopK        int     `json:"top_k,omitempty"`
	Provider    string  `json:"provider,omitempty"`    // override LLM gateway default
	Model       string  `json:"model,omitempty"`
	Temperature float64 `json:"temperature,omitempty"`
	MaxTokens   int     `json:"max_tokens,omitempty"`
}

// Citation points to a specific chunk that was included in the prompt.
// The score is the cosine similarity from retrieval.
type Citation struct {
	DocumentID string  `json:"document_id"`
	ChunkID    string  `json:"chunk_id"`
	Score      float32 `json:"score"`
	Snippet    string  `json:"snippet"`
}

// Answer is what the RAG service returns to the caller.
type Answer struct {
	Content      string     `json:"content"`
	Provider     string     `json:"provider"`
	Model        string     `json:"model"`
	Citations    []Citation `json:"citations"`
	InputTokens  int        `json:"input_tokens,omitempty"`
	OutputTokens int        `json:"output_tokens,omitempty"`
}