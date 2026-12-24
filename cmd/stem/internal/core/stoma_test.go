package core

import (
	"context"
	"strings"
	"testing"
	"time"
)

// newStomaService wires a Service with a stubbed stoma port and
// returns the captured spec of the last run.
func newStomaService(t *testing.T) (*Service, *StomaSpec) {
	t.Helper()
	captured := &StomaSpec{}
	svc := NewService(nil).WithStoma(StomaOperations{
		Run: func(_ context.Context, spec StomaSpec) (StomaPassResult, error) {
			*captured = spec
			return StomaPassResult{Status: "completed", ExitCode: 0}, nil
		},
	})
	return svc, captured
}

func TestStomaPassValidatesInput(t *testing.T) {
	svc, _ := newStomaService(t)
	ctx := context.Background()

	if _, err := svc.StomaPass(ctx, StomaPassInput{Command: []string{"true"}}); err == nil {
		t.Fatal("missing substrate accepted")
	}
	if _, err := svc.StomaPass(ctx, StomaPassInput{Substrate: "core"}); err == nil {
		t.Fatal("missing command accepted")
	}
	if _, err := svc.StomaPass(ctx, StomaPassInput{Substrate: "core", Command: []string{"  "}}); err == nil {
		t.Fatal("blank command token accepted")
	}
	if _, err := svc.StomaPass(ctx, StomaPassInput{Substrate: "core", Command: []string{"true"}, TimeoutSeconds: -1}); err == nil {
		t.Fatal("negative timeout accepted")
	}
}

func TestStomaPassNotWired(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.StomaPass(context.Background(), StomaPassInput{Substrate: "core", Command: []string{"true"}})
	if err == nil || !strings.Contains(err.Error(), "not wired") {
		t.Fatalf("unwired stoma error = %v, want a not-wired report", err)
	}
}

func TestStomaPassTimeoutBounds(t *testing.T) {
	svc, captured := newStomaService(t)
	ctx := context.Background()

	if _, err := svc.StomaPass(ctx, StomaPassInput{Substrate: "core", Command: []string{"true"}}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if captured.Timeout != stomaDefaultTimeout {
		t.Fatalf("default timeout = %v, want %v", captured.Timeout, stomaDefaultTimeout)
	}
	if captured.WorkspaceTarget != StomaWorkspaceTargetSubstrate {
		t.Fatalf("default workspace target = %q, want %q", captured.WorkspaceTarget, StomaWorkspaceTargetSubstrate)
	}

	if _, err := svc.StomaPass(ctx, StomaPassInput{Substrate: "core", Command: []string{"true"}, TimeoutSeconds: 10}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if captured.Timeout != 10*time.Second {
		t.Fatalf("explicit timeout = %v, want 10s", captured.Timeout)
	}

	if _, err := svc.StomaPass(ctx, StomaPassInput{Substrate: "core", Command: []string{"true"}, TimeoutSeconds: 7200}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if captured.Timeout != stomaMaximumTimeout {
		t.Fatalf("excess timeout = %v, want the %v cap", captured.Timeout, stomaMaximumTimeout)
	}
}

func authorizedStomaContext(pollen, operation, substrate string) context.Context {
	ctx := WithPollen(context.Background(), pollen)
	return WithAuthorizedDelegationRequest(ctx, DelegationRequest{
		Pollen: pollen, OperationClass: operation, Substrate: substrate,
		Impact: CapabilityImpact(operation),
	})
}

func TestStomaPassDelegatedWorkspaceRequiresExactAuthorizationAndIdentity(t *testing.T) {
	var calls int
	service := NewService(nil).WithStoma(StomaOperations{
		Run: func(_ context.Context, spec StomaSpec) (StomaPassResult, error) {
			calls++
			if spec.WorkspaceTarget != StomaWorkspaceTargetDelegated || spec.Pollen != "pollen-one" || spec.ExpectedHead != validApplyHead {
				t.Fatalf("delegated execution spec = %+v", spec)
			}
			return StomaPassResult{Status: "completed", ExitCode: 0}, nil
		},
	})
	valid := StomaPassInput{
		Substrate: "demo", WorkspaceTarget: StomaWorkspaceTargetDelegated,
		ExpectedHead: validApplyHead, Command: []string{"go", "test", "./..."},
	}

	for _, test := range []struct {
		name string
		ctx  context.Context
		edit func(*StomaPassInput)
	}{
		{name: "missing Pollen", edit: func(in *StomaPassInput) {}},
		{name: "missing authorization witness", ctx: WithPollen(context.Background(), "pollen-one"), edit: func(in *StomaPassInput) {}},
		{name: "wrong operation", ctx: authorizedStomaContext("pollen-one", CapGitApply, "demo"), edit: func(in *StomaPassInput) {}},
		{name: "wrong substrate", ctx: authorizedStomaContext("pollen-one", CapStomaPass, "other"), edit: func(in *StomaPassInput) {}},
		{name: "wrong Pollen", ctx: WithAuthorizedDelegationRequest(WithPollen(context.Background(), "pollen-one"), DelegationRequest{Pollen: "other", OperationClass: CapStomaPass, Substrate: "demo", Impact: CapabilityImpact(CapStomaPass)}), edit: func(in *StomaPassInput) {}},
		{name: "implicit target", ctx: authorizedStomaContext("pollen-one", CapStomaPass, "demo"), edit: func(in *StomaPassInput) { in.WorkspaceTarget = "" }},
		{name: "direct target", ctx: authorizedStomaContext("pollen-one", CapStomaPass, "demo"), edit: func(in *StomaPassInput) { in.WorkspaceTarget = StomaWorkspaceTargetSubstrate }},
		{name: "absolute substrate", ctx: authorizedStomaContext("pollen-one", CapStomaPass, "/tmp/repo"), edit: func(in *StomaPassInput) { in.Substrate = "/tmp/repo" }},
		{name: "missing expected HEAD", ctx: authorizedStomaContext("pollen-one", CapStomaPass, "demo"), edit: func(in *StomaPassInput) { in.ExpectedHead = "" }},
		{name: "abbreviated expected HEAD", ctx: authorizedStomaContext("pollen-one", CapStomaPass, "demo"), edit: func(in *StomaPassInput) { in.ExpectedHead = validApplyHead[:12] }},
	} {
		t.Run(test.name, func(t *testing.T) {
			in := valid
			test.edit(&in)
			if _, err := service.StomaPass(test.ctx, in); err == nil {
				t.Fatal("invalid delegated execution was accepted")
			}
		})
	}
	if calls != 0 {
		t.Fatalf("Stoma port called %d times for invalid delegated requests", calls)
	}

	result, err := service.StomaPass(authorizedStomaContext("pollen-one", CapStomaPass, "demo"), valid)
	if err != nil {
		t.Fatalf("authorized delegated execution: %v", err)
	}
	if calls != 1 {
		t.Fatalf("Stoma port called %d times for valid delegated request, want 1", calls)
	}
	wantWorkspace := &StomaWorkspaceIdentity{Target: StomaWorkspaceTargetDelegated, Substrate: "demo", Pollen: "pollen-one", Head: validApplyHead}
	if result.Workspace == nil || *result.Workspace != *wantWorkspace {
		t.Fatalf("result workspace = %+v, want %+v", result.Workspace, wantWorkspace)
	}
}

func TestStomaPassDelegatedTargetCannotBeUsedByBotanist(t *testing.T) {
	service, _ := newStomaService(t)
	_, err := service.StomaPass(context.Background(), StomaPassInput{
		Substrate: "demo", WorkspaceTarget: StomaWorkspaceTargetDelegated,
		ExpectedHead: validApplyHead, Command: []string{"true"},
	})
	if err == nil || !strings.Contains(err.Error(), "authenticated Pollen") {
		t.Fatalf("delegated target without Pollen error = %v", err)
	}
}

// TestStomaEgressNotDecodableFromInput is the no-self-escalation
// guarantee at the capability boundary: an input map that smuggles an
// "egress" key (as any transport caller would have to) never reaches the
// execution port — the allow-list is set only programmatically by the Stem's
// own call sites from an authorized delegation grant.
func TestStomaEgressNotDecodableFromInput(t *testing.T) {
	svc, captured := newStomaService(t)

	_, err := svc.Invoke(context.Background(), CapStomaPass, map[string]any{
		"substrate": "core",
		"command":   []any{"true"},
		"egress":    []any{"evil.example.com"},
		"Egress":    []any{"evil.example.com"},
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if len(captured.Egress) != 0 {
		t.Fatalf("caller input widened egress to %v; the allow-list must be grant-supplied only", captured.Egress)
	}
}

// TestStomaEgressThreadedFromGrantMaterial covers the legitimate path:
// a Stem call site sets Egress programmatically and the spec carries it.
func TestStomaEgressThreadedFromGrantMaterial(t *testing.T) {
	svc, captured := newStomaService(t)

	_, err := svc.StomaPass(context.Background(), StomaPassInput{
		Substrate: "core",
		Command:   []string{"true"},
		Egress:    []string{"proxy.golang.org"},
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(captured.Egress) != 1 || captured.Egress[0] != "proxy.golang.org" {
		t.Fatalf("spec egress = %v, want the grant-supplied allow-list", captured.Egress)
	}
}
