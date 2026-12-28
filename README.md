# 🌱 OpenTendril

**OpenTendril lets you stop approving every step an LLM takes - it works freely inside a boundary, and everything it did arrives in Git for you to review.**

The Terrarium isolation boundary gives it room to work; Git gives you the veto. Neither half is new. The combination is what makes walking away reasonable.

Most work on controlling these models addresses what they *say*: prompts, filters, evaluations. This addresses what their code *does* once you run it.

---

**Artificial Intelligence does not behave like traditional computing.**

For decades, the software industry has built deterministic systems-rigid state machines where "Tasks," "Scripts," and "Agents" blindly follow instructions and fail if a single parameter deviates. But Large Language Models are not state machines; they are probabilistic, messy, and organic, modeling the very chaotic adaptation seen in natural biology.

Trying to force an organic neural network into rigid, deterministic IT structures leads to fragile execution, context window bloat, and severe security vulnerabilities. 

**OpenTendril abandons traditional software architecture in favor of a Synthetic Biological Taxonomy.** By replicating natural evolutionary processes, we isolate unverified code execution while maintaining a deterministic Go orchestrator.

---

### The Taxonomy (Biological to IT Mapping)
To understand OpenTendril, you must understand its anatomy:

*   **Tendril**: The brand name with no specific meaning or name given to a component.
*   **The Stem**: The deterministic Go routing and lifecycle kernel. It contains and governs the Core capability authority. It is not a reasoning component.
*   **The Mycorrhizae**: The cognitive LLM side.
*   **The Branches**: Capability groups or security zones.
*   **The Sprouts**: Ephemeral execution bodies.
*   **The Terrarium**: The execution and isolation boundary.
*   **The Greenhouse (UI)**: The external observer dashboard. It sits completely outside the biological entity to observe telemetry.
*   **(Prompt Elements)**: We use **Genotypes** (personas), **Plasmids** (modular context blocks), and **Transcripts** (user tasks) to dynamically assemble instructions for the LLM.

REST, MCP, and CLI adapters are architecture surfaces translating transport only.

> 📖 **Read the full philosophy:** Explore the [GLOSSARY.md](GLOSSARY.md) and [SYNTHETIC-TAXONOMY.md](SYNTHETIC-TAXONOMY.md) to understand the concept design.
> 🛠️ **Read the architecture guide:** Check [ARCHITECTURE.md](ARCHITECTURE.md) to understand how these concepts are physically built (Go, Docker, and protocols).
> 🔌 **Review capabilities:** See [CAPABILITIES.md](CAPABILITIES.md) for the exact current capability set.

---

### What does this actually mean for developers?
In standard IT speak: **OpenTendril is a headless, local-first AI coding framework.** 

For operators, the Stem runs host-side and accepts requests through its CLI, REST, and MCP adapters.

The Stem coordinates **Sprouts** (ephemeral execution bodies) running inside **Terrariums** (isolation boundaries). Implemented Terrarium providers include Docker and gVisor (container-based), Firecracker (microVM provider), and Host (the explicit isolation escape requiring `TENDRIL_ALLOW_HOST_EXECUTION=true`). `mesh.graft` delegates a Substrate commit through a peer Stem.

---

## 🚀 Installing

**Start at [docs/GUIDE-INSTALL-QUICK.md](docs/GUIDE-INSTALL-QUICK.md).** It is
the short public installation entrypoint. These postures are not the same
thing.

| Posture | What it is | Qualified on |
|---|---|---|
| **Local / evaluation** | LOCAL / SINGLE-PRINCIPAL. The Stem runs as this account. It does not claim the governed boundary. | Linux amd64, Linux arm64, WSL2 amd64, WSL2 arm64, macOS Intel, macOS Apple Silicon |
| **Governed** | Separate Stem principal and protected `tendril`; optional restricted `tendril-mcp` for delegated clients. | Ubuntu 24.04 LTS (`noble`) and Ubuntu 26.04 LTS (`resolute`), Linux amd64, systemd, rootless Docker |
| **Remote-git** | The same protected `tendril` principal and governed Git capabilities, with no local Pollinator-hosting account and no Docker requirement. | Admitted on Ubuntu 24.04 LTS and Ubuntu 26.04 LTS, Linux amd64, systemd. Not qualified until a fresh-host record exists. |

An existing governed Ubuntu installation may be eligible for
`--governed-upgrade` outside that fresh-install matrix when the installer can
prove the current governed posture. An existing remote-git installation is
upgraded with `--governed-remote-git-upgrade` and does not take
`--pollinator-user`. Upgrade admissibility is not fresh-install
qualification, does not qualify that Ubuntu release generally, and fails
closed when the required properties cannot be established. A full governed
installation is not changed into remote-git, and remote-git is not changed
into the full governed posture. This release supports remote-git. Production
installation uses the pinned release below with `--governed-remote-git` or
`--governed-remote-git-upgrade`. The installer refuses a release whose tendril
binary does not enforce remote-git execution denial.
Fresh `--governed` admits Ubuntu 24.04 LTS, apt suite `noble`, and Ubuntu
26.04 LTS, apt suite `resolute`. Ubuntu 24.04 LTS is the qualified release.
Ubuntu 26.04 LTS is not qualified until a fresh 26.04 host record includes
installation and one bounded Seed. Hermetic installer tests do not supply
that record.

WSL and macOS are not governed. Neither path requires cloning this repository,
installing Go, or installing GNU Make.

### Local / evaluation

```bash
curl -fsSL \
  https://github.com/opentendril/opentendril/releases/latest/download/install.sh \
  | sh
```

Then `tendril hardiness` and `tendril init`. First session:
[docs/GUIDE-QUICKSTART.md](docs/GUIDE-QUICKSTART.md).

### Governed

Download `install.sh` and `checksums.txt` from the governed release below,
verify the installer, read it, then run it with `--governed`. Do not pipe the
installer into `sudo sh`. The full sequence is in
[docs/GUIDE-INSTALL-QUICK.md](docs/GUIDE-INSTALL-QUICK.md):

```bash
RELEASE=v0.5.11
curl -fsSL -o install.sh \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/install.sh"
curl -fsSL -o checksums.txt \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/checksums.txt"
grep 'install.sh$' checksums.txt | sha256sum -c
# read install.sh, then:
sudo sh install.sh \
  --governed \
  --pollinator-user <ordinary-user> \
  --version "${RELEASE}"
```

### Hardened / manual reference

**[docs/GUIDE-INSTALL.md](docs/GUIDE-INSTALL.md)** is the source of truth for
the P1-P5 invariants, the detailed/manual procedure, rationale, variations,
and troubleshooting. The first-party installer is the automated realization of
that normal path. Compiling from source is an advanced/developer variation
documented there.

How you read the installation depends on the posture.

**Local / evaluation.** The local account runs the Stem, so it can run the
report:

```bash
tendril hardiness
```

**Governed.** Hardiness is a control-plane operation. Run it as the Stem
principal:

```bash
sudo -u tendril -i tendril hardiness
```

It reports rather than gates. A weak finding may describe a configuration you
chose knowingly - running the Stem as your own user on a laptop is legitimate,
and the report says so plainly instead of pretending otherwise.

Once the provider and Substrate are configured, the ordinary governed first
session uses the installed Greenhouse. It requires Botanist authority, not a
Pollinator credential, access token, DelegationGrant, raw REST orchestration,
or MCP. See the ordered
[Greenhouse first-use path](docs/GUIDE-QUICKSTART.md#first-governed-work-through-greenhouse).

---

## 🏗️ Architecture

```text
 external clients
    │
    ▼
 CLI / REST / MCP adapter (e.g. tendril serve, tendril-mcp, tendril mcp)
    │
    ▼
 Stem / Core authority
    ├─► Roots ───────► Mycorrhizae (cognitive LLM side)
    └─► Terrarium ───► Sprout ───► Substrate
                                       │
                                       ▼
                              Git-Reviewable Fruit
```

Successful reviewable Sprout work becomes Git-reviewable Fruit. A local RunSprout can internally merge a Terrarium commit back into its source branch, and remote execution may publish its commit, but this internal merge-back or publication is NOT Botanist acceptance. `git.commit`, `git.push`, `git.pr`, and `git.pr.update` are distinct governed capabilities. `git.pr` opens a pull request; `git.pr.update` separately edits explicitly supplied metadata or Draft/Ready state on an existing pull request. Neither merges; there is no governed `git.merge`. Final review acceptance and merge remain the Botanist's decision.

The Botanist's current Fruit review inventory is available locally with:

```bash
tendril fruit list
tendril fruit list --json
```

The view starts from durable execution provenance and composes deterministic
review evidence in Stem Core. It reports `outstanding`, `unknown`,
`closed-unmerged`, and `merged` Fruit plus review-pressure counts. The private
Botanist route `GET /v1/fruit` returns the same Core model. Inventory is
observational only: it does not accept, merge, delete, block, or otherwise
mutate Fruit. Public Pollinator REST and MCP surfaces do not expose it.

---

## 🔌 Client Integrations

OpenTendril acts as a headless backend. You can connect it to your favorite developer tools using either the **Model Context Protocol (MCP)** or its **OpenAI-Compatible API**.

### 1. Claude Code, Claude Desktop & Cursor (via MCP)

A governed installation and a single-user installation use different MCP
executables. They are not interchangeable.

**Governed installation (the hardened path).** The Pollinator-hosting account
runs `tendril-mcp`, the restricted bridge. It authenticates to a separately
owned Stem and cannot construct a Stem. Do not put the full `tendril`
executable on that account's PATH, and do not launch `tendril mcp` from it.
See [docs/GUIDE-INSTALL.md](docs/GUIDE-INSTALL.md) Stage 8.

Configure a named connection independently of the MCP host configuration:

```bash
tendril-mcp connection set local --endpoint http://127.0.0.1:18881 --credential codex
tendril-mcp connection use local
```

The credential file is the Pollinator-owned
`~/.config/tendril/pollinators/codex` with mode `0600`.

For a Pollinator on a different machine, configure a remote HTTPS connection to
the Stem. The Pollinator verifies the Stem certificate before presenting its
durable root for token minting; governed requests then use a short-lived access
token. Plain HTTP is limited to literal loopback with the local Unix-owner
separation check. See
[docs/GUIDE-POLLINATOR-INTEGRATION.md](docs/GUIDE-POLLINATOR-INTEGRATION.md)
for the TLS and named `trustAnchor` profile.

**Claude Code (CLI):**
```bash
claude mcp add opentendril -- tendril-mcp
```

**Claude Desktop / Cursor** - edit your MCP configuration file:
- **Claude Desktop (Mac):** `~/Library/Application Support/Claude/claude_desktop_config.json`
- **Claude Desktop (Linux):** `~/.config/Claude/claude_desktop_config.json`

```json
{
  "mcpServers": {
    "opentendril": {
      "command": "tendril-mcp",
      "args": ["--connection", "local"]
    }
  }
}
```

**Single-user installation.** `tendril mcp` is the in-process / same-principal
stdio surface. It may forward to another-user Stem when a credential is
configured, or operate locally. That command belongs to the full Stem
executable. See [docs/GUIDE-QUICKSTART.md](docs/GUIDE-QUICKSTART.md).

```bash
claude mcp add opentendril -- tendril mcp
```

```json
{
  "mcpServers": {
    "opentendril": {
      "command": "tendril",
      "args": ["mcp"]
    }
  }
}
```

Once connected, the client can drive the Stem's governed capabilities directly.
On local/canonical interfaces, governed commands declared by
`core.CapabilityNames()` are projected across CLI, REST, and MCP and mechanically
parity-checked. The remote HTTPS listener is a narrower Pollinator-only
projection: its public MCP exposes only delegated Core capabilities plus
`sproutWatch`. MCP publishes
lower-camelCase transport identifiers (`gitStatus`) that map one-to-one back
to those canonical names (`git.status`).

Explicitly, views (such as `sprout.watch`) and control-plane operations are distinct
and are not part of governed command parity.

See [CAPABILITIES.md](CAPABILITIES.md) for the exact current capability set.

### 2. Aider & CodexCLI (via OpenAI API)
Command-line coding assistants can use Tendril as their backend LLM provider, benefiting from its provider routing.

Make sure `tendril serve` is running, then launch Aider:
```bash
aider --openai-api-base http://127.0.0.1:18881/v1 --model openai/tendril
```

### 3. The Greenhouse (Command Center UI)

The **Greenhouse** is the optional browser-facing garden for observing Stem
work. It is separate from the Stem. On a governed installation, start the
installed Greenhouse with administrator authority and obtain its fixed local
address:

```bash
sudo /usr/local/sbin/opentendril-greenhouse start
sudo /usr/local/sbin/opentendril-greenhouse address
```

The address is `http://127.0.0.1:4173`. For a generated or persisted Botanist
key, an administrator deliberately displays the protected value for the
Botanist to copy into onboarding:

```bash
sudo -u tendril -H cat /home/tendril/.tendril/api-key
```

If `BOTANIST_KEY` was explicitly configured, hand off that configured value
instead. Greenhouse requires and validates the non-empty Botanist key; it is
not a Pollinator credential. See the
[first-use walkthrough](docs/GUIDE-QUICKSTART.md#first-governed-work-through-greenhouse)
for provider and Substrate setup, lifecycle details, task entry, and Fruit
review.

The repository Compose path is for development/reference use only:

```bash
docker compose --profile ui up -d
```

With a governed Stem and Greenhouse already installed, this checkout can
build and run its own Greenhouse beside that release:

```bash
sudo make dev-deploy
sudo make dev-rollback
```

`make dev-deploy` builds the Stem, the MCP client, and
`opentendril-greenhouse:dev` from one clean revision through the shared
Greenhouse lifecycle. It does not retag the verified release image.
`make dev-rollback` returns the preserved release container.

For UI development, run the Vite dev server instead:

```bash
cd ui
npm install
STEM_TARGET=http://127.0.0.1:18881 npm run dev   # http://localhost:5173
```

Onboarding stores the browser's configured connection, including the key, in
`localStorage`. The browser sends REST requests with the bearer header and uses
the existing authenticated query for WebSocket. The key is not mounted into
the Greenhouse container or injected through Docker environment. See
[`ui/README.md`](ui/README.md) for the component tree and observation flow, and
[docs/GREENHOUSE.md](docs/GREENHOUSE.md) for the current workbench and
REST/WebSocket contract.

---


## 🛠️ Development Commands

```bash
make install          # Build + install tendril binary to ~/.local/bin
make test-stem        # Run Go unit tests
make test-all         # Run all tests

cd ui && npm install  # Install Greenhouse UI deps
npm run dev           # Run the UI dev server (proxies to the Stem)
npm run build         # Type-check + build the static UI bundle to ui/dist/
```

---

## License

OpenTendril is licensed under the [Apache License, Version 2.0](LICENSE)
(`Copyright (c) 2026 Drew Wolrige`). See [NOTICE](NOTICE) and
[THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt) (plus
[ui/THIRD-PARTY-NOTICES.txt](ui/THIRD-PARTY-NOTICES.txt) and
[ui/CORRESPONDING-SOURCE.txt](ui/CORRESPONDING-SOURCE.txt) for Greenhouse) for
third-party attribution and source-availability notices.

Previously published releases (`v0.1.0` through `v0.5.11`) remain available
under their original MIT License terms. See
[docs/development-process/licensing-transition.md](docs/development-process/licensing-transition.md)
for transition details.
