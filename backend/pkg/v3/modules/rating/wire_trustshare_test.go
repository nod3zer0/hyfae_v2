package rating

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// White-box: parseTrustShare is the wire gate for every kind-8803 event;
// its validation shape (what a malformed or hostile payload may look
// like) is exactly what a black-box fixture test would have to encode
// opaquely in JSON strings.

func TestParseTrustShare_AcceptsPartialAndRefresh(t *testing.T) {
	partial := []byte(`{"mode":"partial","cells":[{"tag":"go","target":"t","r":1,"w":0,"stamp":1764100000}]}`)
	w, ok := parseTrustShare(partial)
	assert.True(t, ok)
	assert.Equal(t, wireTrustSharePartial, w.Mode)
	assert.Len(t, w.Cells, 1)

	refresh := []byte(`{"mode":"refresh","epoch":"e1","index":0,"count":2,"cells":[]}`)
	w, ok = parseTrustShare(refresh)
	assert.True(t, ok)
	assert.Equal(t, wireTrustShareRefresh, w.Mode)
	assert.Equal(t, 2, w.Count)

	last := []byte(`{"mode":"refresh","epoch":"e1","index":1,"count":2,"complete":true,"cells":[]}`)
	w, ok = parseTrustShare(last)
	assert.True(t, ok)
	assert.True(t, w.Complete)
}

func TestParseTrustShare_RejectsMalformed(t *testing.T) {
	cases := []string{
		`not json`,
		`{}`,
		`{"mode":"delta","cells":[]}`, // unknown mode
		`{"mode":"partial","epoch":"e1","cells":[]}`,                          // partial with framing
		`{"mode":"partial","complete":true,"cells":[]}`,                       // partial claiming complete
		`{"mode":"refresh","cells":[]}`,                                       // refresh without epoch
		`{"mode":"refresh","epoch":"e1","index":3,"count":2}`,                 // index beyond count
		`{"mode":"refresh","epoch":"e1","index":-1,"count":2}`,                // negative index
		`{"mode":"refresh","epoch":"e1","index":0,"count":0}`,                 // empty sequence
		`{"mode":"refresh","epoch":"e1","index":0,"count":2,"complete":true}`, // complete mid-sequence
		`{"mode":"partial","cells":[{"tag":"go","r":1,"w":0,"stamp":1}]}`,     // empty target
	}
	for _, c := range cases {
		_, ok := parseTrustShare([]byte(c))
		assert.False(t, ok, "expected rejection: %s", c)
	}
}
