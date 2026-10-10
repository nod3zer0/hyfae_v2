package post

import (
	"context"
)

// EditionsRequest asks for the language-edition group of one post
// (i18n ticket 04): the original plus every edition of it, and
// editions-of-editions reached transitively, over held notes only.
type EditionsRequest struct {
	ID string `json:"id"`
}

// EditionSummary is one group member in EditionsResponse: the note's
// id, its declared language, its author, and when it was published —
// the minimum ticket 06's switcher needs to render a language row
// without a feed's full engagement payload.
type EditionSummary struct {
	ID        string `json:"id"`
	Lang      string `json:"lang"`
	Author    string `json:"author"`
	Content   string `json:"content"`
	Timestamp int64  `json:"timestamp"`
}

// EditionsResponse lists the group, oldest first, so the caller does
// not have to sort. An unknown id answers empty rather than an error
// (every absence is empty, the module op contract); a post with no
// editions answers just itself.
type EditionsResponse struct {
	Editions []EditionSummary `json:"editions"`
}

// handleEditions is the group read over the repository's
// connected-component walk. Cross-node discovery (finding an edition
// this node never received) is ticket 05's; this op answers what is
// held.
func (p *Post) handleEditions(ctx context.Context, req EditionsRequest) (EditionsResponse, error) {
	notes, err := p.notes.EditionGroup(ctx, req.ID)
	if err != nil {
		return EditionsResponse{}, err
	}
	out := make([]EditionSummary, 0, len(notes))
	for _, n := range notes {
		out = append(out, EditionSummary{
			ID:        n.ID,
			Lang:      n.Lang,
			Author:    n.Author.Node.Pubkey,
			Content:   n.Content,
			Timestamp: n.Timestamp.Unix(),
		})
	}
	return EditionsResponse{Editions: out}, nil
}
