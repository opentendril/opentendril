package core

import (
	"context"
	"errors"
	"testing"
)

func authorizedGitContinueContext(pollen, operation, substrate string, impact string) context.Context {
	ctx := WithPollen(context.Background(), pollen)
	return WithAuthorizedDelegationRequest(ctx, DelegationRequest{
		Pollen: pollen, OperationClass: operation, Substrate: substrate, Impact: impact,
	})
}

func TestGitContinueRequiresExactDelegationTuple(t *testing.T) {
	calls := 0
	svc := NewService(nil).WithGit(GitOperations{Continue: func(_ context.Context, spec GitContinueSpec) (GitContinueResult, error) {
		calls++
		return GitContinueResult{Status: "completed", Outcome: "current", Substrate: spec.Substrate, Branch: spec.Branch}, nil
	}})
	input := GitContinueInput{Substrate: "demo", Branch: "feat/leaf", Origin: "mcp"}
	valid := authorizedGitContinueContext("pollen-one", CapGitContinue, "demo", DelegationImpactMedium)
	result, err := svc.GitContinue(valid, input)
	if err != nil || result.Outcome != "current" || result.Branch != input.Branch {
		t.Fatalf("authorized continuation = %#v, %v", result, err)
	}
	if calls != 1 {
		t.Fatalf("Continue calls = %d, want 1", calls)
	}

	denied := []context.Context{
		context.Background(),
		WithPollen(context.Background(), "pollen-one"),
		authorizedGitContinueContext("pollen-one", CapGitFetch, "demo", DelegationImpactMedium),
		authorizedGitContinueContext("pollen-one", CapGitContinue, "other", DelegationImpactMedium),
		authorizedGitContinueContext("pollen-one", CapGitContinue, "demo", DelegationImpactLow),
		WithPollen(authorizedGitContinueContext("pollen-one", CapGitContinue, "demo", DelegationImpactMedium), "other-pollen"),
	}
	for index, ctx := range denied {
		_, err := svc.GitContinue(ctx, input)
		var continueErr GitContinueError
		if !errors.As(err, &continueErr) || continueErr.Category != GitContinueFailureAuthorizationDenied {
			t.Errorf("denied case %d error = %v, want typed authorization denial", index, err)
		}
	}
	if calls != 1 {
		t.Fatalf("denied requests reached Continue: %d calls", calls)
	}
}

func TestGitContinueInputIsNarrowAndCapabilityIsSeparatelyGrantable(t *testing.T) {
	svc := NewService(nil).WithGit(GitOperations{Continue: func(_ context.Context, spec GitContinueSpec) (GitContinueResult, error) {
		return GitContinueResult{Status: "completed", Substrate: spec.Substrate, Branch: spec.Branch}, nil
	}})
	ctx := authorizedGitContinueContext("pollen-one", CapGitContinue, "demo", DelegationImpactMedium)
	for _, input := range []map[string]any{
		{"substrate": "demo", "branch": "feat/leaf", "path": "/tmp/repo"},
		{"substrate": "demo", "branch": "feat/leaf", "url": "https://example.invalid/repo"},
		{"substrate": "demo", "branch": "feat/leaf", "pollen": "other"},
	} {
		if _, err := svc.Invoke(ctx, CapGitContinue, input); err == nil {
			t.Errorf("unsupported continuation input accepted: %#v", input)
		}
	}
	if !IsDelegatedCapability(CapGitContinue) {
		t.Fatal("git.continue is absent from delegated capability authority")
	}
	if CapabilityImpact(CapGitContinue) != DelegationImpactMedium {
		t.Fatalf("git.continue impact = %q, want Medium", CapabilityImpact(CapGitContinue))
	}
	found := false
	for _, name := range CapabilityNames() {
		if name == CapGitContinue {
			found = true
		}
	}
	if !found || !IsGovernedGitCapability(CapGitContinue) {
		t.Fatal("git.continue is absent from a canonical governed Git set")
	}

	for _, posture := range []string{DeploymentPostureFull, DeploymentPostureRemoteGit} {
		decision := NewDelegationAuthorizer([]DelegationGrant{{
			Pollen: "pollen-one", OperationClasses: []string{CapGitContinue}, Substrates: []string{"demo"},
		}}).WithDeploymentPosture(posture).Authorize(DelegationRequest{
			Pollen: "pollen-one", OperationClass: CapGitContinue, Substrate: "demo", Impact: DelegationImpactMedium,
		})
		if !decision.Authorized {
			t.Fatalf("%s posture rejected governed git.continue: %s", posture, decision.Reason)
		}
	}
}

func TestGitContinueRejectsMalformedBranchEnvelopeBeforePort(t *testing.T) {
	calls := 0
	svc := NewService(nil).WithGit(GitOperations{Continue: func(_ context.Context, spec GitContinueSpec) (GitContinueResult, error) {
		calls++
		return GitContinueResult{}, nil
	}})
	ctx := authorizedGitContinueContext("pollen-one", CapGitContinue, "demo", DelegationImpactMedium)
	for _, branch := range []string{"", " feat", "feat ", "x\x00y"} {
		if _, err := svc.GitContinue(ctx, GitContinueInput{Substrate: "demo", Branch: branch}); err == nil {
			t.Errorf("invalid branch %q was accepted", branch)
		}
	}
	if calls != 0 {
		t.Fatalf("malformed requests reached Continue: %d calls", calls)
	}
}

func validGitContinueEvidenceForDecisionTest() GitContinueEvidence {
	return GitContinueEvidence{
		Substrate: "demo", Pollen: "pollen", Isolated: true,
		RequestedBranch: "feat/continue", CurrentBranch: "feat/continue",
		PreviousHead:       "1111111111111111111111111111111111111111",
		VerifiedRemoteHead: "2222222222222222222222222222222222222222",
		ResultingHead:      "1111111111111111111111111111111111111111",
		CommitMode:         "local", CleanKnown: true, Clean: true,
		WorkspaceAvailable: true, WorkspaceVerified: true, BranchOwned: true,
		DefaultBranchKnown: true, DefaultBranch: "main",
		RemoteState: GitContinueRemoteVerified, AncestryKnown: true, LocalIsAncestor: true,
	}
}

func TestDecideGitContinueDistinguishesRemoteAndAncestryEvidence(t *testing.T) {
	remoteAbsent := validGitContinueEvidenceForDecisionTest()
	remoteAbsent.RemoteState = GitContinueRemoteAbsent
	if got := DecideGitContinue(remoteAbsent).Result.Outcome; got != "remote-branch-absent" {
		t.Fatalf("absent remote outcome = %q", got)
	}
	remoteFailed := validGitContinueEvidenceForDecisionTest()
	remoteFailed.RemoteState = GitContinueRemoteFailed
	if got := DecideGitContinue(remoteFailed).Result.Outcome; got != "remote-verification-failed" {
		t.Fatalf("failed remote outcome = %q", got)
	}

	negativeAncestry := validGitContinueEvidenceForDecisionTest()
	negativeAncestry.AncestryKnown = true
	negativeAncestry.LocalIsAncestor = false
	if got := DecideGitContinue(negativeAncestry).Result.Outcome; got != "diverged" {
		t.Fatalf("negative ancestry outcome = %q", got)
	}
	ancestryFailure := validGitContinueEvidenceForDecisionTest()
	ancestryFailure.AncestryKnown = false
	if got := DecideGitContinue(ancestryFailure).Result.Outcome; got != "ancestry-unverified" {
		t.Fatalf("ancestry failure outcome = %q", got)
	}
}

func TestDecideGitContinueDistinguishesRemoteRevalidationAndTerminalEvidence(t *testing.T) {
	changed := validGitContinueEvidenceForDecisionTest()
	changed.RemoteRevalidation = GitContinueRevalidationChanged
	if got := DecideGitContinue(changed).Result.Outcome; got != "remote-changed" {
		t.Fatalf("changed remote outcome = %q", got)
	}
	failed := validGitContinueEvidenceForDecisionTest()
	failed.RemoteRevalidation = GitContinueRevalidationFailed
	if got := DecideGitContinue(failed).Result.Outcome; got != "remote-revalidation-failed" {
		t.Fatalf("failed remote revalidation outcome = %q", got)
	}

	unavailable := validGitContinueEvidenceForDecisionTest()
	unavailable.WorkspaceAvailable = false
	if got := DecideGitContinue(unavailable).Result.Outcome; got != "workspace-unavailable" {
		t.Fatalf("unavailable workspace outcome = %q", got)
	}
	unowned := validGitContinueEvidenceForDecisionTest()
	unowned.BranchOwned = false
	if got := DecideGitContinue(unowned).Result.Outcome; got != "ownership-unverified" {
		t.Fatalf("unverified ownership outcome = %q", got)
	}
	merged := validGitContinueEvidenceForDecisionTest()
	merged.TerminalMerged = true
	if got := DecideGitContinue(merged).Result.Outcome; got != "terminal-merged" {
		t.Fatalf("merged branch outcome = %q", got)
	}
}

func TestDecideGitContinueOnlyAdvancesAfterRevalidation(t *testing.T) {
	t.Run("missing revalidation requests evidence but grants no authority", func(t *testing.T) {
		decision := DecideGitContinue(validGitContinueEvidenceForDecisionTest())
		if decision.Advance || !decision.NeedEvidence || decision.Result.Outcome != "revalidation-pending" {
			t.Fatalf("missing revalidation decision = %+v", decision)
		}
	})
	t.Run("incomplete revalidation grants no authority", func(t *testing.T) {
		evidence := validGitContinueEvidenceForDecisionTest()
		evidence.RemoteRevalidation = GitContinueRevalidationSame
		decision := DecideGitContinue(evidence)
		if decision.Advance || !decision.NeedEvidence || decision.Result.Outcome != "revalidation-pending" {
			t.Fatalf("incomplete revalidation decision = %+v", decision)
		}
	})
	for _, test := range []struct {
		name        string
		remote      string
		workspace   string
		wantOutcome string
		wantHead    string
		wantClean   bool
	}{
		{name: "remote failed", remote: GitContinueRevalidationFailed, workspace: GitContinueWorkspaceRevalidationSame, wantOutcome: "remote-revalidation-failed", wantHead: "1111111111111111111111111111111111111111", wantClean: true},
		{name: "workspace failed", remote: GitContinueRevalidationSame, workspace: GitContinueWorkspaceRevalidationFailed, wantOutcome: "workspace-revalidation-failed"},
		{name: "remote changed", remote: GitContinueRevalidationChanged, workspace: GitContinueWorkspaceRevalidationSame, wantOutcome: "remote-changed", wantHead: "1111111111111111111111111111111111111111", wantClean: true},
		{name: "workspace changed", remote: GitContinueRevalidationSame, workspace: GitContinueWorkspaceRevalidationChanged, wantOutcome: "workspace-changed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			evidence := validGitContinueEvidenceForDecisionTest()
			evidence.RemoteRevalidation = test.remote
			evidence.WorkspaceRevalidation = test.workspace
			if test.workspace == GitContinueWorkspaceRevalidationFailed || test.workspace == GitContinueWorkspaceRevalidationChanged {
				evidence.ResultingHead = ""
			}
			if test.workspace == GitContinueWorkspaceRevalidationChanged {
				evidence.Clean = false
			}
			if test.workspace == GitContinueWorkspaceRevalidationFailed {
				evidence.CleanKnown = false
				evidence.Clean = false
			}
			decision := DecideGitContinue(evidence)
			if decision.Advance || decision.NeedEvidence || decision.Result.Outcome != test.wantOutcome {
				t.Fatalf("decision = %+v, want no authority and outcome %q", decision, test.wantOutcome)
			}
			if decision.Result.ResultingHead != test.wantHead || decision.Result.Clean != test.wantClean {
				t.Fatalf("failed revalidation reported head/clean = %q/%t, want %q/%t", decision.Result.ResultingHead, decision.Result.Clean, test.wantHead, test.wantClean)
			}
		})
	}
	evidence := validGitContinueEvidenceForDecisionTest()
	evidence.RemoteRevalidation = GitContinueRevalidationSame
	evidence.WorkspaceRevalidation = GitContinueWorkspaceRevalidationSame
	evidence.ResultingHeadKnown = true
	evidence.ResultingBranchVerified = true
	evidence.ResultingCleanKnown = true
	evidence.ResultingClean = true
	decision := DecideGitContinue(evidence)
	if !decision.Advance || decision.NeedEvidence || decision.Result.Outcome != "advance-authorized" {
		t.Fatalf("fully revalidated decision = %+v", decision)
	}
	evidence.Advancement = GitContinueAdvanceNotApplied
	interrupted := DecideGitContinue(evidence).Result
	if interrupted.Status != "refused" || interrupted.Outcome != "advance-interrupted" {
		t.Fatalf("interrupted advancement = %+v", interrupted)
	}
	evidence.Advancement = GitContinueAdvanceVerified
	evidence.ResultingHead = evidence.VerifiedRemoteHead
	advanced := DecideGitContinue(evidence).Result
	if advanced.Status != "completed" || advanced.Outcome != "advanced" || advanced.ResultingHead != evidence.VerifiedRemoteHead {
		t.Fatalf("verified advancement = %+v", advanced)
	}
}

func TestDecideGitContinueAssessesAttemptedAdvancementFromPostMutationEvidence(t *testing.T) {
	verified := validGitContinueEvidenceForDecisionTest()
	verified.Advancement = GitContinueAdvanceVerified
	verified.ResultingHead = verified.VerifiedRemoteHead
	verified.ResultingHeadKnown = true
	verified.ResultingBranchVerified = true
	verified.ResultingCleanKnown = true
	verified.ResultingClean = true
	verified.WorkspaceAvailable = false
	verified.CleanKnown = false
	result := DecideGitContinue(verified)
	if result.Advance || result.NeedEvidence || result.Result.Status != "completed" ||
		result.Result.Outcome != "advanced" || result.Result.ResultingHead != verified.VerifiedRemoteHead {
		t.Fatalf("verified advancement = %+v, want exact verified resulting HEAD despite pre-mutation classifications", result)
	}

	interrupted := verified
	interrupted.Advancement = GitContinueAdvanceNotApplied
	interrupted.ResultingHead = interrupted.PreviousHead
	result = DecideGitContinue(interrupted)
	if result.Advance || result.NeedEvidence || result.Result.Status != "refused" ||
		result.Result.Outcome != "advance-interrupted" || result.Result.ResultingHead != interrupted.PreviousHead {
		t.Fatalf("proven interrupted advancement = %+v", result)
	}

	cases := []struct {
		name      string
		evidence  GitContinueEvidence
		wantHead  string
		wantClean bool
	}{
		{
			name: "dirty resulting state",
			evidence: func() GitContinueEvidence {
				e := verified
				e.ResultingClean = false
				return e
			}(),
			wantHead:  verified.VerifiedRemoteHead,
			wantClean: false,
		},
		{
			name: "partial advancement",
			evidence: func() GitContinueEvidence {
				e := verified
				e.Advancement = GitContinueAdvanceFailed
				e.ResultingHead = "3333333333333333333333333333333333333333"
				return e
			}(),
			wantHead:  "3333333333333333333333333333333333333333",
			wantClean: true,
		},
		{
			name: "resulting HEAD unavailable",
			evidence: func() GitContinueEvidence {
				e := verified
				e.Advancement = GitContinueAdvanceFailed
				e.ResultingHead = ""
				e.ResultingHeadKnown = false
				return e
			}(),
			wantHead:  "",
			wantClean: true,
		},
		{
			name: "post-mutation verification unavailable",
			evidence: func() GitContinueEvidence {
				e := verified
				e.Advancement = GitContinueAdvanceFailed
				e.ResultingHeadKnown = false
				e.ResultingBranchVerified = false
				e.ResultingCleanKnown = false
				e.ResultingHead = ""
				return e
			}(),
			wantHead:  "",
			wantClean: false,
		},
		{
			name: "unknown advancement evidence",
			evidence: func() GitContinueEvidence {
				e := verified
				e.Advancement = "unknown"
				return e
			}(),
			wantHead:  verified.VerifiedRemoteHead,
			wantClean: true,
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := DecideGitContinue(test.evidence)
			if got.Advance || got.NeedEvidence || got.Result.Status != "uncertain" ||
				got.Result.Outcome != "advance-unverified" {
				t.Fatalf("decision = %+v, want uncertain advancement with no mutation authority", got)
			}
			if got.Result.ResultingHead != test.wantHead || got.Result.Clean != test.wantClean {
				t.Fatalf("resulting head/clean = %q/%t, want %q/%t", got.Result.ResultingHead, got.Result.Clean, test.wantHead, test.wantClean)
			}
		})
	}
}
