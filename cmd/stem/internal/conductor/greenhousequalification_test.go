//go:build greenhouse_qualification

package conductor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateGreenhouseQualificationPlot(t *testing.T) {
	repository := strings.TrimSpace(os.Getenv("GREENHOUSE_FIXTURE_SUBSTRATE_ALPHA"))
	evidenceDir := strings.TrimSpace(os.Getenv("GREENHOUSE_QUALIFICATION_EVIDENCE_DIR"))
	fixtureHome := strings.TrimSpace(os.Getenv("GREENHOUSE_FIXTURE_HOME"))
	if repository == "" || evidenceDir == "" || fixtureHome == "" {
		t.Fatal("disposable Substrate, Stem home, and qualification evidence directory are required")
	}
	// The conductor package's TestMain uses a private temporary HOME for normal
	// test isolation. This tagged workflow fixture must share the packaged
	// disposable Stem's explicit HOME so its real RunWorkspace persists for the
	// browser-driven lifecycle inspection and Delete.
	t.Setenv("HOME", fixtureHome)

	baseCommit, err := runGitCommand(context.Background(), repository, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		t.Fatalf("resolve disposable Substrate base: %v", err)
	}
	baseCommit = strings.TrimSpace(baseCommit)
	workspace, err := CreateRunWorkspaceWithMetadata(
		context.Background(),
		repository,
		"greenhouse-qualification-clean",
		baseCommit,
		RunWorkspaceMetadata{Substrate: "greenhouse-qualification-alpha"},
	)
	if err != nil {
		t.Fatalf("create clean disposable RunWorkspace: %v", err)
	}

	branchHead, err := runGitCommand(context.Background(), repository, "rev-parse", "--verify", "refs/heads/"+workspace.Branch+"^{commit}")
	if err != nil {
		t.Fatalf("resolve disposable RunWorkspace branch: %v", err)
	}
	branchHead = strings.TrimSpace(branchHead)
	if branchHead != baseCommit {
		t.Fatalf("empty qualification branch head = %q, want recorded base %q", branchHead, baseCommit)
	}
	uniqueCommits, err := runGitCommand(
		context.Background(),
		repository,
		"rev-list",
		"--count",
		baseCommit+"..refs/heads/"+workspace.Branch,
	)
	if err != nil {
		t.Fatalf("count unique qualification branch commits: %v", err)
	}
	if strings.TrimSpace(uniqueCommits) != "0" {
		t.Fatalf("qualification branch has unique commits: %s", strings.TrimSpace(uniqueCommits))
	}
	workspaceStatus, err := runGitCommand(context.Background(), workspace.Path, "status", "--porcelain")
	if err != nil {
		t.Fatalf("inspect disposable RunWorkspace: %v", err)
	}
	if strings.TrimSpace(workspaceStatus) != "" {
		t.Fatalf("qualification RunWorkspace is not clean: %s", strings.TrimSpace(workspaceStatus))
	}

	fixture := struct {
		AllocationRunID string `json:"allocationRunId"`
		Repository      string `json:"repository"`
		Path            string `json:"path"`
		Branch          string `json:"branch"`
		BaseCommit      string `json:"baseCommit"`
		BranchHead      string `json:"branchHead"`
		UniqueCommits   int    `json:"uniqueCommits"`
		WorkspaceExists bool   `json:"workspaceExists"`
		BranchExists    bool   `json:"branchExists"`
	}{
		AllocationRunID: workspace.RunID,
		Repository:      repository,
		Path:            workspace.Path,
		Branch:          workspace.Branch,
		BaseCommit:      baseCommit,
		BranchHead:      branchHead,
		UniqueCommits:   0,
		WorkspaceExists: true,
		BranchExists:    true,
	}
	data, err := json.MarshalIndent(fixture, "", "  ")
	if err != nil {
		t.Fatalf("marshal qualification Plot fixture: %v", err)
	}
	if err := os.MkdirAll(evidenceDir, 0o700); err != nil {
		t.Fatalf("create qualification evidence directory: %v", err)
	}
	fixturePath := filepath.Join(evidenceDir, "plot-delete-fixture.json")
	if err := os.WriteFile(fixturePath, append(data, '\n'), 0o600); err != nil {
		t.Fatalf("write qualification Plot fixture: %v", err)
	}
	t.Logf("created clean RunWorkspace %s on empty owned local branch %s", workspace.RunID, workspace.Branch)
}
