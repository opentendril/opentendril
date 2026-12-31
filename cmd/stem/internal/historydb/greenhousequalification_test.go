//go:build greenhouse_qualification

package historydb

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/opentendril/opentendril/cmd/stem/internal/eventbus"
	"github.com/opentendril/opentendril/cmd/stem/internal/session"
)

func TestWriteGreenhouseQualificationFixture(t *testing.T) {
	database := strings.TrimSpace(os.Getenv("GREENHOUSE_FIXTURE_DATABASE"))
	alpha := strings.TrimSpace(os.Getenv("GREENHOUSE_FIXTURE_SUBSTRATE_ALPHA"))
	beta := strings.TrimSpace(os.Getenv("GREENHOUSE_FIXTURE_SUBSTRATE_BETA"))
	if database == "" && alpha == "" && beta == "" {
		t.Skip("Greenhouse qualification fixture paths are not configured")
	}
	if database == "" || alpha == "" || beta == "" {
		t.Fatal("Greenhouse qualification fixture requires a database and both Substrates")
	}

	ctx := context.Background()
	store, err := Open(ctx, database)
	if err != nil {
		t.Fatalf("open disposable HistoryDB: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Errorf("close disposable HistoryDB: %v", err)
		}
	}()

	now := time.Now().UTC().Truncate(time.Second)
	fixtures := []struct {
		name     string
		path     string
		lastSeen time.Time
	}{
		{name: "alpha", path: alpha, lastSeen: now},
		{name: "beta", path: beta, lastSeen: now.Add(-time.Minute)},
	}
	for _, fixture := range fixtures {
		branch := qualificationGitValue(t, fixture.path, "branch", "--show-current")
		commit := qualificationGitValue(t, fixture.path, "rev-parse", "HEAD")
		substrate := "greenhouse-qualification-" + fixture.name
		phytomer := "tendril-greenhouse-qualification-" + fixture.name
		if err := store.SaveSession(ctx, session.Phytomer{
			ID:           phytomer,
			Origin:       session.OriginCLI,
			CreatedAt:    fixture.lastSeen,
			LastActiveAt: fixture.lastSeen,
			Preferences:  session.Preferences{Substrate: substrate},
		}); err != nil {
			t.Fatalf("save disposable Phytomer %s: %v", fixture.name, err)
		}
		runID := "sprout-greenhouse-qualification-" + fixture.name
		stepID := "greenhouse-qualification-" + fixture.name
		if err := store.RecordSproutRun(ctx, SproutRun{
			RunID:                 runID,
			SessionID:             phytomer,
			StepID:                stepID,
			Origin:                session.OriginCLI,
			Substrate:             substrate,
			Transcript:            "Qualification Fruit " + fixture.name,
			Status:                "matured",
			Output:                "Disposable qualification Sprout output.",
			StartedAt:             fixture.lastSeen,
			FinishedAt:            fixture.lastSeen,
			FruitRepository:       "local:" + substrate,
			FruitWorkspace:        filepath.Clean(fixture.path),
			FruitBranch:           branch,
			FruitCommit:           commit,
			FruitPublicationState: FruitPublicationLocalOnly,
			FruitCreatedAt:        fixture.lastSeen,
		}); err != nil {
			t.Fatalf("save disposable Fruit %s: %v", fixture.name, err)
		}

		changedFiles := strings.Fields(qualificationGitValue(t, fixture.path, "show", "--format=", "--name-only", "HEAD"))
		if len(changedFiles) == 0 {
			t.Fatal("disposable qualification Substrate has no captured changed files")
		}
		diff := qualificationGitValue(t, fixture.path, "show", "--format=", "--no-ext-diff", "HEAD")
		if output, err := exec.Command("git", "-C", fixture.path, "show", "--check", "--format=", "HEAD").CombinedOutput(); err != nil {
			t.Fatalf("verify disposable Substrate commit: %s: %v", strings.TrimSpace(string(output)), err)
		}
		seed := SeedRun{
			Handle:                  "seed-greenhouse-qualification-" + fixture.name,
			PhytomerID:              phytomer,
			Substrate:               substrate,
			Goal:                    "Qualification Fruit " + fixture.name,
			Status:                  "settled",
			ExecutionOutcome:        "completed",
			VerificationOutcome:     "passed",
			Iterations:              1,
			Branch:                  branch,
			Commit:                  commit,
			FruitRepository:         "local:" + substrate,
			FruitPublicationState:   FruitPublicationLocalOnly,
			StartedAt:               fixture.lastSeen,
			FinishedAt:              fixture.lastSeen,
		}
		if fixture.name == "alpha" {
			seed.Diff = diff
			seed.Logs = "Disposable qualification: git show --check --format= HEAD passed."
			seed.VerificationDiagnostics = []SeedVerificationDiagnostic{{Iteration: 1, Outcome: "passed", TimedOut: false, Message: "git show --check --format= HEAD"}}
		}
		if err := store.RecordSeedRun(ctx, seed); err != nil {
			t.Fatalf("save disposable Seed evidence for %s: %v", fixture.name, err)
		}
		if err := store.RecordEvent(ctx, eventbus.Event{
			Type:      eventbus.EventSproutMatured,
			Timestamp: fixture.lastSeen,
			Source:    stepID,
			SessionID: phytomer,
			Data:      map[string]interface{}{"filesModified": changedFiles},
		}); err != nil {
			t.Fatalf("save disposable changed-file event for %s: %v", fixture.name, err)
		}
	}
}

func qualificationGitValue(t *testing.T, repository string, args ...string) string {
	t.Helper()
	commandArgs := append([]string{"-C", repository}, args...)
	output, err := exec.Command("git", commandArgs...).Output()
	if err != nil {
		t.Fatalf("read disposable Substrate Git evidence: %v", err)
	}
	return strings.TrimSpace(string(output))
}
