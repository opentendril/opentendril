# Quick install

Two postures. They are not interchangeable.

**Local / evaluation** is LOCAL / SINGLE-PRINCIPAL. The Stem runs as this
account. It does not claim the governed boundary.

**Governed** is a separately owned Stem. Fresh governed installation admits
Ubuntu 24.04 LTS and Ubuntu 26.04 LTS on the matrix below. Ubuntu 24.04 LTS
is qualified. Ubuntu 26.04 LTS is not qualified until a fresh-host record
exists. WSL and macOS are not governed. An
existing governed Ubuntu host may be eligible for `--governed-upgrade`
outside that matrix only after a read-only proof of the current governed
posture. That is not fresh-install qualification.

The deeper hardened/manual reference: invariants, rationale, the full
procedure, variations, and troubleshooting - is
[GUIDE-INSTALL.md](./GUIDE-INSTALL.md). This page does not repeat those
topics.

## Platforms

**Local / evaluation**

- Linux amd64
- Linux arm64
- WSL2 amd64
- WSL2 arm64
- macOS Intel
- macOS Apple Silicon

**Governed**

- Ubuntu 24.04 LTS, apt suite `noble` (qualified)
- Ubuntu 26.04 LTS, apt suite `resolute` (admitted; not qualified until a fresh-host record exists)
- Linux amd64
- systemd
- rootless Docker

## Local / evaluation

This path requires no repository checkout, Go, or Make. It installs the full
`tendril` executable at `~/.local/bin/tendril`. It is not a governed
installation.

```bash
curl -fsSL \
  https://github.com/opentendril/opentendril/releases/latest/download/install.sh \
  | sh
```

If the installer says `~/.local/bin` is not on PATH, add it for this shell as
printed.

Then only this initialization sequence:

```bash
tendril hardiness
tendril init
```

`tendril hardiness` reports; it does not gate. After `tendril init`, the first
session is [GUIDE-QUICKSTART.md](./GUIDE-QUICKSTART.md).

## Governed

Download `install.sh` and `checksums.txt` from the governed release below,
verify the installer against the checksum file, then run it with
administrative authority. Name your ordinary account explicitly, not `root`
or `tendril`. The installer's `--pollinator-user` option names that ordinary
account for the operating-system boundary; it does not create a Pollinator
identity or credential.

Do **not** pipe the installer into `sudo sh`.

```bash
RELEASE=v0.5.10
curl -fsSL -o install.sh \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/install.sh"
curl -fsSL -o checksums.txt \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/checksums.txt"
grep 'install.sh$' checksums.txt | sha256sum -c
```

Read the verified `install.sh` before privileged execution. Then:

```bash
RELEASE=v0.5.10
sudo sh install.sh \
  --governed \
  --pollinator-user <ordinary-user> \
  --version "${RELEASE}"
```

The installer verifies and installs the governed host components, including
the stopped Stem service and optional Greenhouse. It does not run `tendril init`
or start the Stem. Complete provider and Git/Substrate configuration as the
Stem, from `/home/tendril`.

An LLM is required before `tendril init`. Local
[Ollama](https://ollama.com) is the worked default. A clean machine does not
include it.

**If using local Ollama**, install it from the
[public Linux instructions](https://docs.ollama.com/linux) and pull the
default local model:

```bash
# [root] local Ollama only
curl -fsSL https://ollama.com/install.sh | sh
```

```bash
# local Ollama only
sudo -u tendril -H bash -lc 'ollama pull llama3.2'
```

**If using a cloud provider**, do not install Ollama and do not pull a
model. Have a supported credential ready for the wizard (Anthropic, OpenAI,
xAI, or Google).

The wizard detects a running Ollama instance at `localhost:11434` - including
one with no models pulled yet - and defaults to fully local inference. If none
is reachable, it asks for a cloud provider and its key.

Both paths create `/home/tendril/.env` before the wizard. `tendril init`
writes to `~/.tendril/.env` when no `./.env` exists, and the Stem reads
`./.env`. These commands are safe if the installer already created the file.

```bash
sudo -u tendril -H bash -lc 'touch /home/tendril/.env && chmod 600 /home/tendril/.env'

sudo -u tendril -H bash -lc 'cd /home/tendril && export DOCKER_HOST=unix:///run/user/$(id -u tendril)/docker.sock && /home/tendril/.local/bin/tendril init'

sudo -u tendril -H bash -lc 'cd /home/tendril && /home/tendril/.local/bin/tendril hardiness'
```

The wizard configures the LLM provider. Next configure the Stem's Git identity
and repository connection, add the named Substrate, and verify it. Stage 5 of
[GUIDE-INSTALL.md](./GUIDE-INSTALL.md) gives the supported GitHub App and
fine-grained PAT procedures. Verification requires a usable Git base; if the
repository is empty, follow the bootstrap instructions there. The Botanist's
Greenhouse path does not require a Pollinator credential, access token, or
DelegationGrant.

When the provider and Substrate are ready, start the configured Stem:

```bash
# [root]
systemctl enable --now tendril
curl --fail --silent http://127.0.0.1:18881/health
```

Start the separate, optional installed Greenhouse and ask its wrapper for the
fixed local address:

```bash
sudo /usr/local/sbin/opentendril-greenhouse start
sudo /usr/local/sbin/opentendril-greenhouse address
```

The address is `http://127.0.0.1:4173`. When the Stem generated its Botanist
key, an administrator deliberately displays the protected value for the
Botanist to copy into onboarding:

```bash
sudo -u tendril -H cat /home/tendril/.tendril/api-key
```

If `BOTANIST_KEY` was configured explicitly, hand off that configured value
instead. Then select the verified Substrate, enter a meaningful task, start
work, observe the separate execution and verification outcomes, and review the
reported Git Fruit. Normal Greenhouse work does not collect a verifier
executable or argv. Follow the ordered
[Greenhouse first-use path](./GUIDE-QUICKSTART.md#first-governed-work-through-greenhouse).
The default branch stays unchanged until the Botanist separately accepts and
merges the Fruit. Pollinator, REST, and MCP instructions remain available for
delegated integrations in the detailed guide.

## Remote-git

Remote-git is a governed Git Stem. It uses the protected `tendril` principal,
the existing remote HTTPS Pollinator listener, and the existing Stem Core Git
capabilities. It does not install Docker, start a Sprout, require an LLM
configuration, or create a local Pollinator-hosting account. Ubuntu 24.04 LTS
and Ubuntu 26.04 LTS are admitted. Ubuntu 26.04 LTS is not qualified until a
fresh-host record exists.

Do **not** pipe the installer into `sudo sh`. Do **not** pass
`--pollinator-user`.

Production installation uses the same verified installer and the same
`RELEASE` pin as governed installation. This release supports
`--governed-remote-git` and `--governed-remote-git-upgrade`. The installer
verifies that release the same way as governed installation and refuses it
when the tendril binary does not enforce remote-git execution denial.

```bash
# Same RELEASE pin as governed installation above.
sudo sh install.sh \
  --governed-remote-git \
  --version "${RELEASE}"
```

Staged qualification is not a production installation. It runs a candidate
binary built from one exact source commit, after the checksum of that binary
is checked. It does not relax published-release checks, and it does not
substitute an older binary for the implementation being qualified.

The installer does not run `tendril init` and does not start the Stem. After
it finishes, configure `TENDRIL_REMOTE_LISTEN_ADDR`, `TENDRIL_REMOTE_TLS_CERT`,
and `TENDRIL_REMOTE_TLS_KEY`, then place Stem-owned Git credentials and a
DelegationGrant for the remote Pollinator. Git operation classes stay in the
existing Core registry. Execution capabilities are refused by the Stem even
when an older grant names them. See
[GUIDE-GIT-CONNECTION.md](./GUIDE-GIT-CONNECTION.md).

## Upgrade

Use the same verified installer and release pin as governed installation. Name
the ordinary Pollinator-hosting account. Do **not** pipe the installer into
`sudo sh`.

`--governed-upgrade` upgrades an existing governed Ubuntu host. It does not
qualify that host for a fresh `--governed` installation. Fresh governed
installation admits Ubuntu 24.04 LTS and Ubuntu 26.04 LTS, linux/amd64,
systemd, and rootless Docker. Ubuntu 26.04 LTS is not qualified until a
fresh-host record exists. If the installer cannot prove the existing governed
posture, it fails closed before changing protected host state.

```bash
# [root] Linux amd64 - same RELEASE pin as governed installation above.
curl -fsSL -o install.sh \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/install.sh"
curl -fsSL -o checksums.txt \
  "https://github.com/opentendril/opentendril/releases/download/${RELEASE}/checksums.txt"
grep 'install.sh$' checksums.txt | sha256sum -c || exit 1

sudo sh install.sh \
  --governed-upgrade \
  --pollinator-user <ordinary-user> \
  --version "${RELEASE}"
```

A remote-git host uses `--governed-remote-git-upgrade` and does not take
`--pollinator-user`. Use the same `RELEASE` pin. The installer refuses the
release when the tendril binary does not enforce remote-git execution denial.

```bash
# Same RELEASE pin as governed installation above.
sudo sh install.sh \
  --governed-remote-git-upgrade \
  --version "${RELEASE}"
```

That upgrade preserves credentials, grants, managed Substrates, workspaces,
and the recorded posture. It fails closed when the posture is missing or
ambiguous. The full governed upgrade does not run `tendril init` and does not
reinitialize durable Stem state. A recognized `/etc/systemd/system/tendril.service` is
migrated; a modified or otherwise ambiguous `/etc` unit fails closed. See
[GUIDE-INSTALL.md](./GUIDE-INSTALL.md) for the ownership model, fail-closed
cases, and how restoration is reported if a step fails.
