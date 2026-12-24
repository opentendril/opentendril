package receptors

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/opentendril/opentendril/cmd/stem/internal/core"
	"github.com/opentendril/opentendril/cmd/stem/internal/eventbus"
	"github.com/opentendril/opentendril/cmd/stem/internal/session"
)

// newMCPDelegationTestHandler builds an MCPHandler over a real Core with
// stubbed delegated execution ports (sprout, stoma, git), returning the
// handler, the bus (for audit assertions), a counter of executed runs, and the
// last StomaSpec the stubbed stoma port received (so tests can
// assert exactly which egress allow-list reached the run). The delegation gate
// and pollen are left for each test to bind (or not) via WithDelegation, so
// every posture — unwired, subjectless, granted — is exercised through the
// same fixture.
func newMCPDelegationTestHandler(t *testing.T) (*MCPHandler, *eventbus.Bus, *atomic.Int64, *core.StomaSpec) {
	t.Helper()
	chdirTempDir(t)

	executed := &atomic.Int64{}
	stomaSpec := &core.StomaSpec{}
	sessions, err := session.NewManager(context.Background(), nil)
	if err != nil {
		t.Fatalf("session manager: %v", err)
	}
	coreSvc := core.NewService(sessions).
		WithSprout(core.SproutOperations{
			Run: func(ctx context.Context, spec core.SproutSpec) (core.SproutRunReport, error) {
				executed.Add(1)
				return core.SproutRunReport{Output: "grown", Outcome: "complete"}, nil
			},
		}).
		WithStoma(core.StomaOperations{
			Run: func(ctx context.Context, spec core.StomaSpec) (core.StomaPassResult, error) {
				executed.Add(1)
				*stomaSpec = spec
				return core.StomaPassResult{Status: "completed", ExitCode: 0, Stdout: "ran"}, nil
			},
		}).
		WithGit(core.GitOperations{
			Commit: func(ctx context.Context, spec core.GitCommitSpec) (core.GitCommitResult, error) {
				executed.Add(1)
				return core.GitCommitResult{Status: "committed", CommitHash: "abc123"}, nil
			},
			Status: func(ctx context.Context, spec core.GitStatusSpec) (core.GitStatusResult, error) {
				executed.Add(1)
				return core.GitStatusResult{Branch: "main", Clean: true, CommitAllowed: true}, nil
			},
		})

	bus := eventbus.New()
	handler := NewMCPHandler().WithSessions(sessions, nil).WithCore(coreSvc)
	return handler, bus, executed, stomaSpec
}

// mcpDelegationGrant covers every delegated operation-class on the "core"
// substrate for the bind-time pollen the tests use.
func mcpDelegationGrant() core.DelegationGrant {
	return core.DelegationGrant{
		Pollen:           "mcp-Pollinator",
		OperationClasses: []string{core.CapSproutGrow, core.CapStomaPass, core.CapGitCommit, core.CapGenotypeCreate},
		Substrates:       []string{"core"},
	}
}

// mcpCallTool drives one tools/call through ProcessMCPMessage and returns the
// tool-result text and isError flag. A JSON-RPC protocol error fails the test:
// governance denials must surface as tool results, not protocol errors.
func mcpCallTool(t *testing.T, handler *MCPHandler, name string, args map[string]any) (string, bool) {
	t.Helper()

	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  map[string]any{"name": name, "arguments": args},
	})
	if err != nil {
		t.Fatalf("marshal tools/call %s: %v", name, err)
	}

	var response struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
		Error *mcpError `json:"error"`
	}
	if err := json.Unmarshal(handler.ProcessMCPMessage(payload), &response); err != nil {
		t.Fatalf("decode tools/call %s response: %v", name, err)
	}
	if response.Error != nil {
		t.Fatalf("tools/call %s returned a protocol error: %+v", name, response.Error)
	}

	text := ""
	if len(response.Result.Content) > 0 {
		text = response.Result.Content[0].Text
	}
	return text, response.Result.IsError
}

// delegatedToolCalls enumerates every MCP path that reaches a delegated
// operation-class: canonical dotted names, primary projections, and the
// deprecated sproutTendril alias (which reaches sprout.grow).
func delegatedToolCalls() map[string]map[string]any {
	return map[string]map[string]any{
		core.CapSproutGrow: {"transcript": "grow", "substrate": "core"},
		core.CapStomaPass:  {"substrate": "core", "workspaceTarget": "delegated", "expectedHead": "0123456789abcdef0123456789abcdef01234567", "command": []string{"gofmt", "-l", "."}},
		core.CapGitCommit:  {"substrate": "core", "message": "delegated commit"},
		"sproutGrow":       {"transcript": "grow", "substrate": "core"},
		"gitCommit":        {"substrate": "core", "message": "delegated commit"},
		"sproutTendril":    {"transcript": "grow", "substrate": "core"},
	}
}

// TestMCPCreateGenotypeAliasDeniedWithoutGrant proves that the legacy createGenotype
// MCP alias is properly governed by the delegation system, just like the canonical
// genotype.create capability.
func TestMCPCreateGenotypeAliasDeniedWithoutGrant(t *testing.T) {
	handler, bus, _, _ := newMCPDelegationTestHandler(t)

	// 1. Unwired gate (deny-closed)
	text, isError := mcpCallTool(t, handler, "createGenotype", map[string]any{
		"substrate":    "core",
		"name":         "test",
		"instructions": "do test",
	})
	if !isError {
		t.Fatalf("createGenotype with nil gate was not denied: %q", text)
	}

	// 2. Wired gate without pollen
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer(nil), Bus: bus}
	handler = handler.WithDelegation(gate, "")
	text, isError = mcpCallTool(t, handler, "createGenotype", map[string]any{
		"substrate":    "core",
		"name":         "test",
		"instructions": "do test",
	})
	if !isError {
		t.Fatalf("createGenotype without bound pollen was not denied: %q", text)
	}

	// 3. Authorized
	grant := mcpDelegationGrant()
	gate = &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{grant}), Bus: bus}
	handler = handler.WithDelegation(gate, "mcp-Pollinator")
	text, isError = mcpCallTool(t, handler, "createGenotype", map[string]any{
		"substrate":    "core",
		"name":         "test",
		"instructions": "do test",
	})
	if isError {
		t.Fatalf("authorized createGenotype was denied: %q", text)
	}
}

// TestMCPDelegatedCapabilitiesDeniedWithNilGate covers the fully unwired
// posture (deny-closed): a handler constructed without WithDelegation denies
// every delegated-class tool — including the deprecated sproutTendril alias —
// as an error tool-result, and never invokes the execution ports.
func TestMCPDelegatedCapabilitiesDeniedWithNilGate(t *testing.T) {
	handler, _, executed, _ := newMCPDelegationTestHandler(t)

	for name, args := range delegatedToolCalls() {
		text, isError := mcpCallTool(t, handler, name, args)
		if !isError {
			t.Errorf("%s with a nil gate was not denied: %q", name, text)
		}
		if !strings.Contains(text, "delegation denied") {
			t.Errorf("%s denial text = %q, want a delegation-denied explanation", name, text)
		}
	}
	if executed.Load() != 0 {
		t.Fatalf("executed %d delegated run(s) with a nil gate, want 0", executed.Load())
	}
}

// TestMCPDelegatedCapabilitiesDeniedWithoutBoundPollen covers the second
// deny-closed leg: a gate is wired and a covering grant exists, but no
// pollen is bound to the connection — every delegated-class tool is still
// denied and the denial is audited to the bus.
func TestMCPDelegatedCapabilitiesDeniedWithoutBoundSubject(t *testing.T) {
	handler, bus, executed, _ := newMCPDelegationTestHandler(t)
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{mcpDelegationGrant()}), Bus: bus}
	handler = handler.WithDelegation(gate, "")

	for name, args := range delegatedToolCalls() {
		text, isError := mcpCallTool(t, handler, name, args)
		if !isError {
			t.Errorf("%s without a bound pollen was not denied: %q", name, text)
		}
		if !strings.Contains(text, "delegation is not configured for this MCP session") {
			t.Errorf("%s denial text = %q, want the not-configured reason", name, text)
		}
	}
	if executed.Load() != 0 {
		t.Fatalf("executed %d delegated run(s) without a bound pollen, want 0", executed.Load())
	}

	event, found := lastDelegationEvent(bus)
	if !found {
		t.Fatal("subjectless denials left no audit event")
	}
	if event.Type != eventbus.EventDelegationDenied {
		t.Fatalf("audit event type = %s, want %s", event.Type, eventbus.EventDelegationDenied)
	}
}

// TestMCPDelegatedCapabilitiesAuthorizedByMatchingGrant: with a bound pollen
// and an active grant covering {pollen, operation-class, substrate}, every
// delegated-class tool — including the deprecated sproutTendril alias —
// dispatches through the Core, and each exercise is audited.
func TestMCPDelegatedCapabilitiesAuthorizedByMatchingGrant(t *testing.T) {
	handler, bus, executed, _ := newMCPDelegationTestHandler(t)
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{mcpDelegationGrant()}), Bus: bus}
	handler = handler.WithDelegation(gate, "mcp-Pollinator")

	calls := delegatedToolCalls()
	for name, args := range calls {
		text, isError := mcpCallTool(t, handler, name, args)
		if isError {
			t.Errorf("%s with a covering grant was denied: %q", name, text)
		}
	}
	if executed.Load() != int64(len(calls)) {
		t.Fatalf("executed %d delegated run(s), want %d", executed.Load(), len(calls))
	}

	event, found := lastDelegationEvent(bus)
	if !found {
		t.Fatal("authorized delegated invocations left no audit event")
	}
	if event.Type != eventbus.EventDelegationAuthorized {
		t.Fatalf("audit event type = %s, want %s", event.Type, eventbus.EventDelegationAuthorized)
	}
	if event.Data["pollen"] != "mcp-Pollinator" {
		t.Fatalf("audit event pollen = %v, want mcp-Pollinator", event.Data["pollen"])
	}
}

// TestMCPDelegatedCapabilityDeniedWithoutCoveringGrant: a bound pollen with
// zero grants is denied per-invocation, the execution port is never reached,
// and the denial is audited.
func TestMCPDelegatedCapabilityDeniedWithoutCoveringGrant(t *testing.T) {
	handler, bus, executed, _ := newMCPDelegationTestHandler(t)
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer(nil), Bus: bus}
	handler = handler.WithDelegation(gate, "mcp-Pollinator")

	text, isError := mcpCallTool(t, handler, core.CapStomaPass, map[string]any{
		"substrate": "core",
		"command":   []string{"gofmt", "-l", "."},
	})
	if !isError {
		t.Fatalf("stoma.pass without a covering grant was not denied: %q", text)
	}
	if executed.Load() != 0 {
		t.Fatal("a denied delegated invocation still executed")
	}

	event, found := lastDelegationEvent(bus)
	if !found {
		t.Fatal("denied delegated invocation left no audit event")
	}
	if event.Type != eventbus.EventDelegationDenied {
		t.Fatalf("audit event type = %s, want %s", event.Type, eventbus.EventDelegationDenied)
	}
	if event.Data["operationClass"] != core.CapStomaPass {
		t.Fatalf("audit event operation-class = %v, want %s", event.Data["operationClass"], core.CapStomaPass)
	}
}

// TestMCPDelegatedCapabilityDeniedOnSubstrateMismatch verifies the grant's
// substrate scope is enforced on the MCP surface.
func TestMCPDelegatedCapabilityDeniedOnSubstrateMismatch(t *testing.T) {
	handler, bus, executed, _ := newMCPDelegationTestHandler(t)
	grant := mcpDelegationGrant()
	grant.Substrates = []string{"another-substrate"}
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{grant}), Bus: bus}
	handler = handler.WithDelegation(gate, "mcp-Pollinator")

	text, isError := mcpCallTool(t, handler, core.CapGitCommit, map[string]any{
		"substrate": "core",
		"message":   "delegated commit",
	})
	if !isError {
		t.Fatalf("git.commit on an ungranted substrate was not denied: %q", text)
	}
	if executed.Load() != 0 {
		t.Fatal("a substrate-mismatched delegated invocation still executed")
	}
}

// TestMCPNonDelegatedCapabilityUnaffected is the security-first regression:
// a non-delegated capability dispatches exactly as today — with no gate, with
// a gate but no pollen, and with both — and produces no delegation audit
// event.
func TestMCPNonDelegatedCapabilityUnaffected(t *testing.T) {
	handler, bus, _, _ := newMCPDelegationTestHandler(t)

	assertListSessions := func(posture string) {
		t.Helper()
		text, isError := mcpCallTool(t, handler, core.CapListPhytomers, map[string]any{})
		if isError {
			t.Fatalf("session.list failed (%s): %q", posture, text)
		}
	}

	assertListSessions("nil gate")

	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer(nil), Bus: bus}
	handler = handler.WithDelegation(gate, "")
	assertListSessions("gate without pollen")

	handler = handler.WithDelegation(gate, "mcp-Pollinator")
	assertListSessions("gate with pollen")

	if _, found := lastDelegationEvent(bus); found {
		t.Fatal("non-delegated invocations produced a delegation audit event")
	}
}

// TestMCPStomaPassReceivesGrantEgress: an authorized MCP stoma.pass
// runs with exactly the authorized grant's egress allow-list — the same
// Stem-mediated egress the REST surface grants — while an "egress" value
// smuggled into the tool arguments never reaches the run. The allow-list is
// sourced only from the grant, and the adapter stamps its own origin.
func TestMCPStomaPassReceivesGrantEgress(t *testing.T) {
	handler, bus, executed, stomaSpec := newMCPDelegationTestHandler(t)
	grant := mcpDelegationGrant()
	grant.Egress = []string{"proxy.golang.org"}
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{grant}), Bus: bus}
	handler = handler.WithDelegation(gate, "mcp-Pollinator")

	text, isError := mcpCallTool(t, handler, core.CapStomaPass, map[string]any{
		"substrate":       "core",
		"workspaceTarget": core.StomaWorkspaceTargetDelegated,
		"expectedHead":    "0123456789abcdef0123456789abcdef01234567",
		"command":         []string{"go", "mod", "download"},
		// A caller must never widen its own egress: the allow-list has no
		// JSON surface on the input type, so this argument must be ignored.
		"egress": []string{"attacker.example"},
	})
	if isError {
		t.Fatalf("authorized stoma.pass was denied: %q", text)
	}
	if executed.Load() != 1 {
		t.Fatalf("executed %d stoma pass(s), want 1", executed.Load())
	}
	if len(stomaSpec.Egress) != 1 || stomaSpec.Egress[0] != "proxy.golang.org" {
		t.Fatalf("run egress = %v, want the grant's allow-list [proxy.golang.org]", stomaSpec.Egress)
	}
	if stomaSpec.Origin != session.OriginMCP {
		t.Fatalf("run origin = %q, want %q", stomaSpec.Origin, session.OriginMCP)
	}
	if stomaSpec.Pollen != "mcp-Pollinator" || stomaSpec.WorkspaceTarget != core.StomaWorkspaceTargetDelegated {
		t.Fatalf("run workspace identity = %+v, want the bound Pollen's delegated target", stomaSpec)
	}
}

// TestMCPStomaPassIgnoresArgumentEgress is the sharp negative: with a
// covering grant that allow-lists nothing, an "egress" value in the tool
// arguments still leaves the run with the empty (deny-all) list — arguments
// can never widen egress.
func TestMCPStomaPassIgnoresArgumentEgress(t *testing.T) {
	handler, bus, executed, stomaSpec := newMCPDelegationTestHandler(t)
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{mcpDelegationGrant()}), Bus: bus}
	handler = handler.WithDelegation(gate, "mcp-Pollinator")

	text, isError := mcpCallTool(t, handler, core.CapStomaPass, map[string]any{
		"substrate":       "core",
		"workspaceTarget": core.StomaWorkspaceTargetDelegated,
		"expectedHead":    "0123456789abcdef0123456789abcdef01234567",
		"command":         []string{"gofmt", "-l", "."},
		"egress":          []string{"attacker.example"},
	})
	if isError {
		t.Fatalf("authorized stoma.pass was denied: %q", text)
	}
	if executed.Load() != 1 {
		t.Fatalf("executed %d stoma pass(s), want 1", executed.Load())
	}
	if len(stomaSpec.Egress) != 0 {
		t.Fatalf("run egress = %v, want empty (deny-all): tool arguments must never widen egress", stomaSpec.Egress)
	}
}

// TestMCPPrimaryNameAuthorizesAsCanonicalOperationClass proves a primary MCP
// identifier authorizes as the canonical operation-class, never as the
// transport spelling.
func TestMCPPrimaryNameAuthorizesAsCanonicalOperationClass(t *testing.T) {
	cases := []struct {
		tool      string
		canonical string
		args      map[string]any
	}{
		{tool: "sproutGrow", canonical: core.CapSproutGrow, args: map[string]any{"transcript": "grow", "substrate": "core"}},
		{tool: "gitCommit", canonical: core.CapGitCommit, args: map[string]any{"substrate": "core", "message": "delegated commit"}},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			handler, bus, executed, _ := newMCPDelegationTestHandler(t)
			gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{mcpDelegationGrant()}), Bus: bus}
			handler = handler.WithDelegation(gate, "mcp-Pollinator")

			text, isError := mcpCallTool(t, handler, tc.tool, tc.args)
			if isError {
				t.Fatalf("%s with a covering canonical grant was denied: %q", tc.tool, text)
			}
			if executed.Load() != 1 {
				t.Fatalf("%s executed %d run(s), want 1", tc.tool, executed.Load())
			}
			event, found := lastDelegationEvent(bus)
			if !found {
				t.Fatal("authorized primary invocation left no audit event")
			}
			if event.Type != eventbus.EventDelegationAuthorized {
				t.Fatalf("audit event type = %s, want %s", event.Type, eventbus.EventDelegationAuthorized)
			}
			if event.Data["operationClass"] != tc.canonical {
				t.Fatalf("audit event operation-class = %v, want %s", event.Data["operationClass"], tc.canonical)
			}
			if event.Data["operationClass"] == tc.tool {
				t.Fatalf("authorization used the transport name %q", tc.tool)
			}
		})
	}
}

// TestMCPPrimaryNameDeniedWithoutCanonicalGrant proves a transport identifier
// cannot bypass a grant: gitStatus is denied when the grant does not contain
// git.status, and the denial is recorded against the canonical class.
func TestMCPPrimaryNameDeniedWithoutCanonicalGrant(t *testing.T) {
	handler, bus, executed, _ := newMCPDelegationTestHandler(t)
	grant := mcpDelegationGrant()
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{grant}), Bus: bus}
	handler = handler.WithDelegation(gate, "mcp-Pollinator")

	text, isError := mcpCallTool(t, handler, "gitStatus", map[string]any{
		"substrate": "core",
	})
	if !isError {
		t.Fatalf("gitStatus without a git.status grant was not denied: %q", text)
	}
	if !strings.Contains(text, "delegation denied") {
		t.Fatalf("gitStatus denial text = %q, want a delegation-denied explanation", text)
	}
	if executed.Load() != 0 {
		t.Fatal("gitStatus without a git.status grant still executed")
	}

	event, found := lastDelegationEvent(bus)
	if !found {
		t.Fatal("denied gitStatus left no audit event")
	}
	if event.Type != eventbus.EventDelegationDenied {
		t.Fatalf("audit event type = %s, want %s", event.Type, eventbus.EventDelegationDenied)
	}
	if event.Data["operationClass"] != core.CapGitStatus {
		t.Fatalf("audit event operation-class = %v, want %s", event.Data["operationClass"], core.CapGitStatus)
	}
}

// TestMCPCallRejectsUnapprovedTransportNames proves tools/call fails closed on
// hyphenated, underscored, case-folded, and unknown names.
func TestMCPCallRejectsUnapprovedTransportNames(t *testing.T) {
	handler, _, executed, _ := newMCPDelegationTestHandler(t)
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{mcpDelegationGrant()}), Bus: nil}
	handler = handler.WithDelegation(gate, "mcp-Pollinator")

	for _, name := range []string{"git_status", "git-status", "GitStatus", "git.status.extra", "noSuchTool"} {
		payload, err := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": name, "arguments": map[string]any{"substrate": "core"}},
		})
		if err != nil {
			t.Fatalf("marshal tools/call %s: %v", name, err)
		}
		var response struct {
			Error *mcpError `json:"error"`
		}
		if err := json.Unmarshal(handler.ProcessMCPMessage(payload), &response); err != nil {
			t.Fatalf("decode tools/call %s response: %v", name, err)
		}
		if response.Error == nil {
			t.Errorf("tools/call %s succeeded, want Tool not found", name)
			continue
		}
		if response.Error.Code != -32601 {
			t.Errorf("tools/call %s error code = %d, want -32601", name, response.Error.Code)
		}
	}
	if executed.Load() != 0 {
		t.Fatalf("unapproved names executed %d run(s), want 0", executed.Load())
	}
}

// TestMCPAdapterRelaysExecutionOutputWithoutItsOwnPrivacyFilter proves that the MCP
// surface (adapter) does not implement its own private-reasoning filter.
// The Sprout/Conductor execution boundary must return safe output.
// Stem Core relays that execution result.
// MCP is a transport adapter and does not independently filter it.
func TestMCPAdapterRelaysExecutionOutputWithoutItsOwnPrivacyFilter(t *testing.T) {
	chdirTempDir(t)
	sessions, err := session.NewManager(context.Background(), nil)
	if err != nil {
		t.Fatalf("session manager: %v", err)
	}

	coreSvc := core.NewService(sessions).
		WithSprout(core.SproutOperations{
			Run: func(ctx context.Context, spec core.SproutSpec) (core.SproutRunReport, error) {
				return core.SproutRunReport{
					Output:  "grown <thought>private</thought>",
					Outcome: "complete",
				}, nil
			},
		})

	bus := eventbus.New()
	handler := NewMCPHandler().WithSessions(sessions, nil).WithCore(coreSvc)
	gate := &DelegationGate{Authorizer: core.NewDelegationAuthorizer([]core.DelegationGrant{mcpDelegationGrant()}), Bus: bus}
	handler = handler.WithDelegation(gate, "mcp-Pollinator")

	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  map[string]any{"name": "sproutGrow", "arguments": map[string]any{"transcript": "grow", "substrate": "core"}},
	})
	if err != nil {
		t.Fatalf("marshal tools/call: %v", err)
	}

	var response struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(handler.ProcessMCPMessage(payload), &response); err != nil {
		t.Fatalf("decode MCP response: %v", err)
	}

	if len(response.Result.Content) == 0 {
		t.Fatalf("MCP response had no content")
	}

	var inner struct {
		Output string `json:"output"`
	}
	if err := json.Unmarshal([]byte(response.Result.Content[0].Text), &inner); err != nil {
		t.Fatalf("decode inner JSON from MCP text: %v", err)
	}

	if !strings.Contains(inner.Output, "<thought>private</thought>") {
		t.Fatalf("MCP response filtered private reasoning (adapter should not have its own filter). Got output: %q", inner.Output)
	}
}
