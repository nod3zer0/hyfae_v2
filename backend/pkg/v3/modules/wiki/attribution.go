package wiki

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/pmezard/go-difflib/difflib"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// BlameRequest asks which signed revision supplied each current content line.
type BlameRequest struct {
	RevisionID string `json:"revisionId"`
}

// BlameLine is one current content line and the revision that introduced its
// current text. Empty AuthorPubkey and RevisionID mean the text was inherited
// from an ancestor this node could not fully resolve; Complete is false in that
// case, so an unknown origin is never presented as the latest editor's work.
type BlameLine struct {
	Number       int    `json:"number"`
	Content      string `json:"content"`
	AuthorPubkey string `json:"authorPubkey"`
	RevisionID   string `json:"revisionId"`
}

type BlameResponse struct {
	RevisionID string      `json:"revisionId"`
	Lines      []BlameLine `json:"lines"`
	Complete   bool        `json:"complete"`
}

// BlameRevision attributes a revision's current lines through its signed fork
// ancestry and the implicit, consecutive same-author/same-dTag revision chain.
// A zero startLine and endLine select the whole body; otherwise both must be
// positive and startLine..endLine is an inclusive span of the original line
// numbers. The complete revision is diffed even for a span, so a selected line
// keeps exactly the attribution and number it has in whole-version blame.
var errInvalidBlameRange = errors.New("invalid blame line range")

func BlameRevision(ctx context.Context, store repository.WikiRepository, revisionID string, startLine, endLine int) (BlameResponse, error) {
	if revisionID == "" {
		return BlameResponse{}, fmt.Errorf("wiki: revisionId is required")
	}
	if (startLine == 0) != (endLine == 0) || startLine < 0 || endLine < 0 || startLine > endLine {
		return BlameResponse{}, fmt.Errorf("wiki: %w: range must be empty or an inclusive positive start/end pair", errInvalidBlameRange)
	}

	target, err := store.GetRevision(ctx, revisionID)
	if err != nil {
		return BlameResponse{}, err
	}
	walker := blameWalker{
		ctx:      ctx,
		store:    store,
		cache:    map[string]revisionAttribution{},
		visiting: map[string]bool{},
		articles: map[wikiArticleKey]wikiArticleChain{},
	}
	attributed, err := walker.attribute(target)
	if err != nil {
		return BlameResponse{}, err
	}

	lines := make([]BlameLine, len(attributed.lines))
	for i, line := range attributed.lines {
		lines[i] = BlameLine{
			Number:       i + 1,
			Content:      line.content,
			AuthorPubkey: line.authorPubkey,
			RevisionID:   line.revisionID,
		}
	}
	if startLine != 0 {
		if endLine > len(lines) {
			return BlameResponse{}, fmt.Errorf("wiki: %w: %d..%d exceeds revision's %d lines", errInvalidBlameRange, startLine, endLine, len(lines))
		}
		lines = lines[startLine-1 : endLine]
	}
	return BlameResponse{RevisionID: revisionID, Lines: lines, Complete: attributed.complete}, nil
}

func (w *Wiki) handleBlame(ctx context.Context, req BlameRequest) (BlameResponse, error) {
	return BlameRevision(ctx, w.wiki, req.RevisionID, 0, 0)
}

// lineContribution is an identity's aggregate share of the selected current
// lines. Multiple revisions by one identity deliberately collapse into one
// entry: endorsement evidence is account evidence, not per-line reward.
type lineContribution struct {
	authorPubkey string
	lines        int
}

func lineContributions(lines []BlameLine) []lineContribution {
	counts := make(map[string]int, len(lines))
	for _, line := range lines {
		if line.AuthorPubkey != "" {
			counts[line.AuthorPubkey]++
		}
	}
	authors := make([]string, 0, len(counts))
	for author := range counts {
		authors = append(authors, author)
	}
	sort.Strings(authors)
	contributions := make([]lineContribution, 0, len(authors))
	for _, author := range authors {
		contributions = append(contributions, lineContribution{authorPubkey: author, lines: counts[author]})
	}
	return contributions
}

type attributedLine struct {
	content      string
	authorPubkey string
	revisionID   string
}

type revisionAttribution struct {
	lines    []attributedLine
	complete bool
}

type wikiArticleKey struct {
	authorPubkey string
	dTag         string
}

// wikiArticleChain captures the same implicit parent edge handleDag derives
// from repository order: the immediately preceding revision of this article.
type wikiArticleChain struct {
	indices map[string]int
	ordered []repository.WikiRevision
}

type blameWalker struct {
	ctx      context.Context
	store    repository.WikiRepository
	cache    map[string]revisionAttribution
	visiting map[string]bool
	articles map[wikiArticleKey]wikiArticleChain
}

func (w *blameWalker) attribute(rev repository.WikiRevision) (revisionAttribution, error) {
	if cached, ok := w.cache[rev.ID]; ok {
		return cached, nil
	}
	// A cycle has no knowable origin. Return an unknown attribution for the
	// repeated node rather than recursing forever or crediting its editor for
	// every line. Its already-visited children can still attribute edits made
	// relative to the concrete parent content they do have.
	if w.visiting[rev.ID] {
		return revisionAttribution{lines: unknownAttribution(rev.Content), complete: false}, nil
	}
	w.visiting[rev.ID] = true
	defer delete(w.visiting, rev.ID)

	var result revisionAttribution
	parent, required, err := w.parent(rev)
	if err != nil {
		return revisionAttribution{}, err
	}
	switch {
	case !required:
		result = revisionAttribution{lines: ownAttribution(rev), complete: true}
	case parent == nil:
		// Without the parent's bytes no unchanged/changed distinction can be
		// made, so every line's original contributor is honestly unknown.
		result = revisionAttribution{lines: unknownAttribution(rev.Content), complete: false}
	default:
		parentAttribution, err := w.attribute(*parent)
		if err != nil {
			return revisionAttribution{}, err
		}
		result = revisionAttribution{
			lines:    diffAttribution(parentAttribution.lines, rev),
			complete: parentAttribution.complete,
		}
	}
	w.cache[rev.ID] = result
	return result, nil
}

// parent returns (nil, true, nil) when ancestry is required but is not held or
// is inconsistent with the article index. Only repository ErrNotFound degrades
// to incomplete blame; other storage failures remain real read errors.
func (w *blameWalker) parent(rev repository.WikiRevision) (*repository.WikiRevision, bool, error) {
	if rev.ForkOf != "" {
		parent, err := w.store.GetRevision(w.ctx, rev.ForkOf)
		if errors.Is(err, repository.ErrNotFound) {
			return nil, true, nil
		}
		if err != nil {
			return nil, false, err
		}
		return &parent, true, nil
	}

	key := wikiArticleKey{authorPubkey: rev.AuthorPubkey, dTag: rev.DTag}
	chain, ok := w.articles[key]
	if !ok {
		revisions, err := readAllRevisions(w.ctx, w.store, rev.AuthorPubkey, rev.DTag)
		if err != nil {
			return nil, false, err
		}
		chain = wikiArticleChain{indices: make(map[string]int, len(revisions)), ordered: revisions}
		for i := range revisions {
			chain.indices[revisions[i].ID] = i
		}
		w.articles[key] = chain
	}
	index, held := chain.indices[rev.ID]
	if !held {
		return nil, true, nil
	}
	if index == 0 {
		return nil, false, nil
	}
	return &chain.ordered[index-1], true, nil
}

func splitContentLines(content string) []string {
	if content == "" {
		return nil
	}
	return strings.Split(content, "\n")
}

func ownAttribution(rev repository.WikiRevision) []attributedLine {
	lines := splitContentLines(rev.Content)
	out := make([]attributedLine, len(lines))
	for i, content := range lines {
		out[i] = attributedLine{content: content, authorPubkey: rev.AuthorPubkey, revisionID: rev.ID}
	}
	return out
}

func unknownAttribution(content string) []attributedLine {
	lines := splitContentLines(content)
	out := make([]attributedLine, len(lines))
	for i, content := range lines {
		out[i] = attributedLine{content: content}
	}
	return out
}

// diffAttribution starts with every current line owned by its own revision,
// then restores the ancestor's signed origin only for equal diff ranges.
// Insertions, replacements, and lines left unmatched by the diff therefore
// belong to the actual editor; deletions simply have no current output line.
func diffAttribution(parent []attributedLine, rev repository.WikiRevision) []attributedLine {
	out := ownAttribution(rev)
	parentLines := make([]string, len(parent))
	for i := range parent {
		parentLines[i] = parent[i].content
	}
	currentLines := splitContentLines(rev.Content)
	// Popular-line auto-junk is useful for prose display but wrong for blame:
	// blank or repeated lines still need their real signed origins.
	matcher := difflib.NewMatcherWithJunk(parentLines, currentLines, false, nil)
	for _, op := range matcher.GetOpCodes() {
		if op.Tag != 'e' {
			continue
		}
		for offset := range op.J2 - op.J1 {
			out[op.J1+offset] = parent[op.I1+offset]
		}
	}
	return out
}
