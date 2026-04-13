// Package provider holds concrete embedding backends. local.go is a
// deterministic, dependency-free embedder used for offline development and
// CI: identical input → identical output, no network. It is NOT semantic;
// it just hashes tokens into a fixed-dimension space, then L2-normalizes.
// Good enough to exercise the pipeline end-to-end.
package provider

import (
	"context"
	"hash/fnv"
	"math"
	"strings"
)

const localDim = 384

type Local struct{}

func NewLocal() *Local { return &Local{} }

func (l *Local) Name() string                { return "local" }
func (l *Local) DefaultModel() string        { return "local-hash-384" }
func (l *Local) Dimension(_ string) int      { return localDim }

func (l *Local) Embed(_ context.Context, _ string, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = hashEmbed(t)
	}
	return out, nil
}

// hashEmbed splits text into tokens, hashes each into a bucket, increments
// the bucket, and L2-normalizes. The signed-bucket trick (last bit of the
// hash decides + or -) gives mild semantic separation between bag-of-words.
func hashEmbed(text string) []float32 {
	v := make([]float64, localDim)
	tokens := strings.Fields(strings.ToLower(text))
	for _, tok := range tokens {
		h := fnv.New32a()
		_, _ = h.Write([]byte(tok))
		sum := h.Sum32()
		idx := int(sum % localDim)
		sign := 1.0
		if sum&1 == 1 {
			sign = -1.0
		}
		v[idx] += sign
	}
	// L2 normalize so cosine similarity behaves as expected.
	var norm float64
	for _, x := range v {
		norm += x * x
	}
	norm = math.Sqrt(norm)
	out := make([]float32, localDim)
	if norm == 0 {
		return out
	}
	for i, x := range v {
		out[i] = float32(x / norm)
	}
	return out
}