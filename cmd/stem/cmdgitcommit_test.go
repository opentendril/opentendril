package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

func TestGitCommitExecutionRefusesUnconfiguredPathSubstrateWithoutPanicOrFallback(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	repository := t.TempDir()
	gitCommitWiringGit(t, repository, "init", "-q", "-b", "main")
	gitCommitWiringGit(t, repository, "config", "user.name", "Ambient Repository Identity")
	gitCommitWiringGit(t, repository, "config", "user.email", "ambient@example.invalid")
	if err := os.WriteFile(filepath.Join(repository, "change.txt"), []byte("before\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCommitWiringGit(t, repository, "add", "change.txt")
	gitCommitWiringGit(t, repository, "commit", "-q", "-m", "base")
	headBefore := gitCommitWiringGit(t, repository, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(repository, "change.txt"), []byte("after\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	service := core.NewService(nil).WithGit(gitOperationsForConfig(nil))
	result, err := service.GitCommit(context.Background(), core.GitCommitInput{
		Substrate: repository,
		Message:   "feat: refuse unattributed path commit",
	})
	if err == nil || !strings.Contains(err.Error(), "no configured commit identity") {
		t.Fatalf("commit result = %+v, err=%v; want safe missing-identity refusal", result, err)
	}
	if result.Status != "failed" || result.CommitMode != "local" || result.PublicationState != "not-published" {
		t.Fatalf("delivery result = %+v; want classified local refusal", result)
	}
	if headAfter := gitCommitWiringGit(t, repository, "rev-parse", "HEAD"); headAfter != headBefore {
		t.Fatalf("HEAD changed from %s to %s after identity refusal", headBefore, headAfter)
	}
	if status := gitCommitWiringGit(t, repository, "status", "--porcelain"); status != "M change.txt" {
		t.Fatalf("workspace status = %q after refusal, want the original uncommitted change", status)
	}
}

func gitCommitWiringGit(t *testing.T, repository string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", repository}, args...)...)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v (%s)", args, err, output)
	}
	return strings.TrimSpace(string(output))
}
