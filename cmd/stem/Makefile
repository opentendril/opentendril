# Copyright (c) 2026 Drew Wolrige
# SPDX-License-Identifier: Apache-2.0
# Purpose: Local Makefile for the Tendril CLI (Stem).
#
# cmd/stem is part of the root github.com/opentendril/opentendril module — do NOT
# `go mod init` here; a nested go.mod would shadow the root module and break
# every build. Prefer `make sprout` / `make install` from the repo root.

.PHONY: build clean

STEM_BUILD_TAGS := grammar_subset grammar_subset_python grammar_subset_javascript grammar_subset_typescript grammar_subset_tsx

build:
	go build -tags "$(STEM_BUILD_TAGS)" -o tendril-cli .

clean:
	rm -f tendril-cli
