package conductor

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

const gitContinueStageRef = "refs/opentendril/continue/target"

// GitContinueExecution is the Stem-only continuation request. All repository,
// credential and ownership authority is resolved before it reaches the
// Conductor; the Pollinator supplies only the exact feature branch name.
type GitContinueExecution struct {
	Workspace         string
	Repository        string
	Substrate         string
	Pollen            string
	Branch            string
	ConfiguredBranch  string
	RemoteURL         string
	Credential        ResolvedCredential
	ResolveCredential func() (ResolvedCredential, error)
}

type gitContinueHooks struct {
	allowFileTransport bool
	importObjects      func(context.Context, string, string, string, []string, map[string]string) (string, error)
	verifyRemoteTip    func(context.Context, string, []string, gitFetchRemote, string) (string, error)
	inspectWorkspace   func(context.Context, DelegatedWorkspaceTarget, string) (DelegatedWorkspaceReport, error)
}

// RunGitContinue obtains fresh evidence for exactly one remote branch and
// advances a clean, existing, independently owned workspace only when its HEAD
// is a strict ancestor of that verified tip. No remote-tracking reference is
// written or pruned.
func RunGitContinue(ctx context.Context, execution GitContinueExecution) (core.GitContinueResult, error) {
	return runGitContinueWithHooks(ctx, execution, gitContinueHooks{})
}

func runGitContinueWithHooks(ctx context.Context, execution GitContinueExecution, hooks gitContinueHooks) (core.GitContinueResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	workspace := strings.TrimSpace(execution.Workspace)
	repository := strings.TrimSpace(execution.Repository)
	substrate := strings.TrimSpace(execution.Substrate)
	pollen := strings.TrimSpace(execution.Pollen)
	branch := execution.Branch
	if workspace == "" || repository == "" || substrate == "" || pollen == "" {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureSubstrateUnavailable)
	}
	if branch == "" || branch != strings.TrimSpace(branch) || strings.ContainsAny(branch, "\x00\r\n") || branch == "HEAD" || strings.HasPrefix(branch, "-") || strings.HasPrefix(branch, "refs/") || strings.Contains(branch, "@{") {
		return core.GitContinueResult{}, errors.New("git.continue requires an exact branch name")
	}
	if _, err := os.Stat(workspace); err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureSubstrateUnavailable)
	}
	unlock, err := LockWorkspacePortable(ctx, workspace)
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureWorkspaceUnverified)
	}
	defer unlock()

	target := DelegatedWorkspaceTarget{
		Pollen: pollen, Substrate: substrate, Repository: repository,
		ConfiguredBranch: execution.ConfiguredBranch, Credential: execution.Credential,
	}
	inspectWorkspace := hooks.inspectWorkspace
	if inspectWorkspace == nil {
		inspectWorkspace = inspectDelegatedWorkspaceUnlocked
	}
	report, err := inspectWorkspace(ctx, target, workspace)
	if err != nil || !report.WorkspaceVerified || !report.BranchOwned {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureWorkspaceUnverified)
	}
	if report.CurrentBranch != branch {
		return continueState(execution, report, "", report.Head, "branch-mismatch", "requested-branch-is-not-current-owned-branch", report.CleanKnown && report.Clean), nil
	}
	if !report.CleanKnown {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureWorkspaceUnverified)
	}

	branchRef := "refs/heads/" + branch
	if _, err := runGitCommitCommandFn(ctx, workspace, "check-ref-format", branchRef); err != nil {
		return core.GitContinueResult{}, errors.New("git.continue requires a valid branch name")
	}
	configuredRemote, err := parseGitFetchRemote(execution.RemoteURL, hooks.allowFileTransport)
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureRemoteIdentityMismatch)
	}
	localURL, err := readLocalOriginURL(ctx, repository)
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureRemoteIdentityMismatch)
	}
	localRemote, err := parseGitFetchRemote(localURL, hooks.allowFileTransport)
	if err != nil || !sameGitFetchIdentity(configuredRemote, localRemote) {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureRemoteIdentityMismatch)
	}

	credential := execution.Credential
	if execution.ResolveCredential != nil {
		credential, err = execution.ResolveCredential()
		if err != nil {
			return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureAuthentication)
		}
	}
	target.Credential = credential
	report, err = inspectWorkspace(ctx, target, workspace)
	if err != nil || !report.WorkspaceVerified || !report.BranchOwned || report.CurrentBranch != branch || !report.CleanKnown {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureWorkspaceUnverified)
	}
	if report.FruitState == FruitStateMerged {
		return continueState(execution, report, "", report.Head, "terminal-merged", "branch-tip-is-verified-merged", report.Clean), nil
	}
	defaultBranch := ResolveDefaultBranch(ctx, repository, execution.ConfiguredBranch, credential)
	if defaultBranch.Branch == "" {
		return continueState(execution, report, "", report.Head, "default-branch-unverified", "default-branch-could-not-be-established", report.Clean), nil
	}
	if branch == defaultBranch.Branch {
		return continueState(execution, report, "", report.Head, "default-branch", "default-branch-continuation-is-refused", report.Clean), nil
	}

	previousHead := strings.TrimSpace(report.Head)
	if previousHead == "" || !validGitFetchOID(previousHead) {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureWorkspaceUnverified)
	}
	commonDir, err := resolveGitCommonDir(ctx, repository)
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureSubstrateUnavailable)
	}
	unlockRefs, err := lockCommonGitRemoteRefs(ctx, repository)
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureSubstrateUnavailable)
	}
	defer unlockRefs()

	// The origin identity is re-read while the shared repository guard is held,
	// before any credential is used for transport.
	localURL, err = readLocalOriginURL(ctx, repository)
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureRemoteIdentityMismatch)
	}
	localRemote, err = parseGitFetchRemote(localURL, hooks.allowFileTransport)
	if err != nil || !sameGitFetchIdentity(configuredRemote, localRemote) {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureRemoteIdentityMismatch)
	}
	objectFormat, err := gitFetchStorageObjectFormat(ctx, commonDir, fetchLocalEnv())
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureGit)
	}
	root, err := os.MkdirTemp("", "opentendril-git-continue-")
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureGit)
	}
	defer os.RemoveAll(root)
	if err := os.Chmod(root, 0o700); err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureGit)
	}
	stageDir, env, _, err := prepareGitFetchStage(ctx, root, configuredRemote, credential, hooks.allowFileTransport)
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureRemoteUnavailable)
	}
	if err := initializeGitFetchStage(ctx, root, stageDir, env, objectFormat); err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureGit)
	}
	refspec := "+" + branchRef + ":" + gitContinueStageRef
	_, err = runGitFetchCommand(ctx, root, env.local,
		"-c", "http.followRedirects=false", "-c", "http.proxy=", "-c", "https.proxy=",
		"--git-dir="+stageDir, "fetch", "--no-write-fetch-head", "--no-tags", "--no-recurse-submodules", "--refmap=", "--", remoteURLFromParsed(configuredRemote), refspec)
	if err != nil {
		return core.GitContinueResult{}, classifyGitContinueRemoteError(err)
	}
	stagedRefs, err := readGitFetchRefs(ctx, root, stageDir, env.local, "refs/opentendril/continue", false)
	if err != nil || len(stagedRefs) != 1 {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureRemoteUnavailable)
	}
	remoteHead := strings.TrimSpace(stagedRefs[gitContinueStageRef].oid)
	if !validGitFetchOID(remoteHead) {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureRemoteUnavailable)
	}
	objectType, err := runGitFetchCommand(ctx, root, env.local, "--git-dir="+stageDir, "cat-file", "-t", remoteHead)
	if err != nil || strings.TrimSpace(string(objectType)) != "commit" {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureGit)
	}
	importObjects := hooks.importObjects
	if importObjects == nil {
		importObjects = func(ctx context.Context, root, stageDir, commonDir string, env []string, refs map[string]string) (string, error) {
			return importMissingGitFetchObjects(ctx, root, stageDir, commonDir, env, refs, verifyGitFetchPackKeep)
		}
	}
	keepPath, err := importObjects(ctx, root, stageDir, commonDir, env.local, map[string]string{gitContinueStageRef: remoteHead})
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureGit)
	}
	if keepPath != "" {
		defer os.Remove(keepPath)
	}
	if _, err := runGitFetchCommand(ctx, root, env.local, "--git-dir="+commonDir, "cat-file", "-e", remoteHead+"^{commit}"); err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureGit)
	}

	result := continueState(execution, report, remoteHead, previousHead, "", "", report.CleanKnown && report.Clean)
	if previousHead == remoteHead {
		result.Status = "completed"
		result.Outcome = "current"
		result.ResultingHead = previousHead
		return result, nil
	}
	if isGitAncestor(ctx, workspace, remoteHead, previousHead) {
		result.Status = "completed"
		result.Outcome = "ahead"
		result.Reason = "workspace-head-is-ahead-of-remote"
		result.ResultingHead = previousHead
		return result, nil
	}
	if !isGitAncestor(ctx, workspace, previousHead, remoteHead) {
		result.Status = "completed"
		result.Outcome = "diverged"
		result.Reason = "workspace-and-remote-branch-have-diverged"
		result.ResultingHead = previousHead
		return result, nil
	}
	if !report.CleanKnown || !report.Clean {
		result.Status = "completed"
		result.Outcome = "dirty"
		result.Reason = "workspace-has-staged-unstaged-untracked-or-ignored-content"
		result.ResultingHead = previousHead
		result.Clean = false
		return result, nil
	}

	// Verify the remote branch did not move after acquisition. This is an
	// exact single-ref query and does not alter local or remote-tracking refs.
	verifyRemoteTip := hooks.verifyRemoteTip
	if verifyRemoteTip == nil {
		verifyRemoteTip = verifyGitContinueRemoteTip
	}
	remoteNow, verifyErr := verifyRemoteTip(ctx, root, env.local, configuredRemote, branch)
	if verifyErr != nil || remoteNow != remoteHead {
		result.Status = "refused"
		result.Outcome = "remote-changed"
		result.Reason = "remote-branch-changed-after-evidence-acquisition"
		result.ResultingHead = previousHead
		return result, nil
	}

	// Revalidate workspace identity, ownership, branch, exact HEAD and full
	// cleanliness immediately before changing its checked-out branch.
	rechecked, recheckErr := inspectWorkspace(ctx, target, workspace)
	currentHead := strings.TrimSpace(rechecked.Head)
	if recheckErr != nil || !rechecked.WorkspaceVerified || !rechecked.BranchOwned || rechecked.CurrentBranch != branch || currentHead != previousHead || !rechecked.CleanKnown || !rechecked.Clean {
		result.Status = "refused"
		result.Outcome = "workspace-changed"
		result.Reason = "workspace-identity-branch-head-or-cleanliness-changed"
		result.ResultingHead = currentHead
		result.Clean = rechecked.CleanKnown && rechecked.Clean
		return result, nil
	}
	if rechecked.FruitState == FruitStateMerged {
		result.Status = "refused"
		result.Outcome = "terminal-merged"
		result.Reason = "branch-tip-is-verified-merged"
		result.ResultingHead = currentHead
		return result, nil
	}

	_, mergeErr := runGitCommitCommandFn(ctx, workspace, "merge", "--ff-only", "--no-edit", remoteHead)
	afterBranch, branchErr := runGitCommitCommandFn(ctx, workspace, "branch", "--show-current")
	afterHead, headErr := runGitCommitCommandFn(ctx, workspace, "rev-parse", "--verify", "HEAD")
	afterStatus, statusErr := runGitCommandRawOutput(ctx, workspace, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored=matching", "--ignore-submodules=none")
	actualHead := strings.TrimSpace(afterHead)
	clean := statusErr == nil && len(afterStatus) == 0
	if mergeErr != nil || branchErr != nil || headErr != nil || strings.TrimSpace(afterBranch) != branch || actualHead != remoteHead || !clean {
		result.Status = "uncertain"
		result.Outcome = "advance-unverified"
		result.Reason = "resulting-branch-head-index-or-working-tree-could-not-be-verified"
		result.ResultingHead = actualHead
		result.Clean = clean
		return result, nil
	}
	result.Status = "completed"
	result.Outcome = "advanced"
	result.ResultingHead = actualHead
	result.Clean = true
	result.CommitMode = "none"
	return result, nil
}

func continueState(execution GitContinueExecution, report DelegatedWorkspaceReport, remoteHead, resultingHead, outcome, reason string, clean bool) core.GitContinueResult {
	return core.GitContinueResult{
		Status: "refused", Substrate: strings.TrimSpace(execution.Substrate),
		Pollen: strings.TrimSpace(execution.Pollen), Isolated: true,
		Branch: report.CurrentBranch, PreviousHead: report.Head,
		VerifiedRemoteHead: remoteHead, ResultingHead: resultingHead,
		Clean: clean, CommitMode: "none", Outcome: outcome, Reason: reason,
	}
}

func isGitAncestor(ctx context.Context, workspace, ancestor, descendant string) bool {
	if ancestor == "" || descendant == "" {
		return false
	}
	_, err := runGitCommitCommandFn(ctx, workspace, "merge-base", "--is-ancestor", ancestor, descendant)
	return err == nil
}

func verifyGitContinueRemoteTip(ctx context.Context, root string, env []string, remote gitFetchRemote, branch string) (string, error) {
	output, err := runGitFetchCommand(ctx, root, env,
		"-c", "http.followRedirects=false", "-c", "http.proxy=", "-c", "https.proxy=",
		"ls-remote", "--heads", "--exit-code", "--", remoteURLFromParsed(remote), "refs/heads/"+branch)
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(output))
	if len(fields) != 2 || fields[1] != "refs/heads/"+branch || !validGitFetchOID(fields[0]) {
		return "", errors.New("remote branch evidence is malformed")
	}
	return fields[0], nil
}

func classifyGitContinueRemoteError(err error) error {
	if err == nil {
		return nil
	}
	classified := classifyGitFetchCommand(err)
	var fetchErr core.GitFetchError
	if errors.As(classified, &fetchErr) {
		if fetchErr.Category == core.GitFetchFailureAuthentication {
			return gitContinueError(core.GitContinueFailureAuthentication)
		}
	}
	return gitContinueError(core.GitContinueFailureRemoteUnavailable)
}

func gitContinueError(category string) error {
	return core.GitContinueError{Category: category}
}
