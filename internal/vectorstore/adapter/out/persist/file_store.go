// Package persist holds the file-backed in-memory vector store. The whole
// index lives in RAM (a map keyed by id) and is snapshotted to a JSON file
// after every mutation. Persistence is "good enough" for Phase 1: cheap to
// reason about, no driver dependency, and trivially swappable for pgvector
// once the workload outgrows it.
package persist

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/ivanbulyk/strategizer/internal/vectorstore/domain"
)

// FileStore is safe for concurrent use. Reads take an RLock; writes take
// the full Lock and trigger a snapshot.
type FileStore struct {
	mu       sync.RWMutex
	path     string
	vectors  map[string]domain.Vector // id -> vector
}

// New opens (or creates) a FileStore at path. The directory is created if
// needed and the file is loaded if it already exists. A missing file is
// not an error — fresh installs start empty.
func New(path string) (*FileStore, error) {
	if path == "" {
		return nil, errors.New("filestore: path required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	s := &FileStore{path: path, vectors: map[string]domain.Vector{}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *FileStore) load() error {
	f, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	var list []domain.Vector
	if err := json.NewDecoder(f).Decode(&list); err != nil {
		return err
	}
	for _, v := range list {
		s.vectors[v.ID] = v
	}
	return nil
}

// snapshot writes the current state to a temp file then renames it into
// place — an atomic swap on POSIX so a crash mid-write cannot corrupt the
// snapshot. Caller must hold the write lock.
func (s *FileStore) snapshot() error {
	list := make([]domain.Vector, 0, len(s.vectors))
	for _, v := range s.vectors {
		list = append(list, v)
	}
	tmp := s.path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	if err := enc.Encode(list); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Upsert adds or replaces a vector by id.
func (s *FileStore) Upsert(_ context.Context, v domain.Vector) error {
	if err := v.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.vectors[v.ID] = v
	return s.snapshot()
}

// Search returns the top-k matches for query within clientID, ranked by
// cosine similarity. The implementation is O(n*d) — fine into the tens of
// thousands of vectors. Above that, replace this adapter with pgvector or
// faiss.
func (s *FileStore) Search(_ context.Context, clientID string, query []float32, k int) ([]domain.Match, error) {
	if k <= 0 {
		k = 5
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	matches := make([]domain.Match, 0, 64)
	for _, v := range s.vectors {
		if v.ClientID != clientID {
			continue
		}
		score := domain.CosineSimilarity(query, v.Embedding)
		matches = append(matches, domain.Match{Vector: v, Score: score})
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].Score > matches[j].Score })
	if len(matches) > k {
		matches = matches[:k]
	}
	return matches, nil
}

// DeleteByDocument removes all chunks belonging to a document for the
// given client. Returns the number deleted.
func (s *FileStore) DeleteByDocument(_ context.Context, clientID, documentID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for id, v := range s.vectors {
		if v.ClientID == clientID && v.DocumentID == documentID {
			delete(s.vectors, id)
			n++
		}
	}
	if n > 0 {
		if err := s.snapshot(); err != nil {
			return n, err
		}
	}
	return n, nil
}

// Count returns the total number of vectors. Used by /readyz to verify the
// store survived a restart.
func (s *FileStore) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.vectors)
}