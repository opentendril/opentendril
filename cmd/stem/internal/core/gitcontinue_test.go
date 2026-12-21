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
