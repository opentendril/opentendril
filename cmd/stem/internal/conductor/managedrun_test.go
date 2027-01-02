package conductor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/opentendril/opentendril/cmd/stem/internal/eventbus"
	"github.com/opentendril/opentendril/cmd/stem/internal/rhizome"
	"github.com/opentendril/opentendril/cmd/stem/internal/terrarium"
	"github.com/opentendril/opentendril/roots/llm"
)

type managedRunCapture struct {
	mu         sync.Mutex
	mounts     map[string]string
	sources    map[string]string
	branches   map[string]string
	heads      map[string]string
	workspaces map[string]RunWorkspace
	files      map[string]string
	caches     map[string]bool
}

func newManagedRunCapture() *managedRunCapture {
	return &managedRunCapture{
		mounts:     make(map[string]string),
		sources:    make(map[string]string),
		branches:   make(map[string]string),
		heads:      make(map[string]string),
		workspaces: make(map[string]RunWorkspace),
		files:      make(map[string]string),
		caches:     make(map[string]bool),
	}
}

func (capture *managedRunCapture) remember(stepID, mountPath, sourcePath, file string) error {
	branch, err := runGitCommand(context.Background(), mountPath, "branch", "--show-current")
	if err != nil {
		return err
	}
	head, err := runGitCommand(context.Background(), mountPath, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	capture.mu.Lock()
	defer capture.mu.Unlock()
	capture.mounts[stepID] = mountPath
	capture.sources[stepID] = sourcePath
	capture.branches[stepID] = strings.TrimSpace(branch)
	capture.heads[stepID] = strings.TrimSpace(head)
	capture.files[mountPath] = file
	_, cacheErr := os.Stat(filepath.Join(mountPath, "vendor", "cache.txt"))
	capture.caches[stepID] = cacheErr == nil
	return nil
}

func (capture *managedRunCapture) get(stepID string) (mount, source, branch string) {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return capture.mounts[stepID], capture.sources[stepID], capture.branches[stepID]
}

func (capture *managedRunCapture) workspace(stepID string) RunWorkspace {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return capture.workspaces[stepID]
}

func (capture *managedRunCapture) head(stepID string) string {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return capture.heads[stepID]
}

func (capture *managedRunCapture) rememberWorkspace(stepID string, workspace RunWorkspace) {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	capture.workspaces[stepID] = workspace
}

func (capture *managedRunCapture) cacheVisible(stepID string) bool {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	return capture.caches[stepID]
}

type managedWritingRunner struct {
	workspace        string
	file             string
	contents         string
	generatedFile    string
	generatedContent string
	runErr           error
	boundaryFailure  bool
	started          chan struct{}
	release          chan struct{}
	releaseOn        sync.Once
}

type taskContextTerrarium struct{ stubTerrarium }

func (s *taskContextTerrarium) Run(context.Context, terrarium.CommandSpec) (terrarium.CommandResult, error) {
	return terrarium.CommandResult{Stdout: `{"status":"success","output":{"tools":[{"name":"readFile"}]}}`}, nil
}

func newManagedWritingRunner(file string) *managedWritingRunner {
	return &managedWritingRunner{
		file:    file,
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (runner *managedWritingRunner) Run(ctx context.Context, taskPrompt string) (sproutResult, error) {
	if runner.file != "" {
		contents := runner.contents
		if contents == "" {
			contents = runner.file + "\n"
		}
		if err := os.WriteFile(filepath.Join(runner.workspace, runner.file), []byte(contents), 0o644); err != nil {
			return sproutResult{}, err
		}
	}
	if runner.generatedFile != "" {
		if err := os.WriteFile(filepath.Join(runner.workspace, runner.generatedFile), []byte(runner.generatedContent), 0o644); err != nil {
			return sproutResult{}, err
		}
	}
	if runner.runErr != nil {
		return sproutResult{Response: "", WroteWorkspace: runner.file != "", BoundaryFailure: runner.boundaryFailure}, runner.runErr
	}
	close(runner.started)
	select {
	case <-runner.release:
		return sproutResult{Response: "managed run complete", WroteWorkspace: runner.file != ""}, nil
	case <-ctx.Done():
		return sproutResult{}, ctx.Err()
	}
}

func TestRunSproutSeedCheckpointRejectsCapabilityBoundaryFailure(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	base, err := runGitCommand(context.Background(), repository, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve base: %v", err)
	}
	base = strings.TrimSpace(base)
	seedBranch := "tendril/seed-boundary-failure"
	stepID := "seed-boundary-failure"
	runner := &managedWritingRunner{
		file:            "HELLO.md",
		contents:        "partial",
		runErr:          errUnusableReply,
		boundaryFailure: true,
	}
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: runner})

	report, runErr := (&DockerOrchestrator{
		Substrate:                 repository,
		StepID:                    stepID,
		SubstrateBranch:           seedBranch,
		SeedIntegrationCheckpoint: true,
		SeedStartRevision:         base,
	}).RunSprout(context.Background(), "create HELLO.md")
	if !errors.Is(runErr, errUnusableReply) {
		t.Fatalf("RunSprout error = %v, want the original recoverable failure", runErr)
	}
	if report.FruitCommit != "" || report.FruitBranch != "" || report.seedCandidateCommit != "" {
		t.Fatalf("boundary failure exposed candidate identity: FruitBranch=%q FruitCommit=%q seedCandidateCommit=%q", report.FruitBranch, report.FruitCommit, report.seedCandidateCommit)
	}
	if localBranchExists(repository, seedBranch) {
		t.Fatalf("Seed branch %q exists after a capability-boundary failure", seedBranch)
	}
}

func TestRunSproutSeedCheckpointRejectsMeasuredEmptyChanges(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	base, err := runGitCommand(context.Background(), repository, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve base: %v", err)
	}
	base = strings.TrimSpace(base)
	seedBranch := "tendril/seed-empty-changes"
	stepID := "seed-empty-changes"
	runner := &managedWritingRunner{file: "HELLO.md", contents: "partial", runErr: errUnusableReply}
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: runner})
	collectStageableFilesFn = func(context.Context, string, ...string) ([]string, error) {
		return []string{}, nil
	}

	report, runErr := (&DockerOrchestrator{
		Substrate:                 repository,
		StepID:                    stepID,
		SubstrateBranch:           seedBranch,
		SeedIntegrationCheckpoint: true,
		SeedStartRevision:         base,
	}).RunSprout(context.Background(), "create HELLO.md")
	if !errors.Is(runErr, errUnusableReply) {
		t.Fatalf("RunSprout error = %v, want the original recoverable failure", runErr)
	}
	if report.FruitCommit != "" || report.FruitBranch != "" || report.seedCandidateCommit != "" {
		t.Fatalf("measured-empty run exposed candidate identity: FruitBranch=%q FruitCommit=%q seedCandidateCommit=%q", report.FruitBranch, report.FruitCommit, report.seedCandidateCommit)
	}
	if localBranchExists(repository, seedBranch) {
		t.Fatalf("Seed branch %q exists after measured-empty changes", seedBranch)
	}
}

func TestRunSproutSeedCheckpointRejectsCheckpointFailure(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	base, err := runGitCommand(context.Background(), repository, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve base: %v", err)
	}
	base = strings.TrimSpace(base)
	seedBranch := "tendril/seed-checkpoint-failure"
	stepID := "seed-checkpoint-failure"
	runner := &managedWritingRunner{file: "HELLO.md", contents: "partial", runErr: sproutTurnLimitError{limit: sproutMaxIterations}}
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: runner})
	commitErr := errors.New("checkpoint commit unavailable")
	commitTerrariumExecutionFn = func(context.Context, string, string, string, sproutExecutionStatus, string, ResolvedCredential, bool) (string, error) {
		return "", commitErr
	}

	report, runErr := (&DockerOrchestrator{
		Substrate:                 repository,
		StepID:                    stepID,
		SubstrateBranch:           seedBranch,
		SeedIntegrationCheckpoint: true,
		SeedStartRevision:         base,
	}).RunSprout(context.Background(), "create HELLO.md")
	if !errors.Is(runErr, errSproutTurnLimit) || !errors.Is(runErr, commitErr) {
		t.Fatalf("RunSprout error = %v, want both the recoverable failure and checkpoint error", runErr)
	}
	if report.FruitCommit != "" || report.FruitBranch != "" || report.seedCandidateCommit != "" {
		t.Fatalf("checkpoint failure exposed candidate identity: FruitBranch=%q FruitCommit=%q seedCandidateCommit=%q", report.FruitBranch, report.FruitCommit, report.seedCandidateCommit)
	}
	if localBranchExists(repository, seedBranch) {
		t.Fatalf("Seed branch %q exists after checkpoint failure", seedBranch)
	}
}

func TestRunSproutSeedCheckpointPreservesFailureWhenGeneratedStateCleanupFails(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	base, err := runGitCommand(context.Background(), repository, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve base: %v", err)
	}
	base = strings.TrimSpace(base)
	seedBranch := "tendril/seed-generated-cleanup-failure"
	stepID := "seed-generated-cleanup-failure"
	runner := &managedWritingRunner{
		file:             "HELLO.md",
		contents:         "partial",
		generatedFile:    filepath.Join(tendrilStateDirectory, "genome", repositoryMapFile),
		generatedContent: "tampered by Sprout\n",
		runErr:           fmt.Errorf("%w after 2 attempts; last reply: model-secret", errUnusableReply),
	}
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: runner})

	report, runErr := (&DockerOrchestrator{
		Substrate:                 repository,
		StepID:                    stepID,
		SubstrateBranch:           seedBranch,
		SeedIntegrationCheckpoint: true,
		SeedStartRevision:         base,
	}).RunSprout(context.Background(), "create HELLO.md")
	if !errors.Is(runErr, errUnusableReply) {
		t.Fatalf("RunSprout error = %v, want the original recoverable failure preserved", runErr)
	}
	if !strings.Contains(runErr.Error(), "seed integration generated state cleanup") {
		t.Fatalf("RunSprout error = %v, want generated-state cleanup evidence", runErr)
	}
	if report.FruitCommit != "" || report.FruitBranch != "" || report.seedCandidateCommit != "" {
		t.Fatalf("generated-state cleanup failure exposed candidate identity: FruitBranch=%q FruitCommit=%q seedCandidateCommit=%q", report.FruitBranch, report.FruitCommit, report.seedCandidateCommit)
	}
	if localBranchExists(repository, seedBranch) {
		t.Fatalf("Seed branch %q exists after generated-state cleanup failure", seedBranch)
	}
}

func (runner *managedWritingRunner) setWorkspace(workspace string) {
	runner.workspace = workspace
}

func (runner *managedWritingRunner) setSeedIntegrationCheckpoint(bool) {}

func TestRunSproutSeedCheckpointRequiresExplicitSproutConfiguration(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	base, err := runGitCommand(context.Background(), repository, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve base: %v", err)
	}
	stepID := "seed-missing-sprout-configuration"
	runner := &mockSproutRunner{response: "must not run"}
	installManagedRunSeams(t, newManagedRunCapture(), map[string]sproutRunner{stepID: runner})

	_, runErr := (&DockerOrchestrator{
		Substrate:                 repository,
		StepID:                    stepID,
		SubstrateBranch:           "tendril/seed-missing-sprout-configuration",
		SeedIntegrationCheckpoint: true,
		SeedStartRevision:         strings.TrimSpace(base),
	}).RunSprout(context.Background(), "create HELLO.md")
	if runErr == nil || !strings.Contains(runErr.Error(), "requires an explicit Sprout execution configuration") {
		t.Fatalf("RunSprout error = %v, want explicit configuration failure", runErr)
	}
}

func TestRunSeedRound19SalvagesAndRepairsPartialCandidate(t *testing.T) {
	prepareManagedRunRepository(t)
	stubLocalStoma(t)
	restoreSeeds(t)
	repository := filepath.Join(os.Getenv("TENDRIL_MANAGED_CHECKOUT_ROOT"), "managed")
	var prompts []string
	var verifiedCandidates []string
	var reports []SproutRunReport
	var runErrors []error
	var sessions []*round19WriteSession
	var clients []*refusingLLM
	var sprouts []*Sprout
	iteration := 0

	originalPreflight := runSproutPreflightChecksFn
	originalEnsure := ensureSproutImageFn
	originalStart := startTerrariumSessionFn
	originalNew := newSproutFn
	originalRepoMap := generateRepoMapFn
	originalMemoryMap := generateMemoryMapFn
	t.Cleanup(func() {
		runSproutPreflightChecksFn = originalPreflight
		ensureSproutImageFn = originalEnsure
		startTerrariumSessionFn = originalStart
		newSproutFn = originalNew
		generateRepoMapFn = originalRepoMap
		generateMemoryMapFn = originalMemoryMap
	})
	runSproutPreflightChecksFn = func(context.Context, *llm.Client) error { return nil }
	ensureSproutImageFn = func(context.Context, string) error { return nil }
	startTerrariumSessionFn = func(_ context.Context, _ string, _ string, mountPath string, _ bool, _ []string, _ []string, _ time.Duration, _ ...terrarium.ActivationObserver) (toolSession, error) {
		session := &round19WriteSession{
			fakeSession: fakeSession{tools: []ToolDefinition{{Name: "writeFile"}, {Name: "readFile"}}},
			workspace:   mountPath,
		}
		sessions = append(sessions, session)
		return session, nil
	}
	generateRepoMapFn = func(context.Context, string) (string, error) { return "# repo map\n", nil }
	generateMemoryMapFn = func(context.Context, string) (string, error) { return "", nil }
	newSproutFn = func(ctx context.Context, workspace, genotypeRoot, genotypeName string, _ llmCaller, session toolSession, bus *eventbus.Bus, stepID, sessionID, renderedTaskContext string) (sproutRunner, error) {
		iteration++
		var responses []string
		if iteration == 1 {
			responses = []string{
				`{"tool":"writeFile","arguments":{"path":"HELLO.md","content":"Hello from OpenTendril."}}`,
				`{"final":"wrote candidate"}`,
			}
		} else {
			responses = []string{
				`{"tool":"writeFile","arguments":{"path":"HELLO.md","content":"Hello from OpenTendril.\n"}}`,
			}
		}
		client := &refusingLLM{
			fakeLLM:        fakeLLM{responses: responses, response: unreadableWrapperReply},
			refusalMessage: "tools unsupported for this model",
		}
		clients = append(clients, client)
		sprout, err := newSprout(ctx, workspace, genotypeRoot, genotypeName, client, session, bus, stepID, sessionID, "")
		if err == nil {
			sprouts = append(sprouts, sprout)
		}
		return sprout, err
	}
	seedBuildFn = func(ctx context.Context, orch *DockerOrchestrator, prompt string) (SproutRunReport, error) {
		prompts = append(prompts, prompt)
		report, err := orch.RunSprout(ctx, prompt)
		reports = append(reports, report)
		runErrors = append(runErrors, err)
		return report, err
	}
	seedVerifyFn = func(ctx context.Context, sourcePath, candidate string, verify, egress []string) seedVerifyReport {
		verifiedCandidates = append(verifiedCandidates, candidate)
		return runSeedVerify(ctx, sourcePath, candidate, verify, egress)
	}
	bus := eventbus.New()
	defer bus.Shutdown()
	events := recordSproutLifecycle(bus)

	result, err := RunSeed(context.Background(), SeedExecution{
		Substrate:     repository,
		Goal:          "create HELLO.md",
		Verify:        round16HelloVerifyArgv(),
		MaxIterations: 2,
		SessionID:     "seed-round-19-qualification",
		EventBus:      bus,
	})
	if err != nil {
		t.Fatalf("RunSeed: %v", err)
	}
	if result.Status != SeedStatusSettled || result.Iterations != 2 {
		t.Fatalf("result = %+v, want satisfied after two iterations", result)
	}
	if len(prompts) != 2 || len(verifiedCandidates) != 2 || len(reports) != 2 {
		t.Fatalf("prompts/candidates/reports = %d/%d/%d, want 2/2/2", len(prompts), len(verifiedCandidates), len(reports))
	}
	if len(runErrors) != 2 || runErrors[0] != nil || !errors.Is(runErrors[1], errUnusableReply) {
		t.Fatalf("Sprout errors = %v, want a clean first run and typed unusable-reply second run", runErrors)
	}
	if reports[0].Outcome != SproutOutcomeComplete || reports[0].Output != "wrote candidate" {
		t.Fatalf("first Sprout outcome/output = %q/%q, want a normally matured candidate", reports[0].Outcome, reports[0].Output)
	}
	if reports[0].FruitBranch != "" || reports[0].FruitCommit != "" || reports[0].seedCandidateCommit == "" {
		t.Fatalf("first Sprout identity = Fruit %q/%q candidate %q, want an internal Seed candidate only", reports[0].FruitBranch, reports[0].FruitCommit, reports[0].seedCandidateCommit)
	}
	firstContents, err := runGitCommandRawOutput(context.Background(), repository, "show", reports[0].seedCandidateCommit+":HELLO.md")
	if err != nil {
		t.Fatalf("read first internal Seed candidate: %v", err)
	}
	if firstContents != "Hello from OpenTendril." {
		t.Fatalf("first candidate HELLO.md = %q, want the immutable no-newline partial write", firstContents)
	}
	if len(sessions) != 2 || len(sessions[0].calls) != 1 || sessions[0].calls[0].Tool != "writeFile" {
		t.Fatalf("first Terrarium calls = %+v, want the governed write only", sessions)
	}
	if reports[0].ToolInvocations != 1 {
		t.Fatalf("first Sprout tool invocations = %d, want one governed write", reports[0].ToolInvocations)
	}
	if len(sprouts) != 2 || sprouts[0].boundaryFailure.Load() {
		t.Fatalf("Sprout boundary classifications = first:%v second:%v, want no boundary violations", len(sprouts) > 0 && sprouts[0].boundaryFailure.Load(), len(sprouts) > 1 && sprouts[1].boundaryFailure.Load())
	}
	if sprouts[1].boundaryFailure.Load() {
		t.Fatal("post-write unusable-reply Sprout was classified as a boundary violation")
	}
	if !strings.Contains(sprouts[0].transcript.String(), "wrote candidate") {
		t.Fatalf("first Sprout transcript omitted its normal completion:\n%s", sprouts[0].transcript.String())
	}
	if len(sessions[1].calls) != 1 || sessions[1].calls[0].Tool != "writeFile" || sessions[1].calls[0].Arguments["content"] != "Hello from OpenTendril.\n" {
		t.Fatalf("second Terrarium calls = %+v, want the repaired writeFile with a final newline", sessions[1].calls)
	}
	if reports[1].Outcome != SproutOutcomeFailed || reports[1].Output != "" {
		t.Fatalf("second Sprout outcome/output = %q/%q, want failed with no matured answer after the post-write protocol failure", reports[1].Outcome, reports[1].Output)
	}
	if reports[1].FruitBranch != "" || reports[1].FruitCommit != "" || reports[1].seedCandidateCommit == "" {
		t.Fatalf("second Sprout identity = Fruit %q/%q candidate %q, want an internal Seed candidate only", reports[1].FruitBranch, reports[1].FruitCommit, reports[1].seedCandidateCommit)
	}
	if reports[0].seedCandidateCommit == reports[1].seedCandidateCommit {
		t.Fatalf("candidate identity did not advance after repair: %v", verifiedCandidates)
	}
	for _, want := range []string{"Current candidate diff against the Seed base:", "\\ No newline at end of file", "This is deterministic Stem-provided candidate evidence."} {
		if !strings.Contains(prompts[1], want) {
			t.Fatalf("next Sprout prompt omitted %q:\n%s", want, prompts[1])
		}
	}
	if !strings.Contains(result.Logs, "sprout withered") || !strings.Contains(result.Logs, "model reply attempted a tool call") {
		t.Fatalf("post-write protocol failure was not preserved in Seed logs:\n%s", result.Logs)
	}
	matured := filterEvents(*events, eventbus.EventSproutMatured)
	withered := filterEvents(*events, eventbus.EventSproutWithered)
	if len(matured) != 1 || len(withered) != 1 {
		t.Fatalf("terminal lifecycle events = matured:%d withered:%d, want one of each", len(matured), len(withered))
	}
	if matured[0].Data["outcome"] != SproutOutcomeComplete {
		t.Fatalf("first terminal event outcome = %v, want %q", matured[0].Data["outcome"], SproutOutcomeComplete)
	}
	if withered[0].Data["outcome"] != SproutOutcomeFailed {
		t.Fatalf("second terminal event outcome = %v, want %q", withered[0].Data["outcome"], SproutOutcomeFailed)
	}
	if got := len(downgradeEvents(bus)); got != 2 {
		t.Fatalf("provider/prose downgrade events = %d, want one per Sprout iteration", got)
	}
	if len(clients) != 2 {
		t.Fatalf("provider clients = %d, want one per Sprout iteration", len(clients))
	}
	if len(clients[1].calls) != 2 {
		t.Fatalf("second iteration provider turns = %d, want the write and malformed reply only", len(clients[1].calls))
	}
	for i, client := range clients {
		if len(client.toolsPerNativeCall) != 2 || len(client.toolsPerNativeCall[0]) == 0 || len(client.toolsPerNativeCall[1]) != 0 {
			t.Fatalf("iteration %d native calls = %d with tool counts %v, want refused-with-tools then successful probe-without-tools", i+1, len(client.toolsPerNativeCall), func() []int {
				counts := make([]int, len(client.toolsPerNativeCall))
				for j, tools := range client.toolsPerNativeCall {
					counts[j] = len(tools)
				}
				return counts
			}())
		}
	}
	if len(result.VerificationDiagnostics) != 2 || result.VerificationDiagnostics[0].ExitCode == nil || *result.VerificationDiagnostics[0].ExitCode != 1 || result.VerificationDiagnostics[1].ExitCode == nil || *result.VerificationDiagnostics[1].ExitCode != 0 {
		t.Fatalf("verification diagnostics = %+v, want deterministic exit 1 then pass", result.VerificationDiagnostics)
	}
	content, err := runGitCommandRawOutput(context.Background(), repository, "show", result.Commit+":HELLO.md")
	if err != nil {
		t.Fatalf("read final HELLO.md: %v", err)
	}
	if content != "Hello from OpenTendril.\n" {
		t.Fatalf("final HELLO.md = %q, want a final newline", content)
	}
}

func TestRunSproutSeedCheckpointSalvagesRecoverableFailure(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	base, err := runGitCommand(context.Background(), repository, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve base: %v", err)
	}
	base = strings.TrimSpace(base)
	seedBranch := "tendril/seed-recoverable-checkpoint"
	stepID := "seed-recoverable-sprout"
	runner := &managedWritingRunner{
		file:     "HELLO.md",
		contents: "Hello from OpenTendril.",
		runErr:   fmt.Errorf("%w after 2 attempts; last reply: model-secret", errUnusableReply),
	}
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: runner})

	// The helper normally supplies a runner by step ID. Seed's checkpoint path
	// has an explicit starting revision and Seed branch, so exercise that path
	// through the real managed RunWorkspace and commit/integration seams.
	report, runErr := (&DockerOrchestrator{
		Substrate:                 repository,
		StepID:                    stepID,
		SubstrateBranch:           seedBranch,
		SeedIntegrationCheckpoint: true,
		SeedStartRevision:         base,
	}).RunSprout(context.Background(), "create HELLO.md")
	if !errors.Is(runErr, errUnusableReply) {
		t.Fatalf("RunSprout error = %v, want the original recoverable failure", runErr)
	}
	if !strings.Contains(runErr.Error(), "model-secret") {
		t.Fatalf("RunSprout error = %v, want the original terminal reply retained", runErr)
	}
	if report.Outcome != SproutOutcomeFailed {
		t.Fatalf("outcome = %q, want failed so the Sprout failure remains observable", report.Outcome)
	}
	if report.FruitCommit != "" || report.FruitBranch != "" {
		t.Fatalf("failed Sprout exposed Fruit identity = branch %q commit %q, want internal candidate only", report.FruitBranch, report.FruitCommit)
	}
	if report.seedCandidateCommit == "" {
		t.Fatal("internal Seed candidate commit is empty")
	}
	resolvedSeed, err := runGitCommand(context.Background(), repository, "rev-parse", seedBranch)
	if err != nil {
		t.Fatalf("resolve Seed candidate: %v", err)
	}
	if strings.TrimSpace(resolvedSeed) != report.seedCandidateCommit {
		t.Fatalf("Seed candidate = %q, want report commit %q", strings.TrimSpace(resolvedSeed), report.seedCandidateCommit)
	}
	content, err := runGitCommandRawOutput(context.Background(), repository, "show", report.seedCandidateCommit+":HELLO.md")
	if err != nil {
		t.Fatalf("read salvaged HELLO.md: %v", err)
	}
	if content != "Hello from OpenTendril." {
		t.Fatalf("salvaged HELLO.md = %q, want the Sprout's governed write without a newline", content)
	}
	message, err := runGitCommand(context.Background(), repository, "show", "-s", "--format=%B", report.seedCandidateCommit)
	if err != nil {
		t.Fatalf("read salvaged checkpoint message: %v", err)
	}
	if strings.Contains(message, "model-secret") {
		t.Fatalf("checkpoint commit message leaked the terminal model reply: %q", message)
	}
	mainTip, err := runGitCommand(context.Background(), repository, "rev-parse", "main")
	if err != nil {
		t.Fatalf("resolve main: %v", err)
	}
	if strings.TrimSpace(mainTip) != base {
		t.Fatalf("main moved from %q to %q", base, strings.TrimSpace(mainTip))
	}
}

type managedLockProbeRunner struct {
	repository string
	observed   chan bool
}

func (runner *managedLockProbeRunner) Run(context.Context, string) (sproutResult, error) {
	mutex := runWorkspaceGitMutexFor(runner.repository)
	available := mutex.TryLock()
	if available {
		mutex.Unlock()
	}
	runner.observed <- available
	return sproutResult{Response: "lock probe"}, nil
}

type managedTrackedCacheProbeRunner struct {
	workspace string
	observed  chan error
}

func (runner *managedTrackedCacheProbeRunner) setWorkspace(workspace string) {
	runner.workspace = workspace
}

func (runner *managedTrackedCacheProbeRunner) Run(context.Context, string) (sproutResult, error) {
	var probeErr error
	if _, err := os.Stat(filepath.Join(runner.workspace, "vendor", "vendor")); err == nil {
		probeErr = errors.New("tracked vendor cache was nested as vendor/vendor")
	} else if !os.IsNotExist(err) {
		probeErr = fmt.Errorf("inspect nested tracked vendor cache: %w", err)
	}
	if probeErr == nil {
		contents, err := os.ReadFile(filepath.Join(runner.workspace, "vendor", "cache.txt"))
		if err != nil {
			probeErr = fmt.Errorf("read tracked vendor cache: %w", err)
		} else if string(contents) != "tracked dependency\n" {
			probeErr = fmt.Errorf("tracked vendor cache = %q", contents)
		}
	}
	runner.observed <- probeErr
	if probeErr != nil {
		return sproutResult{}, probeErr
	}
	return sproutResult{Response: "tracked cache preserved"}, nil
}

func (runner *managedWritingRunner) releaseRun() {
	runner.releaseOn.Do(func() { close(runner.release) })
}

func prepareManagedRunRepository(t *testing.T) string {
	t.Helper()

	clearLLMEnv(t)
	t.Setenv("DEFAULT_LLM_PROVIDER", "google")
	t.Setenv("GOOGLE_API_KEY", "google-key")
	t.Setenv("TENDRIL_TERRARIUM_PROVIDER", "docker")
	t.Setenv("TENDRIL_MANAGED_CHECKOUT_ROOT", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	chdirToTempDir(t)

	repository := filepath.Join(os.Getenv("TENDRIL_MANAGED_CHECKOUT_ROOT"), "managed")
	if err := os.MkdirAll(repository, 0o755); err != nil {
		t.Fatalf("create managed checkout: %v", err)
	}
	ctx := context.Background()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "managed@example.invalid"},
		{"config", "user.name", "Managed Run Test"},
	} {
		if _, err := runGitCommand(ctx, repository, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	if err := os.WriteFile(filepath.Join(repository, "seed.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatalf("write seed: %v", err)
	}
	if _, err := runGitCommand(ctx, repository, "add", "seed.txt"); err != nil {
		t.Fatalf("stage seed: %v", err)
	}
	if _, err := runGitCommand(ctx, repository, "commit", "-q", "-m", "seed"); err != nil {
		t.Fatalf("commit seed: %v", err)
	}
	return repository
}

func installManagedRunSeams(t *testing.T, capture *managedRunCapture, runners map[string]sproutRunner) {
	t.Helper()

	originalPreflight := runSproutPreflightChecksFn
	originalProbe := probeProviderAuthFn
	originalRepoMap := generateRepoMapFn
	originalMemoryMap := generateMemoryMapFn
	originalEnsure := ensureSproutImageFn
	originalStart := startTerrariumSessionFn
	originalNew := newSproutFn
	originalCollect := collectStageableFilesFn
	originalDiff := collectGitDiffFn
	originalCommit := commitTerrariumExecutionFn
	originalMerge := mergeTerrariumCommitFn
	t.Cleanup(func() {
		runSproutPreflightChecksFn = originalPreflight
		probeProviderAuthFn = originalProbe
		generateRepoMapFn = originalRepoMap
		generateMemoryMapFn = originalMemoryMap
		ensureSproutImageFn = originalEnsure
		startTerrariumSessionFn = originalStart
		newSproutFn = originalNew
		collectStageableFilesFn = originalCollect
		collectGitDiffFn = originalDiff
		commitTerrariumExecutionFn = originalCommit
		mergeTerrariumCommitFn = originalMerge
	})

	runSproutPreflightChecksFn = func(_ context.Context, _ *llm.Client) error { return nil }
	probeProviderAuthFn = func(context.Context, *llm.Client) error { return nil }
	generateRepoMapFn = func(context.Context, string) (string, error) { return "# managed repo map\n", nil }
	generateMemoryMapFn = func(context.Context, string) (string, error) { return "", nil }
	ensureSproutImageFn = func(context.Context, string) error { return nil }
	startTerrariumSessionFn = func(context.Context, string, string, string, bool, []string, []string, time.Duration, ...terrarium.ActivationObserver) (toolSession, error) {
		return &stubToolSession{}, nil
	}
	newSproutFn = func(ctx context.Context, workspace, sourcePath, genotypeName string, client llmCaller, session toolSession, bus *eventbus.Bus, stepID, sessionID, renderedTaskContext string) (sproutRunner, error) {
		runner, ok := runners[stepID]
		if !ok {
			return nil, errors.New("missing managed test runner for " + stepID)
		}
		if setter, ok := runner.(interface{ setWorkspace(string) }); ok {
			setter.setWorkspace(workspace)
		}
		file := ""
		if writing, ok := runner.(*managedWritingRunner); ok {
			file = writing.file
		}
		if err := capture.remember(stepID, workspace, sourcePath, file); err != nil {
			return nil, err
		}
		return runner, nil
	}
	collectStageableFilesFn = func(_ context.Context, mountPath string, _ ...string) ([]string, error) {
		capture.mu.Lock()
		file := capture.files[mountPath]
		capture.mu.Unlock()
		if file == "" {
			return []string{}, nil
		}
		if _, err := os.Stat(filepath.Join(mountPath, file)); err != nil {
			return []string{}, nil
		}
		return []string{file}, nil
	}
	collectGitDiffFn = func(context.Context, string) (string, error) { return "", nil }
	commitTerrariumExecutionFn = originalCommit
	mergeTerrariumCommitFn = func(context.Context, string, string) error { return nil }
}

func assertManagedBaseClean(t *testing.T, repository string) {
	t.Helper()
	branch, err := runGitCommand(context.Background(), repository, "branch", "--show-current")
	if err != nil {
		t.Fatalf("read managed base branch: %v", err)
	}
	if strings.TrimSpace(branch) != "main" {
		t.Fatalf("managed base branch = %q, want main", strings.TrimSpace(branch))
	}
	assertGitClean(t, repository)
}

func TestRunSproutManagedRunUsesIndependentWorkspaceAndBackingSource(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	stepID := "managed-source"
	baseCommit, err := runGitCommand(context.Background(), repository, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve managed base commit: %v", err)
	}
	runner := newManagedWritingRunner("sprout.txt")
	runner.releaseRun()
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: runner})
	originalCreateWorkspace := createRunWorkspaceWithMetadataLockedFn
	t.Cleanup(func() { createRunWorkspaceWithMetadataLockedFn = originalCreateWorkspace })
	createRunWorkspaceWithMetadataLockedFn = func(ctx context.Context, sourcePath, gotStepID, startRevision string, metadata RunWorkspaceMetadata) (RunWorkspace, error) {
		if sourcePath != repository || gotStepID != stepID || strings.TrimSpace(startRevision) != strings.TrimSpace(baseCommit) {
			t.Fatalf("CreateRunWorkspace args = (%q, %q, %q), want (%q, %q, %q)", sourcePath, gotStepID, startRevision, repository, stepID, strings.TrimSpace(baseCommit))
		}
		return createRunWorkspaceWithMetadataLocked(ctx, sourcePath, gotStepID, startRevision, metadata)
	}

	stashCalls := 0
	mergeCalls := 0
	originalStash := stashHostWorkspaceFn
	originalMerge := mergeTerrariumCommitFn
	t.Cleanup(func() {
		stashHostWorkspaceFn = originalStash
		mergeTerrariumCommitFn = originalMerge
	})
	stashHostWorkspaceFn = func(context.Context, string, string) (bool, error) {
		stashCalls++
		return false, nil
	}
	mergeTerrariumCommitFn = func(context.Context, string, string) error {
		mergeCalls++
		return nil
	}

	report, err := (&DockerOrchestrator{
		Substrate:  repository,
		StepID:     stepID,
		StatusPath: filepath.Join(repository, "tendril-status.json"),
	}).RunSprout(context.Background(), "write one file")
	if err != nil {
		t.Fatalf("RunSprout: %v", err)
	}
	if report.Outcome != SproutOutcomeComplete {
		t.Fatalf("outcome = %q, want %q", report.Outcome, SproutOutcomeComplete)
	}

	mount, source, branch := capture.get(stepID)
	if mount == "" || mount == repository {
		t.Fatalf("mount = %q, want a run workspace distinct from %q", mount, repository)
	}
	if source != repository {
		t.Fatalf("source = %q, want persistent managed checkout %q", source, repository)
	}
	if branch != "sprout/task-"+stepID {
		t.Fatalf("run branch = %q, want sprout/task-%s", branch, stepID)
	}
	if stashCalls != 0 {
		t.Fatalf("managed run stashed its base %d time(s)", stashCalls)
	}
	if mergeCalls != 0 {
		t.Fatalf("managed run published Fruit directly to its persistent base %d time(s)", mergeCalls)
	}
	assertManagedBaseClean(t, repository)
	if _, err := os.Stat(filepath.Join(repository, "sprout.txt")); !os.IsNotExist(err) {
		t.Fatalf("Sprout file reached managed base, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(repository, ".tendril", "genome", repositoryMapFile)); !os.IsNotExist(err) {
		t.Fatalf("repo map reached managed base, stat err = %v", err)
	}
	statusPath := filepath.Join(repository, "tendril-status.json")
	if status, err := os.ReadFile(statusPath); err != nil {
		t.Fatalf("managed run status was not written at the caller path: %v", err)
	} else if !strings.Contains(string(status), stepID) {
		t.Fatalf("managed run status missing step ID %q: %s", stepID, status)
	}
	if _, err := runGitCommand(context.Background(), repository, "show", "sprout/task-"+stepID+":sprout.txt"); err != nil {
		t.Fatalf("run Fruit branch does not contain Sprout file: %v", err)
	}
}

func TestRunSproutManagedRunAttributesTaskContextToBackingSubstrate(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	stateExclude := filepath.Join(repository, ".git", "info", "exclude")
	if err := os.WriteFile(stateExclude, []byte(".tendril/\n"), 0o644); err != nil {
		t.Fatalf("ignore source-local Rhizome state: %v", err)
	}
	sourceIndex, sourceName, err := openRhizomeIndex(context.Background(), repository)
	if err != nil {
		t.Fatalf("open backing source Rhizome index: %v", err)
	}
	if err := sourceIndex.StoreMemory(context.Background(), rhizome.Memory{
		RepositoryName: sourceName,
		Category:       "design",
		Title:          "architecture",
		Content:        "backing source memory",
	}); err != nil {
		_ = sourceIndex.Close()
		t.Fatalf("store backing source memory: %v", err)
	}
	if err := sourceIndex.Close(); err != nil {
		t.Fatalf("close backing source Rhizome index: %v", err)
	}

	stepID := "managed-task-context"
	runner := newManagedWritingRunner("sprout.txt")
	runner.releaseRun()
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: runner})

	var contextPayload string
	var availableTools []ToolDefinition
	workspaceOnlyFile := "workspace-only.txt"
	var workspaceRevision string
	originalCreateWorkspace := createRunWorkspaceWithMetadataLockedFn
	createRunWorkspaceWithMetadataLockedFn = func(ctx context.Context, sourcePath, gotStepID, startRevision string, metadata RunWorkspaceMetadata) (RunWorkspace, error) {
		workspace, createErr := originalCreateWorkspace(ctx, sourcePath, gotStepID, startRevision, metadata)
		if createErr != nil {
			return RunWorkspace{}, createErr
		}
		workspaceRevision = strings.TrimSpace(startRevision)
		writeTaskContextFile(t, workspace.Path, workspaceOnlyFile, "run workspace evidence")
		for _, path := range []string{
			filepath.Join(tendrilStateDirectory, "genome", repositoryMapFile),
			filepath.Join(tendrilStateDirectory, "genome", memoryMapFile),
			filepath.Join(tendrilStateDirectory, rhizomeIndexDatabase+"-wal"),
			filepath.Join(tendrilStateDirectory, rhizomeIndexDatabase+"-shm"),
			filepath.Join(tendrilStateDirectory, "genome", genomicEpigeneticsFilename),
			filepath.Join(tendrilStateDirectory, "genome", genomicFitnessFilename),
		} {
			writeTaskContextFile(t, workspace.Path, path, "generated runtime state")
		}
		workspaceIndex, workspaceName, indexErr := openRhizomeIndex(context.Background(), workspace.Path)
		if indexErr != nil {
			t.Fatalf("open workspace-local Rhizome index: %v", indexErr)
		}
		if memoryErr := workspaceIndex.StoreMemory(context.Background(), rhizome.Memory{
			RepositoryName: workspaceName,
			Category:       "design",
			Title:          "workspace-only",
			Content:        "workspace-local memory",
		}); memoryErr != nil {
			_ = workspaceIndex.Close()
			t.Fatalf("store workspace-local memory: %v", memoryErr)
		}
		if closeErr := workspaceIndex.Close(); closeErr != nil {
			t.Fatalf("close workspace-local Rhizome index: %v", closeErr)
		}
		return workspace, nil
	}
	t.Cleanup(func() { createRunWorkspaceWithMetadataLockedFn = originalCreateWorkspace })

	originalNewSprout := newSproutFn
	newSproutFn = func(ctx context.Context, workspace, sourcePath, genotypeName string, client llmCaller, session toolSession, bus *eventbus.Bus, gotStepID, sessionID, renderedTaskContext string) (sproutRunner, error) {
		contextPayload = renderedTaskContext
		var toolsErr error
		availableTools, toolsErr = session.ListAvailableTools(ctx)
		if toolsErr != nil {
			t.Fatalf("list Terrarium tools: %v", toolsErr)
		}
		created, createErr := originalNewSprout(ctx, workspace, sourcePath, genotypeName, client, session, bus, gotStepID, sessionID, renderedTaskContext)
		if createErr == nil {
			if removeErr := os.Remove(filepath.Join(workspace, workspaceOnlyFile)); removeErr != nil {
				t.Fatalf("remove context-only workspace evidence before Sprout execution: %v", removeErr)
			}
		}
		return created, createErr
	}
	t.Cleanup(func() { newSproutFn = originalNewSprout })

	var terrariumProvider string
	var terrariumReadOnly bool
	var terrariumCommand []string
	var terrariumEnvironment []string
	var terrariumSpec terrarium.TerrariumSpec
	originalProvider := terrariumNewProviderFn
	terrariumNewProviderFn = func(ctx context.Context, provider string, observers ...terrarium.ActivationObserver) (terrarium.TerrariumProvider, error) {
		return &stubProvider{createFn: func(spec terrarium.TerrariumSpec) (terrarium.Terrarium, error) {
			terrariumSpec = spec
			return &taskContextTerrarium{}, nil
		}}, nil
	}
	t.Cleanup(func() { terrariumNewProviderFn = originalProvider })
	originalStartSession := startTerrariumSessionFn
	startTerrariumSessionFn = func(ctx context.Context, provider, image, mount string, readOnly bool, command, environment []string, timeout time.Duration, observers ...terrarium.ActivationObserver) (toolSession, error) {
		terrariumProvider = provider
		terrariumReadOnly = readOnly
		terrariumCommand = append([]string(nil), command...)
		terrariumEnvironment = append([]string(nil), environment...)
		return startTerrariumSession(ctx, provider, image, mount, readOnly, command, environment, timeout, observers...)
	}
	t.Cleanup(func() { startTerrariumSessionFn = originalStartSession })
	collectStageableFilesFn = collectStageableFiles

	originalCommit := commitTerrariumExecutionFn
	var commitCredential ResolvedCredential
	var commitCalled bool
	commitTerrariumExecutionFn = func(ctx context.Context, mountPath, sourcePath, statusPath string, executionStatus sproutExecutionStatus, taskPrompt string, credential ResolvedCredential, seedIntegrationCheckpoint bool) (string, error) {
		commitCalled = true
		commitCredential = credential
		return originalCommit(ctx, mountPath, sourcePath, statusPath, executionStatus, taskPrompt, credential, seedIntegrationCheckpoint)
	}
	t.Cleanup(func() { commitTerrariumExecutionFn = originalCommit })
	mergeCalls := 0
	originalMerge := mergeTerrariumCommitFn
	mergeTerrariumCommitFn = func(ctx context.Context, sourcePath, commitHash string) error {
		mergeCalls++
		return originalMerge(ctx, sourcePath, commitHash)
	}
	t.Cleanup(func() { mergeTerrariumCommitFn = originalMerge })
	pushCalls := 0
	originalPush := pushTerrariumCommitFn
	pushTerrariumCommitFn = func(context.Context, string, string, ResolvedCredential, bool, string) error {
		pushCalls++
		return nil
	}
	t.Cleanup(func() { pushTerrariumCommitFn = originalPush })

	bus := eventbus.New()
	defer bus.Shutdown()
	var contextEvents []eventbus.Event
	bus.Subscribe(eventbus.EventTaskContextAssembled, func(event eventbus.Event) {
		contextEvents = append(contextEvents, event)
	})
	if _, runErr := (&DockerOrchestrator{
		Substrate: repository,
		StepID:    stepID,
		SessionID: "managed-task-context-phytomer",
		EventBus:  bus,
	}).RunSprout(context.Background(), "read workspace-only.txt and architecture memory"); runErr != nil {
		t.Fatalf("managed RunSprout: %v", runErr)
	}
	if len(contextEvents) != 1 {
		t.Fatalf("task-context event count = %d, want one: %+v", len(contextEvents), contextEvents)
	}
	event := contextEvents[0]
	if event.SessionID != "managed-task-context-phytomer" || event.Source != stepID {
		t.Fatalf("managed task-context correlation = %+v", event)
	}
	if event.Data["substrateRef"] != taskContextShortReference(repository) {
		t.Fatalf("managed provenance substrateRef = %v, want backing source reference", event.Data["substrateRef"])
	}
	if event.Data["workspaceRevisionRef"] != taskContextShortReference(workspaceRevision) {
		t.Fatalf("managed provenance workspaceRevisionRef = %v, want RunWorkspace revision %q", event.Data["workspaceRevisionRef"], workspaceRevision)
	}
	if strings.Contains(fmt.Sprint(event.Data), repository) || strings.Contains(fmt.Sprint(event.Data), capture.mounts[stepID]) {
		t.Fatalf("managed provenance exposed an absolute source/workspace path: %+v", event.Data)
	}
	if strings.Contains(fmt.Sprint(event.Data), "run workspace evidence") || strings.Contains(fmt.Sprint(event.Data), "backing source memory") {
		t.Fatalf("managed provenance exposed raw task evidence: %+v", event.Data)
	}
	if !strings.Contains(contextPayload, "run workspace evidence") {
		t.Fatalf("task context did not read the actual RunWorkspace: %q", contextPayload)
	}
	if strings.Contains(contextPayload, "backing source memory") {
		t.Fatalf("task context unexpectedly admitted backing source legacy memory: %q", contextPayload)
	}
	omissions, ok := event.Data["omissionCounts"].(map[string]interface{})
	if !ok || omissions[taskContextOmissionMemoryUnclassified] != 1 {
		t.Fatalf("managed provenance did not report the unclassified memory omission safely: %+v", event.Data)
	}
	if len(availableTools) != 1 || availableTools[0].Name != "readFile" {
		t.Fatalf("task-context preparation changed the Terrarium tool catalog: %+v", availableTools)
	}
	if strings.Contains(contextPayload, "workspace-local") {
		t.Fatalf("task context used unrelated workspace-local memory: %q", contextPayload)
	}
	if terrariumReadOnly {
		t.Fatal("task-context preparation changed the managed Sprout to read-only")
	}
	if terrariumProvider != "docker" {
		t.Fatalf("managed RunSprout changed the configured Terrarium provider: %q", terrariumProvider)
	}
	if len(terrariumEnvironment) != 0 {
		t.Fatalf("task-context preparation changed the exact Terrarium environment: %v", terrariumEnvironment)
	}
	if commitCredential.Method != CredentialUnspecified || commitCredential.CommitMode != "" ||
		commitCredential.TokenEnv != "" || commitCredential.TokenValue != "" || commitCredential.ExposeToken ||
		commitCredential.SSHKeyPath != "" || commitCredential.App != (AppCredential{}) ||
		commitCredential.Sign != (ResolvedSigning{}) || commitCredential.Identity != (ResolvedIdentity{}) ||
		commitCredential.Checkout != (CheckoutSpec{}) {
		t.Fatalf("task-context preparation changed the resolved default/no-credential commit posture: %v", commitCredential)
	}
	if terrariumSpec.NetworkMode != terrarium.NetworkModeNone {
		t.Fatalf("managed Terrarium network mode = %q, want network-isolated mode", terrariumSpec.NetworkMode)
	}
	if len(terrariumSpec.Mounts) != 1 || terrariumSpec.Mounts[0].Source != capture.mounts[stepID] || terrariumSpec.Mounts[0].Target != "/app" || terrariumSpec.Mounts[0].ReadOnly {
		t.Fatalf("managed Terrarium mount authority changed: %+v", terrariumSpec.Mounts)
	}
	if strings.Contains(strings.Join(terrariumCommand, "\x00"), "run workspace evidence") || strings.Contains(strings.Join(terrariumSpec.Command, "\x00"), "run workspace evidence") {
		t.Fatalf("task-context evidence widened the Terrarium command: %v", terrariumCommand)
	}
	if strings.Contains(fmt.Sprint(terrariumSpec.Environment), "run workspace evidence") || strings.Contains(fmt.Sprint(terrariumSpec.Environment), "backing source memory") {
		t.Fatalf("task-context evidence widened Terrarium credentials/environment: %+v", terrariumSpec.Environment)
	}
	for _, value := range terrariumEnvironment {
		if strings.HasPrefix(value, "GITHUB_TOKEN=") || strings.HasPrefix(value, "OPENAI_API_KEY=") || strings.HasPrefix(value, "TENDRIL_TASK_CONTEXT") {
			t.Fatalf("task-context preparation widened Terrarium environment with %q", value)
		}
	}
	if !commitCalled || commitCredential.TokenValue != "" || commitCredential.ExposeToken {
		t.Fatalf("task-context preparation changed Git credential authority: called=%t credential=%v", commitCalled, commitCredential)
	}
	if mergeCalls != 0 || pushCalls != 0 {
		t.Fatalf("task-context preparation widened Git publication authority: merges=%d pushes=%d", mergeCalls, pushCalls)
	}
	fruitFiles, err := runGitCommand(context.Background(), repository, "ls-tree", "-r", "--name-only", "sprout/task-"+stepID)
	if err != nil {
		t.Fatalf("list managed Fruit: %v", err)
	}
	for _, forbidden := range []string{
		workspaceOnlyFile,
		filepath.ToSlash(filepath.Join(".tendril", "genome", repositoryMapFile)),
		filepath.ToSlash(filepath.Join(".tendril", "genome", memoryMapFile)),
		filepath.ToSlash(filepath.Join(".tendril", rhizomeIndexDatabase)),
		filepath.ToSlash(filepath.Join(".tendril", rhizomeIndexDatabase+"-wal")),
		filepath.ToSlash(filepath.Join(".tendril", rhizomeIndexDatabase+"-shm")),
		filepath.ToSlash(filepath.Join(".tendril", rhizomeIndexKeyFile)),
		filepath.ToSlash(filepath.Join(".tendril", "genome", genomicEpigeneticsFilename)),
		filepath.ToSlash(filepath.Join(".tendril", "genome", genomicFitnessFilename)),
	} {
		if strings.Contains(fruitFiles, forbidden) {
			t.Fatalf("managed Fruit contains runtime task-context state %q:\n%s", forbidden, fruitFiles)
		}
	}
	if !strings.Contains(fruitFiles, "sprout.txt") {
		t.Fatalf("managed Fruit omitted the actual Sprout work:\n%s", fruitFiles)
	}
	assertManagedBaseClean(t, repository)
}

func TestRunSproutManagedRunRevalidatesMemoryAgainstEachCandidateWorkspace(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	if err := os.WriteFile(filepath.Join(repository, ".git", "info", "exclude"), []byte(".tendril/\n"), 0o644); err != nil {
		t.Fatalf("ignore source-local Rhizome state: %v", err)
	}
	const supportingFile = "support.txt"
	const originalSupportingContent = "supporting evidence at candidate creation\n"
	if err := os.WriteFile(filepath.Join(repository, supportingFile), []byte(originalSupportingContent), 0o644); err != nil {
		t.Fatalf("write supporting file: %v", err)
	}
	if _, err := runGitCommand(context.Background(), repository, "add", supportingFile); err != nil {
		t.Fatalf("stage supporting file: %v", err)
	}
	if _, err := runGitCommand(context.Background(), repository, "commit", "-q", "-m", "add supporting evidence"); err != nil {
		t.Fatalf("commit supporting file: %v", err)
	}

	sourceIndex, sourceName, err := openRhizomeIndex(context.Background(), repository)
	if err != nil {
		t.Fatalf("open source-local Rhizome index: %v", err)
	}
	memory, err := rhizome.ApplyBotanistAdd(rhizome.BotanistAddIntent{
		RepositoryName: sourceName,
		Category:       "design",
		Title:          "support-fact",
		Content:        "support evidence remains valid",
		Kind:           rhizome.KindFact,
		EvidencePaths:  []string{supportingFile},
		SubstrateRoot:  repository,
	})
	if err != nil {
		_ = sourceIndex.Close()
		t.Fatalf("construct evidence-bound memory: %v", err)
	}
	if err := sourceIndex.StoreMemory(context.Background(), memory); err != nil {
		_ = sourceIndex.Close()
		t.Fatalf("store source-local memory: %v", err)
	}
	if err := sourceIndex.Close(); err != nil {
		t.Fatalf("close source-local Rhizome index: %v", err)
	}

	firstStep := "managed-memory-candidate-1"
	secondStep := "managed-memory-candidate-2"
	firstRunner := newManagedWritingRunner("")
	firstRunner.releaseRun()
	secondRunner := newManagedWritingRunner("")
	secondRunner.releaseRun()
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{
		firstStep:  firstRunner,
		secondStep: secondRunner,
	})

	var candidateNumber int
	var candidateWorkspaces []string
	originalCreateWorkspace := createRunWorkspaceWithMetadataLockedFn
	t.Cleanup(func() { createRunWorkspaceWithMetadataLockedFn = originalCreateWorkspace })
	createRunWorkspaceWithMetadataLockedFn = func(ctx context.Context, sourcePath, stepID, startRevision string, metadata RunWorkspaceMetadata) (RunWorkspace, error) {
		workspace, createErr := originalCreateWorkspace(ctx, sourcePath, stepID, startRevision, metadata)
		if createErr != nil {
			return RunWorkspace{}, createErr
		}
		candidateNumber++
		candidateWorkspaces = append(candidateWorkspaces, workspace.Path)
		if candidateNumber == 2 {
			writeTaskContextFile(t, workspace.Path, supportingFile, "changed supporting evidence in candidate two\n")
			if _, gitErr := runGitCommand(ctx, workspace.Path, "add", supportingFile); gitErr != nil {
				t.Fatalf("stage changed candidate evidence: %v", gitErr)
			}
			if _, gitErr := runGitCommand(ctx, workspace.Path, "commit", "-q", "-m", "refresh candidate evidence"); gitErr != nil {
				t.Fatalf("commit changed candidate evidence: %v", gitErr)
			}
		}
		return workspace, nil
	}

	bus := eventbus.New()
	t.Cleanup(bus.Shutdown)
	var contextEvents []eventbus.Event
	bus.Subscribe(eventbus.EventTaskContextAssembled, func(event eventbus.Event) {
		contextEvents = append(contextEvents, event)
	})
	for _, stepID := range []string{firstStep, secondStep} {
		if _, runErr := (&DockerOrchestrator{
			Substrate:        repository,
			StepID:           stepID,
			SessionID:        stepID + "-session",
			EventBus:         bus,
			DisableMergeBack: true,
		}).RunSprout(context.Background(), "support evidence"); runErr != nil {
			t.Fatalf("managed RunSprout %s: %v", stepID, runErr)
		}
	}

	if len(candidateWorkspaces) != 2 {
		t.Fatalf("managed candidate workspace count = %d, want 2 (%v)", len(candidateWorkspaces), candidateWorkspaces)
	}
	for _, workspace := range candidateWorkspaces {
		if sameFilePath(workspace, repository) {
			t.Fatalf("managed candidate workspace reused canonical source: %q", workspace)
		}
	}
	if len(contextEvents) != 2 {
		t.Fatalf("task-context event count = %d, want 2: %+v", len(contextEvents), contextEvents)
	}
	firstItems, ok := contextEvents[0].Data["items"].([]map[string]interface{})
	if !ok || len(firstItems) != 1 || firstItems[0]["sourceClass"] != taskContextEvidenceMemory || firstItems[0]["status"] != string(rhizome.StatusEstablished) {
		t.Fatalf("candidate 1 did not admit established memory: %+v", contextEvents[0].Data)
	}
	secondOmissions, ok := contextEvents[1].Data["omissionCounts"].(map[string]interface{})
	if !ok || secondOmissions[taskContextOmissionMemoryStale] != 1 {
		t.Fatalf("candidate 2 did not omit changed evidence as stale: %+v", contextEvents[1].Data)
	}
	if secondItems, ok := contextEvents[1].Data["items"].([]map[string]interface{}); ok && len(secondItems) != 0 {
		t.Fatalf("candidate 2 admitted stale memory: %+v", secondItems)
	}

	storedIndex, storedName, err := openRhizomeIndex(context.Background(), repository)
	if err != nil {
		t.Fatalf("reopen source-local Rhizome index: %v", err)
	}
	defer storedIndex.Close()
	stored, found, err := storedIndex.GetMemory(context.Background(), storedName, "support-fact")
	if err != nil {
		t.Fatalf("read source-local memory after candidates: %v", err)
	}
	if !found || stored.Status != rhizome.StatusEstablished {
		t.Fatalf("candidate stale result mutated canonical source memory: found=%t status=%q", found, stored.Status)
	}
}

func TestCopyMycorrhizalCacheCopiesAbsentDestination(t *testing.T) {
	source := t.TempDir()
	runPath := t.TempDir()
	if err := os.MkdirAll(filepath.Join(source, "vendor"), 0o755); err != nil {
		t.Fatalf("create source cache: %v", err)
	}
	if err := os.WriteFile(filepath.Join(source, "vendor", "cache.txt"), []byte("host cache\n"), 0o644); err != nil {
		t.Fatalf("write source cache: %v", err)
	}

	copied, err := copyMycorrhizalCache(context.Background(), source, runPath)
	if err != nil {
		t.Fatalf("copy absent cache: %v", err)
	}
	want := filepath.Join(runPath, "vendor")
	if len(copied) != 1 || copied[0] != want {
		t.Fatalf("copied cache paths = %v, want [%q]", copied, want)
	}
	if _, err := os.Stat(filepath.Join(runPath, "vendor", "vendor")); !os.IsNotExist(err) {
		t.Fatalf("absent destination was nested as vendor/vendor, stat err = %v", err)
	}
	assertFileContents(t, filepath.Join(runPath, "vendor", "cache.txt"), "host cache\n")

	state, err := newRunWorkspaceCacheState(runPath, want)
	if err != nil {
		t.Fatalf("snapshot copied cache: %v", err)
	}
	if err := state.cleanup(); err != nil {
		t.Fatalf("cleanup copied cache: %v", err)
	}
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Fatalf("copied cache was not removed, stat err = %v", err)
	}
}

func TestCopyMycorrhizalCacheLeavesExistingDestinationUntouched(t *testing.T) {
	source := t.TempDir()
	runPath := t.TempDir()
	for _, root := range []string{source, runPath} {
		if err := os.MkdirAll(filepath.Join(root, "vendor"), 0o755); err != nil {
			t.Fatalf("create %s vendor: %v", root, err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "vendor", "cache.txt"), []byte("host cache\n"), 0o644); err != nil {
		t.Fatalf("write source cache: %v", err)
	}
	existing := filepath.Join(runPath, "vendor", "cache.txt")
	if err := os.WriteFile(existing, []byte("tracked dependency\n"), 0o644); err != nil {
		t.Fatalf("write existing run-worktree cache: %v", err)
	}

	copied, err := copyMycorrhizalCache(context.Background(), source, runPath)
	if err != nil {
		t.Fatalf("copy over existing cache: %v", err)
	}
	if len(copied) != 0 {
		t.Fatalf("existing cache was registered as disposable: %v", copied)
	}
	if _, err := os.Stat(filepath.Join(runPath, "vendor", "vendor")); !os.IsNotExist(err) {
		t.Fatalf("existing vendor was nested as vendor/vendor, stat err = %v", err)
	}
	assertFileContents(t, existing, "tracked dependency\n")
}

func TestManagedRunCopiesMycorrhizalCacheWithoutMutatingBase(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	cachePath := filepath.Join(repository, "vendor", "cache.txt")
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatalf("create cache directory: %v", err)
	}
	if err := os.WriteFile(cachePath, []byte("cached dependency\n"), 0o644); err != nil {
		t.Fatalf("write cache fixture: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repository, ".git", "info", "exclude"), []byte("/vendor/\n"), 0o644); err != nil {
		t.Fatalf("ignore cache fixture: %v", err)
	}

	stepID := "managed-cache"
	runner := newManagedWritingRunner("cache-consumer.txt")
	runner.releaseRun()
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: runner})

	if _, err := (&DockerOrchestrator{Substrate: repository, StepID: stepID, DisableMergeBack: true}).RunSprout(context.Background(), "use cache"); err != nil {
		t.Fatalf("managed cache RunSprout: %v", err)
	}
	if !capture.cacheVisible(stepID) {
		mount, _, _ := capture.get(stepID)
		entries, _ := os.ReadDir(filepath.Join(mount, "vendor"))
		t.Fatalf("managed RunWorkspace did not receive the copied Mycorrhizal cache at %q: %v", mount, entries)
	}
	mount, _, _ := capture.get(stepID)
	if _, err := os.Stat(mount); !os.IsNotExist(err) {
		t.Fatalf("unchanged copied cache left its run workspace behind, stat err = %v", err)
	}
	assertFileContents(t, cachePath, "cached dependency\n")
	assertManagedBaseClean(t, repository)
}

func TestManagedRunDoesNotCopyOverTrackedVendor(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	cachePath := filepath.Join(repository, "vendor", "cache.txt")
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatalf("create tracked vendor directory: %v", err)
	}
	if err := os.WriteFile(cachePath, []byte("tracked dependency\n"), 0o644); err != nil {
		t.Fatalf("write tracked vendor cache: %v", err)
	}
	if _, err := runGitCommand(context.Background(), repository, "add", "vendor/cache.txt"); err != nil {
		t.Fatalf("stage tracked vendor cache: %v", err)
	}
	if _, err := runGitCommand(context.Background(), repository, "commit", "-q", "-m", "tracked vendor"); err != nil {
		t.Fatalf("commit tracked vendor cache: %v", err)
	}

	var copied []string
	originalCopy := copyMycorrhizalCacheFn
	t.Cleanup(func() { copyMycorrhizalCacheFn = originalCopy })
	copyMycorrhizalCacheFn = func(ctx context.Context, sourcePath, runPath string) ([]string, error) {
		paths, err := originalCopy(ctx, sourcePath, runPath)
		copied = append([]string(nil), paths...)
		return paths, err
	}

	stepID := "tracked-vendor"
	probe := &managedTrackedCacheProbeRunner{observed: make(chan error, 1)}
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: probe})
	if _, err := (&DockerOrchestrator{Substrate: repository, StepID: stepID, DisableMergeBack: true}).RunSprout(context.Background(), "use tracked vendor"); err != nil {
		t.Fatalf("managed tracked vendor RunSprout: %v", err)
	}
	if err := <-probe.observed; err != nil {
		t.Fatal(err)
	}
	for _, path := range copied {
		if filepath.Base(path) == "vendor" {
			t.Fatalf("tracked vendor was registered as a disposable cache: %v", copied)
		}
	}
	mount, _, _ := capture.get(stepID)
	if _, err := os.Stat(mount); !os.IsNotExist(err) {
		t.Fatalf("tracked vendor run left its workspace behind, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(repository, "vendor", "vendor")); !os.IsNotExist(err) {
		t.Fatalf("managed base grew a nested vendor/vendor, stat err = %v", err)
	}
	assertFileContents(t, cachePath, "tracked dependency\n")
	assertManagedBaseClean(t, repository)
}

func TestManagedRunPreservesModifiedCopiedCache(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	cachePath := filepath.Join(repository, "vendor", "cache.txt")
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatalf("create ignored vendor directory: %v", err)
	}
	if err := os.WriteFile(cachePath, []byte("host cache\n"), 0o644); err != nil {
		t.Fatalf("write ignored vendor cache: %v", err)
	}
	if err := os.WriteFile(filepath.Join(repository, ".git", "info", "exclude"), []byte("/vendor/\n"), 0o644); err != nil {
		t.Fatalf("ignore vendor cache: %v", err)
	}

	stepID := "modified-copied-cache"
	runner := newManagedWritingRunner("vendor/cache.txt")
	runner.releaseRun()
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: runner})
	if _, err := (&DockerOrchestrator{Substrate: repository, StepID: stepID, DisableMergeBack: true}).RunSprout(context.Background(), "modify copied cache"); err == nil {
		t.Fatal("modified copied cache cleanup succeeded; it should preserve the run workspace")
	}
	mount, _, _ := capture.get(stepID)
	if _, err := os.Stat(mount); err != nil {
		t.Fatalf("modified copied cache workspace was removed: %v", err)
	}
	assertFileContents(t, cachePath, "host cache\n")
	assertManagedBaseClean(t, repository)

	// This workspace is intentionally preserved for review; remove only the
	// known run-owned worktree after restoring its generated cache content.
	if err := os.WriteFile(filepath.Join(mount, "vendor", "cache.txt"), []byte("host cache\n"), 0o644); err != nil {
		t.Fatalf("restore preserved cache before cleanup: %v", err)
	}
	baseCommit, err := runGitCommand(context.Background(), repository, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("resolve managed base commit for cleanup: %v", err)
	}
	workspace := RunWorkspace{
		Repository: repository,
		Path:       mount,
		Branch:     "sprout/task-" + stepID,
		BaseCommit: strings.TrimSpace(baseCommit),
	}
	owned, ok := runWorkspaceOwnedRef(repository, workspace.Branch, workspace.BaseCommit)
	if !ok {
		t.Fatal("preserved run workspace ownership was not recorded")
	}
	workspace.RunID = owned.RunID
	if err := workspace.Cleanup(context.Background(), ResolvedCredential{}); err != nil {
		t.Fatalf("cleanup preserved cache workspace after restoring it: %v", err)
	}
}

func TestManagedRunDoesNotHoldBaseGitLockDuringSproutExecution(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	stepID := "lock-free-execution"
	probe := &managedLockProbeRunner{repository: repository, observed: make(chan bool, 1)}
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: probe})
	if _, err := (&DockerOrchestrator{Substrate: repository, StepID: stepID, DisableMergeBack: true}).RunSprout(context.Background(), "probe execution lock"); err != nil {
		t.Fatalf("managed lock probe RunSprout: %v", err)
	}
	if !<-probe.observed {
		t.Fatal("RunWorkspace Git metadata lock remained held during autonomous Sprout execution")
	}
}

func TestManagedRunWorkspacesOverlapAndCleanupIsIndependent(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	firstID := "overlap-a"
	secondID := "overlap-b"
	first := newManagedWritingRunner("a.txt")
	second := newManagedWritingRunner("b.txt")
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{firstID: first, secondID: second})

	type result struct {
		report SproutRunReport
		err    error
	}
	results := make(chan result, 2)
	for _, stepID := range []string{firstID, secondID} {
		go func(stepID string) {
			report, err := (&DockerOrchestrator{Substrate: repository, StepID: stepID, DisableMergeBack: true}).RunSprout(context.Background(), "overlap")
			results <- result{report: report, err: err}
		}(stepID)
	}

	<-first.started
	<-second.started
	firstMount, firstSource, firstBranch := capture.get(firstID)
	secondMount, secondSource, secondBranch := capture.get(secondID)
	if firstMount == "" || secondMount == "" || firstMount == secondMount {
		t.Fatalf("live mounts = %q and %q, want distinct run workspaces", firstMount, secondMount)
	}
	if firstSource != repository || secondSource != repository {
		t.Fatalf("live sources = %q and %q, want managed base %q", firstSource, secondSource, repository)
	}
	if firstBranch != "sprout/task-"+firstID || secondBranch != "sprout/task-"+secondID {
		t.Fatalf("live branches = %q and %q, want step-scoped branches", firstBranch, secondBranch)
	}
	assertManagedBaseClean(t, repository)

	first.releaseRun()
	second.releaseRun()
	for range []int{0, 1} {
		outcome := <-results
		if outcome.err != nil {
			t.Fatalf("overlapping RunSprout: %v", outcome.err)
		}
		if outcome.report.Outcome != SproutOutcomeComplete {
			t.Fatalf("overlapping outcome = %q, want %q", outcome.report.Outcome, SproutOutcomeComplete)
		}
	}
	if _, err := os.Stat(firstMount); !os.IsNotExist(err) {
		t.Fatalf("cleanup of run A left its workspace at %q, stat err = %v", firstMount, err)
	}
	if _, err := os.Stat(secondMount); !os.IsNotExist(err) {
		t.Fatalf("cleanup of run B left its workspace at %q, stat err = %v", secondMount, err)
	}
	if _, err := runGitCommand(context.Background(), repository, "show", "sprout/task-"+firstID+":a.txt"); err != nil {
		t.Fatalf("run A Fruit missing after run B cleanup: %v", err)
	}
	if _, err := runGitCommand(context.Background(), repository, "show", "sprout/task-"+secondID+":b.txt"); err != nil {
		t.Fatalf("run B Fruit missing after run A cleanup: %v", err)
	}
	assertManagedBaseClean(t, repository)
}

func TestManagedRunDetachedWorkspaceLivesUntilTerminalEnding(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	writeSubstratesYAML(t, filepath.Join(mustGetwd(), "substrates.yaml"), `
substrates:
  managed:
    checkout:
      mode: managed
    patience:
      growth: 1s
`)
	runner := newManagedWritingRunner("")
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{"detached-managed": runner})
	terminal := make(chan struct{}, 1)

	report, err := (&DockerOrchestrator{
		Substrate:  "managed",
		StepID:     "detached-managed",
		OnTerminal: func(SproutRunReport, error) { terminal <- struct{}{} },
	}).RunSprout(context.Background(), "hold managed run")
	if err != nil {
		t.Fatalf("detached managed RunSprout: %v", err)
	}
	if report.Outcome != SproutOutcomeDetached {
		t.Fatalf("outcome = %q, want %q", report.Outcome, SproutOutcomeDetached)
	}
	mount, source, branch := capture.get("detached-managed")
	if mount == "" || source != repository || branch != "sprout/task-detached-managed" {
		t.Fatalf("detached capture = mount %q source %q branch %q", mount, source, branch)
	}
	if _, err := os.Stat(mount); err != nil {
		t.Fatalf("detached RunWorkspace disappeared before terminal ending: %v", err)
	}
	assertManagedBaseClean(t, repository)

	runner.releaseRun()
	select {
	case <-terminal:
	case <-time.After(5 * time.Second):
		t.Fatal("detached managed run never reached terminal ending")
	}
	if _, err := os.Stat(mount); !os.IsNotExist(err) {
		t.Fatalf("detached RunWorkspace was not cleaned after terminal ending, stat err = %v", err)
	}
}

func TestManagedRunFailureCleansItsGeneratedState(t *testing.T) {
	repository := prepareManagedRunRepository(t)
	stepID := "managed-preflight-failure"
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{})
	originalRepoMap := generateRepoMapFn
	t.Cleanup(func() { generateRepoMapFn = originalRepoMap })
	generateRepoMapFn = func(_ context.Context, mountPath string) (string, error) {
		path := filepath.Join(mountPath, tendrilStateDirectory, "genome", repositoryMapFile)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, []byte("generated before failure\n"), 0o644); err != nil {
			return "", err
		}
		return "", errors.New("controlled repository-map failure")
	}

	if _, err := (&DockerOrchestrator{Substrate: repository, StepID: stepID, DisableMergeBack: true}).RunSprout(context.Background(), "fail after allocation"); err == nil {
		t.Fatal("managed preflight failure returned nil")
	}
	if branchExists(t, repository, "sprout/task-"+stepID) {
		t.Fatal("managed preflight failure left its run branch behind")
	}
	assertManagedBaseClean(t, repository)
	if _, err := os.Stat(filepath.Join(repository, ".tendril")); !os.IsNotExist(err) {
		t.Fatalf("managed preflight failure left generated Tendril state in base, stat err = %v", err)
	}
}

func TestRunSproutRemoteManagedCheckoutUsesRunWorkspace(t *testing.T) {
	clearLLMEnv(t)
	t.Setenv("DEFAULT_LLM_PROVIDER", "google")
	t.Setenv("GOOGLE_API_KEY", "google-key")
	t.Setenv("TENDRIL_TERRARIUM_PROVIDER", "docker")
	managedRoot := t.TempDir()
	t.Setenv("TENDRIL_MANAGED_CHECKOUT_ROOT", managedRoot)
	t.Setenv("HOME", t.TempDir())
	chdirToTempDir(t)

	source := t.TempDir()
	ctx := context.Background()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "remote@example.invalid"},
		{"config", "user.name", "Remote Managed Test"},
	} {
		if _, err := runGitCommand(ctx, source, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "remote.txt"), []byte("remote\n"), 0o644); err != nil {
		t.Fatalf("write remote seed: %v", err)
	}
	if _, err := runGitCommand(ctx, source, "add", "remote.txt"); err != nil {
		t.Fatalf("stage remote seed: %v", err)
	}
	if _, err := runGitCommand(ctx, source, "commit", "-q", "-m", "remote seed"); err != nil {
		t.Fatalf("commit remote seed: %v", err)
	}
	writeSubstratesYAML(t, filepath.Join(mustGetwd(), "substrates.yaml"), "substrates:\n  remote:\n    url: "+source+"\n    branch: main\n    checkout:\n      mode: managed\n")

	stepID := "remote-managed"
	runner := newManagedWritingRunner("")
	runner.releaseRun()
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: runner})
	if _, err := (&DockerOrchestrator{Substrate: "remote", StepID: stepID, DisableMergeBack: true}).RunSprout(ctx, "read remote"); err != nil {
		t.Fatalf("remote managed RunSprout: %v", err)
	}

	mount, backing, branch := capture.get(stepID)
	wantBacking := filepath.Join(managedRoot, "remote")
	if backing != wantBacking {
		t.Fatalf("remote source = %q, want persistent managed checkout %q", backing, wantBacking)
	}
	if mount == backing {
		t.Fatalf("remote managed mount reused persistent checkout %q", mount)
	}
	if branch != "sprout/task-"+stepID {
		t.Fatalf("remote run branch = %q, want sprout/task-%s", branch, stepID)
	}
	assertManagedBaseClean(t, backing)
}

func TestRunSproutRemoteEphemeralCheckoutKeepsExistingLifecycle(t *testing.T) {
	clearLLMEnv(t)
	t.Setenv("DEFAULT_LLM_PROVIDER", "google")
	t.Setenv("GOOGLE_API_KEY", "google-key")
	t.Setenv("TENDRIL_TERRARIUM_PROVIDER", "docker")
	t.Setenv("TENDRIL_MANAGED_CHECKOUT_ROOT", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	chdirToTempDir(t)

	source := t.TempDir()
	ctx := context.Background()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "ephemeral@example.invalid"},
		{"config", "user.name", "Ephemeral Test"},
		{"commit", "--allow-empty", "-q", "-m", "seed"},
	} {
		if _, err := runGitCommand(ctx, source, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	writeSubstratesYAML(t, filepath.Join(mustGetwd(), "substrates.yaml"), "substrates:\n  ephemeral:\n    url: "+source+"\n    branch: main\n    checkout:\n      mode: ephemeral\n")

	stepID := "remote-ephemeral"
	runner := newManagedWritingRunner("")
	runner.releaseRun()
	capture := newManagedRunCapture()
	installManagedRunSeams(t, capture, map[string]sproutRunner{stepID: runner})
	originalCreateWorkspace := createRunWorkspaceWithMetadataLockedFn
	t.Cleanup(func() { createRunWorkspaceWithMetadataLockedFn = originalCreateWorkspace })
	createRunWorkspaceWithMetadataLockedFn = func(context.Context, string, string, string, RunWorkspaceMetadata) (RunWorkspace, error) {
		t.Fatal("ephemeral checkout was routed through RunWorkspace")
		return RunWorkspace{}, nil
	}

	if _, err := (&DockerOrchestrator{Substrate: "ephemeral", StepID: stepID, DisableMergeBack: true}).RunSprout(ctx, "read ephemeral"); err != nil {
		t.Fatalf("ephemeral RunSprout: %v", err)
	}
	mount, sourcePath, _ := capture.get(stepID)
	if mount == "" || !strings.HasPrefix(mount, os.TempDir()) {
		t.Fatalf("ephemeral mount = %q, want a temporary checkout", mount)
	}
	if sourcePath != mount {
		t.Fatalf("ephemeral source = %q, mount = %q; existing ephemeral path should remain direct", sourcePath, mount)
	}
	if isManagedCheckoutPath(mount) {
		t.Fatalf("ephemeral mount %q was classified as managed", mount)
	}
	if _, err := os.Stat(mount); !os.IsNotExist(err) {
		t.Fatalf("ephemeral checkout was not removed after the run, stat err = %v", err)
	}
}

func TestCheckoutPathStillUsesShadowWorktree(t *testing.T) {
	clearLLMEnv(t)
	t.Setenv("DEFAULT_LLM_PROVIDER", "google")
	t.Setenv("GOOGLE_API_KEY", "google-key")
	t.Setenv("TENDRIL_TERRARIUM_PROVIDER", "docker")
	repository := t.TempDir()
	ctx := context.Background()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "path@example.invalid"},
		{"config", "user.name", "Path Checkout Test"},
		{"commit", "--allow-empty", "-q", "-m", "seed"},
	} {
		if _, err := runGitCommand(ctx, repository, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	managedRoot := os.Getenv("TENDRIL_MANAGED_CHECKOUT_ROOT")
	t.Setenv("HOME", mustGetwd())
	writeSubstratesYAML(t, filepath.Join(mustGetwd(), "substrates.yaml"), "substrates:\n  local:\n    path: "+repository+"\n    checkout:\n      mode: path\n      path: "+repository+"\n")

	originalPreflight := runSproutPreflightChecksFn
	originalRepoMap := generateRepoMapFn
	originalMemoryMap := generateMemoryMapFn
	originalEnsure := ensureSproutImageFn
	originalShadow := createShadowWorktreeFn
	originalRemove := removeShadowWorktreeFn
	originalStart := startTerrariumSessionFn
	originalNew := newSproutFn
	originalCollect := collectStageableFilesFn
	t.Cleanup(func() {
		runSproutPreflightChecksFn = originalPreflight
		generateRepoMapFn = originalRepoMap
		generateMemoryMapFn = originalMemoryMap
		ensureSproutImageFn = originalEnsure
		createShadowWorktreeFn = originalShadow
		removeShadowWorktreeFn = originalRemove
		startTerrariumSessionFn = originalStart
		newSproutFn = originalNew
		collectStageableFilesFn = originalCollect
	})
	runSproutPreflightChecksFn = func(_ context.Context, _ *llm.Client) error { return nil }
	generateRepoMapFn = func(context.Context, string) (string, error) { return "", nil }
	generateMemoryMapFn = func(context.Context, string) (string, error) { return "", nil }
	ensureSproutImageFn = func(context.Context, string) error { return nil }
	shadowPath := filepath.Join(t.TempDir(), "shadow")
	if err := os.MkdirAll(shadowPath, 0o755); err != nil {
		t.Fatalf("mkdir shadow: %v", err)
	}
	shadowCalls := 0
	createShadowWorktreeFn = func(sourcePath, branch string) (string, error) {
		shadowCalls++
		return shadowPath, nil
	}
	removeShadowWorktreeFn = func(sourcePath, path string) {}
	var mounted string
	startTerrariumSessionFn = func(_ context.Context, _ string, _ string, mountPath string, _ bool, _ []string, _ []string, _ time.Duration, _ ...terrarium.ActivationObserver) (toolSession, error) {
		mounted = mountPath
		return &stubToolSession{}, nil
	}
	newSproutFn = func(context.Context, string, string, string, llmCaller, toolSession, *eventbus.Bus, string, string, string) (sproutRunner, error) {
		return &stubSproutRunner{result: sproutResult{Response: "path"}}, nil
	}
	collectStageableFilesFn = func(context.Context, string, ...string) ([]string, error) { return []string{}, nil }

	if _, err := (&DockerOrchestrator{Substrate: "local", StepID: "path-unchanged", DisableMergeBack: true}).RunSprout(ctx, "path"); err != nil {
		t.Fatalf("path RunSprout: %v", err)
	}
	if shadowCalls != 1 || mounted != shadowPath {
		t.Fatalf("path execution used shadow %q %d time(s), want %q exactly once; managed root was %q", mounted, shadowCalls, shadowPath, managedRoot)
	}
}
