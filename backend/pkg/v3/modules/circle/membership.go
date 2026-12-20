package circle

// Consensual membership flows (ADR 0058, invitations & requests): the
// roster mutation is preauthorized by the person it concerns. A manager
// invites a non-member; the invitee's signed acceptance — not the
// manager's whim — triggers the roster add. A non-member may request
// membership in a public or previously-known circle; a manager's
// approval is consent-based because the requester initiated. No
// invitation or request ever carries epoch keys or moderation powers:
// keys travel only through the roster delivery the accepted
// mutation triggers.

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// Wire kinds for the membership flows. Both ride inside NIP-59 gift
// wraps like every other circle rumor; the numbers only separate the
// Sealer streams.
const (
	// KindInviteRumor carries invitations and their responses (21017):
	// the manager's signed invitation to the invitee, and the invitee's
	// signed acceptance/decline back to the inviter.
	KindInviteRumor = 21017
	// KindMembershipRequestRumor carries membership requests and their
	// reviews (21018): the requester's signed request to every manager,
	// and the manager's signed approve/decline back to the requester.
	KindMembershipRequestRumor = 21018
)

// Dedicated document namespaces for the membership flow's durable
// state. Both are flat (no per-circle suffix): invitation and request
// lookups start from an ID, not a circle, so the whole namespace lists
// in one call. They are private per-node stores — the shared roster
// plane never carries them.
const (
	InviteNamespace   = "circle-invite/"
	RequestNamespace  = "circle-request/"
	maxMembershipID   = 64
	maxRequestMessage = 1000
)

// Invitation lifecycle statuses. Completed means the roster mutation
// landed (invitee/requester is a member); accepted means the consent
// signature was recorded and the mutation is in flight or awaiting
// roster convergence.
const (
	membershipPending   = "pending"
	membershipAccepted  = "accepted"
	membershipDeclined  = "declined"
	membershipCompleted = "completed"
)

// Rumor payload discriminators inside the kind-21017/21018 JSON.
const (
	rumorInvite         = "invite"
	rumorInviteResponse = "invite-response"
	rumorMembershipReq  = "request"
	rumorRequestReview  = "request-review"
)

// MemberGrant is one invite entry on circle creation: the pubkey and
// the role they will hold once they accept.
type MemberGrant struct {
	Pubkey string `json:"pubkey"`
	Role   string `json:"role"`
}

// InviteRequest asks one non-member into one circle. The manager's
// signature travels on the sealed invitation; no roster or key
// material rides with it.
type InviteRequest struct {
	CircleID string `json:"circleId"`
	Pubkey   string `json:"pubkey"`
	Role     string `json:"role"`
}

// InvitationResponseRequest is the invitee's answer to one invitation.
// Acceptance is idempotent: a re-sent response re-triggers delivery
// recovery without a second roster mutation.
type InvitationResponseRequest struct {
	InviteID string `json:"inviteId"`
	Accept   bool   `json:"accept"`
}

// MembershipRequest is a non-member's ask to join one circle.
type MembershipRequest struct {
	CircleID string `json:"circleId"`
	Role     string `json:"role"`
	Message  string `json:"message"`
}

// ReviewMembershipRequest is a manager's answer to one request. Role
// overrides the requested role on approval (empty keeps the request's).
type ReviewMembershipRequest struct {
	RequestID string `json:"requestId"`
	Accept    bool   `json:"accept"`
	Role      string `json:"role"`
}

type MembershipStateRequest struct{}

type MembershipStateResponse struct {
	Invitations []Invitation  `json:"invitations"`
	Requests    []JoinRequest `json:"requests"`
}

// Invitation is the durable record of one invite, stored by both the
// inviter and the invitee (each node's own copy, converged through the
// self-addressed rumor copy). Sig is the inviter's signature over
// canonicalInviteString — the proof the invitation is genuine, verified
// again before any state change.
type Invitation struct {
	InviteID   string `json:"inviteId"`
	CircleID   string `json:"circleId"`
	CircleName string `json:"circleName"`
	Visibility string `json:"visibility"`
	Inviter    string `json:"inviter"`
	Invitee    string `json:"invitee"`
	Role       string `json:"role"`
	Status     string `json:"status"`
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
	ResponseAt int64  `json:"responseAt,omitempty"`
	Rev        int64  `json:"rev"`
	Sig        string `json:"sig"`
}

// JoinRequest is the durable record of one membership request, stored
// by the requester and every manager the request was sealed to. Sig is
// the requester's signature over canonicalRequestString.
type JoinRequest struct {
	RequestID  string `json:"requestId"`
	CircleID   string `json:"circleId"`
	CircleName string `json:"circleName"`
	Requester  string `json:"requester"`
	Role       string `json:"role"`
	Message    string `json:"message"`
	Status     string `json:"status"`
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
	ResponseAt int64  `json:"responseAt,omitempty"`
	Reviewer   string `json:"reviewer,omitempty"`
	Rev        int64  `json:"rev"`
	Sig        string `json:"sig"`
}

// inviteResponse is the invitee's signed answer inside a kind-21017
// rumor: which invitation, and whether they accept.
type inviteResponse struct {
	InviteID   string `json:"inviteId"`
	CircleID   string `json:"circleId"`
	Inviter    string `json:"inviter"`
	Invitee    string `json:"invitee"`
	Role       string `json:"role"`
	Accept     bool   `json:"accept"`
	ResponseAt int64  `json:"responseAt"`
	Sig        string `json:"sig"`
}

// requestReview is the manager's signed answer inside a kind-21018
// rumor: which request, and whether it is approved (with which role).
type requestReview struct {
	RequestID  string `json:"requestId"`
	CircleID   string `json:"circleId"`
	Requester  string `json:"requester"`
	Reviewer   string `json:"reviewer"`
	Role       string `json:"role"`
	Accept     bool   `json:"accept"`
	ResponseAt int64  `json:"responseAt"`
	Sig        string `json:"sig"`
}

// membershipRumorPayload is the JSON inside a kind-21017/21018 rumor.
// Type routes the four shapes; exactly one pointer is set.
type membershipRumorPayload struct {
	Type       string          `json:"type"`
	Invitation *Invitation     `json:"invitation,omitempty"`
	Response   *inviteResponse `json:"response,omitempty"`
	Request    *JoinRequest    `json:"request,omitempty"`
	Review     *requestReview  `json:"review,omitempty"`
}

// canonicalInviteString is the byte string the inviter's signature
// covers: identity fields only, never status or revision — a status
// update must not invalidate the original signature that gets
// re-verified at every state change.
func canonicalInviteString(inv Invitation) string {
	return strings.Join([]string{
		"circle-invite", inv.InviteID, inv.CircleID, inv.CircleName,
		inv.Visibility, inv.Inviter, inv.Invitee, inv.Role,
		fmt.Sprintf("%d", inv.CreatedAt),
	}, "\x1f")
}

// canonicalInviteResponseString is the byte string the invitee's
// response signature covers.
func canonicalInviteResponseString(r inviteResponse) string {
	return strings.Join([]string{
		"circle-invite-response", r.InviteID, r.CircleID, r.Inviter, r.Invitee,
		r.Role, fmt.Sprintf("%t", r.Accept), fmt.Sprintf("%d", r.ResponseAt),
	}, "\x1f")
}

// canonicalRequestString is the byte string the requester's signature
// covers (message included: it is part of what the manager approves).
func canonicalRequestString(r JoinRequest) string {
	return strings.Join([]string{
		"circle-request", r.RequestID, r.CircleID, r.CircleName,
		r.Requester, r.Role, r.Message, fmt.Sprintf("%d", r.CreatedAt),
	}, "\x1f")
}

// canonicalReviewString is the byte string the reviewing manager's
// signature covers.
func canonicalReviewString(r requestReview) string {
	return strings.Join([]string{
		"circle-request-review", r.RequestID, r.CircleID, r.Requester,
		r.Reviewer, r.Role, fmt.Sprintf("%t", r.Accept), fmt.Sprintf("%d", r.ResponseAt),
	}, "\x1f")
}

func validMembershipID(id string) error {
	if id == "" || len(id) > maxMembershipID {
		return fmt.Errorf("circle: membership id %q is out of bounds", id)
	}
	if _, err := hex.DecodeString(id); err != nil {
		return fmt.Errorf("circle: membership id %q is not hex", id)
	}
	return nil
}

// --- handlers ---

// handleInvite records one manager-initiated invitation and seals it to
// the invitee (plus the self copy for the inviter's other devices).
// The invitation carries no roster and no key: it is a signed offer
// only.
func (c *Circle) handleInvite(ctx context.Context, req InviteRequest) (Invitation, error) {
	if err := validMembershipID(req.CircleID); err != nil {
		return Invitation{}, fmt.Errorf("circle: invite: %w", err)
	}
	if err := validatePubkey(req.Pubkey); err != nil {
		return Invitation{}, fmt.Errorf("circle: invite: %w", err)
	}
	if !validRole(req.Role) {
		return Invitation{}, fmt.Errorf("circle: invite: role %q is not a valid role", req.Role)
	}
	doc, _, err := c.loadRoster(ctx, req.CircleID)
	if err != nil {
		return Invitation{}, fmt.Errorf("circle: invite: %w", err)
	}
	if !isManager(doc.Members, c.self) {
		return Invitation{}, fmt.Errorf("circle: invite: only managers may invite")
	}
	if hasMember(doc.Members, req.Pubkey) {
		return Invitation{}, fmt.Errorf("circle: invite: %s is already a member", req.Pubkey)
	}
	return c.deliverInvitation(ctx, doc, req.Pubkey, req.Role)
}

// inviteAfterCreate issues the invitations attached to circle creation.
// The creator is the founder and a manager by construction, so no
// authority re-check; membership is not checked either — the parent's
// create flow decides what the genesis roster holds, and an acceptance
// for an already-present pubkey folds into the idempotent
// already-a-member path instead of a second add.
func (c *Circle) inviteAfterCreate(ctx context.Context, doc RosterDoc, invites []MemberGrant) error {
	for _, grant := range invites {
		if grant.Pubkey == c.self {
			continue
		}
		if err := validatePubkey(grant.Pubkey); err != nil {
			return fmt.Errorf("circle: create invite: %w", err)
		}
		if !validRole(grant.Role) {
			return fmt.Errorf("circle: create invite: role %q is not a valid role", grant.Role)
		}
		if _, err := c.deliverInvitation(ctx, doc, grant.Pubkey, grant.Role); err != nil {
			return err
		}
	}
	return nil
}

// deliverInvitation builds, signs, stores, and seals one invitation.
func (c *Circle) deliverInvitation(ctx context.Context, doc RosterDoc, invitee, role string) (Invitation, error) {
	now := c.now().Unix()
	inviteID, err := randomHex(16)
	if err != nil {
		return Invitation{}, err
	}
	inv := Invitation{
		InviteID:   inviteID,
		CircleID:   doc.CircleID,
		CircleName: doc.Name,
		Visibility: doc.Visibility,
		Inviter:    c.self,
		Invitee:    invitee,
		Role:       role,
		Status:     membershipPending,
		CreatedAt:  now,
		UpdatedAt:  now,
		Rev:        1,
	}
	inv.Sig, err = signBytes(c.signer, canonicalInviteString(inv))
	if err != nil {
		return Invitation{}, err
	}
	if err := c.putInvite(ctx, inv); err != nil {
		return Invitation{}, err
	}
	if err := c.sealMembershipRumor(ctx, KindInviteRumor, doc.CircleID, membershipRumorPayload{Type: rumorInvite, Invitation: &inv}, invitee); err != nil {
		return Invitation{}, err
	}
	if err := c.sealMembershipRumor(ctx, KindInviteRumor, doc.CircleID, membershipRumorPayload{Type: rumorInvite, Invitation: &inv}, c.self); err != nil {
		return Invitation{}, err
	}
	return inv, nil
}

// handleRespondInvitation is the invitee's accept/decline. Both
// directions require the invitee and a pending (or accepted — a
// re-sent acceptance is the loss-recovery path) invitation; the
// stored invitation's original signature is re-verified before any
// state change. Decline never touches the roster and never sends keys.
func (c *Circle) handleRespondInvitation(ctx context.Context, req InvitationResponseRequest) (Invitation, error) {
	if err := validMembershipID(req.InviteID); err != nil {
		return Invitation{}, fmt.Errorf("circle: respond: %w", err)
	}
	inv, err := c.getInvite(ctx, req.InviteID)
	if err != nil {
		return Invitation{}, fmt.Errorf("circle: respond: %w", err)
	}
	if inv.Invitee != c.self {
		return Invitation{}, fmt.Errorf("circle: respond: only the invitee may respond")
	}
	if err := verifySchnorrHex(inv.Inviter, canonicalInviteString(inv), inv.Sig); err != nil {
		return Invitation{}, fmt.Errorf("circle: respond: invitation signature: %w", err)
	}
	if inv.Status != membershipPending && inv.Status != membershipAccepted {
		return Invitation{}, fmt.Errorf("circle: respond: invitation is %s", inv.Status)
	}

	status := membershipDeclined
	if req.Accept {
		status = membershipAccepted
	}
	now := c.now().Unix()
	inv.Status = status
	inv.ResponseAt = now
	inv.UpdatedAt = now
	inv.Rev++
	if err := c.putInvite(ctx, inv); err != nil {
		return Invitation{}, err
	}
	resp := inviteResponse{
		InviteID:   inv.InviteID,
		CircleID:   inv.CircleID,
		Inviter:    inv.Inviter,
		Invitee:    inv.Invitee,
		Role:       inv.Role,
		Accept:     req.Accept,
		ResponseAt: now,
	}
	resp.Sig, err = signBytes(c.signer, canonicalInviteResponseString(resp))
	if err != nil {
		return Invitation{}, err
	}
	if err := c.sealMembershipRumor(ctx, KindInviteRumor, inv.CircleID, membershipRumorPayload{Type: rumorInviteResponse, Response: &resp}, inv.Inviter); err != nil {
		return Invitation{}, err
	}
	if err := c.sealMembershipRumor(ctx, KindInviteRumor, inv.CircleID, membershipRumorPayload{Type: rumorInviteResponse, Response: &resp}, c.self); err != nil {
		return Invitation{}, err
	}
	return inv, nil
}

// handleRequestMembership records a non-member's join request and seals
// it to every manager plus self. The requester must already hold the
// circle's roster locally: a public circle anyone may know, a private
// circle only someone who was told about it — a bare circle ID leaked
// to a stranger is not enough, because the stranger has no roster
// document and therefore no manager list to seal to.
func (c *Circle) handleRequestMembership(ctx context.Context, req MembershipRequest) (JoinRequest, error) {
	if err := validMembershipID(req.CircleID); err != nil {
		return JoinRequest{}, fmt.Errorf("circle: request: %w", err)
	}
	message := req.Message
	if len(message) > maxRequestMessage {
		return JoinRequest{}, fmt.Errorf("circle: request: message exceeds %d chars", maxRequestMessage)
	}
	role := req.Role
	if role == "" {
		role = roleWriter
	}
	if !validRole(role) {
		return JoinRequest{}, fmt.Errorf("circle: request: role %q is not a valid role", role)
	}
	doc, _, err := c.loadRoster(ctx, req.CircleID)
	if err != nil {
		return JoinRequest{}, fmt.Errorf("circle: request: unknown circle: %w", err)
	}
	if hasMember(doc.Members, c.self) {
		return JoinRequest{}, fmt.Errorf("circle: request: already a member")
	}
	now := c.now().Unix()
	requestID, err := randomHex(16)
	if err != nil {
		return JoinRequest{}, err
	}
	jr := JoinRequest{
		RequestID:  requestID,
		CircleID:   doc.CircleID,
		CircleName: doc.Name,
		Requester:  c.self,
		Role:       role,
		Message:    message,
		Status:     membershipPending,
		CreatedAt:  now,
		UpdatedAt:  now,
		Rev:        1,
	}
	jr.Sig, err = signBytes(c.signer, canonicalRequestString(jr))
	if err != nil {
		return JoinRequest{}, err
	}
	if err := c.putRequest(ctx, jr); err != nil {
		return JoinRequest{}, err
	}
	payload := membershipRumorPayload{Type: rumorMembershipReq, Request: &jr}
	for _, m := range doc.Members {
		if !isManager(doc.Members, m.Pubkey) {
			continue
		}
		if err := c.sealMembershipRumor(ctx, KindMembershipRequestRumor, doc.CircleID, payload, m.Pubkey); err != nil {
			return JoinRequest{}, err
		}
	}
	// Self copy: the requester's other devices converge on the request.
	if err := c.sealMembershipRumor(ctx, KindMembershipRequestRumor, doc.CircleID, payload, c.self); err != nil {
		return JoinRequest{}, err
	}
	return jr, nil
}

// handleReviewMembershipRequest is the manager's approve/decline. Only
// a manager of the circle may review, the stored request's original
// signature is re-verified first, and approval calls the roster add
// with the requested (or overridden) role — consent-based, because the
// requester initiated. Decline records the status and notifies the
// requester; it never mutates the roster.
func (c *Circle) handleReviewMembershipRequest(ctx context.Context, req ReviewMembershipRequest) (JoinRequest, error) {
	if err := validMembershipID(req.RequestID); err != nil {
		return JoinRequest{}, fmt.Errorf("circle: review: %w", err)
	}
	jr, err := c.getRequest(ctx, req.RequestID)
	if err != nil {
		return JoinRequest{}, fmt.Errorf("circle: review: %w", err)
	}
	doc, _, err := c.loadRoster(ctx, jr.CircleID)
	if err != nil {
		return JoinRequest{}, fmt.Errorf("circle: review: %w", err)
	}
	if !isManager(doc.Members, c.self) {
		return JoinRequest{}, fmt.Errorf("circle: review: only managers may review requests")
	}
	if err := verifySchnorrHex(jr.Requester, canonicalRequestString(jr), jr.Sig); err != nil {
		return JoinRequest{}, fmt.Errorf("circle: review: request signature: %w", err)
	}
	if jr.Status != membershipPending && jr.Status != membershipAccepted {
		return JoinRequest{}, fmt.Errorf("circle: review: request is %s", jr.Status)
	}

	role := jr.Role
	if req.Role != "" {
		if !validRole(req.Role) {
			return JoinRequest{}, fmt.Errorf("circle: review: role %q is not a valid role", req.Role)
		}
		role = req.Role
	}
	now := c.now().Unix()
	if req.Accept {
		if hasMember(doc.Members, jr.Requester) {
			// Idempotent approval: the member already landed (a resent
			// review, or another manager got there first).
			jr.Status = membershipCompleted
		} else {
			if _, err := c.mutate(ctx, jr.CircleID, "add", jr.Requester, role); err != nil {
				return JoinRequest{}, fmt.Errorf("circle: review: approve: %w", err)
			}
			jr.Status = membershipCompleted
		}
	} else {
		jr.Status = membershipDeclined
	}
	jr.Role = role
	jr.Reviewer = c.self
	jr.ResponseAt = now
	jr.UpdatedAt = now
	jr.Rev++
	if err := c.putRequest(ctx, jr); err != nil {
		return JoinRequest{}, err
	}
	review := requestReview{
		RequestID:  jr.RequestID,
		CircleID:   jr.CircleID,
		Requester:  jr.Requester,
		Reviewer:   c.self,
		Role:       role,
		Accept:     req.Accept,
		ResponseAt: now,
	}
	review.Sig, err = signBytes(c.signer, canonicalReviewString(review))
	if err != nil {
		return JoinRequest{}, err
	}
	recipients := map[string]struct{}{jr.Requester: {}}
	for _, member := range doc.Members {
		if isManager(doc.Members, member.Pubkey) {
			recipients[member.Pubkey] = struct{}{}
		}
	}
	for recipient := range recipients {
		if err := c.sealMembershipRumor(ctx, KindMembershipRequestRumor, jr.CircleID, membershipRumorPayload{Type: rumorRequestReview, Review: &review}, recipient); err != nil {
			return JoinRequest{}, err
		}
	}
	return jr, nil
}

// handleMembershipState returns this node's invitations and requests —
// only documents involving self — after reconciling completion against
// the current rosters: roster delivery for an accepted invitation or
// approved request is the parent core's job, so the flow marks its own
// records completed when the roster shows the person is now a member.
func (c *Circle) handleMembershipState(ctx context.Context, _ MembershipStateRequest) (MembershipStateResponse, error) {
	resp := MembershipStateResponse{Invitations: []Invitation{}, Requests: []JoinRequest{}}
	if c.docs == nil {
		return resp, fmt.Errorf("circle: no document store configured")
	}

	inviteDocs, err := c.docs.List(ctx, InviteNamespace)
	if err != nil {
		return resp, err
	}
	for _, d := range inviteDocs {
		inv, err := decodeInvite(d.Body)
		if err != nil {
			c.warn("circle: corrupt invitation document", "err", err)
			continue
		}
		if inv.Inviter != c.self && inv.Invitee != c.self {
			continue
		}
		inv, err = c.reconcileInvitation(ctx, inv)
		if err != nil {
			c.warn("circle: invitation reconciliation failed", "invite", inv.InviteID, "err", err)
		}
		resp.Invitations = append(resp.Invitations, inv)
	}
	sort.Slice(resp.Invitations, func(i, j int) bool { return resp.Invitations[i].CreatedAt > resp.Invitations[j].CreatedAt })

	requestDocs, err := c.docs.List(ctx, RequestNamespace)
	if err != nil {
		return resp, err
	}
	for _, d := range requestDocs {
		jr, err := decodeRequest(d.Body)
		if err != nil {
			c.warn("circle: corrupt request document", "err", err)
			continue
		}
		if jr.Requester != c.self {
			// Managers see the requests sealed to them; everyone else's
			// requests are not this node's business.
			members, ok := c.rosterMembers(ctx, jr.CircleID)
			if !ok || !isManager(members, c.self) {
				continue
			}
		}
		jr, err = c.reconcileRequest(ctx, jr)
		if err != nil {
			c.warn("circle: request reconciliation failed", "request", jr.RequestID, "err", err)
		}
		resp.Requests = append(resp.Requests, jr)
	}
	sort.Slice(resp.Requests, func(i, j int) bool { return resp.Requests[i].CreatedAt > resp.Requests[j].CreatedAt })
	return resp, nil
}

// reconcileInvitation marks an invitation completed when the roster
// shows the invitee is now a member (self as invitee: I joined; self
// as inviter: my invitee joined).
func (c *Circle) reconcileInvitation(ctx context.Context, inv Invitation) (Invitation, error) {
	if inv.Status == membershipCompleted || inv.Status == membershipDeclined {
		return inv, nil
	}
	members, ok := c.rosterMembers(ctx, inv.CircleID)
	if !ok {
		return inv, nil
	}
	done := (inv.Invitee == c.self || inv.Inviter == c.self) && hasMember(members, inv.Invitee)
	if !done {
		return inv, nil
	}
	now := c.now().Unix()
	inv.Status = membershipCompleted
	inv.ResponseAt = orAt(inv.ResponseAt, now)
	inv.UpdatedAt = now
	inv.Rev++
	if err := c.putInvite(ctx, inv); err != nil {
		return Invitation{}, err
	}
	return inv, nil
}

// reconcileRequest marks a request completed when the roster shows the
// requester is now a member.
func (c *Circle) reconcileRequest(ctx context.Context, jr JoinRequest) (JoinRequest, error) {
	if jr.Status == membershipCompleted || jr.Status == membershipDeclined {
		return jr, nil
	}
	members, ok := c.rosterMembers(ctx, jr.CircleID)
	if !ok {
		return jr, nil
	}
	if !hasMember(members, jr.Requester) {
		return jr, nil
	}
	now := c.now().Unix()
	jr.Status = membershipCompleted
	jr.ResponseAt = orAt(jr.ResponseAt, now)
	jr.UpdatedAt = now
	jr.Rev++
	if err := c.putRequest(ctx, jr); err != nil {
		return JoinRequest{}, err
	}
	return jr, nil
}

func orAt(at, now int64) int64 {
	if at != 0 {
		return at
	}
	return now
}

// rosterMembers loads the local roster's member list; ok=false when the
// circle is unknown to this node (reconciliation then skips quietly).
func (c *Circle) rosterMembers(ctx context.Context, circleID string) ([]RosterMember, bool) {
	doc, _, err := c.loadRoster(ctx, circleID)
	if err != nil {
		return nil, false
	}
	return doc.Members, true
}

// CurrentMember reports current-epoch membership for sharing policy. Unknown
// circles and stale/unreadable rosters fail closed; no key material is exposed.
func (c *Circle) CurrentMember(ctx context.Context, circleID, pubkey string) (bool, error) {
	doc, _, err := c.loadRoster(ctx, circleID)
	if err != nil {
		return false, err
	}
	return hasMember(doc.Members, pubkey), nil
}

// --- ingest ---

// ingestMembershipRumor folds one kind-21017/21018 rumor: invitation,
// invitation response, membership request, or request review. It
// returns handled=true for rumor kinds this file owns so the
// subscription dispatcher can distinguish "not mine" from "processed".
func (c *Circle) ingestMembershipRumor(ctx context.Context, rumor nostr.Event) (bool, error) {
	if rumor.Kind != KindInviteRumor && rumor.Kind != KindMembershipRequestRumor {
		return false, nil
	}
	var payload membershipRumorPayload
	if err := json.Unmarshal([]byte(rumor.Content), &payload); err != nil {
		return true, fmt.Errorf("circle: membership rumor: corrupt: %w", err)
	}
	switch payload.Type {
	case rumorInvite:
		return true, c.ingestInvitation(ctx, rumor, payload.Invitation)
	case rumorInviteResponse:
		return true, c.ingestInviteResponse(ctx, rumor, payload.Response)
	case rumorMembershipReq:
		return true, c.ingestJoinRequest(ctx, rumor, payload.Request)
	case rumorRequestReview:
		return true, c.ingestRequestReview(ctx, rumor, payload.Review)
	default:
		return true, fmt.Errorf("circle: membership rumor: unknown type %q", payload.Type)
	}
}

// ingestInvitation stores an invitation addressed to self (invitee) or
// self's own earlier invitation (the inviter's self copy, converging
// the inviter's other devices). The inviter's signature over the
// canonical string and the sender's identity are both verified before
// anything is stored.
func (c *Circle) ingestInvitation(ctx context.Context, rumor nostr.Event, inv *Invitation) error {
	if inv == nil {
		return fmt.Errorf("circle: invite rumor: no invitation")
	}
	if rumor.PubKey != inv.Inviter {
		return fmt.Errorf("circle: invite rumor: sender %s is not the inviter", rumor.PubKey)
	}
	if err := c.validateInvitation(inv); err != nil {
		return err
	}
	if err := verifySchnorrHex(inv.Inviter, canonicalInviteString(*inv), inv.Sig); err != nil {
		return fmt.Errorf("circle: invite rumor: %w", err)
	}
	if inv.Invitee != c.self && inv.Inviter != c.self {
		return nil // not ours: addressed elsewhere, drop quietly
	}
	return c.mergeInvite(ctx, *inv)
}

// ingestInviteResponse applies the invitee's signed response on the
// inviter: verify the response signature and the stored invitation's
// original signature, then — on acceptance — run the preauthorized
// roster add (which delivers the roster and the new epoch's key through
// the parent core) and mark the invitation completed. Idempotent: a
// re-sent response after completion verifies and returns without a
// second mutation.
func (c *Circle) ingestInviteResponse(ctx context.Context, rumor nostr.Event, resp *inviteResponse) error {
	if resp == nil {
		return fmt.Errorf("circle: invite response rumor: no response")
	}
	if rumor.PubKey != resp.Invitee {
		return fmt.Errorf("circle: invite response rumor: sender %s is not the invitee", rumor.PubKey)
	}
	if err := validMembershipID(resp.InviteID); err != nil {
		return err
	}
	if err := validatePubkey(resp.Invitee); err != nil {
		return err
	}
	if err := verifySchnorrHex(resp.Invitee, canonicalInviteResponseString(*resp), resp.Sig); err != nil {
		return fmt.Errorf("circle: invite response rumor: %w", err)
	}
	inv, err := c.getInvite(ctx, resp.InviteID)
	if err != nil {
		return fmt.Errorf("circle: invite response rumor: %w", err)
	}
	if inv.Inviter != c.self {
		if inv.Invitee != c.self {
			return nil
		}
		inv.ResponseAt = resp.ResponseAt
		inv.UpdatedAt = c.now().Unix()
		if resp.Accept {
			inv.Status = membershipAccepted
		} else {
			inv.Status = membershipDeclined
		}
		inv.Rev++
		return c.putInvite(ctx, inv)
	}
	if inv.Invitee != resp.Invitee || inv.CircleID != resp.CircleID || inv.Role != resp.Role {
		return fmt.Errorf("circle: invite response %s: does not match the stored invitation", resp.InviteID)
	}
	if err := verifySchnorrHex(inv.Inviter, canonicalInviteString(inv), inv.Sig); err != nil {
		return fmt.Errorf("circle: invite response %s: stored invitation: %w", resp.InviteID, err)
	}

	now := c.now().Unix()
	inv.ResponseAt = resp.ResponseAt
	inv.UpdatedAt = now
	if !resp.Accept {
		if inv.Status == membershipCompleted {
			return nil
		}
		inv.Status = membershipDeclined
		inv.Rev++
		return c.putInvite(ctx, inv)
	}

	if inv.Status == membershipCompleted {
		return nil // already landed; the re-send is loss recovery
	}
	inv.Status = membershipAccepted
	inv.Rev++
	if err := c.putInvite(ctx, inv); err != nil {
		return err
	}

	members, ok := c.rosterMembers(ctx, inv.CircleID)
	if ok && hasMember(members, inv.Invitee) {
		// Already on the roster (e.g. genesis membership): fold to
		// completed without a second add.
		inv.Status = membershipCompleted
		return c.putInvite(ctx, inv)
	}
	if _, err := c.mutate(ctx, inv.CircleID, "add", inv.Invitee, inv.Role); err != nil {
		return fmt.Errorf("circle: invite response %s: add: %w", resp.InviteID, err)
	}
	inv.Status = membershipCompleted
	return c.putInvite(ctx, inv)
}

// ingestJoinRequest stores a request sealed to self as a manager (or
// self as the requester's own copy). The requester's signature and the
// sender's identity are verified before storage.
func (c *Circle) ingestJoinRequest(ctx context.Context, rumor nostr.Event, jr *JoinRequest) error {
	if jr == nil {
		return fmt.Errorf("circle: request rumor: no request")
	}
	if rumor.PubKey != jr.Requester {
		return fmt.Errorf("circle: request rumor: sender %s is not the requester", rumor.PubKey)
	}
	if err := c.validateJoinRequest(jr); err != nil {
		return err
	}
	if err := verifySchnorrHex(jr.Requester, canonicalRequestString(*jr), jr.Sig); err != nil {
		return fmt.Errorf("circle: request rumor: %w", err)
	}
	if jr.Requester != c.self {
		doc, _, err := c.loadRoster(ctx, jr.CircleID)
		if err != nil {
			return fmt.Errorf("circle: request rumor: unknown circle: %w", err)
		}
		if !isManager(doc.Members, c.self) {
			return nil // not a manager here: not ours to keep
		}
	}
	return c.mergeRequest(ctx, *jr)
}

// ingestRequestReview applies the manager's signed review on the
// requester: verify the review signature, the stored request's original
// signature, and that the reviewer is a manager on the requester's own
// roster copy — then record the outcome. Approval does not mutate
// anything here: the reviewing manager's side ran the add, and roster
// delivery carries the membership; the request folds to completed when
// the roster shows it.
func (c *Circle) ingestRequestReview(ctx context.Context, rumor nostr.Event, review *requestReview) error {
	if review == nil {
		return fmt.Errorf("circle: request review rumor: no review")
	}
	if rumor.PubKey != review.Reviewer {
		return fmt.Errorf("circle: request review rumor: sender %s is not the reviewer", rumor.PubKey)
	}
	if err := validMembershipID(review.RequestID); err != nil {
		return err
	}
	if err := verifySchnorrHex(review.Reviewer, canonicalReviewString(*review), review.Sig); err != nil {
		return fmt.Errorf("circle: request review rumor: %w", err)
	}
	jr, err := c.getRequest(ctx, review.RequestID)
	if err != nil {
		return fmt.Errorf("circle: request review rumor: %w", err)
	}
	if jr.Requester != c.self {
		doc, _, err := c.loadRoster(ctx, jr.CircleID)
		if err != nil || !isManager(doc.Members, c.self) {
			return nil
		}
	}
	if jr.CircleID != review.CircleID || jr.Requester != review.Requester {
		return fmt.Errorf("circle: request review %s: does not match the stored request", review.RequestID)
	}
	if err := verifySchnorrHex(jr.Requester, canonicalRequestString(jr), jr.Sig); err != nil {
		return fmt.Errorf("circle: request review %s: stored request: %w", review.RequestID, err)
	}
	doc, _, err := c.loadRoster(ctx, jr.CircleID)
	if err != nil {
		return fmt.Errorf("circle: request review %s: %w", review.RequestID, err)
	}
	if !isManager(doc.Members, review.Reviewer) {
		return fmt.Errorf("circle: request review %s: %s is not a manager", review.RequestID, review.Reviewer)
	}

	now := c.now().Unix()
	jr.Reviewer = review.Reviewer
	jr.ResponseAt = review.ResponseAt
	jr.UpdatedAt = now
	if review.Accept {
		jr.Status = membershipAccepted
		if hasMember(doc.Members, jr.Requester) {
			jr.Status = membershipCompleted
		}
	} else {
		if jr.Status == membershipCompleted {
			return nil
		}
		jr.Status = membershipDeclined
	}
	jr.Rev++
	return c.putRequest(ctx, jr)
}

// --- validation ---

func (c *Circle) validateInvitation(inv *Invitation) error {
	if inv == nil {
		return fmt.Errorf("circle: invitation: nil")
	}
	for _, id := range []string{inv.InviteID, inv.CircleID} {
		if err := validMembershipID(id); err != nil {
			return err
		}
	}
	if err := validatePubkey(inv.Inviter); err != nil {
		return err
	}
	if err := validatePubkey(inv.Invitee); err != nil {
		return err
	}
	if !validRole(inv.Role) {
		return fmt.Errorf("circle: invitation: role %q is not a valid role", inv.Role)
	}
	if len(inv.CircleName) > MaxNameLen {
		return fmt.Errorf("circle: invitation: name exceeds the %d-char cap", MaxNameLen)
	}
	return nil
}

func (c *Circle) validateJoinRequest(jr *JoinRequest) error {
	if jr == nil {
		return fmt.Errorf("circle: request: nil")
	}
	for _, id := range []string{jr.RequestID, jr.CircleID} {
		if err := validMembershipID(id); err != nil {
			return err
		}
	}
	if err := validatePubkey(jr.Requester); err != nil {
		return err
	}
	if !validRole(jr.Role) {
		return fmt.Errorf("circle: request: role %q is not a valid role", jr.Role)
	}
	if len(jr.Message) > maxRequestMessage {
		return fmt.Errorf("circle: request: message exceeds %d chars", maxRequestMessage)
	}
	if len(jr.CircleName) > MaxNameLen {
		return fmt.Errorf("circle: request: name exceeds the %d-char cap", MaxNameLen)
	}
	return nil
}

// --- storage ---

func decodeInvite(body string) (Invitation, error) {
	var inv Invitation
	if err := json.Unmarshal([]byte(body), &inv); err != nil {
		return Invitation{}, fmt.Errorf("circle: invitation document corrupt: %w", err)
	}
	return inv, nil
}

func decodeRequest(body string) (JoinRequest, error) {
	var jr JoinRequest
	if err := json.Unmarshal([]byte(body), &jr); err != nil {
		return JoinRequest{}, fmt.Errorf("circle: request document corrupt: %w", err)
	}
	return jr, nil
}

func (c *Circle) putInvite(ctx context.Context, inv Invitation) error {
	if c.docs == nil {
		return fmt.Errorf("circle: no document store configured")
	}
	body, err := json.Marshal(inv)
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{
		Namespace: InviteNamespace,
		ID:        inv.InviteID,
		Body:      string(body),
		Revision:  inv.Rev,
	})
}

func (c *Circle) putRequest(ctx context.Context, jr JoinRequest) error {
	if c.docs == nil {
		return fmt.Errorf("circle: no document store configured")
	}
	body, err := json.Marshal(jr)
	if err != nil {
		return err
	}
	return c.docs.Put(ctx, repository.Document{
		Namespace: RequestNamespace,
		ID:        jr.RequestID,
		Body:      string(body),
		Revision:  jr.Rev,
	})
}

func (c *Circle) getInvite(ctx context.Context, inviteID string) (Invitation, error) {
	if c.docs == nil {
		return Invitation{}, fmt.Errorf("circle: no document store configured")
	}
	d, err := c.docs.Get(ctx, InviteNamespace, inviteID)
	if err != nil {
		return Invitation{}, err
	}
	return decodeInvite(d.Body)
}

func (c *Circle) getRequest(ctx context.Context, requestID string) (JoinRequest, error) {
	if c.docs == nil {
		return JoinRequest{}, fmt.Errorf("circle: no document store configured")
	}
	d, err := c.docs.Get(ctx, RequestNamespace, requestID)
	if err != nil {
		return JoinRequest{}, err
	}
	return decodeRequest(d.Body)
}

// mergeInvite stores an inbound invitation copy when it is at least as
// fresh as the local one — both sides' devices converge on the same
// record, latest write wins on UpdatedAt.
func (c *Circle) mergeInvite(ctx context.Context, inv Invitation) error {
	local, err := c.getInvite(ctx, inv.InviteID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	if err == nil && local.UpdatedAt > inv.UpdatedAt {
		return nil
	}
	return c.putInvite(ctx, inv)
}

// mergeRequest is mergeInvite for join requests.
func (c *Circle) mergeRequest(ctx context.Context, jr JoinRequest) error {
	local, err := c.getRequest(ctx, jr.RequestID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	if err == nil && local.UpdatedAt > jr.UpdatedAt {
		return nil
	}
	return c.putRequest(ctx, jr)
}

// sealMembershipRumor seals one membership-flow payload to one
// recipient (including the self copy for own-device convergence).
func (c *Circle) sealMembershipRumor(ctx context.Context, kind int, circleID string, payload membershipRumorPayload, recipient string) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return c.sealRumor(ctx, recipient, kind, circleID, body)
}
