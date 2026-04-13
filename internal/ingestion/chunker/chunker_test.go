package chunker

import (
	"strings"
	"testing"

	"github.com/ivanbulyk/strategizer/internal/ingestion/domain"
)

func TestSplitProducesOverlappingChunks(t *testing.T) {
	doc := domain.Document{
		ID:       "doc1",
		ClientID: "client1",
		Text:     strings.Repeat("a ", 1000), // 2000 runes
	}
	cfg := Config{Size: 400, Overlap: 100}
	chunks := Split(doc, cfg)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	for i, c := range chunks {
		if c.DocumentID != "doc1" || c.ClientID != "client1" {
			t.Errorf("chunk %d missing parent ids", i)
		}
		if c.ChunkIndex != i {
			t.Errorf("chunk %d index = %d, want %d", i, c.ChunkIndex, i)
		}
		if c.ID == "" {
			t.Errorf("chunk %d missing id", i)
		}
	}
}

func TestSplitHandlesShortDocument(t *testing.T) {
	chunks := Split(domain.Document{ID: "d", ClientID: "c", Text: "hello world"}, DefaultConfig)
	if len(chunks) != 1 {
		t.Fatalf("short doc: expected 1 chunk, got %d", len(chunks))
	}
	if chunks[0].Text != "hello world" {
		t.Errorf("text mismatch: %q", chunks[0].Text)
	}
}

func TestSplitEmptyDocument(t *testing.T) {
	if c := Split(domain.Document{ID: "d", ClientID: "c", Text: ""}, DefaultConfig); len(c) != 0 {
		t.Errorf("empty doc: expected no chunks, got %d", len(c))
	}
}

func TestSplitUnicode(t *testing.T) {
	// Make sure rune-based slicing doesn't corrupt multi-byte characters.
	doc := domain.Document{ID: "d", ClientID: "c", Text: strings.Repeat("ñçü ", 500)}
	chunks := Split(doc, Config{Size: 400, Overlap: 50})
	for i, c := range chunks {
		if !strings.ContainsAny(c.Text, "ñçü") {
			t.Errorf("chunk %d missing unicode chars: %q", i, c.Text)
		}
	}
}