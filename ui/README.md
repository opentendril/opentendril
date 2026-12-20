# OpenTendril Greenhouse (`ui/`)

The **Greenhouse** (the Command Center UI) is the visual operator UI for
OpenTendril, a single, desktop-grade dashboard an operator leaves open all day
to watch every Tendril the Go Stem is growing. It replaces the fragmented "one
CLI terminal per run" workflow with one living view where live orchestration
activity is legible at a glance and nothing is lost on refresh.

It is a **strictly decoupled client.** It talks to the Stem only over the
documented REST + WebSocket surface (see
[`docs/GREENHOUSE.md`](../docs/GREENHOUSE.md) for the full contract) and
has zero coupling to Go internals.

---

## Running it

The UI is a static React app built with Vite. It has no server of its own.

### Installed governed path

The ordinary governed first-use path uses the optional Greenhouse installed by
the governed installer. It is separate from the Stem and requires no
OpenTendril repository checkout or Compose invocation. Use explicit
administrator authority for lifecycle calls:

```bash
sudo /usr/local/sbin/opentendril-greenhouse start
sudo /usr/local/sbin/opentendril-greenhouse stop
sudo /usr/local/sbin/opentendril-greenhouse restart
sudo /usr/local/sbin/opentendril-greenhouse status
sudo /usr/local/sbin/opentendril-greenhouse check
sudo /usr/local/sbin/opentendril-greenhouse address
```

The normal address is `http://127.0.0.1:4173`. `start` and `restart` require
the Stem Unix socket. Installed Greenhouse uses Unix transport only and has no
normal TCP fallback. Its browser-facing address is loopback-only. `stop` stops
Greenhouse only; it does not stop the Stem. No Greenhouse-specific sudoers or
`NOPASSWD` grant is installed. Follow
[`GUIDE-QUICKSTART.md`](../docs/GUIDE-QUICKSTART.md#first-governed-work-through-greenhouse)
for the Botanist-key handoff and first Fruit.

### Development

The Stem sets no CORS headers, so in development Vite proxies the REST and
WebSocket surfaces through its own origin. Point `STEM_TARGET` at your running
Stem (defaults to `http://localhost:18881`):

```bash
cd ui
npm install
STEM_TARGET=http://localhost:18881 npm run dev   # http://localhost:5173
```

The proxy (see [`vite.config.ts`](./vite.config.ts)) forwards `/v1`, `/health`,
and `/ws` (with WebSocket upgrade) to the Stem, so the browser makes only
same-origin requests.

### Repository Compose development and reference deployment

The repository Compose example is an **optional, isolated, containerized UI
front**: a hardened nginx container that serves the built bundle and
reverse-proxies `/v1`, `/health`, and `/ws` (with WebSocket upgrade) to the
Stem through the local Unix socket at `/var/lib/opentendril-transport/stem.sock`.
It is development/reference behavior, not the installed first-use path.
The browser sees a **single origin**, so no CORS configuration exists anywhere
and the Stem stays headless. Docker is already a core dependency (Tendrils
sprout into containerized substrates), so this adds no new requirement, and
no local Node/npm is needed; the image builds the bundle itself in a
multi-stage build.

```bash
docker compose --profile ui up -d     # from the repo root
# → http://127.0.0.1:4173
```

When this checkout is on a machine that already has the governed Stem and
Greenhouse installed, `sudo make dev-deploy` from the repository root builds
the Stem, the MCP client, and `opentendril-greenhouse:dev` from that
checkout. It uses the same container lifecycle as the installed wrapper,
keeps the verified release image, and returns to it with
`sudo make dev-rollback`. The Compose profile above remains the reference
declaration of that container contract.

Explicit TCP (only when the Stem is intentionally reachable by TCP) is a
separate Compose profile. It does not mount
`/var/lib/opentendril-transport` and can start on a host that has no local
Stem socket:

```bash
STEM_HOST=stem.example docker compose --profile ui-tcp up -d
```

The Compose Unix-transport reference path is:

```
browser → 127.0.0.1:4173 → Greenhouse nginx → read-only /var/lib/opentendril-transport
        → /var/lib/opentendril-transport/stem.sock → the Stem's authenticated mux
```

The Stem can stay bound to `127.0.0.1:18881` (`TERROIR_HOST` unset). The
Greenhouse does not use host networking and does not reach the Stem through
`host.docker.internal`.

The service is **opt-in**: without `--profile ui` it never starts, and the
system is 100% operable without it (CLI / MCP / OpenAPI are capability-parity
peers). Configuration knobs (all optional, via environment):

| Variable | Default | Meaning |
| --- | --- | --- |
| `UI_BIND` | `127.0.0.1` | Host interface to publish on. Loopback-only by default; set `0.0.0.0` for LAN access. |
| `UI_PORT` | `4173` | Host port for the UI front. |
| `STEM_SOCKET` | `/var/lib/opentendril-transport/stem.sock` | Stem Unix socket used by `--profile ui`. |
| `STEM_HOST` | required for `--profile ui-tcp` | Stem TCP host. Unused by `--profile ui`. |
| `STEM_PORT` | `18881` | Stem TCP API port (`--profile ui-tcp`). |
| `STEM_GATEWAY_PORT` | `9090` | Dedicated `/ws` gateway listener in TCP mode; the proxy falls back to `STEM_PORT` if it is down. |

**Security posture:** the proxy adds no credentials and bypasses nothing. The
Botanist's `Authorization: Bearer` key passes through untouched and the Stem's
`withAPIKeyAuth` remains the sole authority. Only `/health`, `/v1*`, and `/ws`
are proxied; nothing else on the host is reachable. `--profile ui` bind-mounts
only `/var/lib/opentendril-transport`, read-only, and does not create that
path if it is missing. `--profile ui-tcp` mounts no Unix transport directory.
Neither profile mounts `/home/tendril`, Botanist keys, Pollinator credentials,
grants, or the Stem executable. The container runs as a non-root user with a
read-only root filesystem, all capabilities dropped, and `no-new-privileges`.
The browser connection state includes the entered Botanist key in `localStorage`;
REST requests send it as a bearer and the browser WebSocket uses the existing
authenticated query mechanism.

With the Compose container in front, open `http://127.0.0.1:4173`, leave the
**Stem address** blank (same origin), and enter the required Botanist key. The
browser never configures a filesystem socket.

### Manual static build (alternative)

```bash
npm run build     # type-checks with tsc, emits static assets to ui/dist/
```

`ui/dist/` is a self-contained static bundle. Serve it from the **same origin
as the Stem's API surface** (i.e. behind your own reverse proxy fronting both),
so `/v1`, `/health`, and `/ws` resolve without cross-origin requests, because the Stem
sets no CORS headers by design. A full Stem URL in onboarding is only for a
cross-origin Stem that has been configured to allow it.

### Testing

```bash
npm run test:e2e   # builds ui/dist, serves it via `vite preview`, runs Playwright
```

`tests/e2e.spec.ts` is a foundational Playwright suite covering onboarding,
the `/ws` EventBus connection, and session-rail rendering. It mocks the Go
Stem entirely at the network layer (HTTP via `page.route`, `/ws` via
`page.routeWebSocket`), so it needs no Docker, no real Stem, and no LLM
provider, and runs identically in CI. Playwright lives in `devDependencies`
only; `ui/Dockerfile`'s production stage copies just `dist/`, never
`node_modules`, so it never reaches the shipped image.

### Onboarding (no `.env`)

On first load a welcome screen asks a non-technical operator for the Stem
address and the required, non-empty Botanist bearer key. Whitespace-only input
is rejected. `/health` checks reachability, then the authenticated
`/v1/sessions` request verifies the key before Greenhouse enters. An invalid
key is rejected. After successful onboarding, the current connection state,
including the key, is persisted in browser `localStorage` as
`opentendril.connection`. REST requests send `Authorization: Bearer ...`; the
browser WebSocket uses the existing authenticated `?key=` query mechanism.
No `.env` editing is needed. "Uproot" clears the stored connection and returns
to onboarding. Provider LLM keys remain server-side; the UI does not manage
them.

---

## Stack & key decisions

| Choice | Rationale |
| --- | --- |
| **React 18 + Vite + TypeScript** | Vite over Next because this is a pure client of an existing API. There is no SSR surface. TypeScript because every wire shape is mirrored from the Go structs and the compiler enforces the match. |
| **Zustand** for state | The whole app is one WebSocket-driven event fold. A small external store fits that far better than context/reducer prop-plumbing, and lets non-React modules (the socket client) dispatch into state directly. |
| **Hand-written SVG + CSS animation** for the visualization | No charting or animation dependency. The botanical scene is bespoke. A generic chart library cannot express "a withering tendril tip". SVG keeps the whole thing declarative, themeable via CSS custom properties, and light (≈58 KB gzipped total bundle). |
| **A pure reducer for the garden** | `applyGardenEvent(state, event)` is a pure fold. Live WebSocket events, replayed persisted history rows, and `/ws?replay=` frames all drive the *identical* code path, which is what makes refresh-resilient hydration possible (see below). |

---

## Component tree

```
App                         gates on stored connection settings
├─ Onboarding               welcome screen; validates /health + /v1/sessions, persists to localStorage
└─ CommandCenter            app shell; boots the store (WS + hydration), renders the grid
   ├─ PendingConfirmations  topbar: open pending confirmations, approve or deny, then reconcile from the Stem list
   ├─ SessionRail           left: Work list and bounded canonical Sprout-run discovery across Phytomers
   ├─ GardenCanvas          center: the living visualization (moves aside when a run is open)
   │  └─ PlantFigure        one orchestration = one plant (stem, branches, tendril tips)
   │     └─ SelectionArena  a phenotypic-selection step = an arena of competing phenotype pods
   ├─ EventTicker           center-bottom: EventBus pulse; collapsed while a run is open
   ├─ ChatPanel             right: Seed workbench (dispatch, watch, continuation, Fruit) + sprout-runs list
   └─ DrilldownDrawer       run review: observation facts, task transcript, tool activity; raw telemetry collapsed
```

Supporting modules:

- `lib/types.ts`: TypeScript shapes mirrored **field-for-field** from the Go
  structs (`session.go`, `historydb.go`, `gateway.go`, `eventbus.go`). Nothing
  here is invented; every field matches what the backend emits.
- `lib/api.ts`: thin typed REST client. It attaches the bearer key, builds the
  `/ws` URL (with the `?replay=100` hydration parameter), and reads the Phytomer
  watch with that same bearer on the `Authorization` header.
- `lib/ws.ts`: resilient WebSocket client with capped exponential-backoff
  reconnect and lifecycle-status callbacks.
- `state/connection.ts`: onboarding settings, persisted to `localStorage`.
- `state/garden.ts`: the pure garden reducer (the event → visual fold).
- `state/store.ts`: the central store. It hydrates Phytomers, messages, runs,
  and the ticker, and it tracks Seed dispatch, the active Phytomer watch, the
  durable Seed record, continuation, Fruit inventory, drilldown, and the
  latest successful pending-confirmation list.
- `styles/global.css`: the design system (deep-loam dark theme, glassmorphism,
  the Rhizome/Sprout/Tendril colour language) driven by CSS custom properties.

---

## State-management model

One Zustand store (`state/store.ts`) is the single source of truth. It holds:

- `sessions`, `activeSessionId`: the Work rail and current context. The rail
  heading is Work. Normal new work starts in the Workbench. CLI, MCP, and REST
  Phytomers remain in the list. The label is the durable Seed goal, then the
  persisted Sprout transcript, then Phytomer.
- `messagesBySession`, `runsBySession`, `eventsBySession`: per-Phytomer data.
  The active Phytomer's messages and events hydrate when selected. Boot and
  reconnect discover canonical run records for up to the 10 most recently
  active Phytomers. The active Phytomer still receives its normal full session
  hydration, including its run list when it is outside that set. New work
  dispatches a detached Seed and then watches that canonical Phytomer. The
  durable Seed `goal` is the task label. An unresolved Seed dispatch keeps one
  retry identity in `sessionStorage` and resolves it only by retrying that same
  request with the same idempotency key. `/v1/chat/completions` is not used
  for new work.
- `garden`: the botanical scene graph, produced *only* by folding events
  through `applyGardenEvent`.
- `ticker`: a bounded rolling window of recent events for the Event Pulse.
- `wsStatus`, `hydration`: connection and hydration lifecycle flags that drive
  the status badge and the "re-growing state" pill.
- `pendingConfirmations`: the last successful `GET /v1/delegation/pending`
  array. Greenhouse polls that route from one timer every 5 seconds while it
  is open, and refreshes it again on boot and EventBus reconnect. At most one
  list read is in flight. A failed read keeps the previous array and does not
  fail the rest of hydration. The array is not stored in browser persistence.
  Approve and deny use the Botanist POST routes, then read the list again
  after the POST settles. Approval records the Botanist's decision. It does
  not resume execution. EventBus frames do not create pending rows.

The garden is deliberately **derived, never hand-mutated**: every visual change
is the result of an event passing through the reducer. This is what lets the
same code render a live feed, a cold history replay, and a reconnect replay
without special cases.

---

## Refresh-resilient hydration flow

The contract is: **on refresh or reconnect, no state is lost and there is no
flash of empty.** The order matters, and it is enforced in `state/store.ts`:

1. **Open the WebSocket first and buffer.** `boot()` connects the socket
   immediately. While hydration is in flight, incoming live events are pushed
   into an in-memory `liveBuffer` instead of being applied, so nothing that
   arrives mid-hydration is dropped.
2. **Hydrate cold state from REST underneath.** `GET /v1/phytomers`, then the
   active Phytomer's `…/history` (messages) and `…/events` (persisted
   telemetry). In parallel, fetch canonical `…/sprout-runs` records for up to
   the 10 most recently active Phytomers. The active Phytomer still receives
   its normal full session hydration, including its run list if it is outside
   that set. Previously rendered state is never cleared while this runs.
3. **Re-grow the garden from persisted events**, oldest-first, through the same
   `applyGardenEvent` reducer. On a fresh connect the socket also requests
   `/ws?replay=100`, which prepends the bus's recent in-memory history. This
   recovers *session-less* sequence telemetry (parallel-sprouting, mycelial
   merge, phenotypic-selection) that the per-session REST events endpoint cannot
   return because those events carry no session id.
4. **Flush the buffer on top, then go live.** The buffered live events are
   applied over the hydrated state and the store switches to pass-through mode.
   The active Phytomer watch then opens on `GET /v1/phytomers/{id}/watch`.
   When the observation includes a Seed handle, Greenhouse collects
   `GET /v1/seeds/runs/{handle}` and uses that `goal`, status, verification,
   and Fruit provenance. Terminal work also reads `GET /v1/fruit` for review
   state. A 404 from the watch leaves the Phytomer on its historical Sprout
   runs. A response that is not an event stream, and observation data that
   cannot be read, stay watch errors and do not take that historical path. The
   watch stops at a terminal Seed status and does not reconnect on its own.

The transition is a *merge*, not a reset. A refresh mid-orchestration re-grows
the garden from history and picks the live feed back up with no visible seam;
a small "re-growing state from history" pill is shown instead of a blank shell.
On WebSocket drop, the client reconnects with backoff and re-runs the same
hydrate-then-go-live sequence, so anything that happened while disconnected is
recovered.

SessionRail shows the bounded cross-Phytomer run discovery. Sprout lifecycle
events on the EventBus trigger an authoritative `/sprout-runs` refresh; the
event payloads are invalidation signals and do not define canonical run state.
Selecting a discovered run fetches current persisted `/events` evidence from
the Stem before the review is marked complete. Reviewing a run from another
Phytomer does not switch the active Phytomer or retarget Seed continuation.
The workbench stays on the active Seed, and the run drawer stays the detailed
Sprout evidence, including `terrariumProvider` when that run recorded one.

---

## EventBus event → botanical-visual mapping

Each orchestration renders as one **plant**. A plant is keyed by sequence name
(`seq:<name>`) when the event carries one, else by session (`ses:<id>`), else by
its source step for Sprout-only streams (an ambient plant). Each step id is a
**branch** off the stem; each parallel sprout is a **tendril tip** on that
branch; a phenotypic-selection step grows a **selection arena** of competing
pods. Payload field names below match the Go publishers exactly.

| Event (`type`) | Key payload fields | Visual mutation |
| --- | --- | --- |
| `parallel-sprouting` | `phase:"map"`, `sproutCount` | Branch unfurls with `sproutCount` dashed **buds** awaiting sprouts. |
| `sprout-emerged` | `sproutIndex`, `branchName`, `detail` | A **tendril tip** grows in (stroke-dash draw), lit chlorophyll-green. |
| `mycorrhizal-request-begun` | `stepId`, `providerRequestAttempted` | Ambient pulse: the first provider / Mycorrhizal request for that Sprout has begun. |
| `sprout-matured` | `sproutIndex`, `branchName` | The tip **blooms**: gold bud with a glow. |
| `sprout-withered` | `sproutIndex`, `branchName`, `detail` | The tip **desaturates to umber, droops, and fades** (never removed; the loss stays visible). |
| `mycelial-merge` | `phase:"reduce"`, `maturedCount`, `witheredCount` | Glowing **filaments run from matured tips back into the branch node**, which pulses (consensus being grown). |
| `mycelial-merge` | `phase:"complete"` | The node **consolidates** (spore-blue, steady glow). |
| `phenotypic-selection` | `phase:"start"`, `populationSize`, `maxGenerations`, `fitnessGoal` | A **selection arena** ring appears at the branch tip. |
| `phenotypic-selection` | `phase:"generation"`, `generation`, `population` | A fresh generation of **phenotype pods germinate** around the ring; the ring pulses. |
| `phenotypic-selection` | `phase:"evaluated"`, `survivors`, `withered`, `bestScore`, `alphaScore`, `alphaBranch` | The fittest **`survivors` pods stay lit green; the rest compost** (fall and fade). Best score labelled. |
| `phenotypic-selection` | `phase:"complete"`, `alphaBranch`, `alphaScore` | The **AlphaPhenotype crowns gold** (bright glow) with its fitness score. |
| `stream-token` | `source=stepId`, `data.type` `stream.start`/`stream.end` | Active step branch glows and pulses sap (content-free cadence signal). |
| `sequence-complete` | `sequence` | The plant **fruits**: crown blooms gold, marked matured. |
| `sequence-failure` | `stepId`, `error` | The branch **scorches** red; the plant is marked withered with the failure detail. |
| `health-*`, `terrarium-oom`, `terrarium-timeout`, `api-key-invalid`, `rhizome-update`, `xylem-transport`, `hormonal-trigger` | none | **Ambient weather.** These refresh the plant's liveness and surface in the Event Pulse ticker; they do not grow dedicated structures. |

---

## Observation and Privacy

Historical persisted thought/token payloads (`thought-branch` events or raw model stream text) may still exist physically in operator-owned databases. However, all current supported read surfaces sanitize these fields. The Greenhouse UI does not receive raw model reasoning, does not attempt to parse `<thought>` tags, and no longer stores or renders visual "whispers". Event sources like `stream-token` are now strictly content-free activity/cadence signals.

---

## A note on file casing


The repo's Go/Python rule is "merged lowercase, no underscores or hyphens". The
`ui/` tree instead follows the **standard React/TypeScript convention**:
`PascalCase.tsx` for components (`GardenCanvas.tsx`), `camelCase.ts` for modules
(`garden.ts`), and a `PascalCase/` folder for a component family (`Garden/`).
This is a deliberate, tooling-idiomatic exception scoped to `ui/`. Do not
"correct" these filenames to merged-lowercase. JSON payload keys remain
`camelCase` and API paths remain `kebab-case`, matching the repo boundary rules.
```
