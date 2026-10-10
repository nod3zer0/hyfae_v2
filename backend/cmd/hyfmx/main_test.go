package main

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/embedding"
)

// The converter's contract is one sentence: the bytes it writes must
// Load. Everything here either feeds Load end to end (assembly,
// quantization, blob carriage) or pins a judgement the loader cannot
// check for us (which pieces the subset keeps).

func TestQuantizeRoundTripsWithinOneStep(t *testing.T) {
	in := []float32{0, 1, -1, 0.5, -0.5, 3.14159, -3.14159}
	q, scale := quantize(in)
	if !(scale > 0) {
		t.Fatalf("scale = %v, want > 0", scale)
	}
	for i, v := range in {
		got := float32(q[i]) * scale
		if math.Abs(float64(got-v)) > float64(scale) {
			t.Errorf("in[%d]=%v dequantized to %v, off by more than one step %v", i, v, got, scale)
		}
	}
	// model2vec quantization.py: scale = max(|v|)/127.
	wantScale := float32(3.14159) / 127
	if math.Abs(float64(scale-wantScale)) > 1e-6 {
		t.Errorf("scale = %v, want max|v|/127 = %v", scale, wantScale)
	}
}

func TestQuantizeHugeDynamicRangeStaysInClip(t *testing.T) {
	// One huge value sets the scale. By construction no |value|
	// exceeds 127*scale, so the clip is defensive (model2vec keeps it
	// too) — what this pins is that a wide range neither saturates
	// wrongly nor loses the max to rounding.
	in := []float32{1000, 0.5, -0.5}
	q, scale := quantize(in)
	if q[0] != 127 {
		t.Errorf("q[0] = %d, want the max at 127 (scale %v)", q[0], scale)
	}
	for i, b := range q {
		if b > 127 || b < -127 {
			t.Fatalf("q[%d] = %d outside int8", i, b)
		}
	}
}

func TestKeepPiece_ScriptRule(t *testing.T) {
	// Keep: ASCII, the ▁ metaspace marker, Latin letters from any
	// block (Czech needs Latin Extended-A), and ordinary Latin-script
	// punctuation.
	for _, p := range []string{
		"▁the", "play", "ě", "š", "č", "ř", "ž", "ď", "ť", "ň", "ů",
		"Pojďme", "—", "„", "€",
	} {
		if !keepPiece(p) {
			t.Errorf("keepPiece(%q) = false, want true (latin-script content)", p)
		}
	}
	// Drop: special tokens (the library's pipeline never emits them)
	// and non-Latin scripts (CJK, Cyrillic, Arabic, Hebrew,
	// Devanagari, Thai).
	for _, p := range []string{"<s>", "</s>", "<unk>", "<pad>", "▁не", "中", "▁ال", "▁ע", "क", "ก"} {
		if keepPiece(p) {
			t.Errorf("keepPiece(%q) = true, want false (special or non-latin)", p)
		}
	}
}

// minimalTokenizer is a fixture shaped like the slice of HF
// tokenizer.json the converter reads: Unigram vocab, Precompiled
// normalizer. The charsmap blob uses an identity-style single-unit
// trie — trie *semantics* are pinned by the embedding package's own
// charsmap tests; what matters here is the blob's byte shape (u32
// length prefix, LE units, NUL-delimited strings) surviving decode
// and carriage.
func minimalTokenizer(t *testing.T) []byte {
	t.Helper()
	trie := []uint32{1 << 8, 1<<31 | 7} // has_leaf root, value unit
	blob := make([]byte, 4+len(trie)*4+len("XY\x00"))
	binary.LittleEndian.PutUint32(blob, uint32(len(trie)*4))
	for i, unit := range trie {
		binary.LittleEndian.PutUint32(blob[4+i*4:], unit)
	}
	copy(blob[4+len(trie)*4:], "XY\x00")

	return []byte(fmt.Sprintf(`{
	  "model": {"type": "Unigram", "vocab": [
	     ["<s>",   0.0],
	     ["▁X",  -1.0],
	     ["▁не", -2.0],
	     ["cd",  -3.0]
	  ]},
	  "normalizer": {"type": "Sequence", "normalizers": [
	     {"type": "Precompiled", "precompiled_charsmap": %q}
	  ]}
	}`, base64.StdEncoding.EncodeToString(blob)))
}

func TestConvert_BuildsLoadableArtifact(t *testing.T) {
	// Rows for the 4 pieces, dim 2, row-major f32 — the safetensors
	// data layout for [4,2] F32 after the header.
	rows := []float32{0, 0, 1, 0, 0, 1, 1, 1}
	data, err := convert(rows, 2, minimalTokenizer(t), false)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	m, err := embedding.Load(data)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if m.Dim != 2 {
		t.Fatalf("Dim = %d, want 2", m.Dim)
	}
	// "▁X" is in the subset and in the vocab: it must embed.
	if _, ok := m.Embed("X"); !ok {
		t.Fatal("Embed(X) failed; the only latin piece was dropped")
	}
	// "▁не" dropped from the subset: the Viterbi has no piece for it,
	// unknowns drop, empty tokenization is not an embedding.
	if _, ok := m.Embed("не"); ok {
		t.Fatal("Embed(не) succeeded; the cyrillic piece survived the subset")
	}
}

func TestConvert_FullKeepsEveryPiece(t *testing.T) {
	rows := []float32{0, 0, 1, 0, 0, 1, 1, 1}
	data, err := convert(rows, 2, minimalTokenizer(t), true)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	m, err := embedding.Load(data)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	// With no subset, "не" can find its row through "▁не".
	if _, ok := m.Embed("не"); !ok {
		t.Fatal("-full kept the latin rule anyway")
	}
}

func TestConvert_ZeroTableRejected(t *testing.T) {
	// A zero table quantizes to scale 0, which Load rejects — the
	// converter must fail loudly, not emit an unLoadable file.
	_, err := convert(make([]float32, 4*2), 2, minimalTokenizer(t), false)
	if err == nil {
		t.Fatal("zero embeddings should fail, not produce scale 0")
	}
}

func TestParseSafetensors_HeaderAndTensor(t *testing.T) {
	// header: {"embeddings":{"dtype":"F32","shape":[2,2],"data_offsets":[0,16]}}
	body := []float32{1, 2, 3, 4}
	header := `{"embeddings":{"dtype":"F32","shape":[2,2],"data_offsets":[0,16]},"__metadata__":{"format":"pt"}}`
	file := make([]byte, 8+len(header)+len(body)*4)
	binary.LittleEndian.PutUint64(file, uint64(len(header)))
	copy(file[8:], header)
	for i, v := range body {
		binary.LittleEndian.PutUint32(file[8+len(header)+i*4:], math.Float32bits(v))
	}
	rows, dim, count, err := parseSafetensors(file)
	if err != nil {
		t.Fatalf("parseSafetensors: %v", err)
	}
	if dim != 2 || count != 2 {
		t.Fatalf("dim=%d count=%d, want 2/2", dim, count)
	}
	want := []float32{1, 2, 3, 4}
	for i := range want {
		if rows[i] != want[i] {
			t.Fatalf("rows = %v, want %v", rows, want)
		}
	}
}

func TestParseSafetensors_RejectsWrongDtype(t *testing.T) {
	header := `{"embeddings":{"dtype":"F16","shape":[2,2],"data_offsets":[0,8]}}`
	file := make([]byte, 8+len(header)+8)
	binary.LittleEndian.PutUint64(file, uint64(len(header)))
	copy(file[8:], header)
	if _, _, _, err := parseSafetensors(file); err == nil {
		t.Fatal("F16 must be rejected, not silently misread")
	}
}
