# Apache License 2.0 Transition and Historical Remediation Plan

This document records the licensing transition baseline, the proportionate
remediation plan for historical distributions, and the coordinated website
update required when OpenTendril cuts its first Apache License 2.0 release.

## 1. Transition baseline

- **Effective licence going forward:** Apache License, Version 2.0 (`LICENSE`).
- **Copyright notice:** `Copyright (c) 2026 Drew Wolrige`.
- **Inbound contributions:** Governed by Section 5 of Apache License 2.0 (see
  `.github/CONTRIBUTING.md`). No CLA, copyright assignment, or dual licensing
  applies.
- **First Apache-licensed release:** The first stable release published from
  or after the merge of the licensing transition commit. Exact release version
  and tag are assigned during normal release preparation.
- **Historical MIT grants:** Releases `v0.1.0` through `v0.5.11` remain
  available under their original MIT License terms. Git history, existing tags,
  and previously published release assets must not be rewritten, moved,
  deleted, or silently replaced.

## 2. Distributed artefact controls (effective at transition)

| Surface | Licensing and notice mechanism |
| --- | --- |
| Repository root | Unmodified Apache 2.0 `LICENSE`, concise `NOTICE` (including both MIT and Apache 2.0 notices for `gopkg.in/yaml.v3`), and `THIRD-PARTY-NOTICES.txt`. |
| Platform archives (`opentendril-<os>-<arch>.tar.gz`) | `tendril` built with selective `gotreesitter` tags (`python`, `javascript`, `typescript`, `tsx`; all MIT), `tendril-mcp` (stdlib + `gopkg.in/yaml.v3`), plus `LICENSE`, `NOTICE`, and `THIRD-PARTY-NOTICES.txt`. |
| Standalone scripts (`install.sh`, `tendril-upgrade.sh`) | Full unmodified Apache License 2.0 text embedded in comment headers so piped or standalone downloads carry the complete licence. Top-level `LICENSE`, `NOTICE`, and `THIRD-PARTY-NOTICES.txt` are also published as checksummed release assets. |
| Greenhouse image (`opentendril-greenhouse-linux-amd64.tar.gz`) | Base images pinned by SHA-256 digest in `ui/Dockerfile`. `/usr/share/licenses/opentendril/` contains `LICENSE`, `NOTICE`, `THIRD-PARTY-NOTICES-UI.txt` (10 MIT prod npm deps), `CORRESPONDING-SOURCE.txt` (three-year written offer and upstream source locations), and build-time generated `alpine-packages.txt`. |

## 3. Proportionate remediation plan for historical distributions

All items below remain **pending an explicit Botanist remediation decision**.
No historical Git history, release tags, or release assets are modified
automatically.

### Affected historical distributions

1. **Full `gotreesitter v0.36.0` grammar set in `v0.3.0` through `v0.5.11` (28 releases):**
   - Release workflows built `./cmd/stem` without selective grammar build tags.
   - Byte-for-byte inspection of published `v0.5.11` `linux/amd64` confirmed all
     206 grammar blobs embedded in `tendril` (0 in `tendril-mcp`), including
     unused upstream grammars licensed under GPL-3.0 (`caddy`, `jq`), conflicting
     GPL-3.0/MIT metadata (`disassembly`), MPL-2.0 (`nim`), and 9 repositories
     missing a root `LICENSE` file.
   - **Prospective cure:** Selective grammar builds exclude all 202 unused blobs
     and all unused external scanners starting with the first Apache 2.0 release.
2. **Missing third-party notices in `v0.1.0` through `v0.5.11` platform archives:**
   - Historical archives contained only `tendril` and `tendril-mcp`, without
     `LICENSE`, `NOTICE`, or MIT/BSD/Apache dependency notices.
   - **Prospective cure:** Every future platform archive and GitHub Release
     includes `LICENSE`, `NOTICE`, and `THIRD-PARTY-NOTICES.txt`.
3. **Greenhouse base-OS corresponding-source offer in `v0.5.0` through `v0.5.11` (12 releases):**
   - Historical `opentendril-greenhouse-linux-amd64.tar.gz` archives
     redistributed unmodified Alpine Linux packages from floating
     `nginxinc/nginx-unprivileged:1.27-alpine` tags (including GPL-2.0, GPL-3.0,
     LGPL-2.1, and MPL-2.0 OS packages) without a bundled written offer or
     package inventory.
   - **Prospective cure:** Digest-pinned base images plus
     `CORRESPONDING-SOURCE.txt` and `alpine-packages.txt` ship inside every
     future Greenhouse archive.

### Recommended proportionate actions (for Botanist decision)

1. **Do not mutate history:** Keep all commits, tags, and published binaries
   intact and downloadable under their original MIT release record.
2. **Append advisory notes to affected GitHub Releases (no asset changes):**
   - On `v0.3.0` through `v0.5.11`, add a brief note pointing operators to the
     first Apache 2.0 release (selective MIT-only grammars + complete notices),
     noting that `v0.3.0` through `v0.5.11` embedded the full `gotreesitter`
     `v0.36.0` registry (referencing `grammars/languages.lock`), and noting
     upstream licence compliance requests can be raised via the repository.
   - On `v0.5.0` through `v0.5.11`, add the corresponding-source availability
     statement for unmodified Alpine Linux and NGINX packages redistributed in
     the Greenhouse image archive (referencing Alpine `aports`, release mirrors,
     and `nginx/docker-nginx-unprivileged`, with a three-year written offer).
3. **Respond promptly to any upstream or operator notice:** If any copyright
   holder raises a concern regarding historical `v0.3.0` through `v0.5.11`
   artefacts, provide prompt written acknowledgement, source pointers, and
   evaluate whether to mark the specific historical asset superseded/deprecated
   in release notes. (Under GPL-3.0 Section 8, prompt cure supports automatic
   reinstatement.)
4. **Update installation guidance recommendation:** Recommend upgrading users
   move to the first Apache 2.0 release once published.

## 4. Website licensing update (`opentendril.com`)

The public website is maintained outside this repository and should be updated
in coordination with the first Apache License 2.0 release:

- Update the site footer licence statement from MIT to Apache License, Version
  2.0 (`Apache-2.0`), with copyright line `Copyright (c) 2026 Drew Wolrige`.
- Link directly to `LICENSE`, `NOTICE`, and `THIRD-PARTY-NOTICES.txt` on the
  OpenTendril GitHub repository.
- Update any download, FAQ, documentation, or legal pages that describe
  OpenTendril's licence to note that releases through `v0.5.11` remain under the
  MIT License while subsequent releases are licensed under Apache License 2.0.
- Verify no stale MIT badge, copyright holder string (`Tendril Authors`), or
  outdated asset-list description remains on live pages after deployment.

## 5. Transition completion checklist

- [ ] Botanist approves Gate C drift review and merges the licensing PR to `main`.
- [ ] GitHub detects the repository licence badge/API identifier as `Apache-2.0`.
- [ ] First Apache 2.0 release is prepared and published through the governed
  `Publish Release` workflow.
- [ ] Post-publication checks verify all 11 release assets, `checksums.txt`,
  5-member platform archives, 4/206 embedded grammar blobs in `tendril`, and
  `/usr/share/licenses/opentendril/*` inside the Greenhouse archive.
- [ ] Botanist decides on historical release-note advisories (Section 3).
- [ ] `opentendril.com` footer and licence references are updated (Section 4).
