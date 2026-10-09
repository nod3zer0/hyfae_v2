package embedding

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// buildArtifact serializes the ticket-02 converter's format by hand:
//
//	"HYFE" | u16 version | u16 dim | u32 vocabCount | f32 scale |
//	u32 charsmapLen | charsmap | per piece (u16 len, bytes, f32 score) |
//	vocabCount*dim int8 rows
//
// Rows are stored quantized (model2vec's int8 quantization: value =
// round(x / scale) clipped to [-127, 127]) and dequantized at load.
func buildArtifact(t *testing.T, dim int, pieces []string, scores []float32, rows []float32, scale float32, charsmap []byte) []byte {
	t.Helper()
	if len(pieces) != len(scores) || len(rows) != len(pieces)*dim {
		t.Fatal("fixture is inconsistent")
	}
	buf := &bytes.Buffer{}
	buf.WriteString("HYFE")
	var b8 [8]byte
	binary.LittleEndian.PutUint16(b8[:2], 1)
	buf.Write(b8[:2])
	binary.LittleEndian.PutUint16(b8[:2], uint16(dim))
	buf.Write(b8[:2])
	binary.LittleEndian.PutUint32(b8[:4], uint32(len(pieces)))
	buf.Write(b8[:4])
	binary.LittleEndian.PutUint32(b8[:4], math.Float32bits(scale))
	buf.Write(b8[:4])
	binary.LittleEndian.PutUint32(b8[:4], uint32(len(charsmap)))
	buf.Write(b8[:4])
	buf.Write(charsmap)
	for i, p := range pieces {
		binary.LittleEndian.PutUint16(b8[:2], uint16(len(p)))
		buf.Write(b8[:2])
		buf.WriteString(p)
		binary.LittleEndian.PutUint32(b8[:4], mathFloat32bits(scores[i]))
		buf.Write(b8[:4])
	}
	for _, x := range rows {
		buf.WriteByte(byte(int8(x)))
	}
	return buf.Bytes()
}

func mathFloat32bits(f float32) uint32 { return math.Float32bits(f) }

func TestLoad_RoundTripsThroughEmbed(t *testing.T) {
	pieces := []string{"▁hello", "▁world", "▁foo"}
	scores := []float32{-1, -2, -3}
	rows := []float32{
		1, 0, 0,
		0, 2, 0,
		0, 0, 3,
	}
	data := buildArtifact(t, 3, pieces, scores, rows, 1, nil)
	m, err := Load(data)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if m.Dim != 3 {
		t.Fatalf("Dim = %d, want 3", m.Dim)
	}
	v, ok := m.Embed("hello world")
	if !ok {
		t.Fatal("Embed(hello world) not ok")
	}
	// mean of (1,0,0) and (0,2,0)/2 = (0.5,1,0), L2-normalized.
	if len(v) != 3 || abs(v[0]-0.4472136) > 1e-6 || abs(v[1]-0.8944272) > 1e-6 || abs(v[2]) > 1e-6 {
		t.Fatalf("Embed = %v, want normalized (0.5,1,0)/|.|", v)
	}
}

func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func TestLoad_RejectsMalformed(t *testing.T) {
	if _, err := Load(nil); err == nil {
		t.Fatal("empty input should fail")
	}
	if _, err := Load([]byte("HYFE")); err == nil {
		t.Fatal("truncated header should fail")
	}
	data := buildArtifact(t, 3, []string{"▁a"}, []float32{-1}, []float32{1, 0, 0}, 1, nil)
	if _, err := Load(data[:len(data)-1]); err == nil {
		t.Fatal("truncated rows should fail")
	}
}

// TestLoad_GoldenCheckpoint runs the real converted checkpoint when
// it has been produced (ticket 02's converter writes
// testdata/static-embedding.hyfm); until then it skips. It only
// checks loadability and a non-trivial embedding, not exact values —
// those are the converter's contract with the library, not this
// package's.
func TestLoad_GoldenCheckpoint(t *testing.T) {
	path := filepath.Join("testdata", "static-embedding.hyfm")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no golden artifact at %s (run the converter): %v", path, err)
	}
	m, err := Load(data)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if m.Dim != 64 {
		t.Fatalf("Dim = %d, want 64", m.Dim)
	}
	v, ok := m.Embed("hello world")
	if !ok || len(v) != 64 {
		t.Fatalf("Embed(hello world) = %v ok=%v, want 64-dim ok", v, ok)
	}
}
