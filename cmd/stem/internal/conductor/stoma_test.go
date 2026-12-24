package conductor

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/opentendril/opentendril/cmd/stem/internal/terrarium"
)

// TestEgressPolicyDenyAllByDefault: with no allow-list (no grant, or a grant
// without egress hosts) every URL is denied — the zero-configuration secure
// default.
func TestEgressPolicyDenyAllByDefault(t *testing.T) {
	for _, policy := range []EgressPolicy{{}, NewEgressPolicy(nil), NewEgressPolicy([]string{" ", ""})} {
		if err := policy.Authorize("https://proxy.golang.org/anything"); err == nil {
			t.Fatal("empty egress policy authorized a host; deny-all must be the default")
		}
	}
}

func TestEgressPolicyExactHostMatching(t *testing.T) {
	policy := NewEgressPolicy([]string{"proxy.golang.org", "127.0.0.1:8080"})

	if err := policy.Authorize("https://proxy.golang.org/mod/x"); err != nil {
		t.Fatalf("allow-listed host denied: %v", err)
	}
	if err := policy.Authorize("http://127.0.0.1:8080/artifact"); err != nil {
		t.Fatalf("allow-listed host:port denied: %v", err)
	}
	if err := policy.Authorize("https://evil.example.com/"); err == nil {
		t.Fatal("non-allow-listed host authorized")
	}
	if err := policy.Authorize("https://sub.proxy.golang.org/"); err == nil {
		t.Fatal("subdomain authorized; matching must be exact (no wildcards)")
	}
	if err := policy.Authorize("ftp://proxy.golang.org/"); err == nil {
		t.Fatal("non-http scheme authorized")
	}
	if err := policy.Authorize("://not-a-url"); err == nil {
		t.Fatal("unparseable URL authorized")
	}
}

// TestFetchEgressPayloadsDenyAllBlocksHost proves deny-all egress at the
// mediation seam with a live listener: with an empty allow-list the Stem
// never contacts the server at all.
func TestFetchEgressPayloadsDenyAllBlocksHost(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer server.Close()

	_, err := fetchEgressPayloads(context.Background(), NewEgressPolicy(nil), []StomaFetch{
		{URL: server.URL + "/artifact", Path: "artifact.bin"},
	})
	if err == nil || !strings.Contains(err.Error(), "egress denied") {
		t.Fatalf("deny-all fetch error = %v, want an egress denial", err)
	}
	if hits.Load() != 0 {
		t.Fatal("a denied fetch still reached the server")
	}
}

// TestFetchEgressPayloadsAllowListOpensHost proves the matching grant's
// allow-list opens exactly the listed host: the Stem performs the fetch and
// delivers the payload read-only under the terrarium egress directory.
func TestFetchEgressPayloadsAllowListOpensHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("mediated content"))
	}))
	defer server.Close()

	serverHost := hostOf(t, server.URL)
	payloads, err := fetchEgressPayloads(context.Background(), NewEgressPolicy([]string{serverHost}), []StomaFetch{
		{URL: server.URL + "/artifact", Path: "inputs/artifact.txt"},
	})
	if err != nil {
		t.Fatalf("allow-listed fetch failed: %v", err)
	}
	if len(payloads) != 1 {
		t.Fatalf("payloads = %d, want 1", len(payloads))
	}
	if string(payloads[0].Content) != "mediated content" {
		t.Fatalf("payload content = %q", payloads[0].Content)
	}
	if payloads[0].Path != stomaEgressDirectory+"/inputs/artifact.txt" {
		t.Fatalf("payload path = %q, want it anchored under %s", payloads[0].Path, stomaEgressDirectory)
	}
	if payloads[0].Mode != 0o444 {
		t.Fatalf("payload mode = %o, want read-only 444", payloads[0].Mode)
	}

	// The same policy still blocks any other host: opening one listed host
	// opens exactly that host.
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer other.Close()
	if _, err := fetchEgressPayloads(context.Background(), NewEgressPolicy([]string{serverHost}), []StomaFetch{
		{URL: other.URL + "/artifact", Path: "artifact.bin"},
	}); err == nil {
		t.Fatal("a host outside the allow-list was fetched")
	}
}

func TestStomaEgressPathRejectsTraversal(t *testing.T) {
	for _, bad := range []string{"", "  ", "/etc/passwd", "../escape", "a/../../escape", ".."} {
		if _, err := stomaEgressPath(bad); err == nil {
			t.Fatalf("destination %q accepted; it must stay under %s", bad, stomaEgressDirectory)
		}
	}
	got, err := stomaEgressPath("nested/./file.txt")
	if err != nil {
		t.Fatalf("clean relative destination rejected: %v", err)
	}
	if got != stomaEgressDirectory+"/nested/file.txt" {
		t.Fatalf("destination = %q", got)
	}
}

// TestRunStomaDeniesEgressBeforeAnyTerrarium asserts mediation order:
// an egress denial aborts the execution before the Terrarium seam is ever
// reached, so no container (and no other side effect) exists for a denied
// delegated invocation.
func TestRunStomaDeniesEgressBeforeAnyTerrarium(t *testing.T) {
	originalRun := runStomaCommandFn
	terrariumReached := false
	runStomaCommandFn = func(ctx context.Context, execution StomaExecution, payloads []terrarium.FilePayload, timeout time.Duration) (StomaResult, error) {
		terrariumReached = true
		return StomaResult{}, nil
	}
	defer func() { runStomaCommandFn = originalRun }()

	_, err := RunStoma(context.Background(), StomaExecution{
		Workspace: t.TempDir(),
		Command:   []string{"true"},
		Fetches:   []StomaFetch{{URL: "https://evil.example.com/x", Path: "x"}},
	})
	if err == nil || !strings.Contains(err.Error(), "egress denied") {
		t.Fatalf("error = %v, want an egress denial", err)
	}
	if terrariumReached {
		t.Fatal("a denied execution still reached the Terrarium seam")
	}
}

// TestRunStomaThreadsPayloadsAndTimeout covers the authorized path up
// to the Terrarium seam: mediated payloads and the execution bound arrive at
// the container runner intact.
func TestRunStomaThreadsPayloadsAndTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer server.Close()

	originalRun := runStomaCommandFn
	var gotPayloads []terrarium.FilePayload
	var gotTimeout time.Duration
	runStomaCommandFn = func(ctx context.Context, execution StomaExecution, payloads []terrarium.FilePayload, timeout time.Duration) (StomaResult, error) {
		gotPayloads = payloads
		gotTimeout = timeout
		return StomaResult{ExitCode: 0}, nil
	}
	defer func() { runStomaCommandFn = originalRun }()

	_, err := RunStoma(context.Background(), StomaExecution{
		Workspace: t.TempDir(),
		Command:   []string{"true"},
		Fetches:   []StomaFetch{{URL: server.URL + "/p", Path: "p.bin"}},
		Egress:    []string{hostOf(t, server.URL)},
		Timeout:   42 * time.Second,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(gotPayloads) != 1 || string(gotPayloads[0].Content) != "payload" {
		t.Fatalf("payloads = %v, want the mediated fetch content", gotPayloads)
	}
	if gotTimeout != 42*time.Second {
		t.Fatalf("timeout = %v, want 42s", gotTimeout)
	}
}

func addStomaDelegatedWorkspace(t *testing.T, repository, substrate, pollen, head string) string {
	t.Helper()
	workspace := filepath.Join(delegatedWorkspaceRoot(), sanitizeWorkspaceComponent(substrate), sanitizeWorkspaceComponent(pollen))
	if err := os.MkdirAll(filepath.Dir(workspace), 0o755); err != nil {
		t.Fatalf("create delegated workspace parent: %v", err)
	}
	branch := ownedWorkspaceBranchName(pollen)
	gitIn(t, repository, "worktree", "add", "-q", "-b", branch, workspace, head)
	if err := RegisterOwnedRef(OwnedRef{
		Repository: repository, Branch: branch, Purpose: PurposeDelegatedWorkspace,
		Pollen: pollen, Base: head,
	}); err != nil {
		t.Fatalf("register delegated workspace: %v", err)
	}
	return workspace
}

func TestRunStomaDelegatedWorkspaceExistingOnlyExpectedHeadAndLock(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	repository := newSeedRepo(t)
	head := gitIn(t, repository, "rev-parse", "HEAD")
	workspace := addStomaDelegatedWorkspace(t, repository, "demo", "pollen-one", head)

	originalRun := runStomaCommandFn
	t.Cleanup(func() { runStomaCommandFn = originalRun })
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int64
	runStomaCommandFn = func(_ context.Context, execution StomaExecution, _ []terrarium.FilePayload, _ time.Duration) (StomaResult, error) {
		calls.Add(1)
		if execution.Workspace != workspace || !execution.ProtectGitMetadata {
			t.Errorf("delegated execution = %+v, want the locked owned workspace with Git metadata protected", execution)
		}
		close(started)
		<-release
		return StomaResult{ExitCode: 0}, nil
	}

	runDone := make(chan error, 1)
	go func() {
		_, err := RunStoma(context.Background(), StomaExecution{
			Workspace: repository, DelegatedWorkspace: true, Substrate: "demo", Pollen: "pollen-one",
			ExpectedHead: head, Command: []string{"true"},
		})
		runDone <- err
	}()
	<-started

	lockDone := make(chan struct{})
	go func() {
		unlock, err := LockWorkspacePortable(context.Background(), workspace)
		if err != nil {
			t.Errorf("acquire conflicting workspace lock: %v", err)
			close(lockDone)
			return
		}
		unlock()
		close(lockDone)
	}()
	select {
	case <-lockDone:
		t.Fatal("conflicting workspace operation entered while stoma execution was active")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-runDone; err != nil {
		t.Fatalf("delegated stoma run: %v", err)
	}
	select {
	case <-lockDone:
	case <-time.After(time.Second):
		t.Fatal("conflicting workspace operation stayed blocked after Stoma teardown")
	}
	if calls.Load() != 1 {
		t.Fatalf("Terrarium execution calls = %d, want 1", calls.Load())
	}

	called := calls.Load()
	for _, test := range []struct {
		name      string
		pollen    string
		expected  string
		wantError string
	}{
		{name: "incorrect expected HEAD", pollen: "pollen-one", expected: strings.Repeat("0", len(head)), wantError: "HEAD changed"},
		{name: "missing workspace", pollen: "pollen-missing", expected: head, wantError: "absent"},
		{name: "foreign Pollen cannot select existing workspace", pollen: "pollen-two", expected: head, wantError: "absent"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := RunStoma(context.Background(), StomaExecution{
				Workspace: repository, DelegatedWorkspace: true, Substrate: "demo", Pollen: test.pollen,
				ExpectedHead: test.expected, Command: []string{"true"},
			})
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("error = %v, want %q", err, test.wantError)
			}
		})
	}
	if calls.Load() != called {
		t.Fatalf("invalid delegated requests reached the Terrarium: calls %d -> %d", called, calls.Load())
	}
}

func TestRunStomaHasNoOwnershipResolutionLockGap(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	repository := newSeedRepo(t)
	head := gitIn(t, repository, "rev-parse", "HEAD")
	workspace := addStomaDelegatedWorkspace(t, repository, "demo", "pollen-one", head)
	branch := ownedWorkspaceBranchName("pollen-one")

	originalLock := lockWorkspaceAcrossProcessesFn
	originalRun := runStomaCommandFn
	t.Cleanup(func() {
		lockWorkspaceAcrossProcessesFn = originalLock
		runStomaCommandFn = originalRun
	})
	var lockCalls atomic.Int64
	var ownershipChangedAtOldGap atomic.Bool
	lockWorkspaceAcrossProcessesFn = func(_ context.Context, path string) (func(), error) {
		if filepath.Clean(path) != filepath.Clean(workspace) {
			return nil, errors.New("unexpected workspace lock path")
		}
		if lockCalls.Add(1) == 2 {
			// A second acquisition would be the old gap: existing-workspace
			// ownership was already inspected and its lock released. Revoke the
			// proof at that point to model an ownership change before execution.
			ownershipChangedAtOldGap.Store(true)
			if err := ForgetOwnedRef(repository, branch); err != nil {
				return nil, err
			}
		}
		return func() {}, nil
	}
	var executions atomic.Int64
	runStomaCommandFn = func(_ context.Context, execution StomaExecution, _ []terrarium.FilePayload, _ time.Duration) (StomaResult, error) {
		executions.Add(1)
		if execution.Workspace != workspace {
			t.Errorf("execution workspace = %q, want %q", execution.Workspace, workspace)
		}
		return StomaResult{ExitCode: 0}, nil
	}

	if _, err := RunStoma(context.Background(), StomaExecution{
		Workspace: repository, DelegatedWorkspace: true, Substrate: "demo", Pollen: "pollen-one",
		ExpectedHead: head, Command: []string{"true"},
	}); err != nil {
		t.Fatalf("run delegated stoma: %v", err)
	}
	if got := lockCalls.Load(); got != 1 {
		t.Fatalf("cross-process lock acquisitions = %d, want one lock covering ownership resolution and Terrarium execution", got)
	}
	if ownershipChangedAtOldGap.Load() {
		t.Fatal("workspace ownership changed in a resolution-to-execution lock gap")
	}
	if got := executions.Load(); got != 1 {
		t.Fatalf("Terrarium executions = %d, want 1", got)
	}
}

func TestRunStomaDelegatedFailsClosedWithoutCrossProcessLock(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	repository := newSeedRepo(t)
	head := gitIn(t, repository, "rev-parse", "HEAD")
	addStomaDelegatedWorkspace(t, repository, "demo", "pollen-one", head)

	originalLock := lockWorkspaceAcrossProcessesFn
	originalRun := runStomaCommandFn
	t.Cleanup(func() {
		lockWorkspaceAcrossProcessesFn = originalLock
		runStomaCommandFn = originalRun
	})
	var lockCalls atomic.Int64
	lockWorkspaceAcrossProcessesFn = func(context.Context, string) (func(), error) {
		lockCalls.Add(1)
		return nil, ErrWorkspaceProcessLockUnavailable
	}
	var executions atomic.Int64
	runStomaCommandFn = func(context.Context, StomaExecution, []terrarium.FilePayload, time.Duration) (StomaResult, error) {
		executions.Add(1)
		return StomaResult{ExitCode: 0}, nil
	}

	_, err := RunStoma(context.Background(), StomaExecution{
		Workspace: repository, DelegatedWorkspace: true, Substrate: "demo", Pollen: "pollen-one",
		ExpectedHead: head, Command: []string{"true"},
	})
	if !errors.Is(err, ErrWorkspaceProcessLockUnavailable) {
		t.Fatalf("delegated run error = %v, want cross-process lock refusal", err)
	}
	if got := lockCalls.Load(); got != 1 {
		t.Fatalf("cross-process lock attempts = %d, want 1", got)
	}
	if got := executions.Load(); got != 0 {
		t.Fatalf("Terrarium executions = %d, want 0 when process exclusion is unavailable", got)
	}
	unlock, err := LockWorkspacePortable(context.Background(), filepath.Join(delegatedWorkspaceRoot(), "demo", "pollen-one"))
	if err != nil {
		t.Fatalf("in-process lock after process-lock refusal: %v", err)
	}
	unlock()
}

func TestRunStomaDelegatedCancellationReleasesWorkspaceLock(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	repository := newSeedRepo(t)
	head := gitIn(t, repository, "rev-parse", "HEAD")
	workspace := addStomaDelegatedWorkspace(t, repository, "demo", "pollen-one", head)
	originalRun := runStomaCommandFn
	t.Cleanup(func() { runStomaCommandFn = originalRun })
	started := make(chan struct{})
	runStomaCommandFn = func(ctx context.Context, _ StomaExecution, _ []terrarium.FilePayload, _ time.Duration) (StomaResult, error) {
		close(started)
		<-ctx.Done()
		return StomaResult{}, ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		_, err := RunStoma(ctx, StomaExecution{
			Workspace: repository, DelegatedWorkspace: true, Substrate: "demo", Pollen: "pollen-one",
			ExpectedHead: head, Command: []string{"true"},
		})
		runDone <- err
	}()
	<-started
	cancel()
	if err := <-runDone; err != context.Canceled {
		t.Fatalf("canceled Stoma error = %v, want context cancellation", err)
	}
	unlock, err := LockWorkspacePortable(context.Background(), workspace)
	if err != nil {
		t.Fatalf("workspace lock after cancellation: %v", err)
	}
	unlock()
}

func TestStomaBindMountProtectsDelegatedGitMetadata(t *testing.T) {
	workspace := t.TempDir()
	gitMetadata := filepath.Join(workspace, ".git")
	if err := os.WriteFile(gitMetadata, []byte("gitdir: /host/git/worktree\n"), 0o600); err != nil {
		t.Fatalf("write delegated worktree metadata: %v", err)
	}
	mounts, err := stomaBindMounts(StomaExecution{Workspace: workspace, ProtectGitMetadata: true})
	if err != nil {
		t.Fatalf("stomaBindMounts: %v", err)
	}
	app, foundApp := mountByTarget(mounts, "/app")
	metadata, foundMetadata := mountByTarget(mounts, "/app/.git")
	if !foundApp || app.ReadOnly {
		t.Fatalf("workspace mount = %+v, want writable source workspace", app)
	}
	if !foundMetadata || metadata.Source != gitMetadata || !metadata.ReadOnly {
		t.Fatalf("Git metadata mount = %+v, want read-only %s", metadata, gitMetadata)
	}
	if err := os.Remove(gitMetadata); err != nil {
		t.Fatalf("remove Git metadata fixture: %v", err)
	}
	if err := os.Symlink(filepath.Join(workspace, "outside"), gitMetadata); err != nil {
		t.Fatalf("make symlink fixture: %v", err)
	}
	if _, err := stomaBindMounts(StomaExecution{Workspace: workspace, ProtectGitMetadata: true}); err == nil {
		t.Fatal("symlinked Git metadata was accepted for delegated execution")
	}
}

func TestRunStomaRejectsHostTerrariumForDelegatedWorkspace(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, ".git"), []byte("gitdir: /host/git/worktree\n"), 0o600); err != nil {
		t.Fatalf("write delegated worktree metadata: %v", err)
	}
	t.Setenv(terrariumProviderEnvKey, terrarium.ProviderHost)
	originalEnsure := ensureSproutImageFn
	originalProvider := terrariumNewProviderFn
	t.Cleanup(func() {
		ensureSproutImageFn = originalEnsure
		terrariumNewProviderFn = originalProvider
	})
	imageBuilt := false
	providerCreated := false
	ensureSproutImageFn = func(context.Context, string) error {
		imageBuilt = true
		return nil
	}
	terrariumNewProviderFn = func(context.Context, string, ...terrarium.ActivationObserver) (terrarium.TerrariumProvider, error) {
		providerCreated = true
		return &stubProvider{}, nil
	}
	_, err := runStomaCommand(context.Background(), StomaExecution{
		Workspace: workspace, DelegatedWorkspace: true, ProtectGitMetadata: true,
		Pollen: "pollen-one", Substrate: "demo", Command: []string{"true"},
	}, nil, time.Second)
	if err == nil || !strings.Contains(err.Error(), "isolated Terrarium") {
		t.Fatalf("delegated host-provider error = %v, want isolated-provider refusal", err)
	}
	if imageBuilt || providerCreated {
		t.Fatalf("delegated host refusal reached image/provider setup: image=%v provider=%v", imageBuilt, providerCreated)
	}
}

func TestRunStomaDelegatedWorkspaceThroughIsolatedTerrarium(t *testing.T) {
	previousHome := os.Getenv("HOME")
	dockerConfig := os.Getenv("DOCKER_CONFIG")
	if dockerConfig == "" {
		dockerConfig = filepath.Join(previousHome, ".docker")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DOCKER_CONFIG", dockerConfig)
	t.Setenv(terrariumProviderEnvKey, terrarium.ProviderDocker)
	if output, err := exec.Command("docker", "info", "--format", "{{.ServerVersion}}").CombinedOutput(); err != nil {
		t.Skipf("Docker Terrarium integration unavailable: %v (%s)", err, strings.TrimSpace(string(output)))
	}
	repository := newSeedRepo(t)
	head := gitIn(t, repository, "rev-parse", "HEAD")
	pollenOne := addStomaDelegatedWorkspace(t, repository, "demo", "pollen-one", head)
	pollenTwo := addStomaDelegatedWorkspace(t, repository, "demo", "pollen-two", head)
	applyUnlock, err := LockWorkspacePortable(context.Background(), pollenOne)
	if err != nil {
		t.Fatalf("lock delegated workspace for patch application: %v", err)
	}
	patch := []byte("diff --git a/keep.txt b/keep.txt\n--- a/keep.txt\n+++ b/keep.txt\n@@ -1 +1 @@\n-x\n+verified patch\n")
	applyResult, err := RunGitApply(context.Background(), GitApplyExecution{
		Workspace: pollenOne, Substrate: "demo", ExpectedHead: head, Patch: patch,
	})
	applyUnlock()
	if err != nil {
		t.Fatalf("apply patch to delegated workspace: %v", err)
	}
	if len(applyResult.ChangedPaths) != 1 || applyResult.ChangedPaths[0] != "keep.txt" {
		t.Fatalf("git.apply result = %+v, want keep.txt changed", applyResult)
	}
	gitMetadataPath := filepath.Join(pollenOne, ".git")
	gitMetadataBefore, err := os.ReadFile(gitMetadataPath)
	if err != nil {
		t.Fatalf("read Git metadata before execution: %v", err)
	}

	result, err := RunStoma(context.Background(), StomaExecution{
		Workspace: repository, DelegatedWorkspace: true, Substrate: "demo", Pollen: "pollen-one",
		ExpectedHead: head, Command: []string{"/bin/sh", "-c", `test "$(cat keep.txt)" = "verified patch"; printf 'verified\n' > stoma-result.txt; if printf 'corrupt\n' > .git 2>/dev/null; then exit 41; fi; test -z "${GITHUB_TOKEN:-}" && test -z "${AWS_ACCESS_KEY_ID:-}"`},
		Timeout: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("run delegated stoma pass in actual Terrarium: %v", err)
	}
	if result.TimedOut || result.ExitCode != 0 {
		t.Fatalf("actual Terrarium result = %+v, want successful bounded execution", result)
	}
	if got, err := os.ReadFile(filepath.Join(pollenOne, "stoma-result.txt")); err != nil || string(got) != "verified\n" {
		t.Fatalf("delegated workspace result = %q, err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(repository, "stoma-result.txt")); !os.IsNotExist(err) {
		t.Fatalf("canonical Substrate changed during delegated execution: stat error %v", err)
	}
	if _, err := os.Stat(filepath.Join(pollenTwo, "stoma-result.txt")); !os.IsNotExist(err) {
		t.Fatalf("another Pollen workspace changed during delegated execution: stat error %v", err)
	}
	gitMetadataAfter, err := os.ReadFile(gitMetadataPath)
	if err != nil || !bytes.Equal(gitMetadataBefore, gitMetadataAfter) {
		t.Fatalf("delegated Git metadata changed: before=%q after=%q err=%v", gitMetadataBefore, gitMetadataAfter, err)
	}
	status, err := RunGitStatus(context.Background(), GitStatusExecution{Workspace: pollenOne, ConfiguredBranch: "main"})
	if err != nil {
		t.Fatalf("governed Git status projection: %v", err)
	}
	if status.Clean || status.ChangeCount != 2 || status.Untracked != 1 || len(status.Changes) != 2 {
		t.Fatalf("governed Git status = %+v, want the applied patch and Stoma-generated file", status)
	}
	changePaths := map[string]bool{}
	for _, change := range status.Changes {
		changePaths[change.Path] = true
	}
	if !changePaths["keep.txt"] || !changePaths["stoma-result.txt"] {
		t.Fatalf("governed Git status paths = %v, want keep.txt and stoma-result.txt", changePaths)
	}

	failed, err := RunStoma(context.Background(), StomaExecution{
		Workspace: repository, DelegatedWorkspace: true, Substrate: "demo", Pollen: "pollen-one",
		ExpectedHead: head, Command: []string{"/bin/sh", "-c", "printf 'expected failure\\n' >&2; exit 23"},
		Timeout: 10 * time.Second,
	})
	if err != nil || failed.ExitCode != 23 || !strings.Contains(failed.Stderr, "expected failure") {
		t.Fatalf("failed command result = %+v, err=%v, want actionable exit-23 evidence", failed, err)
	}
	timedOut, err := RunStoma(context.Background(), StomaExecution{
		Workspace: repository, DelegatedWorkspace: true, Substrate: "demo", Pollen: "pollen-one",
		ExpectedHead: head, Command: []string{"sleep", "2"}, Timeout: 200 * time.Millisecond,
	})
	if err != nil || !timedOut.TimedOut || timedOut.ExitCode != -1 {
		t.Fatalf("timed-out command result = %+v, err=%v, want bounded timeout evidence", timedOut, err)
	}
	unlock, err := LockWorkspacePortable(context.Background(), pollenOne)
	if err != nil {
		t.Fatalf("workspace lock after Terrarium timeout: %v", err)
	}
	unlock()
}

func TestFetchEgressPayloadsDeniesUngrantedRedirect(t *testing.T) {
	var destHits atomic.Int64
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		destHits.Add(1)
		_, _ = w.Write([]byte("secret"))
	}))
	defer dest.Close()

	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dest.URL+"/artifact", http.StatusFound)
	}))
	defer src.Close()

	_, err := fetchEgressPayloads(context.Background(), NewEgressPolicy([]string{hostOf(t, src.URL)}), []StomaFetch{
		{URL: src.URL + "/start", Path: "artifact.bin"},
	})
	if err == nil || !strings.Contains(err.Error(), "egress denied") {
		t.Fatalf("redirect error = %v, want an egress denial", err)
	}
	if destHits.Load() != 0 {
		t.Fatal("a redirect to an ungranted host was followed")
	}
}

func TestFetchEgressPayloadsAllowsIndependentlyGrantedRedirect(t *testing.T) {
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("redirected"))
	}))
	defer dest.Close()
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dest.URL+"/artifact", http.StatusFound)
	}))
	defer src.Close()

	payloads, err := fetchEgressPayloads(context.Background(), NewEgressPolicy([]string{
		hostOf(t, src.URL),
		hostOf(t, dest.URL),
	}), []StomaFetch{
		{URL: src.URL + "/start", Path: "artifact.bin"},
	})
	if err != nil {
		t.Fatalf("granted redirect fetch: %v", err)
	}
	if len(payloads) != 1 || string(payloads[0].Content) != "redirected" {
		t.Fatalf("payloads = %v, want the independently granted redirect body", payloads)
	}
}

func TestFetchEgressPayloadsEnforcesPerObjectBound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = writeSizedTestResponse(w, int64(stomaFetchResponseLimit+1))
	}))
	defer server.Close()

	_, err := fetchEgressPayloads(context.Background(), NewEgressPolicy([]string{hostOf(t, server.URL)}), []StomaFetch{
		{URL: server.URL + "/big", Path: "big.bin"},
	})
	if err == nil || !strings.Contains(err.Error(), "exceeds the") {
		t.Fatalf("oversize object error = %v, want the per-object bound", err)
	}
}

func TestRunStomaSeedGoPreparationAllowsLargerObject(t *testing.T) {
	objectSize := int64(stomaFetchResponseLimit + 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = writeSizedTestResponse(w, objectSize)
	}))
	defer server.Close()

	originalRun := runStomaCommandFn
	var gotPayloads []terrarium.FilePayload
	runStomaCommandFn = func(_ context.Context, _ StomaExecution, payloads []terrarium.FilePayload, _ time.Duration) (StomaResult, error) {
		gotPayloads = payloads
		return StomaResult{ExitCode: 0}, nil
	}
	defer func() { runStomaCommandFn = originalRun }()

	_, err := RunStoma(context.Background(), StomaExecution{
		Workspace:             t.TempDir(),
		Command:               []string{"go", "test", "."},
		Egress:                []string{hostOf(t, server.URL)},
		PopulateGoModuleCache: true,
		Fetches:               []StomaFetch{{URL: server.URL + "/module.zip", Path: "go-proxy/module.zip"}},
	})
	if err != nil {
		t.Fatalf("Seed Go preparation rejected a %d-byte object within its limit: %v", objectSize, err)
	}
	if len(gotPayloads) != 1 {
		t.Fatalf("payloads = %d, want one Seed Go object", len(gotPayloads))
	}
	if int64(len(gotPayloads[0].Content)) != objectSize {
		t.Fatalf("payload size = %d, want %d", len(gotPayloads[0].Content), objectSize)
	}
}

func TestFetchEgressPayloadsEnforcesAggregateBound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("0123456789"))
	}))
	defer server.Close()
	host := hostOf(t, server.URL)
	policy := NewEgressPolicy([]string{host})
	fetches := []StomaFetch{
		{URL: server.URL + "/a", Path: "a.bin"},
		{URL: server.URL + "/b", Path: "b.bin"},
	}
	if _, err := fetchEgressPayloadsBounded(context.Background(), policy, fetches, stomaFetchResponseLimit, 15); err == nil || !strings.Contains(err.Error(), "aggregate") {
		t.Fatalf("aggregate error = %v, want the aggregate bound", err)
	}
}

func TestStomaFetchBoundsKeepSeedGoLimitScoped(t *testing.T) {
	ordinaryObjectLimit, ordinaryAggregateLimit := stomaFetchBounds(false)
	if ordinaryObjectLimit != stomaFetchResponseLimit || ordinaryAggregateLimit != 0 {
		t.Fatalf("ordinary bounds = %d/%d, want %d/0", ordinaryObjectLimit, ordinaryAggregateLimit, stomaFetchResponseLimit)
	}
	seedGoObjectLimit, seedGoAggregateLimit := stomaFetchBounds(true)
	if seedGoObjectLimit != seedGoModuleObjectLimit {
		t.Fatalf("Seed Go object bound = %d, want configured Seed Go bound %d", seedGoObjectLimit, seedGoModuleObjectLimit)
	}
	if seedGoModuleObjectLimit != 64<<20 {
		t.Fatalf("configured Seed Go object bound = %d, want 64 MiB", seedGoModuleObjectLimit)
	}
	if seedGoAggregateLimit != seedGoModuleAggregateLimit {
		t.Fatalf("Seed Go aggregate bound = %d, want configured aggregate bound %d", seedGoAggregateLimit, seedGoModuleAggregateLimit)
	}
	if seedGoModuleAggregateLimit != 256<<20 {
		t.Fatalf("configured Seed Go aggregate bound = %d, want 256 MiB", seedGoModuleAggregateLimit)
	}
}

func writeSizedTestResponse(w io.Writer, size int64) error {
	chunk := bytes.Repeat([]byte("a"), 32<<10)
	for size > 0 {
		writeSize := int64(len(chunk))
		if size < writeSize {
			writeSize = size
		}
		written, err := w.Write(chunk[:writeSize])
		size -= int64(written)
		if err != nil {
			return err
		}
		if written == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}

func hostOf(t *testing.T, rawURL string) string {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse %q: %v", rawURL, err)
	}
	return parsed.Host
}
