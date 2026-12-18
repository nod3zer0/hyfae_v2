package sql

import (
	"context"
	"encoding/json"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlDMRepo is the SQLite-backed DMRepository. The thinnest repo in the
// tree by design: dm_messages is append-only with a content-derived
// primary key, so Save is INSERT OR IGNORE and there is nothing to
// validate, reconcile, or version — every other repository's
// last-write-wins and stale-replay guards exist because their rows are
// mutable; these never are (ADR 0025's append-only rule).
type sqlDMRepo struct {
	q *db.Queries
	// localPubkey is this device's own identity, the muted-author
	// gate's own-content half (block-and-report ticket 01): our own
	// messages are never gated, whoever the peer is. Empty in stores
	// built without one — the gate is then inert.
	localPubkey string
}

// Save appends one message row, unless the OTHER party is muted
// (block-and-report ticket 01): a muted peer's incoming messages are
// never stored — the DM conversation list never surfaces them — and
// an outgoing send to a muted peer is refused at the repository line
// the same way. The mute verdict is not suspended for private
// channels; if the user wants to talk to a muted peer the unmute is
// the door.
func (r *sqlDMRepo) Save(ctx context.Context, m repository.DM) error {
	// The gate keys on the OTHER party, both directions: incoming rows
	// carry the sender in both fields (handleIncoming's shape), and an
	// outgoing send names the muted recipient in Peer — the mute is not
	// suspended for private channels either way; the unmute is the door.
	if r.localPubkey != "" {
		var other string
		switch {
		case m.Author == r.localPubkey && m.Peer != r.localPubkey:
			other = m.Peer // outgoing
		case m.Author != r.localPubkey && (m.Peer == m.Author || m.Peer == r.localPubkey):
			other = m.Author // incoming, either stored spelling
		}
		if other != "" {
			if n, err := r.q.IsPersonBlocked(ctx, other); err == nil && n > 0 {
				return repository.ErrMutedAuthor
			}
		}
	}
	refs, err := json.Marshal(m.Refs)
	if err != nil {
		return err
	}
	return r.q.SaveDM(ctx, db.SaveDMParams{
		ID:        m.ID,
		Author:    m.Author,
		Peer:      m.Peer,
		Content:   m.Content,
		Refs:      string(refs),
		CreatedAt: m.CreatedAt,
	})
}

func (r *sqlDMRepo) History(ctx context.Context, peer string) ([]repository.DM, error) {
	rows, err := r.q.ListDMsByPeer(ctx, peer)
	if err != nil {
		return nil, err
	}
	out := make([]repository.DM, len(rows))
	for i, row := range rows {
		out[i] = dmFromRow(row)
	}
	return out, nil
}

// Conversations returns the latest message of every conversation,
// the list surface (dm.go's ListConversations projection), with
// muted peers excluded (the review round over ticket 01: the list is
// a feed surface — every other feed read filters held rows by the
// mute verdict, and the conversation list is the one the spec
// named — "the DM conversation list checks the mute table" — that
// didn't). Rows stay stored, so an unmute brings the thread straight
// back, the held-not-deleted read-filtered shape every feed uses.
// History (the deliberately-opened thread) is NOT filtered, the
// same principle as notes' ListByAuthor: a surface the user
// deliberately opened must render, and the unmute lives there.
func (r *sqlDMRepo) Conversations(ctx context.Context) ([]repository.DM, error) {
	rows, err := r.q.ListDMConversations(ctx)
	if err != nil {
		return nil, err
	}
	var out []repository.DM
	for _, row := range rows {
		dm := dmFromRow(row)
		if r.localPubkey != "" {
			// The conversation's other party, whichever spelling the
			// latest row carries (Save's own-content exception means a
			// self-authored latest row still names the muted peer in
			// the row's other field).
			other := dm.Peer
			if other == r.localPubkey {
				other = dm.Author
			}
			if other != r.localPubkey {
				if n, err := r.q.IsPersonBlocked(ctx, other); err == nil && n > 0 {
					continue
				}
			}
		}
		out = append(out, dm)
	}
	return out, nil
}

func dmFromRow(row db.DmMessage) repository.DM {
	var refs []string
	// A corrupt local JSON cell cannot erase the message; it degrades only the
	// optional preview. Module-side validation keeps wire refs well formed.
	_ = json.Unmarshal([]byte(row.Refs), &refs)
	return repository.DM{
		ID:        row.ID,
		Author:    row.Author,
		Peer:      row.Peer,
		Content:   row.Content,
		Refs:      refs,
		CreatedAt: row.CreatedAt,
	}
}
