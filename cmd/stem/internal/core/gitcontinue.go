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
	GitContinueFailureSubstrateUnavailable   = "substrate-or-workspace-unavailable"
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
