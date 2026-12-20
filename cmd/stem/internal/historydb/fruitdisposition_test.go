package historydb

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func seedFruitClaimForDispositionTest(t *testing.T, store *Store, kind, id, repo, branch, commit string) {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 2, 0, 0, 0, time.UTC)
	if kind == "sprout" {
		if err := store.RecordSproutRun(ctx, SproutRun{
			RunID:                 id,
			SessionID:             "phytomer-1",
			Status:                "matured",
			StartedAt:             now,
			FinishedAt:            now,
			FruitRepository:       repo,
			FruitBranch:           branch,
			FruitCommit:           commit,
			FruitPublicationState: FruitPublicationPublished,
			FruitCreatedAt:        now,
		}); err != nil {
			t.Fatalf("RecordSproutRun: %v", err)
		}
		return
	}
	if err := store.RecordSeedRun(ctx, SeedRun{
		Handle:                id,
		PhytomerID:            "phytomer-1",
		Substrate:             "demo",
		Status:                "settled",
		StartedAt:             now,
		FinishedAt:            now,
		Branch:                branch,
		Commit:                commit,
		FruitRepository:       repo,
		FruitPublicationState: FruitPublicationPublished,
		FruitCreatedAt:        now,
	}); err != nil {
		t.Fatalf("RecordSeedRun: %v", err)
	}
}

func TestFruitDispositionLegacyV10MigrationPreservesClaims(t *testing.T) {
	t.Setenv(EnvEncryptAtRest, "off")
	path := filepath.Join(t.TempDir(), "history.db")
	ctx := context.Background()
	store, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	// Create one legacy claim with empty repository provenance.
	seedFruitClaimForDispositionTest(t, store, "sprout", "legacy-run", "", "legacy/branch", "legacycommit")
	if _, err := store.db.ExecContext(ctx, `DROP TABLE fruitDispositions`); err != nil {
		t.Fatalf("drop fruitDispositions: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `UPDATE schemaMeta SET version = 10 WHERE id = 1`); err != nil {
		t.Fatalf("mark v10: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close v10 store: %v", err)
	}

	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen v10 store: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })

	var version int
	if err := reopened.db.QueryRowContext(ctx, `SELECT version FROM schemaMeta WHERE id = 1`).Scan(&version); err != nil {
		t.Fatalf("read schema version: %v", err)
	}
	if version != currentSchemaVersion {
		t.Fatalf("schema version = %d, want %d", version, currentSchemaVersion)
	}
	claims, err := reopened.ListFruitClaims(ctx)
	if err != nil {
		t.Fatalf("ListFruitClaims: %v", err)
	}
	if len(claims) != 1 || claims[0].Repository != "" || claims[0].Branch != "legacy/branch" || claims[0].Commit != "legacycommit" {
		t.Fatalf("migrated claims = %+v, want unchanged empty repository provenance", claims)
	}
	latest, err := reopened.ListLatestFruitDispositions(ctx)
	if err != nil {
		t.Fatalf("ListLatestFruitDispositions: %v", err)
	}
	if len(latest) != 0 {
		t.Fatalf("unexpected dispositions on legacy DB: %+v", latest)
	}
}

func TestFruitDispositionAppendOnlyIdempotencyStaleAndRestart(t *testing.T) {
	t.Setenv(EnvEncryptAtRest, "off")
	path := filepath.Join(t.TempDir(), "history.db")
	ctx := context.Background()
	store, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	seedFruitClaimForDispositionTest(t, store, "seed", "seed-1", "github.com/org/repo", "review/one", "commit-1")
	fruitID := "fruit-" + strings.Repeat("a", 64)
	now := time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)

	// Non-exact claim identity must fail.
	_, _, err = store.RecordFruitDisposition(ctx, FruitDispositionWrite{
		FruitID:                       fruitID,
		ProducerKind:                  "seed",
		ProducerIdentity:              "seed-1",
		Repository:                    "github.com/org/repo ",
		Branch:                        "review/one",
		Commit:                        "commit-1",
		Disposition:                   "archive",
		Visibility:                    "archived",
		AcknowledgeGitStateUnverified: true,
		ObservedReviewState:           "unknown",
		ObservedUnknownReason:         "repository-unavailable",
		ObservedAt:                    now,
		RecordedAt:                    now,
		ExpectedLastEventID:           0,
		ExpectedDisposition:           "unreviewed",
		ExpectedVisibility:            "active",
	})
	if !errors.Is(err, ErrFruitClaimNotFound) {
		t.Fatalf("non-exact repo = %v, want ErrFruitClaimNotFound", err)
	}

	archiveWrite := FruitDispositionWrite{
		FruitID:                       fruitID,
		ProducerKind:                  "seed",
		ProducerIdentity:              "seed-1",
		Repository:                    "github.com/org/repo",
		Branch:                        "review/one",
		Commit:                        "commit-1",
		PhytomerID:                    "phytomer-1",
		Substrate:                     "demo",
		PublicationState:              FruitPublicationPublished,
		Disposition:                   "archive",
		Visibility:                    "archived",
		AcknowledgeGitStateUnverified: true,
		ObservedReviewState:           "unknown",
		ObservedUnknownReason:         "repository-unavailable",
		ObservedAt:                    now,
		RecordedAt:                    now,
		ExpectedLastEventID:           0,
		ExpectedDisposition:           "unreviewed",
		ExpectedVisibility:            "active",
	}
	first, changed, err := store.RecordFruitDisposition(ctx, archiveWrite)
	if err != nil || !changed || first.EventID != 1 {
		t.Fatalf("first archive = %+v changed=%v err=%v", first, changed, err)
	}

	// Repeated identical request is idempotent.
	retry, changed, err := store.RecordFruitDisposition(ctx, archiveWrite)
	if err != nil || changed || retry.EventID != first.EventID {
		t.Fatalf("retry archive = %+v changed=%v err=%v", retry, changed, err)
	}

	// Restore via keep appends event 2 while preserving event 1.
	keepWrite := archiveWrite
	keepWrite.Disposition = "keep"
	keepWrite.Visibility = "active"
	keepWrite.AcknowledgeGitStateUnverified = false
	keepWrite.ExpectedLastEventID = first.EventID
	keepWrite.ExpectedDisposition = "archive"
	keepWrite.ExpectedVisibility = "archived"
	second, changed, err := store.RecordFruitDisposition(ctx, keepWrite)
	if err != nil || !changed || second.EventID != 2 || second.PreviousEventID != 1 {
		t.Fatalf("keep restore = %+v changed=%v err=%v", second, changed, err)
	}

	// Stale replay of first archive must not overwrite keep.
	if _, _, err := store.RecordFruitDisposition(ctx, archiveWrite); !errors.Is(err, ErrFruitConfirmationStale) {
		t.Fatalf("stale replay after keep = %v, want ErrFruitConfirmationStale", err)
	}

	// Re-archive on event 2 appends event 3; stale replay from event 0 must still fail.
	rearchive := archiveWrite
	rearchive.ExpectedLastEventID = second.EventID
	rearchive.ExpectedDisposition = "keep"
	rearchive.ExpectedVisibility = "active"
	third, changed, err := store.RecordFruitDisposition(ctx, rearchive)
	if err != nil || !changed || third.EventID != 3 || third.PreviousEventID != 2 {
		t.Fatalf("re-archive = %+v changed=%v err=%v", third, changed, err)
	}
	if _, _, err := store.RecordFruitDisposition(ctx, archiveWrite); !errors.Is(err, ErrFruitConfirmationStale) {
		t.Fatalf("stale replay after re-archive = %v, want ErrFruitConfirmationStale", err)
	}

	// Append-only triggers block UPDATE and DELETE.
	if _, err := store.db.ExecContext(ctx, `UPDATE fruitDispositions SET disposition = 'keep' WHERE eventId = 1`); err == nil {
		t.Fatal("UPDATE on fruitDispositions succeeded; table must be append-only")
	}
	if _, err := store.db.ExecContext(ctx, `DELETE FROM fruitDispositions WHERE eventId = 1`); err == nil {
		t.Fatal("DELETE on fruitDispositions succeeded; table must be append-only")
	}

	// Restart persistence: close and reopen.
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })

	history, err := reopened.ListFruitDispositionHistory(ctx, fruitID)
	if err != nil {
		t.Fatalf("ListFruitDispositionHistory: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("history len = %d, want 3 (%+v)", len(history), history)
	}
	if history[0].Disposition != "archive" || !history[0].AcknowledgeGitStateUnverified || history[0].ObservedUnknownReason != "repository-unavailable" {
		t.Fatalf("event 1 lost evidence: %+v", history[0])
	}
	if history[1].Disposition != "keep" || history[1].Visibility != "active" {
		t.Fatalf("event 2 = %+v", history[1])
	}
	if history[2].Disposition != "archive" || history[2].Visibility != "archived" {
		t.Fatalf("event 3 = %+v", history[2])
	}
	// Retention sweep must preserve Fruit claim and disposition history.
	if _, err := reopened.PruneOlderThan(ctx, now.Add(24*time.Hour)); err != nil {
		t.Fatalf("PruneOlderThan: %v", err)
	}
	afterPrune, err := reopened.ListFruitDispositionHistory(ctx, fruitID)
	if err != nil || len(afterPrune) != 3 {
		t.Fatalf("history after prune = %+v err=%v", afterPrune, err)
	}
}

func TestFruitDispositionConcurrentWritesSerializeAndProtectDecisions(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	seedFruitClaimForDispositionTest(t, store, "sprout", "race-run", "github.com/org/repo", "review/race", "racecommit")
	fruitID := "fruit-" + strings.Repeat("b", 64)
	now := time.Date(2026, 12, 20, 4, 0, 0, 0, time.UTC)

	makeWrite := func(disposition, visibility string) FruitDispositionWrite {
		return FruitDispositionWrite{
			FruitID:             fruitID,
			ProducerKind:        "sprout",
			ProducerIdentity:    "race-run",
			Repository:          "github.com/org/repo",
			Branch:              "review/race",
			Commit:              "racecommit",
			Disposition:         disposition,
			Visibility:          visibility,
			ObservedReviewState: "outstanding",
			ObservedAt:          now,
			RecordedAt:          now,
			ExpectedLastEventID: 0,
			ExpectedDisposition: "unreviewed",
			ExpectedVisibility:  "active",
		}
	}

	// Competing archive vs keep starting from the same cursor: exactly one wins.
	var wg sync.WaitGroup
	results := make(chan struct {
		disposition string
		changed     bool
		err         error
	}, 2)
	for _, pair := range [][2]string{{"archive", "archived"}, {"keep", "active"}} {
		wg.Add(1)
		go func(d, v string) {
			defer wg.Done()
			rec, changed, err := store.RecordFruitDisposition(ctx, makeWrite(d, v))
			results <- struct {
				disposition string
				changed     bool
				err         error
			}{disposition: rec.Disposition, changed: changed, err: err}
		}(pair[0], pair[1])
	}
	wg.Wait()
	close(results)

	wins := 0
	stale := 0
	for res := range results {
		if res.err == nil && res.changed {
			wins++
		} else if errors.Is(res.err, ErrFruitConfirmationStale) {
			stale++
		} else {
			t.Fatalf("unexpected concurrent result: %+v", res)
		}
	}
	if wins != 1 || stale != 1 {
		t.Fatalf("wins=%d stale=%d, want 1 and 1", wins, stale)
	}
	history, err := store.ListFruitDispositionHistory(ctx, fruitID)
	if err != nil || len(history) != 1 {
		t.Fatalf("history len=%d err=%v, want 1", len(history), err)
	}

	// Identical concurrent retries on the same claim append zero extra rows.
	fruitID2 := "fruit-" + strings.Repeat("c", 64)
	seedFruitClaimForDispositionTest(t, store, "sprout", "retry-run", "github.com/org/repo", "review/retry", "retrycommit")
	changedCount := 0
	var mu sync.Mutex
	var wg2 sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			w := makeWrite("archive", "archived")
			w.FruitID = fruitID2
			w.ProducerIdentity = "retry-run"
			w.Branch = "review/retry"
			w.Commit = "retrycommit"
			_, changed, err := store.RecordFruitDisposition(ctx, w)
			if err != nil {
				t.Errorf("identical concurrent write failed: %v", err)
				return
			}
			if changed {
				mu.Lock()
				changedCount++
				mu.Unlock()
			}
		}()
	}
	wg2.Wait()
	if changedCount != 1 {
		t.Fatalf("changedCount = %d, want 1", changedCount)
	}
	history2, err := store.ListFruitDispositionHistory(ctx, fruitID2)
	if err != nil || len(history2) != 1 {
		t.Fatalf("retry history len=%d err=%v, want 1", len(history2), err)
	}
}
