# Part of OpenTendril
# SPDX-License-Identifier: Apache-2.0
#
# OS of OT — Command Center UI front (optional, isolated, containerized).
#
# Multi-stage build: Node compiles the static bundle, then a minimal
# unprivileged nginx serves it AND reverse-proxies the Stem's API surface
# (/v1, /health, /ws) — giving the browser a single origin with no CORS
# anywhere. See ui/nginx/default.conf.template.
#
# Local default transport is the Stem Unix socket at
# /var/lib/opentendril-transport/stem.sock. The Stem stays headless: this image is a
# peer surface, never a dependency. `docker compose --profile ui up` is
# the intended entrypoint — no local Node/npm required.

# ---- Stage 1: build ui/dist ------------------------------------------------
FROM node:22-alpine@sha256:83d923b3c7447fd998cbada9d918d67f64efc7375a104f4ce681f0e8cd496400 AS build
ARG OT_VERSION
ARG OT_REVISION
ARG OT_BUILD_KIND=development
ENV OT_VERSION=${OT_VERSION} \
    OT_REVISION=${OT_REVISION} \
    OT_BUILD_KIND=${OT_BUILD_KIND} \
    OT_DOCUMENTATION_SOURCE_ROOT=/source
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY tsconfig.json vite.config.ts index.html documentation-manifest.txt ./
COPY scripts ./scripts
COPY src ./src
COPY --from=root README.md GLOSSARY.md CAPABILITIES.md ARCHITECTURE.md SYNTHETIC-TAXONOMY.md VERSION /source/
COPY --from=root docs/GUIDE-QUICKSTART.md docs/GREENHOUSE.md /source/docs/
RUN npm run build

# ---- Stage 2: unprivileged static server + reverse proxy -------------------
# nginxinc/nginx-unprivileged runs as non-root (uid 101), listens on 8080,
# and keeps pid/cache under /tmp — which lets the container run with a
# read-only root filesystem (see the `ui` service in docker-compose.yml).
FROM nginxinc/nginx-unprivileged:1.27-alpine@sha256:65e3e85dbaed8ba248841d9d58a899b6197106c23cb0ff1a132b7bfe0547e4c0

ARG OT_VERSION
ARG OT_REVISION
ARG OT_BUILD_KIND=development

LABEL org.opencontainers.image.title="OpenTendril Greenhouse" \
      org.opencontainers.image.description="OpenTendril web UI (Apache-2.0); base OS packages retain upstream licenses (see /usr/share/licenses/opentendril/CORRESPONDING-SOURCE.txt)" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.version="${OT_VERSION}" \
      org.opencontainers.image.revision="${OT_REVISION}" \
      org.opentendril.greenhouse.build-kind="${OT_BUILD_KIND}"

# The entrypoint renders /etc/nginx/templates/*.template with envsubst.
# Restrict substitution to STEM_* so nginx's own $variables are untouched.
ENV NGINX_ENVSUBST_FILTER="^STEM_"
ENV STEM_TRANSPORT=unix \
    STEM_SOCKET=/var/lib/opentendril-transport/stem.sock \
    STEM_HOST= \
    STEM_PORT=18881 \
    STEM_GATEWAY_PORT=9090

COPY nginx/default.conf.template /etc/nginx/templates/default.conf.template
COPY --chmod=755 nginx/15-stem-transport.sh /docker-entrypoint.d/15-stem-transport.sh
COPY --chmod=755 nginx/30-check-bind.sh /docker-entrypoint.d/30-check-bind.sh
COPY --from=build /app/dist /usr/share/nginx/html
COPY --from=root LICENSE /usr/share/licenses/opentendril/LICENSE
COPY --from=root NOTICE /usr/share/licenses/opentendril/NOTICE
COPY THIRD-PARTY-NOTICES.txt /usr/share/licenses/opentendril/THIRD-PARTY-NOTICES-UI.txt
COPY UPSTREAM-OS-LICENSES.txt /usr/share/licenses/opentendril/UPSTREAM-OS-LICENSES.txt
COPY CORRESPONDING-SOURCE.txt /usr/share/licenses/opentendril/CORRESPONDING-SOURCE.txt
USER 0
RUN awk -F: ' \
      BEGIN { print "package\tversion\torigin\tlicense\turl\tmaintainer" } \
      $1 == "P" { p = substr($0, 3) } \
      $1 == "V" { v = substr($0, 3) } \
      $1 == "o" { o = substr($0, 3) } \
      $1 == "L" { l = substr($0, 3) } \
      $1 == "U" { u = substr($0, 3) } \
      $1 == "m" { m = substr($0, 3) } \
      /^$/ { if (p != "") printf "%s\t%s\t%s\t%s\t%s\t%s\n", p, v, o, l, u, m; p = v = o = l = u = m = "" } \
      END { if (p != "") printf "%s\t%s\t%s\t%s\t%s\t%s\n", p, v, o, l, u, m } \
    ' /lib/apk/db/installed > /usr/share/licenses/opentendril/alpine-packages.txt \
    && chmod 644 /usr/share/licenses/opentendril/alpine-packages.txt
USER 101

EXPOSE 8080
