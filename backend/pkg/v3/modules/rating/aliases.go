package rating

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// KindAlias is the plain (unencrypted) regular event kind carrying a tag
// alias declaration — a public social signal like KindRating/KindDispute,
// picked in the same out-of-NIP-01 range for the same reasoning (an alias
// declaration is its own permanent historical fact, never something a
// relay should treat as replacing a prior one).
const KindAlias = 8804

// DeclareAliasRequest claims the two tags name the same community
// (#dune / #dune-herbert). Order is irrelevant — the pair is persisted
// canonically, so declaring (a,b) and (b,a) is one row.
type DeclareAliasRequest struct {
	TagA string `json:"tagA"`
	TagB string `json:"tagB"`
}

// DeclareAliasResponse echoes the persisted declaration. Alias carries
// the pair in canonical (sorted) order; Published is false when the
// declaration was saved locally but the network send failed — the same
// successful-but-unpublished shape RateResponse and DisputeResponse use
// (module.Op never delivers a payload alongside an error).
type DeclareAliasResponse struct {
	Alias     repository.TagAlias `json:"alias"`
	Published bool                `json:"published"`
}

// AliasesForRequest asks for every tag declared as an alias of Tag.
type AliasesForRequest struct {
	Tag string `json:"tag"`
}

// AliasEntry is one declared alias of the queried tag. OtherTag is the
// alias counterpart (the side of the pair that isn't the queried tag);
// DeclarerPubkey names who claimed it, so the caller can weight or
// discard the declaration by its own trust — deliberately NOT
// pre-filtered or blended here, the same discipline friendAgreements
// keeps: ordering/weighting belongs to the caller.
type AliasEntry struct {
	OtherTag       string `json:"otherTag"`
	DeclarerPubkey string `json:"declarerPubkey"`
	// CreatedAt is unix seconds.
	CreatedAt int64 `json:"createdAt"`
}

// AliasesForResponse lists the queried tag's declared aliases, most
// recently declared first.
type AliasesForResponse struct {
	Aliases []AliasEntry `json:"aliases"`
}

// normalizeAliasTag mirrors the post module's normalizeTag (ADR 0010's
// trim + lowercase — and only that), plus stripping a leading '#'
// callers habitually add to a bare tag. Kept local rather than imported:
// the post module owns its own copy and the two modules share no package
// edge beyond module.Context.
func normalizeAliasTag(s string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#")))
}

// canonicalAliasPair sorts the pair so a declaration is directionless.
func canonicalAliasPair(a, b string) (string, string) {
	if b < a {
		return b, a
	}
	return a, b
}

// handleDeclareAlias persists and publishes a signed alias declaration.
// A declaration is a soft signal weighted at read time — there is no
// dispute/resolution flow (spec: "a declaration is a soft signal weighted
// by trust at read time... not a claim that gets formally adjudicated"),
// so this is the entire write path: validate, persist canonically,
// publish, done.
func (r *Rating) handleDeclareAlias(ctx context.Context, req DeclareAliasRequest) (DeclareAliasResponse, error) {
	a := normalizeAliasTag(req.TagA)
	b := normalizeAliasTag(req.TagB)
	if a == "" || b == "" {
		return DeclareAliasResponse{}, fmt.Errorf("rating: both tags are required")
	}
	if a == b {
		return DeclareAliasResponse{}, fmt.Errorf("rating: a tag cannot alias itself (%q)", a)
	}
	canonicalA, canonicalB := canonicalAliasPair(a, b)

	st := r.snapshot()
	if st.ratings == nil {
		return DeclareAliasResponse{}, fmt.Errorf("rating: no store configured")
	}

	evt := nostr.Event{
		PubKey:    st.self,
		Kind:      KindAlias,
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"t", canonicalA}, {"t", canonicalB}},
	}
	if err := st.identity.Sign(&evt); err != nil {
		return DeclareAliasResponse{}, fmt.Errorf("rating: sign: %w", err)
	}

	alias := repository.TagAlias{
		TagA:           canonicalA,
		TagB:           canonicalB,
		DeclarerPubkey: st.self,
		CreatedAt:      time.Now().Unix(),
	}
	if err := st.ratings.SaveAlias(ctx, alias); err != nil {
		return DeclareAliasResponse{}, fmt.Errorf("rating: save alias: %w", err)
	}

	if st.publish == nil {
		return DeclareAliasResponse{Alias: alias, Published: false}, nil
	}
	if err := st.publish.Publish(ctx, evt); err != nil {
		return DeclareAliasResponse{Alias: alias, Published: false}, nil
	}
	return DeclareAliasResponse{Alias: alias, Published: true}, nil
}

// QueryAliasesFor is the narrow repository-shaped seam the post module
// binds to at Provision (its aliasQuerier interface — the wiki module's
// TrustApplier pattern), so related never imports rating's package.
// It deliberately returns the raw declaration rows, declarer and all:
// trust weighting is the caller's read-side computation, never baked in.
func (r *Rating) QueryAliasesFor(ctx context.Context, tag string) ([]repository.TagAlias, error) {
	st := r.snapshot()
	if st.ratings == nil {
		return nil, nil
	}
	return st.ratings.ListAliases(ctx, normalizeAliasTag(tag))
}

// handleAliasesFor lists every declared alias of a tag, each still
// naming its declarer. Deliberately the raw declaration set: the caller
// (post.related/shelf) weights or discards by how much it trusts each
// declarer — baking that in here would make the declaration's trust
// model this module's private decision rather than the reader's.
func (r *Rating) handleAliasesFor(ctx context.Context, req AliasesForRequest) (AliasesForResponse, error) {
	tag := normalizeAliasTag(req.Tag)
	if tag == "" {
		return AliasesForResponse{}, fmt.Errorf("rating: tag is required")
	}

	st := r.snapshot()
	if st.ratings == nil {
		return AliasesForResponse{Aliases: []AliasEntry{}}, nil
	}
	rows, err := st.ratings.ListAliases(ctx, tag)
	if err != nil {
		return AliasesForResponse{}, fmt.Errorf("rating: list aliases for %q: %w", tag, err)
	}

	out := make([]AliasEntry, 0, len(rows))
	for _, row := range rows {
		other := row.TagA
		if other == tag {
			other = row.TagB
		}
		out = append(out, AliasEntry{
			OtherTag:       other,
			DeclarerPubkey: row.DeclarerPubkey,
			CreatedAt:      row.CreatedAt,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	if out == nil {
		out = []AliasEntry{}
	}
	return AliasesForResponse{Aliases: out}, nil
}
