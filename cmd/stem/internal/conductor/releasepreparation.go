package conductor

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
	"github.com/opentendril/opentendril/cmd/stem/internal/eventbus"
)

const releaseAction = "prepare-release"
const releaseSequenceName = "release-preparation"
const releaseOrigin = "github.com/opentendril/opentendril"

var releasePaths = []string{"README.md", "VERSION", "docs/GUIDE-INSTALL-QUICK.md", "docs/GUIDE-INSTALL.md"}

func IsReleaseSequenceName(name string) bool {
	name = filepath.Base(strings.TrimSpace(name))
	return name == releaseSequenceName || name == releaseSequenceName+".yaml" || name == releaseSequenceName+".yml"
}

func isReleaseSequence(seq *Sequence) bool {
	return seq != nil && len(seq.Steps) == 1 && seq.Steps[0].Action == releaseAction
}

// validateReleaseSequence admits only the fixed first-party action, never an
// arbitrary privileged command supplied by a workspace declaration.
func validateReleaseSequence(seq *Sequence, opts SequenceRunOptions) (bool, error) {
	fixed := isReleaseSequence(seq)
	for _, step := range seq.Steps {
		if step.Action != "" && !fixed {
			return false, fmt.Errorf("unsupported fixed Sequence action %q", step.Action)
		}
	}
	if !fixed {
		if seq.Name == releaseSequenceName || opts.Bump != "" || opts.ReleaseSubstrate != "" || opts.Verify != "" {
			return false, fmt.Errorf("release preparation requires the fixed %s Sequence", releaseSequenceName)
		}
		return false, nil
	}
	step := seq.Steps[0]
	if !opts.Manual {
		return false, fmt.Errorf("release preparation requires a synchronous Botanist invocation")
	}
	if seq.Name != releaseSequenceName || seq.System || seq.Branch != "" ||
		seq.ConcurrencyLimit != 1 || seq.OnFailure != sequenceOnFailureHalt || seq.MaxRetries != 0 ||
		step.ID != releaseAction || step.Status != sequenceStatusPending || len(step.DependsOn) != 0 ||
		step.Transcript != "" || len(step.Command) != 0 || step.Parallel || step.SproutCount != 0 ||
		step.Investigation || step.MergeTranscript != "" || step.PhenotypesCount != 1 ||
		step.FitnessTest != "" || step.Selection != nil || step.RequiresReasoning || step.RequiresVision ||
		step.ModelProvider != "" || step.ModelName != "" || step.ModelBaseURL != "" ||
		opts.Provider != "" || opts.Model != "" || opts.BaseURL != "" {
		return false, fmt.Errorf("release preparation must be one fresh deterministic halt-on-failure step")
	}
	if _, err := releaseBump(opts.Bump); err != nil {
		return false, err
	}
	if _, err := releaseVerification(opts.Verify); err != nil {
		return false, err
	}
	if strings.TrimSpace(opts.ReleaseSubstrate) != "" {
		seq.Substrate = strings.TrimSpace(opts.ReleaseSubstrate)
	}
	return true, nil
}

func releaseBump(bump string) (string, error) {
	if bump == "" {
		return "patch", nil
	}
	switch bump {
	case "patch", "minor", "major":
		return bump, nil
	default:
		return "", fmt.Errorf("release bump must be patch, minor or major")
	}
}

func releaseVerification(verify string) (bool, error) {
	switch verify {
	case "":
		return false, nil
	case "full":
		return true, nil
	default:
		return false, fmt.Errorf("release verification mode must be full")
	}
}

var prepareReleaseFn = prepareRelease

// releasePreparationOperations uses the existing Stem Git operations. The
// injected functions also let local fixtures exercise the exact sequence
// without writing to the public repository.
type releasePreparationOperations struct {
	fetch                 func(context.Context, GitFetchExecution) (core.GitFetchResult, error)
	defaultBranch         func(context.Context, ResolvedCredential, string) string
	commit                func(context.Context, GitCommitExecution) (GitCommitResult, error)
	publishAPI            func(context.Context, string, string, string, AppCredential, []apiCommitFileAddition, []apiCommitFileDeletion, string) (string, error)
	verifyGitHubSignature func(context.Context, AppCredential, string, string) error
	push                  func(context.Context, GitPushExecution) (GitPushResult, error)
	pr                    func(context.Context, GitPRExecution) (GitPRResult, error)
}

func prepareRelease(ctx context.Context, substrate string, opts SequenceRunOptions) (core.ReleasePreparationResult, error) {
	config, err := LoadSubstratesConfig("")
	if err != nil {
		return core.ReleasePreparationResult{}, fmt.Errorf("load Substrate configuration: %w", err)
	}
	spec, named := ResolveSubstrate(substrate, config)
	if !named || spec == nil || spec.ReadOnly {
		return core.ReleasePreparationResult{}, fmt.Errorf("release preparation requires a configured writable OpenTendril Substrate (use --substrate)")
	}
	remote, err := parseGitFetchRemote(spec.URL, false)
	if err != nil || remote.identity != releaseOrigin || remote.transport != "https" {
		return core.ReleasePreparationResult{}, fmt.Errorf("release preparation requires the canonical OpenTendril HTTPS origin")
	}
	repository, err := ResolveSubstrateWorkspace(substrate, spec)
	if err != nil {
		return core.ReleasePreparationResult{}, err
	}
	credential, err := ResolveSubstrateCredential(*spec, config)
	if err != nil {
		return core.ReleasePreparationResult{}, err
	}
	switch credential.CommitMode {
	case CommitModeAPI:
		if credential.Method != CredentialApp {
			return core.ReleasePreparationResult{}, fmt.Errorf("release commit mode %q requires a GitHub App", CommitModeAPI)
		}
	case CommitModeLocal, "":
		if len(signingGitConfigArgs(credential.Sign)) == 0 ||
			credential.Identity.Name == "" || credential.Identity.Email == "" {
			return core.ReleasePreparationResult{}, fmt.Errorf("release preparation requires configured local signed commits and identity")
		}
	default:
		return core.ReleasePreparationResult{}, fmt.Errorf("release preparation uses an unsupported commit mode")
	}
	if (credential.Method != CredentialPAT || credential.TokenValue == "") && credential.Method != CredentialApp {
		return core.ReleasePreparationResult{}, fmt.Errorf("release preparation requires a GitHub App or PAT for Draft PR delivery")
	}
	if err := verifyReleaseOrigin(ctx, repository, remote); err != nil {
		return core.ReleasePreparationResult{}, err
	}
	operations := releasePreparationOperations{
		fetch: RunGitFetch, defaultBranch: resolveDefaultBranchFromAPI,
		commit: RunGitCommit, publishAPI: publishAPIFruit,
		verifyGitHubSignature: verifyGitHubCommitSignature,
		push: func(ctx context.Context, input GitPushExecution) (GitPushResult, error) {
			if err := verifyReleaseOrigin(ctx, input.Workspace, remote); err != nil {
				return GitPushResult{}, err
			}
			return RunGitPush(ctx, input)
		},
		pr: func(ctx context.Context, input GitPRExecution) (GitPRResult, error) {
			if err := verifyReleaseOrigin(ctx, input.Workspace, remote); err != nil {
				return GitPRResult{}, err
			}
			return RunGitPullRequest(ctx, input)
		},
	}
	defaultBranch := operations.defaultBranch(ctx, credential, spec.URL)
	if defaultBranch == "" {
		return core.ReleasePreparationResult{}, fmt.Errorf("the remote default branch could not be resolved")
	}
	if err := validateBranchName(defaultBranch); err != nil {
		return core.ReleasePreparationResult{}, fmt.Errorf("the resolved remote default branch is invalid: %w", err)
	}
	if spec.Branch != "" && spec.Branch != defaultBranch {
		return core.ReleasePreparationResult{}, fmt.Errorf("release Substrate branch must match the resolved remote default branch")
	}
	return runReleasePreparation(ctx, substrate, repository, spec.URL, defaultBranch, credential, opts, operations)
}

// Check both local and effective fetch/push URLs before credentials or scripts
// are used, since an origin URL rewrite must not silently retarget a release.
func verifyReleaseOrigin(ctx context.Context, repository string, remote gitFetchRemote) error {
	local, err := readLocalOriginURL(ctx, repository)
	if err != nil {
		return fmt.Errorf("release origin is unavailable")
	}
	urls := []string{local}
	for _, args := range [][]string{{"remote", "get-url", "--all", "origin"}, {"remote", "get-url", "--push", "--all", "origin"}} {
		value, err := runGitCommand(ctx, repository, args...)
		if err != nil {
			return fmt.Errorf("release origin is unavailable")
		}
		urls = append(urls, value)
	}
	for _, value := range urls {
		actual, err := parseGitFetchRemote(value, false)
		if err != nil || actual.transport != "https" || !sameGitFetchIdentity(actual, remote) {
			return fmt.Errorf("release origin does not match the configured OpenTendril HTTPS repository")
		}
	}
	return nil
}

func runReleasePreparation(ctx context.Context, substrate, repository, url, defaultBranch string, credential ResolvedCredential, opts SequenceRunOptions, operations releasePreparationOperations) (result core.ReleasePreparationResult, err error) {
	start := time.Now()
	phase := "validate"
	if opts.Stdout == nil {
		opts.Stdout = io.Discard
	}
	progress := func(state string) {
		fmt.Fprintf(opts.Stdout, "release preparation: %s %s\n", phase, state)
		if opts.EventBus != nil {
			opts.EventBus.Publish(eventbus.Event{
				Type: eventbus.EventSequenceProgress, Source: "conductor", Timestamp: time.Now().UTC(),
				Data: map[string]interface{}{
					"sequence": releaseSequenceName, "phase": phase, "state": state,
					"version": result.Version, "baseCommit": result.BaseCommit, "branch": result.Branch,
					"commit": result.Commit, "prUrl": result.PRURL, "checks": append([]string{}, result.Checks...),
					"elapsedMs": time.Since(start).Milliseconds(), "inferenceCalls": 0,
				},
			})
		}
	}
	next := func(name string) {
		progress("passed")
		phase = name
		progress("started")
	}
	progress("started")
	defer func() {
		result.ElapsedMS = time.Since(start).Milliseconds()
		if err != nil {
			progress("failed")
			// Partial publication evidence must not be lost in transport errors.
			err = fmt.Errorf("release preparation %s failed (version=%s branch=%s commit=%s draftPR=%s elapsed=%dms inferenceCalls=0): %w",
				phase, result.Version, result.Branch, result.Commit, result.PRURL, result.ElapsedMS, err)
		} else {
			progress("passed")
			fmt.Fprintf(opts.Stdout, "Release %s: %s %s; Draft PR %s; elapsed %dms; inference calls 0\n",
				result.Version, result.Branch, result.Commit, result.PRURL, result.ElapsedMS)
		}
	}()
	bump, err := releaseBump(opts.Bump)
	if err != nil {
		return result, err
	}
	fullVerification, err := releaseVerification(opts.Verify)
	if err != nil {
		return result, err
	}
	if err := requireReleaseClean(ctx, repository); err != nil {
		return result, err
	}
	if err := validateBranchName(defaultBranch); err != nil {
		return result, fmt.Errorf("resolved remote default branch is invalid: %w", err)
	}
	if _, err := operations.fetch(ctx, GitFetchExecution{Repository: repository, Substrate: substrate, URL: url, Credential: credential}); err != nil {
		return result, fmt.Errorf("synchronize remote default branch: %w", err)
	}
	remoteBranchRef := "refs/remotes/origin/" + defaultBranch
	base, err := runGitCommand(ctx, repository, "rev-parse", "--verify", remoteBranchRef+"^{commit}")
	if err != nil || !validGitFetchOID(base) {
		return result, fmt.Errorf("remote default branch commit is unavailable")
	}
	result.BaseCommit = base
	next("isolate")
	id, err := newRunWorkspaceID()
	if err != nil {
		return result, err
	}
	workspace, err := CreateRunWorkspaceWithMetadata(ctx, repository, "release-"+id, base, RunWorkspaceMetadata{Substrate: substrate})
	if err != nil {
		return result, err
	}
	result.Branch = workspace.Branch
	defer func() {
		// Only the owned workspace may be removed. Failed dirty work remains
		// available for diagnosis; no remote branch is ever deleted.
		if cleanupErr := workspace.Cleanup(context.WithoutCancel(ctx), credential); cleanupErr != nil {
			fmt.Fprintf(opts.Stdout, "Release workspace retained at %s: %v\n", workspace.Path, cleanupErr)
			if err == nil {
				err = fmt.Errorf("Draft PR delivered but workspace cleanup failed: %w", cleanupErr)
			}
		}
	}()
	if err := requireReleaseClean(ctx, workspace.Path); err != nil {
		return result, err
	}
	// The canonical script and Makefile are from the exact fetched default-branch
	// commit, not the mutable Sequence declaration or the caller's checkout.
	for _, path := range append(append([]string{}, releasePaths...), "scripts/release-version.sh", "Makefile") {
		info, err := os.Lstat(filepath.Join(workspace.Path, path))
		if err != nil || !info.Mode().IsRegular() {
			return result, fmt.Errorf("release path %s is missing or not a regular file", path)
		}
	}
	environment, err := releaseCommandEnvironment(id, fullVerification)
	if err != nil {
		return result, err
	}
	command := func(name string, args ...string) (string, error) {
		return runReleaseCommand(ctx, workspace.Path, environment, name, args...)
	}
	helper := func(args ...string) (string, error) {
		return command("bash", append([]string{"scripts/release-version.sh"}, args...)...)
	}
	next("bump")
	current, err := helper("current")
	if err != nil {
		return result, err
	}
	target, err := helper("next", bump)
	if err != nil {
		return result, err
	}
	result.Version = target
	expected, err := expectedReleaseFiles(ctx, workspace, current, target)
	if err != nil {
		return result, err
	}
	actual, err := helper("bump", bump)
	if err != nil || actual != target {
		return result, fmt.Errorf("canonical release bump did not produce %s: %v", target, err)
	}
	next("verify")
	verify := func() error {
		value, err := helper("check")
		if err != nil || value != target {
			return fmt.Errorf("canonical release-version check failed: %v", err)
		}
		state, err := helper("publication-state", base, defaultBranch)
		if err != nil || !slices.Contains(strings.Split(state, "\n"), "state=first-publication") {
			return fmt.Errorf("release baseline or remote default branch no longer authorizes first publication: %v", err)
		}
		if err := verifyReleaseDiff(ctx, workspace, expected); err != nil {
			return err
		}
		_, err = command("git", "diff", "--check", "HEAD")
		return err
	}
	if err := verify(); err != nil {
		return result, err
	}
	result.ChangedPaths = append([]string{}, releasePaths...)
	result.Checks = append(result.Checks, "release-version check", "publication-state", "exact release diff", "git diff --check")
	if fullVerification {
		fmt.Fprintln(opts.Stdout, "release checks passed; running make check-all")
		// Stream verification output to the Botanist's terminal, retaining only a
		// bounded diagnostic on failure for the structured result.
		if err := runReleaseVerification(ctx, workspace.Path, environment, opts.Stdout); err != nil {
			return result, err
		}
		result.Checks = append(result.Checks, "make check-all")
		// make stem produces this ignored development binary. It belongs solely
		// to the fresh RunWorkspace and is not release Fruit.
		if err := os.Remove(filepath.Join(workspace.Path, "cmd/stem/tendril")); err != nil && !os.IsNotExist(err) {
			return result, fmt.Errorf("remove generated development binary: %w", err)
		}
	} else {
		fmt.Fprintln(opts.Stdout, "release checks passed; full verification skipped (use --verify full)")
	}
	if err := verify(); err != nil {
		return result, err
	}
	// The unique release branch must not already exist remotely.
	if out, err := command("git", "ls-remote", "--heads", "origin", "refs/heads/"+workspace.Branch); err != nil || out != "" {
		return result, fmt.Errorf("release branch is not proven absent on origin: %v", err)
	}
	next("commit")
	if credential.CommitMode == CommitModeAPI {
		// Check the release baseline immediately before GitHub creates the remote
		// branch and its App-signed commit.
		if state, err := helper("publication-state", base, defaultBranch); err != nil || !slices.Contains(strings.Split(state, "\n"), "state=first-publication") {
			return result, fmt.Errorf("release baseline changed before API publication: %v", err)
		}
		if operations.defaultBranch(ctx, credential, url) != defaultBranch {
			return result, fmt.Errorf("remote default branch changed before API publication")
		}
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		additions, deletions, err := apiReleaseFileChanges(expected)
		if err != nil {
			return result, err
		}
		if operations.publishAPI == nil {
			return result, fmt.Errorf("GitHub App release publication is unavailable")
		}
		result.Commit, err = operations.publishAPI(ctx, workspace.Path, workspace.Branch, base, credential.App,
			additions, deletions, "chore(release): prepare "+target)
		if err != nil {
			return result, fmt.Errorf("publish GitHub-signed release commit: %w", err)
		}
		if !validGitFetchOID(result.Commit) {
			return result, fmt.Errorf("GitHub API publication did not return a valid release commit")
		}
		if err := workspace.ReconcilePublishedFruit(ctx, result.Commit); err != nil {
			return result, fmt.Errorf("reconcile published release Fruit: %w", err)
		}
		if err := verifyReleaseCommit(ctx, workspace, result.Commit, expected, credential, url, operations.verifyGitHubSignature); err != nil {
			return result, err
		}
		result.Checks = append(result.Checks, "GitHub-verified commit signature and exact committed release diff")
	} else {
		commit, err := operations.commit(ctx, GitCommitExecution{
			Workspace: workspace.Path, Repository: repository, Substrate: substrate, Message: "chore(release): prepare " + target,
			Paths: append([]string{}, releasePaths...), Credential: credential, ConfiguredBranch: defaultBranch,
		})
		if err != nil {
			return result, err
		}
		result.Commit = commit.CommitHash
		if commit.Status != "committed" || !validGitFetchOID(result.Commit) {
			return result, fmt.Errorf("release commit was not created")
		}
		if err := verifyReleaseCommit(ctx, workspace, result.Commit, expected, credential, url, operations.verifyGitHubSignature); err != nil {
			return result, err
		}
		result.Checks = append(result.Checks, "signed commit and exact committed release diff")
		// Local-signing mode has not published the branch yet. Recheck remote
		// evidence before its separate push operation.
		if state, err := helper("publication-state", base, defaultBranch); err != nil || !slices.Contains(strings.Split(state, "\n"), "state=first-publication") {
			return result, fmt.Errorf("release baseline changed before push: %v", err)
		}
		if operations.defaultBranch(ctx, credential, url) != defaultBranch {
			return result, fmt.Errorf("remote default branch changed before push")
		}
		if out, err := command("git", "ls-remote", "--heads", "origin", "refs/heads/"+workspace.Branch); err != nil || out != "" {
			return result, fmt.Errorf("release branch is not proven absent before push: %v", err)
		}
		next("push")
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		pushed, err := operations.push(ctx, GitPushExecution{Workspace: workspace.Path, Branch: workspace.Branch, Credential: credential, ConfiguredBranch: defaultBranch})
		if err != nil || pushed.Status != "pushed" || pushed.Branch != workspace.Branch {
			return result, fmt.Errorf("release branch push failed: %v", err)
		}
	}
	next("draft-pr")
	if state, err := helper("publication-state", base, defaultBranch); err != nil || !slices.Contains(strings.Split(state, "\n"), "state=first-publication") {
		return result, fmt.Errorf("release baseline changed before Draft PR: %v", err)
	}
	if operations.defaultBranch(ctx, credential, url) != defaultBranch {
		return result, fmt.Errorf("remote default branch changed before Draft PR")
	}
	if out, err := command("git", "ls-remote", "--heads", "origin", "refs/heads/"+workspace.Branch); err != nil || out != result.Commit+"	refs/heads/"+workspace.Branch {
		return result, fmt.Errorf("exact release commit was not confirmed before Draft PR: %v", err)
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	pr, err := operations.pr(ctx, GitPRExecution{
		Workspace: workspace.Path, Head: workspace.Branch, Base: defaultBranch, Draft: true, Credential: credential,
		Title: "chore(release): prepare " + target,
		Body:  fmt.Sprintf("Prepare OpenTendril %s from %s.\n\nVerification: %s.\n\nDeterministic release-preparation Sequence; inference calls: 0. Merge and publication remain Botanist-controlled.", target, base, strings.Join(result.Checks, ", ")),
	})
	if err != nil {
		return result, err
	}
	result.PRURL = pr.URL
	if pr.Status != "created" || !pr.Draft || pr.Number <= 0 || pr.URL == "" || pr.Head != workspace.Branch || pr.Base != defaultBranch {
		return result, fmt.Errorf("a new Draft PR with the exact release head and base was not confirmed")
	}
	return result, nil
}

func requireReleaseClean(ctx context.Context, workspace string) error {
	status, err := runGitCommandRawOutput(ctx, workspace, "status", "--porcelain", "-uall", "-z")
	if err != nil || status != "" {
		return fmt.Errorf("release preparation requires a clean Git workspace: %v", err)
	}
	return nil
}

// expectedReleaseFiles is a content boundary check, not a version authority.
// The canonical helper alone validates/increments versions and pin counts.
func expectedReleaseFiles(ctx context.Context, workspace RunWorkspace, current, target string) (map[string][]byte, error) {
	expected := make(map[string][]byte, len(releasePaths))
	for _, path := range releasePaths {
		original, err := runGitCommandRawOutput(ctx, workspace.Path, "show", workspace.BaseCommit+":"+path)
		if err != nil {
			return nil, err
		}
		if path == "VERSION" {
			expected[path] = []byte(target + "\n")
			continue
		}
		lines := strings.Split(strings.TrimSuffix(original, "\n"), "\n")
		for i, line := range lines {
			if line == "RELEASE=v"+current {
				lines[i] = "RELEASE=v" + target
			}
		}
		expected[path] = []byte(strings.Join(lines, "\n") + "\n")
	}
	return expected, nil
}

func apiReleaseFileChanges(expected map[string][]byte) ([]apiCommitFileAddition, []apiCommitFileDeletion, error) {
	if len(expected) != len(releasePaths) {
		return nil, nil, fmt.Errorf("release API publication requires the exact canonical release paths")
	}
	additions := make([]apiCommitFileAddition, 0, len(releasePaths))
	for _, path := range releasePaths {
		contents, ok := expected[path]
		if !ok {
			return nil, nil, fmt.Errorf("release API publication is missing %s", path)
		}
		additions = append(additions, apiCommitFileAddition{
			Path: path, Contents: base64.StdEncoding.EncodeToString(contents),
		})
	}
	return additions, []apiCommitFileDeletion{}, nil
}

func verifyReleaseDiff(ctx context.Context, workspace RunWorkspace, expected map[string][]byte) error {
	head, err := runGitCommand(ctx, workspace.Path, "rev-parse", "HEAD")
	if err != nil || head != workspace.BaseCommit {
		return fmt.Errorf("release workspace HEAD changed")
	}
	branch, err := runGitCommand(ctx, workspace.Path, "branch", "--show-current")
	if err != nil || branch != workspace.Branch {
		return fmt.Errorf("release workspace branch changed")
	}
	// Only four unstaged modifications, no staged changes, additions, renames,
	// untracked files, deletes, mode changes or other content drift.
	status, err := runGitCommandRawOutput(ctx, workspace.Path, "status", "--porcelain", "-uall", "-z")
	if err != nil {
		return err
	}
	want := make([]string, 0, len(releasePaths))
	for _, path := range releasePaths {
		want = append(want, " M "+path)
	}
	got := strings.Split(strings.TrimSuffix(status, "\x00"), "\x00")
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		return fmt.Errorf("unexpected release workspace changes; expected only canonical release paths")
	}
	summary, err := runGitCommand(ctx, workspace.Path, "diff", "--summary", "HEAD")
	if err != nil || summary != "" {
		return fmt.Errorf("release path types or modes changed")
	}
	for path, content := range expected {
		info, err := os.Lstat(filepath.Join(workspace.Path, path))
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("release path %s is not a regular file", path)
		}
		actual, err := os.ReadFile(filepath.Join(workspace.Path, path))
		if err != nil || !bytes.Equal(actual, content) {
			return fmt.Errorf("release path %s contains unexpected content", path)
		}
	}
	return nil
}

func verifyReleaseCommit(ctx context.Context, workspace RunWorkspace, commit string, expected map[string][]byte, credential ResolvedCredential, originURL string, verifyGitHubSignature func(context.Context, AppCredential, string, string) error) error {
	head, err := runGitCommand(ctx, workspace.Path, "rev-parse", "HEAD")
	if err != nil || head != commit {
		return fmt.Errorf("release commit is not the workspace HEAD")
	}
	branch, err := runGitCommand(ctx, workspace.Path, "branch", "--show-current")
	if err != nil || branch != workspace.Branch {
		return fmt.Errorf("release commit is not on the owned release branch")
	}
	parent, err := runGitCommand(ctx, workspace.Path, "rev-list", "--parents", "-n", "1", commit)
	if err != nil || parent != commit+" "+workspace.BaseCommit {
		return fmt.Errorf("release commit is not a single child of the bound main commit")
	}
	diff, err := runGitCommandRawOutput(ctx, workspace.Path, "diff", "--name-only", "-z", workspace.BaseCommit, commit)
	if err != nil {
		return err
	}
	paths := strings.Split(strings.TrimSuffix(diff, "\x00"), "\x00")
	slices.Sort(paths)
	want := append([]string{}, releasePaths...)
	slices.Sort(want)
	if !slices.Equal(paths, want) {
		return fmt.Errorf("committed release paths differ from verified release paths")
	}
	summary, err := runGitCommand(ctx, workspace.Path, "diff", "--summary", workspace.BaseCommit, commit)
	if err != nil || summary != "" {
		return fmt.Errorf("committed release path types or modes changed")
	}
	for path, content := range expected {
		actual, err := runGitCommandRawOutput(ctx, workspace.Path, "show", commit+":"+path)
		if err != nil || !bytes.Equal([]byte(actual), content) {
			return fmt.Errorf("committed release content differs at %s", path)
		}
	}
	if credential.CommitMode == CommitModeAPI {
		if verifyGitHubSignature == nil {
			return fmt.Errorf("GitHub commit signature verification is unavailable")
		}
		if err := verifyGitHubSignature(ctx, credential.App, originURL, commit); err != nil {
			return fmt.Errorf("release commit GitHub signature could not be verified: %w", err)
		}
	} else if _, err := runGitCommand(ctx, workspace.Path, append(signingGitConfigArgs(credential.Sign), "verify-commit", commit)...); err != nil {
		return fmt.Errorf("release commit signature could not be verified: %w", err)
	}
	return requireReleaseClean(ctx, workspace.Path)
}

// No Git credential or LLM provider secret is inherited by the first-party
// release commands. Keep only execution/toolchain settings and prohibit
// interactive Git authentication; the Stem mediates authenticated operations.
func releaseCommandEnvironment(id string, fullVerification bool) ([]string, error) {
	env := fetchLocalEnv()
	for _, key := range []string{"TMPDIR", "GOPATH", "GOCACHE", "GOMODCACHE", "XDG_RUNTIME_DIR", "SSL_CERT_FILE", "SSL_CERT_DIR", "GIT_SSL_CAINFO", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "no_proxy"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	if host := os.Getenv("DOCKER_HOST"); fullVerification && host != "" {
		if !strings.HasPrefix(host, "unix://") {
			return nil, fmt.Errorf("release verification requires a local Docker socket")
		}
		env = append(env, "DOCKER_HOST="+host)
	}
	return append(env, "COMPOSE_PROJECT_NAME=opentendril-release-"+id, "GIT_CONFIG_COUNT=2",
		"GIT_CONFIG_KEY_0=credential.helper", "GIT_CONFIG_VALUE_0=",
		"GIT_CONFIG_KEY_1=core.hooksPath", "GIT_CONFIG_VALUE_1=/dev/null"), nil
}

func runReleaseCommand(ctx context.Context, workspace string, env []string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = workspace, env
	cmd.WaitDelay = 5 * time.Second
	output := &boundedFetchOutput{limit: 64 * 1024}
	cmd.Stdout, cmd.Stderr = output, output
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, output.String())
	}
	if output.full {
		return "", fmt.Errorf("%s output exceeded the bounded diagnostic limit", name)
	}
	return strings.TrimSpace(output.String()), nil
}

func runReleaseVerification(ctx context.Context, workspace string, env []string, stdout io.Writer) error {
	cmd := exec.CommandContext(ctx, "make", "check-all")
	cmd.Dir, cmd.Env = workspace, env
	cmd.WaitDelay = 5 * time.Second
	output := &boundedFetchOutput{limit: 64 * 1024}
	writer := io.MultiWriter(stdout, output)
	cmd.Stdout, cmd.Stderr = writer, writer
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("make check-all failed: %w: %s", err, output.String())
	}
	return nil
}
