package core

import (
	"context"
	"sort"
)

// Capability names are the canonical governed capability identity. Transports may
// project that identity according to their adapter contract; Core itself does
// not own transport naming. Parity is asserted on this set (see the parity
// tests under cmd/stem). Adding a name here without wiring every surface, or
// wiring a surface without a name here, fails CI.
const (
	CapCreatePhytomer   = "phytomer.create"
	CapListPhytomers    = "phytomer.list"
	CapGetPhytomer      = "phytomer.get"
	CapUpdatePhytomer   = "phytomer.update"
	CapDeletePhytomer   = "phytomer.delete"
	CapPhytomerHistory  = "phytomer.history"
	CapContinuePhytomer = "phytomer.continue"

	CapGenomeView   = "genome.view"
	CapGenomeReduce = "genome.reduce"
	CapGenomeEvolve = "genome.evolve"

	CapGenotypeCreate = "genotype.create"

	CapPlasmidList     = "plasmid.list"
	CapPlasmidInject   = "plasmid.inject"
	CapMeshGraft       = "mesh.graft"
	CapMeshPromote     = "mesh.promote"
	CapMeshTraitList   = "mesh.trait.list"
	CapMeshTraitAccept = "mesh.trait.accept"
	CapMeshTraitReject = "mesh.trait.reject"
	CapSequenceList    = "sequence.list"
	CapSequenceGrow    = "sequence.grow"
	CapSproutGrow      = "sprout.grow"
	CapStomaPass       = "stoma.pass"
	CapSeedGrow        = "seed.grow"
	CapGitCommit       = "git.commit"
	CapGitPush         = "git.push"
	CapGitPR           = "git.pr"
	CapGitPRUpdate     = "git.pr.update"
	CapGitBranch       = "git.branch"
	CapGitStatus       = "git.status"
	CapGitBranchList   = "git.branch.list"
	CapGitPrune        = "git.prune"
	CapGitApply        = "git.apply"
	CapGitFetch        = "git.fetch"
	CapGitContinue     = "git.continue"
)

// CapSproutWatch is the read side of the sprout family: it authorises watching
// a phytomer that a subject's own runs were dispatched into: the stored run
// record, the persisted events, the live stream, and the headless
// current-state watch.
//
// It is deliberately absent from CapabilityNames() and the parity registry. A
// capability there is a command every surface must project; this is a view, and
// views are outside that registry by design. It is nonetheless a real
// operation-class: a grant naming it is what a delegated observer is measured
// against, and an operator can therefore hand out watching without handing out
// growing.
const CapSproutWatch = "sprout.watch"

// Capability is one declarative command capability. A single declaration is
// projected onto every surface: MCP reads Name/Description/InputSchema to build
// a tool, the CLI builds a subcommand, and all non-REST surfaces run it through
// Invoke. Invoke's signature carries zero transport types. This is the litmus test for
// the Core boundary.
type Capability struct {
	Name        string
	Description string
	// InputSchema is a JSON-Schema object describing Invoke's input map. It is
	// plain data (maps), transport-agnostic, and used to project MCP tool
	// definitions and CLI help.
	InputSchema map[string]any
	// Invoke runs the capability with a decoded input map and returns a
	// JSON-serializable result.
	Invoke func(ctx context.Context, input map[string]any) (any, error)
}

// CapabilityNames returns the canonical governed capability names, sorted. This
// is the single source of truth the parity tests compare every surface against.
func CapabilityNames() []string {
	names := []string{
		CapCreatePhytomer,
		CapListPhytomers,
		CapGetPhytomer,
		CapUpdatePhytomer,
		CapDeletePhytomer,
		CapPhytomerHistory,
		CapContinuePhytomer,
		CapGenomeView,
		CapGenomeReduce,
		CapGenomeEvolve,
		CapGenotypeCreate,
		CapPlasmidList,
		CapPlasmidInject,
		CapMeshGraft,
		CapMeshPromote,
		CapMeshTraitList,
		CapMeshTraitAccept,
		CapMeshTraitReject,
		CapSequenceList,
		CapSequenceGrow,
		CapSproutGrow,
		CapStomaPass,
		CapSeedGrow,
		CapGitCommit,
		CapGitPush,
		CapGitPR,
		CapGitPRUpdate,
		CapGitBranch,
		CapGitStatus,
		CapGitBranchList,
		CapGitPrune,
		CapGitApply,
		CapGitFetch,
		CapGitContinue,
	}
	sort.Strings(names)
	return names
}

// DelegatedCapabilityNames returns the canonical delegated operation-classes,
// sorted: the capabilities that execute work on behalf of an external Pollinator
// and therefore must pass the delegation control plane (a grant covering
// {pollen, operation-class, substrate}) before they run on a Pollinator-facing
// surface. This list is the single source of truth for which capabilities are
// delegated; the surfaces that gate per-invocation consult it.
func DelegatedCapabilityNames() []string {
	names := []string{
		CapGenotypeCreate,
		CapContinuePhytomer,
		CapSproutGrow,
		CapStomaPass,
		CapSeedGrow,
		CapGitCommit,
		CapGitPush,
		CapGitPR,
		CapGitPRUpdate,
		CapGitBranch,
		CapGitStatus,
		CapGitBranchList,
		CapGitPrune,
		CapGitApply,
		CapGitFetch,
		CapGitContinue,
	}
	sort.Strings(names)
	return names
}

// IsDelegatedCapability reports whether the named capability is a delegated
// operation-class, which must be authorized by a delegation grant before
// it is invoked on behalf of an external Pollinator.
func IsDelegatedCapability(name string) bool {
	for _, delegated := range DelegatedCapabilityNames() {
		if delegated == name {
			return true
		}
	}
	return false
}

// Capabilities returns the live registry: one entry per canonical name, each
// bound to this Service's typed methods.
func (s *Service) Capabilities() []Capability {
	caps := []Capability{
		{
			Name:        CapCreatePhytomer,
			Description: "Create a new Phytomer with optional LLM/genotype preferences.",
			InputSchema: schemaObject(map[string]any{
				"origin":      stringProp("Interaction origin recorded on the Phytomer (cli, mcp, rest)."),
				"preferences": preferencesSchema(),
			}, nil),
			Invoke: func(ctx context.Context, input map[string]any) (any, error) {
				var in CreateSessionInput
				if err := decodeInput(input, &in); err != nil {
					return nil, err
				}
				return s.CreateSession(ctx, in)
			},
		},
		{
			Name:        CapListPhytomers,
			Description: "List all live Phytomers, most recently active first.",
			InputSchema: schemaObject(map[string]any{}, nil),
			Invoke: func(ctx context.Context, _ map[string]any) (any, error) {
				return s.ListSessions(ctx)
			},
		},
		{
			Name:        CapGetPhytomer,
			Description: "Fetch a single Phytomer by id.",
			InputSchema: schemaObject(map[string]any{
				"sessionId": stringProp("The Phytomer id."),
			}, []string{"sessionId"}),
			Invoke: func(ctx context.Context, input map[string]any) (any, error) {
				var in GetSessionInput
				if err := decodeInput(input, &in); err != nil {
					return nil, err
				}
				return s.GetSession(ctx, in)
			},
		},
		{
			Name:        CapUpdatePhytomer,
			Description: "Merge preference overrides (provider, model, genotype, substrate, …) into a Phytomer.",
			InputSchema: schemaObject(map[string]any{
				"sessionId":   stringProp("The Phytomer id."),
				"preferences": preferencesSchema(),
			}, []string{"sessionId"}),
			Invoke: func(ctx context.Context, input map[string]any) (any, error) {
				var in UpdateSessionInput
				if err := decodeInput(input, &in); err != nil {
					return nil, err
				}
				return s.UpdateSessionPreferences(ctx, in)
			},
		},
		{
			Name:        CapDeletePhytomer,
			Description: "Prune a Phytomer and its persisted state.",
			InputSchema: schemaObject(map[string]any{
				"sessionId": stringProp("The Phytomer id."),
			}, []string{"sessionId"}),
			Invoke: func(ctx context.Context, input map[string]any) (any, error) {
				var in DeleteSessionInput
				if err := decodeInput(input, &in); err != nil {
					return nil, err
				}
				if err := s.DeleteSession(ctx, in); err != nil {
					return nil, err
				}
				return map[string]any{"sessionId": in.SessionID, "deleted": true}, nil
			},
		},
		{
			Name:        CapPhytomerHistory,
			Description: "Return a session's recent unified chat log.",
			InputSchema: schemaObject(map[string]any{
				"sessionId": stringProp("The Phytomer id."),
				"limit":     map[string]any{"type": "integer", "description": "Max messages to return (default 50)."},
			}, []string{"sessionId"}),
			Invoke: func(ctx context.Context, input map[string]any) (any, error) {
				var in SessionHistoryInput
				if err := decodeInput(input, &in); err != nil {
					return nil, err
				}
				return s.SessionHistory(ctx, in)
			},
		},
		{
			Name:        CapContinuePhytomer,
			Description: "Accept continued intent for an active Seed-owned Phytomer. Substrate and Pollen are resolved from Stem-owned Seed state; callers cannot nominate them.",
			InputSchema: schemaObject(map[string]any{
				"sessionId":      stringProp("The Phytomer id of the active Seed-owned run."),
				"intent":         stringProp("The continued developer intent to accept for the next Sprout."),
				"idempotencyKey": stringProp("Caller retry identity for this continued intent."),
			}, []string{"sessionId", "intent", "idempotencyKey"}),
			Invoke: func(ctx context.Context, input map[string]any) (any, error) {
				var in ContinuationInput
				if err := decodeInput(input, &in); err != nil {
					return nil, err
				}
				return s.ContinuePhytomer(ctx, in)
			},
		},
	}
	caps = append(caps, s.genomeCapabilities()...)
	caps = append(caps, s.genotypeCapabilities()...)
	caps = append(caps, s.plasmidCapabilities()...)
	caps = append(caps, s.meshCapabilities()...)
	caps = append(caps, s.sequenceCapabilities()...)
	caps = append(caps, s.sproutCapabilities()...)
	caps = append(caps, s.stomaCapabilities()...)
	caps = append(caps, s.seedCapabilities()...)
	caps = append(caps, s.gitCapabilities()...)
	return caps
}

// --- tiny JSON-schema helpers (plain maps, no external deps) ----------------

func schemaObject(properties map[string]any, required []string) map[string]any {
	schema := map[string]any{
		"type":       "object",
		"properties": properties,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func stringProp(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func preferencesSchema() map[string]any {
	return schemaObject(map[string]any{
		"provider":         stringProp("LLM provider override for this session."),
		"model":            stringProp("Model override for this session."),
		"genotype":         stringProp("Genotype (system-prompt persona) override."),
		"epigeneticGenome": stringProp("Epigenetic Genome override."),
		"substrate":        stringProp("Named Substrate or checkout path this Phytomer grows against."),
	}, nil)
}
