package receptors

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

func newGitContinueAdapterFixtures(t *testing.T, operation, substrate string, continueErr error) (*http.ServeMux, *MCPHandler, *atomic.Int64) {
	t.Helper()
	calls := &atomic.Int64{}
	svc := core.NewService(nil).WithGit(core.GitOperations{
		Continue: func(_ context.Context, spec core.GitContinueSpec) (core.GitContinueResult, error) {
			calls.Add(1)
			if continueErr != nil {
				return core.GitContinueResult{}, continueErr
			}
			return core.GitContinueResult{
				Status: "completed", Substrate: spec.Substrate, Branch: spec.Branch,
				PreviousHead:       "0123456789abcdef0123456789abcdef01234567",
				VerifiedRemoteHead: "abcdef0123456789abcdef0123456789abcdef01",
				ResultingHead:      "abcdef0123456789abcdef0123456789abcdef01",
				Isolated:           true, Clean: true, CommitMode: "none", Outcome: "advanced",
			}, nil
		},
	})
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{{
		Pollen: "continue-pollen", OperationClasses: []string{operation}, Substrates: []string{substrate},
	}})}
	mux := http.NewServeMux()
	NewGitHandler(svc).WithDelegation(gate).Register(mux, nil)
	mcp := NewMCPHandler().WithCore(svc).WithDelegation(gate, "continue-pollen")
	return mux, mcp, calls
}

func gitContinueRESTRequest(mux *http.ServeMux, body string, pollen string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/v1/git/continue", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	if pollen != "" {
		request.Header.Set(PollenHeader, pollen)
	}
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

func TestGitContinueRESTRequiresExactGrantAndRejectsUnsupportedFields(t *testing.T) {
	body := `{"substrate":"demo","branch":"feat/leaf","origin":"test"}`
	for _, test := range []struct {
		name      string
		operation string
		substrate string
		pollen    string
		body      string
		status    int
	}{
		{name: "exact grant", operation: core.CapGitContinue, substrate: "demo", pollen: "continue-pollen", body: body, status: http.StatusOK},
		{name: "wrong operation", operation: core.CapGitFetch, substrate: "demo", pollen: "continue-pollen", body: body, status: http.StatusForbidden},
		{name: "wrong substrate", operation: core.CapGitContinue, substrate: "other", pollen: "continue-pollen", body: body, status: http.StatusForbidden},
		{name: "missing pollen", operation: core.CapGitContinue, substrate: "demo", body: body, status: http.StatusForbidden},
		{name: "caller selected URL", operation: core.CapGitContinue, substrate: "demo", pollen: "continue-pollen", body: `{"substrate":"demo","branch":"feat/leaf","url":"https://example.invalid/repo"}`, status: http.StatusBadRequest},
		{name: "caller selected identity", operation: core.CapGitContinue, substrate: "demo", pollen: "continue-pollen", body: `{"substrate":"demo","branch":"feat/leaf","pollen":"other"}`, status: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			mux, _, calls := newGitContinueAdapterFixtures(t, test.operation, test.substrate, nil)
			response := gitContinueRESTRequest(mux, test.body, test.pollen)
			if response.Code != test.status {
				t.Fatalf("HTTP status = %d, want %d: %s", response.Code, test.status, response.Body.String())
			}
			if test.status == http.StatusOK {
				var result core.GitContinueResult
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if result.Substrate != "demo" || result.Branch != "feat/leaf" || result.Outcome != "advanced" || calls.Load() != 1 {
					t.Fatalf("result=%#v Core calls=%d", result, calls.Load())
				}
			} else if calls.Load() != 0 {
				t.Fatalf("denied/malformed request reached Core %d time(s)", calls.Load())
			}
		})
	}
}

func TestGitContinueMCPProjectsExactGrantAndRedactsTypedErrors(t *testing.T) {
	args := map[string]any{"substrate": "demo", "branch": "feat/leaf", "origin": "mcp"}
	t.Run("authorized", func(t *testing.T) {
		_, mcp, calls := newGitContinueAdapterFixtures(t, core.CapGitContinue, "demo", nil)
		text, isError := mcpCallTool(t, mcp, "gitContinue", args)
		if isError || calls.Load() != 1 || !strings.Contains(text, `"outcome": "advanced"`) {
			t.Fatalf("MCP result isError=%v calls=%d text=%s", isError, calls.Load(), text)
		}
		for _, forbidden := range []string{"/home/", "credential", "https://", "stderr"} {
			if strings.Contains(text, forbidden) {
				t.Errorf("MCP result disclosed %q: %s", forbidden, text)
			}
		}
	})
	t.Run("wrong grant does not confer", func(t *testing.T) {
		_, mcp, calls := newGitContinueAdapterFixtures(t, core.CapGitFetch, "demo", nil)
		_, isError := mcpCallTool(t, mcp, "gitContinue", args)
		if !isError || calls.Load() != 0 {
			t.Fatalf("wrong grant result isError=%v calls=%d", isError, calls.Load())
		}
	})
	for _, category := range []string{
		core.GitContinueFailureRemoteIdentityMismatch,
		core.GitContinueFailureSubstrateUnavailable,
		core.GitContinueFailureWorkspaceUnavailable,
		core.GitContinueFailureOwnershipUnverified,
		core.GitContinueFailureTerminalMerged,
	} {
		t.Run("typed failure "+category+" is bounded", func(t *testing.T) {
			failure := core.GitContinueError{Category: category}
			_, mcp, calls := newGitContinueAdapterFixtures(t, core.CapGitContinue, "demo", failure)
			text, isError := mcpCallTool(t, mcp, "gitContinue", args)
			if !isError || calls.Load() != 1 || !strings.Contains(text, category) {
				t.Fatalf("failure result isError=%v calls=%d text=%s", isError, calls.Load(), text)
			}
			for _, forbidden := range []string{"/home/", "https://", "token", "stderr"} {
				if strings.Contains(strings.ToLower(text), forbidden) {
					t.Fatalf("failure disclosed %q: %s", forbidden, text)
				}
			}
		})
	}
}

func TestGitContinueRESTMapsTypedFailureWithoutDiagnostics(t *testing.T) {
	for _, test := range []struct {
		category string
		status   int
	}{
		{category: core.GitContinueFailureRemoteIdentityMismatch, status: http.StatusConflict},
		{category: core.GitContinueFailureSubstrateUnavailable, status: http.StatusServiceUnavailable},
		{category: core.GitContinueFailureWorkspaceUnavailable, status: http.StatusNotFound},
		{category: core.GitContinueFailureOwnershipUnverified, status: http.StatusConflict},
		{category: core.GitContinueFailureTerminalMerged, status: http.StatusConflict},
	} {
		t.Run(test.category, func(t *testing.T) {
			failure := core.GitContinueError{Category: test.category}
			mux, _, calls := newGitContinueAdapterFixtures(t, core.CapGitContinue, "demo", failure)
			response := gitContinueRESTRequest(mux, `{"substrate":"demo","branch":"feat/leaf"}`, "continue-pollen")
			if response.Code != test.status || calls.Load() != 1 {
				t.Fatalf("status=%d want=%d calls=%d body=%s", response.Code, test.status, calls.Load(), response.Body.String())
			}
			if strings.TrimSpace(response.Body.String()) != failure.Error() {
				t.Fatalf("REST surfaced unsafe/inconsistent error: %q", response.Body.String())
			}
		})
	}
}
