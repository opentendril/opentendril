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

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
	"github.com/opentendril/opentendril/cmd/stem/internal/eventbus"
	"github.com/opentendril/opentendril/cmd/stem/internal/historydb"
)

func TestFruitDispositionRouteAbsentFromPublicMuxAndMCP(t *testing.T) {
	fixture := newRemoteMuxTestFixture(t, "grants:\n  claude:\n    operationClasses: [git.status]\n    substrates: [demo]\n", core.NewService(nil))
	token, err := fixture.signer.MintAccessToken("claude", time.Minute, core.AccessTokenScope{})
	if err != nil {
		t.Fatalf("mint token: %v", err)
	}
	headers := map[string]string{"Authorization": "Bearer " + token}
	fruitID := "fruit-" + strings.Repeat("0", 64)
	path := "/v1/lifecycle/fruit/" + fruitID + "/disposition"

	res := serveMuxRequest(fixture.mux, http.MethodPost, path, `{"disposition":"archive","confirm":true}`, headers)
	if res.Code != http.StatusNotFound {
		t.Fatalf("public %s = %d, want 404 (%s)", path, res.Code, res.Body.String())
	}
	if _, pattern := fixture.mux.Handler(httptest.NewRequest(http.MethodPost, path, nil)); pattern != "" {
		t.Fatalf("public mux matched %s as %q", path, pattern)
	}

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
		if strings.Contains(lower, "fruit") || strings.Contains(lower, "disposition") || strings.Contains(lower, "archive") {
			t.Fatalf("MCP tools/list exposed Fruit disposition tool %q", tool.Name)
		}
	}
	callResp := serveMuxRequest(fixture.mux, http.MethodPost, "/v1", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"fruitDisposition","arguments":{"fruitId":"`+fruitID+`","disposition":"archive","confirm":true}}}`, headers)
	if callResp.Code != http.StatusOK || (!strings.Contains(callResp.Body.String(), `"isError":true`) && !strings.Contains(callResp.Body.String(), `"error":`)) {
		t.Fatalf("MCP fruitDisposition was not denied: %d %s", callResp.Code, callResp.Body.String())
	}
}

func TestFruitDispositionEndToEndQualificationOnDisposableSubstrate(t *testing.T) {
	t.Setenv(historydb.EnvEncryptAtRest, "off")
	ctx := context.Background()

	// Create an isolated disposable Substrate with committed Fruit branches.
	substrateDir := filepath.Join(t.TempDir(), "substrate")
	initWorkspaceTestRepo(t, substrateDir)
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = substrateDir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Fruit Test",
			"GIT_AUTHOR_EMAIL=fruit@example.com",
			"GIT_COMMITTER_NAME=Fruit Test",
			"GIT_COMMITTER_EMAIL=fruit@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	createBranchCommit := func(branch, file, content string) string {
		runGit("checkout", "-q", "-b", branch, "main")
		if err := os.WriteFile(filepath.Join(substrateDir, file), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		runGit("add", file)
		runGit("commit", "-q", "-m", "synthetic "+branch)
		oid := runGit("rev-parse", "HEAD")
		runGit("checkout", "-q", "main")
		return oid
	}
	outstandingCommit := createBranchCommit("tendril/outstanding-fruit", "outstanding.txt", "review me\n")
	mergedCommit := createBranchCommit("tendril/merged-fruit", "merged.txt", "already merged\n")
	unknownCommit := createBranchCommit("tendril/unknown-fruit", "unknown.txt", "unavailable\n")

	refsBefore := runGit("show-ref")
	statusBefore := runGit("status", "--porcelain")

	dbPath := filepath.Join(t.TempDir(), "history.db")
	history, err := historydb.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("historydb.Open: %v", err)
	}
	now := time.Date(2026, 12, 20, 5, 0, 0, 0, time.UTC)
	if err := history.RecordEvent(ctx, eventbus.Event{
		Type:      eventbus.EventSproutMatured,
		Source:    "qualification",
		SessionID: "phytomer-qual",
		Data:      map[string]any{"note": "prior audit event"},
		Timestamp: now,
	}); err != nil {
		t.Fatalf("RecordEvent: %v", err)
	}
	if err := history.RecordSeedRun(ctx, historydb.SeedRun{
		Handle:                "seed-outstanding",
		PhytomerID:            "phytomer-qual",
		Substrate:             "demo",
		Status:                "settled",
		StartedAt:             now,
		FinishedAt:            now,
		Branch:                "tendril/outstanding-fruit",
		Commit:                outstandingCommit,
		FruitRepository:       "local:" + substrateDir,
		FruitWorkspace:        substrateDir,
		FruitPublicationState: historydb.FruitPublicationLocalOnly,
		FruitCreatedAt:        now,
	}); err != nil {
		t.Fatalf("RecordSeedRun outstanding: %v", err)
	}
	if err := history.RecordSproutRun(ctx, historydb.SproutRun{
		RunID:                 "sprout-merged",
		SessionID:             "phytomer-qual",
		Substrate:             "demo",
		Status:                "matured",
		StartedAt:             now.Add(time.Second),
		FinishedAt:            now.Add(time.Second),
		FruitRepository:       "github.com/example/disposable",
		FruitBranch:           "tendril/merged-fruit",
		FruitCommit:           mergedCommit,
		FruitPublicationState: historydb.FruitPublicationPublished,
		FruitCreatedAt:        now.Add(time.Second),
	}); err != nil {
		t.Fatalf("RecordSproutRun merged: %v", err)
	}
	if err := history.RecordSproutRun(ctx, historydb.SproutRun{
		RunID:                 "sprout-unknown",
		SessionID:             "phytomer-qual",
		Substrate:             "missing",
		Status:                "matured",
		StartedAt:             now.Add(2 * time.Second),
		FinishedAt:            now.Add(2 * time.Second),
		FruitRepository:       "github.com/example/unavailable",
		FruitBranch:           "tendril/unknown-fruit",
		FruitCommit:           unknownCommit,
		FruitPublicationState: historydb.FruitPublicationPublished,
		FruitCreatedAt:        now.Add(2 * time.Second),
	}); err != nil {
		t.Fatalf("RecordSproutRun unknown: %v", err)
	}

	claimsBefore, err := history.ListFruitClaims(ctx)
	if err != nil {
		t.Fatalf("ListFruitClaims before: %v", err)
	}
	eventsBefore, err := history.LoadEvents(ctx, "phytomer-qual", 10)
	if err != nil {
		t.Fatalf("LoadEvents before: %v", err)
	}

	reviewStateByExec := map[string]core.FruitInventoryEvidence{}
	for _, persisted := range claimsBefore {
		c := fruitClaimToCore(persisted)
		switch persisted.ExecutionID {
		case "seed-outstanding":
			reviewStateByExec[persisted.ExecutionID] = core.FruitInventoryEvidence{
				Claim: c, RepositoryAvailable: true,
				Forge:       core.FruitForgeEvidence{Available: true},
				LocalCommit: core.FruitLocalCommitEvidence{Available: true, Exact: true},
			}
		case "sprout-merged":
			reviewStateByExec[persisted.ExecutionID] = core.FruitInventoryEvidence{
				Claim: c, RepositoryAvailable: true,
				Forge:     core.FruitForgeEvidence{Available: true, Records: []core.FruitReviewRecord{{Number: 7, State: "closed", Merged: true, CommitLookup: true}}},
				RemoteRef: core.FruitRemoteRefEvidence{Available: true},
			}
		case "sprout-unknown":
			reviewStateByExec[persisted.ExecutionID] = core.FruitInventoryEvidence{Claim: c}
		}
	}

	buildFixture := func(store *historydb.Store) (*http.ServeMux, *core.WorkAdmission, string, string) {
		admission := core.NewWorkAdmission()
		svc := core.NewService(nil).
			WithWorkAdmission(admission).
			WithFruitInventoryObservationSource(core.FruitInventoryObservationSource{
				Observe: func(ctx context.Context) ([]core.FruitInventoryEvidence, error) {
					claims, err := store.ListFruitClaims(ctx)
					if err != nil {
						return nil, err
					}
					out := make([]core.FruitInventoryEvidence, 0, len(claims))
					for _, persisted := range claims {
						out = append(out, reviewStateByExec[persisted.ExecutionID])
					}
					return out, nil
				},
				ObserveClaim: func(ctx context.Context, fruitID string) (core.FruitInventoryEvidence, bool, error) {
					claims, err := store.ListFruitClaims(ctx)
					if err != nil {
						return core.FruitInventoryEvidence{}, false, err
					}
					for _, persisted := range claims {
						c := fruitClaimToCore(persisted)
						if core.DeriveFruitID(c.Identity()) == fruitID {
							return reviewStateByExec[persisted.ExecutionID], true, nil
						}
					}
					return core.FruitInventoryEvidence{}, false, nil
				},
			}).
			WithFruitDispositionStore(fruitDispositionStore(store))
		fixture := newRemoteMuxTestFixture(t, "", svc)
		fixture.deps.AdminKey = "botanist-secret"
		fixture.deps.WorkAdmission = admission
		return buildServeMux(fixture.deps), admission, fixture.root, "botanist-secret"
	}

	mux, admission, pollinatorRoot, adminKey := buildFixture(history)
	adminHeaders := map[string]string{"Authorization": "Bearer " + adminKey}

	// Read baseline inventory and review-pressure counts.
	readInventory := func(targetMux *http.ServeMux) core.FruitInventory {
		res := serveMuxRequest(targetMux, http.MethodGet, "/v1/fruit", "", adminHeaders)
		if res.Code != http.StatusOK {
			t.Fatalf("GET /v1/fruit = %d (%s)", res.Code, res.Body.String())
		}
		var inv core.FruitInventory
		if err := json.Unmarshal(res.Body.Bytes(), &inv); err != nil {
			t.Fatalf("decode fruit inventory: %v", err)
		}
		return inv
	}
	invBefore := readInventory(mux)
	if len(invBefore.Items) != 3 {
		t.Fatalf("items = %d, want 3", len(invBefore.Items))
	}
	byExec := map[string]core.FruitInventoryItem{}
	for _, item := range invBefore.Items {
		byExec[item.ProducerIdentity] = item
	}

	// Pollinator credential refused on private disposition route.
	unknownItem := byExec["sprout-unknown"]
	expectedJSON := func(item core.FruitInventoryItem) string {
		lastEventID := int64(0)
		if item.DispositionEvent != nil {
			lastEventID = item.DispositionEvent.EventID
		}
		raw, err := json.Marshal(core.FruitDispositionExpected{
			ProducerKind: item.ProducerKind, ProducerIdentity: item.ProducerIdentity,
			Repository: item.Repository, Branch: item.Branch, Commit: item.Commit,
			ReviewState: item.ReviewState, UnknownReason: item.UnknownReason, PullRequest: item.PullRequest,
			Disposition: item.Disposition, Visibility: item.Visibility, LastEventID: lastEventID,
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	pollinatorDenied := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/fruit/"+unknownItem.FruitID+"/disposition",
		`{"disposition":"archive","confirm":true,"acknowledgeGitStateUnverified":true,"expected":`+expectedJSON(unknownItem)+`}`,
		map[string]string{"Authorization": "Bearer " + pollinatorRoot})
	if pollinatorDenied.Code != http.StatusUnauthorized {
		t.Fatalf("Pollinator disposition status = %d, want 401", pollinatorDenied.Code)
	}

	// Unknown archive without acknowledgement refused.
	noAck := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/fruit/"+unknownItem.FruitID+"/disposition",
		`{"disposition":"archive","confirm":true,"acknowledgeGitStateUnverified":false,"expected":`+expectedJSON(unknownItem)+`}`, adminHeaders)
	if noAck.Code != http.StatusBadRequest {
		t.Fatalf("unknown archive without ack = %d, want 400 (%s)", noAck.Code, noAck.Body.String())
	}

	// Archive unknown with explicit acknowledgement succeeds.
	unknownArchive := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/fruit/"+unknownItem.FruitID+"/disposition",
		`{"disposition":"archive","confirm":true,"acknowledgeGitStateUnverified":true,"expected":`+expectedJSON(unknownItem)+`}`, adminHeaders)
	if unknownArchive.Code != http.StatusOK {
		t.Fatalf("unknown archive = %d (%s)", unknownArchive.Code, unknownArchive.Body.String())
	}

	// Archive outstanding Fruit; review-pressure counts stay unchanged.
	outstandingItem := byExec["seed-outstanding"]
	archiveOut := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/fruit/"+outstandingItem.FruitID+"/disposition",
		`{"disposition":"archive","confirm":true,"acknowledgeGitStateUnverified":false,"expected":`+expectedJSON(outstandingItem)+`}`, adminHeaders)
	if archiveOut.Code != http.StatusOK {
		t.Fatalf("outstanding archive = %d (%s)", archiveOut.Code, archiveOut.Body.String())
	}
	var outResult core.FruitDispositionResult
	if err := json.Unmarshal(archiveOut.Body.Bytes(), &outResult); err != nil {
		t.Fatal(err)
	}
	if !outResult.Changed || outResult.Item.ReviewState != core.FruitReviewOutstanding || outResult.Item.Visibility != core.FruitVisibilityArchived {
		t.Fatalf("archived outstanding = %+v", outResult)
	}

	// Repeat identical request is idempotent.
	repeatOut := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/fruit/"+outstandingItem.FruitID+"/disposition",
		`{"disposition":"archive","confirm":true,"acknowledgeGitStateUnverified":false,"expected":`+expectedJSON(outstandingItem)+`}`, adminHeaders)
	if repeatOut.Code != http.StatusOK {
		t.Fatalf("repeat archive = %d (%s)", repeatOut.Code, repeatOut.Body.String())
	}
	var repeatResult core.FruitDispositionResult
	if err := json.Unmarshal(repeatOut.Body.Bytes(), &repeatResult); err != nil {
		t.Fatal(err)
	}
	if repeatResult.Changed || repeatResult.Event.EventID != outResult.Event.EventID {
		t.Fatalf("repeat archive was not idempotent: %+v", repeatResult)
	}

	// Upgrade quiescence refuses disposition mutation.
	if _, err := admission.CloseForUpgrade("upgrade-qual"); err != nil {
		t.Fatalf("CloseForUpgrade: %v", err)
	}
	mergedItem := byExec["sprout-merged"]
	quiesced := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/fruit/"+mergedItem.FruitID+"/disposition",
		`{"disposition":"archive","confirm":true,"acknowledgeGitStateUnverified":false,"expected":`+expectedJSON(mergedItem)+`}`, adminHeaders)
	if quiesced.Code != http.StatusServiceUnavailable {
		t.Fatalf("quiesced disposition = %d, want 503 (%s)", quiesced.Code, quiesced.Body.String())
	}
	if err := admission.Resume("upgrade-qual"); err != nil {
		t.Fatalf("Resume: %v", err)
	}

	// Archive merged Fruit, then restore outstanding via keep.
	mergedArchive := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/fruit/"+mergedItem.FruitID+"/disposition",
		`{"disposition":"archive","confirm":true,"acknowledgeGitStateUnverified":false,"expected":`+expectedJSON(mergedItem)+`}`, adminHeaders)
	if mergedArchive.Code != http.StatusOK {
		t.Fatalf("merged archive = %d (%s)", mergedArchive.Code, mergedArchive.Body.String())
	}
	staleRestore := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/fruit/"+outstandingItem.FruitID+"/disposition",
		`{"disposition":"keep","confirm":true,"acknowledgeGitStateUnverified":false,"expected":`+expectedJSON(outstandingItem)+`}`, adminHeaders)
	if staleRestore.Code != http.StatusConflict {
		t.Fatalf("stale restore = %d, want 409 (%s)", staleRestore.Code, staleRestore.Body.String())
	}
	restored := serveMuxRequest(mux, http.MethodPost, "/v1/lifecycle/fruit/"+outstandingItem.FruitID+"/disposition",
		`{"disposition":"keep","confirm":true,"acknowledgeGitStateUnverified":false,"expected":`+expectedJSON(outResult.Item)+`}`, adminHeaders)
	if restored.Code != http.StatusOK {
		t.Fatalf("keep restore = %d (%s)", restored.Code, restored.Body.String())
	}

	// Restart persistence: close and reopen DB, rebuild mux.
	if err := history.Close(); err != nil {
		t.Fatalf("history.Close: %v", err)
	}
	reopened, err := historydb.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("historydb.Open restart: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	restartedMux, _, _, _ := buildFixture(reopened)
	invAfter := readInventory(restartedMux)
	if invAfter.Counts != invBefore.Counts {
		t.Fatalf("review-pressure counts changed: before=%+v after=%+v", invBefore.Counts, invAfter.Counts)
	}
	afterByExec := map[string]core.FruitInventoryItem{}
	for _, item := range invAfter.Items {
		afterByExec[item.ProducerIdentity] = item
	}
	if afterByExec["sprout-unknown"].Visibility != core.FruitVisibilityArchived ||
		afterByExec["sprout-unknown"].ReviewState != core.FruitReviewUnknown ||
		afterByExec["sprout-unknown"].UnknownReason != core.FruitUnknownRepositoryUnavailable ||
		afterByExec["sprout-unknown"].DispositionEvent == nil ||
		!afterByExec["sprout-unknown"].DispositionEvent.AcknowledgeGitStateUnverified {
		t.Fatalf("restarted unknown item = %+v", afterByExec["sprout-unknown"])
	}
	if afterByExec["seed-outstanding"].Visibility != core.FruitVisibilityActive ||
		afterByExec["seed-outstanding"].Disposition != core.FruitDispositionKeep ||
		afterByExec["seed-outstanding"].ReviewState != core.FruitReviewOutstanding {
		t.Fatalf("restarted outstanding item = %+v", afterByExec["seed-outstanding"])
	}
	if afterByExec["sprout-merged"].Visibility != core.FruitVisibilityArchived ||
		afterByExec["sprout-merged"].ReviewState != core.FruitReviewMerged {
		t.Fatalf("restarted merged item = %+v", afterByExec["sprout-merged"])
	}
	outHistory, err := reopened.ListFruitDispositionHistory(ctx, outstandingItem.FruitID)
	if err != nil || len(outHistory) != 2 {
		t.Fatalf("outstanding disposition history = %+v err=%v, want 2 preserved events", outHistory, err)
	}

	// Verify zero mutation to Git refs, workspace status, original claims, and prior audit events.
	if got := runGit("show-ref"); got != refsBefore {
		t.Fatalf("Git refs changed:\nbefore:\n%s\nafter:\n%s", refsBefore, got)
	}
	if got := runGit("status", "--porcelain"); got != statusBefore {
		t.Fatalf("workspace status changed: before=%q after=%q", statusBefore, got)
	}
	claimsAfter, err := reopened.ListFruitClaims(ctx)
	if err != nil || len(claimsAfter) != len(claimsBefore) {
		t.Fatalf("claims changed: before=%d after=%d err=%v", len(claimsBefore), len(claimsAfter), err)
	}
	for i := range claimsBefore {
		if claimsBefore[i] != claimsAfter[i] {
			t.Fatalf("claim %d mutated:\nbefore=%+v\nafter=%+v", i, claimsBefore[i], claimsAfter[i])
		}
	}
	eventsAfter, err := reopened.LoadEvents(ctx, "phytomer-qual", 10)
	if err != nil || len(eventsAfter) != len(eventsBefore) {
		t.Fatalf("audit events changed: before=%d after=%d err=%v", len(eventsBefore), len(eventsAfter), err)
	}

	// Verify disposition persistence failure (while claims remain readable) fails
	// explicitly on both /v1/fruit and /v1/lifecycle rather than substituting defaults.
	if _, err := reopened.Close(), error(nil); err != nil {
		t.Fatalf("reopened.Close: %v", err)
	}
	brokenAdmission := core.NewWorkAdmission()
	brokenSvc := core.NewService(nil).
		WithWorkAdmission(brokenAdmission).
		WithFruitInventoryObservationSource(core.FruitInventoryObservationSource{
			Observe: func(context.Context) ([]core.FruitInventoryEvidence, error) {
				out := make([]core.FruitInventoryEvidence, 0, len(reviewStateByExec))
				for _, ev := range reviewStateByExec {
					out = append(out, ev)
				}
				return out, nil
			},
		}).
		WithFruitDispositionStore(fruitDispositionStore(reopened))
	brokenFixture := newRemoteMuxTestFixture(t, "", brokenSvc)
	brokenFixture.deps.AdminKey = "botanist-secret"
	brokenFixture.deps.WorkAdmission = brokenAdmission
	brokenMux := buildServeMux(brokenFixture.deps)
	brokenFruit := serveMuxRequest(brokenMux, http.MethodGet, "/v1/fruit", "", adminHeaders)
	if brokenFruit.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /v1/fruit with failed disposition store = %d, want 503 (%s)", brokenFruit.Code, brokenFruit.Body.String())
	}
	brokenLifecycle := serveMuxRequest(brokenMux, http.MethodGet, "/v1/lifecycle", "", adminHeaders)
	if brokenLifecycle.Code != http.StatusOK {
		t.Fatalf("GET /v1/lifecycle with failed disposition store = %d (%s)", brokenLifecycle.Code, brokenLifecycle.Body.String())
	}
	var brokenInv core.LifecycleInventory
	if err := json.Unmarshal(brokenLifecycle.Body.Bytes(), &brokenInv); err != nil {
		t.Fatalf("decode broken lifecycle inventory: %v", err)
	}
	if brokenInv.Fruit != nil || brokenInv.FruitCounts != nil || brokenInv.Sources[0].State != core.LifecycleSourceUnavailable {
		t.Fatalf("lifecycle inventory hid disposition store failure: %+v", brokenInv)
	}
}
