package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/opentendril/opentendril/cmd/stem/internal/session"
)

// The seed/grow capability family: grow a Seed — a bounded, well-specified
// intent — to Fruit. Where stoma.pass runs ONE command and sprout.grow
// runs an open-ended transcript, seed.grow hands the Stem a bounded unit of work:
// a goal, an optional explicit verification predicate, and iteration/time
// bounds. Seed then builds toward the goal, optionally iterating on
// predicate failures until the predicate passes or the bounds are spent. It is the
// "run + fix the failing tests" / "regenerate fixtures" shape.
//
// The Core owns only the contract and its validation. Execution — the sprout
// builder loop, the optional sealed-Terrarium verifier, and worktree
// reconciliation is
// injected as a transport-free port (WithSeed), so the Core never imports the
// conductor (see internal/core/boundary_test.go). Until that port is wired the
// capability reports that it is not wired rather than acting.
//
// Egress model (identical to stoma): any explicit verify predicate and build
// work run network-sealed; the only external reach is Stem-mediated and bounded
// by the delegation grant's egress allow-list. Egress carries json:"-", so it
// is set only by the Stem's own call sites from an authorized grant and can
// never be decoded from caller input — a caller structurally cannot widen it.

// Seed growth lifecycle statuses.
const (
	// SeedStatusRunning is the durable opening status of a Seed-owned
	// Phytomer. It is the only continuation-eligible lifecycle state.
	SeedStatusRunning = "running"
	// SeedStatusSettling is the non-terminal fence acquired before terminal
	// accounting and any reviewable Fruit may be persisted. It is not
	// continuation-eligible.
	SeedStatusSettling = "settling"
	// SeedStatusSettled is the neutral terminal lifecycle state. It carries no
	// objective-success or objective-failure judgement.
	SeedStatusSettled = "settled"
	// SeedStatusSatisfied is a historical terminal value for rows written before
	// neutral lifecycle statuses were introduced.
	SeedStatusSatisfied = "satisfied"
	// SeedStatusExhausted is a historical terminal value for rows written before
	// neutral lifecycle statuses were introduced.
	SeedStatusExhausted = "exhausted"
	// SeedStatusWithered is a historical terminal value for rows written before
	// neutral lifecycle statuses were introduced.
	SeedStatusWithered = "withered"
	// SeedStatusFruitPublicationFailed is a historical terminal value for rows
	// written before neutral lifecycle statuses were introduced.
	SeedStatusFruitPublicationFailed = "fruit-publication-failed"
	// SeedFailureCategoryFruitPublication is the safe diagnostic category for a
	// failed managed Fruit publication.
	SeedFailureCategoryFruitPublication = "fruit-publication"

	// Seed execution outcomes describe only what the bounded execution did;
	// they do not imply that the natural-language objective was achieved.
	SeedExecutionOutcomeCompleted            = "completed"
	SeedExecutionOutcomeSproutFailed         = "sprout-failed"
	SeedExecutionOutcomeInfrastructureFailed = "infrastructure-failed"
	SeedExecutionOutcomeTimedOut             = "timed-out"
	SeedExecutionOutcomeBoundsExhausted      = "bounds-exhausted"
	SeedExecutionOutcomeBoundaryRefused      = "boundary-refused"

	// Seed verification outcomes. These distinguish a completed predicate from
	// a timeout or an inability to execute the verifier. They are not Seed
	// terminal statuses.
	SeedVerificationOutcomeNotRequested         = "not-requested"
	SeedVerificationOutcomePassed               = "passed"
	SeedVerificationOutcomePredicateFailed      = "predicate-failed"
	SeedVerificationOutcomeConfigurationInvalid = "configuration-invalid"
	SeedVerificationOutcomeInfrastructureFailed = "infrastructure-failed"
	SeedVerificationOutcomeTimedOut             = "timed-out"
)

// ValidSeedExecutionOutcome reports whether outcome belongs to the closed
// Core execution vocabulary. Empty remains valid for absent or unknowable
// historical/current evidence.
func ValidSeedExecutionOutcome(outcome string) bool {
	switch strings.TrimSpace(outcome) {
	case "", SeedExecutionOutcomeCompleted, SeedExecutionOutcomeSproutFailed,
		SeedExecutionOutcomeInfrastructureFailed, SeedExecutionOutcomeTimedOut,
		SeedExecutionOutcomeBoundsExhausted, SeedExecutionOutcomeBoundaryRefused:
		return true
	default:
		return false
	}
}

// ValidSeedVerificationOutcome reports whether outcome belongs to the closed
// Core verification vocabulary. Empty remains valid for absent or unknowable
// historical/current evidence.
func ValidSeedVerificationOutcome(outcome string) bool {
	switch strings.TrimSpace(outcome) {
	case "", SeedVerificationOutcomeNotRequested, SeedVerificationOutcomePassed,
		SeedVerificationOutcomePredicateFailed, SeedVerificationOutcomeConfigurationInvalid,
		SeedVerificationOutcomeInfrastructureFailed, SeedVerificationOutcomeTimedOut:
		return true
	default:
		return false
	}
}

// seedDefaultMaxIterations bounds the build/verify loop when the caller does
// not; seedMaximumMaxIterations caps what a caller may request. A Seed is a
// bounded intent — it is not an open-ended builder.
const (
	seedDefaultMaxIterations = 3
	seedMaximumMaxIterations = 10
	seedDefaultTimeout       = 15 * time.Minute
	seedMaximumTimeout       = time.Hour
)

// SeedGrowInput asks the Stem to grow a Seed toward Goal, optionally running
// Verify as an explicit deterministic convergence gate.
type SeedGrowInput struct {
	// Substrate is the absolute path or named substrate key of the target
	// workspace.
	Substrate string `json:"substrate"`
	// Goal is the natural-language intent handed to the sprout builder — the
	// "what to accomplish" (e.g. "make the failing tests pass").
	Goal string `json:"goal"`
	// Verify is an optional argv command used as an explicit deterministic
	// convergence gate. It runs directly inside a sealed Terrarium.
	Verify []string `json:"verify,omitempty"`
	// MaxIterations bounds how many build/verify passes the loop may take. The
	// default applies when zero; a request above the maximum is capped.
	MaxIterations int `json:"maxIterations,omitempty"`
	// TimeoutSeconds bounds the whole growth's wall-clock; the default applies
	// when zero and a request above the maximum is capped.
	TimeoutSeconds int `json:"timeoutSeconds,omitempty"`
	// Origin records which surface invoked the run (cli, mcp, rest).
	Origin string `json:"origin,omitempty"`
	// Detached asks Core to return the active Seed handle and Phytomer identity
	// after durable opening, and to grow in the background. Omitted or false
	// keeps the synchronous terminal SeedGrow behavior.
	Detached bool `json:"detached,omitempty"`
	// IdempotencyKey identifies one detached Seed open across caller retries.
	// It is optional for synchronous growth and required when Detached is true.
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
	// Egress is the authorized delegation grant's egress allow-list. It has no
	// JSON surface on purpose: only the Stem's own call sites populate it,
	// after the delegation authorizer has matched a grant, so no transport
	// input can ever widen egress (deny-all remains the default).
	Egress []string `json:"-"`
}

// SeedSpec is the fully resolved, transport-free Seed handed to the
// SeedOperations port.
type SeedSpec struct {
	Substrate     string
	Goal          string
	Verify        []string
	MaxIterations int
	Timeout       time.Duration
	Origin        string
	// Egress is the grant-supplied allow-list bounding Stem-mediated reach;
	// empty means deny-all.
	Egress []string
	// PhytomerID is the Stem-created canonical Phytomer for this Seed growth.
	PhytomerID string
}

// ErrSeedHistoryUnavailable is returned when async Seed ownership cannot be
// recorded because no persistence port is wired.
var ErrSeedHistoryUnavailable = errors.New("seed run history is not available")

// ErrSeedIdempotencyKeyRequired is returned when a detached Seed open has no
// caller-provided retry identity.
var ErrSeedIdempotencyKeyRequired = errors.New("detached seed.grow requires an idempotencyKey")

// ErrSeedIdempotencyConflict is returned when a Pollen reuses a detached Seed
// idempotency key for a different semantic request.
var ErrSeedIdempotencyConflict = errors.New("seed idempotency key was already used for a different request")

// ErrSeedGrowthInvalid is returned when a caller presents a SeedGrowth that
// the Stem did not issue, or one whose bound identity was substituted.
var ErrSeedGrowthInvalid = errors.New("seed growth is not a prepared Stem lifecycle")

// ErrSeedAccountingIncomplete is returned when opened Seed execution finished
// but terminal durable accounting did not complete. It is a typed lifecycle
// failure, not a run-error string.
var ErrSeedAccountingIncomplete = errors.New("seed terminal accounting did not complete")

// SeedLifecycleAccountingIncomplete is the Core-owned report kind for a
// detached (or opened) Seed whose executor exited without durable terminal
// accounting.
const SeedLifecycleAccountingIncomplete = "seed-accounting-incomplete"

// SeedLifecyclePreparationCleanupFailed reports that durable retry identity
// resolution succeeded but a losing, unaccepted Phytomer could not be pruned.
const SeedLifecyclePreparationCleanupFailed = "seed-preparation-cleanup-failed"

// SeedLifecycleReport is a transport-free, intent-free notice that a Seed
// lifecycle event occurred. Adapters may log identity; they must not add
// continued-intent plaintext.
type SeedLifecycleReport struct {
	PhytomerID string
	Handle     string
	Kind       string
}

// SeedGrowth is an opaque Stem-owned lifecycle envelope for one Seed growth.
// Only PrepareSeed can issue a valid envelope. GrowPreparedSeed and
// OpenPreparedSeed refuse construction, mutation, or substitution.
type SeedGrowth struct {
	token          string
	phytomerID     string
	pollen         string
	idempotencyKey string
	requestDigest  string
	spec           SeedSpec
}

// PhytomerID is the Stem-created execution/observation identity bound to this
// growth. Empty on a zero envelope that was not issued by PrepareSeed.
func (g SeedGrowth) PhytomerID() string { return g.phytomerID }

// Substrate is the Substrate bound at preparation. Empty on a zero envelope.
func (g SeedGrowth) Substrate() string { return g.spec.Substrate }

// Pollen is the authenticated Pollen bound at preparation. Empty when the
// growth is not delegated.
func (g SeedGrowth) Pollen() string { return g.pollen }

// Goal is the prepared intent. Empty on a zero envelope.
func (g SeedGrowth) Goal() string { return g.spec.Goal }

// preparedSeed is the Stem-side record of one issued SeedGrowth.
type preparedSeed struct {
	phytomerID     string
	pollen         string
	idempotencyKey string
	requestDigest  string
	spec           SeedSpec
	handle         string
	startedAt      time.Time
	opened         bool
	opening        bool
}

// SeedDispatch is the Stem-composed async accept contract: the durable handle
// together with the canonical Phytomer identity. Adapters encode it; they do
// not assemble the relation.
type SeedDispatch struct {
	Handle     string `json:"handle"`
	PhytomerID string `json:"phytomerId"`
	Status     string `json:"status"`
}

// SeedOpening is the transport-free opening ownership record the Stem persists
// before an async dispatch is accepted.
type SeedOpening struct {
	Handle         string
	PhytomerID     string
	Pollen         string
	Substrate      string
	Goal           string
	IdempotencyKey string
	RequestDigest  string
	Status         string
	StartedAt      time.Time
}

// SeedSettlement is the transport-free terminal Seed record.
type SeedSettlement struct {
	Handle                  string
	PhytomerID              string
	Pollen                  string
	Substrate               string
	Goal                    string
	Status                  string
	ExecutionOutcome        string
	VerificationOutcome     string
	Iterations              int
	Branch                  string
	Commit                  string
	Repository              string
	Workspace               string
	PublicationState        string
	CreatedAt               time.Time
	Diff                    string
	Logs                    string
	Error                   string
	PublicationDiagnostic   *SeedPublicationDiagnostic
	VerificationDiagnostics []SeedVerificationDiagnostic
	StartedAt               time.Time
	FinishedAt              time.Time
}

// SeedPublicationDiagnostic is the Core-owned, credential-free explanation of
// a managed Fruit publication failure. It preserves the execution verdict so a
// publication problem cannot be mistaken for a failed Sprout.
type SeedPublicationDiagnostic struct {
	FailureCategory string `json:"failureCategory"`
	ExecutionStatus string `json:"executionStatus"`
	Phase           string `json:"phase"`
	Outcome         string `json:"outcome"`
	RetrySafe       bool   `json:"retrySafe"`
	Message         string `json:"message"`
	RequestID       string `json:"requestId,omitempty"`
}

// SeedVerificationDiagnostic is the Core-owned, credential-free explanation of
// one completed Seed verification iteration. It records only bounded Stem
// facts: whether the predicate passed, failed, timed out, or could not run.
type SeedVerificationDiagnostic struct {
	Iteration int    `json:"iteration"`
	Outcome   string `json:"outcome"`
	ExitCode  *int   `json:"exitCode,omitempty"`
	TimedOut  bool   `json:"timedOut"`
	Message   string `json:"message,omitempty"`
}

// SeedPersistence is the injected durable-ownership port. Core composes the
// Seed/Phytomer/Pollen/Substrate relation; the port only records it. Core
// never imports historydb.
type SeedPersistence struct {
	FindOpening      func(ctx context.Context, pollen, idempotencyKey string) (SeedOpening, bool, error)
	RecordOpening    func(ctx context.Context, opening SeedOpening) error
	RecordSettlement func(ctx context.Context, settled SeedSettlement) error
}

// WithSeedPersistence wires the durable Seed-ownership port.
func (s *Service) WithSeedPersistence(p SeedPersistence) *Service {
	s.seedPersist = p
	return s
}

// WithSeedHandleMint replaces Core handle minting. Production leaves this
// unset so crypto/rand is used. Tests inject a deterministic or colliding seam.
func (s *Service) WithSeedHandleMint(mint func() (string, error)) *Service {
	s.newSeedHandle = mint
	return s
}

// WithSeedLifecycleReporter receives Core-owned Seed lifecycle failure
// reports. Production may leave this unset; tests inject a channel.
func (s *Service) WithSeedLifecycleReporter(report func(SeedLifecycleReport)) *Service {
	s.seedLifecycleReport = report
	return s
}

// SeedGrowResult is the reviewable outcome of a grown Seed — the Fruit the
// Pollinator inspects. It is presented for review; nothing is merged.
type SeedGrowResult struct {
	// Status is a lifecycle fact: running, settling, or settled. Historical
	// terminal values remain readable for compatibility.
	Status string `json:"status"`
	// ExecutionOutcome and VerificationOutcome are independent deterministic
	// facts. Empty means existing evidence cannot truthfully establish them.
	ExecutionOutcome    string `json:"executionOutcome,omitempty"`
	VerificationOutcome string `json:"verificationOutcome,omitempty"`
	// Iterations is how many build/verify passes ran.
	Iterations int `json:"iterations"`
	// PhytomerID is the Stem-created execution/observation identity for this
	// Seed growth. It is distinct from the async Seed handle.
	PhytomerID string `json:"phytomerId"`
	// Handle is the Core-minted durable Seed identity. Present only for
	// detached growth that has been durably opened; omitted on synchronous
	// terminal results.
	Handle string `json:"handle,omitempty"`
	// Branch is the reconciled branch the work landed on, for review.
	Branch string `json:"branch,omitempty"`
	// Commit is the independently identifiable Fruit commit SHA when Seed
	// execution actually produced one. Empty when the branch has no Seed change.
	Commit string `json:"commit,omitempty"`
	// Repository is the stable repository identity captured at Fruit creation.
	Repository string `json:"repository,omitempty"`
	// Workspace is a private local locator for later verification.
	Workspace string `json:"-"`
	// PublicationState is the closed Fruit publication vocabulary.
	PublicationState string `json:"publicationState,omitempty"`
	// CreatedAt is when the exact Fruit branch and commit were captured.
	CreatedAt time.Time `json:"createdAt,omitempty"`
	// Diff is the unified diff of the work, carried home for review (Phloem).
	Diff string `json:"diff,omitempty"`
	// Logs is the captured transcript/verify output (Xylem).
	Logs string `json:"logs,omitempty"`
	// PublicationDiagnostic is present only when managed Fruit publication
	// failed after Seed execution completed.
	PublicationDiagnostic *SeedPublicationDiagnostic `json:"publicationDiagnostic,omitempty"`
	// VerificationDiagnostics is one bounded diagnostic per completed
	// verification iteration. Absent when no verification ran.
	VerificationDiagnostics []SeedVerificationDiagnostic `json:"verificationDiagnostics,omitempty"`
}

// SeedOperations is the injection port for growing a Seed. Run may be nil, in
// which case the capability reports that it is not wired rather than acting
// until an execution port is provided.
type SeedOperations struct {
	// Run grows the Seed — build toward the goal, run the verify predicate in a
	// sealed Terrarium, iterate within bounds — and returns the reviewable
	// Fruit. Implementations own substrate resolution, the sprout lifecycle,
	// egress mediation, and worktree reconciliation.
	//
	// continuation is non-nil for every growth successfully opened through
	// OpenPreparedSeed. OpenPreparedSeed refuses if the per-run continuation
	// lifecycle is not wired. It is nil for ordinary synchronous SeedGrow;
	// that path must not create a durable opening or continuation ledger.
	Run func(ctx context.Context, spec SeedSpec, continuation *SeedContinuationLifecycle) (SeedGrowResult, error)
}

// WithSeed wires the Seed-growth execution port onto the Service and returns
// the Service for chaining.
func (s *Service) WithSeed(operations SeedOperations) *Service {
	s.seed = operations
	return s
}

// PrepareSeed validates the request and establishes exactly one canonical
// Phytomer for the Seed growth. Sync SeedGrow and async dispatch share this
// path so they cannot mint separate identities. It is not a governed command.
func (s *Service) PrepareSeed(ctx context.Context, in SeedGrowInput) (SeedGrowth, error) {
	if err := s.refuseRemoteGitExecution(CapSeedGrow); err != nil {
		return SeedGrowth{}, err
	}
	spec, err := resolveSeedSpec(in)
	if err != nil {
		return SeedGrowth{}, err
	}
	return s.prepareResolvedSeed(ctx, spec, strings.TrimSpace(in.IdempotencyKey), seedRequestDigest(spec))
}

func (s *Service) prepareResolvedSeed(ctx context.Context, spec SeedSpec, idempotencyKey, requestDigest string) (SeedGrowth, error) {
	// Mint before Phytomer creation so a crypto/rand failure cannot leave an
	// orphan session. An unused token after a later Initiate failure is never stored.
	token, err := s.mintPreparedSeedToken()
	if err != nil {
		return SeedGrowth{}, err
	}
	spec, err = s.bindSeedPhytomer(ctx, spec)
	if err != nil {
		return SeedGrowth{}, err
	}
	pollen := PollenFromContext(ctx)
	growth := SeedGrowth{
		token:          token,
		phytomerID:     spec.PhytomerID,
		pollen:         pollen,
		idempotencyKey: idempotencyKey,
		requestDigest:  requestDigest,
		spec:           spec,
	}
	s.seedMu.Lock()
	if s.preparedSeeds == nil {
		s.preparedSeeds = make(map[string]*preparedSeed)
	}
	s.preparedSeeds[token] = &preparedSeed{
		phytomerID:     spec.PhytomerID,
		pollen:         pollen,
		idempotencyKey: idempotencyKey,
		requestDigest:  requestDigest,
		spec:           spec,
	}
	s.seedMu.Unlock()
	return growth, nil
}

// GrowPreparedSeed executes a SeedGrowth issued by PrepareSeed. Substituting
// another Phytomer, Substrate, Pollen, or spec fails closed. It is not a
// governed command.
func (s *Service) GrowPreparedSeed(ctx context.Context, growth SeedGrowth) (SeedGrowResult, error) {
	lease, err := s.admitWork()
	if err != nil {
		return SeedGrowResult{}, err
	}
	defer lease.release()
	return s.growPreparedSeed(ctx, growth)
}

func (s *Service) growPreparedSeed(ctx context.Context, growth SeedGrowth) (SeedGrowResult, error) {
	if err := s.refuseRemoteGitExecution(CapSeedGrow); err != nil {
		return SeedGrowResult{}, err
	}
	if s.seed.Run == nil {
		return SeedGrowResult{}, fmt.Errorf("seed.grow is not wired: construct the Core with WithSeed(SeedOperations{Run: …})")
	}
	spec, pollen, handle, started, opened, err := s.takePreparedSeed(ctx, growth)
	if err != nil {
		return SeedGrowResult{}, err
	}
	var lifecycle *SeedContinuationLifecycle
	if opened {
		if err := s.openedContinuationLifecycleWired(); err != nil {
			return SeedGrowResult{}, err
		}
		lifecycle = s.newOpenedSeedContinuationLifecycle(ContinuationTarget{
			PhytomerID: spec.PhytomerID,
			Handle:     handle,
			Pollen:     pollen,
			Substrate:  spec.Substrate,
			Status:     SeedStatusRunning,
		})
		if lifecycle == nil {
			return SeedGrowResult{}, ErrContinuationNotWired
		}
	}
	result, err := s.seed.Run(ctx, spec, lifecycle)
	result.PhytomerID = spec.PhytomerID
	if SeedStatusIsTerminal(result.Status) {
		// A SeedOperations implementation may still return a historical terminal
		// status. New settlement writes use only the neutral lifecycle value.
		result.Status = SeedStatusSettled
	}
	publicationFailed := err != nil && result.PublicationDiagnostic != nil && result.PublicationDiagnostic.FailureCategory == SeedFailureCategoryFruitPublication
	if publicationFailed {
		result.Status = SeedStatusSettled
		result.Branch = ""
		result.Commit = ""
		result.Repository = ""
		result.Workspace = ""
		result.PublicationState = ""
		result.CreatedAt = time.Time{}
	}
	if opened {
		return s.finalizeOpenedSeed(ctx, lifecycle, spec, pollen, handle, started, result, err, publicationFailed)
	}
	return result, err
}

func (s *Service) finalizeOpenedSeed(ctx context.Context, lifecycle *SeedContinuationLifecycle, spec SeedSpec, pollen, handle string, started time.Time, result SeedGrowResult, runErr error, publicationFailed bool) (SeedGrowResult, error) {
	persistCtx, cancel := seedFinalizationContext(ctx)
	defer cancel()
	settled := composeOpenedSeedSettlement(spec, pollen, handle, started, result, runErr, publicationFailed)
	executionFailed := result.ExecutionOutcome != "" && result.ExecutionOutcome != SeedExecutionOutcomeCompleted
	if runErr == nil && !publicationFailed && !executionFailed && result.Status == SeedStatusSettled {
		if err := lifecycle.CompleteSuccessfulSettlement(persistCtx, settled); err != nil {
			result.Status = SeedStatusSettling
			s.noteSeedAccountingIncomplete(lifecycle.Target())
			return result, fmt.Errorf("%w: %w", ErrSeedAccountingIncomplete, err)
		}
		return result, nil
	}
	account, err := lifecycle.AccountTerminalFailure(persistCtx, settled)
	if err != nil {
		result.Status = SeedStatusSettling
		s.noteSeedAccountingIncomplete(lifecycle.Target())
		return result, fmt.Errorf("%w: %w", ErrSeedAccountingIncomplete, err)
	}
	if account.UnresolvedFailed > 0 {
		return result, ErrContinuationUndeliverable
	}
	return result, runErr
}

func composeOpenedSeedSettlement(spec SeedSpec, pollen, handle string, started time.Time, result SeedGrowResult, runErr error, publicationFailed bool) SeedSettlement {
	settled := SeedSettlement{
		Handle:                  handle,
		PhytomerID:              spec.PhytomerID,
		Pollen:                  pollen,
		Substrate:               spec.Substrate,
		Goal:                    spec.Goal,
		StartedAt:               started,
		FinishedAt:              time.Now().UTC(),
		Iterations:              result.Iterations,
		ExecutionOutcome:        result.ExecutionOutcome,
		VerificationOutcome:     result.VerificationOutcome,
		Diff:                    result.Diff,
		Logs:                    result.Logs,
		VerificationDiagnostics: CopySeedVerificationDiagnostics(result.VerificationDiagnostics),
	}
	if publicationFailed {
		settled.Status = SeedStatusSettled
		settled.Branch = ""
		settled.Commit = ""
		settled.Repository = ""
		settled.Workspace = ""
		settled.PublicationState = ""
		settled.CreatedAt = time.Time{}
		copied := *result.PublicationDiagnostic
		settled.PublicationDiagnostic = &copied
		settled.Error = copied.Message
		return settled
	}
	if runErr != nil {
		settled.Status = SeedStatusSettled
		if errors.Is(runErr, ErrContinuationUndeliverable) {
			settled.Error = ErrContinuationUndeliverable.Error()
		} else {
			settled.Error = runErr.Error()
		}
		return settled
	}
	settled.Status = result.Status
	settled.Branch = result.Branch
	settled.Commit = result.Commit
	settled.Repository = result.Repository
	settled.Workspace = result.Workspace
	settled.PublicationState = result.PublicationState
	settled.CreatedAt = result.CreatedAt
	return settled
}

const seedFinalizationTimeout = 15 * time.Second

func seedFinalizationContext(ctx context.Context) (context.Context, context.CancelFunc) {
	base := context.Background()
	if ctx != nil {
		base = context.WithoutCancel(ctx)
	}
	return context.WithTimeout(base, seedFinalizationTimeout)
}

// OpenPreparedSeed records durable Seed ownership from a Stem-issued growth
// before detached dispatch is accepted. Core always mints the handle;
// Phytomer, Pollen, and Substrate come only from the envelope.
func (s *Service) OpenPreparedSeed(ctx context.Context, growth SeedGrowth) (SeedDispatch, error) {
	if err := s.refuseRemoteGitExecution(CapSeedGrow); err != nil {
		return SeedDispatch{}, err
	}
	if strings.TrimSpace(growth.idempotencyKey) == "" {
		return SeedDispatch{}, ErrSeedIdempotencyKeyRequired
	}
	if strings.TrimSpace(growth.requestDigest) == "" {
		return SeedDispatch{}, fmt.Errorf("%w: request digest is missing", ErrSeedGrowthInvalid)
	}
	if s.seedPersist.RecordOpening == nil {
		return SeedDispatch{}, ErrSeedHistoryUnavailable
	}
	handle, err := s.mintSeedHandle()
	if err != nil {
		return SeedDispatch{}, err
	}
	if err := s.openedContinuationLifecycleWired(); err != nil {
		return SeedDispatch{}, err
	}
	s.seedMu.Lock()
	rec, err := s.lookupPreparedSeedLocked(growth)
	if err != nil {
		s.seedMu.Unlock()
		return SeedDispatch{}, err
	}
	if rec.opened || rec.opening {
		s.seedMu.Unlock()
		return SeedDispatch{}, fmt.Errorf("%w: already opened", ErrSeedGrowthInvalid)
	}
	rec.opening = true
	phytomerID := rec.phytomerID
	opening := SeedOpening{
		Handle:         handle,
		PhytomerID:     rec.phytomerID,
		Pollen:         rec.pollen,
		Substrate:      rec.spec.Substrate,
		Goal:           rec.spec.Goal,
		IdempotencyKey: rec.idempotencyKey,
		RequestDigest:  rec.requestDigest,
		Status:         SeedStatusRunning,
		StartedAt:      time.Now().UTC(),
	}
	s.seedMu.Unlock()

	if err := s.seedPersist.RecordOpening(ctx, opening); err != nil {
		s.seedMu.Lock()
		rec.opening = false
		s.seedMu.Unlock()
		return SeedDispatch{}, err
	}

	s.seedMu.Lock()
	rec.handle = handle
	rec.startedAt = opening.StartedAt
	rec.opened = true
	rec.opening = false
	s.seedMu.Unlock()
	return SeedDispatch{
		Handle:     handle,
		PhytomerID: phytomerID,
		Status:     SeedStatusRunning,
	}, nil
}

// SeedGrow validates the request, prepares a canonical Phytomer, and grows
// that prepared envelope. Bounds are clamped to Stem-owned caps here, so a
// caller can only ever narrow — never widen — what a grant already permits.
func (s *Service) SeedGrow(ctx context.Context, in SeedGrowInput) (SeedGrowResult, error) {
	lease, err := s.admitWork()
	if err != nil {
		return SeedGrowResult{}, err
	}
	defer lease.release()
	if err := s.refuseRemoteGitExecution(CapSeedGrow); err != nil {
		return SeedGrowResult{}, err
	}
	if s.seed.Run == nil {
		return SeedGrowResult{}, fmt.Errorf("seed.grow is not wired: construct the Core with WithSeed(SeedOperations{Run: …})")
	}
	if in.Detached {
		return s.growDetachedSeed(ctx, in, lease)
	}
	growth, err := s.PrepareSeed(ctx, in)
	if err != nil {
		return SeedGrowResult{}, err
	}
	return s.growPreparedSeed(ctx, growth)
}

// growDetachedSeed serializes detached opens in this Service and checks the
// durable identity before it creates a Phytomer. HistoryDB's unique index is
// still the cross-process backstop; an insert loser resolves the winning row
// and never starts its own execution.
func (s *Service) growDetachedSeed(ctx context.Context, in SeedGrowInput, lease *workLease) (SeedGrowResult, error) {
	s.seedOpenMu.Lock()
	defer s.seedOpenMu.Unlock()

	idempotencyKey := strings.TrimSpace(in.IdempotencyKey)
	if idempotencyKey == "" {
		return SeedGrowResult{}, ErrSeedIdempotencyKeyRequired
	}
	if err := s.openedContinuationLifecycleWired(); err != nil {
		return SeedGrowResult{}, err
	}
	if s.seedPersist.FindOpening == nil || s.seedPersist.RecordOpening == nil {
		return SeedGrowResult{}, ErrSeedHistoryUnavailable
	}

	spec, err := resolveSeedSpec(in)
	if err != nil {
		return SeedGrowResult{}, err
	}
	pollen := PollenFromContext(ctx)
	digest := seedRequestDigest(spec)
	opening, found, err := s.seedPersist.FindOpening(ctx, pollen, idempotencyKey)
	if err != nil {
		return SeedGrowResult{}, fmt.Errorf("find detached Seed opening: %w", err)
	}
	if found {
		return replaySeedOpening(opening, digest)
	}

	growth, err := s.prepareResolvedSeed(ctx, spec, idempotencyKey, digest)
	if err != nil {
		return SeedGrowResult{}, err
	}
	result, err := s.startDetachedSeed(ctx, growth, lease)
	if err == nil {
		return result, nil
	}

	// A unique-key failure can race with another Stem process. Re-read durable
	// state after any failed insert: only a matching winner is a successful
	// replay; other persistence failures remain failures.
	recoveryCtx, cancelRecovery := seedFinalizationContext(ctx)
	winner, found, lookupErr := s.seedPersist.FindOpening(recoveryCtx, pollen, idempotencyKey)
	cancelRecovery()
	if lookupErr != nil {
		return SeedGrowResult{}, errors.Join(err, fmt.Errorf("resolve detached Seed opening race: %w", lookupErr))
	}
	if found {
		result, replayErr := replaySeedOpening(winner, digest)
		if replayErr != nil {
			if winner.PhytomerID != growth.phytomerID {
				if cleanupErr := s.discardPreparedSeed(growth); cleanupErr != nil {
					s.reportSeedLifecycle(SeedLifecycleReport{
						PhytomerID: growth.phytomerID,
						Kind:       SeedLifecyclePreparationCleanupFailed,
					})
				}
			}
			return SeedGrowResult{}, replayErr
		}
		if winner.PhytomerID == growth.phytomerID {
			if err := s.adoptDurableSeedOpening(growth, winner); err != nil {
				return SeedGrowResult{}, fmt.Errorf("adopt durably accepted detached Seed opening: %w", err)
			}
			return s.launchDetachedSeed(ctx, growth, winner, lease), nil
		}
		if winner.PhytomerID != growth.phytomerID {
			if cleanupErr := s.discardPreparedSeed(growth); cleanupErr != nil {
				s.reportSeedLifecycle(SeedLifecycleReport{
					PhytomerID: growth.phytomerID,
					Kind:       SeedLifecyclePreparationCleanupFailed,
				})
			}
		}
		return result, nil
	}
	if cleanupErr := s.discardPreparedSeed(growth); cleanupErr != nil {
		return SeedGrowResult{}, errors.Join(err, fmt.Errorf("discard failed detached Seed preparation: %w", cleanupErr))
	}
	return SeedGrowResult{}, err
}

func (s *Service) reportSeedLifecycle(report SeedLifecycleReport) {
	if s == nil {
		return
	}
	s.seedMu.Lock()
	reporter := s.seedLifecycleReport
	s.seedMu.Unlock()
	if reporter != nil {
		reporter(report)
	}
}

// adoptDurableSeedOpening completes the local envelope after a persistence
// port reports an ambiguous error but a lookup proves this exact prepared
// Phytomer was durably accepted. A competing opening has a different
// PhytomerID and is never adopted or launched by this request.
func (s *Service) adoptDurableSeedOpening(growth SeedGrowth, opening SeedOpening) error {
	s.seedMu.Lock()
	defer s.seedMu.Unlock()
	rec, err := s.lookupPreparedSeedLocked(growth)
	if err != nil {
		return err
	}
	if rec.opened || rec.opening {
		return fmt.Errorf("%w: durable opening cannot be adopted in its current state", ErrSeedGrowthInvalid)
	}
	if opening.PhytomerID != rec.phytomerID || opening.Pollen != rec.pollen ||
		opening.IdempotencyKey != rec.idempotencyKey || opening.RequestDigest != rec.requestDigest {
		return fmt.Errorf("%w: durable opening identity does not match the prepared Seed", ErrSeedGrowthInvalid)
	}
	rec.handle = opening.Handle
	rec.startedAt = opening.StartedAt
	rec.opened = true
	return nil
}

// discardPreparedSeed removes the losing request's unaccepted envelope and
// Phytomer after a failed durable open. It must not be used when durable state
// points at that same Phytomer: an ambiguous storage error may have committed
// this request's opening despite returning an error.
func (s *Service) discardPreparedSeed(growth SeedGrowth) error {
	if s == nil {
		return nil
	}
	s.seedMu.Lock()
	rec, ok := s.preparedSeeds[growth.token]
	if !ok || rec == nil || rec.phytomerID != growth.phytomerID {
		s.seedMu.Unlock()
		return nil
	}
	if rec.opened {
		s.seedMu.Unlock()
		return nil
	}
	delete(s.preparedSeeds, growth.token)
	phytomerID := rec.phytomerID
	s.seedMu.Unlock()

	cleanupCtx, cancel := context.WithTimeout(context.Background(), seedFinalizationTimeout)
	defer cancel()
	if err := s.sessions.Prune(cleanupCtx, phytomerID); err != nil {
		return err
	}
	return nil
}

func replaySeedOpening(opening SeedOpening, requestDigest string) (SeedGrowResult, error) {
	if opening.RequestDigest != requestDigest {
		return SeedGrowResult{}, ErrSeedIdempotencyConflict
	}
	if strings.TrimSpace(opening.Handle) == "" || strings.TrimSpace(opening.PhytomerID) == "" || strings.TrimSpace(opening.Status) == "" {
		return SeedGrowResult{}, fmt.Errorf("durable detached Seed opening is incomplete")
	}
	return SeedGrowResult{Handle: opening.Handle, PhytomerID: opening.PhytomerID, Status: opening.Status}, nil
}

// startDetachedSeed durably opens a prepared growth, launches bounded
// background GrowPreparedSeed, and returns the active handle only after
// opening has been recorded. Request cancellation after that opening must
// not cancel the accepted growth.
func (s *Service) startDetachedSeed(ctx context.Context, growth SeedGrowth, lease *workLease) (SeedGrowResult, error) {
	dispatch, err := s.OpenPreparedSeed(ctx, growth)
	if err != nil {
		return SeedGrowResult{}, err
	}
	return s.launchDetachedSeed(ctx, growth, SeedOpening{
		Handle: dispatch.Handle, PhytomerID: dispatch.PhytomerID, Status: dispatch.Status,
	}, lease), nil
}

func (s *Service) launchDetachedSeed(ctx context.Context, growth SeedGrowth, opening SeedOpening, lease *workLease) SeedGrowResult {
	bgCtx := context.Background()
	if ctx != nil {
		bgCtx = context.WithoutCancel(ctx)
	}
	lease.retain()
	go func() {
		defer lease.release()
		if _, growErr := s.growPreparedSeed(bgCtx, growth); errors.Is(growErr, ErrSeedAccountingIncomplete) {
			// finalizeOpenedSeed already quarantined and reported.
			return
		}
	}()
	return SeedGrowResult{
		Handle:     opening.Handle,
		PhytomerID: opening.PhytomerID,
		Status:     opening.Status,
	}
}

func resolveSeedSpec(in SeedGrowInput) (SeedSpec, error) {
	if strings.TrimSpace(in.Substrate) == "" {
		return SeedSpec{}, fmt.Errorf("substrate is required")
	}
	if strings.TrimSpace(in.Goal) == "" {
		return SeedSpec{}, fmt.Errorf("goal is required (the intent handed to the builder)")
	}
	// Argument tokens pass through verbatim (a token may legitimately carry
	// whitespace); only the executable token must be non-blank.
	verify := append([]string(nil), in.Verify...)
	if len(verify) > 0 && strings.TrimSpace(verify[0]) == "" {
		return SeedSpec{}, fmt.Errorf("verify executable must not be blank")
	}
	if in.MaxIterations < 0 {
		return SeedSpec{}, fmt.Errorf("maxIterations must not be negative")
	}
	if in.TimeoutSeconds < 0 {
		return SeedSpec{}, fmt.Errorf("timeoutSeconds must not be negative")
	}

	maxIterations := seedDefaultMaxIterations
	if in.MaxIterations > 0 {
		maxIterations = in.MaxIterations
	}
	if maxIterations > seedMaximumMaxIterations {
		maxIterations = seedMaximumMaxIterations
	}

	timeout := seedDefaultTimeout
	if in.TimeoutSeconds > 0 {
		maxSeconds := int(seedMaximumTimeout / time.Second)
		if in.TimeoutSeconds >= maxSeconds {
			timeout = seedMaximumTimeout
		} else {
			timeout = time.Duration(in.TimeoutSeconds) * time.Second
		}
	}
	if timeout > seedMaximumTimeout {
		timeout = seedMaximumTimeout
	}

	return SeedSpec{
		Substrate:     strings.TrimSpace(in.Substrate),
		Goal:          strings.TrimSpace(in.Goal),
		Verify:        verify,
		MaxIterations: maxIterations,
		Timeout:       timeout,
		Origin:        in.Origin,
		Egress:        append([]string(nil), in.Egress...),
	}, nil
}

func seedRequestDigest(spec SeedSpec) string {
	h := sha256.New()
	writeDigestString(h, "opentendril/seed.grow/semantic-request/v1")
	writeDigestString(h, spec.Substrate)
	writeDigestString(h, spec.Goal)
	writeDigestUint64(h, uint64(len(spec.Verify)))
	for _, arg := range spec.Verify {
		writeDigestString(h, arg)
	}
	writeDigestUint64(h, uint64(int64(spec.MaxIterations)))
	writeDigestUint64(h, uint64(int64(spec.Timeout)))
	return hex.EncodeToString(h.Sum(nil))
}

func writeDigestString(dst interface{ Write([]byte) (int, error) }, value string) {
	writeDigestUint64(dst, uint64(len(value)))
	_, _ = dst.Write([]byte(value))
}

func writeDigestUint64(dst interface{ Write([]byte) (int, error) }, value uint64) {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], value)
	_, _ = dst.Write(encoded[:])
}

func (s *Service) bindSeedPhytomer(ctx context.Context, spec SeedSpec) (SeedSpec, error) {
	if s.sessions == nil {
		return SeedSpec{}, fmt.Errorf("seed.grow requires a phytomer session manager")
	}
	sess, err := s.sessions.Initiate(ctx, spec.Origin, session.Preferences{Substrate: spec.Substrate})
	if err != nil {
		return SeedSpec{}, fmt.Errorf("establish seed phytomer: %w", err)
	}
	spec.PhytomerID = sess.ID
	return spec, nil
}

func (s *Service) mintPreparedSeedToken() (string, error) {
	if s != nil && s.newPreparedSeedToken != nil {
		return s.newPreparedSeedToken()
	}
	return generatePreparedSeedToken()
}

func (s *Service) noteSeedAccountingIncomplete(target ContinuationTarget) {
	phytomerID := strings.TrimSpace(target.PhytomerID)
	handle := strings.TrimSpace(target.Handle)
	if phytomerID == "" {
		return
	}
	s.seedMu.Lock()
	if s.quarantinedPhytomers == nil {
		s.quarantinedPhytomers = make(map[string]struct{})
	}
	s.quarantinedPhytomers[phytomerID] = struct{}{}
	reporter := s.seedLifecycleReport
	s.seedMu.Unlock()
	if reporter != nil {
		reporter(SeedLifecycleReport{
			PhytomerID: phytomerID,
			Handle:     handle,
			Kind:       SeedLifecycleAccountingIncomplete,
		})
	}
}

func (s *Service) phytomerAccountingIncomplete(phytomerID string) bool {
	if s == nil {
		return false
	}
	s.seedMu.Lock()
	defer s.seedMu.Unlock()
	_, ok := s.quarantinedPhytomers[strings.TrimSpace(phytomerID)]
	return ok
}

func (s *Service) mintSeedHandle() (string, error) {
	if s != nil && s.newSeedHandle != nil {
		return s.newSeedHandle()
	}
	return generateSeedHandle()
}

func generateSeedHandle() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("mint seed handle: %w", err)
	}
	return "seed-" + hex.EncodeToString(buf), nil
}

func generatePreparedSeedToken() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("prepare seed: mint lifecycle token: %w", err)
	}
	return "seed-growth-" + hex.EncodeToString(buf), nil
}

func (s *Service) lookupPreparedSeed(growth SeedGrowth) (*preparedSeed, error) {
	if s == nil {
		return nil, ErrSeedGrowthInvalid
	}
	s.seedMu.Lock()
	defer s.seedMu.Unlock()
	return s.lookupPreparedSeedLocked(growth)
}

func (s *Service) lookupPreparedSeedLocked(growth SeedGrowth) (*preparedSeed, error) {
	if strings.TrimSpace(growth.token) == "" {
		return nil, ErrSeedGrowthInvalid
	}
	rec, ok := s.preparedSeeds[growth.token]
	if !ok || rec == nil {
		return nil, ErrSeedGrowthInvalid
	}
	if err := preparedSeedMatches(growth, rec); err != nil {
		return nil, err
	}
	return rec, nil
}

func (s *Service) takePreparedSeed(ctx context.Context, growth SeedGrowth) (spec SeedSpec, pollen, handle string, started time.Time, opened bool, err error) {
	if s == nil {
		return SeedSpec{}, "", "", time.Time{}, false, ErrSeedGrowthInvalid
	}
	s.seedMu.Lock()
	defer s.seedMu.Unlock()
	rec, err := s.lookupPreparedSeedLocked(growth)
	if err != nil {
		return SeedSpec{}, "", "", time.Time{}, false, err
	}
	if rec.opening {
		return SeedSpec{}, "", "", time.Time{}, false, fmt.Errorf("%w: durable opening is not complete", ErrSeedGrowthInvalid)
	}
	if PollenFromContext(ctx) != rec.pollen {
		return SeedSpec{}, "", "", time.Time{}, false, fmt.Errorf("%w: pollen does not match the prepared growth", ErrSeedGrowthInvalid)
	}
	spec = rec.spec
	pollen = rec.pollen
	handle = rec.handle
	started = rec.startedAt
	opened = rec.opened
	delete(s.preparedSeeds, growth.token)
	return spec, pollen, handle, started, opened, nil
}

func preparedSeedMatches(growth SeedGrowth, rec *preparedSeed) error {
	if rec == nil {
		return ErrSeedGrowthInvalid
	}
	if growth.phytomerID != rec.phytomerID || rec.spec.PhytomerID != rec.phytomerID || growth.spec.PhytomerID != rec.phytomerID {
		return fmt.Errorf("%w: phytomer substitution is refused", ErrSeedGrowthInvalid)
	}
	if growth.pollen != rec.pollen {
		return fmt.Errorf("%w: pollen substitution is refused", ErrSeedGrowthInvalid)
	}
	if growth.idempotencyKey != rec.idempotencyKey || growth.requestDigest != rec.requestDigest {
		return fmt.Errorf("%w: retry identity substitution is refused", ErrSeedGrowthInvalid)
	}
	if !seedSpecsEqual(growth.spec, rec.spec) {
		return fmt.Errorf("%w: seed substitution is refused", ErrSeedGrowthInvalid)
	}
	return nil
}

func seedSpecsEqual(a, b SeedSpec) bool {
	return a.Substrate == b.Substrate &&
		a.Goal == b.Goal &&
		a.MaxIterations == b.MaxIterations &&
		a.Timeout == b.Timeout &&
		a.Origin == b.Origin &&
		a.PhytomerID == b.PhytomerID &&
		stringSlicesEqual(a.Verify, b.Verify) &&
		stringSlicesEqual(a.Egress, b.Egress)
}

// CopySeedVerificationDiagnostics copies a verification diagnostic slice,
// including exit-code pointers, so persistence and observation cannot share
// mutable backing with the execution result.
func CopySeedVerificationDiagnostics(src []SeedVerificationDiagnostic) []SeedVerificationDiagnostic {
	if len(src) == 0 {
		return nil
	}
	out := make([]SeedVerificationDiagnostic, len(src))
	copy(out, src)
	for i := range src {
		if src[i].ExitCode != nil {
			code := *src[i].ExitCode
			out[i].ExitCode = &code
		}
	}
	return out
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// seedCapabilities declares the seed family's registry entry, bound to this
// Service's typed method — identical in shape to the stoma family. The
// egress allow-list deliberately has no place in this schema: it is grant
// material, supplied only by the Stem's own call sites.
func (s *Service) seedCapabilities() []Capability {
	return []Capability{
		{
			Name:        CapSeedGrow,
			Description: "Grow a Seed toward a goal within iteration/time bounds, optionally using an explicit command-verification gate. Reports execution and verification facts independently and returns Fruit for review; nothing is merged.",
			InputSchema: schemaObject(map[string]any{
				"substrate": stringProp("The absolute path or named substrate key for the target repository workspace."),
				"goal":      stringProp("The intent handed to the builder — what the Seed must accomplish."),
				"verify": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "Optional argv vector used as an explicit convergence gate; run directly (never through a shell) inside the sealed terrarium.",
				},
				"maxIterations":  map[string]any{"type": "integer", "description": "Maximum build/verify passes (default 3, maximum 10)."},
				"timeoutSeconds": map[string]any{"type": "integer", "description": "Whole-growth wall-clock bound in seconds (default 900, maximum 3600)."},
				"origin":         stringProp("Interaction origin recorded on the run (cli, mcp, rest)."),
				"detached":       map[string]any{"type": "boolean", "description": "When true, return the active handle and Phytomer identity after durable opening and grow in the background. Requires idempotencyKey. Default false: block until the Seed is terminal."},
				"idempotencyKey": stringProp("Caller retry identity for detached Seed opens. Required when detached is true; reuse the same key to recover the accepted handle and Phytomer."),
			}, []string{"substrate", "goal"}),
			Invoke: func(ctx context.Context, input map[string]any) (any, error) {
				var in SeedGrowInput
				if err := decodeInput(input, &in); err != nil {
					return nil, err
				}
				return s.SeedGrow(ctx, in)
			},
		},
	}
}
