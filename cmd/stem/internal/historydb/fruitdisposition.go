package historydb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrFruitClaimNotFound is returned when no persisted Seed or Sprout row
	// matches the exact Fruit claim identity.
	ErrFruitClaimNotFound = errors.New("persisted Fruit claim not found")
	// ErrFruitConfirmationStale is returned when a competing disposition event
	// changed the claim's disposition state before this transaction committed.
	ErrFruitConfirmationStale = errors.New("Fruit disposition changed before this decision could be recorded")
	// ErrFruitDispositionConflict is returned when stored disposition history
	// contradicts the exact persisted Fruit claim identity.
	ErrFruitDispositionConflict = errors.New("Fruit disposition identity conflict")
)

// FruitDispositionRecord is one immutable append-only disposition event stored
// against an exact persisted Fruit claim identity.
type FruitDispositionRecord struct {
	EventID                       int64
	FruitID                       string
	PreviousEventID               int64
	ProducerKind                  string
	ProducerIdentity              string
	Repository                    string
	Branch                        string
	Commit                        string
	PhytomerID                    string
	Substrate                     string
	PublicationState              string
	Disposition                   string
	Visibility                    string
	Actor                         string
	AcknowledgeGitStateUnverified bool
	ObservedReviewState           string
	ObservedUnknownReason         string
	ObservedPullRequest           int
	ObservedAt                    time.Time
	RecordedAt                    time.Time
}

// FruitDispositionWrite carries a validated disposition event and the
// Botanist-confirmed optimistic concurrency state.
type FruitDispositionWrite struct {
	FruitID                       string
	ProducerKind                  string
	ProducerIdentity              string
	Repository                    string
	Branch                        string
	Commit                        string
	PhytomerID                    string
	Substrate                     string
	PublicationState              string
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

// ListLatestFruitDispositions returns the latest persisted disposition event
// for each Fruit ID. Callers must fail explicitly on error rather than
// substituting default disposition state.
func (s *Store) ListLatestFruitDispositions(ctx context.Context) (map[string]FruitDispositionRecord, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("HistoryDB is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	const query = `
SELECT d.eventId, d.fruitId, d.previousEventId, d.producerKind, d.producerIdentity,
       d.repository, d.branch, d.fruitCommit, d.phytomerId, d.substrate, d.publicationState,
       d.disposition, d.visibility, d.actor, d.acknowledgeGitStateUnverified,
       d.observedReviewState, d.observedUnknownReason, d.observedPullRequest,
       d.observedAt, d.recordedAt
FROM fruitDispositions d
INNER JOIN (
	SELECT fruitId, MAX(eventId) AS latestEventId
	FROM fruitDispositions
	GROUP BY fruitId
) latest ON latest.fruitId = d.fruitId AND latest.latestEventId = d.eventId
ORDER BY d.fruitId`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list latest Fruit dispositions: %w", err)
	}
	defer rows.Close()

	result := make(map[string]FruitDispositionRecord)
	for rows.Next() {
		rec, err := scanFruitDispositionRecord(rows)
		if err != nil {
			return nil, err
		}
		result[rec.FruitID] = rec
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest Fruit dispositions: %w", err)
	}
	return result, nil
}

// ListFruitDispositionHistory returns the full append-only disposition event
// history for one exact Fruit ID in event order.
func (s *Store) ListFruitDispositionHistory(ctx context.Context, fruitID string) ([]FruitDispositionRecord, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("HistoryDB is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	const query = `
SELECT eventId, fruitId, previousEventId, producerKind, producerIdentity,
       repository, branch, fruitCommit, phytomerId, substrate, publicationState,
       disposition, visibility, actor, acknowledgeGitStateUnverified,
       observedReviewState, observedUnknownReason, observedPullRequest,
       observedAt, recordedAt
FROM fruitDispositions
WHERE fruitId = ?
ORDER BY eventId ASC`

	rows, err := s.db.QueryContext(ctx, query, fruitID)
	if err != nil {
		return nil, fmt.Errorf("list Fruit disposition history: %w", err)
	}
	defer rows.Close()

	history := make([]FruitDispositionRecord, 0)
	for rows.Next() {
		rec, err := scanFruitDispositionRecord(rows)
		if err != nil {
			return nil, err
		}
		history = append(history, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate Fruit disposition history: %w", err)
	}
	return history, nil
}

// RecordFruitDisposition appends one disposition event inside a BEGIN IMMEDIATE
// transaction after re-checking exact persisted claim identity and optimistic
// concurrency state. Repeated equivalent requests return the existing event
// without appending a duplicate row; stale requests never overwrite intervening
// decisions.
func (s *Store) RecordFruitDisposition(ctx context.Context, write FruitDispositionWrite) (FruitDispositionRecord, bool, error) {
	if s == nil || s.db == nil {
		return FruitDispositionRecord{}, false, fmt.Errorf("HistoryDB is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if write.FruitID == "" {
		return FruitDispositionRecord{}, false, fmt.Errorf("Fruit ID is required")
	}
	if !validFruitDispositionWrite(write) {
		return FruitDispositionRecord{}, false, fmt.Errorf("invalid Fruit disposition write")
	}
	observedAt := write.ObservedAt.UTC()
	recordedAt := write.RecordedAt.UTC()
	if observedAt.IsZero() {
		observedAt = time.Now().UTC()
	}
	if recordedAt.IsZero() {
		recordedAt = time.Now().UTC()
	}

	conn, err := s.db.Conn(ctx)
	if err != nil {
		return FruitDispositionRecord{}, false, fmt.Errorf("acquire connection for Fruit disposition: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return FruitDispositionRecord{}, false, fmt.Errorf("begin Fruit disposition transaction: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	if err := verifyExactFruitClaimConn(ctx, conn, write.ProducerKind, write.ProducerIdentity, write.Repository, write.Branch, write.Commit); err != nil {
		return FruitDispositionRecord{}, false, err
	}

	latest, hasLatest, err := loadLatestFruitDispositionConn(ctx, conn, write.FruitID)
	if err != nil {
		return FruitDispositionRecord{}, false, err
	}
	if hasLatest && !dispositionMatchesClaim(latest, write) {
		return FruitDispositionRecord{}, false, ErrFruitDispositionConflict
	}

	if hasLatest {
		// Exact retry of the latest decision (same prior event cursor and same
		// decision/evidence/actor): idempotent hit without appending a row.
		if latest.PreviousEventID == write.ExpectedLastEventID && isEquivalentDisposition(latest, write) {
			matchesPrior := write.ExpectedLastEventID == 0
			if !matchesPrior {
				matchesPrior, err = priorDispositionMatchesConn(ctx, conn, write.ExpectedLastEventID, write.ExpectedDisposition, write.ExpectedVisibility)
				if err != nil {
					return FruitDispositionRecord{}, false, err
				}
			}
			if matchesPrior {
				if err := commitConn(ctx, conn); err != nil {
					return FruitDispositionRecord{}, false, err
				}
				committed = true
				return latest, false, nil
			}
		}
		if latest.EventID != write.ExpectedLastEventID ||
			latest.Disposition != write.ExpectedDisposition ||
			latest.Visibility != write.ExpectedVisibility {
			return FruitDispositionRecord{}, false, ErrFruitConfirmationStale
		}
		// Refreshing and submitting the exact same active decision on the
		// latest event cursor is also an idempotent no-op.
		if isEquivalentDisposition(latest, write) {
			if err := commitConn(ctx, conn); err != nil {
				return FruitDispositionRecord{}, false, err
			}
			committed = true
			return latest, false, nil
		}
	} else if write.ExpectedLastEventID != 0 || write.ExpectedDisposition != "unreviewed" || write.ExpectedVisibility != "active" {
		return FruitDispositionRecord{}, false, ErrFruitConfirmationStale
	}

	ackInt := 0
	if write.AcknowledgeGitStateUnverified {
		ackInt = 1
	}
	const insert = `
INSERT INTO fruitDispositions (
	fruitId, previousEventId, producerKind, producerIdentity, repository, branch, fruitCommit,
	phytomerId, substrate, publicationState, disposition, visibility, actor,
	acknowledgeGitStateUnverified, observedReviewState, observedUnknownReason,
	observedPullRequest, observedAt, recordedAt
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

	res, err := conn.ExecContext(ctx, insert,
		write.FruitID,
		write.ExpectedLastEventID,
		write.ProducerKind,
		write.ProducerIdentity,
		write.Repository,
		write.Branch,
		write.Commit,
		write.PhytomerID,
		write.Substrate,
		write.PublicationState,
		write.Disposition,
		write.Visibility,
		write.Actor,
		ackInt,
		write.ObservedReviewState,
		write.ObservedUnknownReason,
		write.ObservedPullRequest,
		observedAt.Format(time.RFC3339Nano),
		recordedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return FruitDispositionRecord{}, false, fmt.Errorf("insert Fruit disposition: %w", err)
	}
	eventID, err := res.LastInsertId()
	if err != nil {
		return FruitDispositionRecord{}, false, fmt.Errorf("read Fruit disposition eventId: %w", err)
	}
	if err := commitConn(ctx, conn); err != nil {
		return FruitDispositionRecord{}, false, err
	}
	committed = true

	return FruitDispositionRecord{
		EventID:                       eventID,
		FruitID:                       write.FruitID,
		PreviousEventID:               write.ExpectedLastEventID,
		ProducerKind:                  write.ProducerKind,
		ProducerIdentity:              write.ProducerIdentity,
		Repository:                    write.Repository,
		Branch:                        write.Branch,
		Commit:                        write.Commit,
		PhytomerID:                    write.PhytomerID,
		Substrate:                     write.Substrate,
		PublicationState:              write.PublicationState,
		Disposition:                   write.Disposition,
		Visibility:                    write.Visibility,
		Actor:                         write.Actor,
		AcknowledgeGitStateUnverified: write.AcknowledgeGitStateUnverified,
		ObservedReviewState:           write.ObservedReviewState,
		ObservedUnknownReason:         write.ObservedUnknownReason,
		ObservedPullRequest:           write.ObservedPullRequest,
		ObservedAt:                    observedAt,
		RecordedAt:                    recordedAt,
	}, true, nil
}

func commitConn(ctx context.Context, conn *sql.Conn) error {
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("commit Fruit disposition transaction: %w", err)
	}
	return nil
}

func verifyExactFruitClaimConn(ctx context.Context, conn *sql.Conn, kind, executionID, repository, branch, commit string) error {
	var query string
	switch kind {
	case "sprout":
		query = `SELECT 1 FROM sproutruns
WHERE runId = ? AND fruitRepository = ? AND fruitBranch = ? AND fruitCommit = ?
  AND TRIM(fruitBranch) <> '' AND TRIM(fruitCommit) <> ''
LIMIT 1`
	case "seed":
		query = `SELECT 1 FROM seedruns
WHERE handle = ? AND fruitRepository = ? AND branch = ? AND fruitCommit = ?
  AND TRIM(branch) <> '' AND TRIM(fruitCommit) <> ''
LIMIT 1`
	default:
		return ErrFruitClaimNotFound
	}
	var found int
	err := conn.QueryRowContext(ctx, query, executionID, repository, branch, commit).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrFruitClaimNotFound
	}
	if err != nil {
		return fmt.Errorf("verify persisted Fruit claim: %w", err)
	}
	return nil
}

func priorDispositionMatchesConn(ctx context.Context, conn *sql.Conn, eventID int64, disposition, visibility string) (bool, error) {
	var gotDisposition, gotVisibility string
	err := conn.QueryRowContext(ctx, `SELECT disposition, visibility FROM fruitDispositions WHERE eventId = ?`, eventID).Scan(&gotDisposition, &gotVisibility)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("verify prior Fruit disposition: %w", err)
	}
	return gotDisposition == disposition && gotVisibility == visibility, nil
}

func loadLatestFruitDispositionConn(ctx context.Context, conn *sql.Conn, fruitID string) (FruitDispositionRecord, bool, error) {
	const query = `
SELECT eventId, fruitId, previousEventId, producerKind, producerIdentity,
       repository, branch, fruitCommit, phytomerId, substrate, publicationState,
       disposition, visibility, actor, acknowledgeGitStateUnverified,
       observedReviewState, observedUnknownReason, observedPullRequest,
       observedAt, recordedAt
FROM fruitDispositions
WHERE fruitId = ?
ORDER BY eventId DESC
LIMIT 1`
	row := conn.QueryRowContext(ctx, query, fruitID)
	rec, err := scanFruitDispositionRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return FruitDispositionRecord{}, false, nil
	}
	if err != nil {
		return FruitDispositionRecord{}, false, err
	}
	return rec, true, nil
}

type fruitDispositionScanner interface {
	Scan(dest ...any) error
}

func scanFruitDispositionRecord(scanner fruitDispositionScanner) (FruitDispositionRecord, error) {
	var rec FruitDispositionRecord
	var ackInt int
	var observedAt, recordedAt string
	if err := scanner.Scan(
		&rec.EventID,
		&rec.FruitID,
		&rec.PreviousEventID,
		&rec.ProducerKind,
		&rec.ProducerIdentity,
		&rec.Repository,
		&rec.Branch,
		&rec.Commit,
		&rec.PhytomerID,
		&rec.Substrate,
		&rec.PublicationState,
		&rec.Disposition,
		&rec.Visibility,
		&rec.Actor,
		&ackInt,
		&rec.ObservedReviewState,
		&rec.ObservedUnknownReason,
		&rec.ObservedPullRequest,
		&observedAt,
		&recordedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return FruitDispositionRecord{}, err
		}
		return FruitDispositionRecord{}, fmt.Errorf("scan Fruit disposition: %w", err)
	}
	rec.AcknowledgeGitStateUnverified = ackInt == 1
	var err error
	rec.ObservedAt, err = time.Parse(time.RFC3339Nano, observedAt)
	if err != nil {
		return FruitDispositionRecord{}, fmt.Errorf("parse Fruit disposition observedAt: %w", err)
	}
	rec.RecordedAt, err = time.Parse(time.RFC3339Nano, recordedAt)
	if err != nil {
		return FruitDispositionRecord{}, fmt.Errorf("parse Fruit disposition recordedAt: %w", err)
	}
	return rec, nil
}

func validFruitDispositionWrite(write FruitDispositionWrite) bool {
	if write.Disposition != "keep" && write.Disposition != "archive" {
		return false
	}
	if write.Disposition == "keep" && write.Visibility != "active" {
		return false
	}
	if write.Disposition == "archive" && write.Visibility != "archived" {
		return false
	}
	if write.ExpectedLastEventID < 0 {
		return false
	}
	if write.ExpectedDisposition == "unreviewed" && (write.ExpectedLastEventID != 0 || write.ExpectedVisibility != "active") {
		return false
	}
	if write.ExpectedDisposition == "keep" && (write.ExpectedLastEventID == 0 || write.ExpectedVisibility != "active") {
		return false
	}
	if write.ExpectedDisposition == "archive" && (write.ExpectedLastEventID == 0 || write.ExpectedVisibility != "archived") {
		return false
	}
	if write.ExpectedDisposition != "unreviewed" && write.ExpectedDisposition != "keep" && write.ExpectedDisposition != "archive" {
		return false
	}
	switch write.ObservedReviewState {
	case "outstanding", "merged", "closed-unmerged", "unknown":
		return true
	default:
		return false
	}
}

func dispositionMatchesClaim(rec FruitDispositionRecord, write FruitDispositionWrite) bool {
	return rec.FruitID == write.FruitID &&
		rec.ProducerKind == write.ProducerKind &&
		rec.ProducerIdentity == write.ProducerIdentity &&
		rec.Repository == write.Repository &&
		rec.Branch == write.Branch &&
		rec.Commit == write.Commit
}

func isEquivalentDisposition(rec FruitDispositionRecord, write FruitDispositionWrite) bool {
	return rec.Disposition == write.Disposition &&
		rec.Visibility == write.Visibility &&
		rec.Actor == write.Actor &&
		rec.AcknowledgeGitStateUnverified == write.AcknowledgeGitStateUnverified &&
		rec.ObservedReviewState == write.ObservedReviewState &&
		rec.ObservedUnknownReason == write.ObservedUnknownReason &&
		rec.ObservedPullRequest == write.ObservedPullRequest
}
