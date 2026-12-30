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
		if err := store.RecordSproutRun(ctx, SproutRun{
			RunID:                 "sprout-greenhouse-qualification-" + fixture.name,
			SessionID:             phytomer,
			StepID:                "greenhouse-qualification-" + fixture.name,
			Origin:                session.OriginCLI,
			Substrate:             substrate,
			Transcript:            "Qualification Fruit " + fixture.name,
			Status:                "matured",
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
