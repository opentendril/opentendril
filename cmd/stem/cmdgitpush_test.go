package main

import (
	"context"
	"strings"
	"testing"

	"github.com/opentendril/opentendril/cmd/stem/internal/conductor"
	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

func TestGitOperationsPushForwardsConfiguredBranchAndIgnoresProtectDefaultBranchFalse(t *testing.T) {
	origin := t.TempDir()
	runGitApplyTestGit(t, origin, "init", "-q", "--bare")

	repo := t.TempDir()
	runGitApplyTestGit(t, repo, "init", "-q", "-b", "trunk")
	runGitApplyTestGit(t, repo, "config", "user.email", "test@example.com")
	runGitApplyTestGit(t, repo, "config", "user.name", "Test User")
	runGitApplyTestGit(t, repo, "commit", "-q", "--allow-empty", "-m", "initial")
	runGitApplyTestGit(t, repo, "remote", "add", "origin", origin)

	protectDefault := false
	config := &conductor.SubstratesConfig{Substrates: map[string]conductor.SubstrateSpec{
		"demo": {
			Path:                 repo,
			Branch:               "trunk",
			ProtectDefaultBranch: &protectDefault,
			Auth:                 conductor.AuthSpec{Method: "none"},
		},
	}}
	push := gitOperationsForConfig(config).Push
	if push == nil {
		t.Fatal("git.push Core execution port is not wired")
	}

	ctx := context.Background()
	for _, branch := range []string{"", "trunk", "refs/heads/trunk"} {
		result, err := push(ctx, core.GitPushSpec{Substrate: "demo", Branch: branch})
		if err == nil {
			t.Fatalf("push for branch %q succeeded despite configured default branch trunk", branch)
		}
		if result.PushEvidence != "correction-required" {
			t.Fatalf("push result for protected branch %q = %+v, want correction-required evidence", branch, result)
		}
		if !strings.Contains(err.Error(), "trunk") || !strings.Contains(err.Error(), "from config") {
			t.Fatalf("push error for %q = %v, want refusal citing trunk from config", branch, err)
		}
	}

	runGitApplyTestGit(t, repo, "checkout", "-q", "-b", "feat/allowed")
	result, err := push(ctx, core.GitPushSpec{Substrate: "demo"})
	if err != nil {
		t.Fatalf("push on feature branch failed: %v", err)
	}
	if result.Status != "pushed" || result.Branch != "feat/allowed" || result.PushEvidence != "updated" {
		t.Fatalf("result = %+v, want pushed feat/allowed", result)
	}
}

func TestGitOperationsPushClassifiesMissingSubstrateAsCorrectionRequired(t *testing.T) {
	result, err := gitOperationsForConfig(nil).Push(context.Background(), core.GitPushSpec{Substrate: "missing"})
	if err == nil || result.PushEvidence != "correction-required" {
		t.Fatalf("push result = %+v, err=%v; want bounded pre-publication correction evidence", result, err)
	}
}
