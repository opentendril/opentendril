package receptors

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
)

func TestGitCommitDeliveryErrorIsStructuredAcrossRESTAndMCP(t *testing.T) {
	commitFailure := errors.New("local workspace reconciliation failed")
	portResult := core.GitCommitResult{
		Status:                 "failed",
		CommitHash:             "published-sha",
		EffectiveCommitMode:    "api",
		PublicationEvidence:    "confirmed",
		ReconciliationEvidence: "failed",
	}
	service := core.NewService(nil).WithGit(core.GitOperations{
		Commit: func(context.Context, core.GitCommitSpec) (core.GitCommitResult, error) {
			return portResult, commitFailure
		},
	})
	want := core.GitCommitResult{
		Status: "failed", CommitHash: "published-sha", CommitMode: "api",
		PublicationState: "confirmed", ReconciliationState: "failed", DeliveryAction: "none",
	}

	mux := http.NewServeMux()
	NewGitHandler(service).Register(mux, nil)
	restRecorder := httptest.NewRecorder()
	mux.ServeHTTP(restRecorder, httptest.NewRequest(http.MethodPost, "/v1/git/commit", strings.NewReader(gitCommitBody)))
	if restRecorder.Code != http.StatusBadGateway {
		t.Fatalf("REST status = %d, want 502: %s", restRecorder.Code, restRecorder.Body.String())
	}
	var restEnvelope struct {
		Error  string               `json:"error"`
		Result core.GitCommitResult `json:"result"`
	}
	if err := json.Unmarshal(restRecorder.Body.Bytes(), &restEnvelope); err != nil {
		t.Fatalf("decode REST delivery error: %v", err)
	}
	if restEnvelope.Error == "" || restEnvelope.Result != want {
		t.Fatalf("REST envelope = %+v, want structured partial publication evidence", restEnvelope)
	}

	grant := core.DelegationGrant{Pollen: "delivery-pollen", OperationClasses: []string{core.CapGitCommit}, Substrates: []string{"core"}}
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{grant})}
	mcp := NewMCPHandler().WithCore(service).WithDelegation(gate, "delivery-pollen")
	mcpText, isError := mcpCallTool(t, mcp, core.CapGitCommit, map[string]any{"substrate": "core", "message": "feat: publish"})
	if !isError {
		t.Fatalf("MCP partial commit was not an error: %s", mcpText)
	}
	var mcpEnvelope struct {
		Error  string               `json:"error"`
		Result core.GitCommitResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(mcpText), &mcpEnvelope); err != nil {
		t.Fatalf("decode MCP delivery error: %v; body=%q", err, mcpText)
	}
	if mcpEnvelope.Error == "" || mcpEnvelope.Result != want {
		t.Fatalf("MCP envelope = %+v, want the same structured partial publication evidence as REST", mcpEnvelope)
	}
}

func TestGitPushDeliveryErrorIsStructuredAcrossRESTAndMCP(t *testing.T) {
	pushFailure := errors.New("push transport ended before authoritative status")
	service := core.NewService(nil).WithGit(core.GitOperations{
		Push: func(context.Context, core.GitPushSpec) (core.GitPushResult, error) {
			return core.GitPushResult{Branch: "feat/push", PushEvidence: "uncertain"}, pushFailure
		},
	})
	want := core.GitPushResult{Status: "uncertain", Branch: "feat/push", PublicationState: "unknown", DeliveryAction: "verify-publication"}

	mux := http.NewServeMux()
	NewGitHandler(service).Register(mux, nil)
	restRecorder := httptest.NewRecorder()
	mux.ServeHTTP(restRecorder, httptest.NewRequest(http.MethodPost, "/v1/git/push", strings.NewReader(gitPushBody)))
	if restRecorder.Code != http.StatusBadGateway {
		t.Fatalf("REST status = %d, want 502: %s", restRecorder.Code, restRecorder.Body.String())
	}
	var restEnvelope struct {
		Error  string             `json:"error"`
		Result core.GitPushResult `json:"result"`
	}
	if err := json.Unmarshal(restRecorder.Body.Bytes(), &restEnvelope); err != nil {
		t.Fatalf("decode REST push error: %v", err)
	}
	if restEnvelope.Error == "" || restEnvelope.Result != want {
		t.Fatalf("REST envelope = %+v, want uncertain push evidence", restEnvelope)
	}

	grant := core.DelegationGrant{Pollen: "delivery-pollen", OperationClasses: []string{core.CapGitPush}, Substrates: []string{"core"}}
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{grant})}
	mcp := NewMCPHandler().WithCore(service).WithDelegation(gate, "delivery-pollen")
	mcpText, isError := mcpCallTool(t, mcp, core.CapGitPush, map[string]any{"substrate": "core", "branch": "feat/push"})
	if !isError {
		t.Fatalf("MCP uncertain push was not an error: %s", mcpText)
	}
	var mcpEnvelope struct {
		Error  string             `json:"error"`
		Result core.GitPushResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(mcpText), &mcpEnvelope); err != nil {
		t.Fatalf("decode MCP push error: %v; body=%q", err, mcpText)
	}
	if mcpEnvelope.Error == "" || mcpEnvelope.Result != want {
		t.Fatalf("MCP envelope = %+v, want the same uncertain push evidence as REST", mcpEnvelope)
	}
}

func TestGitPushDeliveryOutcomesMatchAcrossRESTAndMCP(t *testing.T) {
	cases := []struct {
		name               string
		evidence           string
		portErr            error
		wantStatus         string
		wantPublication    string
		wantDeliveryAction string
		wantHTTPStatus     int
	}{
		{name: "updated", evidence: "updated", wantStatus: "pushed", wantPublication: "updated", wantDeliveryAction: "none", wantHTTPStatus: http.StatusOK},
		{name: "already current", evidence: "already-current", wantStatus: "pushed", wantPublication: "already-current", wantDeliveryAction: "none", wantHTTPStatus: http.StatusOK},
		{name: "rejected", evidence: "rejected", portErr: errors.New("branch needs correction"), wantStatus: "rejected", wantPublication: "rejected", wantDeliveryAction: "correct-and-retry", wantHTTPStatus: http.StatusConflict},
		{name: "deterministic refusal", evidence: "correction-required", portErr: errors.New("request needs correction"), wantStatus: "failed", wantPublication: "not-published", wantDeliveryAction: "correct-request", wantHTTPStatus: http.StatusBadGateway},
		{name: "safe retry", evidence: "retryable", portErr: errors.New("push was not started"), wantStatus: "failed", wantPublication: "not-published", wantDeliveryAction: "retry-push", wantHTTPStatus: http.StatusBadGateway},
		{name: "uncertain", evidence: "uncertain", portErr: errors.New("verify the remote"), wantStatus: "uncertain", wantPublication: "unknown", wantDeliveryAction: "verify-publication", wantHTTPStatus: http.StatusBadGateway},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := core.NewService(nil).WithGit(core.GitOperations{
				Push: func(context.Context, core.GitPushSpec) (core.GitPushResult, error) {
					return core.GitPushResult{Branch: "feat/push", PushEvidence: tc.evidence}, tc.portErr
				},
			})
			want := core.GitPushResult{
				Status: tc.wantStatus, Branch: "feat/push", PublicationState: tc.wantPublication,
				DeliveryAction: tc.wantDeliveryAction,
			}

			mux := http.NewServeMux()
			NewGitHandler(service).Register(mux, nil)
			restRecorder := httptest.NewRecorder()
			mux.ServeHTTP(restRecorder, httptest.NewRequest(http.MethodPost, "/v1/git/push", strings.NewReader(gitPushBody)))
			if restRecorder.Code != tc.wantHTTPStatus {
				t.Fatalf("REST status = %d, want %d: %s", restRecorder.Code, tc.wantHTTPStatus, restRecorder.Body.String())
			}
			var restResult core.GitPushResult
			if tc.portErr != nil {
				var envelope struct {
					Error  string             `json:"error"`
					Result core.GitPushResult `json:"result"`
				}
				if err := json.Unmarshal(restRecorder.Body.Bytes(), &envelope); err != nil {
					t.Fatalf("decode REST error envelope: %v", err)
				}
				if envelope.Error == "" {
					t.Fatal("REST error envelope omitted its error field")
				}
				restResult = envelope.Result
			} else if err := json.Unmarshal(restRecorder.Body.Bytes(), &restResult); err != nil {
				t.Fatalf("decode REST result: %v", err)
			}
			if restResult != want {
				t.Fatalf("REST result = %+v, want %+v", restResult, want)
			}

			grant := core.DelegationGrant{Pollen: "delivery-pollen", OperationClasses: []string{core.CapGitPush}, Substrates: []string{"core"}}
			gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{grant})}
			mcp := NewMCPHandler().WithCore(service).WithDelegation(gate, "delivery-pollen")
			mcpText, isError := mcpCallTool(t, mcp, core.CapGitPush, map[string]any{"substrate": "core", "branch": "feat/push"})
			if isError != (tc.portErr != nil) {
				t.Fatalf("MCP isError = %t, want %t: %s", isError, tc.portErr != nil, mcpText)
			}
			var mcpResult core.GitPushResult
			if tc.portErr != nil {
				var envelope struct {
					Error  string             `json:"error"`
					Result core.GitPushResult `json:"result"`
				}
				if err := json.Unmarshal([]byte(mcpText), &envelope); err != nil {
					t.Fatalf("decode MCP error envelope: %v; body=%q", err, mcpText)
				}
				if envelope.Error == "" {
					t.Fatal("MCP error envelope omitted its error field")
				}
				mcpResult = envelope.Result
			} else if err := json.Unmarshal([]byte(mcpText), &mcpResult); err != nil {
				t.Fatalf("decode MCP result: %v; body=%q", err, mcpText)
			}
			if mcpResult != want {
				t.Fatalf("MCP result = %+v, want %+v", mcpResult, want)
			}
		})
	}
}
