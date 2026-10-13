// Package embedding is the local static-embedding inference path
// (tag-suggestion ticket 01): a Model2Vec-style model — a vocabulary
// of pieces with one row of numbers per piece — embedded as pure Go
// with no cgo, so native and GOOS=js tiers run one and the same code
// (the twin pattern without a twin).
//
// The pipeline is the reference implementation's exact runtime shape
// (model2vec StaticModel._encode_batch, pinned by reading the shipped
// library source, not guessed): normalize (precompiled charsmap +
// space squashing) → SentencePiece metaspace rewrite → Unigram Viterbi
// segmentation → plain mean of the matched rows → L2 normalize. The
// SIF/Zipf frequency weighting a full transformer pipeline would do
// per-token was multiplied into the embedding table at distillation
// time (apply_zipf), so the runtime is an unweighted mean — re-doing
// it here would double-apply the weighting.
//
// Unknown pieces are dropped, not mapped to <unk>: model2vec filters
// unk ids after tokenization (model.py tokenize), and the checkpoint
// carries no byte-fallback pieces to expand into.
package embedding

import (
	"fmt"
	"math"
	"unicode/utf8"
)

// Model is a loaded static-embedding model: the piece vocabulary,
// its Unigram scores, and one dense row per piece. Safe for
// concurrent use by multiple goroutines — everything is read-only
// after Load.
type Model struct {
	// Dim is the row dimension (the distilled model's PCA output
	// width, 64 for the chosen checkpoint).
	Dim int

	vocab  map[string]int32
	scores []float32
	rows   []float32

	// normalizer is the precompiled SentencePiece charsmap; nil means
	// no normalization rule (identity), which only the hand-built
	// test models use.
	normalizer *charsmap
}

// Embed turns one text into one unit-length vector. ok is false when
// no known piece matched (empty text, or entirely out-of-vocabulary):
// the caller treats that as "no suggestion", never as a zero vector
// that would cosine-similarity-match everything.
func (m *Model) Embed(text string) (v []float32, ok bool) {
	pieces := m.Tokenize(text)
	if len(pieces) == 0 {
		return nil, false
	}
	acc := make([]float32, m.Dim)
	for _, id := range pieces {
		row := m.rows[int(id)*m.Dim : int(id)*m.Dim+m.Dim]
		for i, x := range row {
			acc[i] += x
		}
	}
	n := len(pieces)
	var norm float64
	for i := range acc {
		acc[i] /= float32(n)
		norm += float64(acc[i]) * float64(acc[i])
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		return nil, false
	}
	for i := range acc {
		acc[i] /= float32(norm)
	}
	return acc, true
}

// Cosine returns the cosine similarity of two vectors the model
// produced (unit length, so a dot product).
func Cosine(a, b []float32) float32 {
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

// Tokenize runs the reference pipeline's text half: charsmap
// normalization, the metaspace rewrite, and Unigram Viterbi
// segmentation of each metaspace piece into sub-word pieces. It
// returns piece ids, with unknown pieces dropped (model2vec filters
// unk ids after tokenization; the checkpoint has no byte-fallback
// pieces to expand into).
func (m *Model) Tokenize(text string) []int32 {
	normalized := text
	if m.normalizer != nil {
		normalized = m.normalizer.normalize(text)
	}
	normalized = squashSpaces(normalized)
	// The Unigram unk score (tokenizers' K_UNK_PENALTY): the worst
	// vocab score minus 10, so an unknown character loses to any
	// known segmentation. Unknown pieces are dropped from the output,
	// but they still participate in the path scoring exactly as the
	// reference does it.
	unkScore := float64(0)
	if len(m.scores) > 0 {
		unkScore = float64(m.scores[0])
		for _, s := range m.scores[1:] {
			if float64(s) < unkScore {
				unkScore = float64(s)
			}
		}
		unkScore -= unkPenalty
	}
	var ids []int32
	for _, piece := range metaspace(normalized) {
		ids = append(ids, m.viterbi(piece, unkScore)...)
	}
	return ids
}

// unkPenalty is tokenizers' Unigram K_UNK_PENALTY.
const unkPenalty = 10.0

// viterbi segments one pre-token (a ▁-prefixed metaspace piece) into
// vocab pieces by maximum total score, the reference's
// encode_optimized: a left-to-right DP over byte positions where
// every vocab piece starting at the current character position is a
// step, plus a single-character unknown step when no one-character
// piece covers the character. The best path is read off by
// backtracking from the end. Unknown steps carry id -1 and are
// dropped from the returned ids (model2vec drops unks), but the
// reference's quirk of scoring from unreached intermediate positions
// with their default 0.0 is kept — this is a port, not a redesign.
func (m *Model) viterbi(word string, unkScore float64) []int32 {
	n := len(word)
	if n == 0 {
		return nil
	}
	type step struct {
		id       int32
		score    float64
		startsAt int
		filled   bool
	}
	endsAt := make([]step, n+1)
	for startsAt := 0; startsAt < n; {
		_, charLen := utf8.DecodeRuneInString(word[startsAt:])
		best := endsAt[startsAt].score
		hasSingle := false
		for end := startsAt + 1; end <= n; end++ {
			id, found := m.vocab[word[startsAt:end]]
			if !found {
				continue
			}
			if end-startsAt == charLen {
				hasSingle = true
			}
			cand := float64(m.scores[id]) + best
			t := &endsAt[end]
			if !t.filled || cand > t.score {
				t.id, t.score, t.startsAt, t.filled = id, cand, startsAt, true
			}
		}
		if !hasSingle {
			t := &endsAt[startsAt+charLen]
			cand := unkScore + best
			if !t.filled || cand > t.score {
				t.id, t.score, t.startsAt, t.filled = -1, cand, startsAt, true
			}
		}
		startsAt += charLen
	}
	// Backtrack the best path, dropping unknown steps.
	var ids []int32
	for end := n; end > 0; {
		node := endsAt[end]
		if !node.filled {
			return nil
		}
		if node.id >= 0 {
			ids = append(ids, node.id)
		}
		end = node.startsAt
	}
	for i, j := 0, len(ids)-1; i < j; i, j = i+1, j-1 {
		ids[i], ids[j] = ids[j], ids[i]
	}
	return ids
}

// squashSpaces is the tokenizer's second normalizer (Replace {2,}
// spaces → one): runs of spaces collapse to a single space before
// the metaspace rewrite turns each remaining one into ▁.
func squashSpaces(s string) string {
	out := make([]byte, 0, len(s))
	space := false
	for i := 0; i < len(s); {
		c, size := utf8.DecodeRuneInString(s[i:])
		if c == ' ' {
			if !space {
				out = append(out, ' ')
				space = true
			}
		} else {
			out = append(out, s[i:i+size]...)
			space = false
		}
		i += size
	}
	return string(out)
}

// metaspace is the SentencePiece pre-tokenization (tokenizers'
// Metaspace, prepend always, split on ▁ merged with the next word):
// every space becomes ▁ and starts a word; the text is split into
// ▁-prefixed pieces. Tabs and newlines pass through as ordinary
// characters (only ' ' is the metaspace delimiter).
func metaspace(s string) []string {
	out := make([]byte, 0, len(s)+3)
	if len(s) > 0 && s[0] != ' ' {
		out = append(out, 0xE2, 0x96, 0x81) // ▁
	}
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' {
			out = append(out, 0xE2, 0x96, 0x81)
		} else {
			out = append(out, s[i])
		}
	}
	// Split on ▁, delimiter merged with next (MergedWithNext): each
	// piece starts with its delimiter. A trailing delimiter is its
	// own final piece ("a▁" → ["▁a", "▁"]).
	//
	// The lookahead is length-guarded: metaspace copies non-space
	// bytes through verbatim, so input ending in a truncated multi-
	// byte UTF-8 sequence (a lone 0xE2, network text being attacker-
	// controllable) leaves out ending mid-rune — an unguarded
	// out[i+1]/out[i+2] there panics the whole embedding path. The
	// honest degrade: a truncated tail passes through as an ordinary
	// piece tail (the embedding of garbage input is only ever an
	// approximation of garbage).
	var pieces []string
	start := -1
	for i := 0; i < len(out); {
		if out[i] == 0xE2 && i+2 < len(out) && out[i+1] == 0x96 && out[i+2] == 0x81 {
			if start >= 0 {
				pieces = append(pieces, string(out[start:i]))
			}
			start = i
			i += 3
			continue
		}
		i++
	}
	if start >= 0 && start < len(out) {
		pieces = append(pieces, string(out[start:]))
	}
	return pieces
}

// errModel is the sentinel for a malformed artifact.
var errModel = fmt.Errorf("embedding: malformed model artifact")
