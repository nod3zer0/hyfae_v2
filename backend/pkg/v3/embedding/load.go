package embedding

import (
	"encoding/binary"
	"errors"
	"math"
)

// The artifact format (version 1), the converter's output. All
// integers little-endian, all strings raw UTF-8 bytes, no padding:
//
//	"HYFE"                        magic, 4 bytes
//	u16  version                   1
//	u16  dim                       row dimension (64 for the chosen checkpoint)
//	u32  vocabCount               number of pieces
//	f32  scale                    dequantization scale for int8 rows
//	u32  charsmapLen               0 = no precompiled charsmap
//	[charsmapLen] charsmap        sentencepiece precompiled charsmap blob
//	vocabCount times:
//	  u16   pieceLen
//	  [pieceLen] piece
//	  f32   score                 unigram score of the piece
//	vocabCount * dim * int8       quantized embedding rows, row-major
//
// Rows are int8-quantized the way model2vec's quantization.py does
// it: scale = max(|value|)/127 over the whole table, value =
// round(x/scale) clipped to [-127, 127]. Load dequantizes back to
// f32 so the inference path never sees the quantization.
const (
	magic   = "HYFE"
	version = 1
)

var errShort = errors.New("embedding: artifact truncated")

// Load parses a model artifact into a ready-to-embed Model. The
// returned model is immutable and safe for concurrent use.
func Load(data []byte) (*Model, error) {
	r := &reader{buf: data}
	magicBytes, err := r.bytes(4)
	if err != nil || string(magicBytes) != magic {
		return nil, errModel
	}
	ver, err := r.u16()
	if err != nil {
		return nil, errModel
	}
	if ver != version {
		return nil, errModel
	}
	dim, err := r.u16()
	if err != nil {
		return nil, errModel
	}
	vocabCount, err := r.u32()
	if err != nil {
		return nil, errModel
	}
	// Sanity bounds against a corrupt header, not format limits: the
	// real artifacts are a subset table or the full 250k-piece
	// checkpoint, both far under 16M pieces / 256M values.
	if dim == 0 || vocabCount == 0 || vocabCount > 1<<24 || uint64(vocabCount)*uint64(dim) > 1<<28 {
		return nil, errModel
	}
	scale, err := r.f32()
	if err != nil {
		return nil, errModel
	}
	if !(scale > 0) || math.IsNaN(float64(scale)) {
		return nil, errModel
	}
	charsmapLen, err := r.u32()
	if err != nil {
		return nil, errModel
	}
	var normalizer *charsmap
	if charsmapLen > 0 {
		blob, err := r.bytes(int(charsmapLen))
		if err != nil {
			return nil, errModel
		}
		normalizer, err = loadCharsmap(blob)
		if err != nil {
			return nil, errModel
		}
	}
	vocab := make(map[string]int32, vocabCount)
	scores := make([]float32, vocabCount)
	for i := uint32(0); i < vocabCount; i++ {
		pieceLen, err := r.u16()
		if err != nil {
			return nil, errModel
		}
		piece, err := r.bytes(int(pieceLen))
		if err != nil {
			return nil, errModel
		}
		score, err := r.f32()
		if err != nil {
			return nil, errModel
		}
		p := string(piece)
		if _, dup := vocab[p]; dup {
			return nil, errModel
		}
		vocab[p] = int32(i)
		scores[i] = score
	}
	rowsLen := int(vocabCount) * int(dim)
	quantized, err := r.bytes(rowsLen)
	if err != nil {
		return nil, errModel
	}
	rows := make([]float32, rowsLen)
	for i, q := range quantized {
		rows[i] = float32(q) * scale
	}
	if !r.done() {
		return nil, errModel
	}
	return &Model{
		Dim:        int(dim),
		vocab:      vocab,
		scores:     scores,
		rows:       rows,
		normalizer: normalizer,
	}, nil
}

type reader struct {
	buf []byte
	pos int
}

func (r *reader) bytes(n int) ([]byte, error) {
	if n < 0 || r.pos+n > len(r.buf) || r.pos+n < r.pos {
		return nil, errShort
	}
	b := r.buf[r.pos : r.pos+n]
	r.pos += n
	return b, nil
}

func (r *reader) u16() (uint16, error) {
	b, err := r.bytes(2)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(b), nil
}

func (r *reader) u32() (uint32, error) {
	b, err := r.bytes(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

func (r *reader) f32() (float32, error) {
	b, err := r.bytes(4)
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(binary.LittleEndian.Uint32(b)), nil
}

func (r *reader) done() bool {
	return r.pos == len(r.buf)
}
