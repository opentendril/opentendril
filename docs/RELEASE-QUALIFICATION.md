# Release Candidate Qualification

Candidate qualification is local repository maintenance on the Substrate. It
uses no external service, creates no release, and does not change `VERSION`.
The candidate archives are reviewable Fruit; publication remains a separate
Botanist action.

Build the release-shaped assets from one clean committed source revision into a
private staging directory. Bind the build to the candidate version and full
source SHA, even when that candidate version is one increment ahead of the
committed `VERSION` baseline. Do not edit `VERSION` to label a candidate. The
Go cross-build runs in a read-only `golang:1.26.12` container with networking
disabled, using a disposable module cache staged under `/tmp`; the checkout is
read-only. The Greenhouse image is built in an isolated Docker Buildx stage
with disposable builder state under `/tmp`; that stage fetches the UI's locked
npm dependencies and saves the image locally, never pushing it.

For the v0.5.5 candidate:

```bash
SOURCE_SHA="$(git rev-parse HEAD)"
CANDIDATE_DIST="/tmp/opentendril-v0.5.5-candidate-${SOURCE_SHA}"
CANDIDATE_GOMODCACHE="/tmp/opentendril-go-modcache-${SOURCE_SHA}"
mkdir -m 0700 "${CANDIDATE_DIST}"
mkdir -m 0700 "${CANDIDATE_GOMODCACHE}"
GOMODCACHE="${CANDIDATE_GOMODCACHE}" go mod download
GOMODCACHE="${CANDIDATE_GOMODCACHE}" bash scripts/build-release-candidate.sh 0.5.5 "${SOURCE_SHA}" "${CANDIDATE_DIST}"
bash scripts/qualify-release-candidate.sh "${CANDIDATE_DIST}" 0.5.5 "${SOURCE_SHA}"
```

The builder requires a clean checkout and refuses to overwrite an existing
local `opentendril-greenhouse:0.5.5` image tag or any file in the destination.
The source `VERSION` is read-only throughout.

Run the qualification against that exact checkout and staging directory:

```bash
bash scripts/qualify-release-candidate.sh \
  /path/to/private/dist \
  0.5.5 \
  <full-source-sha>
```

The qualification script:

- requires the checkout `HEAD` to equal the candidate source SHA and confirms
  that `VERSION` is unchanged from that commit;
- invokes `scripts/check-release-artifacts.sh` unchanged, preserving the exact
  release asset set, checksum, archive, and Greenhouse metadata requirements;
- confirms that the candidate installer and administrative upgrade entrypoint
  are byte-identical to their tracked implementations;
- checks the Linux amd64 executable version identities when run on that
  platform; and
- runs `scripts/install-test.sh`, whose disposable host fixtures and command
  shims exercise the production installer, upgrade, admission, rollback, and
  recovery paths without reaching GitHub or mutating the host.

A passing result qualifies the candidate artifacts against the local
regression harness only. It is not a fresh-host or production upgrade
qualification, does not grant release authority, and does not publish any
artifact. Keep the private staging directory and its checksum manifest intact
for the Botanist's independent review and later transfer.
