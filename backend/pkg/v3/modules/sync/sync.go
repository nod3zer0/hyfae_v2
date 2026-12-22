// Package sync replicates protected account state between devices that hold the
// same social key. Self-addressed NIP-59 envelopes make every interactive device
// the recipient while hubs and relays see only ciphertext.
package sync

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/messaging"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	KindRecord = 21012

	metaNamespace      = "sync-meta"
	conflictNamespace  = "sync-conflicts"
	publishedNamespace = "sync-published"
	appliedNamespace   = "sync-applied"
	streamPrefix       = "sync/"
	maxRecordBytes     = 1 << 20
	maxIDBytes         = 160
)

func init() { module.Register(&Sync{}) }

type Sync struct {
	identity  identity.Signer
	seal      messaging.Sealer
	publish   messaging.Publisher
	docs      repository.DocumentRepository
	notes     repository.NoteRepository
	operation module.Context
	self      string
	now       func() time.Time
	deviceID  string
}

func (*Sync) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "sync", New: func() module.Module { return &Sync{} }}
}

var (
	_ module.Provisioner = (*Sync)(nil)
	_ module.Validator   = (*Sync)(nil)
	_ module.Handler     = (*Sync)(nil)
	_ module.Subscriber  = (*Sync)(nil)
)

func (s *Sync) Provision(ctx module.Context) error {
	s.identity, s.seal, s.publish, s.now = ctx.Identity, ctx.Seal, ctx.Publish, ctx.Now
	s.operation = ctx
	s.self = ""
	if s.identity != nil {
		s.self = s.identity.Pubkey()
	}
	if ctx.Store != nil {
		s.notes = ctx.Store.Notes()
		if documents, ok := ctx.Store.(repository.DocumentStore); ok {
			s.docs = documents.Documents()
		}
	}
	return nil
}

func (s *Sync) Validate() error {
	if s.identity == nil || s.self == "" {
		return fmt.Errorf("sync: no identity configured")
	}
	if s.seal == nil {
		return fmt.Errorf("sync: no sealer configured")
	}
	if s.docs == nil || s.notes == nil {
		return fmt.Errorf("sync: no document/note store configured")
	}
	return nil
}

type Record struct {
	V         int             `json:"v"`
	Stream    string          `json:"stream"`
	RecordID  string          `json:"recordId"`
	DeviceID  string          `json:"deviceId"`
	Revision  int64           `json:"revision"`
	Deleted   bool            `json:"deleted"`
	Payload   json.RawMessage `json:"payload"`
	RawEvent  string          `json:"rawEvent,omitempty"`
	Apply     *Apply          `json:"apply,omitempty"`
	CreatedAt int64           `json:"createdAt"`
}

type Apply struct {
	Module    string          `json:"module"`
	Operation string          `json:"operation"`
	Payload   json.RawMessage `json:"payload"`
}

type DeviceResponse struct {
	DeviceID string `json:"deviceId"`
}

type UpsertRequest struct {
	Stream   string          `json:"stream"`
	RecordID string          `json:"recordId"`
	Revision int64           `json:"revision,omitempty"`
	Deleted  bool            `json:"deleted,omitempty"`
	Payload  json.RawMessage `json:"payload"`
	RawEvent string          `json:"rawEvent,omitempty"`
	Apply    *Apply          `json:"apply,omitempty"`
}

type UpsertResponse struct {
	Record Record `json:"record"`
	Merged bool   `json:"merged"`
}

type ListRequest struct {
	Stream string `json:"stream"`
}

type ListResponse struct {
	Records   []Record `json:"records"`
	Conflicts []Record `json:"conflicts"`
}

func (s *Sync) Operations() []module.Operation {
	return []module.Operation{
		module.Op("device", s.handleDevice),
		module.Op("devices", s.handleDevices),
		module.Op("conflicts", s.handleConflicts),
		module.Op("conflict.review", s.handleConflictReview),
		module.Op("upsert", s.handleUpsert),
		module.Op("list", s.handleList),
	}
}

func (s *Sync) handleDevice(ctx context.Context, _ struct{}) (DeviceResponse, error) {
	if err := s.ensureDevice(ctx); err != nil {
		return DeviceResponse{}, err
	}
	return DeviceResponse{DeviceID: s.deviceID}, nil
}

func (s *Sync) handleUpsert(ctx context.Context, req UpsertRequest) (UpsertResponse, error) {
	if err := s.ensureDevice(ctx); err != nil {
		return UpsertResponse{}, err
	}
	revision := req.Revision
	if revision == 0 {
		revision = s.now().UnixNano()
	}
	record := Record{
		V: 1, Stream: req.Stream, RecordID: req.RecordID, DeviceID: s.deviceID,
		Revision: revision, Deleted: req.Deleted, Payload: req.Payload,
		RawEvent: req.RawEvent, Apply: req.Apply, CreatedAt: s.now().Unix(),
	}
	canonical, merged, err := s.merge(ctx, record)
	if err != nil {
		return UpsertResponse{}, err
	}
	if merged {
		if err := s.seal.Seal(ctx, s.self, nostr.Event{
			Kind: KindRecord, PubKey: s.self, Content: canonicalBody(canonical), CreatedAt: nostr.Timestamp(canonical.CreatedAt),
		}); err != nil {
			return UpsertResponse{}, fmt.Errorf("sync: seal record: %w", err)
		}
	}
	if err := s.publishRaw(ctx, canonical); err != nil {
		return UpsertResponse{}, err
	}
	if err := s.maybeApply(ctx, canonical); err != nil {
		return UpsertResponse{}, err
	}
	return UpsertResponse{Record: canonical, Merged: merged}, nil
}

// RecordOutbox lets an authoring module put its exact signed public event on
// the account-sync path without crossing the frontend or sharing private keys.
func (s *Sync) RecordOutbox(ctx context.Context, rawEvent string) error {
	if s.docs == nil || s.identity == nil || s.seal == nil {
		return fmt.Errorf("sync: outbox recorder is not provisioned")
	}
	var event nostr.Event
	if err := json.Unmarshal([]byte(rawEvent), &event); err != nil {
		return fmt.Errorf("sync: decode outbox event: %w", err)
	}
	if event.ID == "" {
		return fmt.Errorf("sync: outbox event has no id")
	}
	if existing, err := s.docs.Get(ctx, streamPrefix+"outbox", event.ID); err == nil {
		var record Record
		// The event ID already commits to author/kind/content/tags/time. Re-signing
		// may change signature bytes; it must not create another sync revision.
		if json.Unmarshal([]byte(existing.Body), &record) == nil && record.RawEvent != "" {
			return nil
		}
	} else if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	_, err := s.handleUpsert(ctx, UpsertRequest{
		Stream: "outbox", RecordID: event.ID, RawEvent: rawEvent, Payload: json.RawMessage(`{}`),
	})
	return err
}

func (s *Sync) handleList(ctx context.Context, req ListRequest) (ListResponse, error) {
	if req.Stream == "" || len(req.Stream) > maxIDBytes {
		return ListResponse{}, fmt.Errorf("sync: invalid stream")
	}
	docs, err := s.docs.List(ctx, streamPrefix+req.Stream)
	if err != nil {
		return ListResponse{}, err
	}
	out := ListResponse{Records: []Record{}, Conflicts: []Record{}}
	for _, doc := range docs {
		var record Record
		if json.Unmarshal([]byte(doc.Body), &record) == nil && record.Stream == req.Stream {
			if err := s.maybeApply(ctx, record); err != nil {
				return ListResponse{}, err
			}
			out.Records = append(out.Records, record)
		}
	}
	conflicts, err := s.docs.List(ctx, conflictNamespace)
	if err != nil {
		return ListResponse{}, err
	}
	for _, doc := range conflicts {
		var record Record
		if json.Unmarshal([]byte(doc.Body), &record) == nil && record.Stream == req.Stream {
			out.Conflicts = append(out.Conflicts, record)
		}
	}
	return out, nil
}

// ResolveLocalGroup returns the canonical owner-private group's explicit
// members and trust-lens criteria. Sharing resolves those criteria afresh on
// each short cache turn instead of freezing a member list into a policy rule.
func (s *Sync) ResolveLocalGroup(ctx context.Context, recordID string) (members, trustTags []string, minimumTrust float64, err error) {
	list, err := s.handleList(ctx, ListRequest{Stream: "local-groups"})
	if err != nil {
		return nil, nil, 0, err
	}
	for _, record := range list.Records {
		if record.RecordID != recordID || record.Deleted {
			continue
		}
		var payload struct {
			Members      []string `json:"members"`
			TrustTags    []string `json:"trustTags"`
			MinimumTrust float64  `json:"minimumTrust"`
		}
		if err := json.Unmarshal(record.Payload, &payload); err != nil {
			return nil, nil, 0, fmt.Errorf("sync: decode local group %s: %w", recordID, err)
		}
		return payload.Members, payload.TrustTags, payload.MinimumTrust, nil
	}
	return nil, nil, 0, fmt.Errorf("sync: local group %s: %w", recordID, repository.ErrNotFound)
}

func (s *Sync) ensureDevice(ctx context.Context) error {
	if s.deviceID != "" {
		return nil
	}
	doc, err := s.docs.Get(ctx, metaNamespace, "device")
	if err == nil {
		s.deviceID = doc.Body
		return nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return fmt.Errorf("sync: generate device id: %w", err)
	}
	s.deviceID = hex.EncodeToString(random[:])
	return s.docs.Put(ctx, repository.Document{Namespace: metaNamespace, ID: "device", Body: s.deviceID, Revision: 1})
}

func (s *Sync) merge(ctx context.Context, candidate Record) (Record, bool, error) {
	body, err := validateRecord(candidate)
	if err != nil {
		return Record{}, false, err
	}
	namespace := streamPrefix + candidate.Stream
	existing, err := s.docs.Get(ctx, namespace, candidate.RecordID)
	if errors.Is(err, repository.ErrNotFound) {
		if err := s.docs.Put(ctx, repository.Document{Namespace: namespace, ID: candidate.RecordID, Body: body, Revision: candidate.Revision}); err != nil {
			return Record{}, false, err
		}
		if err := s.recordDevice(ctx, candidate); err != nil {
			return Record{}, false, err
		}
		return candidate, true, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	var current Record
	if err := json.Unmarshal([]byte(existing.Body), &current); err != nil {
		return Record{}, false, fmt.Errorf("sync: corrupt canonical record: %w", err)
	}
	if body == existing.Body {
		return current, false, nil
	}
	candidateWins := candidate.Revision > current.Revision ||
		(candidate.Revision == current.Revision && candidate.DeviceID > current.DeviceID)
	if candidateWins {
		if err := s.putConflict(ctx, current); err != nil {
			return Record{}, false, err
		}
		if err := s.docs.Put(ctx, repository.Document{Namespace: namespace, ID: candidate.RecordID, Body: body, Revision: candidate.Revision}); err != nil {
			return Record{}, false, err
		}
		if err := s.recordDevice(ctx, candidate); err != nil {
			return Record{}, false, err
		}
		return candidate, true, nil
	}
	if err := s.putConflict(ctx, candidate); err != nil {
		return Record{}, false, err
	}
	if err := s.recordDevice(ctx, candidate); err != nil {
		return Record{}, false, err
	}
	return current, false, nil
}

func (s *Sync) putConflict(ctx context.Context, record Record) error {
	id := strings.Join([]string{record.Stream, record.RecordID, record.DeviceID, strconv.FormatInt(record.Revision, 10)}, "/")
	return s.docs.Put(ctx, repository.Document{
		Namespace: conflictNamespace, ID: id, Body: canonicalBody(record), Revision: record.Revision,
	})
}

func validateRecord(record Record) (string, error) {
	if record.V != 1 || record.Stream == "" || record.RecordID == "" || record.DeviceID == "" || record.Revision <= 0 {
		return "", fmt.Errorf("sync: invalid record identity or revision")
	}
	if len(record.Stream) > maxIDBytes || len(record.RecordID) > maxIDBytes || len(record.DeviceID) > maxIDBytes {
		return "", fmt.Errorf("sync: identifier too long")
	}
	if len(record.Payload) == 0 {
		record.Payload = json.RawMessage(`{}`)
	}
	if !json.Valid(record.Payload) {
		return "", fmt.Errorf("sync: payload is not JSON")
	}
	if record.Apply != nil {
		if record.Apply.Module == "" || record.Apply.Operation == "" || len(record.Apply.Module) > 40 || len(record.Apply.Operation) > 80 {
			return "", fmt.Errorf("sync: invalid apply target")
		}
		if len(record.Apply.Payload) > 0 && !json.Valid(record.Apply.Payload) {
			return "", fmt.Errorf("sync: invalid apply payload")
		}
	}
	body := canonicalBody(record)
	if len(body) > maxRecordBytes {
		return "", fmt.Errorf("sync: record exceeds 1 MiB")
	}
	if record.RawEvent != "" {
		var evt nostr.Event
		if json.Unmarshal([]byte(record.RawEvent), &evt) != nil || !evt.CheckID() {
			return "", fmt.Errorf("sync: invalid raw outbox event")
		}
		ok, err := evt.CheckSignature()
		if err != nil || !ok {
			return "", fmt.Errorf("sync: raw outbox signature is invalid")
		}
	}
	return body, nil
}

func canonicalBody(record Record) string {
	body, _ := json.Marshal(record)
	return string(body)
}

func (s *Sync) maybeApply(ctx context.Context, record Record) error {
	apply := record.Apply
	if apply == nil || record.DeviceID == s.deviceID {
		return nil
	}
	marker := strings.Join([]string{record.Stream, record.RecordID, record.DeviceID, strconv.FormatInt(record.Revision, 10)}, "/")
	if _, err := s.docs.Get(ctx, appliedNamespace, marker); err == nil {
		return nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	sibling, err := s.operation.Module(apply.Module)
	if err != nil {
		return fmt.Errorf("sync: resolve apply module: %w", err)
	}
	handler, ok := sibling.(module.Handler)
	if !ok {
		return fmt.Errorf("sync: apply module %q has no operations", apply.Module)
	}
	payload := apply.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	for _, op := range handler.Operations() {
		if op.Name != apply.Operation {
			continue
		}
		opCtx := s.operation
		opCtx.Context = ctx
		if _, err := op.Invoke(opCtx, payload); err != nil {
			return fmt.Errorf("sync: apply %s.%s: %w", apply.Module, apply.Operation, err)
		}
		return s.docs.Put(ctx, repository.Document{Namespace: appliedNamespace, ID: marker, Body: "1", Revision: record.Revision})
	}
	return fmt.Errorf("sync: unknown apply operation %s.%s", apply.Module, apply.Operation)
}

func (s *Sync) publishRaw(ctx context.Context, record Record) error {
	if record.RawEvent == "" {
		return nil
	}
	var evt nostr.Event
	if err := json.Unmarshal([]byte(record.RawEvent), &evt); err != nil {
		return fmt.Errorf("sync: decode raw outbox: %w", err)
	}
	if evt.PubKey != s.self {
		return fmt.Errorf("sync: raw outbox author is not this account")
	}
	if _, err := s.docs.Get(ctx, publishedNamespace, evt.ID); err == nil {
		return nil
	} else if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	ingestedProfile := false
	if evt.Kind == nostr.KindProfileMetadata {
		if sibling, err := s.operation.Module("profile"); err == nil {
			if ingester, ok := sibling.(interface {
				IngestRawEvent(module.Context, string) error
			}); ok {
				if err := ingester.IngestRawEvent(s.operation, record.RawEvent); err != nil {
					return fmt.Errorf("sync: ingest profile outbox: %w", err)
				}
				ingestedProfile = true
			}
		}
	}
	if !ingestedProfile {
		if err := s.notes.Save(ctx, network.NoteFromEvent(evt)); err != nil {
			return fmt.Errorf("sync: save raw outbox: %w", err)
		}
	}
	if s.publish != nil {
		if err := s.publish.Publish(ctx, evt); err != nil {
			return nil // held locally; a later envelope or device retries
		}
	}
	return s.docs.Put(ctx, repository.Document{Namespace: publishedNamespace, ID: evt.ID, Body: "1", Revision: record.Revision})
}

func (s *Sync) Subscriptions() []module.Subscription {
	return []module.Subscription{{
		Name: "self-sync",
		Filter: func(module.Context) nostr.Filter {
			return nostr.Filter{Kinds: []int{nostr.KindGiftWrap}, Tags: nostr.TagMap{"p": []string{s.self}}}
		},
		Handle: func(ctx module.Context, evt *nostr.Event) error {
			rumor, err := ctx.Seal.Open(*evt)
			if err != nil {
				return nil // another encrypted application or malformed wrap
			}
			if rumor.Kind != KindRecord {
				return nil
			}
			var record Record
			if err := json.Unmarshal([]byte(rumor.Content), &record); err != nil {
				return nil
			}
			canonical, _, err := s.merge(ctx, record)
			if err != nil {
				return nil
			}
			if err := s.publishRaw(ctx, canonical); err != nil {
				return nil
			}
			return s.maybeApply(ctx, canonical)
		},
	}}
}
