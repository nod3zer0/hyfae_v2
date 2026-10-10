// Command hyfmx converts a Model2Vec checkpoint (model.safetensors +
// HF tokenizer.json) into the .hyfm artifact pkg/v3/embedding loads.
// It is the converter tag-suggestion ticket 01 deferred to ticket 02,
// and it is a build-time tool, not a runtime one: it runs on a dev
// machine (or CI), never on a phone or in the browser.
//
//	go run ./cmd/hyfmx -safetensors model.safetensors -tokenizer tokenizer.json -out static-embedding.hyfm
//
// What it carries: the piece table with its Unigram scores, the
// Precompiled charsmap blob (extracted verbatim from
// tokenizer.json — the embedding package's loader reads the exact
// HF blob shape, so no transcoding), and the embedding table
// int8-quantized the way model2vec's quantization.py does it (one
// global scale, max|v|/127).
//
// What it drops: the special tokens (<s>, </s>, <unk>, <pad>), which
// the library's pipeline never emits, and — unless -full — every
// piece containing a non-Latin character. The subset rule is script-
// based rather than a hand-listed language list: the served artifact
// targets EN+CZ text, all of which is ASCII plus Latin Extended-A
// (ě š č ř ž ý á í é ú ů ď ť ň), and a piece is kept only when all
// of its characters are Latin-script (any Latin block, plus ordinary
// Latin punctuation like the dashes and quotes real posts use). A
// dropped piece costs that string's own row — characters themselves
// all remain representable through the single-letter pieces, which
// survive by construction, so non-Latin input degrades to
// best-effort embedding rather than failure. The charsmap is NOT
// subsetted: it is one 240KB blob that fixes Czech letters the same
// way it fixes any other, and subsetting a trie means rebuilding it.
//
// The result must pass pkg/v3/embedding.Load — that is the
// converter's whole contract, and main re-loads the bytes it wrote
// before declaring success.
package main

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"unicode"

	"nod3zer0/hyfae-v2/backend/pkg/v3/embedding"
)

func main() {
	safetensors := flag.String("safetensors", "", "path to the checkpoint's model.safetensors")
	tokenizer := flag.String("tokenizer", "", "path to the checkpoint's tokenizer.json")
	out := flag.String("out", "static-embedding.hyfm", "output .hyfm path")
	full := flag.Bool("full", false, "keep the entire vocab instead of the Latin-script subset")
	flag.Parse()

	if *safetensors == "" || *tokenizer == "" {
		fmt.Fprintln(os.Stderr, "hyfmx: -safetensors and -tokenizer are required")
		os.Exit(2)
	}
	stBytes, err := os.ReadFile(*safetensors)
	if err != nil {
		exitf("read safetensors: %v", err)
	}
	tokBytes, err := os.ReadFile(*tokenizer)
	if err != nil {
		exitf("read tokenizer: %v", err)
	}
	rows, dim, count, err := parseSafetensors(stBytes)
	if err != nil {
		exitf("parse safetensors: %v", err)
	}
	artifact, err := convert(rows, dim, tokBytes, *full)
	if err != nil {
		exitf("convert: %v", err)
	}
	// The contract, checked at the tool boundary too: what we wrote
	// must Load. The unit tests check convert() the same way; this
	// catches a tool-path mistake (wrong count threaded, truncated
	// write) before the artifact ships to a DataDir.
	if _, err := embedding.Load(artifact); err != nil {
		exitf("produced artifact does not Load: %v", err)
	}
	if err := os.WriteFile(*out, artifact, 0o644); err != nil {
		exitf("write %s: %v", *out, err)
	}
	fmt.Printf("hyfmx: %d/%d pieces kept (full=%v, dim=%d) -> %s (%.2f MB)\n",
		countNonSpecial(tokBytes, *full), count, *full, dim, *out, float64(len(artifact))/1e6)
}

func exitf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "hyfmx: "+format+"\n", args...)
	os.Exit(1)
}

// tokenizerFile is the slice of HF tokenizer.json the converter reads.
type tokenizerFile struct {
	Model struct {
		Type  string  `json:"type"`
		Vocab [][]any `json:"vocab"`
	} `json:"model"`
	Normalizer struct {
		Type        string `json:"type"`
		Normalizers []struct {
			Type                string `json:"type"`
			PrecompiledCharsmap string `json:"precompiled_charsmap"`
		} `json:"normalizers"`
	} `json:"normalizer"`
}

// convert assembles the artifact bytes. rows is the raw f32 table,
// row-major, count*dim long, in the vocab's order.
func convert(rows []float32, dim int, tokenizerJSON []byte, full bool) ([]byte, error) {
	var tok tokenizerFile
	if err := json.Unmarshal(tokenizerJSON, &tok); err != nil {
		return nil, fmt.Errorf("tokenizer.json: %w", err)
	}
	if tok.Model.Type != "Unigram" {
		return nil, fmt.Errorf("tokenizer.json: model type %q, want Unigram", tok.Model.Type)
	}
	count := len(tok.Model.Vocab)
	if len(rows) != count*dim {
		return nil, fmt.Errorf("row count %d does not match vocab %d x dim %d", len(rows)/dim, count, dim)
	}
	pieces := make([]string, 0, count)
	scores := make([]float32, 0, count)
	keepRow := make([]int, 0, count) // vocab index per kept piece
	for i, entry := range tok.Model.Vocab {
		if len(entry) != 2 {
			return nil, fmt.Errorf("vocab entry %d malformed", i)
		}
		piece, ok := entry[0].(string)
		if !ok {
			return nil, fmt.Errorf("vocab entry %d: piece not a string", i)
		}
		score, ok := entry[1].(float64)
		if !ok {
			return nil, fmt.Errorf("vocab entry %d: score not a number", i)
		}
		if !full && !keepPiece(piece) {
			continue
		}
		pieces = append(pieces, piece)
		scores = append(scores, float32(score))
		keepRow = append(keepRow, i)
	}
	if len(pieces) == 0 {
		return nil, fmt.Errorf("subset kept zero pieces")
	}

	// Quantize only the kept rows: the scale is what it is for the
	// served table, and a dropped row's outlier must not coarsen the
	// step size for the rows that ship.
	kept := make([]float32, 0, len(pieces)*dim)
	for _, row := range keepRow {
		kept = append(kept, rows[row*dim:(row+1)*dim]...)
	}
	q, scale := quantize(kept)
	if !(scale > 0) || math.IsNaN(float64(scale)) {
		return nil, fmt.Errorf("degenerate quantization scale %v (empty or zero table?)", scale)
	}

	blob, err := charsmapBlob(&tok)
	if err != nil {
		return nil, err
	}

	// The artifact layout (pkg/v3/embedding/load.go documents it as
	// the reference; this is the writer's mirror).
	var b []byte
	b = append(b, "HYFE"...)
	b = appendU16(b, 1) // version
	b = appendU16(b, uint16(dim))
	b = appendU32(b, uint32(len(pieces)))
	b = appendF32(b, scale)
	b = appendU32(b, uint32(len(blob)))
	b = append(b, blob...)
	for i, piece := range pieces {
		b = appendU16(b, uint16(len(piece)))
		b = append(b, piece...)
		b = appendF32(b, scores[i])
	}
	for _, qv := range q {
		b = append(b, byte(qv))
	}
	return b, nil
}

// charsmapBlob extracts the Precompiled normalizer's blob from the
// tokenizer file, base64-decoded. HF embeds it in
// normalizer.normalizers[]; a tokenizer without one loads as an
// identity normalizer (charsmapLen 0), which is legal.
func charsmapBlob(tok *tokenizerFile) ([]byte, error) {
	for _, n := range tok.Normalizer.Normalizers {
		if n.Type != "Precompiled" || n.PrecompiledCharsmap == "" {
			continue
		}
		blob, err := base64.StdEncoding.DecodeString(n.PrecompiledCharsmap)
		if err != nil {
			return nil, fmt.Errorf("charsmap base64: %w", err)
		}
		return blob, nil
	}
	return nil, nil
}

// countNonSpecial re-counts kept pieces for the summary line, so the
// tool prints what it actually shipped rather than trusting convert's
// internals.
func countNonSpecial(tokenizerJSON []byte, full bool) int {
	var tok tokenizerFile
	if err := json.Unmarshal(tokenizerJSON, &tok); err != nil {
		return -1
	}
	n := 0
	for _, entry := range tok.Model.Vocab {
		if len(entry) == 0 {
			continue
		}
		if p, ok := entry[0].(string); ok && (full || keepPiece(p)) {
			n++
		}
	}
	return n
}

// keepPiece is the subset rule: keep pieces whose every character is
// Latin-script — ASCII, the ▁ metaspace marker, Latin letters from
// any Unicode block (Czech needs Latin Extended-A), and Latin-script
// punctuation (dashes, quotes, currency). Specials (<s>, <unk>, ...)
// and any piece touching another script are dropped. Character-level
// rather than piece-level language lists: nothing has to know that
// "Pojďme" is Czech.
func keepPiece(piece string) bool {
	if len(piece) > 0 && piece[0] == '<' {
		return false // specials are angle-bracket forms in this vocab
	}
	for _, r := range piece {
		switch {
		case r == '▁' || r < 0x80:
		case unicode.Is(unicode.Latin, r):
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			// Latin-script typography only; keep it below the script
			// blocks of other writing systems (General Punctuation,
			// letterlike symbols and the like are what EN/CZ text
			// actually uses).
			if r >= 0x2100 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// quantize is model2vec's quantization.py: one global scale =
// max(|v|)/127, round to int8, clip defensively.
func quantize(in []float32) ([]int8, float32) {
	var maxAbs float64
	for _, v := range in {
		a := math.Abs(float64(v))
		if a > maxAbs {
			maxAbs = a
		}
	}
	scale := float32(maxAbs / 127)
	out := make([]int8, len(in))
	if !(scale > 0) {
		return out, scale
	}
	for i, v := range in {
		q := math.Round(float64(v) / float64(scale))
		switch {
		case q > 127:
			q = 127
		case q < -127:
			q = -127
		}
		out[i] = int8(q)
	}
	return out, scale
}

func appendU16(b []byte, v uint16) []byte {
	var t [2]byte
	binary.LittleEndian.PutUint16(t[:], v)
	return append(b, t[:]...)
}

func appendU32(b []byte, v uint32) []byte {
	var t [4]byte
	binary.LittleEndian.PutUint32(t[:], v)
	return append(b, t[:]...)
}

func appendF32(b []byte, v float32) []byte {
	var t [4]byte
	binary.LittleEndian.PutUint32(t[:], math.Float32bits(v))
	return append(b, t[:]...)
}

// parseSafetensors reads the raw f32 table out of a safetensors file:
// u64 header length, JSON header, tensor data. Only what this
// converter needs is supported: a tensor named "embeddings", dtype
// F32 (anything else is refused rather than misread), row-major.
func parseSafetensors(data []byte) (rows []float32, dim, count int, err error) {
	if len(data) < 8 {
		return nil, 0, 0, fmt.Errorf("file too short for a header length")
	}
	headerLen := binary.LittleEndian.Uint64(data)
	if uint64(len(data)) < 8+headerLen {
		return nil, 0, 0, fmt.Errorf("header length %d exceeds file", headerLen)
	}
	var header map[string]json.RawMessage
	if err := json.Unmarshal(data[8:8+headerLen], &header); err != nil {
		return nil, 0, 0, fmt.Errorf("header JSON: %w", err)
	}
	raw, ok := header["embeddings"]
	if !ok {
		return nil, 0, 0, fmt.Errorf("no embeddings tensor (keys: %d)", len(header))
	}
	var info struct {
		Dtype       string `json:"dtype"`
		Shape       []int  `json:"shape"`
		DataOffsets []int  `json:"data_offsets"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil, 0, 0, fmt.Errorf("embeddings info: %w", err)
	}
	if info.Dtype != "F32" {
		return nil, 0, 0, fmt.Errorf("dtype %s, want F32", info.Dtype)
	}
	if len(info.Shape) != 2 || len(info.DataOffsets) != 2 {
		return nil, 0, 0, fmt.Errorf("unexpected shape/offsets %v %v", info.Shape, info.DataOffsets)
	}
	count, dim = info.Shape[0], info.Shape[1]
	start, end := info.DataOffsets[0], info.DataOffsets[1]
	if end-start != count*dim*4 {
		return nil, 0, 0, fmt.Errorf("data span %d does not match %dx%d f32", end-start, count, dim)
	}
	body := data[8+headerLen:]
	if end > len(body) {
		return nil, 0, 0, fmt.Errorf("tensor span past end of file")
	}
	rows = make([]float32, count*dim)
	for i := range rows {
		rows[i] = math.Float32frombits(binary.LittleEndian.Uint32(body[start+i*4:]))
	}
	return rows, dim, count, nil
}
