package repository

import (
	"encoding/json"
	"testing"
)

// TestDomainStructs_MarshalCamelCaseJSON guards against a real regression:
// Rating and TagDispute used to have no
// json tags at all, so they marshaled with Go's default PascalCase field
// names instead of the camelCase convention every other type in this API
// (including their own wrapper types) already follows.
func TestDomainStructs_MarshalCamelCaseJSON(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{
			"Rating",
			Rating{PostID: "post", RaterPubkey: "rater", AuthorPubkey: "author", Agreement: 0.5, Quality: 0.75, CreatedAt: 2},
			`{"postId":"post","raterPubkey":"rater","authorPubkey":"author","agreement":0.5,"quality":0.75,"createdAt":2,"source":"","sourceEventId":""}`,
		},
		{
			"TagDispute",
			TagDispute{PostID: "post", Tag: "tag", DisputerPubkey: "disputer", Status: DisputePending, CreatedAt: 3},
			`{"postId":"post","tag":"tag","disputerPubkey":"disputer","status":"pending","createdAt":3}`,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := json.Marshal(c.v)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if string(got) != c.want {
				t.Fatalf("Marshal(%s) = %s, want %s", c.name, got, c.want)
			}
		})
	}
}
