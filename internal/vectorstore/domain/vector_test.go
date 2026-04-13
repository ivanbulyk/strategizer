package domain

import (
	"math"
	"testing"
)

func TestCosineSimilarity(t *testing.T) {
	// Identical vectors → 1.0.
	a := []float32{1, 2, 3}
	if got := CosineSimilarity(a, a); math.Abs(float64(got)-1) > 1e-6 {
		t.Errorf("identical vectors: got %v, want 1.0", got)
	}
	// Orthogonal vectors → 0.
	b := []float32{1, 0}
	c := []float32{0, 1}
	if got := CosineSimilarity(b, c); math.Abs(float64(got)) > 1e-6 {
		t.Errorf("orthogonal: got %v, want 0", got)
	}
	// Opposite vectors → -1.
	d := []float32{1, 1}
	e := []float32{-1, -1}
	if got := CosineSimilarity(d, e); math.Abs(float64(got)+1) > 1e-6 {
		t.Errorf("opposite: got %v, want -1", got)
	}
	// Different lengths → 0 (defensive).
	if got := CosineSimilarity([]float32{1}, []float32{1, 2}); got != 0 {
		t.Errorf("mismatched lengths: got %v, want 0", got)
	}
	// Empty → 0.
	if got := CosineSimilarity(nil, nil); got != 0 {
		t.Errorf("empty: got %v, want 0", got)
	}
}

func TestVectorValidate(t *testing.T) {
	cases := []struct {
		name string
		v    Vector
		ok   bool
	}{
		{"valid", Vector{ID: "1", ClientID: "c", Embedding: []float32{0.1}}, true},
		{"missing id", Vector{ClientID: "c", Embedding: []float32{0.1}}, false},
		{"missing client", Vector{ID: "1", Embedding: []float32{0.1}}, false},
		{"missing embedding", Vector{ID: "1", ClientID: "c"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.v.Validate()
			if (err == nil) != tc.ok {
				t.Errorf("Validate() err=%v, ok=%v", err, tc.ok)
			}
		})
	}
}