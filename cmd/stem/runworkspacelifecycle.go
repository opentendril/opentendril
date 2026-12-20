package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/opentendril/opentendril/cmd/stem/internal/conductor"
	"github.com/opentendril/opentendril/cmd/stem/internal/core"
	"github.com/opentendril/opentendril/cmd/stem/internal/historydb"
)

// runWorkspaceLifecycleOperations adapts Conductor mechanics and exact
// HistoryDB evidence into Core's local lifecycle port. No operation is
// registered as a governed capability or transport route.
func runWorkspaceLifecycleOperations(history *historydb.Store) core.RunWorkspaceOperations {
	return core.RunWorkspaceOperations{
		ListAllocations: func(context.Context) ([]core.RunWorkspaceAllocation, error) {
			allocations, err := conductor.LoadRunWorkspaceAllocations()
			if err != nil {
				return nil, err
			}
			out := make([]core.RunWorkspaceAllocation, len(allocations))
			for index, allocation := range allocations {
				out[index] = toCoreRunWorkspaceAllocation(allocation)
			}
			return out, nil
		},
		Inspect: func(ctx context.Context, allocation core.RunWorkspaceAllocation) (core.RunWorkspaceEvidence, error) {
			conductorAllocation := toConductorRunWorkspaceAllocation(allocation)
			evidence := core.RunWorkspaceEvidence{Allocation: allocation}
			if allocation.Historical || allocation.AllocationRunID == "" {
				evidence.History.State = core.RunWorkspaceHistoryUnlinked
				evidence.OwnershipState = core.RunWorkspaceOwnershipAbsent
				evidence.PathState = core.RunWorkspacePathUnknown
				evidence.WorktreeState = core.RunWorkspaceWorktreeUnknown
				return evidence, nil
			}
			snapshot, err := conductor.InspectRunWorkspaceAllocation(ctx, conductorAllocation)
			if err != nil {
				return evidence, err
			}
			evidence = toCoreRunWorkspaceEvidence(snapshot)
			evidence.History = loadRunWorkspaceHistory(ctx, history, allocation)
			return evidence, nil
		},
		Reconcile: func(ctx context.Context, evidence core.RunWorkspaceEvidence) (core.RunWorkspaceMutation, error) {
			result, err := conductor.ReconcileRunWorkspace(ctx, evidence.Allocation.AllocationRunID, toConductorRunWorkspaceSnapshot(evidence))
			return core.RunWorkspaceMutation{
				WorkspaceRemoved: result.WorkspaceRemoved,
				BranchDeleted:    result.BranchDeleted,
				BranchPreserved:  result.BranchPreserved,
				BranchReason:     result.BranchReason,
			}, mapConductorWorkspaceError(err)
		},
		Abandon: func(ctx context.Context, evidence core.RunWorkspaceEvidence, confirm bool) (core.RunWorkspaceMutation, error) {
			result, err := conductor.AbandonRunWorkspace(ctx, evidence.Allocation.AllocationRunID, toConductorRunWorkspaceSnapshot(evidence), confirm)
			return core.RunWorkspaceMutation{
				WorkspaceRemoved: result.WorkspaceRemoved,
				BranchDeleted:    result.BranchDeleted,
				BranchPreserved:  result.BranchPreserved,
				BranchReason:     result.BranchReason,
			}, mapConductorWorkspaceError(err)
		},
		AbandonClean: func(ctx context.Context, evidence core.RunWorkspaceEvidence, confirm bool) (core.RunWorkspaceMutation, error) {
			result, err := conductor.AbandonRunWorkspaceClean(ctx, evidence.Allocation.AllocationRunID, toConductorRunWorkspaceSnapshot(evidence), confirm)
			return core.RunWorkspaceMutation{
				WorkspaceRemoved: result.WorkspaceRemoved,
				BranchDeleted:    result.BranchDeleted,
				BranchPreserved:  result.BranchPreserved,
				BranchReason:     result.BranchReason,
			}, mapConductorWorkspaceError(err)
		},
	}
}

// delegatedWorkspaceObservationOperations exposes read-only enumeration to
// tests and callers that wire observation only.
func delegatedWorkspaceObservationOperations() core.DelegatedWorkspaceOperations {
	return core.DelegatedWorkspaceOperations{List: listDelegatedWorkspacesForObservation}
}

// delegatedWorkspaceLifecycleOperations exposes read-only enumeration, exact
// inspection, and clean-only confirmed abandonment to the daemon Core. The
// force-capable CLI Abandon port is intentionally left nil.
func delegatedWorkspaceLifecycleOperations() core.DelegatedWorkspaceOperations {
	return core.DelegatedWorkspaceOperations{
		List: listDelegatedWorkspacesForObservation,
		Inspect: func(ctx context.Context, target core.DelegatedWorkspaceTargetSpec) (core.DelegatedWorkspaceReport, error) {
			resolved, err := resolveConfiguredDelegatedWorkspaceTarget(target)
			if err != nil {
				return core.DelegatedWorkspaceReport{}, err
			}
			report, err := conductor.InspectDelegatedWorkspace(ctx, resolved)
			return toCoreDelegatedWorkspaceReport(report), mapConductorWorkspaceError(err)
		},
		AbandonClean: func(ctx context.Context, target core.DelegatedWorkspaceTargetSpec, expected core.DelegatedWorkspaceReport, confirm bool) (core.DelegatedWorkspaceAbandonResult, error) {
			resolved, err := resolveConfiguredDelegatedWorkspaceTarget(target)
			if err != nil {
				return core.DelegatedWorkspaceAbandonResult{}, err
			}
			result, err := conductor.AbandonDelegatedWorkspaceClean(ctx, resolved, toConductorDelegatedWorkspaceReport(expected), confirm)
			return core.DelegatedWorkspaceAbandonResult{
				Report:          toCoreDelegatedWorkspaceReport(result.Report),
				WorktreeRemoved: result.WorktreeRemoved,
				BranchDeleted:   result.BranchDeleted,
				BranchPreserved: result.BranchPreserved,
				BranchReason:    result.BranchReason,
			}, mapConductorWorkspaceError(err)
		},
	}
}

func resolveConfiguredDelegatedWorkspaceTarget(target core.DelegatedWorkspaceTargetSpec) (conductor.DelegatedWorkspaceTarget, error) {
	if target.Pollen == "" || target.Substrate == "" ||
		target.Pollen != strings.TrimSpace(target.Pollen) || target.Substrate != strings.TrimSpace(target.Substrate) {
		return conductor.DelegatedWorkspaceTarget{}, fmt.Errorf("%w: exact Pollen and Substrate identifiers are required", core.ErrWorkspaceInvalidIdentity)
	}
	config, err := conductor.LoadSubstratesConfig(resolveRepoRoot(""))
	if err != nil {
		return conductor.DelegatedWorkspaceTarget{}, fmt.Errorf("load Substrate configuration: %w", err)
	}
	if config == nil {
		return conductor.DelegatedWorkspaceTarget{}, fmt.Errorf("%w: Substrate %q is not configured", core.ErrWorkspaceNotFound, target.Substrate)
	}
	if _, exact := config.Substrates[target.Substrate]; !exact {
		return conductor.DelegatedWorkspaceTarget{}, fmt.Errorf("%w: Substrate %q is not configured", core.ErrWorkspaceNotFound, target.Substrate)
	}
	spec, configured := conductor.ResolveSubstrate(target.Substrate, config)
	if !configured || spec == nil {
		return conductor.DelegatedWorkspaceTarget{}, fmt.Errorf("%w: Substrate %q is not configured", core.ErrWorkspaceNotFound, target.Substrate)
	}
	repository, err := conductor.ResolveSubstrateWorkspace(target.Substrate, spec)
	if err != nil {
		return conductor.DelegatedWorkspaceTarget{}, fmt.Errorf("%w: %v", core.ErrWorkspaceNotFound, err)
	}
	credential := conductor.ResolvedCredential{}
	if resolvedCredential, credErr := conductor.ResolveSubstrateCredential(*spec, config); credErr == nil {
		credential = resolvedCredential
	}
	return conductor.DelegatedWorkspaceTarget{
		Pollen:           target.Pollen,
		Substrate:        target.Substrate,
		Repository:       repository,
		ConfiguredBranch: spec.Branch,
		Credential:       credential,
	}, nil
}

func mapConductorWorkspaceError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, conductor.ErrWorkspaceInvalidIdentity):
		return fmt.Errorf("%w: %v", core.ErrWorkspaceInvalidIdentity, err)
	case errors.Is(err, conductor.ErrWorkspaceEvidenceChanged):
		return fmt.Errorf("%w: %v", core.ErrWorkspaceEvidenceChanged, err)
	case errors.Is(err, conductor.ErrWorkspaceDirty):
		return fmt.Errorf("%w: %v", core.ErrWorkspaceDirty, err)
	case errors.Is(err, conductor.ErrWorkspaceCleanlinessUnknown):
		return fmt.Errorf("%w: %v", core.ErrWorkspaceCleanlinessUnknown, err)
	case errors.Is(err, conductor.ErrWorkspaceUnverified):
		return fmt.Errorf("%w: %v", core.ErrWorkspaceUnverified, err)
	default:
		return err
	}
}

func toConductorDelegatedWorkspaceReport(report core.DelegatedWorkspaceReport) conductor.DelegatedWorkspaceReport {
	return conductor.DelegatedWorkspaceReport{
		Pollen: report.Pollen, Substrate: report.Substrate, Repository: report.Repository,
		Path: report.Path, CurrentBranch: report.CurrentBranch, Head: report.Head,
		Clean: report.Clean, CleanKnown: report.CleanKnown, FruitState: report.FruitState,
		PullRequest: report.PullRequest, FruitEvidence: report.FruitEvidence,
		WorkspaceVerified: report.WorkspaceVerified, BranchOwned: report.BranchOwned,
		UniqueWork: report.UniqueWork, UniqueWorkKnown: report.UniqueWorkKnown,
		AutoReclaimable: report.AutoReclaimable, Reason: report.Reason,
	}
}

func listDelegatedWorkspacesForObservation(ctx context.Context) ([]core.DelegatedWorkspaceReport, error) {
	config, err := conductor.LoadSubstratesConfig(resolveRepoRoot(""))
	if err != nil {
		return nil, err
	}
	var sources []conductor.DelegatedWorkspaceSource
	if config != nil {
		names := make([]string, 0, len(config.Substrates))
		for name := range config.Substrates {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			spec := config.Substrates[name]
			source := conductor.DelegatedWorkspaceSource{Name: name, ConfiguredBranch: spec.Branch}
			repository, repoErr := conductor.ResolveSubstrateWorkspace(name, &spec)
			if repoErr != nil {
				source.RepositoryError = repoErr.Error()
			} else {
				source.Repository = repository
				if credential, credErr := conductor.ResolveSubstrateCredential(spec, config); credErr == nil {
					source.Credential = credential
				}
			}
			sources = append(sources, source)
		}
	}
	reports, err := conductor.EnumerateDelegatedWorkspaces(ctx, sources)
	if err != nil {
		return nil, err
	}
	out := make([]core.DelegatedWorkspaceReport, len(reports))
	for index, report := range reports {
		out[index] = toCoreDelegatedWorkspaceReport(report)
	}
	return out, nil
}

func loadRunWorkspaceHistory(ctx context.Context, history *historydb.Store, allocation core.RunWorkspaceAllocation) core.RunWorkspaceHistoryEvidence {
	if allocation.SproutRunID == "" {
		return core.RunWorkspaceHistoryEvidence{State: core.RunWorkspaceHistoryUnlinked}
	}
	if history == nil {
		return core.RunWorkspaceHistoryEvidence{State: core.RunWorkspaceHistoryUnavailable, Reason: "HistoryDB is unavailable"}
	}
	evidence, found, err := history.LoadSproutLifecycleByID(ctx, allocation.SproutRunID)
	if err != nil {
		return core.RunWorkspaceHistoryEvidence{State: core.RunWorkspaceHistoryUnavailable, Reason: fmt.Sprintf("HistoryDB lifecycle lookup failed: %v", err)}
	}
	if !found {
		return core.RunWorkspaceHistoryEvidence{State: core.RunWorkspaceHistoryMissing}
	}
	return core.RunWorkspaceHistoryEvidence{
		State: core.RunWorkspaceHistoryPresent,
		RunID: evidence.RunID, SessionID: evidence.SessionID, StepID: evidence.StepID,
		Pollen: evidence.Pollen, Substrate: evidence.Substrate, Status: evidence.Status,
		FruitRepository: evidence.FruitRepository, FruitBranch: evidence.FruitBranch,
		FruitCommit: evidence.FruitCommit, FruitPublicationState: evidence.FruitPublicationState,
		FruitCreatedAt: evidence.FruitCreatedAt,
	}
}

func toCoreRunWorkspaceAllocation(allocation conductor.RunWorkspaceAllocation) core.RunWorkspaceAllocation {
	return core.RunWorkspaceAllocation{
		AllocationRunID: allocation.AllocationRunID, SproutRunID: allocation.SproutRunID,
		StepID: allocation.StepID, Repository: allocation.Repository, Path: allocation.Path,
		Branch: allocation.Branch, BaseCommit: allocation.BaseCommit, Substrate: allocation.Substrate,
		PhytomerID: allocation.PhytomerID, Pollen: allocation.Pollen, CreatedAt: allocation.CreatedAt,
		State: string(allocation.State), WorkspaceRemovalPending: allocation.WorkspaceRemovalPending,
		WorkspaceRemoved: allocation.WorkspaceRemoved,
		Historical:       allocation.Historical, OwnedRefRunID: allocation.OwnedRefRunID,
		ExecutionCheckpoint: executionCheckpointToCore(allocation.ExecutionCheckpoint),
	}
}

func executionCheckpointToCore(checkpoint *conductor.RunWorkspaceExecutionCheckpoint) *core.RunWorkspaceExecutionCheckpoint {
	if checkpoint == nil {
		return nil
	}
	return &core.RunWorkspaceExecutionCheckpoint{
		State: checkpoint.State, AllocationRunID: checkpoint.AllocationRunID, SproutRunID: checkpoint.SproutRunID,
	}
}

func toConductorRunWorkspaceAllocation(allocation core.RunWorkspaceAllocation) conductor.RunWorkspaceAllocation {
	return conductor.RunWorkspaceAllocation{
		AllocationRunID: allocation.AllocationRunID, SproutRunID: allocation.SproutRunID,
		StepID: allocation.StepID, Repository: allocation.Repository, Path: allocation.Path,
		Branch: allocation.Branch, BaseCommit: allocation.BaseCommit, Substrate: allocation.Substrate,
		PhytomerID: allocation.PhytomerID, Pollen: allocation.Pollen, CreatedAt: allocation.CreatedAt,
		State:                   conductor.RunWorkspaceAllocationState(allocation.State),
		WorkspaceRemovalPending: allocation.WorkspaceRemovalPending,
		WorkspaceRemoved:        allocation.WorkspaceRemoved, Historical: allocation.Historical,
		OwnedRefRunID:       allocation.OwnedRefRunID,
		ExecutionCheckpoint: executionCheckpointToConductor(allocation.ExecutionCheckpoint),
	}
}

func executionCheckpointToConductor(checkpoint *core.RunWorkspaceExecutionCheckpoint) *conductor.RunWorkspaceExecutionCheckpoint {
	if checkpoint == nil {
		return nil
	}
	return &conductor.RunWorkspaceExecutionCheckpoint{
		State: checkpoint.State, AllocationRunID: checkpoint.AllocationRunID, SproutRunID: checkpoint.SproutRunID,
	}
}

func toCoreRunWorkspaceEvidence(snapshot conductor.RunWorkspaceSnapshot) core.RunWorkspaceEvidence {
	return core.RunWorkspaceEvidence{
		Allocation:     toCoreRunWorkspaceAllocation(snapshot.Allocation),
		OwnershipState: string(snapshot.Ownership), OwnershipPending: snapshot.OwnershipPending,
		OwnershipError: snapshot.OwnershipError,
		PathState:      string(snapshot.PathState), PathContained: snapshot.PathContained,
		WorktreeState: string(snapshot.WorktreeState), CurrentBranch: snapshot.CurrentBranch,
		Head: snapshot.Head, HeadKnown: snapshot.HeadKnown, BranchKnown: snapshot.BranchKnown,
		BranchExists: snapshot.BranchExists, BranchHead: snapshot.BranchHead,
		UniqueCommitsKnown: snapshot.UniqueCommitsKnown, UniqueCommits: snapshot.UniqueCommits,
		BaseAncestorKnown: snapshot.BaseAncestorKnown, BaseIsAncestor: snapshot.BaseIsAncestor,
		CleanKnown: snapshot.CleanKnown, Clean: snapshot.Clean, InspectionError: snapshot.InspectionError,
	}
}

func toConductorRunWorkspaceSnapshot(evidence core.RunWorkspaceEvidence) conductor.RunWorkspaceSnapshot {
	return conductor.RunWorkspaceSnapshot{
		Allocation:       toConductorRunWorkspaceAllocation(evidence.Allocation),
		Ownership:        conductor.OwnedRefEvidenceState(evidence.OwnershipState),
		OwnershipPending: evidence.OwnershipPending,
		OwnershipError:   evidence.OwnershipError,
		PathState:        conductor.RunWorkspacePathState(evidence.PathState),
		PathContained:    evidence.PathContained,
		WorktreeState:    conductor.RunWorkspaceWorktreeState(evidence.WorktreeState),
		CurrentBranch:    evidence.CurrentBranch, Head: evidence.Head, HeadKnown: evidence.HeadKnown,
		BranchKnown: evidence.BranchKnown, BranchExists: evidence.BranchExists, BranchHead: evidence.BranchHead,
		UniqueCommitsKnown: evidence.UniqueCommitsKnown, UniqueCommits: evidence.UniqueCommits,
		BaseAncestorKnown: evidence.BaseAncestorKnown, BaseIsAncestor: evidence.BaseIsAncestor,
		CleanKnown: evidence.CleanKnown, Clean: evidence.Clean, InspectionError: evidence.InspectionError,
	}
}
