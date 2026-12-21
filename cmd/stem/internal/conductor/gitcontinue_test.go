package conductor

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

type gitContinueFixture struct {
	repository string
	workspace  string
	remote     string
	remoteURL  string
	branch     string
	pollen     string
	base       string
}

func newGitContinueFixture(t *testing.T) gitContinueFixture {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	repository := filepath.Join(root, "repository")
	remote := filepath.Join(root, "remote.git")
	workspace := filepath.Join(delegatedWorkspaceRoot(), "demo", "continue-pollen")
	branch := "feat/continue"
	initFetchTestRepo(t, remote, true)
	initFetchTestRepo(t, repository, false)
	configureFetchTestIdentity(t, repository)
	writeFetchTestFile(t, repository, ".gitignore", "ignored.txt\n")
	writeFetchTestFile(t, repository, "tracked.txt", "base\n")
	gitFetchTestGit(t, repository, "add", ".gitignore", "tracked.txt")
	gitFetchTestGit(t, repository, "commit", "-m", "base")
	base := gitFetchTestGit(t, repository, "rev-parse", "HEAD")
	remoteURL := (&url.URL{Scheme: "file", Path: remote}).String()
	gitFetchTestGit(t, repository, "remote", "add", "origin", remoteURL)
	gitFetchTestGit(t, repository, "push", "origin", "main")
	gitFetchTestGit(t, repository, "update-ref", "refs/remotes/origin/main", base)
	gitFetchTestGit(t, repository, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	if err := os.MkdirAll(filepath.Dir(workspace), 0o755); err != nil {
		t.Fatal(err)
	}
	gitFetchTestGit(t, repository, "worktree", "add", "-q", "-b", branch, workspace, base)
	if err := RegisterOwnedRef(OwnedRef{
		Repository: repository, Branch: branch, Purpose: PurposeDelegatedWorkspace,
		Pollen: "continue-pollen", Base: base, RetainEmpty: true,
	}); err != nil {
		t.Fatalf("register workspace ownership: %v", err)
	}
	gitFetchTestGit(t, repository, "push", "origin", branch)
	return gitContinueFixture{repository: repository, workspace: workspace, remote: remote, remoteURL: remoteURL, branch: branch, pollen: "continue-pollen", base: base}
}

func (f gitContinueFixture) execution() GitContinueExecution {
	return GitContinueExecution{
		Workspace: f.workspace, Repository: f.repository, Substrate: "demo", Pollen: f.pollen,
		Branch: f.branch, CommitMode: "local", ConfiguredBranch: "main", RemoteURL: f.remoteURL,
	}
}

func (f gitContinueFixture) advanceRemote(t *testing.T) string {
	t.Helper()
	remoteWorktree := filepath.Join(filepath.Dir(f.repository), "remote-worktree")
	gitFetchTestGit(t, f.repository, "worktree", "add", "-q", "-b", "remote-edit", remoteWorktree, f.base)
	writeFetchTestFile(t, remoteWorktree, "remote.txt", "collaborator update\n")
	gitFetchTestGit(t, remoteWorktree, "add", "remote.txt")
	gitFetchTestGit(t, remoteWorktree, "commit", "-m", "collaborator update")
	remoteHead := gitFetchTestGit(t, remoteWorktree, "rev-parse", "HEAD")
	gitFetchTestGit(t, remoteWorktree, "push", "origin", "HEAD:refs/heads/"+f.branch)
	return remoteHead
}

func TestRunGitContinueFastForwardsExactBranchWithoutTrackingRefMutation(t *testing.T) {
	f := newGitContinueFixture(t)
	remoteHead := f.advanceRemote(t)
	trackedBefore := gitFetchTestGit(t, f.repository, "for-each-ref", "--format=%(refname) %(objectname) %(symref)", "refs/remotes/origin")
	fetchHeadPath := filepath.Join(f.repository, ".git", "FETCH_HEAD")
	if err := os.WriteFile(fetchHeadPath, []byte("sentinel\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{allowFileTransport: true})
	if err != nil {
		t.Fatalf("continue: %v", err)
	}
	if result.Status != "completed" || result.Outcome != "advanced" || result.ResultingHead != remoteHead || result.VerifiedRemoteHead != remoteHead || !result.Clean || result.CommitMode != "local" {
		t.Fatalf("continuation result = %+v, want exact clean fast-forward to %s", result, remoteHead)
	}
	if result.Pollen != f.pollen || !result.Isolated || result.Branch != f.branch || result.PreviousHead != f.base {
		t.Fatalf("workspace identity/evidence = %+v", result)
	}
	if got := gitFetchTestGit(t, f.workspace, "rev-parse", "HEAD"); got != remoteHead {
		t.Fatalf("workspace HEAD = %s, want %s", got, remoteHead)
	}
	if got := gitFetchTestGit(t, f.repository, "for-each-ref", "--format=%(refname) %(objectname) %(symref)", "refs/remotes/origin"); got != trackedBefore {
		t.Fatalf("unrelated tracking refs changed:\nbefore: %s\nafter: %s", trackedBefore, got)
	}
	if got, err := os.ReadFile(fetchHeadPath); err != nil || string(got) != "sentinel\n" {
		t.Fatalf("FETCH_HEAD changed: %q, %v", got, err)
	}
}

func TestRunGitContinueEqualHeadReportsCurrentAndCleanlinessWithoutMutation(t *testing.T) {
	f := newGitContinueFixture(t)
	if err := os.WriteFile(filepath.Join(f.workspace, "tracked.txt"), []byte("local edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{allowFileTransport: true})
	if err != nil {
		t.Fatalf("continue current: %v", err)
	}
	if result.Outcome != "current" || result.Clean || result.PreviousHead != f.base || result.ResultingHead != f.base {
		t.Fatalf("current result = %+v, want unchanged HEAD and accurate dirty state", result)
	}
	if got := gitFetchTestGit(t, f.workspace, "rev-parse", "HEAD"); got != f.base {
		t.Fatalf("current continuation moved HEAD to %s", got)
	}
}

func TestRunGitContinueClassifiesAheadDivergedAndDirtyStates(t *testing.T) {
	t.Run("ahead", func(t *testing.T) {
		f := newGitContinueFixture(t)
		writeFetchTestFile(t, f.workspace, "local.txt", "local work\n")
		gitFetchTestGit(t, f.workspace, "add", "local.txt")
		gitFetchTestGit(t, f.workspace, "commit", "-m", "local work")
		localHead := gitFetchTestGit(t, f.workspace, "rev-parse", "HEAD")
		result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{allowFileTransport: true})
		if err != nil || result.Outcome != "ahead" || result.ResultingHead != localHead {
			t.Fatalf("ahead result = %+v, %v", result, err)
		}
	})
	t.Run("diverged", func(t *testing.T) {
		f := newGitContinueFixture(t)
		f.advanceRemote(t)
		writeFetchTestFile(t, f.workspace, "local.txt", "local work\n")
		gitFetchTestGit(t, f.workspace, "add", "local.txt")
		gitFetchTestGit(t, f.workspace, "commit", "-m", "local work")
		localHead := gitFetchTestGit(t, f.workspace, "rev-parse", "HEAD")
		result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{allowFileTransport: true})
		if err != nil || result.Outcome != "diverged" || result.ResultingHead != localHead {
			t.Fatalf("diverged result = %+v, %v", result, err)
		}
	})
	t.Run("ignored content", func(t *testing.T) {
		f := newGitContinueFixture(t)
		remoteHead := f.advanceRemote(t)
		path := filepath.Join(f.workspace, "ignored.txt")
		if err := os.WriteFile(path, []byte("keep me\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{allowFileTransport: true})
		if err != nil || result.Outcome != "dirty" || result.Clean || result.ResultingHead != f.base || result.VerifiedRemoteHead != remoteHead {
			t.Fatalf("dirty result = %+v, %v", result, err)
		}
		if contents, err := os.ReadFile(path); err != nil || string(contents) != "keep me\n" {
			t.Fatalf("ignored content changed: %q, %v", contents, err)
		}
	})
	for _, state := range []string{"staged", "unstaged", "untracked"} {
		t.Run(state+" content", func(t *testing.T) {
			f := newGitContinueFixture(t)
			remoteHead := f.advanceRemote(t)
			path := filepath.Join(f.workspace, "tracked.txt")
			if state == "untracked" {
				path = filepath.Join(f.workspace, "untracked.txt")
			}
			if err := os.WriteFile(path, []byte("preserve local content\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if state == "staged" {
				gitFetchTestGit(t, f.workspace, "add", "tracked.txt")
			}
			result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{allowFileTransport: true})
			if err != nil || result.Outcome != "dirty" || result.Clean || result.ResultingHead != f.base || result.VerifiedRemoteHead != remoteHead {
				t.Fatalf("%s result = %+v, %v", state, result, err)
			}
			if contents, err := os.ReadFile(path); err != nil || string(contents) != "preserve local content\n" {
				t.Fatalf("%s content changed: %q, %v", state, contents, err)
			}
		})
	}
}

func TestRunGitContinueRefusesUnownedMismatchedDefaultAndUnverifiedBranches(t *testing.T) {
	t.Run("unowned", func(t *testing.T) {
		f := newGitContinueFixture(t)
		if err := ForgetOwnedRef(f.repository, f.branch); err != nil {
			t.Fatal(err)
		}
		result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{allowFileTransport: true})
		if err != nil || result.Outcome != "ownership-unverified" {
			t.Fatalf("unowned workspace result = %+v, %v", result, err)
		}
	})
	t.Run("branch mismatch", func(t *testing.T) {
		f := newGitContinueFixture(t)
		execution := f.execution()
		execution.Branch = "feat/other"
		result, err := runGitContinueWithHooks(context.Background(), execution, gitContinueHooks{allowFileTransport: true})
		if err != nil || result.Outcome != "branch-mismatch" || result.Branch != f.branch {
			t.Fatalf("mismatch result = %+v, %v", result, err)
		}
	})
	t.Run("default branch", func(t *testing.T) {
		f := newGitContinueFixture(t)
		execution := f.execution()
		execution.ConfiguredBranch = f.branch
		result, err := runGitContinueWithHooks(context.Background(), execution, gitContinueHooks{allowFileTransport: true})
		if err != nil || result.Outcome != "default-branch" || result.ResultingHead != f.base {
			t.Fatalf("default branch result = %+v, %v", result, err)
		}
	})
	t.Run("unknown default", func(t *testing.T) {
		f := newGitContinueFixture(t)
		gitFetchTestGit(t, f.repository, "symbolic-ref", "--delete", "refs/remotes/origin/HEAD")
		gitFetchTestGit(t, f.repository, "update-ref", "-d", "refs/remotes/origin/main")
		execution := f.execution()
		execution.ConfiguredBranch = ""
		result, err := runGitContinueWithHooks(context.Background(), execution, gitContinueHooks{allowFileTransport: true})
		if err != nil || result.Outcome != "default-branch-unverified" || result.ResultingHead != f.base {
			t.Fatalf("unknown default result = %+v, %v", result, err)
		}
	})
	t.Run("missing remote branch", func(t *testing.T) {
		f := newGitContinueFixture(t)
		gitFetchTestGit(t, f.remote, "update-ref", "-d", "refs/heads/"+f.branch)
		result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{allowFileTransport: true})
		if err != nil || result.Outcome != "remote-branch-absent" {
			t.Fatalf("missing remote branch result = %+v, %v", result, err)
		}
		if got := gitFetchTestGit(t, f.workspace, "rev-parse", "HEAD"); got != f.base {
			t.Fatalf("workspace moved for missing remote branch: %s", got)
		}
	})
}

func TestRunGitContinueVerifiesRemoteAndRevalidatesWorkspaceBeforeAdvance(t *testing.T) {
	t.Run("remote changed", func(t *testing.T) {
		f := newGitContinueFixture(t)
		f.advanceRemote(t)
		execution := f.execution()
		result, err := runGitContinueWithHooks(context.Background(), execution, gitContinueHooks{
			allowFileTransport: true,
			verifyRemoteTip: func(context.Context, string, []string, gitFetchRemote, string) (string, error) {
				return strings.Repeat("f", 40), nil
			},
		})
		if err != nil || result.Outcome != "remote-changed" || result.ResultingHead != f.base {
			t.Fatalf("changed remote result = %+v, %v", result, err)
		}
	})
	t.Run("remote verification failed", func(t *testing.T) {
		f := newGitContinueFixture(t)
		f.advanceRemote(t)
		result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{
			allowFileTransport: true,
			verifyRemoteTip: func(context.Context, string, []string, gitFetchRemote, string) (string, error) {
				return "", errors.New("verification unavailable")
			},
		})
		if err != nil || result.Outcome != "remote-revalidation-failed" || result.ResultingHead != f.base {
			t.Fatalf("unavailable remote verification result = %+v, %v", result, err)
		}
	})
	t.Run("workspace changed", func(t *testing.T) {
		f := newGitContinueFixture(t)
		remoteHead := f.advanceRemote(t)
		execution := f.execution()
		result, err := runGitContinueWithHooks(context.Background(), execution, gitContinueHooks{
			allowFileTransport: true,
			verifyRemoteTip: func(ctx context.Context, root string, env []string, remote gitFetchRemote, branch string) (string, error) {
				tip, err := verifyGitContinueRemoteTip(ctx, root, env, remote, branch)
				if err != nil {
					return "", err
				}
				if writeErr := os.WriteFile(filepath.Join(f.workspace, "ignored.txt"), []byte("concurrent content\n"), 0o600); writeErr != nil {
					return "", writeErr
				}
				return tip, nil
			},
		})
		if err != nil || result.Outcome != "workspace-changed" || result.ResultingHead != f.base || result.Clean {
			t.Fatalf("changed workspace result = %+v, %v", result, err)
		}
		if got := gitFetchTestGit(t, f.workspace, "rev-parse", "HEAD"); got != f.base || remoteHead == got {
			t.Fatalf("workspace moved despite concurrent dirty content: HEAD=%s remote=%s", got, remoteHead)
		}
	})
	t.Run("workspace revalidation unavailable", func(t *testing.T) {
		f := newGitContinueFixture(t)
		f.advanceRemote(t)
		execution := f.execution()
		calls := 0
		result, err := runGitContinueWithHooks(context.Background(), execution, gitContinueHooks{
			allowFileTransport: true,
			inspectWorkspace: func(ctx context.Context, target DelegatedWorkspaceTarget, path string) (DelegatedWorkspaceReport, error) {
				calls++
				if calls == 3 {
					return DelegatedWorkspaceReport{}, errors.New("workspace revalidation unavailable")
				}
				return inspectDelegatedWorkspaceUnlocked(ctx, target, path)
			},
		})
		if err != nil || result.Outcome != "workspace-revalidation-failed" || result.Clean || result.ResultingHead != "" {
			t.Fatalf("unavailable workspace revalidation result = %+v, %v", result, err)
		}
		if calls != 3 {
			t.Fatalf("workspace inspection calls = %d, want initial, preflight, and revalidation", calls)
		}
	})
	t.Run("merged branch", func(t *testing.T) {
		f := newGitContinueFixture(t)
		execution := f.execution()
		calls := 0
		result, err := runGitContinueWithHooks(context.Background(), execution, gitContinueHooks{
			allowFileTransport: true,
			inspectWorkspace: func(ctx context.Context, target DelegatedWorkspaceTarget, path string) (DelegatedWorkspaceReport, error) {
				calls++
				report, err := inspectDelegatedWorkspaceUnlocked(ctx, target, path)
				report.FruitState = FruitStateMerged
				return report, err
			},
		})
		if err != nil || result.Outcome != "terminal-merged" || result.ResultingHead != f.base || calls < 2 {
			t.Fatalf("merged branch result = %+v, %v; inspection calls=%d", result, err, calls)
		}
	})
}

func TestRunGitContinueChecksRemoteIdentityBeforeCredentialResolution(t *testing.T) {
	f := newGitContinueFixture(t)
	execution := f.execution()
	execution.RemoteURL = "file:///tmp/different-remote.git"
	called := false
	execution.ResolveCredential = func() (ResolvedCredential, error) {
		called = true
		return ResolvedCredential{}, nil
	}
	_, err := runGitContinueWithHooks(context.Background(), execution, gitContinueHooks{allowFileTransport: true})
	var continueErr core.GitContinueError
	if err == nil || !errors.As(err, &continueErr) || continueErr.Category != core.GitContinueFailureRemoteIdentityMismatch {
		t.Fatalf("remote mismatch error = %v", err)
	}
	if called {
		t.Fatal("credential was resolved before configured remote identity was verified")
	}
}

func TestGitContinueRemoteBranchAbsenceIsTypedAndNotACommandFailure(t *testing.T) {
	f := newGitContinueFixture(t)
	remote, err := parseGitFetchRemote(f.remoteURL, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyGitContinueRemoteTip(context.Background(), f.repository, fetchLocalEnv(), remote, f.branch); err != nil {
		t.Fatalf("existing branch verification failed: %v", err)
	}
	gitFetchTestGit(t, f.remote, "update-ref", "-d", "refs/heads/"+f.branch)
	_, absentErr := verifyGitContinueRemoteTip(context.Background(), f.repository, fetchLocalEnv(), remote, f.branch)
	if !errors.Is(absentErr, errGitContinueRemoteBranchAbsent) {
		t.Fatalf("missing branch error = %v, want authoritative absence", absentErr)
	}

	missingURL := (&url.URL{Scheme: "file", Path: filepath.Join(t.TempDir(), "missing.git")}).String()
	missingRemote, err := parseGitFetchRemote(missingURL, true)
	if err != nil {
		t.Fatal(err)
	}
	_, failedErr := verifyGitContinueRemoteTip(context.Background(), f.repository, fetchLocalEnv(), missingRemote, f.branch)
	if failedErr == nil || errors.Is(failedErr, errGitContinueRemoteBranchAbsent) {
		t.Fatalf("unavailable remote error = %v, want verification failure", failedErr)
	}
}

func TestGitContinueAncestryFailureIsNotNegativeAncestry(t *testing.T) {
	f := newGitContinueFixture(t)
	remoteHead := f.advanceRemote(t)
	isAncestor, err := gitContinueIsAncestor(context.Background(), f.workspace, remoteHead, f.base)
	if err != nil || isAncestor {
		t.Fatalf("negative ancestry = %v, %v; want false without error", isAncestor, err)
	}
	if _, err := gitContinueIsAncestor(context.Background(), filepath.Join(t.TempDir(), "missing-repository"), f.base, remoteHead); err == nil {
		t.Fatal("ancestry command failure was reported as a negative ancestry result")
	}
}

func TestRunGitContinueReportsEffectiveCommitModeWithoutCreatingCommit(t *testing.T) {
	for _, mode := range []string{"local", "api"} {
		t.Run(mode, func(t *testing.T) {
			f := newGitContinueFixture(t)
			remoteHead := f.advanceRemote(t)
			execution := f.execution()
			execution.CommitMode = mode
			result, err := runGitContinueWithHooks(context.Background(), execution, gitContinueHooks{allowFileTransport: true})
			if err != nil || result.Outcome != "advanced" || result.CommitMode != mode || result.ResultingHead != remoteHead {
				t.Fatalf("continuation result = %+v, %v; mode=%q", result, err, mode)
			}
			if got := gitFetchTestGit(t, f.workspace, "rev-parse", "HEAD"); got != remoteHead {
				t.Fatalf("HEAD=%s, want existing remote commit %s", got, remoteHead)
			}
		})
	}
}

func TestRunGitContinueReportsInterruptedFastForward(t *testing.T) {
	f := newGitContinueFixture(t)
	f.advanceRemote(t)
	original := runGitCommitCommandFn
	runGitCommitCommandFn = func(ctx context.Context, dir string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "merge" {
			return "", errors.New("interrupted")
		}
		return original(ctx, dir, args...)
	}
	defer func() { runGitCommitCommandFn = original }()
	result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{allowFileTransport: true})
	if err != nil || result.Outcome != "advance-interrupted" || result.ResultingHead != f.base {
		t.Fatalf("interrupted result = %+v, %v", result, err)
	}
}

func TestRunGitContinueUnverifiedPostAdvanceStateIsUncertain(t *testing.T) {
	t.Run("dirty resulting state", func(t *testing.T) {
		f := newGitContinueFixture(t)
		remoteHead := f.advanceRemote(t)
		original := runGitCommitCommandFn
		runGitCommitCommandFn = func(ctx context.Context, dir string, args ...string) (string, error) {
			if len(args) > 0 && args[0] == "merge" {
				output, err := original(ctx, dir, args...)
				if err != nil {
					return output, err
				}
				if err := os.WriteFile(filepath.Join(f.workspace, "ignored.txt"), []byte("post-advance content\n"), 0o600); err != nil {
					return "", err
				}
				return output, nil
			}
			return original(ctx, dir, args...)
		}
		defer func() { runGitCommitCommandFn = original }()

		result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{allowFileTransport: true})
		if err != nil || result.Status != "uncertain" || result.Outcome != "advance-unverified" || result.Clean ||
			result.ResultingHead != remoteHead {
			t.Fatalf("dirty post-advance result = %+v, %v", result, err)
		}
	})

	t.Run("resulting HEAD unavailable", func(t *testing.T) {
		f := newGitContinueFixture(t)
		f.advanceRemote(t)
		original := runGitCommitCommandFn
		advanceAttempted := false
		runGitCommitCommandFn = func(ctx context.Context, dir string, args ...string) (string, error) {
			if len(args) > 0 && args[0] == "merge" {
				advanceAttempted = true
				return original(ctx, dir, args...)
			}
			if advanceAttempted && len(args) == 3 && args[0] == "rev-parse" && args[1] == "--verify" && args[2] == "HEAD" {
				return "", errors.New("resulting HEAD unavailable")
			}
			return original(ctx, dir, args...)
		}
		defer func() { runGitCommitCommandFn = original }()

		result, err := runGitContinueWithHooks(context.Background(), f.execution(), gitContinueHooks{allowFileTransport: true})
		if err != nil || result.Status != "uncertain" || result.Outcome != "advance-unverified" ||
			result.ResultingHead != "" || !result.Clean {
			t.Fatalf("unavailable resulting HEAD result = %+v, %v", result, err)
		}
	})
}
