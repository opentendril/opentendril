package conductor

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestRunGitCommitValidatesExecution covers the plain-input requirements
// before any git command runs.
func TestRunGitCommitValidatesExecution(t *testing.T) {
	originalRun := runGitCommitCommandFn
	commands := 0
	runGitCommitCommandFn = func(ctx context.Context, dir string, args ...string) (string, error) {
		commands++
		return "", nil
	}
	defer func() { runGitCommitCommandFn = originalRun }()

	identity := ResolvedCredential{Identity: ResolvedIdentity{Name: "OpenTendril Bot", Email: "bot@example.com"}}
	if _, err := RunGitCommit(context.Background(), GitCommitExecution{Message: "chore: tidy", Credential: identity}); err == nil {
		t.Fatal("missing workspace accepted")
	}
	if _, err := RunGitCommit(context.Background(), GitCommitExecution{Workspace: "/tmp/workspace", Credential: identity}); err == nil {
		t.Fatal("missing message accepted")
	}
	if commands != 0 {
		t.Fatalf("%d git command(s) ran for invalid executions, want 0", commands)
	}
}

// TestRunGitCommitRequiresConfiguredIdentity is the deny-closed attribution
// rule: a delegated commit exists to be attributable, so a missing commit
// identity — name, email, or both — refuses the whole execution before any
// git command runs. No commit is ever created.
func TestRunGitCommitRequiresConfiguredIdentity(t *testing.T) {
	originalRun := runGitCommitCommandFn
	commands := 0
	runGitCommitCommandFn = func(ctx context.Context, dir string, args ...string) (string, error) {
		commands++
		return "", nil
	}
	defer func() { runGitCommitCommandFn = originalRun }()

	for _, credential := range []ResolvedCredential{
		{},
		{Identity: ResolvedIdentity{Name: "OpenTendril Bot"}},
		{Identity: ResolvedIdentity{Email: "bot@example.com"}},
		{Identity: ResolvedIdentity{Name: "  ", Email: "\t"}}, // whitespace-only counts as unset
	} {
		_, err := RunGitCommit(context.Background(), GitCommitExecution{
			Workspace:  "/tmp/workspace",
			Message:    "chore: tidy",
			Credential: credential,
		})
		if err == nil || !strings.Contains(err.Error(), "no configured commit identity") {
			t.Fatalf("identity %+v: error = %v, want a refused-without-identity report", credential.Identity, err)
		}
	}
	if commands != 0 {
		t.Fatalf("%d git command(s) ran for identity-less executions, want 0", commands)
	}
}

// newGitCommitRepo initializes a real repository with an ambient git identity
// and one initial commit, so RunGitCommit exercises real staging and
// committing.
func newGitCommitRepo(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	repo := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "ambient@example.com"},
		{"config", "user.name", "Ambient Tester"},
		{"commit", "--allow-empty", "-m", "initial"},
		// Commit fixtures work on a feature branch: committing onto the
		// default branch is refused by design, and has its own tests.
		{"checkout", "-b", "feat/fixture"},
	} {
		if _, err := runGitCommand(ctx, repo, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	return repo
}

// TestRunGitCommitCreatesAttributedCommit proves a real commit is created and
// attributed (author and committer) to the configured identity — never to the
// ambient one — and that the reported hash is the repository's new HEAD.
func TestRunGitCommitCreatesAttributedCommit(t *testing.T) {
	ctx := context.Background()
	repo := newGitCommitRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "grown.txt"), []byte("grown\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	result, err := RunGitCommit(ctx, GitCommitExecution{
		Workspace:  repo,
		Message:    "chore: record delegated growth",
		Credential: ResolvedCredential{Identity: ResolvedIdentity{Name: "OpenTendril Bot", Email: "bot@example.com"}},
	})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if result.Status != "committed" || result.CommitHash == "" {
		t.Fatalf("result = %+v, want a committed status with a hash", result)
	}
	if result.CommitMode != CommitModeLocal || result.PublicationEvidence != "not-published" || result.ReconciliationEvidence != "not-required" {
		t.Fatalf("delivery evidence = %+v, want a local unpublished commit", result)
	}

	head, err := runGitCommand(ctx, repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	if result.CommitHash != strings.TrimSpace(head) {
		t.Fatalf("reported hash %q is not HEAD %q", result.CommitHash, head)
	}

	attribution, err := runGitCommand(ctx, repo, "log", "-1", "--format=%an|%ae|%cn|%ce|%s")
	if err != nil {
		t.Fatalf("git log: %v", err)
	}
	want := "OpenTendril Bot|bot@example.com|OpenTendril Bot|bot@example.com|chore: record delegated growth"
	if strings.TrimSpace(attribution) != want {
		t.Fatalf("attribution = %q, want %q", attribution, want)
	}
}

// TestRunGitCommitNothingToCommit proves a clean workspace returns cleanly —
// no error, no empty commit (unlike the Sprout status path, which
// deliberately allows one).
func TestRunGitCommitNothingToCommit(t *testing.T) {
	ctx := context.Background()
	repo := newGitCommitRepo(t)
	before, err := runGitCommand(ctx, repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}

	result, err := RunGitCommit(ctx, GitCommitExecution{
		Workspace:  repo,
		Message:    "chore: nothing here",
		Credential: ResolvedCredential{Identity: ResolvedIdentity{Name: "OpenTendril Bot", Email: "bot@example.com"}},
	})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if result.Status != "nothing-to-commit" || result.CommitHash != "" {
		t.Fatalf("result = %+v, want a hash-less nothing-to-commit status", result)
	}
	if result.CommitMode != CommitModeLocal || result.PublicationEvidence != "not-published" {
		t.Fatalf("no-op evidence = %+v, want local mode and no new publication", result)
	}

	after, err := runGitCommand(ctx, repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	if before != after {
		t.Fatalf("HEAD moved from %q to %q; an empty delegated commit must never be created", before, after)
	}
}

func TestRunGitCommitPreservesDeliveryNeedWhenHashLookupFails(t *testing.T) {
	ctx := context.Background()
	workspace := newGitCommitRepo(t)
	if err := os.WriteFile(filepath.Join(workspace, "delivery.txt"), []byte("needs publication\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := runGitCommitCommandFn
	t.Cleanup(func() { runGitCommitCommandFn = original })
	runGitCommitCommandFn = func(ctx context.Context, dir string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "rev-parse" && len(args) > 1 && args[1] == "HEAD" {
			return "", errors.New("injected commit identity lookup failure")
		}
		return original(ctx, dir, args...)
	}

	result, err := RunGitCommit(ctx, GitCommitExecution{
		Workspace: workspace,
		Message:   "feat: keep delivery action",
		Credential: ResolvedCredential{Identity: ResolvedIdentity{
			Name: "Delivery Test", Email: "delivery@example.com",
		}},
	})
	if err == nil {
		t.Fatal("commit identity lookup unexpectedly succeeded")
	}
	if result.Status != "committed" || result.CommitMode != CommitModeLocal || result.PublicationEvidence != "not-published" {
		t.Fatalf("result = %+v, want known local commit despite missing hash lookup", result)
	}
}

// TestRunGitPushValidatesWorkspace covers the plain-input requirement before
// any git command runs.
func TestRunGitPushValidatesWorkspace(t *testing.T) {
	originalRead := runGitCommitCommandFn
	originalPush := runGitPushCommandFn
	commands := 0
	runGitCommitCommandFn = func(ctx context.Context, dir string, args ...string) (string, error) {
		commands++
		return "", nil
	}
	runGitPushCommandFn = func(ctx context.Context, dir string, env []string, args ...string) (string, error) {
		commands++
		return "", nil
	}
	defer func() { runGitCommitCommandFn = originalRead; runGitPushCommandFn = originalPush }()

	if _, err := RunGitPush(context.Background(), GitPushExecution{}); err == nil {
		t.Fatal("missing workspace accepted")
	}
	if commands != 0 {
		t.Fatalf("%d git command(s) ran for an invalid execution, want 0", commands)
	}
}

// newGitPushRepoWithRemote builds a working repository on the given branch with
// one commit and a bare origin remote on disk. When remoteDefault is non-empty,
// it also records refs/remotes/origin/HEAD pointing to that branch.
func newGitPushRepoWithRemote(t *testing.T, branch, remoteDefault string) (workspace, remote string) {
	t.Helper()
	ctx := context.Background()
	remote = t.TempDir()
	if _, err := runGitCommand(ctx, remote, "init", "--bare"); err != nil {
		t.Fatalf("git init --bare: %v", err)
	}
	workspace = t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "ambient@example.com"},
		{"config", "user.name", "Ambient Tester"},
		{"checkout", "-b", branch},
		{"commit", "--allow-empty", "-m", "initial"},
		{"remote", "add", "origin", remote},
	} {
		if _, err := runGitCommand(ctx, workspace, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	if remoteDefault != "" {
		if _, err := runGitCommand(ctx, workspace, "update-ref", "refs/remotes/origin/"+remoteDefault, "HEAD"); err != nil {
			t.Fatalf("update-ref: %v", err)
		}
		if _, err := runGitCommand(ctx, workspace, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+remoteDefault); err != nil {
			t.Fatalf("symbolic-ref: %v", err)
		}
	}
	return workspace, remote
}

// TestRunGitPushPushesCurrentBranch proves a permitted feature branch lands on
// the remote when the default branch is known from refs/remotes/origin/HEAD and
// no explicit branch is given.
func TestRunGitPushPushesCurrentBranch(t *testing.T) {
	ctx := context.Background()
	workspace, remote := newGitPushRepoWithRemote(t, "feat/current", "main")

	result, err := RunGitPush(ctx, GitPushExecution{Workspace: workspace})
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if result.Status != "pushed" || result.Branch != "feat/current" {
		t.Fatalf("result = %+v, want pushed on feat/current", result)
	}
	if result.PushEvidence != "updated" {
		t.Fatalf("push evidence = %q, want updated from Git porcelain", result.PushEvidence)
	}

	local, err := runGitCommand(ctx, workspace, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("git rev-parse HEAD: %v", err)
	}
	remoteRef, err := runGitCommand(ctx, remote, "rev-parse", "refs/heads/feat/current")
	if err != nil {
		t.Fatalf("git rev-parse remote ref: %v", err)
	}
	if strings.TrimSpace(local) != strings.TrimSpace(remoteRef) {
		t.Fatalf("remote ref %q does not match local HEAD %q", remoteRef, local)
	}

	currentResult, err := RunGitPush(ctx, GitPushExecution{Workspace: workspace})
	if err != nil {
		t.Fatalf("already-current push: %v", err)
	}
	if currentResult.PushEvidence != "already-current" {
		t.Fatalf("already-current push evidence = %q, want already-current", currentResult.PushEvidence)
	}
}

func TestRunGitPushClassifiesPorcelainAndUncertainResults(t *testing.T) {
	ctx := context.Background()
	workspace, _ := newGitPushRepoWithRemote(t, "feat/evidence", "main")
	originalAuth := materializeGitAuthFn
	originalPush := runGitPushCommandFn
	t.Cleanup(func() {
		materializeGitAuthFn = originalAuth
		runGitPushCommandFn = originalPush
	})
	materializeGitAuthFn = func(context.Context, ResolvedCredential, string) ([]string, error) { return nil, nil }

	cases := []struct {
		name    string
		output  string
		pushErr error
		want    string
		wantErr bool
	}{
		{name: "new remote ref", output: "*\tHEAD:refs/heads/feat/evidence\t[new branch]\n", want: "updated"},
		{name: "already current", output: "=\tHEAD:refs/heads/feat/evidence\t[up to date]\n", want: "already-current"},
		{name: "rejected", output: "!\tHEAD:refs/heads/feat/evidence\t[rejected]\n", pushErr: errors.New("push failed"), want: "rejected", wantErr: true},
		{name: "ambiguous transport failure", pushErr: errors.New("connection lost"), want: "uncertain", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotArgs []string
			runGitPushCommandFn = func(_ context.Context, _ string, _ []string, args ...string) (string, error) {
				gotArgs = append([]string(nil), args...)
				return tc.output, tc.pushErr
			}
			result, err := RunGitPush(ctx, GitPushExecution{Workspace: workspace})
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, want error=%t", err, tc.wantErr)
			}
			if result.PushEvidence != tc.want {
				t.Fatalf("result = %+v, want evidence %q", result, tc.want)
			}
			if len(gotArgs) < 2 || gotArgs[1] != "--porcelain" {
				t.Fatalf("push args = %v, want --porcelain machine-readable evidence", gotArgs)
			}
		})
	}

	failed, err := RunGitPush(ctx, GitPushExecution{})
	if err == nil || failed.PushEvidence != "correction-required" {
		t.Fatalf("preflight result = %+v, err=%v, want failed before publication", failed, err)
	}
}

func TestParseGitPushPorcelainRequiresExactSingleDestinationRecord(t *testing.T) {
	for _, test := range []struct {
		name   string
		output string
		want   string
	}{
		{name: "exact updated record", output: "*\tHEAD:refs/heads/feat/target\t[new branch]\n", want: "updated"},
		{name: "exact rejected record among diagnostics", output: "remote says refs/heads/feat/target-extra\n!\tHEAD:refs/heads/feat/target\t[rejected]\n", want: "rejected"},
		{name: "substring target is not evidence", output: "!\tHEAD:refs/heads/feat/target-extra\t[rejected]\n", want: ""},
		{name: "wrong source is not evidence", output: "*\trefs/heads/other:refs/heads/feat/target\t[new branch]\n", want: ""},
		{name: "arbitrary diagnostic line is not evidence", output: "push rejected for refs/heads/feat/target\n", want: ""},
		{name: "conflicting duplicate records are inconclusive", output: "*\tHEAD:refs/heads/feat/target\t[new branch]\n!\tHEAD:refs/heads/feat/target\t[rejected]\n", want: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := parseGitPushPorcelain(test.output, "feat/target"); got != test.want {
				t.Fatalf("evidence = %q, want %q", got, test.want)
			}
		})
	}
}

func TestRunGitPushRealNonFastForwardRejectionPreservesPorcelainEvidence(t *testing.T) {
	ctx := context.Background()
	workspace, remote := newGitPushRepoWithRemote(t, "feat/rejected", "main")
	if _, err := runGitCommand(ctx, workspace, "push", "origin", "HEAD:refs/heads/feat/rejected"); err != nil {
		t.Fatalf("seed remote branch: %v", err)
	}
	if _, err := runGitCommand(ctx, workspace, "commit", "--allow-empty", "-m", "local advance"); err != nil {
		t.Fatalf("create local advance: %v", err)
	}

	diverged := t.TempDir()
	for _, args := range [][]string{
		{"clone", "--no-checkout", remote, "."},
		{"checkout", "-b", "feat/rejected", "refs/remotes/origin/feat/rejected"},
		{"config", "user.name", "Remote Tester"},
		{"config", "user.email", "remote@example.invalid"},
		{"commit", "--allow-empty", "-m", "remote advance"},
		{"push", "--force", "origin", "HEAD:refs/heads/feat/rejected"},
	} {
		if _, err := runGitCommand(ctx, diverged, args...); err != nil {
			t.Fatalf("diverge remote with git %v: %v", args, err)
		}
	}
	remoteBefore, err := runGitCommand(ctx, remote, "rev-parse", "refs/heads/feat/rejected")
	if err != nil {
		t.Fatalf("inspect divergent remote: %v", err)
	}

	// Keep the production command runner intact: the rejected porcelain record
	// is emitted by a real Git push to the disposable bare remote.
	result, err := RunGitPush(ctx, GitPushExecution{Workspace: workspace})
	if err == nil || result.PushEvidence != "rejected" || result.Status != "" {
		t.Fatalf("result = %+v, err=%v; want a real rejected push with porcelain evidence", result, err)
	}
	remoteAfter, readErr := runGitCommand(ctx, remote, "rev-parse", "refs/heads/feat/rejected")
	if readErr != nil || strings.TrimSpace(remoteAfter) != strings.TrimSpace(remoteBefore) {
		t.Fatalf("remote ref after rejection = %q, err=%v; want unchanged %q", strings.TrimSpace(remoteAfter), readErr, strings.TrimSpace(remoteBefore))
	}
}

func TestRunGitPushCommandKeepsStdoutAndStderrSeparate(t *testing.T) {
	bin := t.TempDir()
	gitPath := filepath.Join(bin, "git")
	script := "#!/bin/sh\nprintf '!\\tHEAD:refs/heads/feat/target\\t[rejected]\\n'\nprintf 'credential=do-not-forward\\n' >&2\nexit 1\n"
	if err := os.WriteFile(gitPath, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	output, err := runGitPushCommand(context.Background(), t.TempDir(), nil, "push", "--porcelain")
	if err == nil || !strings.Contains(output, "HEAD:refs/heads/feat/target") {
		t.Fatalf("stdout = %q, err=%v; want retained porcelain stdout and non-zero status", output, err)
	}
	if strings.Contains(err.Error(), "do-not-forward") || strings.Contains(err.Error(), "credential=") {
		t.Fatalf("push error exposed stderr diagnostics: %v", err)
	}
}

func TestRunGitPushCommandBoundsPorcelainOutput(t *testing.T) {
	bin := t.TempDir()
	gitPath := filepath.Join(bin, "git")
	script := "#!/bin/sh\ni=0\nwhile [ \"$i\" -lt 200 ]; do printf '%512s' x; i=$((i + 1)); done\nprintf '\\tHEAD:refs/heads/feat/target\\t[new branch]\\n'\nexit 1\n"
	if err := os.WriteFile(gitPath, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	output, err := runGitPushCommand(context.Background(), t.TempDir(), nil, "push", "--porcelain")
	var commandErr *gitPushCommandError
	if !errors.As(err, &commandErr) || !commandErr.outputTruncated {
		t.Fatalf("output length = %d, command error = %+v, err = %v; want bounded-output error", len(output), commandErr, err)
	}
	if len(output) != maxGitPushStdoutBytes {
		t.Fatalf("retained stdout length = %d, want cap %d", len(output), maxGitPushStdoutBytes)
	}
}

// TestRunGitPushExplicitBranch proves a permitted explicit branch is pushed
// with surrounding whitespace and a single refs/heads/ prefix normalized.
func TestRunGitPushExplicitBranch(t *testing.T) {
	ctx := context.Background()
	workspace, remote := newGitPushRepoWithRemote(t, "feat/source", "")

	result, err := RunGitPush(ctx, GitPushExecution{
		Workspace:        workspace,
		Branch:           "  refs/heads/ feat/explicit  ",
		ConfiguredBranch: "main",
	})
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if result.Branch != "feat/explicit" {
		t.Fatalf("branch = %q, want normalized feat/explicit", result.Branch)
	}
	if _, err := runGitCommand(ctx, remote, "rev-parse", "refs/heads/feat/explicit"); err != nil {
		t.Fatalf("remote did not receive refs/heads/feat/explicit: %v", err)
	}
}

func TestRunGitPushRefusesDefaultUnresolvedAndMalformedTargets(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name             string
		currentBranch    string
		remoteDefault    string
		configuredBranch string
		targetBranch     string
		wantErrContains  []string
	}{
		{
			name:             "implicit default main via config",
			currentBranch:    "main",
			configuredBranch: "main",
			wantErrContains:  []string{"default branch", "main", "from config", "git.branch"},
		},
		{
			name:            "implicit default main via remote head",
			currentBranch:   "main",
			remoteDefault:   "main",
			wantErrContains: []string{"default branch", "main", "from remote-head", "git.branch"},
		},
		{
			name:             "implicit custom default trunk via config",
			currentBranch:    "trunk",
			configuredBranch: "trunk",
			wantErrContains:  []string{"default branch", "trunk", "from config", "git.branch"},
		},
		{
			name:            "implicit custom default trunk via remote head",
			currentBranch:   "trunk",
			remoteDefault:   "trunk",
			wantErrContains: []string{"default branch", "trunk", "from remote-head", "git.branch"},
		},
		{
			name:             "explicit default from feature branch",
			currentBranch:    "feat/work",
			configuredBranch: "trunk",
			targetBranch:     "trunk",
			wantErrContains:  []string{"default branch", "trunk", "from config"},
		},
		{
			name:             "explicit refs/heads default from feature branch",
			currentBranch:    "feat/work",
			configuredBranch: "main",
			targetBranch:     "refs/heads/main",
			wantErrContains:  []string{"default branch", "main", "from config"},
		},
		{
			name:             "explicit whitespace padded default",
			currentBranch:    "feat/work",
			configuredBranch: "trunk",
			targetBranch:     "  refs/heads/ trunk  ",
			wantErrContains:  []string{"default branch", "trunk", "from config"},
		},
		{
			name:             "explicit double prefix main",
			currentBranch:    "feat/work",
			configuredBranch: "main",
			targetBranch:     "refs/heads/refs/heads/main",
			wantErrContains:  []string{"refs/heads/"},
		},
		{
			name:             "explicit double prefix with whitespace",
			currentBranch:    "feat/work",
			configuredBranch: "trunk",
			targetBranch:     "refs/heads/  refs/heads/trunk",
			wantErrContains:  []string{"refs/heads/"},
		},
		{
			name:             "explicit plus refspec",
			currentBranch:    "feat/work",
			configuredBranch: "main",
			targetBranch:     "+feat/x",
			wantErrContains:  []string{"not allowed"},
		},
		{
			name:             "explicit plus refs/heads main",
			currentBranch:    "feat/work",
			configuredBranch: "main",
			targetBranch:     "+refs/heads/main",
			wantErrContains:  []string{"not allowed"},
		},
		{
			name:             "explicit flag-like branch",
			currentBranch:    "feat/work",
			configuredBranch: "main",
			targetBranch:     "-flag",
			wantErrContains:  []string{"dash"},
		},
		{
			name:             "explicit refspec colon",
			currentBranch:    "feat/work",
			configuredBranch: "main",
			targetBranch:     "HEAD:refs/heads/feat/x",
			wantErrContains:  []string{"not allowed"},
		},
		{
			name:             "explicit carriage return",
			currentBranch:    "feat/work",
			configuredBranch: "main",
			targetBranch:     "feat\rx",
			wantErrContains:  []string{"not allowed"},
		},
		{
			name:             "explicit dot dot",
			currentBranch:    "feat/work",
			configuredBranch: "main",
			targetBranch:     "feat..x",
			wantErrContains:  []string{".."},
		},
		{
			name:             "explicit lock suffix",
			currentBranch:    "feat/work",
			configuredBranch: "main",
			targetBranch:     "feat.lock",
			wantErrContains:  []string{".lock"},
		},
		{
			name:             "explicit whitespace inside name",
			currentBranch:    "feat/work",
			configuredBranch: "main",
			targetBranch:     "feat x",
			wantErrContains:  []string{"not allowed"},
		},
		{
			name:             "explicit bare refs/heads prefix",
			currentBranch:    "feat/work",
			configuredBranch: "main",
			targetBranch:     "refs/heads/   ",
			wantErrContains:  []string{"required"},
		},
		{
			name:            "unresolved default blocks standard name",
			currentBranch:   "main",
			wantErrContains: []string{"unable to determine", "default branch", "main"},
		},
		{
			name:            "unresolved default blocks custom name",
			currentBranch:   "trunk",
			wantErrContains: []string{"unable to determine", "default branch", "trunk"},
		},
		{
			name:            "unresolved default blocks feature branch",
			currentBranch:   "feat/x",
			wantErrContains: []string{"unable to determine", "default branch", "feat/x"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workspace, _ := newGitPushRepoWithRemote(t, tc.currentBranch, tc.remoteDefault)
			origAuth := materializeGitAuthFn
			origPush := runGitPushCommandFn
			authCalls := 0
			pushCalls := 0
			materializeGitAuthFn = func(ctx context.Context, cred ResolvedCredential, repoURL string) ([]string, error) {
				authCalls++
				return origAuth(ctx, cred, repoURL)
			}
			runGitPushCommandFn = func(ctx context.Context, dir string, env []string, args ...string) (string, error) {
				pushCalls++
				return origPush(ctx, dir, env, args...)
			}
			defer func() {
				materializeGitAuthFn = origAuth
				runGitPushCommandFn = origPush
			}()

			result, err := RunGitPush(ctx, GitPushExecution{
				Workspace:        workspace,
				Branch:           tc.targetBranch,
				ConfiguredBranch: tc.configuredBranch,
				Credential:       ResolvedCredential{Method: CredentialPAT, TokenEnv: "TEST_PAT", TokenValue: "secret_pat_must_not_leak"},
			})
			if err == nil {
				t.Fatalf("expected refusal for case %q, got nil", tc.name)
			}
			if result.PushEvidence != "correction-required" {
				t.Fatalf("result = %+v; deterministic refusal must require correction", result)
			}
			for _, want := range tc.wantErrContains {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q missing %q", err.Error(), want)
				}
			}
			if strings.Contains(err.Error(), "secret_pat_must_not_leak") {
				t.Fatalf("error leaked credential token: %v", err)
			}
			if authCalls != 0 {
				t.Fatalf("materializeGitAuthFn called %d times on refused push, want 0", authCalls)
			}
			if pushCalls != 0 {
				t.Fatalf("runGitPushCommandFn called %d times on refused push, want 0", pushCalls)
			}
		})
	}

	workspace, _ := newGitPushRepoWithRemote(t, "feat/no-credential", "main")
	result, err := RunGitPush(ctx, GitPushExecution{Workspace: workspace, Credential: ResolvedCredential{Method: CredentialPAT}})
	if err == nil || result.PushEvidence != "correction-required" {
		t.Fatalf("missing credential result = %+v, err=%v; want correction-required before publication", result, err)
	}
}

func TestRunGitPushAPIDiscoveryBeatsStaleRemoteHeadAndIsolatesCredentials(t *testing.T) {
	const discoveryToken = "ghs_api_discovery_secret_test"
	ctx := context.Background()
	_, keyPath := genTestKeyPEM(t)
	cred := ResolvedCredential{Method: CredentialApp, App: AppCredential{AppID: "4276558", PrivateKeyPath: keyPath}}

	apiCalls := 0
	var authHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/installation"):
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 99001})
		case strings.Contains(r.URL.Path, "/access_tokens"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token": discoveryToken, "expires_at": time.Now().Add(time.Hour).Format(time.RFC3339),
			})
		case r.URL.Path == "/repos/opentendril/opentendril":
			apiCalls++
			authHeader = r.Header.Get("Authorization")
			_ = json.NewEncoder(w).Encode(map[string]any{"default_branch": "trunk"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	defer RedirectGitHubAPIBaseURL(srv.URL)()
	resetGitHubAppTokenCache()
	t.Cleanup(resetGitHubAppTokenCache)

	// Stale local origin/HEAD points to "stale-local", while API reports "trunk".
	workspace := newBranchRepo(t, "trunk", "stale-local")
	origRead := runGitCommitCommandFn
	origAuth := materializeGitAuthFn
	origPush := runGitPushCommandFn
	authCalls := 0
	pushCalls := 0
	var readArgs []string
	runGitCommitCommandFn = func(ctx context.Context, dir string, args ...string) (string, error) {
		readArgs = append(readArgs, strings.Join(args, " "))
		return origRead(ctx, dir, args...)
	}
	materializeGitAuthFn = func(ctx context.Context, cred ResolvedCredential, repoURL string) ([]string, error) {
		authCalls++
		return []string{"GIT_ASKPASS=fake"}, nil
	}
	runGitPushCommandFn = func(ctx context.Context, dir string, env []string, args ...string) (string, error) {
		pushCalls++
		return "*\tHEAD:refs/heads/feat/api-allowed\t[new branch]\n", nil
	}
	defer func() {
		runGitCommitCommandFn = origRead
		materializeGitAuthFn = origAuth
		runGitPushCommandFn = origPush
	}()

	_, err := RunGitPush(ctx, GitPushExecution{Workspace: workspace, Credential: cred})
	if err == nil {
		t.Fatal("push to API-discovered default branch trunk succeeded despite stale local origin/HEAD")
	}
	if !strings.Contains(err.Error(), "trunk") || !strings.Contains(err.Error(), "from api") {
		t.Fatalf("error = %v, want refusal citing trunk from api", err)
	}
	if strings.Contains(err.Error(), discoveryToken) {
		t.Fatalf("error leaked discovery token: %v", err)
	}
	if authHeader != "Bearer "+discoveryToken {
		t.Fatalf("API Authorization header = %q, want Bearer discovery token", authHeader)
	}
	if apiCalls != 1 || authCalls != 0 || pushCalls != 0 {
		t.Fatalf("apiCalls=%d authCalls=%d pushCalls=%d, want 1/0/0", apiCalls, authCalls, pushCalls)
	}
	for _, args := range readArgs {
		if strings.Contains(args, discoveryToken) {
			t.Fatalf("git read args leaked discovery token: %q", args)
		}
	}

	// Permitted feature-branch push via API discovery succeeds without leaking the token.
	featureRepo := newBranchRepo(t, "feat/api-allowed", "")
	res, err := RunGitPush(ctx, GitPushExecution{Workspace: featureRepo, Credential: cred})
	if err != nil {
		t.Fatalf("feature branch push with API discovery failed: %v", err)
	}
	if res.Status != "pushed" || res.Branch != "feat/api-allowed" {
		t.Fatalf("result = %+v, want pushed feat/api-allowed", res)
	}
	if apiCalls != 2 || authCalls != 1 || pushCalls != 1 {
		t.Fatalf("apiCalls=%d authCalls=%d pushCalls=%d, want 2/1/1", apiCalls, authCalls, pushCalls)
	}

	// ConfiguredBranch short-circuits API discovery completely (0 API calls).
	res, err = RunGitPush(ctx, GitPushExecution{Workspace: featureRepo, ConfiguredBranch: "trunk", Credential: cred})
	if err != nil {
		t.Fatalf("feature branch push with ConfiguredBranch failed: %v", err)
	}
	if res.Status != "pushed" || res.Branch != "feat/api-allowed" {
		t.Fatalf("result = %+v, want pushed feat/api-allowed", res)
	}
	if apiCalls != 2 {
		t.Fatalf("apiCalls=%d after ConfiguredBranch push, want 2 (no extra API call)", apiCalls)
	}
}

func TestRunGitPushSkipsAPIDiscoveryForNonGitHubOrigin(t *testing.T) {
	ctx := context.Background()
	_, keyPath := genTestKeyPEM(t)
	cred := ResolvedCredential{Method: CredentialApp, App: AppCredential{AppID: "4276558", PrivateKeyPath: keyPath}}

	totalCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		totalCalls++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	defer RedirectGitHubAPIBaseURL(srv.URL)()
	resetGitHubAppTokenCache()
	t.Cleanup(resetGitHubAppTokenCache)

	workspace, _ := newGitPushRepoWithRemote(t, "feat/offline", "")
	if _, err := runGitCommand(ctx, workspace, "remote", "set-url", "origin", "https://gitlab.example/group/sub/repo.git"); err != nil {
		t.Fatalf("set-url: %v", err)
	}

	origAuth := materializeGitAuthFn
	origPush := runGitPushCommandFn
	authCalls := 0
	pushCalls := 0
	materializeGitAuthFn = func(ctx context.Context, cred ResolvedCredential, repoURL string) ([]string, error) {
		authCalls++
		return nil, nil
	}
	runGitPushCommandFn = func(ctx context.Context, dir string, env []string, args ...string) (string, error) {
		pushCalls++
		return "", nil
	}
	defer func() {
		materializeGitAuthFn = origAuth
		runGitPushCommandFn = origPush
	}()

	_, err := RunGitPush(ctx, GitPushExecution{Workspace: workspace, Credential: cred})
	if err == nil || !strings.Contains(err.Error(), "unable to determine") {
		t.Fatalf("error = %v, want fail-closed unresolved default branch", err)
	}
	if totalCalls != 0 || authCalls != 0 || pushCalls != 0 {
		t.Fatalf("totalCalls=%d authCalls=%d pushCalls=%d, want 0/0/0", totalCalls, authCalls, pushCalls)
	}

	// Refused before requireGitHubPushAuth on github.com origin without auth.
	githubRepo := newBranchRepo(t, "feat/unauth", "")
	_, err = RunGitPush(ctx, GitPushExecution{Workspace: githubRepo, Credential: ResolvedCredential{Method: CredentialNone}})
	if err == nil || !strings.Contains(err.Error(), "unable to determine") {
		t.Fatalf("error = %v, want unresolved default-branch refusal before requireGitHubPushAuth", err)
	}
	if strings.Contains(err.Error(), "no GitHub auth configured") {
		t.Fatalf("requireGitHubPushAuth fired before default-branch check: %v", err)
	}
	if authCalls != 0 || pushCalls != 0 {
		t.Fatalf("authCalls=%d pushCalls=%d, want 0/0", authCalls, pushCalls)
	}
}

// TestRunGitCommitStagesOnlyGivenPaths proves the optional path list bounds
// staging: the named file is committed, the unnamed one stays uncommitted.
func TestRunGitCommitStagesOnlyGivenPaths(t *testing.T) {
	ctx := context.Background()
	repo := newGitCommitRepo(t)
	for _, name := range []string{"wanted.txt", "unwanted.txt"} {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(name+"\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	result, err := RunGitCommit(ctx, GitCommitExecution{
		Workspace:  repo,
		Message:    "chore: commit only the wanted file",
		Paths:      []string{"wanted.txt"},
		Credential: ResolvedCredential{Identity: ResolvedIdentity{Name: "OpenTendril Bot", Email: "bot@example.com"}},
	})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if result.Status != "committed" {
		t.Fatalf("result = %+v, want committed", result)
	}

	committed, err := runGitCommand(ctx, repo, "show", "--name-only", "--format=", "HEAD")
	if err != nil {
		t.Fatalf("git show: %v", err)
	}
	if !strings.Contains(committed, "wanted.txt") || strings.Contains(committed, "unwanted.txt") {
		t.Fatalf("committed files = %q, want only wanted.txt", committed)
	}
}

// API-mode delegated commit (commit: api) — RunGitCommit routes to
// runAPICommit whenever the resolved credential's CommitMode is
// CommitModeAPI, sending the GitHub GraphQL createCommitOnBranch mutation
// instead of running local git.

// TestRunGitCommitAPIModeRequiresGitHubApp is the deny-closed rule for api
// mode: GitHub itself is the identity for an api-mode commit (it signs and
// attributes the commit server-side), but the connection authenticating the
// mutation must actually be a GitHub App — api mode against a PAT, SSH key,
// or ambient credential is refused before any git command runs.
func TestRunGitCommitAPIModeRequiresGitHubApp(t *testing.T) {
	originalRun := runGitCommitCommandFn
	commands := 0
	runGitCommitCommandFn = func(ctx context.Context, dir string, args ...string) (string, error) {
		commands++
		return "", nil
	}
	defer func() { runGitCommitCommandFn = originalRun }()

	_, err := RunGitCommit(context.Background(), GitCommitExecution{
		Workspace: "/tmp/workspace",
		Message:   "chore: tidy",
		Credential: ResolvedCredential{
			CommitMode: CommitModeAPI,
			Method:     CredentialPAT,
			TokenValue: "not-an-app",
		},
	})
	if err == nil || !strings.Contains(err.Error(), "requires a GitHub App connection") {
		t.Fatalf("error = %v, want a requires-GitHub-App refusal", err)
	}
	if commands != 0 {
		t.Fatalf("%d git command(s) ran for an api-mode commit without a GitHub App, want 0", commands)
	}
}

// newAPICommitWorkspace builds a real repository on branch main with one
// tracked file and a remote origin URL (never dialed — api mode never pushes
// or fetches over it, only parses owner/repo from it), then makes local
// changes for runAPICommit to enumerate: a modified existing file, a new
// file, and a deleted file, exercising additions and deletions together.
func newAPICommitWorkspace(t *testing.T) (workspace, headBeforeChanges string) {
	t.Helper()
	ctx := context.Background()
	workspace = t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "ambient@example.com"},
		{"config", "user.name", "Ambient Tester"},
		{"checkout", "-b", "feat/api-fixture"},
		{"remote", "add", "origin", "https://github.com/opentendril/opentendril.git"},
	} {
		if _, err := runGitCommand(ctx, workspace, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	if err := os.WriteFile(filepath.Join(workspace, "keep.txt"), []byte("original\n"), 0o644); err != nil {
		t.Fatalf("write keep.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "remove.txt"), []byte("bye\n"), 0o644); err != nil {
		t.Fatalf("write remove.txt: %v", err)
	}
	if _, err := runGitCommand(ctx, workspace, "add", "-A"); err != nil {
		t.Fatalf("git add: %v", err)
	}
	if _, err := runGitCommand(ctx, workspace, "commit", "-m", "initial"); err != nil {
		t.Fatalf("git commit: %v", err)
	}

	head, err := runGitCommand(ctx, workspace, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	headBeforeChanges = strings.TrimSpace(head)

	if err := os.WriteFile(filepath.Join(workspace, "keep.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatalf("modify keep.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "grown.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatalf("write grown.txt: %v", err)
	}
	if err := os.Remove(filepath.Join(workspace, "remove.txt")); err != nil {
		t.Fatalf("remove remove.txt: %v", err)
	}
	return workspace, headBeforeChanges
}

// fakeGitHubAppAndGraphQLServer stands up an httptest server answering both
// the GitHub App installation-token endpoints (githubAPIBaseURL) and the
// GraphQL endpoint (githubGraphQLURL), and points both package vars at it —
// no live GitHub App is required. It reports each endpoint's call count and
// captures the raw GraphQL request body for the caller to assert against.
func fakeGitHubAppAndGraphQLServer(t *testing.T, oid string) (installCalls, tokenCalls, graphqlCalls *int, graphQLBody *[]byte) {
	t.Helper()
	installCalls, tokenCalls, graphqlCalls = new(int), new(int), new(int)
	graphQLBody = new([]byte)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/graphql":
			*graphqlCalls++
			body, _ := io.ReadAll(r.Body)
			*graphQLBody = body
			if got := r.Header.Get("Authorization"); got != "Bearer ghs_installation_token" {
				t.Errorf("graphql request Authorization = %q, want the installation token bearer", got)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"createCommitOnBranch": map[string]any{
						"commit": map[string]any{"oid": oid},
					},
				},
			})
		case strings.HasSuffix(r.URL.Path, "/installation"):
			*installCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 99001})
		case strings.Contains(r.URL.Path, "/access_tokens"):
			*tokenCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token":      "ghs_installation_token",
				"expires_at": time.Now().Add(time.Hour).Format(time.RFC3339),
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	t.Cleanup(RedirectGitHubAPIBaseURL(srv.URL))
	t.Cleanup(redirectGitHubGraphQLURL(srv.URL + "/graphql"))

	appTokenMu.Lock()
	appTokenCache = map[string]cachedAppToken{}
	appTokenMu.Unlock()

	return installCalls, tokenCalls, graphqlCalls, graphQLBody
}

// TestRunAPICommitSendsGraphQLMutation is the full success path: a real
// workspace with staged-equivalent local changes (never actually staged —
// api mode never touches the local index), a canned GraphQL response
// standing in for GitHub, and assertions that the request GitHub would have
// received carries every field the mutation requires.
func TestRunAPICommitSendsGraphQLMutation(t *testing.T) {
	_, keyPath := genTestKeyPEM(t)
	workspace, headBeforeChanges := newAPICommitWorkspace(t)
	installCalls, tokenCalls, graphqlCalls, graphQLBody := fakeGitHubAppAndGraphQLServer(t, "abc123def")

	result, err := RunGitCommit(context.Background(), GitCommitExecution{
		Workspace: workspace,
		Message:   "feat: grow a new leaf\n\nDetailed body line.",
		Credential: ResolvedCredential{
			Method:     CredentialApp,
			CommitMode: CommitModeAPI,
			App:        AppCredential{AppID: "4276558", PrivateKeyPath: keyPath},
			// No Identity is configured: api mode does not require one — the
			// GitHub App is the identity, set server-side by GitHub.
		},
	})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if result.Status != "committed" || result.CommitHash != "abc123def" {
		t.Fatalf("result = %+v, want committed abc123def", result)
	}
	if *installCalls != 1 || *tokenCalls != 1 || *graphqlCalls != 1 {
		t.Fatalf("calls = install:%d token:%d graphql:%d, want 1/1/1", *installCalls, *tokenCalls, *graphqlCalls)
	}

	body := string(*graphQLBody)
	for _, want := range []string{
		"createCommitOnBranch",
		`"expectedHeadOid":"` + headBeforeChanges + `"`,
		`"branchName":"feat/api-fixture"`,
		`"repositoryNameWithOwner":"opentendril/opentendril"`,
		`"headline":"feat: grow a new leaf"`,
		`"body":"Detailed body line."`,
		`"path":"keep.txt"`,
		`"contents":"` + base64.StdEncoding.EncodeToString([]byte("changed\n")) + `"`,
		`"path":"grown.txt"`,
		`"contents":"` + base64.StdEncoding.EncodeToString([]byte("new\n")) + `"`,
		`"deletions":[{"path":"remove.txt"}]`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("graphql request body missing %q; body=%s", want, body)
		}
	}

	// Api mode never touches the local workspace: no staging, no local
	// commit. The remote branch (simulated by the fake server) is what
	// advances — the local HEAD must be exactly what it was before.
	head, err := runGitCommand(context.Background(), workspace, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	if strings.TrimSpace(head) != headBeforeChanges {
		t.Fatalf("local HEAD moved to %q, want unchanged %q — api mode must never create a local commit", strings.TrimSpace(head), headBeforeChanges)
	}
}

func TestRunAPICommitTreatsGraphQLMutationErrorAsPublicationUncertain(t *testing.T) {
	_, keyPath := genTestKeyPEM(t)
	workspace, _ := newAPICommitWorkspace(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/graphql" {
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"errors": []map[string]string{{"message": "resolver failed after mutation began"}},
			})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/access_tokens") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token": "ghs_test_token", "expires_at": time.Now().Add(time.Hour).Format(time.RFC3339),
			})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	t.Cleanup(RedirectGitHubAPIBaseURL(server.URL))
	t.Cleanup(redirectGitHubGraphQLURL(server.URL + "/graphql"))
	resetGitHubAppTokenCache()
	t.Cleanup(resetGitHubAppTokenCache)

	result, err := RunGitCommit(context.Background(), GitCommitExecution{
		Workspace: workspace,
		Message:   "feat: preserve API publication uncertainty",
		Credential: ResolvedCredential{
			Method: CredentialApp, CommitMode: CommitModeAPI,
			App: AppCredential{AppID: "4276558", InstallationID: 99001, PrivateKeyPath: keyPath},
		},
	})
	if err == nil {
		t.Fatal("GraphQL mutation error was reported as success")
	}
	if result.Status != "" || result.PublicationEvidence != "uncertain" {
		t.Fatalf("result = %+v; want unresolved publication evidence", result)
	}
}

// TestRunAPICommitRespectsPathsFilter proves the optional Paths filter bounds
// the enumerated changes in api mode exactly as it bounds staging in local
// mode: only the named file reaches the mutation.
func TestRunAPICommitRespectsPathsFilter(t *testing.T) {
	_, keyPath := genTestKeyPEM(t)
	workspace, _ := newAPICommitWorkspace(t)
	_, _, _, graphQLBody := fakeGitHubAppAndGraphQLServer(t, "abc123def")

	_, err := RunGitCommit(context.Background(), GitCommitExecution{
		Workspace: workspace,
		Message:   "feat: only the wanted file",
		Paths:     []string{"grown.txt"},
		Credential: ResolvedCredential{
			Method:     CredentialApp,
			CommitMode: CommitModeAPI,
			App:        AppCredential{AppID: "4276558", PrivateKeyPath: keyPath},
		},
	})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}

	body := string(*graphQLBody)
	if !strings.Contains(body, `"path":"grown.txt"`) {
		t.Fatalf("graphql request body missing the requested path; body=%s", body)
	}
	if strings.Contains(body, "keep.txt") || strings.Contains(body, "remove.txt") {
		t.Fatalf("graphql request body includes paths outside the filter; body=%s", body)
	}
}

// TestRunAPICommitNothingToCommit proves a clean workspace reports
// nothing-to-commit without ever dialing GitHub — no App token minted, no
// GraphQL request sent — mirroring the local path's empty-commit avoidance.
func TestRunAPICommitNothingToCommit(t *testing.T) {
	_, keyPath := genTestKeyPEM(t)
	workspace, _ := newAPICommitWorkspace(t)
	// Undo the uncommitted local edits newAPICommitWorkspace leaves behind,
	// so the workspace is clean relative to its own HEAD.
	ctx := context.Background()
	if _, err := runGitCommand(ctx, workspace, "checkout", "--", "keep.txt"); err != nil {
		t.Fatalf("git checkout: %v", err)
	}
	if _, err := runGitCommand(ctx, workspace, "checkout", "--", "remove.txt"); err != nil {
		t.Fatalf("git checkout: %v", err)
	}
	if err := os.Remove(filepath.Join(workspace, "grown.txt")); err != nil {
		t.Fatalf("remove untracked grown.txt: %v", err)
	}

	installCalls, tokenCalls, graphqlCalls, _ := fakeGitHubAppAndGraphQLServer(t, "unused")

	result, err := RunGitCommit(ctx, GitCommitExecution{
		Workspace: workspace,
		Message:   "chore: nothing here",
		Credential: ResolvedCredential{
			Method:     CredentialApp,
			CommitMode: CommitModeAPI,
			App:        AppCredential{AppID: "4276558", PrivateKeyPath: keyPath},
		},
	})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	if result.Status != "nothing-to-commit" || result.CommitHash != "" {
		t.Fatalf("result = %+v, want a hash-less nothing-to-commit status", result)
	}
	if *installCalls != 0 || *tokenCalls != 0 || *graphqlCalls != 0 {
		t.Fatalf("calls = install:%d token:%d graphql:%d, want 0/0/0 (github must never be dialed for an empty change set)", *installCalls, *tokenCalls, *graphqlCalls)
	}
}

// TestSplitCommitMessage covers the headline/body split runAPICommit sends
// as the GraphQL mutation's CommitMessage input.
func TestSplitCommitMessage(t *testing.T) {
	cases := []struct {
		message        string
		headline, body string
	}{
		{"feat: add thing", "feat: add thing", ""},
		{"feat: add thing\n\nWith details.", "feat: add thing", "With details."},
		{"  feat: trimmed  \n  body line  ", "feat: trimmed", "body line"},
		{"feat: multi\n\nLine one.\nLine two.", "feat: multi", "Line one.\nLine two."},
	}
	for _, c := range cases {
		headline, body := splitCommitMessage(c.message)
		if headline != c.headline || body != c.body {
			t.Fatalf("splitCommitMessage(%q) = (%q, %q), want (%q, %q)", c.message, headline, body, c.headline, c.body)
		}
	}
}

// --- delegated pull request (git.pr) ----------------------------------------

// newPullRequestWorkspace builds a real git workspace on the given branch with
// an origin remote pointing at a GitHub repository, so RunGitPullRequest can
// read the branch and owner/repo from actual state rather than being told.
func newPullRequestWorkspace(t *testing.T, branch string) string {
	t.Helper()
	ctx := context.Background()
	workspace := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "ambient@example.com"},
		{"config", "user.name", "Ambient Tester"},
		{"checkout", "-b", branch},
		{"remote", "add", "origin", "https://github.com/opentendril/opentendril.git"},
	} {
		if _, err := runGitCommand(ctx, workspace, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	if err := os.WriteFile(filepath.Join(workspace, "leaf.txt"), []byte("grown\n"), 0o644); err != nil {
		t.Fatalf("write leaf.txt: %v", err)
	}
	if _, err := runGitCommand(ctx, workspace, "add", "-A"); err != nil {
		t.Fatalf("git add: %v", err)
	}
	if _, err := runGitCommand(ctx, workspace, "commit", "-m", "initial"); err != nil {
		t.Fatalf("git commit: %v", err)
	}
	return workspace
}

// fakePullRequestAPI is an httptest stand-in for GitHub's REST surface,
// recording what the pull-request path actually asked for. No live GitHub is
// involved.
type fakePullRequestAPI struct {
	repoGets    int
	listGets    int
	creates     int
	tokenMints  int
	listQuery   string
	createBody  []byte
	authHeaders []string
}

// newFakePullRequestAPI points githubAPIBaseURL at a server that answers the
// repository lookup, the open-pull-request list (with the supplied existing
// entries) and the create call, plus the GitHub App token exchange.
func newFakePullRequestAPI(t *testing.T, defaultBranch string, existing []map[string]any) *fakePullRequestAPI {
	t.Helper()
	fake := &fakePullRequestAPI{}
	if existing == nil {
		existing = []map[string]any{}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only the pull-request calls' bearers are recorded; the GitHub App
		// token exchange legitimately authenticates with the App JWT instead.
		if strings.Contains(r.URL.Path, "/pulls") || r.URL.Path == "/repos/opentendril/opentendril" {
			fake.authHeaders = append(fake.authHeaders, r.Header.Get("Authorization"))
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/installation"):
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 99001})
		case strings.Contains(r.URL.Path, "/access_tokens"):
			fake.tokenMints++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token":      "ghs_installation_token",
				"expires_at": time.Now().Add(time.Hour).Format(time.RFC3339),
			})
		case strings.HasSuffix(r.URL.Path, "/pulls") && r.Method == http.MethodGet:
			fake.listGets++
			fake.listQuery = r.URL.RawQuery
			_ = json.NewEncoder(w).Encode(existing)
		case strings.HasSuffix(r.URL.Path, "/pulls") && r.Method == http.MethodPost:
			fake.creates++
			body, _ := io.ReadAll(r.Body)
			fake.createBody = body
			_ = json.NewEncoder(w).Encode(map[string]any{
				"number":   4242,
				"html_url": "https://github.com/opentendril/opentendril/pull/4242",
			})
		case r.URL.Path == "/repos/opentendril/opentendril" && r.Method == http.MethodGet:
			fake.repoGets++
			_ = json.NewEncoder(w).Encode(map[string]any{"default_branch": defaultBranch})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	t.Cleanup(RedirectGitHubAPIBaseURL(srv.URL))

	appTokenMu.Lock()
	appTokenCache = map[string]cachedAppToken{}
	appTokenMu.Unlock()

	return fake
}

type fakePullRequestUpdateAPI struct {
	number       int
	nodeID       string
	title        string
	body         string
	draft        bool
	state        string
	missing      bool
	getCalls     int
	patchCalls   int
	graphqlCalls int
	patchBody    map[string]json.RawMessage
	graphqlBody  map[string]any
	methods      []string
	paths        []string
	authHeaders  []string
}

func newFakePullRequestUpdateAPI(t *testing.T, number int, title, body string, draft bool) *fakePullRequestUpdateAPI {
	t.Helper()
	fake := &fakePullRequestUpdateAPI{number: number, nodeID: "PR_node_123", title: title, body: body, draft: draft, state: "open"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.methods = append(fake.methods, r.Method)
		fake.paths = append(fake.paths, r.URL.Path)
		fake.authHeaders = append(fake.authHeaders, r.Header.Get("Authorization"))
		switch {
		case r.URL.Path == "/repos/opentendril/opentendril/pulls/42" && r.Method == http.MethodGet:
			fake.getCalls++
			if fake.missing || fake.number != 42 {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"Not Found"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"number": fake.number, "node_id": fake.nodeID, "title": fake.title,
				"body": fake.body, "draft": fake.draft, "state": fake.state, "html_url": "https://example.invalid/requests/42",
				"base": map[string]any{"ref": "main"}, "head": map[string]any{"ref": "feat/example"},
			})
		case r.URL.Path == "/repos/opentendril/opentendril/pulls/42" && r.Method == http.MethodPatch:
			fake.patchCalls++
			bodyBytes, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(bodyBytes, &fake.patchBody); err != nil {
				t.Errorf("decode update patch: %v", err)
			}
			if raw, ok := fake.patchBody["title"]; ok {
				_ = json.Unmarshal(raw, &fake.title)
			}
			if raw, ok := fake.patchBody["body"]; ok {
				_ = json.Unmarshal(raw, &fake.body)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		case r.URL.Path == "/graphql" && r.Method == http.MethodPost:
			fake.graphqlCalls++
			bodyBytes, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(bodyBytes, &fake.graphqlBody); err != nil {
				t.Errorf("decode pull request GraphQL mutation: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			query, _ := fake.graphqlBody["query"].(string)
			if strings.Contains(query, "convertPullRequestToDraft") {
				fake.draft = true
				_, _ = w.Write([]byte(`{"data":{"convertPullRequestToDraft":{"pullRequest":{"isDraft":true}}}}`))
				return
			}
			if strings.Contains(query, "markPullRequestReadyForReview") {
				fake.draft = false
				_, _ = w.Write([]byte(`{"data":{"markPullRequestReadyForReview":{"pullRequest":{"isDraft":false}}}}`))
				return
			}
			w.WriteHeader(http.StatusBadRequest)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(RedirectGitHubAPIBaseURL(server.URL))
	t.Cleanup(redirectGitHubGraphQLURL(server.URL + "/graphql"))
	return fake
}

func TestRunGitPRUpdateExplicitFieldsAndDraftTransitions(t *testing.T) {
	tests := []struct {
		name       string
		title      *string
		body       *string
		draft      *bool
		wantPatch  map[string]string
		wantDraft  bool
		wantStatus string
		wantGQL    int
	}{
		{name: "title only", title: prUpdateStringPointer("new title"), wantPatch: map[string]string{"title": "new title"}, wantStatus: "updated"},
		{name: "body only", body: prUpdateStringPointer("new body"), wantPatch: map[string]string{"body": "new body"}, wantStatus: "updated"},
		{name: "clear body", body: prUpdateStringPointer(""), wantPatch: map[string]string{"body": ""}, wantStatus: "updated"},
		{name: "ready to draft", draft: prUpdateBoolPointer(true), wantDraft: true, wantStatus: "updated", wantGQL: 1},
		{name: "draft to ready", draft: prUpdateBoolPointer(false), wantDraft: false, wantStatus: "updated", wantGQL: 1},
		{name: "multiple fields", title: prUpdateStringPointer("new title"), body: prUpdateStringPointer("new body"), draft: prUpdateBoolPointer(true), wantPatch: map[string]string{"title": "new title", "body": "new body"}, wantDraft: true, wantStatus: "updated", wantGQL: 1},
		{name: "idempotent", title: prUpdateStringPointer("current title"), body: prUpdateStringPointer("current body"), draft: prUpdateBoolPointer(false), wantDraft: false, wantStatus: "unchanged"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			initialDraft := false
			if test.name == "draft to ready" {
				initialDraft = true
			}
			initialTitle, initialBody := "current title", "current body"
			if test.name == "clear body" {
				initialBody = "old body"
			}
			if test.name == "title only" || test.name == "multiple fields" {
				initialTitle = "old title"
			}
			fake := newFakePullRequestUpdateAPI(t, 42, initialTitle, initialBody, initialDraft)
			result, err := RunGitPRUpdate(context.Background(), GitPRUpdateExecution{
				RepositoryURL: "https://github.com/opentendril/opentendril.git",
				Number:        42,
				Title:         test.title,
				Body:          test.body,
				Draft:         test.draft,
				Credential:    ResolvedCredential{Method: CredentialPAT, TokenValue: "test-secret"},
			})
			if err != nil {
				t.Fatalf("RunGitPRUpdate: %v", err)
			}
			if result.Status != test.wantStatus || result.Number != 42 || result.Draft != test.wantDraft {
				t.Fatalf("result = %+v, want status=%s number=42 draft=%t", result, test.wantStatus, test.wantDraft)
			}
			wantPatchCalls := 0
			if len(test.wantPatch) > 0 {
				wantPatchCalls = 1
			}
			if fake.getCalls != 1 || fake.patchCalls != wantPatchCalls || fake.graphqlCalls != test.wantGQL {
				t.Fatalf("calls = GET:%d PATCH:%d GraphQL:%d", fake.getCalls, fake.patchCalls, fake.graphqlCalls)
			}
			gotPatch := decodePRUpdatePatch(t, fake.patchBody)
			if !reflect.DeepEqual(gotPatch, test.wantPatch) {
				t.Fatalf("PATCH fields = %v, want only %v", gotPatch, test.wantPatch)
			}
			for _, auth := range fake.authHeaders {
				if auth != "Bearer test-secret" {
					t.Fatalf("authorization header = %q, want substrate-resolved bearer", auth)
				}
			}
			if strings.Contains(result.URL, "test-secret") {
				t.Fatal("result exposed the configured GitHub credential")
			}
			for _, method := range fake.methods {
				if method != http.MethodGet && method != http.MethodPatch && method != http.MethodPost {
					t.Fatalf("unexpected GitHub mutation method %s", method)
				}
			}
			for _, path := range fake.paths {
				if path != "/repos/opentendril/opentendril/pulls/42" && path != "/graphql" {
					t.Fatalf("unexpected GitHub mutation path %s", path)
				}
			}
			if test.wantGQL > 0 {
				query, _ := fake.graphqlBody["query"].(string)
				wantMutation := "convertPullRequestToDraft"
				if !test.wantDraft {
					wantMutation = "markPullRequestReadyForReview"
				}
				if !strings.Contains(query, wantMutation) || strings.Contains(query, "mergePullRequest") || strings.Contains(query, "closePullRequest") {
					t.Fatalf("GraphQL mutation = %q, want only %s", query, wantMutation)
				}
				variables, _ := fake.graphqlBody["variables"].(map[string]any)
				if variables["pullRequestId"] != "PR_node_123" {
					t.Fatalf("GraphQL variables = %v, want exact pull request identifier", variables)
				}
			}
			if fake.patchCalls > 0 {
				for key := range fake.patchBody {
					if key != "title" && key != "body" {
						t.Fatalf("PATCH attempted unrelated field %q", key)
					}
				}
			}
		})
	}
}

func prUpdateStringPointer(value string) *string { return &value }

func prUpdateBoolPointer(value bool) *bool { return &value }

func decodePRUpdatePatch(t *testing.T, raw map[string]json.RawMessage) map[string]string {
	t.Helper()
	if len(raw) == 0 {
		return nil
	}
	decoded := make(map[string]string, len(raw))
	for key, value := range raw {
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			t.Fatalf("PATCH field %q was not a string: %v", key, err)
		}
		decoded[key] = text
	}
	return decoded
}

func TestRunGitPRUpdateRefusesInvalidOrMissingPullRequest(t *testing.T) {
	title := "updated title"
	fake := newFakePullRequestUpdateAPI(t, 42, "current title", "current body", false)
	_, err := RunGitPRUpdate(context.Background(), GitPRUpdateExecution{
		RepositoryURL: "https://github.com/opentendril/opentendril.git",
		Number:        0,
		Title:         &title,
		Credential:    ResolvedCredential{Method: CredentialPAT, TokenValue: "test-secret"},
	})
	if err == nil || fake.getCalls != 0 || fake.patchCalls != 0 || fake.graphqlCalls != 0 {
		t.Fatalf("invalid number result err=%v calls=GET:%d PATCH:%d GraphQL:%d", err, fake.getCalls, fake.patchCalls, fake.graphqlCalls)
	}

	fake.missing = true
	_, err = RunGitPRUpdate(context.Background(), GitPRUpdateExecution{
		RepositoryURL: "https://github.com/opentendril/opentendril.git",
		Number:        42,
		Title:         &title,
		Credential:    ResolvedCredential{Method: CredentialPAT, TokenValue: "test-secret"},
	})
	if err == nil || !strings.Contains(err.Error(), "was not found") {
		t.Fatalf("missing pull request error = %v, want not-found refusal", err)
	}
	if fake.getCalls != 1 || fake.patchCalls != 0 || fake.graphqlCalls != 0 {
		t.Fatalf("missing PR calls = GET:%d PATCH:%d GraphQL:%d, want read only", fake.getCalls, fake.patchCalls, fake.graphqlCalls)
	}
	if strings.Contains(err.Error(), "test-secret") {
		t.Fatal("error exposed the configured GitHub credential")
	}
}

func TestRunGitPRUpdateRefusesNoMutationFieldsBeforeNetwork(t *testing.T) {
	fake := newFakePullRequestUpdateAPI(t, 42, "current title", "current body", false)
	_, err := RunGitPRUpdate(context.Background(), GitPRUpdateExecution{
		RepositoryURL: "https://github.com/opentendril/opentendril.git",
		Number:        42,
		Credential:    ResolvedCredential{Method: CredentialPAT, TokenValue: "test-secret"},
	})
	if err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Fatalf("empty update error = %v, want explicit-field refusal", err)
	}
	if fake.getCalls != 0 || fake.patchCalls != 0 || fake.graphqlCalls != 0 {
		t.Fatalf("empty update reached GitHub: GET:%d PATCH:%d GraphQL:%d", fake.getCalls, fake.patchCalls, fake.graphqlCalls)
	}
}

func TestRunGitPRUpdateDoesNotChangeDraftStateOfClosedPullRequest(t *testing.T) {
	fake := newFakePullRequestUpdateAPI(t, 42, "current title", "current body", false)
	fake.state = "closed"
	draft := true
	_, err := RunGitPRUpdate(context.Background(), GitPRUpdateExecution{
		RepositoryURL: "https://github.com/opentendril/opentendril.git",
		Number:        42,
		Draft:         &draft,
		Credential:    ResolvedCredential{Method: CredentialPAT, TokenValue: "test-secret"},
	})
	if err == nil || !strings.Contains(err.Error(), "open pull request") {
		t.Fatalf("closed PR error = %v, want Draft/Ready refusal", err)
	}
	if fake.getCalls != 1 || fake.patchCalls != 0 || fake.graphqlCalls != 0 {
		t.Fatalf("closed PR calls = GET:%d PATCH:%d GraphQL:%d, want read only", fake.getCalls, fake.patchCalls, fake.graphqlCalls)
	}
	ready := false
	result, err := RunGitPRUpdate(context.Background(), GitPRUpdateExecution{
		RepositoryURL: "https://github.com/opentendril/opentendril.git",
		Number:        42,
		Draft:         &ready,
		Credential:    ResolvedCredential{Method: CredentialPAT, TokenValue: "test-secret"},
	})
	if err != nil || result.Status != "unchanged" {
		t.Fatalf("already-satisfied closed PR state result=%+v err=%v, want idempotent success", result, err)
	}
}

func TestRunGitPullRequestValidatesExecution(t *testing.T) {
	if _, err := RunGitPullRequest(context.Background(), GitPRExecution{Title: "feat: x"}); err == nil {
		t.Fatal("missing workspace accepted")
	}
	if _, err := RunGitPullRequest(context.Background(), GitPRExecution{Workspace: t.TempDir()}); err == nil {
		t.Fatal("missing title accepted")
	}
}

// TestRunGitPullRequestResolvesBaseAndCreates is the full success path under
// the GitHub App posture: the base branch is READ from the repository (never
// assumed), the head comes from the workspace's actual current branch, and the
// create call carries every field GitHub needs.
func TestRunGitPullRequestResolvesBaseAndCreates(t *testing.T) {
	_, keyPath := genTestKeyPEM(t)
	workspace := newPullRequestWorkspace(t, "feat/new-leaf")
	// The repository's real default branch is deliberately NOT "main" — a
	// hard-coded assumption would produce the wrong base and pass unnoticed.
	fake := newFakePullRequestAPI(t, "trunk", nil)

	result, err := RunGitPullRequest(context.Background(), GitPRExecution{
		Workspace: workspace,
		Title:     "feat: grow a new leaf",
		Body:      "Detailed description.",
		Draft:     true,
		Credential: ResolvedCredential{
			Method: CredentialApp,
			App:    AppCredential{AppID: "4276558", PrivateKeyPath: keyPath},
		},
	})
	if err != nil {
		t.Fatalf("pull request: %v", err)
	}

	if result.Status != "created" || result.Number != 4242 {
		t.Fatalf("result = %+v, want a created pull request numbered 4242", result)
	}
	if result.Head != "feat/new-leaf" || result.Base != "trunk" {
		t.Fatalf("result = %+v, want head feat/new-leaf into the repository's real default branch trunk", result)
	}
	if fake.repoGets != 1 || fake.listGets != 1 || fake.creates != 1 {
		t.Fatalf("calls = repo:%d list:%d create:%d, want 1/1/1", fake.repoGets, fake.listGets, fake.creates)
	}

	body := string(fake.createBody)
	for _, want := range []string{
		`"title":"feat: grow a new leaf"`,
		`"head":"feat/new-leaf"`,
		`"base":"trunk"`,
		`"body":"Detailed description."`,
		`"draft":true`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("create request body missing %q; body=%s", want, body)
		}
	}

	// The duplicate check must be scoped to this repository's head branch.
	if !strings.Contains(fake.listQuery, "state=open") || !strings.Contains(fake.listQuery, "opentendril%3Afeat%2Fnew-leaf") {
		t.Fatalf("list query = %q, want an open-pull-request check scoped to owner:head", fake.listQuery)
	}

	// Every pull-request API call must carry the installation token, never the
	// App JWT that was only used to mint it.
	if len(fake.authHeaders) != 3 {
		t.Fatalf("recorded %d pull-request api call(s), want 3 (repository, list, create)", len(fake.authHeaders))
	}
	for _, header := range fake.authHeaders {
		if header != "Bearer ghs_installation_token" {
			t.Fatalf("api request Authorization = %q, want the installation token bearer", header)
		}
	}
}

// TestRunGitPullRequestExplicitBaseSkipsLookup: an explicit base always wins,
// and costs no repository lookup.
func TestRunGitPullRequestExplicitBaseSkipsLookup(t *testing.T) {
	_, keyPath := genTestKeyPEM(t)
	workspace := newPullRequestWorkspace(t, "feat/new-leaf")
	fake := newFakePullRequestAPI(t, "trunk", nil)

	result, err := RunGitPullRequest(context.Background(), GitPRExecution{
		Workspace:  workspace,
		Title:      "feat: grow a new leaf",
		Base:       "refs/heads/release/2026",
		Credential: ResolvedCredential{Method: CredentialApp, App: AppCredential{AppID: "4276558", PrivateKeyPath: keyPath}},
	})
	if err != nil {
		t.Fatalf("pull request: %v", err)
	}
	if result.Base != "release/2026" {
		t.Fatalf("base = %q, want the explicit base with its refs/heads/ prefix stripped", result.Base)
	}
	if fake.repoGets != 0 {
		t.Fatalf("repo lookups = %d, want 0 when the base is explicit", fake.repoGets)
	}
	if !strings.Contains(string(fake.createBody), `"base":"release/2026"`) {
		t.Fatalf("create body = %s, want the explicit base", fake.createBody)
	}
}

// TestRunGitPullRequestReturnsExistingWithoutCreating: look before creating.
// An open pull request for the same head branch is returned untouched — no
// duplicate, and no rewrite of a description a human may have edited.
func TestRunGitPullRequestReturnsExistingWithoutCreating(t *testing.T) {
	_, keyPath := genTestKeyPEM(t)
	workspace := newPullRequestWorkspace(t, "feat/new-leaf")
	existing := []map[string]any{{
		"number":   99,
		"html_url": "https://github.com/opentendril/opentendril/pull/99",
		"base":     map[string]any{"ref": "trunk"},
		"head":     map[string]any{"ref": "feat/new-leaf"},
	}}
	fake := newFakePullRequestAPI(t, "trunk", existing)

	result, err := RunGitPullRequest(context.Background(), GitPRExecution{
		Workspace:  workspace,
		Title:      "feat: a different title that must not be applied",
		Credential: ResolvedCredential{Method: CredentialApp, App: AppCredential{AppID: "4276558", PrivateKeyPath: keyPath}},
	})
	if err != nil {
		t.Fatalf("pull request: %v", err)
	}
	if result.Status != "exists" || result.Number != 99 {
		t.Fatalf("result = %+v, want the existing pull request 99 reported as exists", result)
	}
	if result.Base != "trunk" {
		t.Fatalf("base = %q, want the existing pull request's own base", result.Base)
	}
	if fake.creates != 0 {
		t.Fatalf("created %d pull request(s), want 0 — a duplicate must never be opened", fake.creates)
	}
}

// TestRunGitPullRequestRefusesHeadOnDefaultBranch is the guardrail: opening a
// pull request FROM the repository's default branch means the work was
// committed to the wrong branch. It is refused before anything is created, and
// there is no override flag.
func TestRunGitPullRequestRefusesHeadOnDefaultBranch(t *testing.T) {
	_, keyPath := genTestKeyPEM(t)
	workspace := newPullRequestWorkspace(t, "trunk")
	fake := newFakePullRequestAPI(t, "trunk", nil)

	_, err := RunGitPullRequest(context.Background(), GitPRExecution{
		Workspace:  workspace,
		Title:      "feat: grown straight onto the default branch",
		Credential: ResolvedCredential{Method: CredentialApp, App: AppCredential{AppID: "4276558", PrivateKeyPath: keyPath}},
	})
	if err == nil {
		t.Fatal("a pull request from the default branch was accepted")
	}
	if !strings.Contains(err.Error(), "default branch") || !strings.Contains(err.Error(), "feature branch") {
		t.Fatalf("error = %v, want a refusal naming the default branch and directing to a feature branch", err)
	}
	if fake.creates != 0 || fake.listGets != 0 {
		t.Fatalf("calls = list:%d create:%d, want the refusal to short-circuit before both", fake.listGets, fake.creates)
	}
}

// TestRunGitPullRequestPersonalAccessTokenPosture proves the second supported
// posture works through the identical request path: only the bearer differs,
// and no GitHub App token is minted.
func TestRunGitPullRequestPersonalAccessTokenPosture(t *testing.T) {
	workspace := newPullRequestWorkspace(t, "feat/new-leaf")
	fake := newFakePullRequestAPI(t, "main", nil)

	result, err := RunGitPullRequest(context.Background(), GitPRExecution{
		Workspace: workspace,
		Title:     "feat: grow a new leaf",
		Credential: ResolvedCredential{
			Method:     CredentialPAT,
			TokenEnv:   "TENDRIL_GITHUB_PAT",
			TokenValue: "github_pat_example",
		},
	})
	if err != nil {
		t.Fatalf("pull request: %v", err)
	}
	if result.Status != "created" || result.Number != 4242 {
		t.Fatalf("result = %+v, want a created pull request", result)
	}
	if fake.tokenMints != 0 {
		t.Fatal("the Personal Access Token posture minted a GitHub App installation token")
	}
	for _, header := range fake.authHeaders {
		if header != "Bearer github_pat_example" {
			t.Fatalf("api request Authorization = %q, want the Personal Access Token bearer", header)
		}
	}
}

// TestRunGitPullRequestRefusesWithoutAPICredential is the deny-closed posture
// check: Secure Shell keys can push code but cannot open a pull request, and
// an unconfigured connection cannot either. Both are refused with an error
// naming the postures that work, before any network call.
func TestRunGitPullRequestRefusesWithoutAPICredential(t *testing.T) {
	fake := newFakePullRequestAPI(t, "main", nil)

	for _, credential := range []ResolvedCredential{
		{Method: CredentialSSH, SSHKeyPath: "/tmp/id_ed25519"},
		{Method: CredentialNone},
		{},
	} {
		workspace := newPullRequestWorkspace(t, "feat/new-leaf")
		_, err := RunGitPullRequest(context.Background(), GitPRExecution{
			Workspace:  workspace,
			Title:      "feat: grow a new leaf",
			Credential: credential,
		})
		if err == nil {
			t.Fatalf("credential %v opened a pull request with no GitHub API token", credential.Method)
		}
		if !strings.Contains(err.Error(), "GitHub App") || !strings.Contains(err.Error(), "Personal Access Token") {
			t.Fatalf("error = %v, want a refusal naming both supported postures", err)
		}
	}
	if fake.creates != 0 || fake.listGets != 0 || fake.repoGets != 0 {
		t.Fatal("a credential-less pull request still reached the GitHub API")
	}
}

// TestRunGitPullRequestRefusesEmptyTokenValue: a Personal Access Token posture
// whose environment variable is unset is refused with the variable named,
// rather than sending an empty bearer to GitHub.
func TestRunGitPullRequestRefusesEmptyTokenValue(t *testing.T) {
	workspace := newPullRequestWorkspace(t, "feat/new-leaf")
	newFakePullRequestAPI(t, "main", nil)

	_, err := RunGitPullRequest(context.Background(), GitPRExecution{
		Workspace:  workspace,
		Title:      "feat: grow a new leaf",
		Credential: ResolvedCredential{Method: CredentialPAT, TokenEnv: "TENDRIL_GITHUB_PAT"},
	})
	if err == nil || !strings.Contains(err.Error(), "TENDRIL_GITHUB_PAT") {
		t.Fatalf("error = %v, want a refusal naming the empty Personal Access Token variable", err)
	}
}
