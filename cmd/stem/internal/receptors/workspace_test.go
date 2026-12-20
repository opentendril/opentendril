package receptors

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

type workspaceLifecycleStub struct {
	inspectRunReport core.RunWorkspaceReport
	inspectRunErr    error
	reconcileResult  core.RunWorkspaceResult
	reconcileErr     error
	abandonRunResult core.RunWorkspaceResult
	abandonRunErr    error
	inspectDelReport core.DelegatedWorkspaceReport
	inspectDelErr    error
	abandonDelResult core.DelegatedWorkspaceAbandonResult
	abandonDelErr    error
	inspectRunCalls  int
	reconcileCalls   int
	abandonRunCalls  int
	inspectDelCalls  int
	abandonDelCalls  int
	lastRunID        string
	lastRunExpected  core.RunWorkspaceReport
	lastDelInput     core.DelegatedWorkspaceInput
	lastDelExpected  core.DelegatedWorkspaceReport
}

func (s *workspaceLifecycleStub) InspectRunWorkspace(_ context.Context, in core.RunWorkspaceInput) (core.RunWorkspaceReport, error) {
	s.inspectRunCalls++
	s.lastRunID = in.AllocationRunID
	return s.inspectRunReport, s.inspectRunErr
}

func (s *workspaceLifecycleStub) ReconcileRunWorkspace(_ context.Context, in core.RunWorkspaceInput) (core.RunWorkspaceResult, error) {
	s.reconcileCalls++
	s.lastRunID = in.AllocationRunID
	return s.reconcileResult, s.reconcileErr
}

func (s *workspaceLifecycleStub) AbandonRunWorkspaceConfirmed(_ context.Context, in core.RunWorkspaceAbandonInput, expected core.RunWorkspaceReport) (core.RunWorkspaceResult, error) {
	s.abandonRunCalls++
	s.lastRunID = in.AllocationRunID
	s.lastRunExpected = expected
	return s.abandonRunResult, s.abandonRunErr
}

func (s *workspaceLifecycleStub) InspectDelegatedWorkspace(_ context.Context, in core.DelegatedWorkspaceInput) (core.DelegatedWorkspaceReport, error) {
	s.inspectDelCalls++
	s.lastDelInput = in
	return s.inspectDelReport, s.inspectDelErr
}

func (s *workspaceLifecycleStub) AbandonDelegatedWorkspaceConfirmed(_ context.Context, in core.DelegatedWorkspaceAbandonInput, expected core.DelegatedWorkspaceReport) (core.DelegatedWorkspaceAbandonResult, error) {
	s.abandonDelCalls++
	s.lastDelInput = core.DelegatedWorkspaceInput{Pollen: in.Pollen, Substrate: in.Substrate}
	s.lastDelExpected = expected
	return s.abandonDelResult, s.abandonDelErr
}

func newWorkspaceMuxForTest(stub workspaceLifecycle) *http.ServeMux {
	mux := http.NewServeMux()
	for _, route := range NewWorkspaceHandler(stub).Routes() {
		mux.HandleFunc(route.Pattern, route.Handler)
	}
	return mux
}

func TestWorkspaceHandlerRoutesAndValidation(t *testing.T) {
	runReport := core.RunWorkspaceReport{
		AllocationRunID: "alloc-1", Repository: "/repo/demo", Branch: "sprout/task-1",
		OwnershipState: core.RunWorkspaceOwnershipMatched, Clean: true, CleanKnown: true,
		AutoReconcileable: true, Reason: "clean",
	}
	delReport := core.DelegatedWorkspaceReport{
		Pollen: "claude", Substrate: "demo", Repository: "/repo/demo",
		Path: "/tendril/workspaces/demo/claude", CurrentBranch: "tendril/claude/work",
		Head: "abc", Clean: true, CleanKnown: true, WorkspaceVerified: true,
		FruitState: "unverified", Reason: "clean",
	}
	stub := &workspaceLifecycleStub{
		inspectRunReport: runReport,
		reconcileResult:  core.RunWorkspaceResult{Report: runReport, WorkspaceRemoved: true, BranchDeleted: true},
		abandonRunResult: core.RunWorkspaceResult{Report: runReport, WorkspaceRemoved: true, BranchPreserved: true, BranchReason: "Fruit"},
		inspectDelReport: delReport,
		abandonDelResult: core.DelegatedWorkspaceAbandonResult{Report: delReport, WorktreeRemoved: true, BranchPreserved: true, BranchReason: "Fruit"},
	}
	mux := newWorkspaceMuxForTest(stub)

	// RunWorkspace inspect
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/lifecycle/run-workspaces/alloc-1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("inspect run status = %d (%s)", rec.Code, rec.Body.String())
	}
	var gotRun core.RunWorkspaceReport
	if err := json.Unmarshal(rec.Body.Bytes(), &gotRun); err != nil {
		t.Fatalf("decode run report: %v", err)
	}
	if !reflect.DeepEqual(gotRun, runReport) || stub.lastRunID != "alloc-1" {
		t.Fatalf("got %+v id=%q", gotRun, stub.lastRunID)
	}

	// Non-exact RunWorkspace IDs are rejected without normalizing.
	for _, target := range []string{
		"/v1/lifecycle/run-workspaces/%20alloc-1",
		"/v1/lifecycle/run-workspaces/alloc-1%20",
		"/v1/lifecycle/run-workspaces/%20alloc-1/reconcile",
		"/v1/lifecycle/run-workspaces/alloc-1%20/abandon",
	} {
		rec = httptest.NewRecorder()
		method := http.MethodGet
		if strings.HasSuffix(target, "/reconcile") || strings.HasSuffix(target, "/abandon") {
			method = http.MethodPost
		}
		mux.ServeHTTP(rec, httptest.NewRequest(method, target, strings.NewReader(`{}`)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s %s = %d, want 400 (%s)", method, target, rec.Code, rec.Body.String())
		}
	}

	// Reconcile accepts empty body and rejects unknown fields.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/lifecycle/run-workspaces/alloc-1/reconcile", nil))
	if rec.Code != http.StatusOK || stub.reconcileCalls != 1 {
		t.Fatalf("reconcile empty body = %d calls=%d (%s)", rec.Code, stub.reconcileCalls, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/lifecycle/run-workspaces/alloc-1/reconcile", strings.NewReader(`{"allocationRunId":"other"}`)))
	if rec.Code != http.StatusBadRequest || stub.reconcileCalls != 1 {
		t.Fatalf("reconcile unknown field = %d calls=%d", rec.Code, stub.reconcileCalls)
	}

	// RunWorkspace abandon requires confirm: true, matching expected, and no unknown fields.
	encodedRun, err := json.Marshal(runReport)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{"confirm":false,"expected":` + string(encodedRun) + `}`,
		`{"confirm":true}`,
		`{"confirm":true,"expected":{"allocationRunId":"other"}}`,
		`{"confirm":true,"requireClean":false,"expected":` + string(encodedRun) + `}`,
		`{"confirm":true,"expected":` + string(encodedRun) + `}{}`,
	} {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/lifecycle/run-workspaces/alloc-1/abandon", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest || stub.abandonRunCalls != 0 {
			t.Fatalf("bad run abandon %s = %d calls=%d (%s)", body, rec.Code, stub.abandonRunCalls, rec.Body.String())
		}
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/lifecycle/run-workspaces/alloc-1/abandon", strings.NewReader(`{"confirm":true,"expected":`+string(encodedRun)+`}`)))
	if rec.Code != http.StatusOK || stub.abandonRunCalls != 1 || !reflect.DeepEqual(stub.lastRunExpected, runReport) {
		t.Fatalf("valid run abandon = %d calls=%d (%s)", rec.Code, stub.abandonRunCalls, rec.Body.String())
	}

	// Delegated inspect rejects whitespace and unknown fields.
	for _, body := range []string{
		`{"pollen":" claude","substrate":"demo"}`,
		`{"pollen":"claude","substrate":"demo "}`,
		`{"pollen":"claude","substrate":"demo","extra":true}`,
	} {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/lifecycle/delegated-workspaces/inspect", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest || stub.inspectDelCalls != 0 {
			t.Fatalf("bad delegated inspect %s = %d calls=%d", body, rec.Code, stub.inspectDelCalls)
		}
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/lifecycle/delegated-workspaces/inspect", strings.NewReader(`{"pollen":"claude","substrate":"demo"}`)))
	if rec.Code != http.StatusOK || stub.inspectDelCalls != 1 {
		t.Fatalf("valid delegated inspect = %d calls=%d (%s)", rec.Code, stub.inspectDelCalls, rec.Body.String())
	}

	// Delegated abandon requires confirm: true and matching expected report.
	encodedDel, err := json.Marshal(delReport)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{"pollen":"claude","substrate":"demo","confirm":false,"expected":` + string(encodedDel) + `}`,
		`{"pollen":"claude","substrate":"demo","confirm":true}`,
		`{"pollen":"claude","substrate":"demo","confirm":true,"expected":{"pollen":"other","substrate":"demo"}}`,
		`{"pollen":"claude","substrate":"demo","confirm":true,"requireClean":false,"expected":` + string(encodedDel) + `}`,
	} {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/lifecycle/delegated-workspaces/abandon", strings.NewReader(body)))
		if rec.Code != http.StatusBadRequest || stub.abandonDelCalls != 0 {
			t.Fatalf("bad delegated abandon %s = %d calls=%d (%s)", body, rec.Code, stub.abandonDelCalls, rec.Body.String())
		}
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/lifecycle/delegated-workspaces/abandon", strings.NewReader(`{"pollen":"claude","substrate":"demo","confirm":true,"expected":`+string(encodedDel)+`}`)))
	if rec.Code != http.StatusOK || stub.abandonDelCalls != 1 || !reflect.DeepEqual(stub.lastDelExpected, delReport) {
		t.Fatalf("valid delegated abandon = %d calls=%d (%s)", rec.Code, stub.abandonDelCalls, rec.Body.String())
	}
}

func TestWorkspaceHandlerMapsCoreErrors(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{core.ErrWorkspaceBotanistOnly, http.StatusForbidden},
		{core.ErrWorkspaceInvalidIdentity, http.StatusBadRequest},
		{core.ErrWorkspaceConfirmationRequired, http.StatusBadRequest},
		{core.ErrWorkspaceNotFound, http.StatusNotFound},
		{core.ErrWorkAdmissionClosed, http.StatusServiceUnavailable},
		{core.ErrWorkspaceNotWired, http.StatusServiceUnavailable},
		{core.ErrWorkAdmissionActive, http.StatusConflict},
		{core.ErrWorkspaceEvidenceChanged, http.StatusConflict},
		{core.ErrWorkspaceDirty, http.StatusConflict},
		{core.ErrWorkspaceCleanlinessUnknown, http.StatusConflict},
		{core.ErrWorkspaceUnverified, http.StatusConflict},
		{errors.New("boom"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.err.Error(), func(t *testing.T) {
			stub := &workspaceLifecycleStub{inspectRunErr: tc.err}
			rec := httptest.NewRecorder()
			newWorkspaceMuxForTest(stub).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/lifecycle/run-workspaces/alloc-1", nil))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}
