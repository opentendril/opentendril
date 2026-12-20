package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Fruit dispositions, visibility states, and inventory filter values are closed
// domain enums. Git review state remains independent of both fields.
const (
	FruitDispositionUnreviewed = "unreviewed"
	FruitDispositionKeep       = "keep"
	FruitDispositionArchive    = "archive"

	FruitVisibilityActive   = "active"
	FruitVisibilityArchived = "archived"

	fruitIDPrefix  = "fruit-"
	fruitIDHexSize = 64
	fruitIDLength  = len(fruitIDPrefix) + fruitIDHexSize
)

var (
	ErrFruitDispositionNotWired     = errors.New("Fruit disposition persistence is not wired")
	ErrFruitDispositionBotanistOnly = errors.New("Fruit disposition mutation is Botanist-only")
	ErrFruitInvalidIdentity         = errors.New("invalid Fruit identity")
	ErrFruitInvalidDisposition      = errors.New("invalid Fruit disposition")
	ErrFruitConfirmationRequired    = errors.New("explicit Fruit disposition confirmation is required")
	ErrFruitUnknownAckRequired      = errors.New("explicit acknowledgement is required to archive Fruit with unknown Git review state")
	ErrFruitNotFound                = errors.New("Fruit claim not found")
	ErrFruitConfirmationStale       = errors.New("Fruit evidence or disposition changed; inspect again before confirming")
	ErrFruitDispositionConflict     = errors.New("Fruit disposition identity conflict")
)

type botanistActorKey struct{}

// WithBotanistActor binds an authenticated Botanist actor identifier onto the
// trusted request context. Empty values are ignored so no actor identity is
// invented when authentication proves only a shared bearer secret.
func WithBotanistActor(ctx context.Context, actor string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	trimmed := strings.TrimSpace(actor)
	if trimmed == "" {
		return ctx
	}
	return context.WithValue(ctx, botanistActorKey{}, trimmed)
}

// BotanistActorFromContext returns the trusted authenticated Botanist actor, or
// "" when none was established by the authentication boundary.
func BotanistActorFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	actor, _ := ctx.Value(botanistActorKey{}).(string)
	return actor
}

// FruitClaimIdentity captures the exact persisted claim fields that identify
// one Fruit claim. Values are never normalized or reconstructed.
type FruitClaimIdentity struct {
	ProducerKind     string `json:"producerKind"`
	ProducerIdentity string `json:"producerIdentity"`
	Repository       string `json:"repository"`
	Branch           string `json:"branch"`
	Commit           string `json:"commit"`
}

// Identity returns the exact persisted claim identity without normalizing or
// filling missing fields.
func (c FruitClaim) Identity() FruitClaimIdentity {
	return FruitClaimIdentity{
		ProducerKind:     c.ProducerKind,
		ProducerIdentity: c.ProducerIdentity,
		Repository:       c.Repository,
		Branch:           c.Branch,
		Commit:           c.Commit,
	}
}

// DeriveFruitID computes a stable, opaque identifier from the exact persisted
// claim identity using length-prefixed framing over raw byte strings.
func DeriveFruitID(identity FruitClaimIdentity) string {
	h := sha256.New()
	for _, part := range []string{
		"opentendril-fruit-v1",
		identity.ProducerKind,
		identity.ProducerIdentity,
		identity.Repository,
		identity.Branch,
		identity.Commit,
	} {
		fmt.Fprintf(h, "%d:%s;", len(part), part)
	}
	return fruitIDPrefix + hex.EncodeToString(h.Sum(nil))
}

// ValidateExactFruitID checks that fruitID is an exact opaque Fruit identifier
// without trimming or normalizing input.
func ValidateExactFruitID(fruitID string) error {
	if len(fruitID) != fruitIDLength || !strings.HasPrefix(fruitID, fruitIDPrefix) {
		return fmt.Errorf("%w: exact opaque Fruit ID is required", ErrFruitInvalidIdentity)
	}
	for i := len(fruitIDPrefix); i < len(fruitID); i++ {
		c := fruitID[i]
		isDigit := c >= '0' && c <= '9'
		isLowerHex := c >= 'a' && c <= 'f'
		if !isDigit && !isLowerHex {
			return fmt.Errorf("%w: exact opaque Fruit ID is required", ErrFruitInvalidIdentity)
		}
	}
	return nil
}

// FruitDisposition is one immutable append-only Botanist disposition event
// persisted against an exact Fruit claim.
type FruitDisposition struct {
	EventID                       int64              `json:"eventId"`
	FruitID                       string             `json:"fruitId"`
	PreviousEventID               int64              `json:"previousEventId"`
	Identity                      FruitClaimIdentity `json:"identity"`
	Disposition                   string             `json:"disposition"`
	Visibility                    string             `json:"visibility"`
	RecordedAt                    time.Time          `json:"recordedAt"`
	Actor                         string             `json:"actor,omitempty"`
	AcknowledgeGitStateUnverified bool               `json:"acknowledgeGitStateUnverified"`
	ObservedReviewState           string             `json:"observedReviewState"`
	ObservedUnknownReason         string             `json:"observedUnknownReason,omitempty"`
	ObservedPullRequest           int                `json:"observedPullRequest,omitempty"`
	ObservedAt                    time.Time          `json:"observedAt"`
}

// FruitDispositionExpected carries the exact target identity, Git review
// evidence, and disposition state confirmed by the Botanist.
type FruitDispositionExpected struct {
	ProducerKind     string `json:"producerKind"`
	ProducerIdentity string `json:"producerIdentity"`
	Repository       string `json:"repository"`
	Branch           string `json:"branch"`
	Commit           string `json:"commit"`
	ReviewState      string `json:"reviewState"`
	UnknownReason    string `json:"unknownReason,omitempty"`
	PullRequest      int    `json:"pullRequest,omitempty"`
	Disposition      string `json:"disposition"`
	Visibility       string `json:"visibility"`
	LastEventID      int64  `json:"lastEventId"`
}

// Identity returns the exact confirmed claim identity.
func (e FruitDispositionExpected) Identity() FruitClaimIdentity {
	return FruitClaimIdentity{
		ProducerKind:     e.ProducerKind,
		ProducerIdentity: e.ProducerIdentity,
		Repository:       e.Repository,
		Branch:           e.Branch,
		Commit:           e.Commit,
	}
}

// FruitDispositionInput requests a confirmed disposition transition for one
// exact Fruit claim. Actor identity is never accepted from input.
type FruitDispositionInput struct {
	FruitID                       string                   `json:"-"`
	Disposition                   string                   `json:"disposition"`
	Confirm                       bool                     `json:"confirm"`
	AcknowledgeGitStateUnverified bool                     `json:"acknowledgeGitStateUnverified"`
	Expected                      FruitDispositionExpected `json:"expected"`
}

// FruitDispositionWrite carries the Core-validated append-only disposition
// event and optimistic concurrency expectations into HistoryDB.
type FruitDispositionWrite struct {
	FruitID                       string
	Claim                         FruitClaim
	Disposition                   string
	Visibility                    string
	Actor                         string
	AcknowledgeGitStateUnverified bool
	ObservedReviewState           string
	ObservedUnknownReason         string
	ObservedPullRequest           int
	ObservedAt                    time.Time
	RecordedAt                    time.Time
	ExpectedLastEventID           int64
	ExpectedDisposition           string
	ExpectedVisibility            string
}

// FruitDispositionStoreResult reports the persisted event and whether a new
// append-only event row was inserted.
type FruitDispositionStoreResult struct {
	Event   FruitDisposition
	Changed bool
}

// FruitDispositionStore is the transport-free persistence port owned by
// HistoryDB.
type FruitDispositionStore struct {
	ListLatest func(ctx context.Context) (map[string]FruitDisposition, error)
	Record     func(ctx context.Context, write FruitDispositionWrite) (FruitDispositionStoreResult, error)
}

// FruitDispositionResult is returned after a confirmed disposition request.
type FruitDispositionResult struct {
	Item    FruitInventoryItem `json:"item"`
	Event   FruitDisposition   `json:"event"`
	Changed bool               `json:"changed"`
}

// WithFruitDispositionStore wires the append-only Fruit disposition store.
func (s *Service) WithFruitDispositionStore(store FruitDispositionStore) *Service {
	if s != nil {
		s.fruitDisposition = store
	}
	return s
}

func visibilityForDisposition(disposition string) (string, bool) {
	switch disposition {
	case FruitDispositionUnreviewed, FruitDispositionKeep:
		return FruitVisibilityActive, true
	case FruitDispositionArchive:
		return FruitVisibilityArchived, true
	default:
		return "", false
	}
}

func validFruitReviewState(state string) bool {
	switch state {
	case FruitReviewOutstanding, FruitReviewMerged, FruitReviewClosedUnmerged, FruitReviewUnknown:
		return true
	default:
		return false
	}
}

func applyFruitDisposition(item FruitInventoryItem, identity FruitClaimIdentity, latest *FruitDisposition) (FruitInventoryItem, error) {
	if latest == nil {
		item.Disposition = FruitDispositionUnreviewed
		item.Visibility = FruitVisibilityActive
		item.DispositionEvent = nil
		return item, nil
	}
	if latest.EventID <= 0 {
		return FruitInventoryItem{}, fmt.Errorf("%w: persisted disposition eventId for %s is invalid", ErrFruitDispositionConflict, item.FruitID)
	}
	if latest.FruitID != item.FruitID || latest.Identity != identity {
		return FruitInventoryItem{}, fmt.Errorf("%w: persisted disposition identity does not match Fruit claim %s", ErrFruitDispositionConflict, item.FruitID)
	}
	visibility, ok := visibilityForDisposition(latest.Disposition)
	if !ok || latest.Disposition == FruitDispositionUnreviewed || latest.Visibility != visibility {
		return FruitInventoryItem{}, fmt.Errorf("%w: persisted disposition state for %s is invalid", ErrFruitDispositionConflict, item.FruitID)
	}
	eventCopy := *latest
	item.Disposition = eventCopy.Disposition
	item.Visibility = eventCopy.Visibility
	item.DispositionEvent = &eventCopy
	return item, nil
}

// RecordFruitDisposition validates Botanist authority, upgrade quiescence,
// exact identity, fresh Git/forge evidence, confirmation, and unknown-state
// acknowledgement before appending an immutable disposition event.
func (s *Service) RecordFruitDisposition(ctx context.Context, input FruitDispositionInput) (FruitDispositionResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if PollenFromContext(ctx) != "" {
		return FruitDispositionResult{}, ErrFruitDispositionBotanistOnly
	}
	if s == nil {
		return FruitDispositionResult{}, ErrFruitDispositionNotWired
	}
	if err := ValidateExactFruitID(input.FruitID); err != nil {
		return FruitDispositionResult{}, err
	}
	if input.Disposition != FruitDispositionKeep && input.Disposition != FruitDispositionArchive {
		return FruitDispositionResult{}, fmt.Errorf("%w: disposition must be keep or archive", ErrFruitInvalidDisposition)
	}
	if !input.Confirm {
		return FruitDispositionResult{}, ErrFruitConfirmationRequired
	}
	if err := validateFruitDispositionExpected(input.FruitID, input.Expected); err != nil {
		return FruitDispositionResult{}, err
	}
	if s.fruitInventory.ObserveClaim == nil {
		return FruitDispositionResult{}, ErrFruitInventoryNotWired
	}
	if s.fruitDisposition.Record == nil {
		return FruitDispositionResult{}, ErrFruitDispositionNotWired
	}

	lease, err := s.admitWork()
	if err != nil {
		return FruitDispositionResult{}, err
	}
	defer lease.release()

	evidence, found, err := s.fruitInventory.ObserveClaim(ctx, input.FruitID)
	if err != nil {
		return FruitDispositionResult{}, err
	}
	if !found {
		return FruitDispositionResult{}, ErrFruitNotFound
	}
	observedAt := time.Now().UTC()
	freshItem := classifyFruit(evidence)
	if freshItem.FruitID != input.FruitID || evidence.Claim.Identity() != input.Expected.Identity() {
		return FruitDispositionResult{}, fmt.Errorf("%w: observed Fruit claim does not match requested identity", ErrFruitDispositionConflict)
	}
	if !fruitEvidenceMatchesExpected(freshItem, input.Expected) {
		return FruitDispositionResult{}, ErrFruitConfirmationStale
	}
	if input.Disposition == FruitDispositionArchive && freshItem.ReviewState == FruitReviewUnknown && !input.AcknowledgeGitStateUnverified {
		return FruitDispositionResult{}, ErrFruitUnknownAckRequired
	}

	visibility, _ := visibilityForDisposition(input.Disposition)
	stored, err := s.fruitDisposition.Record(ctx, FruitDispositionWrite{
		FruitID:                       input.FruitID,
		Claim:                         evidence.Claim,
		Disposition:                   input.Disposition,
		Visibility:                    visibility,
		Actor:                         BotanistActorFromContext(ctx),
		AcknowledgeGitStateUnverified: input.AcknowledgeGitStateUnverified,
		ObservedReviewState:           freshItem.ReviewState,
		ObservedUnknownReason:         freshItem.UnknownReason,
		ObservedPullRequest:           freshItem.PullRequest,
		ObservedAt:                    observedAt,
		RecordedAt:                    time.Now().UTC(),
		ExpectedLastEventID:           input.Expected.LastEventID,
		ExpectedDisposition:           input.Expected.Disposition,
		ExpectedVisibility:            input.Expected.Visibility,
	})
	if err != nil {
		return FruitDispositionResult{}, err
	}

	updatedItem, err := applyFruitDisposition(freshItem, evidence.Claim.Identity(), &stored.Event)
	if err != nil {
		return FruitDispositionResult{}, err
	}
	return FruitDispositionResult{
		Item:    updatedItem,
		Event:   stored.Event,
		Changed: stored.Changed,
	}, nil
}

func validateFruitDispositionExpected(fruitID string, expected FruitDispositionExpected) error {
	if DeriveFruitID(expected.Identity()) != fruitID {
		return fmt.Errorf("%w: confirmed claim identity does not match Fruit ID", ErrFruitInvalidIdentity)
	}
	expectedVisibility, ok := visibilityForDisposition(expected.Disposition)
	if !ok || expected.Visibility != expectedVisibility {
		return fmt.Errorf("%w: confirmed disposition and visibility are inconsistent", ErrFruitInvalidDisposition)
	}
	if expected.LastEventID < 0 {
		return fmt.Errorf("%w: confirmed lastEventId must be non-negative", ErrFruitInvalidIdentity)
	}
	if expected.Disposition == FruitDispositionUnreviewed && expected.LastEventID != 0 {
		return fmt.Errorf("%w: unreviewed Fruit must have lastEventId 0", ErrFruitInvalidDisposition)
	}
	if expected.Disposition != FruitDispositionUnreviewed && expected.LastEventID == 0 {
		return fmt.Errorf("%w: reviewed Fruit must carry a positive lastEventId", ErrFruitInvalidDisposition)
	}
	if !validFruitReviewState(expected.ReviewState) {
		return fmt.Errorf("%w: confirmed reviewState is invalid", ErrFruitInvalidIdentity)
	}
	return nil
}

func fruitEvidenceMatchesExpected(fresh FruitInventoryItem, expected FruitDispositionExpected) bool {
	return fresh.ReviewState == expected.ReviewState &&
		fresh.UnknownReason == expected.UnknownReason &&
		fresh.PullRequest == expected.PullRequest
}
