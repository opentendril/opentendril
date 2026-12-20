package conductor

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

func TestReleaseSequenceFreshAndNoInference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "release-preparation.yaml")
	declaration := []byte("name: release-preparation\nsubstrate: core\nconcurrencyLimit: 1\nonFailure: halt\nmaxRetries: 0\nsteps:\n  - id: prepare-release\n    action: prepare-release\n")
	if err := os.WriteFile(path, declaration, 0o600); err != nil {
		t.Fatal(err)
	}
	original := prepareReleaseFn
	t.Cleanup(func() { prepareReleaseFn = original })
	calls := 0
	prepareReleaseFn = func(_ context.Context, alias string, opts SequenceRunOptions) (core.ReleasePreparationResult, error) {
		calls++
		if alias != "self" || !opts.Manual {
			t.Errorf("unexpected execution: %s %+v", alias, opts)
		}
		bump, err := releaseBump(opts.Bump)
		if err != nil {
			return core.ReleasePreparationResult{}, err
		}
		return core.ReleasePreparationResult{Version: bump, Branch: "release-fixture", PRURL: "https://example.test/pull/1"}, nil
	}
	// The generic runner must never run an LLM step, even on failure.
	opts := SequenceRunOptions{Manual: true, ReleaseSubstrate: "self", Stdout: io.Discard, Stderr: io.Discard,
		StepRunner: func(context.Context, *Sequence, *SequenceStep, string) (string, error) {
			t.Error("generic runner must not execute a fixed release action")
			return "", errors.New("unexpected runner")
		}}
	for _, bump := range []string{"", "minor", "major"} {
		opts.Bump = bump
		result, err := RunSequence(context.Background(), path, opts)
		want, _ := releaseBump(bump)
		if err != nil || result.Release == nil || result.Release.Version != want || result.Steps[0].Status != sequenceStatusComplete {
			t.Fatalf("run result = %+v, error = %v", result, err)
		}
		actual, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(actual, declaration) {
			t.Fatal("release declaration was mutated")
		}
	}
	if calls != 3 {
		t.Fatalf("calls = %d", calls)
	}
	opts.Manual = false
	if _, err := RunSequence(context.Background(), path, opts); err == nil {
		t.Fatal("scheduled or detached release was not refused")
	}
	opts.Manual = true
	opts.Bump = "invalid"
	if _, err := RunSequence(context.Background(), path, opts); err == nil {
		t.Fatal("invalid bump was not refused")
	}
	opts.Bump = ""
	opts.Verify = "all"
	if _, err := RunSequence(context.Background(), path, opts); err == nil {
		t.Fatal("invalid release verification mode was not refused")
	}
	opts.Verify = ""
	prepareReleaseFn = func(context.Context, string, SequenceRunOptions) (core.ReleasePreparationResult, error) {
		return core.ReleasePreparationResult{Version: "0.5.5"}, errors.New("verification failed")
	}
	result, err := RunSequence(context.Background(), path, opts)
	if err == nil || result.Release == nil || len(result.Steps) != 1 || result.Steps[0].Status != sequenceStatusFailed {
		t.Fatalf("failure did not halt: %+v, %v", result, err)
	}
	actual, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(actual, declaration) {
		t.Fatal("failure mutated release declaration")
	}
}

func TestReleaseSequenceRejectsMixedActions(t *testing.T) {
	for _, step := range []string{
		"    command: [bash, -c, echo]\n",
		"    transcript: use reasoning\n",
		"    status: complete\n",
		"  - id: extra\n    transcript: another action\n",
	} {
		path := filepath.Join(t.TempDir(), "release-preparation.yaml")
		if err := os.WriteFile(path, []byte("name: release-preparation\nsubstrate: core\nsteps:\n  - id: prepare-release\n    action: prepare-release\n"+step), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := RunSequence(context.Background(), path, SequenceRunOptions{Manual: true}); err == nil {
			t.Fatalf("accepted mixed action: %s", step)
		}
	}
}

func TestReleasePreparationRealBumpAndSignedDelivery(t *testing.T) {
	ctx := context.Background()
	repo, origin, credential := releaseFixture(t, "check-all:\n\t@test -z \"$$RELEASE_TEST_SECRET\"\n")
	t.Setenv("RELEASE_TEST_SECRET", "must-not-reach-verification")
	operations, calls := fixtureReleaseOperations(t, origin)
	var output bytes.Buffer
	for _, run := range []struct{ bump, old, next string }{{"", "0.5.4", "0.5.5"}, {"minor", "0.5.5", "0.6.0"}} {
		result, err := runReleasePreparation(ctx, "core", repo, origin, "main", credential, SequenceRunOptions{Bump: run.bump, Verify: "full", Stdout: &output}, operations)
		if err != nil {
			t.Fatalf("release preparation failed: %v\n%s", err, output.String())
		}
		if result.Version != run.next || result.PRURL == "" || result.Commit == "" || result.InferenceCalls != 0 || !slices.Contains(result.Checks, "make check-all") {
			t.Fatalf("unexpected release result %+v", result)
		}
		assertFileContents(t, filepath.Join(repo, "VERSION"), run.old+"\n")
		assertGitClean(t, repo)
		if want := []string{"fetch", "commit", "push", "pr"}; !slices.Equal(*calls, want) {
			t.Fatalf("delivery order = %v, want %v", *calls, want)
		}
		*calls = nil
		// Simulate the Botanist accepting and publishing in the fixture only.
		mustReleaseGit(t, repo, "merge", "--ff-only", result.Branch)
		mustReleaseGit(t, repo, "tag", "v"+run.next)
		mustReleaseGit(t, repo, "push", "origin", "main", "refs/tags/v"+run.next)
	}
}

func TestReleasePreparationAPISignedDelivery(t *testing.T) {
	for _, test := range []struct {
		name         string
		signatureErr error
		wantPR       bool
	}{
		{name: "verified signature", wantPR: true},
		{name: "unverified signature", signatureErr: errors.New("GitHub did not verify the commit signature")},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo, origin, credential := releaseFixture(t, "check-all:\n\t@true\n")
			credential.CommitMode = CommitModeAPI
			credential.Method = CredentialApp
			ops, calls := fixtureReleaseOperations(t, origin)
			ops.commit = func(context.Context, GitCommitExecution) (GitCommitResult, error) {
				*calls = append(*calls, "commit")
				return GitCommitResult{}, errors.New("local commit must not run in API mode")
			}
			ops.push = func(context.Context, GitPushExecution) (GitPushResult, error) {
				*calls = append(*calls, "push")
				return GitPushResult{}, errors.New("API publication must not be pushed again")
			}
			ops.publishAPI = func(ctx context.Context, workspace, branch, base string, _ AppCredential, additions []apiCommitFileAddition, deletions []apiCommitFileDeletion, message string) (string, error) {
				*calls = append(*calls, "api")
				if branch == "" || base == "" || message != "chore(release): prepare 0.5.5" || len(additions) != len(releasePaths) || len(deletions) != 0 {
					t.Fatalf("unexpected API release intent: branch=%q base=%q additions=%d deletions=%d message=%q", branch, base, len(additions), len(deletions), message)
				}
				wantContents := map[string][]byte{
					"VERSION":                     []byte("0.5.5\n"),
					"README.md":                   []byte("title\nRELEASE=v0.5.5\nother line\n"),
					"docs/GUIDE-INSTALL-QUICK.md": []byte("RELEASE=v0.5.5\nRELEASE=v0.5.5\n"),
					"docs/GUIDE-INSTALL.md":       []byte("RELEASE=v0.5.5\nRELEASE=v0.5.5\nRELEASE=v0.5.5\nRELEASE=v0.5.5\n"),
				}
				for index, path := range releasePaths {
					if additions[index].Path != path {
						t.Fatalf("API addition %d path = %q, want %q", index, additions[index].Path, path)
					}
					content, err := base64.StdEncoding.DecodeString(additions[index].Contents)
					if err != nil || !bytes.Equal(content, wantContents[path]) {
						t.Fatalf("API addition %s content = %q, error = %v", path, content, err)
					}
				}
				addArgs := append([]string{"add", "--"}, releasePaths...)
				if _, err := runGitCommand(ctx, workspace, addArgs...); err != nil {
					return "", err
				}
				if _, err := runGitCommand(ctx, workspace, "-c", "user.name=Release Test", "-c", "user.email=release@example.test", "commit", "-m", message); err != nil {
					return "", err
				}
				if _, err := runGitCommand(ctx, workspace, "push", "origin", "HEAD:refs/heads/"+branch); err != nil {
					return "", err
				}
				oid, err := runGitCommand(ctx, workspace, "rev-parse", "HEAD")
				if err != nil {
					return "", err
				}
				if _, err := runGitCommand(ctx, workspace, "reset", "--hard", base); err != nil {
					return "", err
				}
				return oid, nil
			}
			ops.verifyGitHubSignature = func(_ context.Context, _ AppCredential, _ string, oid string) error {
				*calls = append(*calls, "signature")
				if oid == "" {
					t.Fatal("signature verification received no commit OID")
				}
				return test.signatureErr
			}
			result, err := runReleasePreparation(context.Background(), "core", repo, origin, "main", credential, SequenceRunOptions{Verify: "full"}, ops)
			if test.wantPR {
				if err != nil || result.PRURL == "" || !slices.Contains(result.Checks, "GitHub-verified commit signature and exact committed release diff") {
					t.Fatalf("API release preparation result = %+v, error = %v", result, err)
				}
				if want := []string{"fetch", "api", "signature", "pr"}; !slices.Equal(*calls, want) {
					t.Fatalf("API delivery order = %v, want %v", *calls, want)
				}
			} else {
				if err == nil || result.Commit == "" || result.PRURL != "" {
					t.Fatalf("unverified commit reached Draft PR: result=%+v error=%v", result, err)
				}
				if want := []string{"fetch", "api", "signature"}; !slices.Equal(*calls, want) {
					t.Fatalf("API failure order = %v, want %v", *calls, want)
				}
			}
		})
	}
}

func TestVerifyGitHubCommitSignatureRequiresValidGitHubEvidence(t *testing.T) {
	_, keyPath := genTestKeyPEM(t)
	const oid = "0123456789abcdef0123456789abcdef01234567"
	verified := true
	reason := "valid"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/access_tokens") && r.Method == http.MethodPost:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token": "ghs_test_installation_token", "expires_at": time.Now().Add(time.Hour).Format(time.RFC3339),
			})
		case r.URL.Path == githubFruitCommitPath("owner", "repo", oid) && r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha":          oid,
				"verification": map[string]any{"verified": verified, "reason": reason},
				"commit":       map[string]any{},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(RedirectGitHubAPIBaseURL(server.URL))
	resetGitHubAppTokenCache()
	t.Cleanup(resetGitHubAppTokenCache)
	app := AppCredential{AppID: "1234", InstallationID: 1001, PrivateKeyPath: keyPath}
	if err := verifyGitHubCommitSignature(context.Background(), app, "https://github.com/owner/repo", oid); err != nil {
		t.Fatalf("valid GitHub signature rejected: %v", err)
	}
	verified = false
	if err := verifyGitHubCommitSignature(context.Background(), app, "https://github.com/owner/repo", oid); err == nil {
		t.Fatal("unverified GitHub commit signature accepted")
	}
	verified = true
	reason = "unknown_key"
	if err := verifyGitHubCommitSignature(context.Background(), app, "https://github.com/owner/repo", oid); err == nil {
		t.Fatal("GitHub signature with a non-valid verification reason accepted")
	}
}

func TestReleasePreparationHaltsBeforeDelivery(t *testing.T) {
	for _, test := range []struct{ name, makefile, bump, verify string }{
		{"check-failed", "check-all:\n\t@false\n", "", "full"},
		{"unexpected-path", "check-all:\n\t@echo unrelated > stray.txt\n", "", "full"},
		{"unexpected-content", "check-all:\n\t@echo unrelated >> README.md\n", "", "full"},
		{"invalid-bump", "check-all:\n\t@true\n", "typo", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo, origin, credential := releaseFixture(t, test.makefile)
			ops, calls := fixtureReleaseOperations(t, origin)
			result, err := runReleasePreparation(context.Background(), "core", repo, origin, "main", credential, SequenceRunOptions{Bump: test.bump, Verify: test.verify}, ops)
			if err == nil || result.Commit != "" || result.PRURL != "" || slices.Contains(*calls, "commit") || slices.Contains(*calls, "push") || slices.Contains(*calls, "pr") {
				t.Fatalf("unsafe result %+v, calls %v, error %v", result, *calls, err)
			}
			assertFileContents(t, filepath.Join(repo, "VERSION"), "0.5.4\n")
			assertGitClean(t, repo)
		})
	}
}

func TestReleasePreparationSkipsFullVerificationByDefault(t *testing.T) {
	repo, origin, credential := releaseFixture(t, "check-all:\n\t@false\n")
	ops, _ := fixtureReleaseOperations(t, origin)
	var output bytes.Buffer
	result, err := runReleasePreparation(context.Background(), "core", repo, origin, "main", credential, SequenceRunOptions{Stdout: &output}, ops)
	if err != nil || result.PRURL == "" || slices.Contains(result.Checks, "make check-all") {
		t.Fatalf("default verification result = %+v, error = %v\n%s", result, err, output.String())
	}
	if !strings.Contains(output.String(), "full verification skipped (use --verify full)") {
		t.Fatalf("default verification output did not identify skipped full verification: %s", output.String())
	}
}

func TestReleaseCommandEnvironmentRequiresLocalDockerOnlyForFullVerification(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://203.0.113.9:2375")
	env, err := releaseCommandEnvironment("fixture", false)
	if err != nil || slices.Contains(env, "DOCKER_HOST=tcp://203.0.113.9:2375") {
		t.Fatalf("default release environment = %v, error = %v", env, err)
	}
	if _, err := releaseCommandEnvironment("fixture", true); err == nil || !strings.Contains(err.Error(), "local Docker socket") {
		t.Fatalf("full verification accepted a non-local Docker host: %v", err)
	}
}

func TestReleasePreparationReportsDeliveryFailure(t *testing.T) {
	repo, origin, credential := releaseFixture(t, "check-all:\n\t@true\n")
	ops, calls := fixtureReleaseOperations(t, origin)
	ops.pr = func(context.Context, GitPRExecution) (GitPRResult, error) {
		*calls = append(*calls, "pr")
		return GitPRResult{}, errors.New("forge unavailable")
	}
	result, err := runReleasePreparation(context.Background(), "core", repo, origin, "main", credential, SequenceRunOptions{}, ops)
	if err == nil || result.Commit == "" || result.Branch == "" || result.PRURL != "" || !strings.Contains(err.Error(), result.Commit) {
		t.Fatalf("partial delivery evidence missing: %+v %v", result, err)
	}
}

func releaseFixture(t *testing.T, makefile string) (string, string, ResolvedCredential) {
	t.Helper()
	// Read the real canonical script before changing HOME.
	script, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "scripts", "release-version.sh"))
	if err != nil {
		t.Fatal(err)
	}
	repo, _ := prepareRunWorkspaceTest(t)
	write := func(path, contents string) {
		t.Helper()
		full := filepath.Join(repo, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("VERSION", "0.5.4\n")
	write("README.md", "title\nRELEASE=v0.5.4\nother line\n")
	write("docs/GUIDE-INSTALL-QUICK.md", strings.Repeat("RELEASE=v0.5.4\n", 2))
	write("docs/GUIDE-INSTALL.md", strings.Repeat("RELEASE=v0.5.4\n", 4))
	write("scripts/release-version.sh", string(script))
	write("Makefile", makefile)
	mustReleaseGit(t, repo, "add", ".")
	mustReleaseGit(t, repo, "commit", "-m", "release fixture")
	mustReleaseGit(t, repo, "tag", "v0.5.4")
	origin := t.TempDir()
	mustReleaseGit(t, origin, "init", "--bare", "-b", "main")
	mustReleaseGit(t, repo, "remote", "add", "origin", origin)
	mustReleaseGit(t, repo, "push", "-u", "origin", "main", "--tags")
	key := filepath.Join(t.TempDir(), "release-key")
	if out, err := exec.Command("ssh-keygen", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("generate fixture signing key: %v: %s", err, out)
	}
	pub, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	signers := filepath.Join(t.TempDir(), "allowed-signers")
	if err := os.WriteFile(signers, append([]byte("release@example.test "), pub...), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReleaseGit(t, repo, "config", "gpg.ssh.allowedSignersFile", signers)
	return repo, origin, ResolvedCredential{CommitMode: CommitModeLocal, Method: CredentialNone,
		Identity: ResolvedIdentity{Name: "Release Test", Email: "release@example.test"},
		Sign:     ResolvedSigning{Method: "ssh", Key: key}}
}

func fixtureReleaseOperations(t *testing.T, origin string) (releasePreparationOperations, *[]string) {
	t.Helper()
	calls := []string{}
	return releasePreparationOperations{
		defaultBranch: func(context.Context, ResolvedCredential, string) string { return "main" },
		fetch: func(_ context.Context, in GitFetchExecution) (core.GitFetchResult, error) {
			calls = append(calls, "fetch")
			mustReleaseGit(t, in.Repository, "fetch", "origin", "main")
			return core.GitFetchResult{}, nil
		},
		commit: func(ctx context.Context, in GitCommitExecution) (GitCommitResult, error) {
			calls = append(calls, "commit")
			if !slices.Equal(in.Paths, releasePaths) || in.AllowDefaultBranchCommit || in.ConfiguredBranch != "main" {
				t.Fatalf("invalid commit spec %+v", in)
			}
			return RunGitCommit(ctx, in)
		},
		push: func(ctx context.Context, in GitPushExecution) (GitPushResult, error) {
			calls = append(calls, "push")
			if in.Branch == "main" || !strings.HasPrefix(in.Branch, "sprout/task-release-") || in.ConfiguredBranch != "main" {
				t.Fatalf("unsafe push spec %+v", in)
			}
			return RunGitPush(ctx, in)
		},
		publishAPI:            publishAPIFruit,
		verifyGitHubSignature: verifyGitHubCommitSignature,
		pr: func(_ context.Context, in GitPRExecution) (GitPRResult, error) {
			calls = append(calls, "pr")
			if !in.Draft || in.Base != "main" || in.Head == "main" {
				t.Fatalf("unsafe PR %+v", in)
			}
			if mustReleaseGit(t, origin, "rev-parse", "refs/heads/"+in.Head) != mustReleaseGit(t, in.Workspace, "rev-parse", "HEAD") {
				t.Fatal("PR attempted without publishing the exact commit")
			}
			return GitPRResult{Status: "created", Draft: true, Number: 1, URL: "https://example.test/pull/1", Head: in.Head, Base: in.Base}, nil
		},
	}, &calls
}

func mustReleaseGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	value, err := runGitCommand(context.Background(), repo, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return value
}
