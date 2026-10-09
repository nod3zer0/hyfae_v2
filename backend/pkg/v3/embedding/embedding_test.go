package embedding

import (
	"math"
	"testing"
)

// mini builds a two-token model by hand: vocab ["▁hello", "▁world"],
// each a 3-dim row. Embedding semantics under test are model2vec's
// runtime pipeline (model.py _encode_batch): token rows mean-pooled,
// then L2-normalized by the caller for cosine. The SIF/Zipf weights
// were multiplied into the table at distillation time (distillation.py
// bakes them in when apply_zipf is set), so the runtime is a plain
// mean — no runtime weighting to re-implement.
func mini() *Model {
	return &Model{
		Dim: 3,
		vocab: map[string]int32{
			"▁hello": 0,
			"▁world": 1,
		},
		scores: []float32{0, 0},
		rows: []float32{
			1, 0, 0,
			0, 2, 0,
		},
	}
}

func TestEmbed_MeanPoolsTokenRows(t *testing.T) {
	// "▁hello ▁world" tokenizes to both rows; the mean of (1,0,0) and
	// (0,2,0) is (0.5, 1, 0), normalized to unit length.
	v, ok := mini().Embed("hello world")
	if !ok {
		t.Fatal("Embed: no tokens matched, want both")
	}
	want := []float32{0.5, 1, 0}
	norm := float32(math.Sqrt(0.25 + 1))
	for i := range want {
		want[i] /= norm
	}
	if len(v) != 3 {
		t.Fatalf("len = %d, want 3", len(v))
	}
	for i := range want {
		if diff := v[i] - want[i]; diff > 1e-6 || diff < -1e-6 {
			t.Fatalf("dim %d = %v, want %v", i, v[i], want[i])
		}
	}
	// Unit length: cosine similarity is then a dot product.
	if n := normOf(v); math.Abs(float64(n)-1) > 1e-6 {
		t.Fatalf("norm = %v, want 1", n)
	}
}

func TestEmbed_SingleTokenIsRowNormalized(t *testing.T) {
	v, ok := mini().Embed("hello")
	if !ok {
		t.Fatal("Embed: single token did not match")
	}
	if v[0] < 1-1e-6 || v[1] > 1e-6 || v[2] > 1e-6 {
		t.Fatalf("want (1,0,0), got %v", v)
	}
}

func TestEmbed_UnknownTextIsNotOk(t *testing.T) {
	if _, ok := mini().Embed("zzz"); ok {
		t.Fatal("unknown text should report no tokens")
	}
}

func TestEmbed_EmptyTextIsNotOk(t *testing.T) {
	if _, ok := mini().Embed(""); ok {
		t.Fatal("empty text should report no tokens")
	}
}

func normOf(v []float32) float32 {
	var s float32
	for _, x := range v {
		s += x * x
	}
	return float32(math.Sqrt(float64(s)))
}
