package sync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const conflictReviewedNamespace = "sync-conflict-reviewed"

type ConflictView struct {
	Stream      string  `json:"stream"`
	RecordID    string  `json:"recordId"`
	Conflicting Record  `json:"conflicting"`
	Canonical   *Record `json:"canonical,omitempty"`
	Reviewed    bool    `json:"reviewed"`
}

type ConflictsResponse struct {
	Conflicts []ConflictView `json:"conflicts"`
}

type ConflictReviewRequest struct {
	Stream   string `json:"stream"`
	RecordID string `json:"recordId"`
	DeviceID string `json:"deviceId"`
	Revision int64  `json:"revision"`
}

func conflictID(stream, recordID, deviceID string, revision int64) string {
	return strings.Join([]string{stream, recordID, deviceID, strconv.FormatInt(revision, 10)}, "/")
}

func (s *Sync) conflictReviewed(ctx context.Context, id string) (bool, error) {
	if _, err := s.docs.Get(ctx, conflictReviewedNamespace, id); err == nil {
		return true, nil
	} else if errors.Is(err, repository.ErrNotFound) {
		return false, nil
	} else {
		return false, err
	}
}

func (s *Sync) handleConflicts(ctx context.Context, _ struct{}) (ConflictsResponse, error) {
	documents, err := s.docs.List(ctx, conflictNamespace)
	if err != nil {
		return ConflictsResponse{}, err
	}
	out := ConflictsResponse{Conflicts: []ConflictView{}}
	for _, doc := range documents {
		var conflicting Record
		if json.Unmarshal([]byte(doc.Body), &conflicting) != nil {
			continue
		}
		view := ConflictView{Stream: conflicting.Stream, RecordID: conflicting.RecordID, Conflicting: conflicting}
		id := conflictID(conflicting.Stream, conflicting.RecordID, conflicting.DeviceID, conflicting.Revision)
		reviewed, err := s.conflictReviewed(ctx, id)
		if err != nil {
			return ConflictsResponse{}, err
		}
		view.Reviewed = reviewed
		if canonicalDoc, err := s.docs.Get(ctx, streamPrefix+conflicting.Stream, conflicting.RecordID); err == nil {
			var canonical Record
			if json.Unmarshal([]byte(canonicalDoc.Body), &canonical) == nil {
				view.Canonical = &canonical
			}
		} else if !errors.Is(err, repository.ErrNotFound) {
			return ConflictsResponse{}, err
		}
		out.Conflicts = append(out.Conflicts, view)
	}
	sort.Slice(out.Conflicts, func(i, j int) bool {
		if out.Conflicts[i].Reviewed != out.Conflicts[j].Reviewed {
			return !out.Conflicts[i].Reviewed
		}
		if out.Conflicts[i].Conflicting.CreatedAt != out.Conflicts[j].Conflicting.CreatedAt {
			return out.Conflicts[i].Conflicting.CreatedAt > out.Conflicts[j].Conflicting.CreatedAt
		}
		if out.Conflicts[i].Stream != out.Conflicts[j].Stream {
			return out.Conflicts[i].Stream < out.Conflicts[j].Stream
		}
		return out.Conflicts[i].RecordID < out.Conflicts[j].RecordID
	})
	return out, nil
}

func (s *Sync) handleConflictReview(ctx context.Context, req ConflictReviewRequest) (struct{}, error) {
	if req.Stream == "" || req.RecordID == "" || req.DeviceID == "" || req.Revision <= 0 {
		return struct{}{}, fmt.Errorf("sync: invalid conflict identity")
	}
	id := conflictID(req.Stream, req.RecordID, req.DeviceID, req.Revision)
	if _, err := s.docs.Get(ctx, conflictNamespace, id); err != nil {
		return struct{}{}, err
	}
	return struct{}{}, s.docs.Put(ctx, repository.Document{
		Namespace: conflictReviewedNamespace, ID: id, Body: strconv.FormatInt(s.now().Unix(), 10), Revision: req.Revision,
	})
}
