package embedding

import "testing"

// The Viterbi segmenter scores a segmentation by the sum of its
// pieces' scores and keeps the maximum-scoring path (tokenizers'
// Unigram encode_optimized). These tests pin that behavior on the
// mini model: the highest-scoring segmentation must win even when a
// longer piece exists.

func TestTokenize_GreedyIsNotLongestMatch(t *testing.T) {
	m := &Model{
		Dim: 3,
		vocab: map[string]int32{
			"▁ab":  0,
			"▁a":   1,
			"▁b":   2,
			"▁c":   3,
			"▁abc": 4,
		},
		// "▁ab" scores higher than "▁abc": the viterbi best path
		// through "ab" is not the longest vocab piece.
		scores: []float32{-1, -2, -2, -3, -9},
	}
	// "ab c" is two pre-tokens (▁ab, ▁c): the unk path inside ▁ab
	// would be ▁a + unk(b) at -2 + unkScore, and the whole ▁ab at -1
	// must win.
	got := m.Tokenize("ab c")
	if len(got) != 2 || got[0] != 0 || got[1] != 3 {
		t.Fatalf("tokenize(\"ab c\") = %v, want [0 3] (▁ab + ▁c)", got)
	}
}

func TestTokenize_ViterbiPrefersHigherScoringSplit(t *testing.T) {
	m := &Model{
		Dim: 3,
		vocab: map[string]int32{
			"▁abc": 0,
			"▁a":   1,
			"bc":   2,
		},
		scores: []float32{-3, -1, -1},
	}
	// ▁a + bc sums to -2, beating the single-piece ▁abc at -3: a
	// greedy longest-match tokenizer would return ▁abc here.
	got := m.Tokenize("abc")
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("tokenize(abc) = %v, want [1 2] (▁a + bc)", got)
	}
}

func TestTokenize_DropsUnknownPieces(t *testing.T) {
	m := &Model{
		Dim: 3,
		vocab: map[string]int32{
			"▁hello": 0,
		},
		scores: []float32{-1},
	}
	got := m.Tokenize("hello world")
	if len(got) != 1 || got[0] != 0 {
		t.Fatalf("tokenize = %v, want [0] only (world unknown)", got)
	}
}

func TestTokenize_EmptyAndWhitespaceOnly(t *testing.T) {
	m := &Model{Dim: 3, vocab: map[string]int32{"▁a": 0}, scores: []float32{-1}}
	if got := m.Tokenize(""); len(got) != 0 {
		t.Fatalf("tokenize(\"\") = %v, want empty", got)
	}
	if got := m.Tokenize("   "); len(got) != 0 {
		t.Fatalf("tokenize(spaces) = %v, want empty", got)
	}
}

func TestTokenize_TrailingDelimiterIsOwnPiece(t *testing.T) {
	m := &Model{
		Dim: 3,
		vocab: map[string]int32{
			"▁":   0,
			"▁a":  1,
			"▁ab": 2,
		},
		scores: []float32{-1, -1, -1},
	}
	// metaspace("a ") = "▁a▁" → pieces ["▁a", "▁"], and the bare ▁ is
	// in vocab here, so both survive.
	got := m.Tokenize("a ")
	if len(got) != 2 || got[0] != 1 || got[1] != 0 {
		t.Fatalf("tokenize(\"a \") = %v, want [1 0] (▁a + ▁)", got)
	}
}

func TestMetaspace_TruncatedTrailingByteDoesNotPanic(t *testing.T) {
	// metaspace copies non-space bytes through verbatim, so text
	// ending in a lone 0xE2 (truncated UTF-8 — note content is
	// network-attacker-controlled) leaves the assembled bytes ending
	// mid-rune. The split loop's lookahead must be length-guarded or
	// out[i+1]/out[i+2] index past the slice and panic the whole
	// embedding path (suggest-tags op, backfill loop — neither has a
	// recover). The honest degrade: the truncated tail passes through
	// as an ordinary piece tail.
	got := metaspace("hello\xE2")
	// "hello\xE2" → "▁hello\xE2" → pieces ["▁hello\xE2"] — the lone
	// 0xE2 is not a metaspace delimiter, so it just rides the tail.
	if len(got) != 1 || got[0] != "▁hello\xE2" {
		t.Fatalf("metaspace(truncated) = %q, want [▁hello\\xE2]", got)
	}
}
