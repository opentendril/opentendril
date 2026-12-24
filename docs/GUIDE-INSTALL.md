# Installing OpenTendril

This guide installs the most hardened configuration OpenTendril supports: the
Stem running as its own operating-system principal, holding credentials no
Pollinator can read, on a Linux Terroir.

**It is one worked example, not the definition of a correct installation.** What
makes an installation sound is a set of properties - the *invariants* below - and
several of the choices made here could be made differently without weakening any
of them. Where that is true, the step says so, and the [Variations](#variations)
section shows what changes.

Whether your installation actually holds those properties is not a matter of
having followed the steps. It is measurable. On a single-principal install the
local account runs:

```bash
tendril hardiness
```

On this guide's governed posture, run it as the Stem:

```bash
sudo -u tendril -i tendril hardiness
```

**That command reports; it does not gate.** It tells you what is true about this
Terroir and stops there. A weak finding may describe something you chose
knowingly - running the Stem as yourself on a laptop is a legitimate
configuration, not a failed installation. Hardening is opt-out here, so the
report informs your judgement rather than substituting for it. Its exit status is
always zero.

The first-party installer is the current automated realization of this guide's
normal path. The short public entrypoint is
[GUIDE-INSTALL-QUICK.md](./GUIDE-INSTALL-QUICK.md). This document remains the
source of truth for the invariants below, the detailed/manual procedure,
rationale, variations, and troubleshooting.

---

## The invariants

Five properties decide whether delegation is *enforced* by the operating system
or merely *recorded*. Every step below names the one it serves.

| | Invariant | Why it decides the boundary |
|---|---|---|
| **P1** | The Stem's control plane belongs to a principal distinct from every account that hosts Pollinators | If a caller owns the control plane it can rewrite `grants.yaml` and ignore the binary entirely |
| **P2** | No Pollinator-hosting account can *become* that principal | Escalation makes ownership cosmetic - a caller that can `sudo` to the Stem simply is the Stem |
| **P3** | No Pollinator-hosting account can read the Stem's credential material | A caller that can read a credential uses it directly, without asking the Stem and without appearing in the audit lane |
| **P4** | A caller proves its Pollen with an issued credential rather than declaring one | A declared identity constrains only callers who choose to be honest |
| **P5** | No Pollinator-hosting account can write the binary the Stem executes, or anything on its resolution path | Credential ownership is worthless if the binary enforcing it can be replaced before the next start |

Anything else this guide recommends is **preference**, and is labelled as such.

---

## The design space

These axes can be set differently without moving any invariant. This guide
instantiates the value in bold; [Variations](#variations) covers the rest.

| Axis | Options | Constrained by |
|---|---|---|
| Binary provenance | **verified precompiled release** / compiled from source / package manager | - |
| Build principal | **none - the release is obtained, not compiled** / a separate build account / the Stem's own account | - |
| Binary location | **the Stem's own home** / a system location | P5 only |
| Lifecycle | **system service** / user service / foreground | - |
| State directory | **a conventional home** / a service state directory | - |
| Container access | **rootless daemon** / Firecracker / rootful daemon | **P2 - genuinely constrained** |

Container access is the one axis that can destroy an invariant on its own.
Membership of a container-daemon group with a **rootful** daemon is
root-equivalent: a member can bind-mount the whole filesystem and read or write
anything as root, whatever file ownership says. That defeats P1, P2 and P3
together, so a rootful daemon is not a supported variation.

Remote-git is an installed posture of this same boundary. It keeps P1 through
P5 for the protected `tendril` principal: the principal is distinct from every
Pollinator, no local Pollinator-hosting account is created, that absence means
no local account can read the Stem credentials or write the Stem binary, and
a remote Pollinator still proves its Pollen with an issued credential. The
posture omits the container daemon and the local Pollinator account. It does
not weaken the full governed installation, and the installer refuses to change
one posture into the other.

Production installation of this posture uses the pinned release in this guide.
That release supports remote-git. The installer verifies the release and
refuses it when the tendril binary does not enforce remote-git execution
denial. Staged qualification uses a candidate binary built from one exact
source commit and checks that binary's checksum before the run. It is not a
production installation, it does not relax published-release checks, and it
does not substitute an older binary for the implementation being qualified.

---

## Before you start: separate process state from the Substrate registry

This is the single fact that most often produces an installation that looks right
and is not.

`tendril serve`, `tendril pollinator`, `tendril hardiness` and the Model Context
Protocol surface use their Stem process state under `./.tendril` - relative to
the **current directory of the process**. The environment file is read the same
way: `./.env` and nothing else. This process state is distinct from the ordinary
Substrate registry, which is account-global at `~/.tendril/substrates.yaml`.
This is Stem process configuration; it is not ambient environment passed to
normal Terraria.

Two consequences to hold on to:

* Every command marked *as tendril* below must be run from `/home/tendril`. Run
  `tendril pollinator issue` from somewhere else and it writes a credential store
  the running Stem will never read - and nothing will tell you.
* **The Stem's working directory must not be a repository checkout.** A checkout
  has its own `.tendril/` holding tracked genome, genotypes and sequences;
  pointing the control plane there would drop the bearer key, the credential
  store and `grants.yaml` into version control, beside files a Sprout can edit.

Three paths resolve against **home** rather than the working directory. Because
this guide sets them all to `/home/tendril`, they coincide:

| Path | Holds |
|---|---|
| `/home/tendril/.tendril/substrates/<name>` | the Stem's own clone (managed base) of each Substrate |
| `/home/tendril/.tendril/run-workspaces/` | run-scoped managed Sprout worktrees |
| `/home/tendril/.tendril/workspaces/` | delegated per-Pollen workspaces |

---

## The two-working-copy model

A separate principal cannot read your home directory, so it cannot work in your
clone. It gets its own, and **the remote is the only thing the two share**.

```text
   your account                              the Stem (tendril)
   ~/…/opentendril                           ~/.tendril/substrates/opentendril (managed base)
   you edit here                                        │
             │                                          ├── run workspace A → Fruit A
             │                                          ├── run workspace B → Fruit B
             │  push / fetch                            │  publish managed Fruit
             └──────────────►  remote  ◄────────────────┘
                        source of truth
```

* **A managed Sprout makes a change** → it uses the Tendril-owned managed base as Git backing state, executes writable work in an independent `~/.tendril/run-workspaces/` worktree, and produces managed Fruit on a `sprout/task-<stepID>` branch.
* **A managed Seed grows a goal** → each writing iteration runs in a Tendril-owned RunWorkspace, and successful iteration state is accumulated in a local `tendril/seed-*` checkpoint. The checkpoint is internal convergence state, not remote Fruit. Under the secure-default GitHub App/API posture, only the converged result is published once; the GitHub-created branch and commit OID are the Fruit identity. If publication fails, local Seed work is preserved and no Fruit branch or commit is reported.
* **A Pollinator invokes delegated Git capabilities** → workspace operations such as `git.commit`, `git.push`, and `git.pr` run in a per-Pollen delegated workspace under `~/.tendril/workspaces/`; they are NOT managed Sprout RunWorkspaces. `git.pr.update` is separately grantable and uses only its configured Substrate URL and credential to update an exact existing pull request, without a workspace or ref mutation.
* **You make a change** → you work in your own clone and push to the remote. The Stem picks it up on its next run: the managed base is fetched and hard-reset to the target branch.

> [!WARNING]
> **Never hand-edit the Stem's clone.** It is Tendril-owned backing state and may
> be refreshed/reset. That reset applies to the backing checkout and does not
> discard active RunWorkspace state. Your clone is the one you edit.

> [!IMPORTANT]
> **Multiple managed runs may execute concurrently against the same Substrate.**
> - The managed clone is the persistent Tendril-owned base.
> - Each writable managed run gets an independent RunWorkspace.
> - Multiple managed runs may be in execution against the same managed Substrate without sharing a working tree.
> - The shared base is used only for backing Git state and short metadata operations.
> - Each managed run that produces committed reviewable Fruit retains/publishes its own `sprout/task-<stepID>` Fruit.
> - The Botanist reviews each Fruit separately.

### Inspecting and reconciling RunWorkspaces

The local Botanist CLI can inspect durable managed RunWorkspace allocations:

```sh
tendril workspace list
tendril workspace inspect --run-id <allocationRunID>
tendril workspace reconcile --run-id <allocationRunID>
tendril workspace abandon --run-id <allocationRunID> --confirm
```

Allocation RunIDs identify the workspace allocation and are distinct from the
Sprout history RunID. After execution and Fruit settlement, and immediately
before workspace teardown, the Stem records an execution-complete checkpoint
on that allocation. The checkpoint is not the Sprout's final outcome. Startup
reconciliation and `reconcile` remove a workspace automatically only when that
checkpoint matches the allocation and live ownership, containment, linked
worktree, base, and cleanliness evidence are positive. History that is still
running, missing, or unavailable does not block that recovery. A missing,
incomplete, or mismatched checkpoint does. A committed Fruit branch is
preserved when its workspace is removed. `abandon` requires explicit
confirmation and removes that allocation's workspace even when it contains
local changes; a branch with committed Fruit remains available for review.
Missing or contradictory identity, ownership, filesystem, or Git identity
evidence prevents either operation. Confirmed `abandon` does not infer a
missing history relation, but lets the Botanist discard the exact workspace
when its allocation and physical ownership evidence are still valid;
contradictory history prevents it.

These commands are local Botanist controls, not Pollinator capabilities or
REST/MCP routes. The existing Pollen/Substrate `inspect` and confirmed
`abandon` commands continue to operate on delegated workspaces.

The boundary and the workflow are the same mechanism here - nothing needs to be
shared between the accounts, because everything already travels through the
remote.

---

# The procedure

Commands marked **[root]** need `sudo`; the rest run as the named user. **Do the
stages in order** - container access comes first, because a user in a
root-equivalent group makes every later stage cosmetic.

Prerequisites for the normal path:
- A Terrarium provider. This guide instantiates rootless Docker Engine in Stage 2.
- Git, where the Stem clones and manages Substrates.
- An LLM - local [Ollama](https://ollama.com) by default, or a cloud provider key.
- Access to the target GitHub repository. An empty repository is supported for
  the managed GitHub App/API path through `tendril git bootstrap`; other
  postures still require an existing Git base.
- Authority necessary to create and install the GitHub App used by the secure-default path.
- Access to GitHub's web UI from a browser, which may be on a different trusted administrative machine from the headless Stem host.

The normal path obtains a **verified precompiled OpenTendril release**. It does
not clone this repository, does not install Go, and does not install GNU Make.
Those belong only to the [source-build variation](#compile-from-source).

A governed installation that connects an MCP-speaking Pollinator uses two
executables. They are not interchangeable.

| Executable | Role |
|---|---|
| **`tendril`** | The full Stem/operator executable. It may construct and run a Stem. It is owned by the Stem principal and is not on any Pollinator-hosting account's PATH. |
| **`tendril-mcp`** | The restricted MCP client/bridge. The ordinary Pollinator-hosting account may run it. It holds that Pollinator's durable root, mints and caches short-lived access tokens derived from it, holds no Botanist or Stem credential or authority, cannot construct a Stem, authenticates to the separately owned governed Stem, and receives only authority derived from that Stem. |

Stage 3 places `tendril` under the Stem principal. Stage 8 installs `tendril-mcp`
for the ordinary account.

### First-party installer

The published `install.sh` from the current OpenTendril release is
the automated realization of this procedure's host-bootstrap steps.

- **Local / evaluation** installs the full `tendril` executable for this
  account. That posture is LOCAL / SINGLE-PRINCIPAL. It does not claim the
  governed boundary. Qualified on Linux amd64, Linux arm64, WSL2 amd64, WSL2
  arm64, macOS Intel, and macOS Apple Silicon.
- **Governed** fresh installation admits Ubuntu 24.04 LTS and Ubuntu 26.04 LTS,
  Linux amd64, systemd, and rootless Docker. The apt suite is `noble` for
  24.04 and `resolute` for 26.04. Ubuntu 24.04 LTS is the qualified release.
  Ubuntu 26.04 LTS is not qualified until a fresh-host record exists.
  It creates the Stem principal, establishes rootless Docker,
  places protected `tendril` and Pollinator-only `tendril-mcp`, installs the
  system unit without starting it, and applies the Stage 9 administrative
  posture. It does not run `tendril init` and does not start the Stem. WSL and
  macOS are not governed. `--governed-upgrade` is a separate contract: an
  existing governed Ubuntu host may be upgraded outside that fresh-install
  matrix only after a read-only proof of the current governed posture. Upgrade
  admissibility is not fresh-install qualification.

Pin the governed installer to the release declared in
[GUIDE-INSTALL-QUICK.md](./GUIDE-INSTALL-QUICK.md), download `install.sh` and
`checksums.txt`, verify `install.sh` against that checksum file, then invoke it
with `--governed`. Do not pipe it into `sudo sh`.

Governed installs and upgrades also verify and install the root-controlled
`/usr/local/sbin/tendril` administrative entrypoint. After configuration and
service start, use `sudo tendril upgrade` for a confirmed stable-release
upgrade. The entrypoint proves the recorded `remote-git` or `full` posture and
effective service identity, discovers a newer stable release, and invokes the
existing pinned installer procedure. It does not upgrade a local,
single-principal installation.

The stages below remain the detailed/manual reference for the same boundary,
including configuration, Git connection, Pollinator credentials, and service
start.

---

## Stage 1 - Create the Stem's principal

> **Serves P1.** Axis: state directory (*free*) - this guide instantiates a
> conventional home at `/home/tendril`.

```bash
# [root] an ordinary user, not a system user: rootless containers need a real
#        user session, and a UID below 1000 complicates that for no benefit.
adduser --disabled-password --gecos "OpenTendril Stem" tendril

# [root] rootless containers need a subordinate id range
grep -E "^tendril:" /etc/subuid /etc/subgid   # must print two lines

# [root] the daemon and the service must survive logout
loginctl enable-linger tendril
```

If the `grep` printed nothing, add the ranges before continuing - rootless Docker
cannot start without them:

```bash
# [root]
usermod --add-subuids 165536-231071 --add-subgids 165536-231071 tendril
```

**Check:** `id tendril` resolves and both subordinate ranges print.

---

## Stage 2 - Rootless containers for that principal

> **Serves P2.** Axis: container access - **constrained**. A rootful daemon is
> not a supported alternative; Firecracker is (see Variations).

A rootless daemon runs as an ordinary user, so a container cannot become root on
the host. This is what stops container access from being an escalation path.

On Ubuntu 24.04 LTS and Ubuntu 26.04 LTS this stage needs **Docker Engine** from
https://download.docker.com/linux/ubuntu: `docker-ce`, `docker-ce-cli`,
`containerd.io`, and `docker-ce-rootless-extras`. The apt suite is `noble` on
24.04 and `resolute` on 26.04. Do not install `noble` packages on 26.04, or
`resolute` packages on 24.04. Ubuntu 26.04 LTS is not qualified until a
fresh-host record exists. `docker-ce-rootless-extras`
is the package that provides `dockerd-rootless-setuptool.sh`.

> [!CAUTION]
> **Do not `apt-get install docker.io`.** Ubuntu's `docker.io` package is not
> the governed path: it does not ship `dockerd-rootless-setuptool.sh`, and it
> starts a rootful daemon. If `docker.io` is already installed, remove it
> before adding Docker's repository - the two stacks conflict.

```bash
# [root] Ubuntu 24.04 LTS - Docker Engine. docker-ce-rootless-extras provides
#        dockerd-rootless-setuptool.sh. This block uses Suites: noble.
#        On Ubuntu 26.04 LTS set Suites to resolute instead.
apt-get remove -y docker.io
apt-get update && apt-get install -y ca-certificates curl
install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
chmod a+r /etc/apt/keyrings/docker.asc
tee /etc/apt/sources.list.d/docker.sources <<EOF
Types: deb
URIs: https://download.docker.com/linux/ubuntu
Suites: noble
Components: stable
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/docker.asc
EOF
apt-get update
apt-get install -y docker-ce docker-ce-cli containerd.io docker-ce-rootless-extras
```

```bash
# [root] rootless prerequisites
apt-get update && apt-get install -y uidmap slirp4netns dbus-user-session
```

If `command -v dockerd-rootless-setuptool.sh` prints nothing, the wrong Docker
package is installed. Ubuntu `docker.io` does not provide the script. Docker
Engine's `docker-ce-rootless-extras` from
https://download.docker.com/linux/ubuntu does.

The `docker-ce` package starts a rootful `docker.service`. If that unit is
present - from this install or from leftover `docker.io` - disable it before
the setuptool:

```bash
# [root] rootful docker.service must be off before the setuptool
systemctl disable --now docker.service docker.socket
```

```bash
# [root] install and start the Stem's own daemon
sudo -u tendril -H XDG_RUNTIME_DIR=/run/user/$(id -u tendril) \
  dockerd-rootless-setuptool.sh install
sudo -u tendril -H XDG_RUNTIME_DIR=/run/user/$(id -u tendril) \
  systemctl --user enable --now docker
```

**Check:**

```bash
sudo -u tendril -H DOCKER_HOST=unix:///run/user/$(id -u tendril)/docker.sock \
  docker info --format '{{.SecurityOptions}}'
```

Output must contain `rootless`.

### What rootless costs

All three container limits Tendril sets are enforced under rootless:

| Limit | Requested | Applied |
|---|---|---|
| `--cpus 1.0` | 1 core | `cpu.max: 100000 100000` |
| `--memory 2048m` | 2 GiB | `memory.max: 2147483648` |
| `--pids-limit 512` | 512 | `pids.max: 512` |

The daemon warns that `io.max` is unsupported. That is block-IO throttling, which
Tendril never requests - there is no `--device-read-bps` or `--blkio-weight`
anywhere in the codebase, so nothing it relies on is silently dropped. The
consequence to know: there is no disk-throughput bound on a Sprout. Where that
matters, the Firecracker provider bounds it by construction and needs only
`/dev/kvm`, whose group is not root-equivalent.

The rootless daemon has its own image store and starts empty; Tendril rebuilds
Sprout images on demand, so this costs a slow first run rather than any work.

---

## Stage 3 - Obtain and place the binary

> **Serves P5.** Axes: binary provenance, build principal and binary location
> (*all free*) - this guide instantiates *a verified precompiled OpenTendril
> release, installed into the Stem's own home*.

What P5 requires is only that no Pollinator-hosting account can write the binary
or any directory on the path used to reach it. A binary owned by `tendril` inside
a home that other accounts cannot traverse satisfies that; so does a root-owned
binary in a system location. Neither is more secure than the other, and the
choice is logistics - see Variations.

The current OpenTendril release is pinned once as `RELEASE` in the commands
below. Each platform archive contains two independent executables, `tendril`
and `tendril-mcp`, and nothing else. This worked path is Linux amd64. The same
release also publishes
`opentendril-linux-arm64.tar.gz`, `opentendril-darwin-amd64.tar.gz`, and
`opentendril-darwin-arm64.tar.gz`. Substitute the matching archive name; the
checksum file and verification step are the same.

If you used the first-party installer in governed mode, this stage is already
done. The commands below are the manual procedure.

Obtain the archive and `checksums.txt` from the same release. Verify the
selected archive **before** extracting or installing it. Then install **only**
`tendril` into the Stem principal's executable path. Do not place the full
`tendril` executable on a Pollinator-hosting account's PATH. Stage 8 installs
the restricted `tendril-mcp` client for that account.

```bash
# [root] Linux amd64. Verify the archive before extracting or installing it.
# The subshell exits on checksum failure, so extract/install do not run.
RELEASE=v0.5.10
ARCHIVE=opentendril-linux-amd64.tar.gz
WORKDIR=$(mktemp -d)
(
  set -euo pipefail
  cd "$WORKDIR"
  curl -fsSL -o "$ARCHIVE" \
    "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/${ARCHIVE}"
  curl -fsSL -o checksums.txt \
    "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/checksums.txt"
  grep "${ARCHIVE}$" checksums.txt | sha256sum -c || exit 1
  tar -xzf "$ARCHIVE" tendril
  # 0750 and not 0755: no account other than the Stem should run this binary,
  # so no account other than the Stem is given the ability.
  install -d -o tendril -g tendril -m 750 /home/tendril/.local/bin
  install -o tendril -g tendril -m 750 tendril /home/tendril/.local/bin/tendril
)
rm -rf "$WORKDIR"
```

Do not copy this binary onto a Pollinator-hosting account's PATH, and do not run
`make install` for that account. That target is the single-user full-binary
install. The ordinary account installs `tendril-mcp` in Stage 8.

```bash
# [root] the home itself must not be traversable by other accounts
chmod 750 /home/tendril
```

**Check**, as the Stem:

```bash
sudo -u tendril -i tendril hardiness
```

Among the findings you should see the executable-integrity line reporting that
nothing on the resolution chain is writable by others.

To replace these executables later, follow [Upgrade](#upgrade). Do not rerun
this stage as a way of reinitializing the Stem.

---

## Stage 4 - Create the control plane

> **Serves P1 and P3.** The directory location within the home is *preference*;
> what matters is that it belongs to the Stem and no caller can read its
> contents.

An LLM is required before `tendril init`. Local [Ollama](https://ollama.com)
is the worked default. A clean machine does not include it.

**If using local Ollama**, install it from the
[public Linux instructions](https://docs.ollama.com/linux) before switching
to the Stem account. **If using a cloud provider**, do not install Ollama
and do not pull a model; have a supported credential ready for the wizard.

```bash
# [root] local Ollama only
curl -fsSL https://ollama.com/install.sh | sh
```

Everything from here runs **as `tendril`, from `/home/tendril`**.

```bash
# [root]
sudo -u tendril -i
```

```bash
# as tendril
pwd                                     # must print /home/tendril
install -d -m 700 /home/tendril/.tendril
export DOCKER_HOST=unix:///run/user/$(id -u)/docker.sock
```

Both LLM paths create the environment file **before** running the wizard.
`tendril init` writes to `~/.tendril/.env` when no `./.env` exists, and the
Stem reads `./.env` - so an empty file here is what makes the wizard write
where the Stem will look:

```bash
# as tendril, in /home/tendril - both LLM paths
touch /home/tendril/.env
chmod 600 /home/tendril/.env
```

**If using local Ollama**, pull the default model. Skip this command on the
cloud-provider path.

```bash
# as tendril - local Ollama only
ollama pull llama3.2
```

Then run the wizard:

```bash
# as tendril, in /home/tendril
tendril init
```

The wizard is Ollama-first: it detects a running local instance - including one
with no models pulled yet - and defaults to fully local inference. Decline and
it walks you through a cloud provider and its key.

**Check:** `grep DEFAULT_LLM_PROVIDER /home/tendril/.env` prints your choice.

---

## Stage 5 - Install the credential and configure the connection

> **Serves P3.** The Substrate's `checkout` mode is *constrained by P1* -
> `mode: path` cannot work once the Stem cannot read your home.

Create the GitHub App and download its private key **before** this step.
That procedure is [GUIDE-GIT-CONNECTION.md Path B](./GUIDE-GIT-CONNECTION.md#path-b--github-app).
This stage does not create the App. You must already have the `.pem` file and the
App ID from your browser session.

Because that browser session may be on a different administrative machine, you
must transfer the private key to this headless installation host. **Do not copy
or stage the key through the Pollinator-hosting account** (for example, by using
`scp` into your own home directory or opening a temporary file with your own
user), as doing so exposes the credential to that account.

Use a **fresh** private key for that App. Never carry forward one that has lived
in an account hosting Pollinators: changing a file's owner does not change who
has already copied it.

To keep the credential exclusive to the Stem, write it directly into the
control plane using a privileged command. Paste the private key from your
browser session into this interactive prompt (press `Enter`, then `Ctrl+D` when done):

```bash
# [root] Write the key directly as the Stem principal.
# umask 077 ensures the resulting file is mode 0600.
sudo -u tendril sh -c 'umask 077 && cat > /home/tendril/.tendril/app.pem'
```

*(If you must use a transfer mechanism like `scp`, it must be executed through a
trusted administrative context, such as connecting directly as `root`, that
does not expose the PEM to the Pollinator-hosting account. A shared location
like `/tmp` is not neutral with respect to Unix file ownership.)*

**Check:** `sudo -u tendril test -r /home/tendril/.tendril/app.pem && echo ok`
prints `ok`, while `cat /home/tendril/.tendril/app.pem` as your own account is
denied.

Then write the connection. Set `APP_ID` and `REPO` to
the real App ID and `owner/repo` from Path B before running the command. The
shell substitutions refuse to run while either is unset, so the example
identity cannot be executed by accident:

```bash
# as tendril, in /home/tendril
: "${APP_ID:?set APP_ID to the GitHub App ID from Path B}"
: "${REPO:?set REPO to owner/repo the App is installed on}"
tendril substrate add myrepo \
  --repo "$REPO" \
  --posture app \
  --app-id "$APP_ID" \
  --key /home/tendril/.tendril/app.pem
```

`--checkout managed` is the default and the only mode that works under a separate
principal: the Stem cannot read your clone, so `mode: path` pointing at it will
fail. Managed mode gives the Stem its own clone under its own home.

This writes the canonical account-global registry at
`/home/tendril/.tendril/substrates.yaml` without creating delegation authority.
Use `tendril substrate list`, `tendril substrate get myrepo`, and
`tendril substrate verify myrepo` for ordinary inspection and verification.
`tendril git setup` remains an existing compatibility/advanced connection setup
surface: omitted `--dir` uses the canonical registry, while an explicit `--dir`
is a deliberate alternate. It configures a connection only; no setup operation
implicitly grants Pollinator authority. No grant means every delegated
invocation is denied, which is the secure default.

The Botanist's normal first-use path uses the installed Greenhouse with
Botanist authority. It does not require a Pollinator credential, access token,
or DelegationGrant. The grant procedure below is for a separate delegated
Pollinator and is not part of Greenhouse first use.

### Optional delegated Pollinator grant

Create a Pollinator grant through the control-plane command; do not edit
`.tendril/grants.yaml` by hand for delegated integration setup. Name every
operation class explicitly; there is no hidden or wildcard authority:

```bash
tendril delegation create \
  --pollen claude \
  --substrate myrepo \
  --operation git.status \
  --operation git.branch.list \
  --operation git.branch \
  --operation git.commit \
  --operation git.push \
  --operation git.pr \
  --operation seed.grow \
  --operation phytomer.continue \
  --operation sprout.watch
```

```text
pollen: claude
  substrates: [myrepo]
  operationClasses: [git.status, git.branch.list, git.branch, git.commit, git.push, git.pr, seed.grow, phytomer.continue, sprout.watch]
```

Inspect it through the same control-plane projection:

```bash
tendril delegation grants --pollen claude
```

`seed.grow` is the bounded task hand-off. `phytomer.continue` accepts additional
intent for the active owned Phytomer. `sprout.watch` is the read side: it lets
this Pollen observe the Phytomer the Stem created for that Seed - REST
`GET /v1/phytomers/{sessionId}/watch` and MCP `sproutWatch` - and also the
stored run records, persisted events, and live stream - and nothing anyone else
dispatched. Each grant is independent. `sprout.grow` is not part of this
first-use grant.

Revoke the same way if you need to take an operation back:

```bash
tendril delegation revoke \
  --pollen claude \
  --substrate myrepo \
  --operation seed.grow
```

To remove the connection later, use the dependency-safe Botanist operation:

```bash
tendril substrate remove myrepo
```

Live delegation references block removal. Narrow or revoke those grants
separately, then retry; removal never rewrites grants or deletes secrets,
workspaces, Fruit, or Git state.

**Check:** `tendril substrate verify myrepo`
reports the connection ready only after authenticating to the configured
repository and confirming it has a usable Git base: the required branch
resolves to a commit. The check does not clone, create a checkout, commit,
branch, push, or open a pull request. A wrong App ID, unusable private key,
missing installation, inaccessible repository, missing configured branch, or
empty repository fails the check. For an empty managed GitHub App/API
repository, run the supported Botanist-only bootstrap command, review its
confirmation summary, and then rerun verification:

```bash
tendril git bootstrap --substrate myrepo
tendril substrate verify myrepo
```

Bootstrap creates exactly one empty-tree root commit on the resolved target
branch. It does not create a README, licence, `.gitignore`, project files, or
Fruit, and it never overwrites an existing ref. PAT, local/path, ephemeral, or
otherwise unsupported postures must be initialized through their own Git
workflow instead.

For managed Substrates using `commit: api` (the App posture default), the check
additionally confirms that the GitHub App installation has the repository
**Contents: Read and write** permission required to create and publish the Fruit
commit. A read-only or absent contents permission fails immediately with an
actionable message naming the required permission and the installation settings
path where the Botanist can grant it.

### Commit signing

*Preference in general - **required** if the target repository demands signed
commits.* Many do, either through a repository ruleset or classic branch
protection, and an unsigned commit is then rejected at push time. Discovering
that during the Stem's first delegated run is a bad way to learn it, so settle it
here.

The two connection postures differ, and this is the practical reason to prefer
the App:

| Posture | Signing | What you configure |
|---|---|---|
| **GitHub App** (`--posture app`) | GitHub signs server-side; commits show **Verified** | nothing - it is automatic |
| Personal Access Token (`--posture pat`) | your own GPG key, signed locally | a dedicated key, and its public half uploaded to GitHub |

With the App posture the Stem commits through the API (`commit: api`), so no key
material exists on the Terroir at all and signing needs no setup. That is the
recommended path and the one this guide instantiates.

If you are using the Personal Access Token posture instead, generate a dedicated
signing key and pass it at setup:

```bash
# as tendril, in /home/tendril
tendril substrate add myrepo \
  --repo myorg/myrepo \
  --posture pat \
  --token-env TENDRIL_GITHUB_PAT \
  --sign-key <gpg-key-id> \
  --identity-name "Tendril Bot" --identity-email "tendril-bot@your-domain"
```

Upload the key's public half to GitHub so its commits verify.
[GUIDE-GIT-CONNECTION.md](./GUIDE-GIT-CONNECTION.md) covers key generation and
both postures in full; it is not repeated here.

**Check:** confirm the target repository's requirement before the first
delegated run, so a rejection is not the way you find out:

```bash
gh api repos/<owner>/<repo>/rulesets --jq '.[].name'
gh api repos/<owner>/<repo>/rulesets/<id> --jq '[.rules[].type]'
```

A `required_signatures` rule means every commit must be signed - including the
Stem's. Note that the classic endpoint
(`repos/<owner>/<repo>/branches/main/protection`) reports nothing when protection
comes from a ruleset, so checking it alone will tell you a repository is
unprotected when it is not.

---

## Stage 6 - Optional: issue a credential per Pollinator

> **Serves P4.**

This stage is only for a separate Pollinator that will call the Stem. It is not
needed for the Botanist's Greenhouse first-use path.

```bash
# as tendril, in /home/tendril
tendril pollinator issue --pollen claude --note "laptop"
```

The secret prints **once** and is never stored - only its SHA-256 digest is kept,
so a leaked store is not a leaked credential. It begins `tendril_refresh_`, which makes it
recognisable in a log or a configuration file. That secret is the **durable
refresh root** for this Pollinator. Give it to that Pollinator; do not give the
Pollinator the Botanist key.

The durable Pollinator root is used to mint short-lived access tokens at
`POST /v1/pollinator/token`; remote data and MCP routes accept the access token,
not the root. The Stem derives Pollen from the verified root or signed token; a
caller-supplied Pollen header cannot replace that identity. An unknown, revoked,
expired, or forged bearer is refused rather than treated as ordinary traffic.
The restricted `tendril-mcp` client uses access tokens for both loopback and
remote profiles. Its HTTP posture is limited to literal loopback and retains the
local Unix-owner separation check.

Root revocation takes effect on the next mint without restarting the Stem.
Already-issued access tokens remain cryptographically valid until expiry, with
a hard maximum lifetime of 15 minutes. Current grants are checked on each
governed admission, so removing or narrowing a grant takes effect on the next
admission without restarting the Stem:

```bash
tendril pollinator revoke --pollen claude
tendril pollinator list
```

---

## Stage 7 - Run the Stem as a service

> **Preference.** Axis: lifecycle (*free*). A system service, a user service, and
> a foreground process are valid variations when the invariants are satisfied.
> For this worked posture, a system service is preferred because its unit
> definition and systemd hardening policy are administratively owned rather than
> writable by the Stem principal itself. The Stem process still runs as the
> unprivileged `tendril` principal, while rootless Docker remains the `tendril`
> user runtime. Because `linger` already provides logout survival, administrative
> ownership of the unit and its hardening policy is the distinguishing reason.

```ini
# [root] /usr/local/lib/systemd/system/tendril.service
[Unit]
Description=OpenTendril Stem
After=network-online.target

[Service]
User=tendril
Group=tendril
# This is the control plane: .tendril/ and .env resolve against it.
WorkingDirectory=/home/tendril
# The rootless socket belongs to the tendril user; linger keeps it present.
Environment=DOCKER_HOST=unix:///run/user/1001/docker.sock
Environment=XDG_RUNTIME_DIR=/run/user/1001
# Dedicated state directory for the optional local Stem socket.
# Owned by the Stem principal, mode 0755 (not writable by other users).
# Contains only local transport artifacts.
StateDirectory=opentendril-transport
StateDirectoryMode=0755
Environment=TENDRIL_LOCAL_SOCKET=/var/lib/opentendril-transport/stem.sock
ExecStart=/home/tendril/.local/bin/tendril serve
Restart=on-failure

NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
# ProtectHome= is deliberately absent. It empties /home inside the service's
# namespace, and the Stem's binary, control plane and managed checkouts all live
# there - systemd cannot even resolve ExecStart, failing with 203/EXEC.
# ReadWritePaths does not rescue that lookup. Little is lost: the Stem runs as
# its own unprivileged user, so ordinary permissions already keep it out of
# other accounts' homes.
ReadWritePaths=/home/tendril /run/user/1001
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes

[Install]
WantedBy=multi-user.target
```

Replace **both** occurrences of `1001` with `id -u tendril`, then:

```bash
# [root]
systemctl daemon-reload && systemctl enable --now tendril
journalctl -u tendril -f
```

> [!NOTE]
> The governed release baseline is installed to `/usr/local/lib/systemd/system/tendril.service`.
> Administrator overrides belong in `/etc/systemd/system/tendril.service.d/*.conf` (drop-ins)
> or a full override unit at `/etc/systemd/system/tendril.service` which shadows the release baseline.

The Stem requires a non-empty Botanist bearer. Its resolution order is an
explicit `BOTANIST_KEY`, an existing persisted key, then a newly generated and
persisted key. When the Stem generated or reused its persisted key in this
governed installation, its path is `/home/tendril/.tendril/api-key` (mode
`0600`). An explicit `BOTANIST_KEY` takes precedence over the file. This is the
Botanist credential, not a Pollinator credential.

The daemon binds **loopback by default** (`TERROIR_HOST` unset → `127.0.0.1`).
When `TENDRIL_LOCAL_SOCKET` is unset, no Unix-domain socket is created and TCP
behavior is unchanged. When it is set to an absolute path - the governed unit
sets `/var/lib/opentendril-transport/stem.sock` - the Stem serves the **same
authenticated HTTP mux** on that socket as well as on loopback TCP. The socket
is transport only: connecting to it grants no extra trust. Botanist bearer
checks and Pollinator credential / access-token semantics are unchanged.

`/var/lib/opentendril-transport` is a systemd `StateDirectory` owned by the
Stem principal, mode `0755` (other users cannot replace the socket pathname).
It contains only local transport artifacts: no Botanist key, Pollinator
credentials, grants, provider credentials, or other Stem control-plane state.
The socket file itself is connectable by local clients. It is not under
`/home/tendril`.

The installed Greenhouse is optional and separate from the Stem. The governed
installer places its image and `/usr/local/sbin/opentendril-greenhouse`. Start
it only after the configured Stem has created its Unix socket. The wrapper
requires explicit administrator authority for every command:

```bash
sudo /usr/local/sbin/opentendril-greenhouse start
sudo /usr/local/sbin/opentendril-greenhouse stop
sudo /usr/local/sbin/opentendril-greenhouse restart
sudo /usr/local/sbin/opentendril-greenhouse status
sudo /usr/local/sbin/opentendril-greenhouse check
sudo /usr/local/sbin/opentendril-greenhouse address
```

The normal address is `http://127.0.0.1:4173`. `start` and `restart` require
`/var/lib/opentendril-transport/stem.sock`. Installed Greenhouse uses Unix
transport only, with no normal TCP fallback, and publishes its browser address
on loopback only. `stop` affects Greenhouse only and does not stop the Stem.
No Greenhouse-specific sudoers or `NOPASSWD` grant is installed. This installed
path needs no OpenTendril repository checkout or Compose invocation; repository
Compose instructions are development/reference material.

The Stem's Unix socket is transport reachability, not Botanist authentication.
The Greenhouse container mounts only `/var/lib/opentendril-transport`,
read-only. It does not mount `/home/tendril` or the Botanist key, and this
handoff does not use or introduce a secret API/helper. To deliberately hand off
a generated or persisted Botanist key to the browser, the administrator can
display it from the Stem account:

```bash
sudo -u tendril -H cat /home/tendril/.tendril/api-key
```

The Botanist explicitly copies that value into onboarding. If `BOTANIST_KEY`
was explicitly configured, hand off that configured value instead of using the
file. Ordinary filesystem access to `/home/tendril` is not granted. See
[GREENHOUSE.md](./GREENHOUSE.md) and the ordered
[GUIDE-QUICKSTART.md](./GUIDE-QUICKSTART.md#first-governed-work-through-greenhouse).

### Remote Pollinator HTTPS listener

The supported remote Pollinator ingress is a separate HTTPS listener terminated
by the Stem. Configure all three variables in a Stem service drop-in, using a
certificate whose DNS or IP SAN matches the Pollinator endpoint:

```ini
# /etc/systemd/system/tendril.service.d/remote.conf
[Service]
Environment="TENDRIL_REMOTE_LISTEN_ADDR=0.0.0.0:8443"
Environment="TENDRIL_REMOTE_TLS_CERT=/etc/tendril/remote-fullchain.pem"
Environment="TENDRIL_REMOTE_TLS_KEY=/etc/tendril/remote-key.pem"
```

After saving the drop-in, run `systemctl daemon-reload` and restart the Stem.

The certificate and private key are Stem-owned files; restrict the private key
to the Stem principal. The TLS key is separate from the Stem access-token
signing material. TLS terminates at the Stem and requires TLS 1.2 or later. With
all three variables absent the listener is disabled; partial or invalid
configuration, an unusable certificate/key pair, or a bind failure stops Stem
startup rather than degrading to plaintext.

The listener is a separate Pollinator-only public projection in the same Stem
process and under the same Core authority. It is not the Botanist management
interface, the Greenhouse interface, the full local/private Stem mux, a second
Stem, or a reverse proxy trust boundary. It does not change `TERROIR_HOST`, the
primary local listener, or the standalone Gateway's bind address or
`GATEWAY_PORT`. Keep `TERROIR_HOST` at its local loopback default unless the
primary listener is separately required. The restricted Pollinator client
refuses non-loopback plaintext HTTP before it reads or presents a credential; a
remote Pollinator connects to the HTTPS listener without SSH, VPN, or a tunnel.

Remote HTTPS uses normal certificate-chain and hostname/IP SAN verification with
the Pollinator's operating-system certificate roots. For a private CA, install
only its public CA PEM file on the Pollinator as
`~/.config/tendril/trust-anchors/<name>` and name it in that client's connection
profile. The public CA is added to system roots; it does not bypass verification.
No client certificate is used to identify the Pollinator. See
[GUIDE-POLLINATOR-INTEGRATION.md](./GUIDE-POLLINATOR-INTEGRATION.md) for the
Pollinator connection profile.

`TERROIR_HOST` controls only the primary HTTP listener; a non-loopback bind is
not the supported remote Pollinator path. Plain HTTP remains acceptable to the
restricted client only for a literal loopback IP with the local Unix-owner
separation check.

**Check:** `curl -s 127.0.0.1:18881/health` returns the local active operator-health
report. The public listener's `GET /health` is a separate passive in-memory
readiness response; it does not run health checks, publish events, inspect
repositories, contact providers, invoke Docker, create Sprouts or Terrariums,
or expose the local owner UID.

If the service fails at `203/EXEC` - *"Unable to locate executable"* - a
sandboxing directive is hiding the path rather than the path being wrong. Check
`ProtectHome=` is absent, then `ProtectSystem=`. Confirm the binary is reachable
outside the unit first:

```bash
sudo -u tendril -i test -x /home/tendril/.local/bin/tendril && echo reachable
```

If it starts but cannot reach its container daemon, `ReadWritePaths` is the line
to check: `/run/user/<uid>` must be listed, and `<uid>` must match `id -u tendril`
in all three places it appears.

---

## Stage 8 - Optional: connect the Pollinator

This stage is for delegated Pollinator clients. The Botanist's Greenhouse lane
uses Botanist authority and does not require this setup.

> **Mechanism, not an invariant.** How a Pollinator reaches the Stem is decided
> by the delegation gate rather than by this guide.

The ordinary Pollinator-hosting account does not receive the protected `tendril`
binary. It installs **only** `tendril-mcp` from a verified release archive - the
same bundle Stage 3 used, independently downloaded and checksum-verified on this
account. Do not run `make install-mcp-client` on the normal path.

```bash
# as the ordinary (Pollinator-hosting) account
# The subshell exits on checksum failure, so extract/install do not run.
RELEASE=v0.5.10
ARCHIVE=opentendril-linux-amd64.tar.gz
WORKDIR=$(mktemp -d)
(
  set -euo pipefail
  cd "$WORKDIR"
  curl -fsSL -o "$ARCHIVE" \
    "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/${ARCHIVE}"
  curl -fsSL -o checksums.txt \
    "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/checksums.txt"
  grep "${ARCHIVE}$" checksums.txt | sha256sum -c || exit 1
  tar -xzf "$ARCHIVE" tendril-mcp
  install -d -m 755 "$HOME/.local/bin"
  install -m 755 tendril-mcp "$HOME/.local/bin/tendril-mcp"
  # Do not extract or install tendril. The full Stem executable stays with the Stem principal.
)
rm -rf "$WORKDIR"
```

That installs only `~/.local/bin/tendril-mcp` for the invoking account. It does
not install, copy, or expose the full `tendril` Stem binary, and it does not
touch `/home/tendril/.local/bin/tendril`. Ensure `~/.local/bin` is on this
account's PATH.

**Check:**

```bash
command -v tendril
# no result

command -v tendril-mcp
# ~/.local/bin/tendril-mcp
```

> [!CAUTION]
> **Do not use `tendril mcp` here.** That subcommand belongs to the full Stem
> executable. A governed installation does not put that binary on the ordinary
> account, and must not. The supported MCP client for this installation is
> `tendril-mcp`.

`tendril-mcp` is a stdio MCP bridge. An MCP-speaking Pollinator launches it; it
verifies the configured Stem transport and readiness before reading the
Pollinator's durable root, uses that root only to mint a short-lived access
token, then forwards MCP frames with the token. Authorization and Pollen
derivation stay at the Stem. The client cannot construct a Stem and has no
in-process mode.

Configure a named connection independently through the restricted client:

```bash
tendril-mcp connection set local --endpoint http://127.0.0.1:18881 --credential codex
```

This stores the connection metadata in
`~/.config/tendril/connections.yaml`. The `codex` reference resolves to
`~/.config/tendril/pollinators/codex`; that credential file must be mode `0600`
and owned by the ordinary account. `tendril-mcp` has no implicit localhost
fallback and does not use `TERROIR_HOST`, `PORT`, `TENDRIL_POLLEN`,
`TENDRIL_POLLINATOR_CREDENTIAL`, or `TENDRIL_MCP_CREDENTIAL` for connection
selection.

For a Pollinator on a different machine, configure the Stem's HTTPS endpoint
and, only when needed, a named public CA trust anchor:

```bash
tendril-mcp connection set remote \
  --endpoint https://stem.example.net:8443 \
  --credential codex \
  --trust-anchor stem-ca
tendril-mcp diagnose --connection remote
```

Omit `--trust-anchor` when the certificate chains to an operating-system root.
When a private CA is used, the named reference `stem-ca` resolves to the public
CA PEM file `~/.config/tendril/trust-anchors/stem-ca`. The Pollinator does not
receive the TLS private key, Botanist key, Stem/host credentials, Substrate
credentials, Sprout/Terrarium credentials, provider credentials, or GitHub App
credentials. The remote listener is configured by the Stem with
`TENDRIL_REMOTE_LISTEN_ADDR`, `TENDRIL_REMOTE_TLS_CERT`, and
`TENDRIL_REMOTE_TLS_KEY`; it uses TLS 1.2 or later and is independent of the
access-token signing material.

Startup fails closed when there is no credential, the credential file is unsafe,
the Stem is unavailable, TLS trust or hostname/IP SAN verification fails, a
loopback HTTP owner cannot be established, a loopback Stem has the caller's UID,
or the Stem refuses the root. HTTPS uses TLS identity instead of Unix UID
identity. The client refuses non-loopback plaintext HTTP before it reads or
presents the root. Only after transport/readiness verification and successful
minting does MCP forwarding begin. Diagnostics do not print the root or access
token.

Place the durable root issued in Stage 6 where that lookup will find it, mode
`0600`, owned by the ordinary account. Then point an MCP-speaking Pollinator at
the client:

```json
{
  "mcpServers": {
    "opentendril": {
      "command": "tendril-mcp",
      "args": ["--connection", "remote"]
    }
  }
}
```

Use `tendril-mcp diagnose --connection remote` to check the non-secret
connection and authentication preflight without invoking MCP capabilities.

A Pollinator may also use the Stem's public REST projection. A remote HTTPS
client first verifies the Stem's certificate chain and hostname/IP SAN, then
presents its durable root only to `POST /v1/pollinator/token`. The resulting
short-lived Stem-signed access token is sent in the `Authorization` header on
public data and MCP routes. Presenting the durable root to an ordinary public
data or MCP route is refused with `401`; the Botanist bearer is invalid on the
public Pollinator surface. Query-string bearer material has no public
authentication effect, and `Forwarded` or `X-Forwarded-*` metadata does not
affect Pollen, authority, listener provenance, limits, or rate identity.
Authorization is checked per governed admission against the current grant. The
standalone Gateway listener is not the supported remote Pollinator ingress.

The public routes are exactly:

| Route | Public use |
|---|---|
| `GET /health` | Passive in-memory readiness |
| `POST /v1/pollinator/token` | Mint a short-lived access token from the durable root |
| `POST /v1` | Restricted public MCP |
| `POST /v1/seeds/grow` | Synchronous or detached `seed.grow` |
| `POST /v1/seeds/grow/async` | Compatibility presentation of detached `seed.grow` |
| `GET /v1/seeds/runs/{handle}` | Collect a Seed result |
| `POST /v1/phytomers/{sessionId}/continue` | Continue a Seed-owned Phytomer |
| `GET /v1/phytomers/{sessionId}/watch` | Observe a Seed-owned Phytomer |

Legacy `/v1/sessions/...` aliases are not public. Botanist configuration, mesh
management, pending-confirmation management, chat, WebSocket, Greenhouse,
ordinary Phytomer CRUD, and other local/private routes remain private. Public
MCP accepts initialization, `tools/list`, and `tools/call` only; it does not
expose repository-backed `resources/list` or `resources/read`. Its tool list
contains the primary identifiers for `DelegatedCapabilityNames()` plus
`sproutWatch`; compatibility aliases are not listed and may resolve only to an
already-allowed delegated Core capability.

The public transport defaults are 128 simultaneous accepted TCP connections,
`ReadHeaderTimeout=5s`, `IdleTimeout=60s`, `MaxHeaderBytes=32 KiB`, unset global
read/write timeouts, 4 MiB ordinary request bodies, 16 KiB token-mint request
bodies, 64 simultaneous public requests, 32 simultaneous authenticated
admissions, 16 simultaneous long-lived REST observations, 8 simultaneous
token-mint requests, and a global token-mint rate of 4 requests/second with a
burst of 8. These are public-boundary defaults, not a generic system-wide rate
limiter; pressure can produce `413`, `429`, or `503` responses.
Excess TCP connections beyond the 128-connection cap are closed before TLS and
HTTP handling begins, so that cap does not produce an HTTP `503` response.

For a remote readiness check, use the public endpoint directly:

```bash
curl -sS https://stem.example.net:8443/health
# {"ready":true}
```

That response is passive in-memory readiness, not the local active
operator-health report. A request to a route outside the public list is not a
public route. To check delegation, call a listed governed route with a valid
access token but without its matching grant and confirm the `403` refusal. The
Pollen in the refusal is derived from the verified access token, not claimed by
the caller.

`POST /v1` requires the short-lived access token for a remote Pollinator. The
per-Pollinator MCP path is `tendril-mcp`, which verifies the Stem transport,
mints with the durable root, and forwards only after the Stem accepts the root.

### Handing off a bounded Seed

`seed.grow` grows a **Seed** - a bounded intent: a goal, a verify command that
must exit 0, and iteration/time bounds. A Sprout builds toward the goal and the
Stem runs the verify command deterministically in a network-sealed Terrarium
against the accumulated Seed candidate; that exit code - never the Sprout's own
claim - is the verdict. Structured verification outcomes distinguish a failed
predicate from a timeout or an inability to execute the verifier. Internal
execution paths cannot become Fruit. The work lands on
a branch for review as **Fruit**; nothing is ever merged.

The first real task uses the Pollinator credential and the same Substrate name
granted above. It does **not** use the Botanist/operator `tendril seed grow`
command, and it does not use the Botanist key.

Mint a short-lived access token at the public mint route, then dispatch with
that token. The response contains the token; keep it in the Pollinator's own
process or protected storage, not in the Stem's control plane:

```bash
# from the Pollinator account - the durable root is sent only to this route
STEM=https://stem.example.net:8443
curl -sS -X POST "$STEM/v1/pollinator/token" \
  -H "Authorization: Bearer <durable-pollinator-root>"
# Set TOKEN to the returned JSON `token` value; it expires within 15 minutes.
```

```bash
# Dispatch a bounded Seed. Substrate must be myrepo - the name granted above.
curl -s -X POST "$STEM/v1/seeds/grow" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"substrate":"myrepo","goal":"make the failing tests pass","verify":["go","test","./..."],"detached":true,"idempotencyKey":"seed-open-1"}'
```

Detached opens require a non-empty, Pollen-scoped `idempotencyKey`. Reusing the
same key for the same semantic request returns the existing Seed handle and
Phytomer without replacement work. Reusing it for a changed semantic request is
refused; use a new key for a distinct detached Seed.

Canonical `seed.grow` owns detached lifecycle and returns active identity
immediately:

```json
{"handle":"seed-…","phytomerId":"tendril-…","status":"running"}
```

`POST /v1/seeds/grow/async` remains a compatibility presentation of the same
Core lifecycle.

`handle` is the Fruit-collection identity. `phytomerId` is the
lifecycle/observation identity. `status` starts as `running`. Copy `phytomerId`
from that response. Do not invent an ID, inspect a database, or correlate
identities by hand.

Immediately observe that exact Phytomer. `sprout.watch` authorises this stream;
it does not collect Fruit and does not grant `seed.grow`.

```bash
curl -N \
  "$STEM/v1/phytomers/<phytomerId>/watch" \
  -H "Authorization: Bearer $TOKEN"
```

The stream is Server-Sent Events. After authenticating it emits the current safe
observation immediately, then follows durable state until the Seed is
`satisfied`, `exhausted`, `withered`, or `fruit-publication-failed`, then closes.
Connecting after a terminal Seed returns that terminal current state and closes.

The observation names Pollen, Substrate, handle, `phytomerId`, and Seed status.
When continuations exist, it also includes `continuationId`, `sequence`, and
`deliveryState`. When the Stem actually produced Fruit, the same stream includes
`branch` and `commit`. Those fields stay absent until those facts exist. Raw
continued intent is never in this view. `main` is not modified.

After the active `phytomerId` is returned, continue that owned Phytomer:

```bash
curl -s -X POST "$STEM/v1/phytomers/<phytomerId>/continue" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"intent":"keep going on the remaining tests","idempotencyKey":"continue-1"}'
```

Accepted intent is durable before acknowledgment. It does not interrupt the
currently running Sprout and is delivered at the next permitted cognitive
boundary.

When the documented workflow needs the collection view, use the Seed handle
from the dispatch response. Collection is `seed.grow`, scoped to the Pollen
that dispatched it:

```bash
curl -s "$STEM/v1/seeds/runs/<handle>" \
  -H "Authorization: Bearer $TOKEN"
```

A settled Seed reports `satisfied` (verify passed), `exhausted` (bounds spent),
or `withered` (the Sprout failed). Review the resulting Git Fruit on the
reported branch. `main` remains unchanged until a human merges. One Pollinator
can never read another's handle.

Synchronous `POST /v1/seeds/grow` without `detached` still waits for terminal
Fruit. Detached `seed.grow` is the ordinary first-use path.

An MCP-speaking Pollinator uses the same authority through `tendril-mcp`:

```text
seedGrow         detached:true + idempotencyKey
sproutWatch      sessionId
phytomerContinue sessionId + intent + idempotencyKey
sproutWatch      sessionId
```

Grant names remain dotted. Each grant is checked independently. Granting
`seed.grow` does not grant `sprout.watch` or `phytomer.continue`.

---

## Stage 9 - Administer without undoing it

> **Serves P2.**

`sudo -u tendril -i` is the natural way in, with one condition that decides
whether any of the above means anything. Host sudo policy belongs to the
administrator: OpenTendril observes its effect on the boundary but does not
create, validate, or change sudo configuration.

**If an account that hosts Pollinators can `sudo` to `tendril`, there is no
boundary** - a Pollinator running as that account simply becomes the Stem. Two
details make this sharper than it looks:

* `NOPASSWD` hands the Stem's identity to anything running as you.
* `sudo` **caches credentials** for several minutes by default, so a recent
  authentication can count as unattended escalation for anything running as
  you in that window.

The installer reports passwordless or cached escalation as a weaker boundary
condition and leaves the administrator's sudo policy untouched. Run
`tendril hardiness` to review the observed posture. If you choose to harden
the host policy, make that administrator decision separately; OpenTendril does
not prescribe a timeout or install a sudoers rule. Better still, administer
`tendril` from a session that does not host Pollinators.

The fresh-host record rejects a Pollinator that can become root or `tendril`
through sudo policy or group authority, including password-protected sudo.

---

## Verify the installation

Run the report from **both** sides. They answer different questions, and only
together do they describe the boundary - so a finding that differs between them
is expected, not a fault.

| Finding | Authoritative side | Why |
|---|---|---|
| Credential exclusivity | **your account** | The question is "can *I* read these?", and only your account can answer it by trying |
| Executable integrity | **the Stem** | A property of the Stem's binary; run as you it measures yours |
| Principal, escalation, host configuration, control-plane reachability | **the Stem** | Properties of the Stem's own environment |

```bash
# as tendril - the Stem's own view
sudo -u tendril -i tendril hardiness
```

Expect no weak findings, ending with: *"This Terroir is hardy: the delegation
boundary is enforced by the operating system."*

A governed Pollinator-hosting account following Stage 8 has `tendril-mcp` and
not `tendril`. That is the intended outcome: `command -v tendril` prints
nothing. The Stem-side report above remains the authoritative P5 reading.
Hardiness is a control-plane operation; if its output tells you to run it again
from a Pollinator-hosting account, that sentence does not apply to this
posture - that account intentionally has no full Stem CLI.

From the ordinary account, confirm the other side of the boundary without that
binary:

```bash
command -v tendril
# no result

test -r /home/tendril/.tendril/api-key; echo $?
test -r /home/tendril/.tendril/pollinators.json; echo $?
# both non-zero - this account cannot read Stem control-plane material
```

Those `test -r` checks do not print file contents.

If this account *does* resolve a `tendril` executable - a single-user install,
or a leftover copy - run the caller's-view report from your home:

```bash
# as your own account, from your own home - the caller's view
cd ~ && tendril hardiness
```

That run must report **no readable credential files**. The check opens each
candidate rather than inspecting its mode, because permission can be satisfied
through group membership, and it examines the invoking user's own home as well as
the control plane. If anything ever left credential material in your `~/.tendril`,
this is where it surfaces.

For reference, a **single-principal** installation reports like this - every
finding legible, exit status still zero:

```console
$ tendril hardiness
⚠️  The Stem shares a principal with its callers (dr3w)
     This user owns ./.tendril, so a Pollinator running as this user can
     rewrite grants.yaml, read issued credentials, and bypass the binary entirely.
     Run the Stem as its own operating-system user to make the boundary real.
⚠️  1 credential file(s) are readable by this user
       /home/dr3w/.tendril/app.private-key.pem
     A Pollinator that can read a credential can use it directly, without asking
     the Stem and without appearing in the audit lane.
✅ Nothing on the running binary's resolution chain is writable by others (…/bin/tendril)
ℹ️  No Pollinator credentials issued - every Pollen is DECLARED, not proven
ℹ️  No grants configured - every delegated invocation is denied (secure default)

2 condition(s) mean delegation here is ADVISORY, not enforced.
```

> [!IMPORTANT]
> **Run the report as the Stem for an authoritative P5 reading.** Executable
> integrity is a property of the Stem's own binary; run from your account it
> measures *your* binary, which is a different and less useful question. The two
> runs answer different things and both are correct - see the note below on which
> side is authoritative for which finding.
>
> The Stem records which binary it is running, in
> `/home/tendril/.tendril/stem.json`. That is not for reading across accounts: it
> is because `tendril hardiness` typed at a shell measures the binary *that
> invocation* resolved, which need not be the one `ExecStart` names. With the
> record readable the finding is titled *"The Stem's binary"*; without it, *"This
> invocation's binary"*.

---

## Upgrade

Replacing the installed executables does not reinitialize the Stem. **Do not
rerun `tendril init`.** Existing durable configuration and state remain in
place, including `.env`, `.tendril/`, GitHub App credentials, Pollinator
credentials, grants, Substrate definitions, and other runtime state.

Governed upgrade is an administrator-run installer operation. Fresh governed
installation admits Ubuntu 24.04 LTS and Ubuntu 26.04 LTS, linux/amd64, systemd,
and rootless Docker. Ubuntu 24.04 LTS remains the qualified release. Ubuntu
26.04 LTS is not qualified until a fresh-host record exists.
`--governed-upgrade` is not that qualification. An existing governed Ubuntu
linux/amd64 host may proceed on another Ubuntu
release only after a read-only proof of the current governed posture. That
proof does not install or repair Docker, create users, invoke rootless setup,
run `loginctl`, rewrite sudo policy, invalidate a cached sudo timestamp, run
`tendril init`, or alter binaries, service files, or durable Stem state.

The preflight must establish, before any protected host mutation:

- effective uid is root; Linux amd64; non-WSL Ubuntu;
- the `tendril` principal exists with an ordinary non-root UID, home exactly
  `/home/tendril`, correct home ownership, and the locked/non-interactive
  Stem posture;
- `/home/tendril/.local/bin/tendril` exists as a regular file owned by
  `tendril:tendril` with mode `0750`;
- the named Pollinator is an ordinary separate principal and is not in the
  `tendril` group. Its sudo posture is observed read-only. Passwordless or
  cached escalation to a privileged identity is reported as a weaker boundary
  condition, not rejected solely because of administrator-owned host policy.
  Absence of sudo remains acceptable. The live `sudo -n -u tendril` probe
  detects cached or passwordless access to the Stem; the installer does not
  require a particular sudoers file, timeout, include order, owner, or mode,
  and does not validate or change sudo policy or invalidate a sudo timestamp.
  Review the condition with `tendril hardiness`;
- `/run/user/<uid>` exists as a directory owned by `tendril`; rootless Docker
  is reachable as `tendril` through `/run/user/<uid>/docker.sock`, Docker
  SecurityOptions contains `rootless`, and rootful `docker.service` /
  `docker.socket` are not active or enabled;
- service layout/provenance classification succeeds, and the currently
  effective service already satisfies the governed hardening floor.

If any of those properties cannot be proven, upgrade fails closed and names
the missing property. Passing this preflight does not advertise the host OS
as a fresh governed-install platform.

For an installed native upgrade entrypoint, use:

```bash
sudo tendril upgrade
```

It reports the installed Stem version, latest known stable version, and
deployment posture. A newer release requires typing `upgrade` at the terminal.
Before replacing an active Stem, the installer closes Core work admission and
checks its existing execution leases. If work is active, the upgrade is refused
and normal admission is restored without stopping the service. Once the check
finds no active work, admission stays closed through shutdown; a failed upgrade
restores it with the service rollback/restart.
The selected release's `install.sh` is downloaded and checked against that
release's SHA-256 manifest before the existing posture-specific installer path
runs. Release discovery failure, a current version, a downgrade, or a declined
confirmation does not replace deployment files. After restart, one verifier is
used for an upgraded or restored executable: it checks the protected installed
and running Stem identity, deployment posture, active local health, required
ingress, and applicable Pollinator connectivity. Full posture keeps every
existing health check mandatory. Remote-git makes only Docker and LLM-provider
availability optional for required health; disk, memory, workspace, local HTTP
ingress, and remote HTTPS ingress remain required. Aggregate `/health` remains
diagnostic, so a remote-git report can retain HTTP 503 when only the two
optional checks fail while still reporting successful required health. Existing
configuration, credentials, grants, Substrates, workspaces, administrator
drop-ins, and Greenhouse state are retained.
On a full governed host with an existing MCP client, the installer also runs
that client's diagnostic as the recorded Pollinator account after restart;
failed connectivity, TLS identity, or authentication verification triggers
recovery.

The installer records a protected transaction under
`/var/lib/opentendril-upgrade` before deployment mutation. Ordinary failure
restores the previous binaries, service files, posture evidence, optional
Greenhouse tag, and prior active/inactive service state, then applies the same
health and ingress verifier to the restored executable. Before and after
verification it compares the exact bytes of the protected installed executable
and, when active, the running process executable against the intended staged
or retained rollback artifact. Version and path equality alone are not
sufficient. Version probes run as the Stem principal, never as root. Releases
v0.5.5 and later must pass their implemented `/ready` endpoint; only v0.5.4
and earlier, which do not implement `/ready`, can use the bounded health-only
legacy fallback. A failed health or readiness transfer is rejected even if a
response file contains plausible or stale JSON.

If the process is interrupted, the next `sudo tendril upgrade` verifies the
retained installer against the transaction's original checksum record and
validates the exclusive transaction lock, marker ownership, transaction
containment, and protected recovery paths before mutation. It preserves the
retained installer, checksum record, and active marker. If that installer
cannot recover an affected version-1 transaction, the wrapper downloads the
current stable installer and its checksum manifest, verifies the exact
installer bytes, and requires its `opentendril-upgrade-recovery-v2` contract
before invoking the corrected recovery entrypoint. A changed checksum alone
does not establish that the installer contains the correction. If recovery
remains uncertain, protected transaction material remains available and a new
upgrade is refused.

For affected v0.5.6 and v0.5.7 hosts that still have the older upgrade wrapper,
a Botanist can reach the corrected recovery entrypoint directly after a stable
release containing this correction is available. Download that release's
installer and checksum manifest into a private directory, verify the unique
`install.sh` checksum entry, and confirm the recovery contract before running
`sudo sh install.sh --recover-upgrade-active`. For example, set `RELEASE` to
the corrected stable release tag:

```bash
umask 077
RECOVERY_DIR=$(mktemp -d)
cd "$RECOVERY_DIR"
RELEASE=vX.Y.Z # replace with the corrected stable release tag
curl -fsSL -o checksums.txt \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/checksums.txt"
curl -fsSL -o install.sh \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/install.sh"
expected=$(awk '$2 == "install.sh" {count++; hash=$1} END {if (count != 1 || length(hash) != 64 || hash ~ /[^0-9a-fA-F]/) exit 1; print tolower(hash)}' checksums.txt) || exit 1
printf '%s  %s\n' "$expected" install.sh | sha256sum --check || exit 1
[ "$(sh install.sh --recovery-contract)" = opentendril-upgrade-recovery-v2 ] || exit 1
sudo sh install.sh --recover-upgrade-active
```

The corrected entrypoint retains the original transaction checksum and lock,
and refuses to mutate if marker ownership, transaction containment, or
protected recovery evidence is unsafe.

It then verifies the pinned release, reconciles the release-owned
`tendril.service` baseline at `/usr/local/lib/systemd/system/tendril.service`,
validates the resulting effective service again, replaces the protected Stem
binary, and upgrades `tendril-mcp` only when that executable already exists for
the named Pollinator-hosting account. It does not install or reconfigure
Docker, create the Stem principal, change sudo policy, invalidate cached sudo,
run `tendril init`,
or recreate durable Stem state.

Administrator drop-ins under `/etc/systemd/system/tendril.service.d/*.conf` are
left in place. A full unit at `/etc/systemd/system/tendril.service` is treated
as an administrator override that shadows the release baseline: it is preserved
and reported, and the resulting effective service must still satisfy the
governed floor. If that full-unit override relies on the previous binary's
implicit 8080 default, configure `Environment=PORT=8080` under [Service] in
`/etc/systemd/system/tendril.service`, then run `sudo systemctl daemon-reload`
before retrying the upgrade. Without an explicit port, the installer refuses
before mutation because it cannot preserve the legacy endpoint without editing
administrator-owned configuration. An exact known historical unit at that `/etc` path is migrated
to the release-owned baseline. Any other `/etc` unit - including a one-byte
manual edit - fails closed before mutation.

If a step fails after host files have changed, the installer attempts to restore
the previous binaries, service layout, and prior active or inactive state. That
restoration is best-effort, not atomic. If restoration itself fails, both the
original failure and the rollback failure are reported, and the upgrade is not
reported as successful.

Download `install.sh` and `checksums.txt` from the same release, verify the
installer, then invoke `--governed-upgrade` with the named Pollinator and the
same release pin. Do **not** pipe the installer into `sudo sh`.

```bash
# [root] Linux amd64 - substitute the newer release tag.
RELEASE=v0.5.10
curl -fsSL -o install.sh \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/install.sh"
curl -fsSL -o checksums.txt \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/checksums.txt"
grep 'install.sh$' checksums.txt | sha256sum -c || exit 1

RELEASE=v0.5.10
sudo sh install.sh \
  --governed-upgrade \
  --pollinator-user <ordinary-user> \
  --version "${RELEASE}"
```

After a successful upgrade, confirm the Stem with the existing health and
hardiness checks if it is running:

```bash
curl -s 127.0.0.1:18881/health
sudo -u tendril -i tendril hardiness
```

No installer daemon, package manager, or background updater is part of this
path.

### One-time bootstrap from v0.5.4

The first release containing native upgrade support must be installed once
through the already verified installer; the v0.5.4 installation cannot run the
new command or close Core work admission before that bootstrap. Schedule a
maintenance window, notify Pollinators, stop new requests, and wait until all
active Sprouts and other delegated work have settled. Do not rely on stopping
systemd to drain work: it terminates the v0.5.4 Stem process. Stop the service
and verify that it is inactive before replacing its executable. The installer
will preserve that inactive state, so explicitly start and check the service
after a successful bootstrap.

Download `install.sh` and `checksums.txt` from the same published release,
verify the installer, then run the existing governed upgrade with the
Pollinator account that already owns `tendril-mcp`:

```bash
set -euo pipefail
RELEASE="v0.5.5" # Set this to the published release containing native upgrade support.
POLLINATOR_USER="alice" # Replace with the existing ordinary account.
curl --proto '=https' --proto-redir '=https' --tlsv1.2 --max-redirs 5 --connect-timeout 5 --max-time 120 -fsSL -o install.sh \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/install.sh"
curl --proto '=https' --proto-redir '=https' --tlsv1.2 --max-redirs 5 --connect-timeout 5 --max-time 120 -fsSL -o checksums.txt \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/checksums.txt"
awk '$2 == "install.sh" { count++; entry=$0 } END { if (count != 1) exit 1; print entry }' checksums.txt | sha256sum -c -
sudo systemctl stop tendril.service
if sudo systemctl is-active --quiet tendril.service; then
  echo 'tendril.service is still active; aborting bootstrap' >&2
  exit 1
fi
sudo sh install.sh --governed-upgrade --pollinator-user "${POLLINATOR_USER}" --version "${RELEASE}"
sudo systemctl start tendril.service
sudo systemctl is-active --quiet tendril.service
curl -fsS http://127.0.0.1:18881/health
```

This records the existing full posture and Pollinator identity, installs the
root-controlled `sudo tendril upgrade` entrypoint, and upgrades an existing
Pollinator-owned MCP executable if present. It does not run `tendril init`,
reissue credentials, rewrite grants, or reinitialize persistent state. The
remote-git bootstrap uses the same verified release installer with
`--governed-remote-git-upgrade` and no Pollinator account.

If the upgrade command fails, keep the service stopped while reviewing its
rollback diagnostics and protected recovery material. Resolve or recover the
upgrade before starting the service; do not rerun `tendril init`. When the
maintenance window ends, confirm the Stem is active and healthy and resume
Pollinator traffic. Later releases can use `sudo tendril upgrade`, whose
transaction closes and owns work admission before stopping the service.

An independently managed v0.5.4 MCP client can bootstrap the same release's
verified platform archive without Stem-host access or elevation. Verify the
archive checksum, extract only `tendril-mcp`, and atomically replace the
user-owned `~/.local/bin/tendril-mcp`; leave the Pollinator configuration,
credential files, and trust anchors in place. Subsequent client upgrades use:

```bash
tendril-mcp upgrade
```

The client reports installed/latest stable versions and requires typing
`upgrade`. Before replacement it verifies the pinned archive and runs the
existing diagnostics plus read-only MCP initialization and `tools/list` checks.
When an upgrade is available, it resolves the configured default connection,
transport, trust material, and credential file before downloading or staging
the release. If no default is selected, configure one with
`tendril-mcp connection use <name>` and retry; the installed executable and
connection state remain unchanged.

During replacement, the transaction retains its advisory lock and recovery
record while it starts the expected `diagnose` and no-argument compatibility
checks. A replacement process verifies the kernel-reported lock owner is its
direct parent before allowing only those validation commands to continue.
Other invocations and competing upgrades remain refused. If no process owns
the lock, startup takes the lock exclusively and restores the retained
executable from an interrupted transaction. A successful upgrade reports the
final installed version and verified connection/protocol status. A failed
post-replacement check reports rollback status and the final installed
version, or identifies retained recovery material if restoration fails.

The previous executable is retained for recovery. Existing MCP sessions are
not terminated; restart them to use the new executable. Release discovery and
its private cache are non-blocking and contain release metadata only.

The existing private Botanist lifecycle view reports the Stem's installed
version, latest observed stable version, discovery state, and last successful
check. Stem discovery begins asynchronously at startup and repeats daily. MCP
discovery uses the user's private cache, refreshes no more than daily, and
retries a failed check after an hour. This is observation only; it exposes no
installation action or new public endpoint.

---

## Variations

Each entry changes only the steps named. Choose an axis value once and keep it
consistent - these are global choices, not per-step ones.

### Compile from source

*Advanced / developer. Changes Stage 3 and, if used, Stage 8. Invariants
unaffected.*

The normal path uses a verified OpenTendril release. Compiling from source is an
advanced/developer variation. It is not required to install or run the Stem.

This variation depends on:

- Git
- GNU Make
- Go 1.25.0, matching the `go` directive in the repository's `go.mod`. Install
  Go from the [upstream Go installation instructions](https://go.dev/doc/install).

It also requires an OpenTendril source checkout. The Stem's account needs no
compiler and no source tree.

```bash
# as your own (build) account
git clone https://github.com/opentendril/opentendril.git
cd opentendril
make stem                      # builds cmd/stem/tendril with the project's flags
```

```bash
# [root] hand it over. 0750 and not 0755: no account other than the Stem should
#        run this binary, so no account other than the Stem is given the ability.
install -d -o tendril -g tendril -m 750 /home/tendril/.local/bin
install -o tendril -g tendril -m 750 cmd/stem/tendril /home/tendril/.local/bin/tendril
rm cmd/stem/tendril
```

Do not copy this binary onto a Pollinator-hosting account's PATH, and do not run
`make install` for that account. That target is the single-user full-binary
install. For a governed Pollinator on this variation, install only
`tendril-mcp` from the same checkout:

```bash
# as the ordinary (Pollinator-hosting) account, from the source checkout
make install-mcp-client
```

### The Stem builds its own binary

*Changes Stage 3. Invariants unaffected.*

Give the `tendril` account the source-build dependencies above and its own
source clone - kept separate from any managed checkout, which is reset on every
run. It then builds and installs into its own `~/.local/bin` with no
cross-account handoff. The cost is a compiler and a build path inside the
account you are hardening.

### A system binary location

*Changes Stage 3. Satisfies P5 identically.*

Install to `/usr/local/bin/tendril` owned by `root`, mode `0755`, and update
`ExecStart=` in Stage 7. Both accounts then share one binary, which means both
run the same version - convenient if you want that, and a coupling if you do not.
Watch `$PATH` order: a stale copy in `~/.local/bin` shadows `/usr/local/bin`.

### A user service, or no service at all

*Changes Stage 7. Invariants unaffected.*

`systemctl --user` under the `tendril` account works identically given
`loginctl enable-linger`. Running `tendril serve` in the foreground from
`/home/tendril` is also fine - the control plane is the working directory either
way.

### A service state directory instead of a home

*Changes Stages 1, 3, 4 and 7. Invariants unaffected.*

Set the account's home to `/var/lib/tendril` if you prefer the Filesystem
Hierarchy Standard placement for service state. Managed checkouts and Pollinator
workspaces follow the home, so they move with it, and `WorkingDirectory=` must
match. Rootless containers still need a real user session.

### Firecracker instead of rootless containers

*Changes Stage 2. Satisfies P2.*

The Firecracker provider needs only `/dev/kvm`, whose group is not
root-equivalent, and bounds disk throughput by construction - which rootless
Docker does not. Configure the provider instead of installing a rootless daemon.

### A single principal (the Stem runs as you)

*Removes Stages 1, 2 and 9; changes 3 through 7.*

The first-party installer in local mode is the usual path for this posture
([GUIDE-INSTALL-QUICK.md](./GUIDE-INSTALL-QUICK.md)). It places `tendril` at
`~/.local/bin/tendril` and does not claim the governed boundary.

Installing into a repository checkout and running `tendril serve` there is the
same posture. Setup takes minutes and everything works, including `tendril mcp`
over stdio. That in-process MCP path is the single-user client. A governed
installation uses `tendril-mcp` instead and does not put the full binary on the
Pollinator account's PATH.

**This fails P1, P2 and P3.** The Stem's credentials, its grants and its issued
credential store all sit in a directory your own account owns. A Pollinator
running as you can read the git credential and use it directly - without asking
the Stem and without appearing in the audit lane - and can rewrite the grants
meant to constrain it. Grants and audit still record intent and catch accidents.
They do not constrain a caller that chooses otherwise.

That is a reasonable trade when you are the only caller. It stops being one when
you are not. `tendril hardiness` will report it accurately, and that report is
correct rather than a failure.

If you run this way inside a checkout, confirm the control-plane files are
ignored by git before committing anything:

```bash
git check-ignore -v .tendril/api-key .tendril/pollinators.json .tendril/grants.yaml
```

---

## Moving from a single principal to a separate one

Install the governed posture, then decommission the single-principal runtime -
do not relocate its control plane.

The configuration has to change anyway (`checkout: mode: path` stops working,
workspaces relocate), and moving a private key does not un-expose it: `mv`
changes who owns a file and says nothing about who has already copied it.

> [!CAUTION]
> **Do not delete a repository's `.tendril/` directory.** In a development
> checkout it holds tracked content - genome, genotypes, sequences - beside
> ignored runtime state. Removing it destroys part of the working tree. The
> user-level `~/.tendril` is the one that goes.

**1. Stop any Stem still running as the ordinary account.** A leftover process
or unit that still serves as that account competes for the configured local Stem
port (18881 on new installations; possibly 8080 on an older installation) and can
start an ungoverned Stem beside the governed one. Do not disable `tendril.service` -
that unit belongs to the governed Stem.

```bash
# as the ordinary account - stop a foreground Stem in this session
# Ctrl-C the `tendril serve` process if it is running

# [root] list units if a leftover system unit still starts a Stem as this
# account; disable only that leftover unit, not tendril.service
systemctl list-units --type=service --all
```

**2. Revoke credentials**, so one dies even if a copy survives:

```bash
# from the directory the single-principal Stem actually ran in
tendril pollinator list
tendril pollinator revoke --pollen <each listed pollen>
```

**3. Remove the user-level control plane**, where the private key lives:

```bash
ls -la ~/.tendril/                        # look before deleting
shred -u ~/.tendril/*.pem
rm -rf ~/.tendril
```

**4. Remove the ordinary account's full `tendril` executable**, so nothing on
`$PATH` starts an ungoverned Stem. A governed Pollinator-hosting account uses
`tendril-mcp`, not `tendril`.

```bash
which -a tendril
```

**5. Clear runtime state from the development checkout** - ignored files only,
leaving tracked files intact:

```bash
git status --short --ignored .tendril     # confirm what is ignored
rm -f .tendril/api-key .tendril/pollinators.json .tendril/grants.yaml
git status --short                        # must show no deleted tracked files
```

**6. Rotate the credential.** Regenerate the private key at GitHub and install
the new one per Stage 5.

**Check:** `command -v tendril` prints nothing. `test -r` on
`/home/tendril/.tendril/api-key` and `/home/tendril/.tendril/pollinators.json`
fails. A leftover `tendril` on this account's PATH is a single-principal
remainder: from `$HOME`, `tendril hardiness` must report no readable credential
files.

---

## Day-to-day

**You made a change.** Push it; the Stem picks it up on its next run.

**The Stem made a change.** Review it from your clone:

```bash
git fetch origin
git diff main...origin/<branch>
```

**Inspect what the Stem did** - read-only, as the Stem:

```bash
sudo -u tendril -i
cd ~/.tendril/substrates/myrepo && git log --oneline -5 && git status
```

**After anything that touches the installation**, run hardiness as the Stem:

```bash
sudo -u tendril -i tendril hardiness
```

A governed Pollinator-hosting account has no full `tendril` binary. From that
account, `command -v tendril` should still print nothing, and `test -r` on
`/home/tendril/.tendril/api-key` and `/home/tendril/.tendril/pollinators.json`
should fail. A leftover `tendril` on this account's PATH is how credential
material in `$HOME` still surfaces: from there, run `tendril hardiness`.

---

## What this does not do

* **It does not stop the Botanist.** Whoever administers the machine can become
  the Stem's user. The boundary is against the accounts that host Pollinators.
* **It does not replace network perimeter controls.** The primary REST listener
  binds loopback by default (`TERROIR_HOST` unset → `127.0.0.1`). The optional
  `TENDRIL_LOCAL_SOCKET` is local transport for the same authenticated mux; it
  is not a trust boundary. Remote Pollinator traffic uses the Stem-terminated
  HTTPS listener configured by `TENDRIL_REMOTE_LISTEN_ADDR`,
  `TENDRIL_REMOTE_TLS_CERT`, and `TENDRIL_REMOTE_TLS_KEY`. That listener does
  not change the standalone Gateway's bind or `GATEWAY_PORT`. Use ordinary
  network controls to restrict reachability of the HTTPS listener. Remote
  Pollinator roots are mint-only; governed data requests use access tokens and
  current Stem-owned grants.

---

## Related documents

* [GUIDE-INSTALL-QUICK.md](./GUIDE-INSTALL-QUICK.md) - short public installation
  entrypoint (local/evaluation and governed).
* [GUIDE-GIT-CONNECTION.md](./GUIDE-GIT-CONNECTION.md) - connection postures,
  signing, and what each grant operation-class permits.
* [GUIDE-HOST-TENDRIL.md](./GUIDE-HOST-TENDRIL.md) - running a Tendril directly on the Stem
  host to reach locally authenticated command-line tools.
* [GUIDE-POLLINATOR-INTEGRATION.md](./GUIDE-POLLINATOR-INTEGRATION.md) - client
  configuration per Pollinator.
