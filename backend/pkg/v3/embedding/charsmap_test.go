package embedding

import (
	"encoding/binary"
	"testing"
)

// buildTrie lays out a darts-clone double array for the given
// key→value entries, exactly the invariants the reader relies on
// (darts.h DoubleArrayUnit + the spm_precompiled reader's traversal):
// a unit at position p with stored offset o has its children at
// p^o^label and, when the node ends a key, has_leaf set with the
// value unit at p^o. The builder here is test-only scaffolding — the
// model artifact ships a trie built by the conversion tool, so only
// the reader is production code.
func buildTrie(entries map[string]uint32) []uint32 {
	type tnode struct {
		children map[byte]*tnode
		value    uint32
		terminal bool
	}
	root := &tnode{children: map[byte]*tnode{}}
	for k, v := range entries {
		n := root
		for i := 0; i < len(k); i++ {
			c := n.children[k[i]]
			if c == nil {
				c = &tnode{children: map[byte]*tnode{}}
				n.children[k[i]] = c
			}
			n = c
		}
		n.terminal, n.value = true, v
	}

	units := make([]uint32, 1)
	used := map[int]bool{0: true}
	grow := func(n int) {
		for len(units) < n {
			units = append(units, 0)
		}
	}
	var place func(n *tnode, pos int)
	place = func(n *tnode, pos int) {
		labels := make([]byte, 0, len(n.children))
		for l := range n.children {
			labels = append(labels, l)
		}
		// Offsets are small in these fixtures (< 1<<21), so the
		// plain o<<10 encoding with the extension bit clear applies.
		for off := 1; ; off++ {
			leafSlot := -1
			if n.terminal {
				leafSlot = pos ^ off
			}
			free := true
			if leafSlot >= 0 && used[leafSlot] {
				free = false
			}
			for _, l := range labels {
				if used[pos^off^int(l)] {
					free = false
					break
				}
			}
			if !free {
				continue
			}
			// Commit this node's offset, then reserve every child
			// slot before any recursion — a child's own placement
			// must not grab a sibling's slot.
			units[pos] = (units[pos] & 0x3FF) | uint32(off)<<10
			if leafSlot >= 0 {
				units[pos] |= 1 << 8 // has_leaf
				grow(leafSlot + 1)
				used[leafSlot] = true
				units[leafSlot] = n.value
			}
			for _, l := range labels {
				slot := pos ^ off ^ int(l)
				grow(slot + 1)
				used[slot] = true
				units[slot] = (units[slot] &^ 0xFF) | uint32(l)
			}
			for _, l := range labels {
				place(n.children[l], pos^off^int(l))
			}
			return
		}
	}
	place(root, 0)
	return units
}

// charsmapFixture builds a full precompiled-charsmap blob: the
// [u32 trie bytes][double array][NUL-terminated replacement strings]
// layout sentencepiece's EncodePrecompiledCharsMap writes and
// spm_precompiled's parser reads.
func charsmapFixture(t *testing.T, entries map[string]uint32, normalized string) []byte {
	t.Helper()
	trie := buildTrie(entries)
	blob := make([]byte, 0, 4+len(trie)*4+len(normalized))
	var sz [4]byte
	binary.LittleEndian.PutUint32(sz[:], uint32(len(trie)*4))
	blob = append(blob, sz[:]...)
	for _, u := range trie {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], u)
		blob = append(blob, b[:]...)
	}
	blob = append(blob, normalized...)
	return blob
}

// TestCharsmap_ReplacesMatchedRunes walks the reference pipeline's
// normalization (HF Precompiled over spm_precompiled): each rune is
// tried against the trie; a hit is replaced by its NUL-terminated
// value, a miss passes through unchanged. Keys here: U+2122 ™ →
// "TM" (value 0), U+010F ď → "cz" (value 3).
func TestCharsmap_ReplacesMatchedRunes(t *testing.T) {
	blob := charsmapFixture(t,
		map[string]uint32{"™": 0, "ď": 3},
		"TM\x00cz\x00",
	)
	cm, err := loadCharsmap(blob)
	if err != nil {
		t.Fatalf("loadCharsmap: %v", err)
	}
	if got := cm.normalize("a™bď"); got != "aTMbcz" {
		t.Fatalf("normalize = %q, want aTMbcz", got)
	}
}

func TestCharsmap_UnmatchedPassesThrough(t *testing.T) {
	blob := charsmapFixture(t, map[string]uint32{}, "\x00")
	cm, err := loadCharsmap(blob)
	if err != nil {
		t.Fatalf("loadCharsmap: %v", err)
	}
	if got := cm.normalize("plain text"); got != "plain text" {
		t.Fatalf("normalize = %q, want identity", got)
	}
}

func TestLoadCharsmap_RejectsTruncated(t *testing.T) {
	if _, err := loadCharsmap([]byte{1, 2}); err == nil {
		t.Fatal("truncated blob should fail to load")
	}
	if _, err := loadCharsmap([]byte{8, 0, 0, 0, 1, 2}); err == nil {
		t.Fatal("blob with trie size past its own end should fail to load")
	}
}
