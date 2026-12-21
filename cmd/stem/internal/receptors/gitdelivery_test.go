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
