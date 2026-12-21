package conductor

import (
	"context"
	"errors"
	"os"
	"os/exec"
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
	CommitMode        string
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
	if repository == "" || substrate == "" {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureSubstrateUnavailable)
	}
	if workspace == "" {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureWorkspaceUnavailable)
	}
	if pollen == "" {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureAuthorizationDenied)
	}
	if branch == "" || branch != strings.TrimSpace(branch) || strings.ContainsAny(branch, "\x00\r\n") || branch == "HEAD" || strings.HasPrefix(branch, "-") || strings.HasPrefix(branch, "refs/") || strings.Contains(branch, "@{") {
		return core.GitContinueResult{}, errors.New("git.continue requires an exact branch name")
	}
	if _, err := os.Stat(workspace); err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureWorkspaceUnavailable)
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
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureWorkspaceUnverified)
	}
	if !report.WorkspaceVerified || !report.BranchOwned || !report.CleanKnown {
		return core.DecideGitContinue(gitContinueEvidence(execution, report, "", false)).Result, nil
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
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureWorkspaceUnverified)
	}
	if !report.WorkspaceVerified || !report.BranchOwned || !report.CleanKnown {
		return core.DecideGitContinue(gitContinueEvidence(execution, report, "", false)).Result, nil
	}
	defaultBranch := ResolveDefaultBranch(ctx, repository, execution.ConfiguredBranch, credential)
	evidence := gitContinueEvidence(execution, report, defaultBranch.Branch, defaultBranch.Branch != "")
	decision := core.DecideGitContinue(evidence)
	if !decision.NeedEvidence {
		return decision.Result, nil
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

	// Re-read origin identity under the shared repository guard, before
	// credential-backed remote evidence acquisition.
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
		evidence = gitContinueEvidence(execution, report, defaultBranch.Branch, defaultBranch.Branch != "")
		evidence.RemoteState = core.GitContinueRemoteFailed
		return core.DecideGitContinue(evidence).Result, nil
	}
	if err := initializeGitFetchStage(ctx, root, stageDir, env, objectFormat); err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureGit)
	}

	remoteHead, err := verifyGitContinueRemoteTip(ctx, root, env.local, configuredRemote, branch)
	if err != nil {
		evidence = gitContinueEvidence(execution, report, defaultBranch.Branch, defaultBranch.Branch != "")
		if errors.Is(err, errGitContinueRemoteBranchAbsent) {
			evidence.RemoteState = core.GitContinueRemoteAbsent
		} else {
			evidence.RemoteState = core.GitContinueRemoteFailed
		}
		return core.DecideGitContinue(evidence).Result, nil
	}
	refspec := "+" + branchRef + ":" + gitContinueStageRef
	_, err = runGitFetchCommand(ctx, root, env.local,
		"-c", "http.followRedirects=false", "-c", "http.proxy=", "-c", "https.proxy=",
		"--git-dir="+stageDir, "fetch", "--no-write-fetch-head", "--no-tags", "--no-recurse-submodules", "--refmap=", "--", remoteURLFromParsed(configuredRemote), refspec)
	if err != nil {
		evidence = gitContinueEvidence(execution, report, defaultBranch.Branch, defaultBranch.Branch != "")
		evidence.RemoteState = core.GitContinueRemoteFailed
		return core.DecideGitContinue(evidence).Result, nil
	}
	stagedRefs, err := readGitFetchRefs(ctx, root, stageDir, env.local, "refs/opentendril/continue", false)
	if err != nil || len(stagedRefs) != 1 {
		evidence = gitContinueEvidence(execution, report, defaultBranch.Branch, defaultBranch.Branch != "")
		evidence.RemoteState = core.GitContinueRemoteFailed
		return core.DecideGitContinue(evidence).Result, nil
	}
	fetchedHead := strings.TrimSpace(stagedRefs[gitContinueStageRef].oid)
	if !validGitFetchOID(fetchedHead) {
		evidence = gitContinueEvidence(execution, report, defaultBranch.Branch, defaultBranch.Branch != "")
		evidence.RemoteState = core.GitContinueRemoteFailed
		return core.DecideGitContinue(evidence).Result, nil
	}
	if fetchedHead != remoteHead {
		evidence = gitContinueEvidence(execution, report, defaultBranch.Branch, defaultBranch.Branch != "")
		evidence.RemoteState = core.GitContinueRemoteVerified
		evidence.VerifiedRemoteHead = fetchedHead
		evidence.RemoteRevalidation = core.GitContinueRevalidationChanged
		return core.DecideGitContinue(evidence).Result, nil
	}
	objectType, err := runGitFetchCommand(ctx, root, env.local, "--git-dir="+stageDir, "cat-file", "-t", fetchedHead)
	if err != nil || strings.TrimSpace(string(objectType)) != "commit" {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureGit)
	}
	importObjects := hooks.importObjects
	if importObjects == nil {
		importObjects = func(ctx context.Context, root, stageDir, commonDir string, env []string, refs map[string]string) (string, error) {
			return importMissingGitFetchObjects(ctx, root, stageDir, commonDir, env, refs, verifyGitFetchPackKeep)
		}
	}
	keepPath, err := importObjects(ctx, root, stageDir, commonDir, env.local, map[string]string{gitContinueStageRef: fetchedHead})
	if err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureGit)
	}
	if keepPath != "" {
		defer os.Remove(keepPath)
	}
	if _, err := runGitFetchCommand(ctx, root, env.local, "--git-dir="+commonDir, "cat-file", "-e", fetchedHead+"^{commit}"); err != nil {
		return core.GitContinueResult{}, gitContinueError(core.GitContinueFailureGit)
	}

	evidence = gitContinueEvidence(execution, report, defaultBranch.Branch, defaultBranch.Branch != "")
	evidence.RemoteState = core.GitContinueRemoteVerified
	evidence.VerifiedRemoteHead = fetchedHead
	evidence.ResultingHead = previousHead
	if previousHead != fetchedHead {
		remoteIsAncestor, ancestryErr := gitContinueIsAncestor(ctx, workspace, fetchedHead, previousHead)
		if ancestryErr != nil {
			evidence.AncestryKnown = false
			return core.DecideGitContinue(evidence).Result, nil
		}
		localIsAncestor, ancestryErr := gitContinueIsAncestor(ctx, workspace, previousHead, fetchedHead)
		if ancestryErr != nil {
			evidence.AncestryKnown = false
			return core.DecideGitContinue(evidence).Result, nil
		}
		evidence.AncestryKnown = true
		evidence.RemoteIsAncestor = remoteIsAncestor
		evidence.LocalIsAncestor = localIsAncestor
	}
	decision = core.DecideGitContinue(evidence)
	if !decision.NeedEvidence {
		return decision.Result, nil
	}

	// Keep the exclusive workspace and common-ref guards through both exact
	// revalidations and the fast-forward. Core still makes the advancement
	// decision from the revalidated evidence; no decision is cached across the
	// boundary.
	verifyRemoteTip := hooks.verifyRemoteTip
	if verifyRemoteTip == nil {
		verifyRemoteTip = verifyGitContinueRemoteTip
	}
	remoteNow, verifyErr := verifyRemoteTip(ctx, root, env.local, configuredRemote, branch)
	if verifyErr != nil {
		if errors.Is(verifyErr, errGitContinueRemoteBranchAbsent) {
			evidence.RemoteRevalidation = core.GitContinueRevalidationChanged
		} else {
			evidence.RemoteRevalidation = core.GitContinueRevalidationFailed
		}
	} else if remoteNow != fetchedHead {
		evidence.RemoteRevalidation = core.GitContinueRevalidationChanged
	} else {
		evidence.RemoteRevalidation = core.GitContinueRevalidationSame
	}

	rechecked, recheckErr := inspectWorkspace(ctx, target, workspace)
	currentHead := strings.TrimSpace(rechecked.Head)
	if recheckErr != nil || !rechecked.WorkspaceVerified || !rechecked.BranchOwned || !rechecked.CleanKnown || !validGitFetchOID(currentHead) {
		evidence.WorkspaceRevalidation = core.GitContinueWorkspaceRevalidationFailed
		evidence.CleanKnown = false
		evidence.Clean = false
		evidence.ResultingHead = ""
	} else {
		evidence.CleanKnown = rechecked.CleanKnown
		evidence.Clean = rechecked.Clean
		evidence.ResultingHead = currentHead
		evidence.TerminalMerged = rechecked.FruitState == FruitStateMerged
		if rechecked.CurrentBranch != branch || currentHead != previousHead || !rechecked.Clean || evidence.TerminalMerged {
			evidence.WorkspaceRevalidation = core.GitContinueWorkspaceRevalidationChanged
		} else {
			evidence.WorkspaceRevalidation = core.GitContinueWorkspaceRevalidationSame
		}
	}
	decision = core.DecideGitContinue(evidence)
	if !decision.Advance {
		return decision.Result, nil
	}

	_, mergeErr := runGitCommitCommandFn(ctx, workspace, "merge", "--ff-only", "--no-edit", fetchedHead)
	afterBranch, branchErr := runGitCommitCommandFn(ctx, workspace, "branch", "--show-current")
	afterHead, headErr := runGitCommitCommandFn(ctx, workspace, "rev-parse", "--verify", "HEAD")
	afterStatus, statusErr := runGitCommandRawOutput(ctx, workspace, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored=matching", "--ignore-submodules=none")
	actualHead := strings.TrimSpace(afterHead)
	clean := statusErr == nil && len(afterStatus) == 0
	evidence.Advancement = core.GitContinueAdvanceFailed
	evidence.ResultingBranchVerified = branchErr == nil && strings.TrimSpace(afterBranch) == branch
	evidence.ResultingHeadKnown = headErr == nil && validGitFetchOID(actualHead)
	if evidence.ResultingHeadKnown {
		evidence.ResultingHead = actualHead
	} else {
		evidence.ResultingHead = ""
	}
	evidence.ResultingCleanKnown = statusErr == nil
	evidence.ResultingClean = clean
	if evidence.ResultingBranchVerified && evidence.ResultingHeadKnown && actualHead == fetchedHead && evidence.ResultingCleanKnown && clean {
		evidence.Advancement = core.GitContinueAdvanceVerified
	} else if mergeErr != nil && evidence.ResultingBranchVerified && evidence.ResultingHeadKnown && actualHead == previousHead && evidence.ResultingCleanKnown && clean {
		evidence.Advancement = core.GitContinueAdvanceNotApplied
	}
	return core.DecideGitContinue(evidence).Result, nil
}

func gitContinueEvidence(execution GitContinueExecution, report DelegatedWorkspaceReport, defaultBranch string, defaultBranchKnown bool) core.GitContinueEvidence {
	return core.GitContinueEvidence{
		Substrate: strings.TrimSpace(execution.Substrate), Pollen: strings.TrimSpace(execution.Pollen),
		Isolated: true, RequestedBranch: execution.Branch, CurrentBranch: report.CurrentBranch,
		PreviousHead: strings.TrimSpace(report.Head), ResultingHead: strings.TrimSpace(report.Head),
		CommitMode: execution.CommitMode, CleanKnown: report.CleanKnown, Clean: report.Clean,
		WorkspaceAvailable: true, WorkspaceVerified: report.WorkspaceVerified,
		BranchOwned: report.BranchOwned, TerminalMerged: report.FruitState == FruitStateMerged,
		DefaultBranchKnown: defaultBranchKnown, DefaultBranch: defaultBranch,
		RemoteState: core.GitContinueRemotePending,
	}
}

var errGitContinueRemoteBranchAbsent = errors.New("configured remote branch is absent")

func gitContinueIsAncestor(ctx context.Context, workspace, ancestor, descendant string) (bool, error) {
	if ancestor == "" || descendant == "" {
		return false, errors.New("git.continue ancestry evidence is incomplete")
	}
	_, err := runGitCommitCommandFn(ctx, workspace, "merge-base", "--is-ancestor", ancestor, descendant)
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}

func verifyGitContinueRemoteTip(ctx context.Context, root string, env []string, remote gitFetchRemote, branch string) (string, error) {
	output, err := runGitFetchCommand(ctx, root, env,
		"-c", "http.followRedirects=false", "-c", "http.proxy=", "-c", "https.proxy=",
		"ls-remote", "--heads", "--", remoteURLFromParsed(remote), "refs/heads/"+branch)
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(output))
	if len(fields) == 0 {
		return "", errGitContinueRemoteBranchAbsent
	}
	if len(fields) != 2 || fields[1] != "refs/heads/"+branch || !validGitFetchOID(fields[0]) {
		return "", errors.New("remote branch evidence is malformed")
	}
	return fields[0], nil
}

func gitContinueError(category string) error {
	return core.GitContinueError{Category: category}
}
