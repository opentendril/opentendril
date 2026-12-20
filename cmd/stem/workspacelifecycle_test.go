package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/opentendril/opentendril/cmd/stem/internal/conductor"
	"github.com/opentendril/opentendril/cmd/stem/internal/core"
	"github.com/opentendril/opentendril/internal/release"
)

type staticReleaseObserver struct{ observation release.Observation }

func (s staticReleaseObserver) Snapshot() release.Observation { return s.observation }

func initWorkspaceTestRepo(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Workspace Test",
			"GIT_AUTHOR_EMAIL=workspace@example.com",
			"GIT_COMMITTER_NAME=Workspace Test",
			"GIT_COMMITTER_EMAIL=workspace@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "base.txt")
	runGit("commit", "-q", "-m", "base")
	base := runGit("rev-parse", "HEAD")
	runGit("update-ref", "refs/remotes/origin/main", base)
	runGit("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	return base
}

func TestWorkspaceRoutesAbsentFromPublicMuxAndMCP(t *testing.T) {
	fixture := newRemoteMuxTestFixture(t, "grants:\n  claude:\n    operationClasses: [git.status]\n    substrates: [demo]\n", core.NewService(nil))
	token, err := fixture.signer.MintAccessToken("claude", time.Minute, core.AccessTokenScope{})
	if err != nil {
		t.Fatalf("mint token: %v", err)
	}
	headers := map[string]string{"Authorization": "Bearer " + token}

	routes := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/v1/lifecycle/run-workspaces/alloc-1", ""},
		{http.MethodPost, "/v1/lifecycle/run-workspaces/alloc-1/reconcile", `{}`},
		{http.MethodPost, "/v1/lifecycle/run-workspaces/alloc-1/abandon", `{"confirm":true}`},
		{http.MethodPost, "/v1/lifecycle/delegated-workspaces/inspect", `{"pollen":"claude","substrate":"demo"}`},
		{http.MethodPost, "/v1/lifecycle/delegated-workspaces/abandon", `{"pollen":"claude","substrate":"demo","confirm":true}`},
	}
	for _, route := range routes {
		res := serveMuxRequest(fixture.mux, route.method, route.path, route.body, headers)
		if res.Code != http.StatusNotFound {
			t.Fatalf("public %s %s = %d, want 404 (%s)", route.method, route.path, res.Code, res.Body.String())
		}
		_, pattern := fixture.mux.Handler(httptest.NewRequest(route.method, route.path, nil))
		if pattern != "" {
			t.Fatalf("public mux matched %s %s as %q", route.method, route.path, pattern)
		}
	}

	// MCP tools/list must not advertise workspace lifecycle tools.
	listResp := serveMuxRequest(fixture.mux, http.MethodPost, "/v1", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, headers)
	if listResp.Code != http.StatusOK {
		t.Fatalf("MCP tools/list = %d (%s)", listResp.Code, listResp.Body.String())
	}
	var listed struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(listResp.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode MCP tools/list: %v", err)
	}
	for _, tool := range listed.Result.Tools {
		lower := strings.ToLower(tool.Name)
		if strings.Contains(lower, "workspace") || strings.Contains(lower, "lifecycle") || strings.Contains(lower, "abandon") || strings.Contains(lower, "reconcile") {
			t.Fatalf("MCP tools/list exposed workspace control %q", tool.Name)
		}
	}
	callResp := serveMuxRequest(fixture.mux, http.MethodPost, "/v1", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"workspaceAbandon","arguments":{"pollen":"claude","substrate":"demo","confirm":true}}}`, headers)
	if callResp.Code != http.StatusOK || !strings.Contains(callResp.Body.String(), `"isError":true`) && !strings.Contains(callResp.Body.String(), `"error":`) {
		t.Fatalf("MCP workspaceAbandon was not denied: %d %s", callResp.Code, callResp.Body.String())
	}
}

func TestWorkspaceRoutesEndToEndSafetyAndReleaseObservation(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repoRoot := t.TempDir()
	t.Chdir(repoRoot)

	repo := filepath.Join(t.TempDir(), "demo")
	base := initWorkspaceTestRepo(t, repo)
	if err := os.MkdirAll(filepath.Join(home, ".tendril"), 0o700); err != nil {
		t.Fatal(err)
	}
	configYAML := "substrates:\n  demo:\n    path: " + repo + "\n    branch: main\n"
	if err := os.WriteFile(filepath.Join(home, ".tendril", "substrates.yaml"), []byte(configYAML), 0o600); err != nil {
		t.Fatal(err)
	}

	// Create a clean delegated workspace with committed Fruit and verify safe abandonment.
	delegated, err := conductor.ResolveDelegatedWorkspaceWithDefaultBranch(ctx, "demo", repo, "claude", conductor.ResolvedCredential{}, "main")
	if err != nil {
		t.Fatalf("create delegated workspace: %v", err)
	}
	// Create a clean RunWorkspace with committed Fruit, plus a dirty one.
	fruitRun, err := conductor.CreateRunWorkspace(ctx, repo, "fruit-run", base)
	if err != nil {
		t.Fatalf("create fruit run workspace: %v", err)
	}
	if err := os.WriteFile(filepath.Join(fruitRun.Path, "run-fruit.txt"), []byte("saved run fruit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "run-fruit.txt"}, {"commit", "-q", "-m", "run fruit"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = fruitRun.Path
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, runErr := cmd.CombinedOutput(); runErr != nil {
			t.Fatalf("git %v: %v\n%s", args, runErr, out)
		}
	}

	workAdmission := core.NewWorkAdmission()
	started := make(chan struct{})
	releaseExec := make(chan struct{})
	service := core.NewService(nil).
		WithWorkAdmission(workAdmission).
		WithRunWorkspace(runWorkspaceLifecycleOperations(nil)).
		WithDelegatedWorkspace(delegatedWorkspaceLifecycleOperations()).
		WithSprout(core.SproutOperations{
			Run: func(context.Context, core.SproutSpec) (core.SproutRunReport, error) {
				close(started)
				<-releaseExec
				return core.SproutRunReport{Outcome: "complete"}, nil
			},
		})
	fixture := newRemoteMuxTestFixture(t, "", service)
	fixture.deps.AdminKey = "botanist-key"
	fixture.deps.WorkAdmission = workAdmission
	fixture.deps.ReleaseObserver = staticReleaseObserver{observation: release.Observation{
		InstalledVersion: "0.5.4",
		AvailableVersion: "0.5.5",
		State:            "available",
	}}
	mux := buildServeMux(fixture.deps)
	botanist := map[string]string{"Authorization": "Bearer botanist-key"}

	// Unconfigured Substrate and raw filesystem path are refused on delegated inspect/abandon.
	for _, sub := range []string{"stranger", repo} {
		body, _ := json.Marshal(map[string]string{"pollen": "claude", "substrate": sub})
		res := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/delegated-workspaces/inspect", string(body), botanist)
		if res.Code != http.StatusNotFound {
			t.Fatalf("delegated inspect substrate=%q status=%d want 404 (%s)", sub, res.Code, res.Body.String())
		}
	}

	// Non-exact allocation ID with percent-encoded space is rejected.
	res := serveMuxRequest(mux, http.MethodGet, "/v1/lifecycle/run-workspaces/"+fruitRun.RunID+"%20", "", botanist)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("non-exact run ID status = %d, want 400 (%s)", res.Code, res.Body.String())
	}

	// Inspect fresh RunWorkspace report.
	res = serveMuxRequest(mux, http.MethodGet, "/v1/lifecycle/run-workspaces/"+fruitRun.RunID, "", botanist)
	if res.Code != http.StatusOK {
		t.Fatalf("inspect run = %d (%s)", res.Code, res.Body.String())
	}
	var inspectedRun core.RunWorkspaceReport
	if err := json.Unmarshal(res.Body.Bytes(), &inspectedRun); err != nil {
		t.Fatal(err)
	}
	encodedRun, _ := json.Marshal(map[string]any{"confirm": true, "expected": inspectedRun})

	// Active Sprout execution excludes workspace mutation.
	execDone := make(chan error, 1)
	go func() {
		_, runErr := service.SproutRun(context.Background(), core.SproutRunInput{Transcript: "busy", Substrate: "demo"})
		execDone <- runErr
	}()
	<-started
	busyRes := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/run-workspaces/"+fruitRun.RunID+"/abandon", string(encodedRun), botanist)
	if busyRes.Code != http.StatusConflict {
		t.Fatalf("abandon during active execution = %d, want 409 (%s)", busyRes.Code, busyRes.Body.String())
	}
	close(releaseExec)
	if runErr := <-execDone; runErr != nil {
		t.Fatalf("SproutRun: %v", runErr)
	}

	// Upgrade quiescence excludes workspace mutation.
	const ownerToken = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	closeRes := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/work-admission", `{"action":"close","ownerToken":"`+ownerToken+`"}`, botanist)
	if closeRes.Code != http.StatusOK {
		t.Fatalf("close work admission = %d (%s)", closeRes.Code, closeRes.Body.String())
	}
	quiesceRes := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/run-workspaces/"+fruitRun.RunID+"/abandon", string(encodedRun), botanist)
	if quiesceRes.Code != http.StatusServiceUnavailable {
		t.Fatalf("abandon during quiescence = %d, want 503 (%s)", quiesceRes.Code, quiesceRes.Body.String())
	}
	openRes := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/work-admission", `{"action":"open","ownerToken":"`+ownerToken+`"}`, botanist)
	if openRes.Code != http.StatusOK {
		t.Fatalf("open work admission = %d (%s)", openRes.Code, openRes.Body.String())
	}

	// Dirty mutation after inspect causes stale confirmation refusal and preserves file.
	dirtyFile := filepath.Join(fruitRun.Path, "late.txt")
	if err := os.WriteFile(dirtyFile, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	staleRes := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/run-workspaces/"+fruitRun.RunID+"/abandon", string(encodedRun), botanist)
	if staleRes.Code != http.StatusConflict {
		t.Fatalf("stale abandon = %d, want 409 (%s)", staleRes.Code, staleRes.Body.String())
	}
	// Even re-inspecting and confirming the dirty state is refused server-side.
	res = serveMuxRequest(mux, http.MethodGet, "/v1/lifecycle/run-workspaces/"+fruitRun.RunID, "", botanist)
	if res.Code != http.StatusOK {
		t.Fatalf("re-inspect dirty = %d (%s)", res.Code, res.Body.String())
	}
	var dirtyReport core.RunWorkspaceReport
	if err := json.Unmarshal(res.Body.Bytes(), &dirtyReport); err != nil {
		t.Fatal(err)
	}
	encodedDirty, _ := json.Marshal(map[string]any{"confirm": true, "expected": dirtyReport})
	dirtyRes := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/run-workspaces/"+fruitRun.RunID+"/abandon", string(encodedDirty), botanist)
	if dirtyRes.Code != http.StatusConflict {
		t.Fatalf("dirty abandon = %d, want 409 (%s)", dirtyRes.Code, dirtyRes.Body.String())
	}
	if _, err := os.Stat(dirtyFile); err != nil {
		t.Fatalf("dirty file removed: %v", err)
	}

	// Remove dirty file, re-inspect, and confirm clean Fruit-preserving abandonment.
	if err := os.Remove(dirtyFile); err != nil {
		t.Fatal(err)
	}
	res = serveMuxRequest(mux, http.MethodGet, "/v1/lifecycle/run-workspaces/"+fruitRun.RunID, "", botanist)
	if res.Code != http.StatusOK {
		t.Fatalf("re-inspect clean = %d (%s)", res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &inspectedRun); err != nil {
		t.Fatal(err)
	}
	encodedRun, _ = json.Marshal(map[string]any{"confirm": true, "expected": inspectedRun})
	abandonRes := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/run-workspaces/"+fruitRun.RunID+"/abandon", string(encodedRun), botanist)
	if abandonRes.Code != http.StatusOK {
		t.Fatalf("clean run abandon = %d (%s)", abandonRes.Code, abandonRes.Body.String())
	}
	var runResult core.RunWorkspaceResult
	if err := json.Unmarshal(abandonRes.Body.Bytes(), &runResult); err != nil {
		t.Fatal(err)
	}
	if !runResult.WorkspaceRemoved || runResult.BranchDeleted || !runResult.BranchPreserved {
		t.Fatalf("run abandon result = %+v, want worktree removed and Fruit branch preserved", runResult)
	}
	showOut, err := exec.Command("git", "-C", repo, "show", "refs/heads/"+fruitRun.Branch+":run-fruit.txt").Output()
	if err != nil || strings.TrimSpace(string(showOut)) != "saved run fruit" {
		t.Fatalf("preserved RunWorkspace Fruit = %q err=%v", showOut, err)
	}

	// Lifecycle inventory resolves the canonical $HOME/.tendril/substrates.yaml
	// even though the Stem working directory is a separate directory.
	initialInvRes := serveMuxRequest(mux, http.MethodGet, "/v1/lifecycle", "", botanist)
	if initialInvRes.Code != http.StatusOK {
		t.Fatalf("initial GET /v1/lifecycle = %d (%s)", initialInvRes.Code, initialInvRes.Body.String())
	}
	var initialInv core.LifecycleInventory
	if err := json.Unmarshal(initialInvRes.Body.Bytes(), &initialInv); err != nil {
		t.Fatal(err)
	}
	if len(initialInv.DelegatedWorkspaces) != 1 ||
		initialInv.DelegatedWorkspaces[0].Substrate != "demo" ||
		initialInv.DelegatedWorkspaces[0].Pollen != "claude" ||
		!initialInv.DelegatedWorkspaces[0].WorkspaceVerified {
		t.Fatalf("initial delegated inventory from separate CWD = %+v, want verified demo/claude", initialInv.DelegatedWorkspaces)
	}

	// Delegated workspace inspect and clean abandonment preserving committed Fruit.
	if err := os.WriteFile(filepath.Join(delegated.Path, "del-fruit.txt"), []byte("saved delegated fruit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "del-fruit.txt"}, {"commit", "-q", "-m", "delegated fruit"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = delegated.Path
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, runErr := cmd.CombinedOutput(); runErr != nil {
			t.Fatalf("git %v: %v\n%s", args, runErr, out)
		}
	}
	delInspectRes := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/delegated-workspaces/inspect", `{"pollen":"claude","substrate":"demo"}`, botanist)
	if delInspectRes.Code != http.StatusOK {
		t.Fatalf("delegated inspect = %d (%s)", delInspectRes.Code, delInspectRes.Body.String())
	}
	var delReport core.DelegatedWorkspaceReport
	if err := json.Unmarshal(delInspectRes.Body.Bytes(), &delReport); err != nil {
		t.Fatal(err)
	}
	encodedDel, _ := json.Marshal(map[string]any{"pollen": "claude", "substrate": "demo", "confirm": true, "expected": delReport})
	delAbandonRes := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/delegated-workspaces/abandon", string(encodedDel), botanist)
	if delAbandonRes.Code != http.StatusOK {
		t.Fatalf("delegated abandon = %d (%s)", delAbandonRes.Code, delAbandonRes.Body.String())
	}
	var delResult core.DelegatedWorkspaceAbandonResult
	if err := json.Unmarshal(delAbandonRes.Body.Bytes(), &delResult); err != nil {
		t.Fatal(err)
	}
	if !delResult.WorktreeRemoved || delResult.BranchDeleted || !delResult.BranchPreserved {
		t.Fatalf("delegated abandon result = %+v", delResult)
	}
	showDel, err := exec.Command("git", "-C", repo, "show", "refs/heads/"+delegated.Branch+":del-fruit.txt").Output()
	if err != nil || strings.TrimSpace(string(showDel)) != "saved delegated fruit" {
		t.Fatalf("preserved delegated Fruit = %q err=%v", showDel, err)
	}

	// Existing release observation remains intact on GET /v1/lifecycle, and the
	// abandoned delegated workspace no longer appears.
	invRes := serveMuxRequest(mux, http.MethodGet, "/v1/lifecycle", "", botanist)
	if invRes.Code != http.StatusOK {
		t.Fatalf("GET /v1/lifecycle = %d (%s)", invRes.Code, invRes.Body.String())
	}
	var inv struct {
		core.LifecycleInventory
		Release release.Observation `json:"release"`
	}
	if err := json.Unmarshal(invRes.Body.Bytes(), &inv); err != nil {
		t.Fatal(err)
	}
	if len(inv.DelegatedWorkspaces) != 0 {
		t.Fatalf("delegated workspaces after abandonment = %+v, want empty", inv.DelegatedWorkspaces)
	}
	if inv.Release.InstalledVersion != "0.5.4" || inv.Release.AvailableVersion != "0.5.5" || inv.Release.State != "available" {
		t.Fatalf("release observation regressed: %+v", inv.Release)
	}
}
