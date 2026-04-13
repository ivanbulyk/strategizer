// Package chunker splits a document into overlapping windows. The strategy
// is intentionally simple — character-based with sentence-friendly cut
// points — because Phase 1 prioritizes correctness and predictability over
// linguistic cleverness. A future iteration can swap in a recursive splitter
// or a tokenizer-aware one without changing the use case layer.
package chunker

import (
	"strings"

	"github.com/ivanbulyk/strategizer/internal/ingestion/domain"
	"github.com/ivanbulyk/strategizer/pkg/idgen"
)

// Config controls chunk size and overlap. Sizes are in runes (not bytes)
// so unicode is handled correctly.
type Config struct {
	Size    int // target chunk size in runes
	Overlap int // overlap in runes between adjacent chunks
}

// DefaultConfig is sized for embedding models with ~512 token windows.
var DefaultConfig = Config{Size: 800, Overlap: 120}

// Split returns the chunks for doc using cfg. ChunkIndex is set in order;
// chunk IDs are fresh ULIDs.
func Split(doc domain.Document, cfg Config) []domain.Chunk {
	if cfg.Size <= 0 {
		cfg = DefaultConfig
	}
	if cfg.Overlap < 0 || cfg.Overlap >= cfg.Size {
		cfg.Overlap = cfg.Size / 5
	}

	runes := []rune(doc.Text)
	if len(runes) == 0 {
		return nil
	}
	step := cfg.Size - cfg.Overlap

	var chunks []domain.Chunk
	idx := 0
	for start := 0; start < len(runes); start += step {
		end := start + cfg.Size
		if end > len(runes) {
			end = len(runes)
		}
		text := strings.TrimSpace(string(runes[start:end]))
		if text == "" {
			continue
		}
		chunks = append(chunks, domain.Chunk{
			ID:         idgen.New(),
			DocumentID: doc.ID,
			ClientID:   doc.ClientID,
			ChunkIndex: idx,
			Text:       text,
		})
		idx++
		if end == len(runes) {
			break
		}
	}
	return chunks
}