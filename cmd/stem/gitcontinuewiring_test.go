package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/opentendril/opentendril/cmd/stem/internal/conductor"
	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

func TestGitContinueExecutionPreservesSubstrateAndWorkspaceResolutionOutcomes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	repository := filepath.Join(t.TempDir(), "substrate")
	if err := os.MkdirAll(repository, 0o755); err != nil {
		t.Fatal(err)
	}
	gitContinueWiringGit(t, repository, "init", "-q", "-b", "main")
	gitContinueWiringGit(t, repository, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-q", "--allow-empty", "-m", "base")

	config := &conductor.SubstratesConfig{Substrates: map[string]conductor.SubstrateSpec{
		"demo": {Path: repository, Branch: "main"},
	}}
	for _, test := range []struct {
		name      string
		substrate string
		config    *conductor.SubstratesConfig
		want      string
	}{
		{name: "unavailable substrate", substrate: "missing", config: config, want: core.GitContinueFailureSubstrateUnavailable},
		{name: "unavailable substrate checkout", substrate: "demo", config: &conductor.SubstratesConfig{Substrates: map[string]conductor.SubstrateSpec{"demo": {Path: filepath.Join(t.TempDir(), "missing")}}}, want: core.GitContinueFailureSubstrateUnavailable},
		{name: "unavailable delegated workspace", substrate: "demo", config: config, want: core.GitContinueFailureWorkspaceUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := invokeWiredGitContinue(t, test.config, test.substrate)
			var continueErr core.GitContinueError
			if !errors.As(err, &continueErr) || continueErr.Category != test.want {
				t.Fatalf("execution error = %v, want bounded category %q", err, test.want)
			}
		})
	}
}

func TestGitContinueExecutionPreservesUncertainOwnershipOutcome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	repository := filepath.Join(t.TempDir(), "substrate")
	if err := os.MkdirAll(repository, 0o755); err != nil {
		t.Fatal(err)
	}
	gitContinueWiringGit(t, repository, "init", "-q", "-b", "main")
	gitContinueWiringGit(t, repository, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-q", "--allow-empty", "-m", "base")
	workspace := filepath.Join(home, ".tendril", "workspaces", "demo", "pollen-one")
	if err := os.MkdirAll(filepath.Dir(workspace), 0o755); err != nil {
		t.Fatal(err)
	}
	gitContinueWiringGit(t, repository, "worktree", "add", "-q", "-b", "feat/unowned", workspace, "main")

	config := &conductor.SubstratesConfig{Substrates: map[string]conductor.SubstrateSpec{
		"demo": {Path: repository, Branch: "main"},
	}}
	err := invokeWiredGitContinue(t, config, "demo")
	var continueErr core.GitContinueError
	if !errors.As(err, &continueErr) || continueErr.Category != core.GitContinueFailureOwnershipUnverified {
		t.Fatalf("execution error = %v, want bounded category %q", err, core.GitContinueFailureOwnershipUnverified)
	}
}

func TestGitContinueWorkspaceResolutionCategoriesRemainDistinct(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		want string
	}{
		{name: "absent workspace", err: conductor.ErrDelegatedWorkspaceAbsent, want: core.GitContinueFailureWorkspaceUnavailable},
		{name: "uncertain ownership", err: conductor.ErrDelegatedWorkspaceOwnershipUnverified, want: core.GitContinueFailureOwnershipUnverified},
		{name: "terminal merged workspace", err: conductor.ErrDelegatedWorkspaceTerminalMerged, want: core.GitContinueFailureTerminalMerged},
		{name: "other workspace evidence failure", err: errors.New("unavailable evidence"), want: core.GitContinueFailureWorkspaceUnverified},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := classifyGitContinueWorkspaceResolutionError(test.err)
			if got.Category != test.want {
				t.Fatalf("resolution error category = %q, want %q", got.Category, test.want)
			}
		})
	}
}

func invokeWiredGitContinue(t *testing.T, config *conductor.SubstratesConfig, substrate string) error {
	t.Helper()
	request := core.DelegationRequest{
		Pollen: "pollen-one", OperationClass: core.CapGitContinue,
		Substrate: substrate, Impact: core.DelegationImpactMedium,
	}
	ctx := core.WithAuthorizedDelegationRequest(core.WithPollen(context.Background(), request.Pollen), request)
	service := core.NewService(nil).WithGit(gitOperationsForConfig(config))
	_, err := service.GitContinue(ctx, core.GitContinueInput{Substrate: substrate, Branch: "feat/continue"})
	return err
}

func gitContinueWiringGit(t *testing.T, repository string, args ...string) {
	t.Helper()
	commandArgs := append([]string{"-C", repository}, args...)
	command := exec.Command("git", commandArgs...)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
}
