package repository

import "context"

// ModerationArtifact is one held signed moderation event. Body is the event's
// JSON content; signer and references are columns so list/report reads do not
// decode unrelated history. Replaceable kinds retain every revision here.
type ModerationArtifact struct {
	EventID       string `json:"eventId"`
	Kind          int    `json:"kind"`
	Author        string `json:"author"`
	TargetAuthor  string `json:"targetAuthor"`
	Coordinate    string `json:"coordinate"`
	SubjectPubkey string `json:"subjectPubkey"`
	ReferenceID   string `json:"referenceId"`
	Body          string `json:"body"`
	CreatedAt     int64  `json:"createdAt"`
}

// ModerationListEntry is the current projection of one report citation in a
// curated list. The report remains canonical; this row carries curation only.
type ModerationListEntry struct {
	Author          string `json:"author"`
	ListID          string `json:"listId"`
	ReportEventID   string `json:"reportEventId"`
	SubjectPubkey   string `json:"subjectPubkey"`
	Value           string `json:"value"`
	ProposalEventID string `json:"proposalEventId"`
	Note            string `json:"note"`
	AddedAt         int64  `json:"addedAt"`
	ReviewAt        int64  `json:"reviewAt,omitempty"`
}

// ModerationArtifactRepository stores public signed moderation artifacts and
// the current projection of replaceable curated lists. It is an optional Store
// capability so lightweight module fakes need not implement it.
type ModerationArtifactRepository interface {
	Save(context.Context, ModerationArtifact) error
	SaveListRevision(context.Context, ModerationArtifact, []ModerationListEntry) error
	Artifact(context.Context, string) (ModerationArtifact, error)
	Latest(context.Context, int, string, string) (ModerationArtifact, error)
	History(context.Context, int, string, string) ([]ModerationArtifact, error)
	ByReference(context.Context, int, string) ([]ModerationArtifact, error)
	ByKind(context.Context, int) ([]ModerationArtifact, error)
	CurrentList(context.Context, string, string) (ModerationArtifact, error)
	CurrentLists(context.Context) ([]ModerationArtifact, error)
	CurrentEntries(context.Context, string, string) ([]ModerationListEntry, error)
	EntriesForSubject(context.Context, string) ([]ModerationListEntry, error)
}

// ModerationArtifactStore is implemented by the production SQL store.
type ModerationArtifactStore interface {
	ModerationArtifacts() ModerationArtifactRepository
}

// PersonLabelEventLookup is the optional report-detail read by signed event
// id. Production NoteRepository implements it; small fakes need not.
type PersonLabelEventLookup interface {
	PersonLabelByEvent(context.Context, string) (PersonLabel, error)
}
