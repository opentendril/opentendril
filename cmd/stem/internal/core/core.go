// Package core is the single, transport-free service that owns the Stem's shared
// command capabilities. The CLI, MCP and REST surfaces are thin adapters that
// translate their transport to and from this package and MUST NOT contain
// business logic. The litmus test for a capability belonging here: it must be
// invokable with zero HTTP, CLI or MCP types in scope.
//
// The parity tests assert that every governed capability is projected identically
// by all three surfaces. plasmid.sign and the mesh key-management commands are
// deliberately ungoverned. See plasmid.go and mesh.go.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/opentendril/opentendril/cmd/stem/internal/session"
)

// ErrNotFound is the transport-neutral sentinel returned when a capability
// targets a session that does not exist. Adapters map it to their own
// not-found signal (HTTP 404, an MCP error, a CLI message).
var ErrNotFound = errors.New("session not found")

// Core is the capability service every interface adapter routes through. Every
// method is expressible with plain domain types only. No net/http, no MCP,
// no CLI types appear in any signature.
type Core interface {
	CreateSession(ctx context.Context, in CreateSessionInput) (session.Phytomer, error)
	ListSessions(ctx context.Context) ([]session.Phytomer, error)
	GetSession(ctx context.Context, in GetSessionInput) (session.Phytomer, error)
	UpdateSessionPreferences(ctx context.Context, in UpdateSessionInput) (session.Phytomer, error)
	DeleteSession(ctx context.Context, in DeleteSessionInput) error
	SessionHistory(ctx context.Context, in SessionHistoryInput) ([]session.Message, error)
	// ContinuePhytomer is the governed phytomer.continue command: accept
	// continued intent for an active Seed-owned Phytomer. Authoritative
	// Pollen comes from trusted context; Substrate is resolved from Stem-owned
	// Seed state.
	ContinuePhytomer(ctx context.Context, in ContinuationInput) (ContinuationResult, error)
	// ResolveDelegationRequest composes the transport-free DelegationRequest
	// for one governed delegated invocation. Pollen comes from trusted
	// context, never capability args. Substrate is taken from the capability
	// input for explicit-Substrate commands, and from Stem-owned Seed state
	// for phytomer.continue.
	ResolveDelegationRequest(ctx context.Context, operationClass string, input map[string]any) (DelegationRequest, error)

	// Genome family. Reading is pure filesystem work;
	// reduce/evolve run through the injected GenomeOperations execution port.
	GenomeView(ctx context.Context) ([]GenomeSeed, error)
	GenomeReduce(ctx context.Context) (string, error)
	GenomeEvolve(ctx context.Context) (string, error)

	// Plasmid family. Listing is pure filesystem work;
	// injection runs through the injected PlasmidOperations execution port.
	PlasmidList(ctx context.Context) ([]string, error)
	PlasmidInject(ctx context.Context, in PlasmidInjectInput) (PlasmidInjection, error)

	// Substrate-grafting family. Both operations run
	// through the injected MeshOperations execution port.
	MeshGraft(ctx context.Context, in MeshGraftInput) (MeshDelegation, error)
	MeshPromote(ctx context.Context, in MeshPromoteInput) (MeshPromotion, error)
	// Mesh trait governance family. Listing and moderation run
	// through the injected MeshOperations execution port.
	MeshTraitList(ctx context.Context, in MeshTraitListInput) (MeshTraitListOutput, error)
	MeshTraitAccept(ctx context.Context, in MeshTraitAcceptInput) (MeshTraitAcceptOutput, error)
	MeshTraitReject(ctx context.Context, in MeshTraitRejectInput) (MeshTraitRejectOutput, error)

	// Sequence family. Both operations run through the
	// injected SequenceOperations execution port.
	SequenceList(ctx context.Context) ([]string, error)
	SequenceRun(ctx context.Context, in SequenceRunInput) (SequenceRunResult, error)
	// Sprout/run family. Runs through the injected
	// SproutOperations execution port.
	SproutRun(ctx context.Context, in SproutRunInput) (SproutRunResult, error)
	// Stoma family: one bounded command in a sealed Terrarium, the
	// minimal delegable operation-class. Runs through the injected
	// StomaOperations execution port.
	StomaPass(ctx context.Context, in StomaPassInput) (StomaPassResult, error)
	// Seed family: grow a Seed (a bounded intent) to Fruit, building toward a
	// goal and iterating until a verify predicate passes, within iteration/time
	// bounds. Runs through the injected SeedOperations execution port.
	SeedGrow(ctx context.Context, in SeedGrowInput) (SeedGrowResult, error)
	// PrepareSeed, GrowPreparedSeed, and OpenPreparedSeed are Stem-internal
	// Seed lifecycle methods. They are not governed Pollinator commands.
	PrepareSeed(ctx context.Context, in SeedGrowInput) (SeedGrowth, error)
	GrowPreparedSeed(ctx context.Context, growth SeedGrowth) (SeedGrowResult, error)
	OpenPreparedSeed(ctx context.Context, growth SeedGrowth) (SeedDispatch, error)
	// ObservePhytomer is the transport-free current-state view of one
	// Seed-owned Phytomer. It is not a governed Pollinator command. Safety
	// projection, specifically which persisted fields may be released, is owned here.
	ObservePhytomer(ctx context.Context, phytomerID string) (PhytomerObservation, error)
	// ObserveFruitInventory is the transport-free Botanist view of persisted
	// Fruit joined with factual Git/forge evidence. It is not a governed
	// Pollinator command and does not mutate execution or repository state.
	ObserveFruitInventory(ctx context.Context) (FruitInventory, error)
	// Git family: commit a substrate's workspace under its configured commit
	// identity, the lowest rung of the delegated-execution ladder. Runs
	// through the injected GitOperations execution port.
	GitCommit(ctx context.Context, in GitCommitInput) (GitCommitResult, error)
	// GitApply deterministically applies an exact bounded patch to the
	// caller's existing clean isolated workspace. Runs through GitOperations.
	GitApply(ctx context.Context, in GitApplyInput) (GitApplyResult, error)
	// GitFetch refreshes only the configured Substrate's remote branch-tracking
	// refs through Stem-held transport authority. It never changes local work.
	GitFetch(ctx context.Context, in GitFetchInput) (GitFetchResult, error)
	// GitContinue advances only an existing, verified delegated feature
	// workspace to the exact remote branch requested by the Pollinator.
	GitContinue(ctx context.Context, in GitContinueInput) (GitContinueResult, error)
	// GitPush pushes a substrate's branch to its remote using the substrate's
	// configured credential; the push runs on the Stem, never inside a sealed
	// Sprout. Runs through the injected GitOperations execution port.
	GitPush(ctx context.Context, in GitPushInput) (GitPushResult, error)
	// GitPRUpdate changes explicitly supplied pull-request metadata through the
	// configured Substrate's GitHub credential. It never changes refs or review
	// disposition beyond draft/ready state.
	GitPRUpdate(ctx context.Context, in GitPRUpdateInput) (GitPRUpdateResult, error)
	// GitPR opens a pull request for a substrate's already-pushed branch via
	// the GitHub API using the substrate's configured credential; like the
	// push, it runs on the Stem, never inside a sealed Sprout. Runs through
	// the injected GitOperations execution port.
	GitPR(ctx context.Context, in GitPRInput) (GitPRResult, error)
	// GitBranch creates or switches to a feature branch in a substrate's
	// workspace, so default-branch protection has a governed next move. Runs
	// through the injected GitOperations execution port.
	GitBranch(ctx context.Context, in GitBranchInput) (GitBranchResult, error)
	// GitStatus reports a substrate's git state. This is the read-side of the
	// ladder, so a Pollinator can look before it acts instead of discovering the
	// guardrails by being refused. Runs through the injected GitOperations
	// execution port.
	GitStatus(ctx context.Context, in GitStatusInput) (GitStatusResult, error)
	// GitBranchList classifies a substrate's local branches against evidence
	// from the forge, the only signal that survives squash merges. Read-only.
	GitBranchList(ctx context.Context, in GitBranchListInput) (GitBranchListResult, error)
	// GitPrune deletes local branches whose pull request merged, and nothing
	// else. The ladder's only destructive operation: it reports by default and
	// deletes only when explicitly confirmed.
	GitPrune(ctx context.Context, in GitPruneInput) (GitPruneResult, error)

	// Capabilities returns the declarative registry that every surface
	// projects. Adding an entry here is the single act that makes a capability
	// appear (and be required) on all three surfaces.
	Capabilities() []Capability
	// Invoke runs a capability by name with a decoded input map. This is the
	// uniform projection path used by the MCP and CLI adapters.
	Invoke(ctx context.Context, name string, input map[string]any) (any, error)

	GenotypeCreate(ctx context.Context, in GenotypeCreateInput) (any, error)
}

// --- capability input types (plain domain structs) --------------------------

// CreateSessionInput asks for a new Tendril session. Origin records which
// surface initiated it; empty defers to the session manager's default.
type CreateSessionInput struct {
	Origin      string              `json:"origin,omitempty"`
	Preferences session.Preferences `json:"preferences,omitempty"`
}

// GetSessionInput identifies a session to fetch.
type GetSessionInput struct {
	SessionID string `json:"sessionId"`
}

// DeleteSessionInput identifies a session to prune.
type DeleteSessionInput struct {
	SessionID string `json:"sessionId"`
}

// UpdateSessionInput layers preference overrides onto an existing session.
type UpdateSessionInput struct {
	SessionID   string              `json:"sessionId"`
	Preferences session.Preferences `json:"preferences"`
}

// SessionHistoryInput asks for a session's recent unified chat log.
type SessionHistoryInput struct {
	SessionID string `json:"sessionId"`
	Limit     int    `json:"limit,omitempty"`
}

// MeshTraitListInput asks for the current pending foreign traits.
type MeshTraitListInput struct{}

// MeshTraitListOutput returns the pending foreign traits.
type MeshTraitListOutput struct {
	Traits []any `json:"traits"`
}

// MeshTraitAcceptInput identifies a pending trait to accept.
type MeshTraitAcceptInput struct {
	TraitID string `json:"traitId"`
}

// MeshTraitAcceptOutput reports the accepted trait identifier.
type MeshTraitAcceptOutput struct {
	TraitID string `json:"traitId"`
	Status  string `json:"status"`
}

// MeshTraitRejectInput identifies a pending trait to reject.
type MeshTraitRejectInput struct {
	TraitID string `json:"traitId"`
}

// MeshTraitRejectOutput reports the rejected trait identifier.
type MeshTraitRejectOutput struct {
	TraitID string `json:"traitId"`
	Status  string `json:"status"`
}

// --- service implementation -------------------------------------------------

// only place session-command business logic lives. The genome, plasmid, mesh,
// sequence, and sprout fields are the injected execution ports for their capability families
// (see genome.go, plasmid.go, mesh.go, sequence.go, and sprout.go).
type Service struct {
	sessions           *session.Manager
	tendrilDir         string
	genome             GenomeOperations
	plasmid            PlasmidOperations
	mesh               MeshOperations
	sequence           SequenceOperations
	sprout             SproutOperations
	stoma              StomaOperations
	seed               SeedOperations
	git                GitOperations
	delegatedWorkspace DelegatedWorkspaceOperations
	runWorkspace       RunWorkspaceOperations
	// deploymentPosture is set by the composing surface from the Stem control
	// plane. It is never read from an arbitrary Substrate checkout.
	deploymentPosture string
	workAdmission     *WorkAdmission

	seedPersist      SeedPersistence
	observation      PhytomerObservationSource
	fruitInventory   FruitInventoryObservationSource
	fruitDisposition FruitDispositionStore
	continuation     ContinuationPersistence
	seedMu           sync.Mutex
	seedOpenMu       sync.Mutex
	preparedSeeds    map[string]*preparedSeed
	// newPreparedSeedToken, when set, replaces crypto/rand token minting.
	// Tests inject a failing seam; production leaves it nil.
	newPreparedSeedToken func() (string, error)
	// newSeedHandle, when set, replaces crypto/rand Seed handle minting.
	// Tests inject a deterministic or failing seam; production leaves it nil.
	newSeedHandle func() (string, error)

	quarantinedPhytomers map[string]struct{}
	seedLifecycleReport  func(SeedLifecycleReport)
}

// NewService builds a Core over the shared SessionManager.
func NewService(sessions *session.Manager) *Service {
	return &Service{
		sessions:      sessions,
		preparedSeeds: make(map[string]*preparedSeed),
	}
}

// WithTendrilDir injects the root directory of the Stem's control plane.
func (s *Service) WithTendrilDir(dir string) *Service {
	s.tendrilDir = dir
	return s
}

// WithDeploymentPosture records the posture resolved for this process. An
// empty value and "full" keep the existing execution behavior. The remote-git
// posture refuses execution capabilities inside Core methods.
func (s *Service) WithDeploymentPosture(posture string) *Service {
	if s == nil {
		return nil
	}
	s.deploymentPosture = posture
	return s
}

var _ Core = (*Service)(nil)

func (s *Service) CreateSession(ctx context.Context, in CreateSessionInput) (session.Phytomer, error) {
	return s.sessions.Initiate(ctx, in.Origin, in.Preferences)
}

func (s *Service) ListSessions(ctx context.Context) ([]session.Phytomer, error) {
	return s.sessions.List(ctx)
}

func (s *Service) GetSession(ctx context.Context, in GetSessionInput) (session.Phytomer, error) {
	sess, ok := s.sessions.Get(ctx, in.SessionID)
	if !ok {
		return session.Phytomer{}, ErrNotFound
	}
	return sess, nil
}

func (s *Service) UpdateSessionPreferences(ctx context.Context, in UpdateSessionInput) (session.Phytomer, error) {
	sess, err := s.sessions.UpdatePreferences(ctx, in.SessionID, in.Preferences)
	if err != nil {
		return session.Phytomer{}, mapManagerErr(err)
	}
	return sess, nil
}

func (s *Service) DeleteSession(ctx context.Context, in DeleteSessionInput) error {
	if err := s.sessions.Prune(ctx, in.SessionID); err != nil {
		return mapManagerErr(err)
	}
	return nil
}

func (s *Service) SessionHistory(ctx context.Context, in SessionHistoryInput) ([]session.Message, error) {
	// Preserve the surfaces' historic behavior: a missing session is a
	// not-found, distinct from an empty log.
	if _, ok := s.sessions.Get(ctx, in.SessionID); !ok {
		return nil, ErrNotFound
	}
	return s.sessions.History(ctx, in.SessionID, in.Limit)
}

// Invoke dispatches by capability name via the declarative registry.
func (s *Service) Invoke(ctx context.Context, name string, input map[string]any) (any, error) {
	for _, capability := range s.Capabilities() {
		if capability.Name == name {
			return capability.Invoke(ctx, input)
		}
	}
	return nil, fmt.Errorf("unknown capability %q", name)
}

// mapManagerErr normalizes the SessionManager's ad-hoc "not found" errors onto
// the transport-neutral sentinel so adapters do not string-match.
func mapManagerErr(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "not found") {
		return ErrNotFound
	}
	return err
}

// decodeInput copies a generic input map into a typed capability input via a
// JSON round-trip, so the MCP/CLI adapters can hand over untyped argument maps.
func decodeInput(input map[string]any, target any) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}
