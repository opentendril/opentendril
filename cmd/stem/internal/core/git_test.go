package core

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// newGitService wires a Service with a stubbed git port and returns the
// captured spec of the last commit.
func newGitService(t *testing.T) (*Service, *GitCommitSpec) {
	t.Helper()
	captured := &GitCommitSpec{}
	svc := NewService(nil).WithGit(GitOperations{
		Commit: func(_ context.Context, spec GitCommitSpec) (GitCommitResult, error) {
			*captured = spec
			return GitCommitResult{Status: "committed", CommitHash: "deadbeef"}, nil
		},
	})
	return svc, captured
}

func TestGitCommitValidatesInput(t *testing.T) {
	svc, _ := newGitService(t)
	ctx := context.Background()

	if _, err := svc.GitCommit(ctx, GitCommitInput{Message: "chore: tidy"}); err == nil {
		t.Fatal("missing substrate accepted")
	}
	if _, err := svc.GitCommit(ctx, GitCommitInput{Substrate: "core"}); err == nil {
		t.Fatal("missing message accepted")
	}
	if _, err := svc.GitCommit(ctx, GitCommitInput{Substrate: "core", Message: "  "}); err == nil {
		t.Fatal("blank message accepted")
	}
}

func TestGitCommitNotWired(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.GitCommit(context.Background(), GitCommitInput{Substrate: "core", Message: "chore: tidy"})
	if err == nil || !strings.Contains(err.Error(), "not wired") {
		t.Fatalf("unwired git commit error = %v, want a not-wired report", err)
	}
}

func TestGitPushValidatesInput(t *testing.T) {
	captured := &GitPushSpec{}
	svc := NewService(nil).WithGit(GitOperations{
		Push: func(_ context.Context, spec GitPushSpec) (GitPushResult, error) {
			*captured = spec
			return GitPushResult{Status: "pushed", Branch: spec.Branch}, nil
		},
	})
	ctx := context.Background()

	if _, err := svc.GitPush(ctx, GitPushInput{}); err == nil {
		t.Fatal("missing substrate accepted")
	}
	if _, err := svc.GitPush(ctx, GitPushInput{Substrate: "  "}); err == nil {
		t.Fatal("blank substrate accepted")
	}

	// A push with only a substrate is valid: the branch is optional (empty
	// means the workspace's current branch), unlike commit which requires a
	// message.
	if _, err := svc.GitPush(ctx, GitPushInput{Substrate: " core ", Branch: " feature/x "}); err != nil {
		t.Fatalf("push: %v", err)
	}
	if captured.Substrate != "core" || captured.Branch != "feature/x" {
		t.Fatalf("spec = %+v, want trimmed substrate/branch", captured)
	}
}

func TestGitPushNotWired(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.GitPush(context.Background(), GitPushInput{Substrate: "core"})
	if err == nil || !strings.Contains(err.Error(), "not wired") {
		t.Fatalf("unwired git push error = %v, want a not-wired report", err)
	}
}

func TestGitCommitDeliveryClassification(t *testing.T) {
	cases := []struct {
		name               string
		port               GitCommitResult
		portErr            error
		wantStatus         string
		wantMode           string
		wantPublication    string
		wantReconciliation string
		wantDeliveryAction string
		wantCommitHash     string
	}{
		{
			name:       "local commit needs push",
			port:       GitCommitResult{Status: "committed", CommitHash: "local-sha", EffectiveCommitMode: "local", PublicationEvidence: "not-published"},
			wantStatus: "committed", wantMode: "local", wantPublication: "not-published", wantReconciliation: "not-required", wantDeliveryAction: "push", wantCommitHash: "local-sha",
		},
		{
			name:       "api commit is already published",
			port:       GitCommitResult{Status: "committed", CommitHash: "api-sha", EffectiveCommitMode: "api", PublicationEvidence: "confirmed", ReconciliationEvidence: "complete"},
			wantStatus: "committed", wantMode: "api", wantPublication: "confirmed", wantReconciliation: "complete", wantDeliveryAction: "none", wantCommitHash: "api-sha",
		},
		{
			name:       "api no-op is unchanged",
			port:       GitCommitResult{Status: "nothing-to-commit", EffectiveCommitMode: "api", PublicationEvidence: "not-published"},
			wantStatus: "nothing-to-commit", wantMode: "api", wantPublication: "unchanged", wantReconciliation: "not-required", wantDeliveryAction: "none",
		},
		{
			name:       "published api commit with failed local reconciliation",
			port:       GitCommitResult{Status: "failed", CommitHash: "api-sha", EffectiveCommitMode: "api", PublicationEvidence: "confirmed", ReconciliationEvidence: "failed"},
			portErr:    errors.New("workspace reconciliation failed"),
			wantStatus: "failed", wantMode: "api", wantPublication: "confirmed", wantReconciliation: "failed", wantDeliveryAction: "none", wantCommitHash: "api-sha",
		},
		{
			name:       "ambiguous api publication remains unresolved",
			port:       GitCommitResult{Status: "failed", EffectiveCommitMode: "api", PublicationEvidence: "uncertain", ReconciliationEvidence: "failed"},
			portErr:    errors.New("publication outcome unresolved"),
			wantStatus: "failed", wantMode: "api", wantPublication: "unknown", wantReconciliation: "failed", wantDeliveryAction: "verify-publication",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewService(nil).WithGit(GitOperations{
				Commit: func(context.Context, GitCommitSpec) (GitCommitResult, error) { return tc.port, tc.portErr },
			})
			got, err := svc.GitCommit(context.Background(), GitCommitInput{Substrate: "core", Message: "feat: result"})
			if (err != nil) != (tc.portErr != nil) {
				t.Fatalf("error = %v, want error=%t", err, tc.portErr != nil)
			}
			if got.Status != tc.wantStatus || got.CommitMode != tc.wantMode || got.PublicationState != tc.wantPublication || got.ReconciliationState != tc.wantReconciliation || got.DeliveryAction != tc.wantDeliveryAction || got.CommitHash != tc.wantCommitHash {
				t.Fatalf("result = %+v", got)
			}
		})
	}
}

func TestGitPushDeliveryClassification(t *testing.T) {
	cases := []struct {
		name               string
		evidence           string
		portErr            error
		wantStatus         string
		wantPublication    string
		wantDeliveryAction string
	}{
		{name: "remote updated", evidence: "updated", wantStatus: "pushed", wantPublication: "updated", wantDeliveryAction: "none"},
		{name: "remote already current", evidence: "already-current", wantStatus: "pushed", wantPublication: "already-current", wantDeliveryAction: "none"},
		{name: "rejected", evidence: "rejected", portErr: errors.New("rejected"), wantStatus: "rejected", wantPublication: "rejected", wantDeliveryAction: "correct-and-retry"},
		{name: "deterministic refusal", evidence: "correction-required", portErr: errors.New("refused"), wantStatus: "failed", wantPublication: "not-published", wantDeliveryAction: "correct-request"},
		{name: "safe pre-invocation retry", evidence: "retryable", portErr: errors.New("not started"), wantStatus: "failed", wantPublication: "not-published", wantDeliveryAction: "retry-push"},
		{name: "uncertain after invocation", evidence: "uncertain", portErr: errors.New("uncertain"), wantStatus: "uncertain", wantPublication: "unknown", wantDeliveryAction: "verify-publication"},
		{name: "missing evidence with error", evidence: "", portErr: errors.New("opaque failure"), wantStatus: "uncertain", wantPublication: "unknown", wantDeliveryAction: "verify-publication"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewService(nil).WithGit(GitOperations{
				Push: func(context.Context, GitPushSpec) (GitPushResult, error) {
					return GitPushResult{Branch: "feat/result", PushEvidence: tc.evidence}, tc.portErr
				},
			})
			got, err := svc.GitPush(context.Background(), GitPushInput{Substrate: "core"})
			if (err != nil) != (tc.portErr != nil) {
				t.Fatalf("error = %v, want error=%t", err, tc.portErr != nil)
			}
			if got.Status != tc.wantStatus || got.PublicationState != tc.wantPublication || got.DeliveryAction != tc.wantDeliveryAction {
				t.Fatalf("result = %+v", got)
			}
		})
	}

	for _, input := range []GitPushInput{{Substrate: "core"}, {Substrate: ""}} {
		got, err := NewService(nil).GitPush(context.Background(), input)
		if err == nil || got.Status != "failed" || got.PublicationState != "not-published" || got.DeliveryAction != "correct-request" {
			t.Fatalf("preflight input %+v = %+v, err=%v; want structured correction-required failure", input, got, err)
		}
	}
}

func TestGitCommitPathsNormalized(t *testing.T) {
	svc, captured := newGitService(t)
	ctx := context.Background()

	if _, err := svc.GitCommit(ctx, GitCommitInput{Substrate: "core", Message: "chore: tidy", Paths: []string{" a.go ", "", "  ", "b.go"}}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if len(captured.Paths) != 2 || captured.Paths[0] != "a.go" || captured.Paths[1] != "b.go" {
		t.Fatalf("spec paths = %v, want the trimmed non-blank entries", captured.Paths)
	}

	// An all-blank path list degrades to "stage all changes" (nil), the same
	// as omitting it.
	if _, err := svc.GitCommit(ctx, GitCommitInput{Substrate: "core", Message: "chore: tidy", Paths: []string{"", "  "}}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if captured.Paths != nil {
		t.Fatalf("spec paths = %v, want nil for an all-blank list", captured.Paths)
	}
}

func TestGitPRValidatesInput(t *testing.T) {
	captured := &GitPRSpec{}
	svc := NewService(nil).WithGit(GitOperations{
		PullRequest: func(_ context.Context, spec GitPRSpec) (GitPRResult, error) {
			*captured = spec
			return GitPRResult{Status: "created", Number: 1}, nil
		},
	})
	ctx := context.Background()

	if _, err := svc.GitPR(ctx, GitPRInput{Title: "feat: x"}); err == nil {
		t.Fatal("missing substrate accepted")
	}
	if _, err := svc.GitPR(ctx, GitPRInput{Substrate: "  ", Title: "feat: x"}); err == nil {
		t.Fatal("blank substrate accepted")
	}
	if _, err := svc.GitPR(ctx, GitPRInput{Substrate: "core"}); err == nil {
		t.Fatal("missing title accepted")
	}
	if _, err := svc.GitPR(ctx, GitPRInput{Substrate: "core", Title: "   "}); err == nil {
		t.Fatal("blank title accepted")
	}

	// Head and base are optional at this layer on purpose: an omitted head is
	// read from the workspace and an omitted base is read from the repository
	// by the execution port. Neither is defaulted to a guessed branch name
	// here — the Core must not invent branches.
	if _, err := svc.GitPR(ctx, GitPRInput{Substrate: " core ", Title: " feat: grow ", Draft: true}); err != nil {
		t.Fatalf("pull request: %v", err)
	}
	if captured.Substrate != "core" || captured.Title != "feat: grow" {
		t.Fatalf("spec = %+v, want trimmed substrate/title", captured)
	}
	if captured.Head != "" || captured.Base != "" {
		t.Fatalf("spec = %+v, want empty head/base passed through for the execution port to resolve", captured)
	}
	if !captured.Draft {
		t.Fatalf("spec = %+v, want draft carried through", captured)
	}
}

func TestGitPRNotWired(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.GitPR(context.Background(), GitPRInput{Substrate: "core", Title: "feat: x"})
	if err == nil || !strings.Contains(err.Error(), "not wired") {
		t.Fatalf("unwired git pull request error = %v, want a not-wired report", err)
	}
}

func TestGitPRUpdateValidatesAndPreservesPresence(t *testing.T) {
	title, body, draft := "Updated title", "", false
	var captured GitPRUpdateSpec
	called := 0
	svc := NewService(nil).WithGit(GitOperations{
		UpdatePullRequest: func(_ context.Context, spec GitPRUpdateSpec) (GitPRUpdateResult, error) {
			called++
			captured = spec
			return GitPRUpdateResult{Status: "updated", Number: spec.Number, Draft: *spec.Draft}, nil
		},
	})

	for _, input := range []GitPRUpdateInput{
		{Number: 42, Title: &title},
		{Substrate: " ", Number: 42, Title: &title},
		{Substrate: "core", Number: 0, Title: &title},
		{Substrate: "core", Number: -2, Title: &title},
		{Substrate: "core", Number: 42},
		{Substrate: "core", Number: 42, Title: new(string)},
	} {
		if _, err := svc.GitPRUpdate(context.Background(), input); err == nil {
			t.Fatalf("invalid update input %+v accepted", input)
		}
	}
	if called != 0 {
		t.Fatalf("invalid inputs invoked update port %d times", called)
	}

	result, err := svc.GitPRUpdate(context.Background(), GitPRUpdateInput{
		Substrate: " core ", Number: 42, Title: &title, Body: &body, Draft: &draft,
	})
	if err != nil {
		t.Fatalf("GitPRUpdate: %v", err)
	}
	if result.Number != 42 || result.Draft {
		t.Fatalf("result = %+v, want number 42 and explicit ready state", result)
	}
	if called != 1 || captured.Substrate != "core" || captured.Number != 42 || captured.Title == nil || *captured.Title != title || captured.Body == nil || *captured.Body != "" || captured.Draft == nil || *captured.Draft {
		t.Fatalf("port call count/spec = %d/%+v, want trimmed substrate and explicit title, empty body, and false draft", called, captured)
	}
}

func TestGitPRUpdateNotWired(t *testing.T) {
	_, err := NewService(nil).GitPRUpdate(context.Background(), GitPRUpdateInput{Substrate: "core", Number: 42, Body: new(string)})
	if err == nil || !strings.Contains(err.Error(), "not wired") {
		t.Fatalf("unwired git.pr.update error = %v, want a not-wired report", err)
	}
}

func TestGitBranchValidatesInput(t *testing.T) {
	captured := &GitBranchSpec{}
	svc := NewService(nil).WithGit(GitOperations{
		Branch: func(_ context.Context, spec GitBranchSpec) (GitBranchResult, error) {
			*captured = spec
			return GitBranchResult{Status: "created", Branch: spec.Branch}, nil
		},
	})
	ctx := context.Background()

	if _, err := svc.GitBranch(ctx, GitBranchInput{Branch: "feat/x"}); err == nil {
		t.Fatal("missing substrate accepted")
	}
	if _, err := svc.GitBranch(ctx, GitBranchInput{Substrate: "core"}); err == nil {
		t.Fatal("missing branch accepted")
	}
	if _, err := svc.GitBranch(ctx, GitBranchInput{Substrate: "core", Branch: "  "}); err == nil {
		t.Fatal("blank branch accepted")
	}
	if _, err := svc.GitBranch(ctx, GitBranchInput{Substrate: " core ", Branch: " feat/x ", FromDefault: true}); err != nil {
		t.Fatalf("branch: %v", err)
	}
	if captured.Substrate != "core" || captured.Branch != "feat/x" || !captured.FromDefault {
		t.Fatalf("spec = %+v, want trimmed substrate/branch and fromDefault preserved", captured)
	}
}

func TestGitBranchNotWired(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.GitBranch(context.Background(), GitBranchInput{Substrate: "core", Branch: "feat/x"})
	if err == nil || !strings.Contains(err.Error(), "not wired") {
		t.Fatalf("unwired git branch error = %v, want a not-wired report", err)
	}
}

func TestGitStatusValidatesInput(t *testing.T) {
	captured := &GitStatusSpec{}
	svc := NewService(nil).WithGit(GitOperations{
		Status: func(_ context.Context, spec GitStatusSpec) (GitStatusResult, error) {
			*captured = spec
			return GitStatusResult{Branch: "feat/x", CommitAllowed: true}, nil
		},
	})
	ctx := context.Background()

	if _, err := svc.GitStatus(ctx, GitStatusInput{}); err == nil {
		t.Fatal("missing substrate accepted")
	}
	if _, err := svc.GitStatus(ctx, GitStatusInput{Substrate: "  "}); err == nil {
		t.Fatal("blank substrate accepted")
	}
	if _, err := svc.GitStatus(ctx, GitStatusInput{Substrate: " core "}); err != nil {
		t.Fatalf("status: %v", err)
	}
	if captured.Substrate != "core" {
		t.Fatalf("spec = %+v, want a trimmed substrate", captured)
	}
}

func TestGitStatusNotWired(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.GitStatus(context.Background(), GitStatusInput{Substrate: "core"})
	if err == nil || !strings.Contains(err.Error(), "not wired") {
		t.Fatalf("unwired git status error = %v, want a not-wired report", err)
	}
}
