#!/usr/bin/env bash

# Copyright 2022 Chainguard, Inc.
# SPDX-License-Identifier: Apache-2.0

set -o errexit
set -o nounset
set -o pipefail

REPO_ROOT_DIR=$PWD/$(dirname "$0")/..

echo === Tidying up for Golang
go mod tidy

echo === Generating for Golang
# Every directive writes only inside its own package's directory and reads no
# generated file, so packages regenerate side by side. A directive that breaks
# either rule must run on its own, before or after this.
# go generate sets the generate build tag, so a package may have only files
# that need it. Without the tag go list would leave that package out.
go list -e -find -tags=generate ./... | xargs -n 2 -P 8 go generate

# Make sure our dependencies are up-to-date
${REPO_ROOT_DIR}/hack/update-deps.sh
