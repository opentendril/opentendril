package core

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func emptyFruitDispositionStore() FruitDispositionStore {
	return FruitDispositionStore{
		ListLatest: func(context.Context) (map[string]FruitDisposition, error) {
			return map[string]FruitDisposition{}, nil
		},
	}
}

func TestDeriveFruitIDUsesExactClaimIdentityWithoutNormalization(t *testing.T) {
	base := FruitClaimIdentity{
		ProducerKind:     "sprout",
		ProducerIdentity: "exec-1",
		Repository:       "github.com/org/repo",
		Branch:           "feature/one",
		Commit:           "abc123",
	}
	baseID := DeriveFruitID(base)
	if err := ValidateExactFruitID(baseID); err != nil {
		t.Fatalf("DeriveFruitID produced invalid ID %q: %v", baseID, err)
	}
	if second := DeriveFruitID(base); second != baseID {
		t.Fatalf("DeriveFruitID not deterministic: %q vs %q", baseID, second)
	}

	variants := []struct {
		name string
		id   FruitClaimIdentity
	}{
		{"producer kind", FruitClaimIdentity{ProducerKind: "seed", ProducerIdentity: base.ProducerIdentity, Repository: base.Repository, Branch: base.Branch, Commit: base.Commit}},
		{"execution id", FruitClaimIdentity{ProducerKind: base.ProducerKind, ProducerIdentity: "exec-2", Repository: base.Repository, Branch: base.Branch, Commit: base.Commit}},
		{"empty repo", FruitClaimIdentity{ProducerKind: base.ProducerKind, ProducerIdentity: base.ProducerIdentity, Repository: "", Branch: base.Branch, Commit: base.Commit}},
		{"repo case", FruitClaimIdentity{ProducerKind: base.ProducerKind, ProducerIdentity: base.ProducerIdentity, Repository: "github.com/Org/repo", Branch: base.Branch, Commit: base.Commit}},
		{"repo space", FruitClaimIdentity{ProducerKind: base.ProducerKind, ProducerIdentity: base.ProducerIdentity, Repository: base.Repository + " ", Branch: base.Branch, Commit: base.Commit}},
		{"branch", FruitClaimIdentity{ProducerKind: base.ProducerKind, ProducerIdentity: base.ProducerIdentity, Repository: base.Repository, Branch: "feature/two", Commit: base.Commit}},
		{"commit case", FruitClaimIdentity{ProducerKind: base.ProducerKind, ProducerIdentity: base.ProducerIdentity, Repository: base.Repository, Branch: base.Branch, Commit: "ABC123"}},
	}
	for _, tc := range variants {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeriveFruitID(tc.id); got == baseID {
				t.Fatalf("distinct identity %s collided with base ID %q", tc.name, baseID)
			}
		})
	}

	left := DeriveFruitID(FruitClaimIdentity{ProducerKind: "a:b", ProducerIdentity: "c", Repository: "r", Branch: "b", Commit: "k"})
	right := DeriveFruitID(FruitClaimIdentity{ProducerKind: "a", ProducerIdentity: "b:c", Repository: "r", Branch: "b", Commit: "k"})
	if left == right {
		t.Fatalf("delimiter collision between distinct tuples: %q", left)
	}
}

func TestValidateExactFruitIDRejectsNonExactValues(t *testing.T) {
	valid := DeriveFruitID(FruitClaimIdentity{ProducerKind: "seed", ProducerIdentity: "s1", Repository: "r", Branch: "b", Commit: "c"})
	for _, invalid := range []string{
		"",
		" " + valid,
		valid + " ",
		strings.ToUpper(valid),
		"fruit-abc",
		"other-" + strings.TrimPrefix(valid, "fruit-"),
		valid[:len(valid)-1] + "g",
	} {
		if err := ValidateExactFruitID(invalid); !errors.Is(err, ErrFruitInvalidIdentity) {
			t.Fatalf("ValidateExactFruitID(%q) = %v, want ErrFruitInvalidIdentity", invalid, err)
		}
	}
}

func TestRecordFruitDispositionEnforcesAuthorityConfirmationEvidenceAndQuiescence(t *testing.T) {
	claim := FruitClaim{
		ProducerKind:     "seed",
		ProducerIdentity: "seed-1",
		Repository:       "github.com/org/repo",
		Branch:           "review/one",
		Commit:           "deadbeef",
		PublicationState: "published",
		CreatedAt:        time.Date(2026, 12, 20, 1, 0, 0, 0, time.UTC),
	}
	fruitID := DeriveFruitID(claim.Identity())
	freshEvidence := FruitInventoryEvidence{
		Claim:               claim,
		RepositoryAvailable: false,
	}

	observeCalls := 0
	recordCalls := 0
	var lastWrite FruitDispositionWrite
	gate := NewWorkAdmission()
	service := NewService(nil).
		WithWorkAdmission(gate).
		WithFruitInventoryObservationSource(FruitInventoryObservationSource{
			ObserveClaim: func(_ context.Context, id string) (FruitInventoryEvidence, bool, error) {
				observeCalls++
				if id != fruitID {
					return FruitInventoryEvidence{}, false, nil
				}
				return freshEvidence, true, nil
			},
		}).
		WithFruitDispositionStore(FruitDispositionStore{
			Record: func(_ context.Context, write FruitDispositionWrite) (FruitDispositionStoreResult, error) {
				recordCalls++
				lastWrite = write
				return FruitDispositionStoreResult{
					Changed: true,
					Event: FruitDisposition{
						EventID:                       1,
						FruitID:                       write.FruitID,
						PreviousEventID:               write.ExpectedLastEventID,
						Identity:                      write.Claim.Identity(),
						Disposition:                   write.Disposition,
						Visibility:                    write.Visibility,
						RecordedAt:                    write.RecordedAt,
						Actor:                         write.Actor,
						AcknowledgeGitStateUnverified: write.AcknowledgeGitStateUnverified,
						ObservedReviewState:           write.ObservedReviewState,
						ObservedUnknownReason:         write.ObservedUnknownReason,
						ObservedPullRequest:           write.ObservedPullRequest,
						ObservedAt:                    write.ObservedAt,
					},
				}, nil
			},
		})

	baseExpected := FruitDispositionExpected{
		ProducerKind:     claim.ProducerKind,
		ProducerIdentity: claim.ProducerIdentity,
		Repository:       claim.Repository,
		Branch:           claim.Branch,
		Commit:           claim.Commit,
		ReviewState:      FruitReviewUnknown,
		UnknownReason:    FruitUnknownRepositoryUnavailable,
		Disposition:      FruitDispositionUnreviewed,
		Visibility:       FruitVisibilityActive,
		LastEventID:      0,
	}

	// Pollinator refused before observation or persistence.
	if _, err := service.RecordFruitDisposition(WithPollen(context.Background(), "claude"), FruitDispositionInput{
		FruitID: fruitID, Disposition: FruitDispositionArchive, Confirm: true, AcknowledgeGitStateUnverified: true, Expected: baseExpected,
	}); !errors.Is(err, ErrFruitDispositionBotanistOnly) {
		t.Fatalf("Pollinator = %v, want ErrFruitDispositionBotanistOnly", err)
	}
	if observeCalls != 0 || recordCalls != 0 {
		t.Fatalf("Pollinator reached observe=%d record=%d", observeCalls, recordCalls)
	}

	// Invalid disposition and missing confirmation refused.
	if _, err := service.RecordFruitDisposition(context.Background(), FruitDispositionInput{
		FruitID: fruitID, Disposition: FruitDispositionUnreviewed, Confirm: true, Expected: baseExpected,
	}); !errors.Is(err, ErrFruitInvalidDisposition) {
		t.Fatalf("unreviewed target = %v, want ErrFruitInvalidDisposition", err)
	}
	if _, err := service.RecordFruitDisposition(context.Background(), FruitDispositionInput{
		FruitID: fruitID, Disposition: FruitDispositionArchive, Confirm: false, Expected: baseExpected,
	}); !errors.Is(err, ErrFruitConfirmationRequired) {
		t.Fatalf("missing confirm = %v, want ErrFruitConfirmationRequired", err)
	}

	// Upgrade quiescence blocks mutation.
	if _, err := gate.CloseForUpgrade("upgrade-owner"); err != nil {
		t.Fatalf("CloseForUpgrade: %v", err)
	}
	if _, err := service.RecordFruitDisposition(context.Background(), FruitDispositionInput{
		FruitID: fruitID, Disposition: FruitDispositionArchive, Confirm: true, AcknowledgeGitStateUnverified: true, Expected: baseExpected,
	}); !errors.Is(err, ErrWorkAdmissionClosed) {
		t.Fatalf("quiesced mutation = %v, want ErrWorkAdmissionClosed", err)
	}
	if err := gate.Resume("upgrade-owner"); err != nil {
		t.Fatalf("Resume: %v", err)
	}

	// Unknown archive without acknowledgement refused.
	if _, err := service.RecordFruitDisposition(context.Background(), FruitDispositionInput{
		FruitID: fruitID, Disposition: FruitDispositionArchive, Confirm: true, AcknowledgeGitStateUnverified: false, Expected: baseExpected,
	}); !errors.Is(err, ErrFruitUnknownAckRequired) {
		t.Fatalf("unacknowledged unknown archive = %v, want ErrFruitUnknownAckRequired", err)
	}
	if recordCalls != 0 {
		t.Fatalf("unacknowledged unknown archive wrote %d records", recordCalls)
	}

	// Stale confirmation refused when fresh review evidence changed.
	staleExpected := baseExpected
	staleExpected.ReviewState = FruitReviewMerged
	staleExpected.UnknownReason = ""
	if _, err := service.RecordFruitDisposition(context.Background(), FruitDispositionInput{
		FruitID: fruitID, Disposition: FruitDispositionArchive, Confirm: true, Expected: staleExpected,
	}); !errors.Is(err, ErrFruitConfirmationStale) {
		t.Fatalf("stale evidence = %v, want ErrFruitConfirmationStale", err)
	}

	// Successful unknown archive preserves unknown review state and does not invent actor identity.
	result, err := service.RecordFruitDisposition(context.Background(), FruitDispositionInput{
		FruitID: fruitID, Disposition: FruitDispositionArchive, Confirm: true, AcknowledgeGitStateUnverified: true, Expected: baseExpected,
	})
	if err != nil {
		t.Fatalf("unknown archive: %v", err)
	}
	if !result.Changed || result.Item.ReviewState != FruitReviewUnknown || result.Item.UnknownReason != FruitUnknownRepositoryUnavailable {
		t.Fatalf("result = %+v, want archived item retaining unknown evidence", result)
	}
	if result.Item.Disposition != FruitDispositionArchive || result.Item.Visibility != FruitVisibilityArchived {
		t.Fatalf("item disposition/visibility = %q/%q", result.Item.Disposition, result.Item.Visibility)
	}
	if lastWrite.Actor != "" || !lastWrite.AcknowledgeGitStateUnverified || lastWrite.ObservedUnknownReason != FruitUnknownRepositoryUnavailable {
		t.Fatalf("persisted write = %+v", lastWrite)
	}

	// Explicit keep with trusted actor records actor from context and restores active visibility.
	keepExpected := baseExpected
	keepExpected.Disposition = FruitDispositionArchive
	keepExpected.Visibility = FruitVisibilityArchived
	keepExpected.LastEventID = 1
	keepResult, err := service.RecordFruitDisposition(WithBotanistActor(context.Background(), "trusted-botanist"), FruitDispositionInput{
		FruitID: fruitID, Disposition: FruitDispositionKeep, Confirm: true, Expected: keepExpected,
	})
	if err != nil {
		t.Fatalf("keep restore: %v", err)
	}
	if keepResult.Item.Disposition != FruitDispositionKeep || keepResult.Item.Visibility != FruitVisibilityActive || keepResult.Item.ReviewState != FruitReviewUnknown {
		t.Fatalf("keep result = %+v", keepResult)
	}
	if lastWrite.Actor != "trusted-botanist" {
		t.Fatalf("actor = %q, want trusted-botanist", lastWrite.Actor)
	}
}

func TestObserveFruitInventoryFailsExplicitlyOnDispositionReadFailureOrMismatch(t *testing.T) {
	claim := FruitClaim{
		ProducerKind:     "sprout",
		ProducerIdentity: "run-1",
		Repository:       "github.com/org/repo",
		Branch:           "review/one",
		Commit:           "abc",
		PublicationState: "published",
	}
	fruitID := DeriveFruitID(claim.Identity())
	obs := FruitInventoryObservationSource{
		Observe: func(context.Context) ([]FruitInventoryEvidence, error) {
			return []FruitInventoryEvidence{{Claim: claim}}, nil
		},
	}

	// Unwired store fails explicitly.
	if _, err := NewService(nil).WithFruitInventoryObservationSource(obs).ObserveFruitInventory(context.Background()); !errors.Is(err, ErrFruitDispositionNotWired) {
		t.Fatalf("unwired disposition store = %v, want ErrFruitDispositionNotWired", err)
	}

	// Read failure fails explicitly instead of substituting unreviewed/active.
	readErr := errors.New("disposition table unreadable")
	svc := NewService(nil).WithFruitInventoryObservationSource(obs).WithFruitDispositionStore(FruitDispositionStore{
		ListLatest: func(context.Context) (map[string]FruitDisposition, error) {
			return nil, readErr
		},
	})
	if _, err := svc.ObserveFruitInventory(context.Background()); !errors.Is(err, readErr) {
		t.Fatalf("disposition read failure = %v, want %v", err, readErr)
	}
	inv, err := svc.ObserveLifecycleInventory(context.Background())
	if err != nil {
		t.Fatalf("ObserveLifecycleInventory: %v", err)
	}
	if inv.Fruit != nil || inv.FruitCounts != nil || inv.Sources[0].State != LifecycleSourceUnavailable {
		t.Fatalf("lifecycle inventory masked disposition read failure: %+v", inv)
	}

	// Mismatched identity fails explicitly.
	mismatchSvc := NewService(nil).WithFruitInventoryObservationSource(obs).WithFruitDispositionStore(FruitDispositionStore{
		ListLatest: func(context.Context) (map[string]FruitDisposition, error) {
			return map[string]FruitDisposition{
				fruitID: {
					EventID:     1,
					FruitID:     fruitID,
					Identity:    FruitClaimIdentity{ProducerKind: "sprout", ProducerIdentity: "run-other", Repository: claim.Repository, Branch: claim.Branch, Commit: claim.Commit},
					Disposition: FruitDispositionArchive,
					Visibility:  FruitVisibilityArchived,
				},
			}, nil
		},
	})
	if _, err := mismatchSvc.ObserveFruitInventory(context.Background()); !errors.Is(err, ErrFruitDispositionConflict) {
		t.Fatalf("identity mismatch = %v, want ErrFruitDispositionConflict", err)
	}
}
