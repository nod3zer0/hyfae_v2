package embedding

import (
	"encoding/binary"
	"errors"

	"github.com/rivo/uniseg"
)

// charsmap is the tokenizer's Precompiled normalizer: a
// darts-clone double-array trie over UTF-8 bytes whose values index
// NUL-terminated replacement strings. The layout is the one
// sentencepiece's EncodePrecompiledCharsMap writes and HF
// tokenizers' spm_precompiled crate reads: a little-endian u32 trie
// byte count, that many bytes of little-endian u32 units, then the
// normalized blob.
type charsmap struct {
	trie       []uint32
	normalized string
}

// loadCharsmap parses a precompiled-charsmap blob.
func loadCharsmap(blob []byte) (*charsmap, error) {
	if len(blob) < 4 {
		return nil, errors.New("embedding: charsmap blob too short")
	}
	trieSize := int(binary.LittleEndian.Uint32(blob))
	if trieSize < 0 || trieSize%4 != 0 || 4+trieSize > len(blob) {
		return nil, errors.New("embedding: charsmap trie size out of range")
	}
	units := trieSize / 4
	if units == 0 {
		return nil, errors.New("embedding: charsmap trie is empty")
	}
	cm := &charsmap{
		trie:       make([]uint32, units),
		normalized: string(blob[4+trieSize:]),
	}
	for i := range cm.trie {
		cm.trie[i] = binary.LittleEndian.Uint32(blob[4+i*4:])
	}
	return cm, nil
}

// normalize rewrites s through the charsmap, mirroring the HF
// Precompiled normalizer (precompiled.rs): each grapheme under six
// bytes is tried against the trie whole; otherwise (and when the
// whole grapheme does not match) each rune is tried individually,
// and everything unmatched passes through unchanged.
func (c *charsmap) normalize(s string) string {
	original := s
	var b []byte
	modified := false
	state := -1
	for len(s) > 0 {
		var grapheme string
		grapheme, s, state, _ = uniseg.FirstGraphemeClusterInString(s, state)
		replaced := false
		if len(grapheme) < 6 {
			if norm, ok := c.transform(grapheme); ok {
				b = append(b, norm...)
				replaced, modified = true, true
			}
		}
		if !replaced {
			for _, r := range grapheme {
				if norm, ok := c.transform(string(r)); ok {
					b = append(b, norm...)
					modified = true
				} else {
					b = append(b, string(r)...)
				}
			}
		}
	}
	if !modified {
		// No trie hit anywhere: return the input unchanged (and
		// allocation-free on the common all-ASCII path).
		return original
	}
	return string(b)
}

// transform returns the replacement for chunk, if the trie has one.
// It mirrors spm_precompiled's transform: the first (longest-prefix
// order is not guaranteed, results[0] is taken) hit's value indexes
// the normalized blob, read up to its terminating NUL.
func (c *charsmap) transform(chunk string) (string, bool) {
	results := c.commonPrefixSearch([]byte(chunk))
	if len(results) == 0 {
		return "", false
	}
	index := int(results[0])
	if index >= len(c.normalized) {
		return "", false
	}
	end := index
	for end < len(c.normalized) && c.normalized[end] != 0 {
		end++
	}
	return c.normalized[index:end], true
}

// commonPrefixSearch walks the trie along the bytes of key,
// collecting values of every prefix that ends a key. The unit bit
// layout is darts-clone's DoubleArrayUnit: has_leaf is bit 8, value
// is the low 31 bits, label is bit 31 or the low 8 bits, offset is
// bits 10 up, shifted left by 8 when bit 9 is set.
func (c *charsmap) commonPrefixSearch(key []byte) []uint32 {
	var results []uint32
	if len(c.trie) == 0 {
		return results
	}
	unit := c.trie[0]
	nodePos := offsetOf(unit)
	for i := 0; i < len(key); i++ {
		b := key[i]
		if b == 0 {
			break
		}
		nodePos ^= int(b)
		if nodePos >= len(c.trie) {
			return results
		}
		unit = c.trie[nodePos]
		if labelOf(unit) != uint32(b) {
			return results
		}
		nodePos ^= offsetOf(unit)
		if nodePos >= len(c.trie) {
			return results
		}
		if unit&(1<<8) != 0 { // has_leaf
			results = append(results, c.trie[nodePos]&(0x7FFFFFFF))
		}
	}
	return results
}

func offsetOf(u uint32) int {
	shift := (u & (1 << 9)) >> 6
	return int((u >> 10) << shift)
}

func labelOf(u uint32) uint32 {
	return u & ((1 << 31) | 0xFF)
}
