package core

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

// GitContinueInput requests deterministic advancement of the caller's existing
// delegated workspace to the verified tip of one exact remote feature branch.
// Pollen is deliberately absent: adapters bind it from trusted invocation
// context after authorisation.
type GitContinueInput struct {
	Substrate string `json:"substrate"`
	Branch    string `json:"branch"`
	Origin    string `json:"origin,omitempty"`
}

// GitContinueSpec is the transport-free request handed to the Stem-side Git
// execution port.
type GitContinueSpec struct {
	Substrate string
	Branch    string
	Origin    string
}

// GitContinueResult reports bounded workspace and remote evidence. Workspace
// identity is expressed as trusted Pollen plus the isolated flag; host paths
// are never returned.
type GitContinueResult struct {
	Status             string `json:"status"`
	Substrate          string `json:"substrate"`
	Pollen             string `json:"pollen"`
	Isolated           bool   `json:"isolated"`
	Branch             string `json:"branch"`
	PreviousHead       string `json:"previousHead"`
	VerifiedRemoteHead string `json:"verifiedRemoteHead,omitempty"`
	ResultingHead      string `json:"resultingHead"`
	Clean              bool   `json:"clean"`
	CommitMode         string `json:"commitMode"`
	Outcome            string `json:"outcome"`
	Reason             string `json:"reason,omitempty"`
}

const maxGitContinueBranchBytes = 255

const (
	GitContinueFailureAuthorizationDenied    = "authorization-denied"
	GitContinueFailureSubstrateUnavailable   = "substrate-unavailable"
	GitContinueFailureWorkspaceUnavailable   = "workspace-unavailable"
	GitContinueFailureOwnershipUnverified    = "ownership-unverified"
	GitContinueFailureTerminalMerged         = "terminal-merged"
	GitContinueFailureWorkspaceUnverified    = "workspace-unverified"
	GitContinueFailureRemoteIdentityMismatch = "remote-identity-mismatch"
	GitContinueFailureRemoteUnavailable      = "remote-branch-unavailable"
	GitContinueFailureAuthentication         = "authentication-failure"
	GitContinueFailureGit                    = "git-continue-failure"
)

// GitContinueError carries only a stable safe category, never a host path,
// credential, URL or raw provider diagnostic.
type GitContinueError struct {
	Category string
}

func (e GitContinueError) Error() string {
	if e.Category == "" {
		return "git.continue: " + GitContinueFailureGit
	}
	return "git.continue: " + e.Category
}

// GitContinueEvidence is the bounded set of facts acquired by the Conductor.
// It contains no policy decisions: Core classifies it and determines whether
// the guarded fast-forward may proceed.
type GitContinueEvidence struct {
	Substrate               string
	Pollen                  string
	Isolated                bool
	RequestedBranch         string
	CurrentBranch           string
	PreviousHead            string
	VerifiedRemoteHead      string
	ResultingHead           string
	ResultingHeadKnown      bool
	ResultingBranchVerified bool
	ResultingCleanKnown     bool
	ResultingClean          bool
	CommitMode              string
	CleanKnown              bool
	Clean                   bool
	WorkspaceAvailable      bool
	WorkspaceVerified       bool
	BranchOwned             bool
	TerminalMerged          bool
	DefaultBranchKnown      bool
	DefaultBranch           string
	RemoteState             string
	AncestryKnown           bool
	RemoteIsAncestor        bool
	LocalIsAncestor         bool
	RemoteRevalidation      string
	WorkspaceRevalidation   string
	Advancement             string
}

// GitContinueDecision is Core's deterministic decision. Advance is true only
// when all required evidence establishes a clean, strict fast-forward and the
// latest remote/workspace revalidation still matches that evidence.
type GitContinueDecision struct {
	Result       GitContinueResult
	Advance      bool
	NeedEvidence bool
}

const (
	GitContinueRemotePending                = "pending"
	GitContinueRemoteVerified               = "verified"
	GitContinueRemoteAbsent                 = "absent"
	GitContinueRemoteFailed                 = "failed"
	GitContinueRevalidationSame             = "same"
	GitContinueRevalidationChanged          = "changed"
	GitContinueRevalidationFailed           = "failed"
	GitContinueWorkspaceRevalidationSame    = "same"
	GitContinueWorkspaceRevalidationChanged = "changed"
	GitContinueWorkspaceRevalidationFailed  = "failed"
	GitContinueAdvanceVerified              = "verified"
	GitContinueAdvanceFailed                = "failed"
	GitContinueAdvanceNotApplied            = "not-applied"
)

// DecideGitContinue is the sole deterministic state classifier for
// git.continue. The Conductor supplies facts and performs the operation
// selected here while holding the workspace guard.
func DecideGitContinue(e GitContinueEvidence) GitContinueDecision {
	result := GitContinueResult{
		Status: "refused", Substrate: strings.TrimSpace(e.Substrate),
		Pollen: strings.TrimSpace(e.Pollen), Isolated: e.Isolated,
		Branch: e.CurrentBranch, PreviousHead: e.PreviousHead,
		VerifiedRemoteHead: e.VerifiedRemoteHead, ResultingHead: e.ResultingHead,
		Clean: e.CleanKnown && e.Clean, CommitMode: e.CommitMode,
	}
	if result.ResultingHead == "" && e.Advancement == "" && e.WorkspaceRevalidation == "" {
		result.ResultingHead = e.PreviousHead
	}
	decision := GitContinueDecision{Result: result}
	finish := func(status, outcome, reason string) GitContinueDecision {
		decision.Result.Status = status
		decision.Result.Outcome = outcome
		decision.Result.Reason = reason
		return decision
	}
	// An advancement attempt changes the meaning of workspace evidence. Assess
	// only the post-mutation facts here so pre-mutation eligibility cannot mask
	// an uncertain result or authorize a retry.
	if e.Advancement != "" {
		decision.Result.ResultingHead = ""
		if e.ResultingHeadKnown {
			decision.Result.ResultingHead = e.ResultingHead
		}
		decision.Result.Clean = e.ResultingCleanKnown && e.ResultingClean
		if e.Advancement == GitContinueAdvanceVerified &&
			e.ResultingBranchVerified && e.ResultingHeadKnown &&
			e.ResultingHead != "" && e.ResultingHead == e.VerifiedRemoteHead &&
			e.ResultingCleanKnown && e.ResultingClean {
			decision.Result.Status = "completed"
			decision.Result.Outcome = "advanced"
			return decision
		}
		if e.Advancement == GitContinueAdvanceNotApplied &&
			e.ResultingBranchVerified && e.ResultingHeadKnown &&
			e.ResultingHead == e.PreviousHead &&
			e.ResultingCleanKnown && e.ResultingClean {
			return finish("refused", "advance-interrupted", "fast-forward-did-not-change-the-verified-workspace-head")
		}
		return finish("uncertain", "advance-unverified", "resulting-branch-head-index-or-working-tree-could-not-be-verified")
	}
	if e.CommitMode != "local" && e.CommitMode != "api" {
		return finish("refused", "commit-mode-unverified", "effective-commit-mode-could-not-be-established")
	}
	if !e.WorkspaceAvailable {
		return finish("refused", "workspace-unavailable", "existing-owned-workspace-is-unavailable")
	}
	if !e.WorkspaceVerified {
		return finish("refused", "workspace-unverified", "workspace-identity-could-not-be-established")
	}
	if !e.BranchOwned {
		return finish("refused", "ownership-unverified", "checked-out-branch-ownership-could-not-be-established")
	}
	if e.CurrentBranch != e.RequestedBranch {
		return finish("refused", "branch-mismatch", "requested-branch-is-not-current-owned-branch")
	}
	if e.WorkspaceRevalidation == GitContinueWorkspaceRevalidationFailed {
		decision.Result.Clean = false
		decision.Result.ResultingHead = ""
		return finish("refused", "workspace-revalidation-failed", "workspace-identity-branch-head-or-cleanliness-could-not-be-reverified")
	}
	if !e.CleanKnown {
		return finish("refused", "workspace-unverified", "workspace-cleanliness-could-not-be-established")
	}
	if e.TerminalMerged {
		return finish("refused", "terminal-merged", "branch-tip-is-verified-merged")
	}
	if !e.DefaultBranchKnown || strings.TrimSpace(e.DefaultBranch) == "" {
		return finish("refused", "default-branch-unverified", "default-branch-could-not-be-established")
	}
	if e.CurrentBranch == e.DefaultBranch {
		return finish("refused", "default-branch", "default-branch-continuation-is-refused")
	}
	if e.RemoteState == GitContinueRemotePending {
		decision.NeedEvidence = true
		decision.Result.Status = "pending"
		decision.Result.Outcome = "evidence-pending"
		return decision
	}
	if e.RemoteState == GitContinueRemoteAbsent {
		return finish("refused", "remote-branch-absent", "configured-remote-branch-does-not-exist")
	}
	if e.RemoteState != GitContinueRemoteVerified || strings.TrimSpace(e.VerifiedRemoteHead) == "" {
		return finish("refused", "remote-verification-failed", "configured-remote-branch-state-could-not-be-verified")
	}
	if e.RemoteRevalidation == GitContinueRevalidationChanged {
		return finish("refused", "remote-changed", "remote-branch-changed-after-evidence-acquisition")
	}
	if e.RemoteRevalidation == GitContinueRevalidationFailed {
		return finish("refused", "remote-revalidation-failed", "remote-branch-could-not-be-revalidated")
	}
	if e.WorkspaceRevalidation == GitContinueWorkspaceRevalidationChanged {
		return finish("refused", "workspace-changed", "workspace-identity-branch-head-or-cleanliness-changed")
	}
	if e.PreviousHead == e.VerifiedRemoteHead {
		decision.Result.Status = "completed"
		decision.Result.Outcome = "current"
		decision.Result.ResultingHead = e.PreviousHead
		return decision
	}
	if !e.AncestryKnown {
		return finish("refused", "ancestry-unverified", "commit-ancestry-could-not-be-established")
	}
	if e.RemoteIsAncestor {
		return finish("completed", "ahead", "workspace-head-is-ahead-of-remote")
	}
	if !e.LocalIsAncestor {
		return finish("completed", "diverged", "workspace-and-remote-branch-have-diverged")
	}
	if !e.Clean {
		decision.Result.Clean = false
		return finish("completed", "dirty", "workspace-has-staged-unstaged-untracked-or-ignored-content")
	}
	if (e.RemoteRevalidation != "" && e.RemoteRevalidation != GitContinueRevalidationSame) ||
		(e.WorkspaceRevalidation != "" && e.WorkspaceRevalidation != GitContinueWorkspaceRevalidationSame) {
		return finish("refused", "revalidation-failed", "remote-or-workspace-revalidation-evidence-is-invalid")
	}
	if e.RemoteRevalidation != GitContinueRevalidationSame ||
		e.WorkspaceRevalidation != GitContinueWorkspaceRevalidationSame {
		decision.NeedEvidence = true
		decision.Result.Status = "pending"
		decision.Result.Outcome = "revalidation-pending"
		return decision
	}
	if e.Advancement == GitContinueAdvanceFailed {
		return finish("uncertain", "advance-unverified", "resulting-branch-head-index-or-working-tree-could-not-be-verified")
	}
	if e.Advancement == GitContinueAdvanceNotApplied {
		return finish("refused", "advance-interrupted", "fast-forward-did-not-change-the-verified-workspace-head")
	}
	if e.Advancement == GitContinueAdvanceVerified {
		decision.Result.Status = "completed"
		decision.Result.Outcome = "advanced"
		decision.Result.ResultingHead = e.ResultingHead
		decision.Result.Clean = true
		return decision
	}
	decision.Advance = true
	decision.Result.Status = "pending"
	decision.Result.Outcome = "advance-authorized"
	return decision
}

// GitContinue validates the exact delegated authority and request envelope
// before invoking the Stem-side continuation port.
func (s *Service) GitContinue(ctx context.Context, in GitContinueInput) (GitContinueResult, error) {
	substrate := strings.TrimSpace(in.Substrate)
	if substrate == "" {
		return GitContinueResult{}, GitContinueError{Category: GitContinueFailureSubstrateUnavailable}
	}
	if in.Branch == "" || in.Branch != strings.TrimSpace(in.Branch) || len(in.Branch) > maxGitContinueBranchBytes || !utf8.ValidString(in.Branch) || strings.ContainsAny(in.Branch, "\x00\r\n") {
		return GitContinueResult{}, fmt.Errorf("branch must be an exact non-empty branch name of at most %d UTF-8 bytes", maxGitContinueBranchBytes)
	}
	pollen := PollenFromContext(ctx)
	authorized, ok := AuthorizedDelegationRequestFromContext(ctx)
	if pollen == "" || !ok || authorized.Pollen != pollen || authorized.OperationClass != CapGitContinue || authorized.Substrate != substrate || authorized.Impact != DelegationImpactMedium {
		return GitContinueResult{}, GitContinueError{Category: GitContinueFailureAuthorizationDenied}
	}
	if s.git.Continue == nil {
		return GitContinueResult{}, GitContinueError{Category: GitContinueFailureGit}
	}
	return s.git.Continue(ctx, GitContinueSpec{Substrate: substrate, Branch: in.Branch, Origin: in.Origin})
}
