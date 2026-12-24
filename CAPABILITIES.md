# OpenTendril Capability & Authorization Model (CAPABILITIES)

This document describes the current implemented capability architecture: where
capability authority lives, how governed commands are projected across transport
surfaces, how delegated authorization works, and how capability authority relates
to execution isolation.

---

## 1. Core Registry Is the Governed Command Authority

Governed command capabilities are declared in the Stem Core registry
(`cmd/stem/internal/core/registry.go`). `core.CapabilityNames()` returns the
canonical set - the single source of truth for every governed command the system
offers.

A Core **Capability** is a transport-free declaration:

```go
type Capability struct {
    Name        string
    Description string
    InputSchema map[string]any                                      // JSON-Schema
    Invoke      func(ctx context.Context, input map[string]any) (any, error)
}
```

The `Invoke` signature carries zero transport types - no `net/http`, no MCP
message types, no CLI flag structs. That is the litmus test for the Core
boundary, enforced by `TestCoreHasNoTransportOrExecutionImports` in
`cmd/stem/internal/core/boundary_test.go`, which fails the build if Core imports
any transport (`net/http`, `receptors`) or execution (`conductor`, `terrarium`,
`gateway`, `mesh`, `historydb`) package.

### Architecture boundary

| Layer | Responsibility |
|---|---|
| **Core** (`cmd/stem/internal/core/`) | Governed capability declarations, delegation authorization, business logic. Transport-free. |
| **REST / MCP / CLI adapters** | Translate transport ↔ Core. Decode requests, encode responses, map errors. No business logic. |
| **Conductor / Terrarium** | Execution orchestration and isolation. The Core is structurally forbidden from importing them. |

The Stem is a deterministic routing/lifecycle kernel and governed capability
registry. LLM cognition belongs to the Mycorrhizal Network. The Stem does not
perform reasoning.

---

## 2. Governed Commands, Views, and Control-Plane Operations

Not every Stem operation is a governed command. The system distinguishes three
categories:

### Governed commands

Capabilities returned by `core.CapabilityNames()`. Every governed command:

- is declared once in the Core registry,
- is projected onto the canonical local transport surfaces (REST, MCP, CLI),
- is subject to interface-parity enforcement (§3).

### Views

Real operation-classes that are deliberately outside the governed command
registry. A view does not map to a command every surface must project, but it is
nonetheless a recognized operation-class: a delegation grant naming it
authorizes observation without authorizing execution.

Current view:

- **`sprout.watch`** - authorizes watching a Phytomer's run records, persisted
  events, live stream, and the headless current-state watch. Defined as
  `CapSproutWatch` in the registry constants, with a doc comment stating it is
  deliberately absent from `CapabilityNames()` and the parity registry. Because
  it is not in `CapabilityNames()`, governed command parity never evaluates it.
  MCP lists the view once as `sproutWatch`; that identifier is a locked MCP
  view, not a governed command and not a compatibility alias. Both current
  projections reuse the same ownership/grant rule:

  - REST/SSE: `GET /v1/phytomers/{sessionId}/watch`
  - MCP: `sproutWatch({ sessionId })` (one current-state snapshot per call)

  A delegated caller must hold a `sprout.watch` grant covering every Substrate
  targeted by a Phytomer's runs. A Seed-owned Phytomer is observable under this
  same rule even before the first Sprout exists. The observation includes safe
  continuation summaries (`continuationId`, `sequence`, `deliveryState`) when
  they exist. It does not expose raw continued intent, intent digest,
  idempotency key, reasoning, or credentials. It does not accept Fruit and does
  not grant `seed.grow` or `phytomer.continue`. There is no `seed.watch`
  operation-class. `seed.grow` does not imply `sprout.watch`. `phytomer.continue`
  does not imply `sprout.watch`.

### Control-plane operations

Operations deliberately excluded from the governed command registry because
exposing them on Pollinator-facing surfaces would create privilege escalation.
They are not Pollinator-facing governed command capabilities, are excluded from
`CapabilityNames()` and command parity, and their management surface varies by
operation: some are local CLI commands (e.g. `tendril setup`, `tendril serve`),
while others are exposed through dedicated Botanist-authenticated REST routes
(e.g. pending delegation confirmation at `GET /v1/delegation/pending`,
`POST /v1/delegation/pending/{id}/approve`,
`POST /v1/delegation/pending/{id}/deny`).

The current Botanist delegation management surface is local CLI control-plane
operation: `tendril delegation create` creates one complete bounded grant,
`grant` and `revoke` adjust operation classes on an existing grant, `grants`
inspects the projection, and `remove` removes one complete Pollen grant.
`pending`, `approve`, and `deny` manage pending confirmations. `create` and
`remove` are not governed capabilities and are not projected through REST or
MCP; they resolve the Stem control plane and consume the Core grant lifecycle.

The Botanist Fruit inventory is also a control-plane observation outside the
governed registry and parity set. `tendril fruit list` and
`tendril fruit list --json` call `ObserveFruitInventory`; private
`GET /v1/fruit` returns the same Core model through the Botanist lane. It
reports stable opaque Fruit identifiers derived from exact persisted claim
identity, durable Fruit provenance, deterministic review states, review-pressure
counts, Botanist disposition (`unreviewed`, `keep`, or `archive`), inventory
visibility (`active` or `archived`), and the latest append-only disposition
event when present. Git review state, disposition, and visibility remain
independent. Observation does not accept, merge, delete, block, or otherwise
mutate Fruit. Persistence or wiring failure for disposition state fails
explicitly rather than substituting defaults. It is not a `CapabilityNames()`
entry, a DelegationGrant operation-class, or an MCP tool/view, and it is
absent from the public Pollinator REST and MCP projections.

Private Botanist workspace lifecycle control-plane routes are likewise outside
`CapabilityNames()`, delegation grants, public Pollinator REST, and MCP. They
reuse Core and Conductor lifecycle authority on the Botanist lane only:

- `GET /v1/lifecycle/run-workspaces/{allocationRunId}`
- `POST /v1/lifecycle/run-workspaces/{allocationRunId}/reconcile`
- `POST /v1/lifecycle/run-workspaces/{allocationRunId}/abandon`
- `POST /v1/lifecycle/delegated-workspaces/inspect`
- `POST /v1/lifecycle/delegated-workspaces/abandon`

Both REST abandon routes require `confirm: true` and the exact `expected` report
from a fresh inspection, reject non-exact identifiers without normalization,
refuse dirty, unverified, or unknown-cleanliness workspaces server-side under
the Conductor mutation guard, and refuse mutations during active execution or
upgrade quiescence through `WorkAdmission`. Committed reviewable Fruit branches
remain preserved. Existing CLI `tendril workspace abandon` semantics are
unchanged.

Fruit disposition and archival uses one private Botanist-only control-plane
route outside `CapabilityNames()`, delegation grants, public Pollinator REST,
and MCP:

- `POST /v1/lifecycle/fruit/{fruitId}/disposition`

It validates an exact opaque `fruitId` without normalization, rejects
Pollinator contexts in Core, coordinates with upgrade quiescence via
`WorkAdmission`, re-observes fresh Git/forge evidence for that exact claim,
requires `confirm: true` and matching `expected` claim identity, review
evidence, and disposition cursor, and requires
`acknowledgeGitStateUnverified: true` when archiving Fruit whose fresh Git
review state is `unknown`. HistoryDB records decisions in the transactional,
append-only `fruitDispositions` table with exact claim identity, disposition,
visibility, timestamps, available authenticated Botanist attribution,
acknowledgement, and decision-time review evidence. Repeated equivalent
requests are idempotent and stale requests cannot overwrite intervening
decisions. Explicit `keep` restores archived Fruit to `active` visibility.
Archival changes inventory visibility only and never modifies or deletes Git
refs, commits, pull requests, workspaces, original Fruit claims, provenance,
or prior audit history.

The parity test `TestControlPlaneCapabilitiesExcluded` asserts that no
capability name in `CapabilityNames()` carries a control-plane prefix. The
current deny-list prefixes are:

| Prefix | Examples |
|---|---|
| `setup.` | First-time Stem setup |
| `init.` | Workspace initialization |
| `serve.` | Starting the Stem server |
| `pollinator.` | Pollinator credential management (create, list, revoke) |
| `delegation.` | Grant management (create, grant, grants, revoke, remove) |
| `hardiness.` | Deployment posture reporting |
| `git.setup.` | Git credential configuration |
| `mcp.` | MCP tool management (install, list, remove) |

Additionally, CLI-local commands such as `mesh keygen`, `mesh issue-token`, and
`tendril sequence dynamic` remain outside the governed registry because they
mint cryptographic material, manage local mesh keys, or provide CLI sugar that
synthesizes a file and invokes a governed capability.

---

## 3. Interface Parity

`core.CapabilityNames()` is the canonical governed capability identity. Grant
operation-classes stay those dotted names. REST and CLI continue to use
canonical identity as applicable. The MCP receptor translates transport only:
it publishes one deterministic lower-camelCase primary identifier per Core
capability, and that identifier maps one-to-one back to the canonical name.

Examples:

| Canonical Core / grant operation-class | Primary MCP tool |
|---|---|
| `git.continue` | `gitContinue` |
| `git.fetch` | `gitFetch` |
| `git.status` | `gitStatus` |
| `sprout.grow` | `sproutGrow` |
| `git.branch.list` | `gitBranchList` |

The governed command capability set is independently checked across four
architectural surfaces - Core, REST, MCP, and CLI - using five independently
derived observations (MCP is checked two ways):

1. **Core registry** - `core.CapabilityNames()`
2. **REST adapter** - capabilities from each receptor handler's `Capabilities()`
   method, reflecting what is actually mounted on the HTTP mux
3. **MCP adapter (declared)** - `mcp.CoreCapabilityNames()`, the canonical set
   the adapter projects
4. **MCP adapter (live)** - primary `tools/list` identifiers resolved through
   the adapter projection table back to `CapabilityNames()`. Compatibility
   aliases are not counted as extra governed capabilities.
5. **CLI adapter** - subcommand names collected from each CLI registration
   function

`TestInterfaceParityCoverage` in `cmd/stem/parity_test.go` asserts REST and CLI
set equality against the canonical names, and MCP complete/unique projection
against that same set. It goes red the moment:

- a governed capability is added to one surface but not the others, or
- a Core capability exists that an adapter failed to project, or
- an adapter exposes a governed capability that Core does not declare, or
- a listed primary MCP identifier does not map back to exactly one canonical
  Core capability.

MCP parity is not literal string equality of tool name and Core name.
Authorization and grant lookup always receive the canonical operation-class
(`git.status`), never the transport identifier (`gitStatus`).

Behavioral parity is also tested: `TestBehavioralParity_*` tests assert that
equivalent REST, MCP, and CLI requests decode to identical typed inputs and call
the same Core methods exactly once, proving adapters carry zero independent
business logic. MCP behavioral arms invoke the primary identifier.

**What parity does not cover.** Parity applies only to governed commands from
`CapabilityNames()`. It does not apply to views (`sprout.watch` / MCP
`sproutWatch`), control-plane operations, or compatibility aliases that may
exist on MCP outside the governed set. Those aliases resolve to existing
canonical capabilities and carry no independent authority. Locked MCP views
are listed by `tools/list` and resolved through a view-name map separate from
`ResolveMCPToolName`.

### Public Pollinator projection

Ordinary interface parity describes the canonical local REST, MCP, and CLI
governed command architecture. The public Pollinator HTTPS listener is a
deliberately narrower projection of the same Stem Core authority; it is not a
second capability registry and does not expose every capability covered by
local parity.

Its route set is exactly:

| Route | Projection |
|---|---|
| `GET /health` | Passive in-memory readiness |
| `POST /v1/pollinator/token` | Durable root to short-lived access-token minting |
| `POST /v1` | Public MCP projection |
| `POST /v1/seeds/grow` | `seed.grow` |
| `POST /v1/seeds/grow/async` | Compatibility presentation of detached `seed.grow` |
| `GET /v1/seeds/runs/{handle}` | Seed collection under `seed.grow` |
| `POST /v1/phytomers/{sessionId}/continue` | `phytomer.continue` |
| `GET /v1/phytomers/{sessionId}/watch` | `sprout.watch` view |

The durable Pollinator root is accepted only by the mint route. Governed public
data and MCP routes accept the short-lived Stem-signed access token in the
`Authorization` header; a Botanist bearer is invalid there, and the durable
root is invalid on ordinary public data and MCP routes. Query-string bearer
material has no public authentication effect. `Forwarded` and
`X-Forwarded-*` metadata do not affect Pollen, authority, listener provenance,
limits, or rate identity. Current grants remain authoritative for each
governed admission, even while an already-minted token ages out
cryptographically within its 15-minute cap.

The public MCP adapter supports initialization, `tools/list`, and `tools/call`.
It does not expose repository-backed `resources/list` or `resources/read`.
`tools/list` contains primary MCP identifiers for the canonical capabilities in
`DelegatedCapabilityNames()` plus the `sproutWatch` view. Compatibility aliases
are not listed and may resolve publicly only to an already-allowed delegated
Core capability. The public projection is an adapter over the existing Core
authority, not a separate public capability model.

---

## 4. Delegation Model

A durable `DelegationGrant` authorizes bounded delegated work on behalf of an
external Pollinator, replacing per-command host permission prompts with a
declared boundary the Botanist controls.

### Grant dimensions

A `DelegationGrant` (`cmd/stem/internal/core/delegation.go`) carries:

| Field | Purpose |
|---|---|
| `Pollen` | The trust-root identity (Pollinator, Phytomer, or mesh peer) exercising the grant. |
| `OperationClasses` | Explicit allow-list of delegable operation-class names (e.g. `"sprout.grow"`). Exact match; no wildcards. |
| `Substrates` | Scopes the grant to named Substrates. Exact match; a request naming no Substrate never matches. |
| `Egress` | Hostname allow-list bounding network egress for delegated execution. Empty means deny-all. |
| `Expires` | Expiration timestamp. Zero means the grant does not expire; revocation is removing it from the control-plane config. |
| `ConfirmAboveImpact` | Optional escalation threshold (`"low"`, `"medium"`, `"high"`). Invocations at or above this level escalate to Botanist approval rather than executing immediately. |

### Security semantics

- **Zero grants = deny all.** With no grants configured, the authorizer denies
  every delegated invocation. Non-delegated invocations never consult it.
- **A request cannot carry or widen its own grant.** Grants enter the authorizer
  only at construction, from the Stem's own control plane.
  `DelegationRequest` structurally carries no grant material, so neither a
  caller nor a file inside a cloned Substrate can self-escalate.
- **Grant matching is exact and bounded.** Pollen, operation-class, and
  Substrate must each match a value in the grant. No prefix matching, no
  wildcards.
- **Authority state is live.** The Stem resolves the current durable Pollinator
  roots when minting and reads current grants for each governed admission. Root
  revocation affects the next mint; grant removal or narrowing affects the next
  admission without restarting the Stem. An already-minted access token does
  not bypass current grant checks.
- **Grant data is isolated per admission.** Each authorizer deep-copies the
  grants it loads; later changes to the loaded slice cannot widen or narrow that
  admission's policy decision.
- **Empty egress means deny-all.** An empty `Egress` list means no network
  egress is permitted for delegated execution under that grant. The list is
  carried on the grant so an authorized decision is complete for downstream
  Terrarium enforcement.
- **Expiry is checked at authorization time.** A grant past its `Expires`
  timestamp is silently skipped.

### Remote-git deployment posture

A Stem installed with the remote-git posture still uses this registry and
these grants. The posture is resolved in Stem Core. Before a grant is matched,
Core denies every delegated operation class that is not one of the existing
Git capabilities, including a class that an earlier grant still names and
including `sprout.watch`. Git capabilities remain in `DelegatedCapabilityNames`
and still require an exact Pollen, operation class, and Substrate grant. The
serving Stem reads the posture for each admission. REST, MCP, and CLI adapters
do not apply a separate authorization rule. Execution methods in Core also
refuse the same non-Git capabilities, so a Botanist invocation on that Stem
cannot run them either. A missing posture file with no posture environment
variable remains the full posture.

### Remote Pollinator transport

The Stem's optional remote listener uses HTTPS terminated directly at the Stem
for the public Pollinator projection in §3. It is disabled when
`TENDRIL_REMOTE_LISTEN_ADDR`, `TENDRIL_REMOTE_TLS_CERT`, and
`TENDRIL_REMOTE_TLS_KEY` are all absent; incomplete or invalid configuration
fails closed. The client authenticates the Stem using system certificate roots
and normal chain plus hostname/IP SAN checks, with an optional named public
`trustAnchor` appended from the canonical Pollinator trust-anchor directory.
The minimum TLS version is 1.2. There is no insecure verification, TOFU,
arbitrary certificate acceptance, tunnel dependency, or mTLS Pollinator
identity.

Remote clients present their durable Pollinator root only to mint an access
token. Public data and MCP requests use that short-lived token, capped at 15
minutes, in the `Authorization` header. The Botanist bearer is invalid on the
public surface, the durable root is invalid on ordinary public data/MCP routes,
and query-string bearer material has no public authentication effect. Forwarded
headers do not change Pollen, authority, listener provenance, limits, or rate
identity. Plain HTTP remains supported by the restricted client only for a
literal loopback IP and the existing Unix-owner separation check; HTTPS uses
the TLS identity and does not use Unix UID identity. The standalone Gateway
remains separate and is not the supported remote Pollinator ingress.

### Impact confirmation

When a grant's `ConfirmAboveImpact` threshold is set and an invocation's impact
meets or exceeds it, the authorizer escalates:

- If a `PendingConfirmationStore` is attached, the authorizer creates a pending
  confirmation record (with a TTL) and returns `PendingConfirmation: true` with
  a `ConfirmationID`. The Botanist can approve or deny it. On a subsequent
  invocation with the same (Pollen, operation-class, Substrate) tuple, if an
  approved record exists it is consumed atomically and the invocation proceeds
  against the live grant - not a stale snapshot.
- If no pending store is attached, the invocation is denied with a
  confirmation-required reason.
- An invocation whose impact is undeclared (empty) ranks above every configured
  threshold, ensuring undeclared impact never slips under a confirmation bound.

This is an escalation mechanism, not the normal execution model. The purpose
of delegation is that a Botanist can grant freedom *inside a declared boundary*
rather than approve every action individually.

---

## 5. Delegated Subset

`DelegatedCapabilityNames()` returns the subset of governed commands that
execute work on behalf of an external Pollinator and therefore must pass the
delegation control plane (a grant covering {Pollen, operation-class, Substrate})
before they run on a Pollinator-facing surface.

Not every governed capability is delegated. The current delegated set is:

| Family | Delegated capabilities |
|---|---|
| Genotype | `genotype.create` |
| Phytomer | `phytomer.continue` |
| Sprout | `sprout.grow` |
| Stoma | `stoma.pass` |
| Seed | `seed.grow` |
| Git | `git.fetch`, `git.continue`, `git.commit`, `git.apply`, `git.push`, `git.pr`, `git.pr.update`, `git.branch`, `git.status`, `git.branch.list`, `git.prune` |

`phytomer.continue` is delegated. Phytomer create/list/get/update/delete/history
retain their current non-delegated command posture. Other families outside this
set (such as `genome.*`, `plasmid.*`, `mesh.*`, `sequence.*`) are governed
commands subject to parity but are not gated by the delegation authorizer on
Pollinator-facing surfaces.

`IsDelegatedCapability(name)` reports whether a named capability is in the
delegated set. The surfaces that gate per-invocation consult it.

---

## 6. Current Governed Capability Families

The governed capabilities in `core.CapabilityNames()` are grouped by family.
The registry itself is authoritative when exact command names or schemas are
needed.

### Phytomer

Session lifecycle: create, list, get, update (preference overrides), delete
(prune), and history (recent unified chat log).

`phytomer.continue` accepts continued intent for an active Seed-owned Phytomer.
Input is `sessionId`, `intent`, and `idempotencyKey`. Authoritative Pollen
comes from trusted Stem context. Authoritative Substrate is the Phytomer's
Stem-bound Seed ownership; the caller cannot nominate Pollen, Substrate,
Handle, grant, or Egress. Accepted intent is durable before acknowledgment and
is delivered only at the next permitted Mycorrhizal/Sprout cognitive boundary.
It does not interrupt or inject into a live Sprout/Terrarium and does not
widen Seed bounds. The grant is independently required; `seed.grow` does not
imply `phytomer.continue`.

### Genome

View the workspace Genome, reduce it (distill), or evolve it.

### Genotype

Create a new Genotype (behavioral persona).

### Plasmid

List available Plasmids or inject one into context.

### Mesh

Substrate grafting across the Mycelial Mesh: `mesh.graft` delegates a Substrate
commit through a peer Stem, `mesh.promote` promotes a branch. The trait
sub-family (`mesh.trait.list`, `mesh.trait.accept`, `mesh.trait.reject`)
manages inbound trait proposals from mesh peers.

### Sequence

List defined Sequences or grow (execute) one.

The fixed `release-preparation` Sequence is synchronous and Botanist-invoked.
`sequence.grow` accepts optional `bump` (patch by default, minor, major) and
`substrate` (configured OpenTendril Substrate alias) for this Sequence only.
Its optional `verify: "full"` mode runs `make check-all`; without it, the
Sequence performs its deterministic release-version, publication-state, exact
diff, and whitespace checks before delivery.
It performs deterministic release preparation and produces a signed commit
and Draft PR, not a release. See the
[release operator procedure](docs/development-process/releasing.md).

### Sprout

Grow a Sprout - emerge an ephemeral worker to execute a Transcript.

### Stoma

`stoma.pass` - pass a command through the Terrarium's Stoma (the single
controlled aperture in the isolation wall). Botanist calls retain direct
Substrate execution. An authenticated Pollinator must explicitly select
`workspaceTarget: "delegated"`, name a configured Substrate, and provide the
full expected Git HEAD. Core requires the exact Pollen/operation/Substrate
delegation witness; the Stem then resolves only that Pollen's existing owned
workspace and holds its lifecycle lock through command completion and
Terrarium teardown. It never creates or rotates a workspace or falls back to
the canonical checkout. Uncommitted changes are available to the command and
remain visible through governed Git status. Results include safe workspace
identity but no host path. The delegated workspace mount remains writable for
verification output, while its Git metadata is overlaid read-only; the Host
provider is refused for delegated execution. Existing command bounds,
network-sealed Terrarium behavior, and Stem-mediated grant-bounded egress are
unchanged. Remote-git posture continues to deny execution. CLI:
`tendril stoma pass --substrate <name> --workspace-target delegated
--expected-head <full-git-id> -- <command...>`; MCP: `stomaPass`; REST (local
surface): `POST /v1/stoma/pass`.

### Seed

Grow a Seed - activate a product-level goal. Each Seed growth has one canonical
Phytomer execution context. Canonical `seed.grow` accepts `detached: true` and
returns active `{ handle, phytomerId, status: "running" }` while Core owns
handle mint, durable opening, and background growth. REST
`POST /v1/seeds/grow/async` is compatibility presentation of that same Core
lifecycle, not a second detached path. The Seed handle and Phytomer ID are
distinct: dispatch and collection use the handle (`seed.grow`); observation of
that growth uses the Phytomer ID under `sprout.watch`. Observation does not
execute the Seed and does not accept Fruit. `seed.grow`, `phytomer.continue`,
and `sprout.watch` remain separately grantable.

Detached `seed.grow` requires a non-empty caller `idempotencyKey`. The key is
scoped by Pollen and paired with the normalized semantic request. A retry with
the same Pollen, key, and semantic request returns the original Seed handle and
Phytomer without creating a replacement opening or work lifecycle. Reusing the
key for a different semantic request conflicts. Synchronous Seed growth does
not require this key.

#### Direct interactive coding: `tendril chat`

`tendril chat` provides lightweight direct interactive coding for the single-user
posture. It is a Pollinator-facing presentation adapter over `seed.grow`,
`phytomer.continue`, and `sprout.watch`; it carries the same Stem authority and
is subject to the same governed lifecycle. It is not a separate capability system.

**Syntax:**

```
tendril chat [--substrate <name>] [--max-iterations N] [--timeout N] -- <verify argv...>
```

A bare `--` is required. Everything after it is the explicit verification command
argv that bounds success. No automatic verifier is supplied.

**Substrate selection:**

- With exactly one configured Substrate, `--substrate` may be omitted.
- With multiple configured Substrates, `--substrate` must name the target.

**PORT:** `PORT` controls the local Stem endpoint, defaulting to `18881` for new installations. The
Stem (`tendril serve`) and local client read the same variable. Upgrades preserve
the effective service endpoint and leave saved client connection settings
untouched. An administrator-owned full-unit override relying on historical
implicit `8080` must explicitly set Environment=PORT=8080 before upgrading;
the installer refuses otherwise instead of changing administrator-owned configuration.

**Active work:** The first non-empty terminal line starts a detached Seed. The
terminal immediately exposes the Seed handle and Phytomer identity. Safe progress
(`PhytomerObservation`) streams while the Seed is active.

**Continued intent:** Further non-empty input during an active Seed continues the
same Phytomer. Intent is durable before acknowledgment and delivered at the next
permitted cognitive boundary. It does not start a new Seed.

**Terminal settlement:** When the Seed reaches a terminal state the terminal
reports it. When Fruit exists, the terminal identifies the branch and commit.
The default branch remains unchanged until a human merges.

**Local controls:** `exit` / `/exit` close the terminal session. `--ws` is not
the direct coding path and is rejected at parse time.



Under the managed GitHub App/API posture, Seed writing iterations are chained
through local `tendril/seed-*` checkpoints: each successful iteration advances
the checkpoint, and the next iteration starts from its tip. These checkpoints
are internal convergence state, not remotely published Fruit; they do not
receive GitHub credentials and use a Tendril-owned local Git identity. The
converged result is published exactly once through the Stem-held managed App/API
path. Only the GitHub-created review branch and returned GitHub commit OID are
reported as Fruit identity. Publication configuration, execution-plan
resolution, or final API publication failure preserves the local Seed state,
returns the error, and reports no Fruit branch or commit. The default branch is
unchanged by this Seed growth.

### Git

The delegated Git family. Each operation-class is separately grantable. Git
execution runs on the Stem (the sole secret-holding zone), never inside a
sealed Sprout. Fetch and push use the configured Substrate connection and its
Stem-held credential.

| Capability | Behavior |
|---|---|
| `git.continue` | Separately grantable Medium-impact continuation for one exact feature branch. It resolves only the trusted Pollen's existing verified owned workspace and requires the requested branch to match that workspace's current branch. It rejects an unknown/default/terminal-merged/unowned branch, verifies configured remote identity before credential use, and acquires only that exact remote branch tip in an isolated staging repository; no unrelated tracking reference is refreshed, pruned, or changed. It determines ancestry from verified commit objects independently of upstream configuration. Equal tips return `current` without mutation. A clean strict ancestor may advance by fast-forward after remote/workspace revalidation; ahead, divergent, dirty, branch-mismatch, and changed-target states remain explicit outcomes. Staged, unstaged, untracked, ignored, and submodule changes prevent advancement. The structured result includes trusted Pollen and isolated workspace identity but no host path, plus branch, previous/verified/resulting HEADs, cleanliness, effective configured commit mode (`local` or `api`; continuation itself creates no commit or publication), outcome, and safe reason. CLI: `tendril git continue --substrate <name> --branch <feature>`; MCP: `gitContinue`; REST: `POST /v1/git/continue`. |
| `git.fetch` | Synchronize the configured named Substrate's remote branch tips into direct `refs/remotes/origin/*` tracking refs. The configured Substrate URL controls the destination; the checkout's single local `origin` URL is identity evidence and must match before credentials or network use. Fetch uses an isolated staging repository, imports and verifies objects before one atomic tracking-ref transaction, and prunes stale direct branch-tracking refs only. It leaves `origin/HEAD`, tags, `FETCH_HEAD`, local branches, `HEAD`, index, working tree, and remote configuration unchanged. It uses only an existing configured checkout and never creates or rotates a delegated workspace. |
| `git.apply` | Apply a UTF-8 Git patch of at most 1 MiB to the trusted Pollen's existing clean isolated workspace for a configured named Substrate. Requires an exact full expected HEAD; supports Git binary patches; leaves changes unstaged and does not create or rotate a workspace or branch. Returns only the configured Substrate, current branch, unchanged HEAD, and sorted workspace-relative changed paths. |
| `git.commit` | Commit the workspace state. Two modes are determined by the Substrate's connection configuration (see below). Successful results preserve `status` and `commitHash` and add `commitMode`, `publicationState`, `reconciliationState`, and `deliveryAction`. Local commits report `not-published` and `push`; API commits report confirmed publication and no push; no-op commits report `unchanged` and no action. API publication uncertainty reports `unknown` and `verify-publication`. Confirmed API publication with failed local reconciliation keeps publication confirmed, reports reconciliation failure, and does not request a push. Both modes use the same default-branch commit guard: commits to the repository's default branch are refused unless the Substrate explicitly sets `protectDefaultBranch: false`. |
| `git.push` | Push `HEAD` to a target branch on the remote (`HEAD:refs/heads/<branch>`). If no explicit branch is supplied, the workspace's current branch is used; if a branch is supplied, `HEAD` is pushed to that named remote branch. Normalizes and validates the target branch, resolves the default branch before push credential materialization or remote push, refuses pushes targeting the default branch or when the default branch cannot be resolved, and ignores `protectDefaultBranch: false` (there is no override for `git.push`). GitHub API default-branch discovery runs only for validated `github.com` origins when no branch is configured. Uses the Substrate's credential. Successful `status: pushed` results distinguish `publicationState: updated` from `publicationState: already-current` using an exact Git porcelain destination record. Deterministic pre-publication failures report `not-published` with `deliveryAction: correct-request`; a push process known not to have started may report `retry-push`. Remote rejection reports `rejected` and `correct-and-retry`; inconclusive execution reports `unknown` and `verify-publication`. Raw Git diagnostics are not included in the delivery result. |
| `git.pr` | Open a pull request. The base branch is resolved from the repository (never assumed). An existing open PR for the same head is returned rather than duplicated. A head branch that is the default branch is refused. PR creation does not merge. |
| `git.pr.update` | Update only explicitly supplied title, body, or Draft/Ready state for an exact positive PR number in a configured named Substrate. Current state is read first; already-satisfied values are a no-op. An explicit empty body clears it. Head/base, refs, open/closed state, and merge disposition are never changed. It never pushes, closes, merges, or enables auto-merge. This is a separately grantable operation-class and is not implied by `git.pr`. CLI: `tendril git pr-update --substrate <name> --number <n> [--title <title>] [--body <body>] [--draft|--ready]`; MCP uses `gitPrUpdate`, REST uses `POST /v1/git/pr-update`. |
| `git.branch` | Create or switch to a feature branch in the delegated local workspace only. With `fromDefault: true`, requires a clean workspace, resolves the default branch and its direct local `refs/remotes/origin/<default-branch>` ref, then creates a new branch from that exact commit OID; an existing target is refused. It makes no network call, so call `git.fetch` first when fresh remote state is required. Omitted or false preserves the current-branch behavior: an existing branch is switched to, never reset. Neither mode creates or moves remote refs, and a branch named as the repository's default branch is refused. CLI: `tendril git branch --substrate <name> --branch <feature> --from-default`; MCP/REST use the `fromDefault` JSON boolean. |
| `git.status` | Read-only report of workspace state: current branch, resolved default branch, uncommitted changes, ahead/behind, and whether a commit would be allowed. |
| `git.branch.list` | Classify local branches against forge evidence (merged, open PR, closed-unmerged, unpushed, etc.). Read-only. |
| `git.prune` | Delete local branches whose PR merged. Reports what would be deleted unless `confirm` is true. Never deletes the current or default branch, a branch with an open or unmerged PR, one the remote has never seen, or one held by another subject's workspace. |

`git.status` remains offline and is not invoked automatically by `git.fetch` or
another Git capability. REST, MCP, and CLI are projections of the same Core
contract; none carries fetch business logic.

**`git.commit` modes.** The Substrate's connection configuration determines
which mode is used:

- **Local mode** (default) - commits using local Git under the Substrate's
  configured commit name and email. Deny-closed: execution is refused when no
  commit identity is configured, so a delegated commit is always attributable.
  A created commit reports `publicationState: not-published`,
  `reconciliationState: not-required`, and `deliveryAction: push`. A no-op
  reports `status: nothing-to-commit`, `publicationState: unchanged`, and
  `deliveryAction: none`.
- **API mode** (`commit: api`) - requires a GitHub App connection. Creates the
  commit server-side through the GitHub API; GitHub supplies the identity and
  signature. For a delegated workspace, `git.commit` establishes only the
  current feature branch at the exact pre-commit `HEAD` (or accepts that
  already-matching remote state), refuses a conflicting remote tip, creates the
  commit, and reconciles the isolated workspace to the authoritative remote
  commit before reporting successful reconciliation. A successful result
  reports `publicationState: confirmed`, `reconciliationState: complete`, and
  `deliveryAction: none`. A publication whose local reconciliation fails keeps
  `publicationState: confirmed`, reports `reconciliationState: failed`, and
  does not require `git.push`. An unresolved ambiguous API result reports
  `publicationState: unknown` and `deliveryAction: verify-publication`. A
  no-op reports `publicationState: unchanged` and `deliveryAction: none`.
  When `paths` limits the commit, only matching changes enter the commit and
  unselected workspace changes are preserved; `git.status` reports those
  remaining changes. A commit covering all workspace changes leaves the
  workspace clean.
  **Managed readiness requirement:** for `checkout.mode=managed`,
  `tendril git setup --verify` additionally confirms that the GitHub App
  installation holds repository **contents write** permission before the first
  Seed run. The check is read-only and creates no branch, commit, push, or pull
  request. A missing write permission fails verify with an actionable diagnosis.
  This additional readiness probe does not apply to path or ephemeral checkouts;
  their setup-verification contract remains credential-only.

`git.push`, `git.pr`, and `git.pr.update` are separate operation-classes by
design: a Pollen granted only `git.pr` must never be able to publish a branch
or update an existing pull request as a side effect.
There is no governed `git.merge` capability - merging is a Botanist decision.

---

## 7. Terrarium Is Execution Boundary, Not Capability Authority

Capability authorization and execution isolation are separate concerns:

- **Capability authorization** is decided by the Core registry and the
  delegation authorizer before execution begins.
- **Execution isolation** is provided by the Terrarium - the filesystem and
  network boundary around a Sprout.

A **Sprout** is an ephemeral, strictly isolated worker that grows a Transcript.
A **Terrarium** is the isolation boundary wrapping it. The Terrarium ensures a
sealed Sprout cannot reach out on its own - external calls are Stem-mediated.

The Stem remains outside the Sprout/Terrarium distinction. It mediates governed
operations, holds credentials, and performs Git and network operations that a
sealed Sprout cannot. The Terrarium's Stoma (the single controlled aperture in
the isolation wall) is where commands enter and results leave.

Normal Terrarium environment is explicit-only. It does not implicitly inherit a
repository or working-directory `.env`, `TENDRIL_ENV_FILE`, provider API keys,
provider-selection or local-inference variables, Botanist or Pollinator
credentials, TLS or signing material, unrelated Git credentials, or unrelated
infrastructure environment. A requested read-only execution may receive
`TENDRIL_READONLY=true`; a Substrate's resolved Git credential is supplied only
when that Substrate explicitly sets `exposeToken: true`, while
`exposeToken: false` remains credential-free. Host-side Docker settings such as
`DOCKER_HOST` and `PATH` allow the Stem to reach Docker but do not become
container environment.

Anything deliberately supplied to a Sprout can be copied into files, logs,
commits, diffs, or other Git-reviewable Fruit. Fruit is an information channel
out of the execution boundary, not trusted secret storage or an isolation
boundary; `--network none` does not make unrelated Stem-secret injection safe.

Authorization decides *whether* an operation proceeds. The Terrarium decides
*where* it executes and *what it can reach*. The grant's egress allow-list
bridges the two: it is an authorization decision (what hosts this delegation
may contact) that the Terrarium enforces (by configuring the Stoma's network
policy).

Terrarium provider specifics are documented in `docs/TERRARIUM.md`.

---

## Invariants

| Concept | Role |
|---|---|
| **Stem** | Deterministic routing/lifecycle kernel and governed Core capability authority. Not reasoning. |
| **Mycorrhizal Network** | The LLM - cognitive side, external to the plant. |
| **Pollinator** | External requester that reaches in and asks for governed work. |
| **Pollen** | The identity a Pollinator presents; the trust-root a grant names. |
| **Sprout** | Ephemeral execution body. |
| **Terrarium** | Isolation boundary around a Sprout. |
| **Substrate** | Target repository. |
| **Fruit** | Git-reviewable output. The Botanist decides acceptance. |
| **Botanist** | The human who decides acceptance. |
| **Core registry** | Authoritative for governed commands. |
| **CLI / MCP / REST** | Transport adapters. No business logic. |
| **Views** | Real operation-classes, distinct from command parity. |
| **Control-plane operations** | Distinct from Pollinator-facing governed commands. |
| **Hardiness** | Reports deployment posture. Not an acceptance decision. |
| **Authorization ≠ containment** | A grant decides whether; a Terrarium decides where. |
