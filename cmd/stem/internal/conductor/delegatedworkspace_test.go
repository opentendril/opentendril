package conductor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newDelegatedWorkspaceLifecycleFixture(t *testing.T) (string, string, DelegatedWorkspace) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	repository := t.TempDir()
	gitIn(t, repository, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repository, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repository, "add", "base.txt")
	gitIn(t, repository, "commit", "-q", "-m", "base")
	gitIn(t, repository, "update-ref", "refs/remotes/origin/main", "HEAD")
	gitIn(t, repository, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	workspace, err := ResolveDelegatedWorkspaceWithDefaultBranch(context.Background(), "demo", repository, "pollen", ResolvedCredential{}, "main")
	if err != nil {
		t.Fatalf("create delegated workspace: %v", err)
	}
	return repository, workspace.Path, workspace
}

func TestInspectDelegatedWorkspaceReportsIndependentOccupancyAndFruitState(t *testing.T) {
	repository, _, workspace := newDelegatedWorkspaceLifecycleFixture(t)
	owned, ok := delegatedOwnedRef(repository, workspace.Branch, "pollen")
	if !ok {
		t.Fatal("workspace branch was not recorded as owned")
	}
	if err := RegisterOwnedRef(OwnedRef{
		Repository: repository, Branch: workspace.Branch, Purpose: PurposeDelegatedWorkspace,
		Pollen: "pollen", Base: owned.Base,
	}); err != nil {
		t.Fatal(err)
	}
	report, err := InspectDelegatedWorkspace(context.Background(), DelegatedWorkspaceTarget{
		Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main",
	})
	if err != nil {
		t.Fatalf("inspect workspace: %v", err)
	}
	if !report.WorkspaceVerified || !report.CleanKnown || !report.Clean || report.CurrentBranch != workspace.Branch {
		t.Fatalf("workspace state = %+v, want verified clean current checkout", report)
	}
	if report.FruitState != FruitStateUnverified {
		t.Fatalf("Fruit state = %q, want unverified without forge credentials", report.FruitState)
	}
	if !report.UniqueWorkKnown || report.UniqueWork || !report.AutoReclaimable {
		t.Fatalf("safe empty workspace state = %+v, want known-empty and reclaimable despite unavailable PR evidence", report)
	}
}

func TestOpenFruitPreventsAutomaticReclamationEvenForEmptyOwnedBranch(t *testing.T) {
	repository, _, workspace := newDelegatedWorkspaceLifecycleFixture(t)
	if _, ok := delegatedOwnedRef(repository, workspace.Branch, "pollen"); !ok {
		t.Fatal("workspace branch was not recorded as owned")
	}
	gitIn(t, repository, "remote", "add", "origin", "https://github.com/owner/repo.git")
	head := gitIn(t, workspace.Path, "rev-parse", "HEAD")
	newFakeForge(t, &fakeForge{
		byCommit: map[string][]map[string]any{
			head: {{"number": 299, "state": "open", "merged_at": nil}},
		},
		byHead: map[string][]map[string]any{},
	})

	report, err := InspectDelegatedWorkspace(context.Background(), DelegatedWorkspaceTarget{
		Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main",
		Credential: lifecycleCredential(t),
	})
	if err != nil {
		t.Fatalf("inspect workspace: %v", err)
	}
	if report.FruitState != FruitStateOpen || report.AutoReclaimable {
		t.Fatalf("open-Fruit workspace = %+v, want independently visible open Fruit and no automatic reclamation", report)
	}
	continued, err := ResolveDelegatedWorkspaceWithDefaultBranch(context.Background(), "demo", repository, "pollen", lifecycleCredential(t), "main")
	if err != nil {
		t.Fatalf("continue open-Fruit workspace: %v", err)
	}
	if continued.Path != workspace.Path || continued.Branch != workspace.Branch {
		t.Fatalf("open-Fruit continuation = %+v, want the same reviewable workspace", continued)
	}
	result, err := AbandonDelegatedWorkspace(context.Background(), DelegatedWorkspaceTarget{
		Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main",
		Credential: lifecycleCredential(t),
	}, true)
	if err != nil {
		t.Fatalf("explicitly abandon open-Fruit workspace: %v", err)
	}
	if !result.WorktreeRemoved || !result.BranchPreserved || result.BranchDeleted {
		t.Fatalf("explicit abandon result = %+v, want only worktree removed and open Fruit branch preserved", result)
	}
	if !branchExists(t, repository, workspace.Branch) {
		t.Fatal("explicit abandonment deleted an open-Fruit branch")
	}
}

func TestStatusBranchFromDefaultRetainsWorkspaceWhenBaseHasDifferentMergedPRHead(t *testing.T) {
	repository, path, initial := newDelegatedWorkspaceLifecycleFixture(t)
	gitIn(t, repository, "remote", "add", "origin", "https://github.com/owner/repo.git")
	base := gitIn(t, repository, "rev-parse", "refs/remotes/origin/main")
	newFakeForge(t, &fakeForge{
		byCommit: map[string][]map[string]any{
			base: {{
				"number": 298, "state": "closed", "merged_at": "2026-10-01T00:00:00Z",
				"head": map[string]any{"sha": "merged-feature-head"},
			}},
		},
		byHead: map[string][]map[string]any{},
	})
	credential := lifecycleCredential(t)

	firstStatus, err := RunGitStatus(context.Background(), GitStatusExecution{Workspace: initial.Path, ConfiguredBranch: "main"})
	if err != nil {
		t.Fatalf("initial git.status: %v", err)
	}
	if firstStatus.Head != base || firstStatus.Branch != initial.Branch || !firstStatus.Clean {
		t.Fatalf("initial status = %+v, want clean delegated workspace based on current main %s", firstStatus, base)
	}

	const branchName = "staging/qualification-default-tip"
	created, err := RunGitBranch(context.Background(), GitBranchExecution{
		Workspace: initial.Path, Repository: repository, Pollen: initial.Pollen,
		Branch: branchName, FromDefault: true, ConfiguredBranch: "main", Credential: credential,
	})
	if err != nil {
		t.Fatalf("git.branch from default: %v", err)
	}
	if created.Status != "created" || created.Branch != branchName {
		t.Fatalf("git.branch result = %+v, want newly created %s", created, branchName)
	}

	continued, err := ResolveDelegatedWorkspaceWithDefaultBranch(context.Background(), "demo", repository, initial.Pollen, credential, "main")
	if err != nil {
		t.Fatalf("resolve workspace for second git.status: %v", err)
	}
	if continued.Path != path || continued.Path != initial.Path || continued.Branch != branchName {
		t.Fatalf("resolved workspace = %+v, want same path %s and newly created branch %s", continued, path, branchName)
	}

	secondStatus, err := RunGitStatus(context.Background(), GitStatusExecution{Workspace: continued.Path, ConfiguredBranch: "main"})
	if err != nil {
		t.Fatalf("second git.status: %v", err)
	}
	if secondStatus.Branch != branchName || secondStatus.Head != base || !secondStatus.Clean {
		t.Fatalf("second status = %+v, want clean %s at the current main tip %s", secondStatus, branchName, base)
	}
	owned, ok := delegatedOwnedRef(repository, branchName, initial.Pollen)
	if !ok || owned.Pending || owned.Base != base || !owned.RetainEmpty {
		t.Fatalf("new branch ownership = %+v, want finalized exact ownership at %s", owned, base)
	}
}

func TestResolveDelegatedWorkspaceReclaimsOnlyCleanEmptyWorkAndUsesFreshDefault(t *testing.T) {
	repository, path, first := newDelegatedWorkspaceLifecycleFixture(t)
	if err := os.WriteFile(filepath.Join(repository, "base.txt"), []byte("new default\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repository, "add", "base.txt")
	gitIn(t, repository, "commit", "-q", "-m", "advance default")
	currentDefault := gitIn(t, repository, "rev-parse", "main")

	second, err := ResolveDelegatedWorkspaceWithDefaultBranch(context.Background(), "demo", repository, "pollen", ResolvedCredential{}, "main")
	if err != nil {
		t.Fatalf("resolve fresh workspace: %v", err)
	}
	if second.Path != path || second.Branch != first.Branch {
		t.Fatalf("workspace = %+v, want same exact target and safely reused owned branch name", second)
	}
	if head := gitIn(t, second.Path, "rev-parse", "HEAD"); head != currentDefault {
		t.Fatalf("fresh HEAD = %s, want resolved current default %s", head, currentDefault)
	}
	owned, ok := delegatedOwnedRef(repository, second.Branch, "pollen")
	if !ok || owned.Base != currentDefault {
		t.Fatalf("fresh branch ownership = %+v, want a new base at %s", owned, currentDefault)
	}
}

func TestDirtyIgnoredWorkspaceContinuesWithoutAutomaticReclamation(t *testing.T) {
	repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
	exclude := gitIn(t, path, "rev-parse", "--git-path", "info/exclude")
	if !filepath.IsAbs(exclude) {
		exclude = filepath.Join(path, exclude)
	}
	if err := os.WriteFile(exclude, []byte("\nignored.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "ignored.txt"), []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, "base.txt"), []byte("advanced\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repository, "add", "base.txt")
	gitIn(t, repository, "commit", "-q", "-m", "advance default")

	report, err := InspectDelegatedWorkspace(context.Background(), DelegatedWorkspaceTarget{
		Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main",
	})
	if err != nil {
		t.Fatalf("inspect dirty workspace: %v", err)
	}
	if !report.CleanKnown || report.Clean || report.AutoReclaimable {
		t.Fatalf("ignored workspace state = %+v, want dirty and retained", report)
	}
	continued, err := ResolveDelegatedWorkspaceWithDefaultBranch(context.Background(), "demo", repository, "pollen", ResolvedCredential{}, "main")
	if err != nil {
		t.Fatalf("continue dirty active workspace: %v", err)
	}
	if continued.Path != path || continued.Branch != workspace.Branch {
		t.Fatalf("dirty workspace continuation = %+v, want same exact workspace and branch", continued)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("dirty retained workspace was removed: %v", err)
	}
	if branch := gitIn(t, path, "branch", "--show-current"); branch != workspace.Branch {
		t.Fatalf("dirty workspace branch changed to %s, want %s", branch, workspace.Branch)
	}
	if contents, err := os.ReadFile(filepath.Join(path, "ignored.txt")); err != nil || string(contents) != "keep me\n" {
		t.Fatalf("ignored work was changed or lost: contents %q, error %v", contents, err)
	}
}

func TestTerminalMergedWorkspaceIsReclaimedOnlyWhenClean(t *testing.T) {
	t.Run("clean merged Fruit is reclaimed", func(t *testing.T) {
		repository, path, _ := newDelegatedWorkspaceLifecycleFixture(t)
		gitIn(t, repository, "remote", "add", "origin", "https://github.com/owner/repo.git")
		if err := os.WriteFile(filepath.Join(path, "work.txt"), []byte("merged work\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gitIn(t, path, "add", "work.txt")
		gitIn(t, path, "commit", "-q", "-m", "merged work")
		mergedHead := gitIn(t, path, "rev-parse", "HEAD")
		newFakeForge(t, &fakeForge{byCommit: map[string][]map[string]any{
			mergedHead: {{"number": 301, "state": "closed", "merged_at": "2026-10-01T00:00:00Z", "head": map[string]any{"sha": mergedHead}}},
		}, byHead: map[string][]map[string]any{}})
		originalFetch := runGitFetchCommandFn
		runGitFetchCommandFn = func(context.Context, string, []string, ...string) (string, error) {
			return "", errors.New("network disabled in test")
		}
		t.Cleanup(func() { runGitFetchCommandFn = originalFetch })

		fresh, err := ResolveDelegatedWorkspaceWithDefaultBranch(context.Background(), "demo", repository, "pollen", lifecycleCredential(t), "main")
		if err != nil {
			t.Fatalf("resolve after merged terminal workspace: %v", err)
		}
		if fresh.Path != path {
			t.Fatalf("fresh workspace = %+v, want same isolated path", fresh)
		}
		currentDefault := gitIn(t, repository, "rev-parse", "main")
		if got := gitIn(t, fresh.Path, "rev-parse", "HEAD"); got != currentDefault || got == mergedHead {
			t.Fatalf("fresh workspace HEAD = %s, want current main", got)
		}
		owned, ok := delegatedOwnedRef(repository, fresh.Branch, "pollen")
		if !ok || owned.Base != currentDefault {
			t.Fatalf("replacement OwnedRef = %+v, want a new lifecycle record based on current main %s", owned, currentDefault)
		}
	})

	t.Run("dirty merged residue blocks normal resolution", func(t *testing.T) {
		repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
		gitIn(t, repository, "remote", "add", "origin", "https://github.com/owner/repo.git")
		if err := os.WriteFile(filepath.Join(path, "work.txt"), []byte("merged work\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gitIn(t, path, "add", "work.txt")
		gitIn(t, path, "commit", "-q", "-m", "merged work")
		mergedHead := gitIn(t, path, "rev-parse", "HEAD")
		newFakeForge(t, &fakeForge{byCommit: map[string][]map[string]any{
			mergedHead: {{"number": 302, "state": "closed", "merged_at": "2026-10-01T00:00:00Z", "head": map[string]any{"sha": mergedHead}}},
		}, byHead: map[string][]map[string]any{}})
		if err := os.WriteFile(filepath.Join(path, "uncommitted.txt"), []byte("preserve until recovery\n"), 0o644); err != nil {
			t.Fatal(err)
		}

		if _, err := ResolveDelegatedWorkspaceWithDefaultBranch(context.Background(), "demo", repository, "pollen", lifecycleCredential(t), "main"); err == nil {
			t.Fatal("dirty terminal merged workspace was reused")
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("dirty terminal workspace was removed: %v", err)
		}
		if branch := gitIn(t, path, "branch", "--show-current"); branch != workspace.Branch {
			t.Fatalf("dirty terminal workspace branch changed to %s, want %s", branch, workspace.Branch)
		}
		if contents, err := os.ReadFile(filepath.Join(path, "uncommitted.txt")); err != nil || string(contents) != "preserve until recovery\n" {
			t.Fatalf("dirty terminal residue changed: contents %q, error %v", contents, err)
		}
	})
}

func TestAbandonPreservesUnownedBranchAndFreshResolutionAvoidsCollision(t *testing.T) {
	repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
	gitIn(t, path, "switch", "-c", "feature/custom")
	for _, mode := range []DelegatedWorkspaceMode{ExistingDelegatedWorkspaceOnly, CreateDelegatedWorkspaceIfMissing} {
		if _, err := ResolveDelegatedWorkspaceWithMode(context.Background(), "demo", repository, "pollen", ResolvedCredential{}, mode); err == nil {
			t.Fatalf("resolver mode %d accepted an unowned branch as this Pollen's workspace", mode)
		}
	}
	if branch := gitIn(t, path, "branch", "--show-current"); branch != "feature/custom" {
		t.Fatalf("refused unowned workspace changed branch to %s", branch)
	}
	result, err := AbandonDelegatedWorkspace(context.Background(), DelegatedWorkspaceTarget{
		Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main",
	}, true)
	if err != nil {
		t.Fatalf("abandon exact workspace: %v", err)
	}
	if !result.WorktreeRemoved || result.BranchDeleted || !result.BranchPreserved {
		t.Fatalf("abandon result = %+v, want worktree removed and unowned branch preserved", result)
	}
	if !branchExists(t, repository, "feature/custom") {
		t.Fatal("abandonment deleted the unowned current branch")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("worktree still exists after abandonment: %v", err)
	}
	if !branchExists(t, repository, workspace.Branch) {
		t.Fatal("abandonment deleted the non-current original branch")
	}

	fresh, err := ResolveDelegatedWorkspaceWithDefaultBranch(context.Background(), "demo", repository, "pollen", ResolvedCredential{}, "main")
	if err != nil {
		t.Fatalf("create next workspace: %v", err)
	}
	if fresh.Branch == workspace.Branch {
		t.Fatalf("fresh branch reused preserved reference %q", fresh.Branch)
	}
	if head := gitIn(t, fresh.Path, "rev-parse", "HEAD"); head != gitIn(t, repository, "rev-parse", "main") {
		t.Fatalf("fresh workspace started at %s, not current default", head)
	}
}

func TestBotanistAbandonRetiresUnprovenPendingReservationAndPreservesBranch(t *testing.T) {
	repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
	pending, ok := delegatedOwnedRef(repository, workspace.Branch, "pollen")
	if !ok {
		t.Fatal("fixture workspace branch was not owned")
	}
	if err := ForgetOwnedRef(repository, workspace.Branch); err != nil {
		t.Fatalf("replace fixture ownership with pending reservation: %v", err)
	}
	pending.Pending = true
	if err := reserveDelegatedOwnedRef(pending); err != nil {
		t.Fatalf("reserve exact pending ownership: %v", err)
	}
	if err := os.WriteFile(filepath.Join(path, "unproven.txt"), []byte("branch state to preserve\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, path, "add", "unproven.txt")
	gitIn(t, path, "commit", "-q", "-m", "advance pending branch")

	result, err := AbandonDelegatedWorkspace(context.Background(), DelegatedWorkspaceTarget{
		Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main",
	}, true)
	if err != nil {
		t.Fatalf("abandon workspace with unproven pending ownership: %v", err)
	}
	if result.Report.CurrentBranch != workspace.Branch || result.Report.BranchOwned ||
		!result.WorktreeRemoved || !result.BranchPreserved || result.BranchDeleted {
		t.Fatalf("recovery outcome = %+v, want exact pending retired and unproven branch preserved", result)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("workspace still exists after abandonment: %v", err)
	}
	if !branchExists(t, repository, workspace.Branch) {
		t.Fatal("unproven branch was deleted while retiring its pending reservation")
	}
	for _, ref := range OwnedRefsFor(repository) {
		if ref.Branch == workspace.Branch && ref.Pending {
			t.Fatalf("unproven pending reservation survived Botanist recovery: %+v", ref)
		}
	}
}

func TestBotanistAbandonRetiresPendingWhenWorkspaceEvidenceIsUnavailable(t *testing.T) {
	repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
	pending, ok := delegatedOwnedRef(repository, workspace.Branch, "pollen")
	if !ok {
		t.Fatal("fixture workspace branch was not owned")
	}
	if err := ForgetOwnedRef(repository, workspace.Branch); err != nil {
		t.Fatalf("replace fixture ownership with pending reservation: %v", err)
	}
	pending.Pending = true
	if err := reserveDelegatedOwnedRef(pending); err != nil {
		t.Fatalf("reserve exact pending ownership: %v", err)
	}
	gitIn(t, repository, "worktree", "remove", "--force", path)

	_, err := AbandonDelegatedWorkspace(context.Background(), DelegatedWorkspaceTarget{
		Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main",
	}, true)
	if err == nil {
		t.Fatal("abandonment succeeded without exact workspace evidence")
	}
	if branch := branchExists(t, repository, workspace.Branch); !branch {
		t.Fatal("unproven branch was changed while retiring its pending reservation")
	}
	for _, ref := range OwnedRefsFor(repository) {
		if ref.Branch == workspace.Branch && ref.Pending {
			t.Fatalf("pending reservation survived recovery without workspace evidence: %+v", ref)
		}
	}
}

func TestAbandonRequiresExactTargetAndConfirmation(t *testing.T) {
	repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
	target := DelegatedWorkspaceTarget{Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main"}
	if _, err := AbandonDelegatedWorkspace(context.Background(), target, false); err == nil {
		t.Fatal("abandonment without confirmation succeeded")
	}
	wrong := target
	wrong.Pollen = "other"
	if _, err := AbandonDelegatedWorkspace(context.Background(), wrong, true); err == nil {
		t.Fatal("abandonment against a different Pollen succeeded")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("refused abandonment changed the workspace: %v", err)
	}
	if !branchExists(t, repository, workspace.Branch) {
		t.Fatal("refused abandonment deleted its branch")
	}
}

func TestSafeReclamationFailsClosedBeforeRemovalWithoutResolvedDefault(t *testing.T) {
	repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
	gitIn(t, repository, "symbolic-ref", "--delete", "refs/remotes/origin/HEAD")
	if _, err := ResolveDelegatedWorkspace(context.Background(), "demo", repository, "pollen", ResolvedCredential{}); err == nil {
		t.Fatal("workspace resolution succeeded without an established default")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("workspace was removed before default resolution failed: %v", err)
	}
	if !branchExists(t, repository, workspace.Branch) {
		t.Fatal("branch was deleted before default resolution failed")
	}
}

func TestEnumerateDelegatedWorkspacesDoesNotCreateTheRoot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	reports, err := EnumerateDelegatedWorkspaces(context.Background(), nil)
	if err != nil {
		t.Fatalf("enumerate absent root: %v", err)
	}
	if len(reports) != 0 {
		t.Fatalf("reports = %+v, want none", reports)
	}
	if _, err := os.Stat(filepath.Join(home, ".tendril", "workspaces")); !os.IsNotExist(err) {
		t.Fatalf("enumeration created the workspace root: %v", err)
	}
}

func TestEnumerateDelegatedWorkspacesReadsExistingWorkspaceWithoutChangingIt(t *testing.T) {
	repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
	beforeRefs, err := os.ReadFile(ownedRefsPath())
	if err != nil {
		t.Fatalf("read owned refs: %v", err)
	}
	beforeEntries := delegatedWorkspaceEntries(t)
	reports, err := EnumerateDelegatedWorkspaces(context.Background(), []DelegatedWorkspaceSource{{
		Name: "demo", Repository: repository, ConfiguredBranch: "main",
	}})
	if err != nil {
		t.Fatalf("enumerate: %v", err)
	}
	inspected, err := InspectDelegatedWorkspace(context.Background(), DelegatedWorkspaceTarget{
		Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main",
	})
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if len(reports) != 1 || reports[0] != inspected {
		t.Fatalf("enumerated = %+v, inspect = %+v", reports, inspected)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("enumeration removed the workspace: %v", err)
	}
	if !branchExists(t, repository, workspace.Branch) {
		t.Fatal("enumeration deleted the workspace branch")
	}
	afterRefs, err := os.ReadFile(ownedRefsPath())
	if err != nil {
		t.Fatalf("reread owned refs: %v", err)
	}
	if string(afterRefs) != string(beforeRefs) {
		t.Fatalf("enumeration changed owned refs\nbefore %s\nafter %s", beforeRefs, afterRefs)
	}
	afterEntries := delegatedWorkspaceEntries(t)
	if len(afterEntries) != len(beforeEntries) {
		t.Fatalf("workspace entries before %v after %v", beforeEntries, afterEntries)
	}
}

func TestEnumerateDelegatedWorkspacesKeepsUnverifiedDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".tendril", "workspaces", "stranger", "pollen")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	reports, err := EnumerateDelegatedWorkspaces(context.Background(), nil)
	if err != nil {
		t.Fatalf("enumerate: %v", err)
	}
	if len(reports) != 1 || reports[0].WorkspaceVerified || reports[0].AutoReclaimable || reports[0].Substrate != "stranger" || reports[0].Pollen != "pollen" {
		t.Fatalf("report = %+v, want one unverified retained directory", reports)
	}
	if !strings.Contains(reports[0].Reason, "not an exact configured Substrate") || !strings.Contains(reports[0].Reason, "retained") {
		t.Fatalf("reason = %q", reports[0].Reason)
	}
	if _, err := os.Stat(filepath.Join(path, ".git")); !os.IsNotExist(err) {
		t.Fatalf("enumeration created Git metadata: %v", err)
	}
}

func TestEnumerateDelegatedWorkspacesReportsUnreadableRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read a mode 000 directory")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := filepath.Join(home, ".tendril", "workspaces")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o700) })
	reports, err := EnumerateDelegatedWorkspaces(context.Background(), nil)
	if err == nil {
		t.Fatalf("unreadable root returned reports %+v", reports)
	}
	if !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("error = %v, want unavailable root", err)
	}
}

func TestEnumerateDelegatedWorkspacesDoesNotFollowSymlink(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := filepath.Join(home, ".tendril", "workspaces")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	reports, err := EnumerateDelegatedWorkspaces(context.Background(), nil)
	if err != nil {
		t.Fatalf("enumerate: %v", err)
	}
	if len(reports) != 1 || reports[0].WorkspaceVerified || !strings.Contains(reports[0].Reason, "symlink") {
		t.Fatalf("report = %+v, want one symlink refusal", reports)
	}
}

func delegatedWorkspaceEntries(t *testing.T) []string {
	t.Helper()
	root := filepath.Join(os.Getenv("HOME"), ".tendril", "workspaces")
	var names []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != root {
			names = append(names, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk workspaces: %v", err)
	}
	return names
}

func TestAbandonDelegatedWorkspaceCleanSafetyAndFruitPreservation(t *testing.T) {
	t.Run("refuses dirty workspace without mutating pending ownership", func(t *testing.T) {
		repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
		target := DelegatedWorkspaceTarget{Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main"}
		pending, ok := delegatedOwnedRef(repository, workspace.Branch, "pollen")
		if !ok {
			t.Fatal("missing owned ref")
		}
		if err := ForgetOwnedRef(repository, workspace.Branch); err != nil {
			t.Fatal(err)
		}
		pending.Pending = true
		if err := reserveDelegatedOwnedRef(pending); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "dirty.txt"), []byte("keep\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		report, err := InspectDelegatedWorkspace(context.Background(), target)
		if err != nil {
			t.Fatalf("inspect dirty: %v", err)
		}
		if _, err := AbandonDelegatedWorkspaceClean(context.Background(), target, report, true); !errors.Is(err, ErrWorkspaceDirty) {
			t.Fatalf("clean abandon dirty = %v, want ErrWorkspaceDirty", err)
		}
		if _, err := os.Stat(filepath.Join(path, "dirty.txt")); err != nil {
			t.Fatalf("dirty file lost: %v", err)
		}
		stillPending := false
		for _, ref := range OwnedRefsFor(repository) {
			if ref.Branch == workspace.Branch && ref.Pending {
				stillPending = true
			}
		}
		if !stillPending {
			t.Fatal("refused clean abandonment mutated pending ownership")
		}
	})

	t.Run("rejects stale evidence and preserves worktree and branch", func(t *testing.T) {
		repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
		target := DelegatedWorkspaceTarget{Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main"}
		report, err := InspectDelegatedWorkspace(context.Background(), target)
		if err != nil {
			t.Fatalf("inspect: %v", err)
		}
		if err := os.WriteFile(filepath.Join(path, "late.txt"), []byte("changed\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := AbandonDelegatedWorkspaceClean(context.Background(), target, report, true); !errors.Is(err, ErrWorkspaceEvidenceChanged) {
			t.Fatalf("stale clean abandon = %v, want ErrWorkspaceEvidenceChanged", err)
		}
		if _, err := os.Stat(filepath.Join(path, "late.txt")); err != nil {
			t.Fatalf("late file lost: %v", err)
		}
		if !branchExists(t, repository, workspace.Branch) {
			t.Fatal("branch deleted on stale refusal")
		}
	})

	t.Run("removes clean workspace and preserves committed Fruit branch", func(t *testing.T) {
		repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
		if err := os.WriteFile(filepath.Join(path, "fruit.txt"), []byte("review me\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gitIn(t, path, "add", "fruit.txt")
		gitIn(t, path, "commit", "-q", "-m", "committed fruit")
		target := DelegatedWorkspaceTarget{Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main"}
		report, err := InspectDelegatedWorkspace(context.Background(), target)
		if err != nil {
			t.Fatalf("inspect clean fruit: %v", err)
		}
		result, err := AbandonDelegatedWorkspaceClean(context.Background(), target, report, true)
		if err != nil {
			t.Fatalf("abandon clean fruit: %v", err)
		}
		if !result.WorktreeRemoved || result.BranchDeleted || !result.BranchPreserved {
			t.Fatalf("result = %+v, want worktree removed and Fruit branch preserved", result)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("worktree remained: %v", err)
		}
		if content := gitIn(t, repository, "show", "refs/heads/"+workspace.Branch+":fruit.txt"); content != "review me" {
			t.Fatalf("preserved Fruit = %q, want review me", content)
		}
	})

	t.Run("refuses unverified workspace without retiring pending ownership", func(t *testing.T) {
		repository, path, workspace := newDelegatedWorkspaceLifecycleFixture(t)
		pending, ok := delegatedOwnedRef(repository, workspace.Branch, "pollen")
		if !ok {
			t.Fatal("missing owned ref")
		}
		if err := ForgetOwnedRef(repository, workspace.Branch); err != nil {
			t.Fatal(err)
		}
		pending.Pending = true
		if err := reserveDelegatedOwnedRef(pending); err != nil {
			t.Fatal(err)
		}
		gitIn(t, repository, "worktree", "remove", "--force", path)
		target := DelegatedWorkspaceTarget{Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main"}
		if _, err := AbandonDelegatedWorkspaceClean(context.Background(), target, DelegatedWorkspaceReport{Pollen: "pollen", Substrate: "demo"}, true); !errors.Is(err, ErrWorkspaceUnverified) {
			t.Fatalf("unverified clean abandon = %v, want ErrWorkspaceUnverified", err)
		}
		stillPending := false
		for _, ref := range OwnedRefsFor(repository) {
			if ref.Branch == workspace.Branch && ref.Pending {
				stillPending = true
			}
		}
		if !stillPending {
			t.Fatal("unverified clean abandonment retired pending ownership")
		}
	})

	t.Run("respects workspace lifecycle lock", func(t *testing.T) {
		repository, path, _ := newDelegatedWorkspaceLifecycleFixture(t)
		target := DelegatedWorkspaceTarget{Pollen: "pollen", Substrate: "demo", Repository: repository, ConfiguredBranch: "main"}
		report, err := InspectDelegatedWorkspace(context.Background(), target)
		if err != nil {
			t.Fatalf("inspect: %v", err)
		}
		orig := lockWorkspaceAcrossProcessesFn
		lockWorkspaceAcrossProcessesFn = func(ctx context.Context, _ string) (func(), error) {
			return nil, context.Canceled
		}
		t.Cleanup(func() { lockWorkspaceAcrossProcessesFn = orig })
		if _, err := AbandonDelegatedWorkspaceClean(context.Background(), target, report, true); !errors.Is(err, context.Canceled) {
			t.Fatalf("abandon under failed/canceled lock = %v, want context.Canceled", err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("workspace removed while lock unavailable: %v", err)
		}
	})
}
