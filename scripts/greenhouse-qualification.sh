#!/usr/bin/env bash
# Part of OpenTendril
# SPDX-License-Identifier: Apache-2.0
# Purpose: qualify the packaged Greenhouse against a disposable local Stem.

set -euo pipefail

repo_root="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd -P)"
runner_temp="$(printenv RUNNER_TEMP || true)"
playwright_browsers_path="${PLAYWRIGHT_BROWSERS_PATH:-${HOME:-}/.cache/ms-playwright}"
if [ -z "$runner_temp" ]; then
  runner_temp=/tmp
fi
evidence_dir="$(printenv GREENHOUSE_QUALIFICATION_EVIDENCE_DIR || true)"
if [ -z "$evidence_dir" ]; then
  evidence_dir="$runner_temp/greenhouse-qualification-evidence"
fi
mkdir -p "$evidence_dir"

work_dir="$(mktemp -d "$runner_temp/greenhouse-qualification.XXXXXX")"
home_dir="$work_dir/home"
repository_alpha="$work_dir/substrate-alpha"
repository_beta="$work_dir/substrate-beta"
database="$work_dir/history.db"
stem_binary="$work_dir/tendril"
stem_pid=""
container_name="opentendril-greenhouse-qualification-$$"
api_key=""
mkdir -p "$home_dir/.tendril"

sanitize_log() {
  local input=$1 output=$2
  [ -f "$input" ] || return 0
  python3 - "$api_key" "$input" "$output" <<'PY'
import pathlib
import re
import sys

secret, source, destination = sys.argv[1:]
text = pathlib.Path(source).read_text(encoding="utf-8", errors="replace")
for value in (secret, "botanist-secret-value", "e2e-test-key"):
    if value:
        text = text.replace(value, "<redacted>")
text = re.sub(
    r"(?i)(authorization\s*[:=]\s*bearer\s+)[^\s,;]+",
    r"\1<redacted>",
    text,
)
text = re.sub(r"(?i)(BOTANIST_KEY=)[^\s]+", r"\1<redacted>", text)
text = re.sub(r"(?i)CANARY-VALUE-[A-Za-z0-9-]+", "<redacted>", text)
pathlib.Path(destination).write_text(text, encoding="utf-8")
PY
}

cleanup() {
  local result=$?
  trap - EXIT INT TERM
  set +e
  if docker inspect "$container_name" >/dev/null 2>&1; then
    docker logs "$container_name" >"$work_dir/greenhouse-container.raw" 2>&1
    docker rm -f "$container_name" >/dev/null 2>&1
  fi
  if [ -n "$stem_pid" ] && kill -0 "$stem_pid" >/dev/null 2>&1; then
    kill -TERM "$stem_pid" >/dev/null 2>&1
    for _ in 1 2 3 4 5 6 7 8 9 10; do
      kill -0 "$stem_pid" >/dev/null 2>&1 || break
      sleep 0.2
    done
    kill -KILL "$stem_pid" >/dev/null 2>&1
  fi
  if [ -n "$stem_pid" ]; then
    wait "$stem_pid" >/dev/null 2>&1
  fi
  for log_file in "$work_dir"/*.raw; do
    [ -f "$log_file" ] || continue
    sanitize_log "$log_file" "$evidence_dir/$(basename "$log_file" .raw).log"
  done
  python3 - "$result" "$evidence_dir/qualification-run.json" <<'PY'
import json
import pathlib
import sys

pathlib.Path(sys.argv[2]).write_text(
    json.dumps({"exitCode": int(sys.argv[1]), "outcome": "passed" if sys.argv[1] == "0" else "failed"}, indent=2) + "\n",
    encoding="utf-8",
)
PY
  if [ "$result" -ne 0 ]; then
    printf 'Sanitized qualification logs from failed run:\n' >&2
    for evidence_log in "$evidence_dir"/*.log; do
      [ -f "$evidence_log" ] || continue
      printf '\n--- %s ---\n' "$(basename "$evidence_log")" >&2
      tail -n 100 "$evidence_log" >&2
    done
    if [ -f "$evidence_dir/qualification.json" ]; then
      printf '\n--- qualification.json ---\n' >&2
      cat "$evidence_dir/qualification.json" >&2
    fi
  fi
  if ! rm -rf -- "$work_dir" 2>/dev/null; then
    if ! command -v sudo >/dev/null || ! sudo -n -- rm -rf -- "$work_dir"; then
      printf 'qualification cleanup could not remove its temporary workspace\n' >&2
      result=1
    fi
  fi
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

if ! command -v docker >/dev/null || ! command -v go >/dev/null || ! command -v make >/dev/null; then
  printf 'qualification runner is missing Docker, Go, or Make\n' >&2
  exit 1
fi
if ! command -v timeout >/dev/null || ! command -v curl >/dev/null || ! command -v python3 >/dev/null; then
  printf 'qualification runner is missing timeout, curl, or Python\n' >&2
  exit 1
fi

if timeout --kill-after=10s 10m env -u ANTHROPIC_API_KEY -u OPENAI_API_KEY -u GOOGLE_API_KEY -u XAI_API_KEY -u GITHUB_TOKEN -u GH_TOKEN make test-dev-deploy >"$work_dir/dev-deploy-test.raw" 2>&1; then
  :
else
  result=$?
  exit "$result"
fi

version="$(tr -d '[:space:]' <"$repo_root/VERSION")"
build_tags="grammar_subset grammar_subset_python grammar_subset_javascript grammar_subset_typescript grammar_subset_tsx"
build_ldflags="-s -w -X github.com/opentendril/opentendril/internal/buildinfo.Version=$version+dev"
if timeout --kill-after=10s 10m go build -tags "$build_tags" -ldflags "$build_ldflags" -o "$stem_binary" ./cmd/stem >"$work_dir/stem-build.raw" 2>&1; then
  :
else
  result=$?
  exit "$result"
fi

for repository in "$repository_alpha" "$repository_beta"; do
  name="$(basename "$repository")"
  git init --quiet --initial-branch=main "$repository"
  git -C "$repository" config user.name "Disposable Qualification"
  git -C "$repository" config user.email "disposable-qualification@example.invalid"
  printf 'Disposable Greenhouse qualification Substrate: %s\n' "$name" >"$repository/README.md"
  git -C "$repository" add README.md
  git -C "$repository" commit --quiet -m "Seed disposable qualification Substrate"
done

cat >"$home_dir/.tendril/substrates.yaml" <<EOF
substrates:
  greenhouse-qualification-alpha:
    path: $repository_alpha
    readonly: true
  greenhouse-qualification-beta:
    path: $repository_beta
    readonly: true
EOF

api_key="$(python3 -c 'import secrets; print(secrets.token_hex(32))')"
export HOME="$home_dir"
export TENDRIL_DB_PATH="$database"
export TENDRIL_ENCRYPT_AT_REST=off
export GREENHOUSE_FIXTURE_DATABASE="$database"
export GREENHOUSE_FIXTURE_SUBSTRATE_ALPHA="$repository_alpha"
export GREENHOUSE_FIXTURE_SUBSTRATE_BETA="$repository_beta"
if timeout --kill-after=10s 5m go test -tags greenhouse_qualification ./cmd/stem/internal/historydb -run '^TestWriteGreenhouseQualificationFixture$' -count=1 >"$work_dir/fixture.raw" 2>&1; then
  :
else
  result=$?
  exit "$result"
fi

read -r stem_port gateway_port < <(python3 - <<'PY'
import socket

sockets = []
ports = []
for _ in range(2):
    item = socket.socket()
    item.bind(("127.0.0.1", 0))
    sockets.append(item)
    ports.append(item.getsockname()[1])
print(*ports)
for item in sockets:
    item.close()
PY
)

(
  cd "$home_dir"
  # Active health requires a provider declaration; keep the fixture local-only.
  # This acceptance flow does not invoke inference.
  exec env -i \
    PATH="$PATH" \
    HOME="$home_dir" \
    BOTANIST_KEY="$api_key" \
    LOCAL_INFERENCE_URL=http://127.0.0.1:1 \
    PORT="$stem_port" \
    GATEWAY_PORT="$gateway_port" \
    TERROIR_HOST=127.0.0.1 \
    TENDRIL_DB_PATH="$database" \
    TENDRIL_ENCRYPT_AT_REST=off \
    "$stem_binary" serve
) >"$work_dir/stem.raw" 2>&1 &
stem_pid=$!

stem_ready=0
for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30; do
  if curl --fail --silent --show-error --max-time 2 "http://127.0.0.1:$stem_port/live" >/dev/null 2>&1; then
    stem_ready=1
    break
  fi
  if ! kill -0 "$stem_pid" >/dev/null 2>&1; then
    printf 'temporary Stem exited before becoming ready\n' >&2
    exit 1
  fi
  sleep 1
done
if [ "$stem_ready" -ne 1 ]; then
  printf 'temporary Stem did not become ready within 30 seconds\n' >&2
  exit 1
fi

substrates_payload="$(curl --fail --silent --show-error --max-time 5 \
  -H "Authorization: Bearer $api_key" \
  "http://127.0.0.1:$stem_port/v1/config/substrates")"
python3 -c 'import json,sys; got=set(json.loads(sys.stdin.read())["substrates"]); want={"greenhouse-qualification-alpha","greenhouse-qualification-beta"}; assert got == want, "temporary Stem did not load both disposable Substrates"' <<<"$substrates_payload"

if timeout --kill-after=10s 5m env GREENHOUSE_FIXTURE_HOME="$home_dir" GREENHOUSE_QUALIFICATION_EVIDENCE_DIR="$evidence_dir" go test -tags greenhouse_qualification ./cmd/stem/internal/conductor -run '^TestCreateGreenhouseQualificationPlot$' -count=1 >"$work_dir/plot-fixture.raw" 2>&1; then
  :
else
  result=$?
  exit "$result"
fi

export OT_VERSION="$(tr -d '[:space:]' <"${repo_root}/VERSION")"
export OT_REVISION="$(git -C "$repo_root" rev-parse HEAD)"
export OT_BUILD_KIND=development
if timeout --kill-after=10s 15m docker compose --profile ui-tcp build ui-tcp >"$work_dir/greenhouse-build.raw" 2>&1; then
  :
else
  result=$?
  exit "$result"
fi

if docker run --detach \
  --name "$container_name" \
  --network host \
  --read-only \
  --tmpfs /tmp \
  --tmpfs /etc/nginx/conf.d:uid=101,gid=101,mode=0755 \
  --cap-drop ALL \
  --security-opt no-new-privileges:true \
  --env STEM_TRANSPORT=tcp \
  --env STEM_HOST=127.0.0.1 \
  --env STEM_PORT="$stem_port" \
  --env STEM_GATEWAY_PORT="$gateway_port" \
  opentendril-ui:latest >"$work_dir/greenhouse-start.raw" 2>&1; then
  :
else
  result=$?
  exit "$result"
fi

greenhouse_ready=0
for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30; do
  if curl --fail --silent --show-error --max-time 2 http://127.0.0.1:8080/ >/dev/null 2>&1; then
    greenhouse_ready=1
    break
  fi
  if ! docker inspect --format '{{.State.Running}}' "$container_name" 2>/dev/null | grep -q true; then
    printf 'packaged Greenhouse container exited before becoming ready\n' >&2
    exit 1
  fi
  sleep 1
done
if [ "$greenhouse_ready" -ne 1 ]; then
  printf 'packaged Greenhouse did not become ready within 30 seconds\n' >&2
  exit 1
fi

if (
  cd "$repo_root/ui"
  GREENHOUSE_QUALIFICATION_BASE_URL=http://127.0.0.1:8080 \
  GREENHOUSE_QUALIFICATION_API_KEY="$api_key" \
  GREENHOUSE_QUALIFICATION_EVIDENCE_DIR="$evidence_dir" \
  PLAYWRIGHT_BROWSERS_PATH="$playwright_browsers_path" \
    timeout --kill-after=10s 12m npx playwright test tests/greenhouse-qualification.spec.ts tests/greenhouse-qualification-delete.spec.ts
) >"$work_dir/packaged-greenhouse-test.raw" 2>&1; then
  :
else
  result=$?
  exit "$result"
fi
