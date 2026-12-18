#!/usr/bin/env bash
# Builds the linux/amd64 binary into dist/ for lab/ci's package action. $1 is the
# tag publish.yml just released; it is empty on a pull request and for a merge
# that releases nothing, and the version is then what `git describe` says.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:-}
[[ -n $version ]] || version=$(git describe --tags --always)
rm -rf dist
mkdir dist
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -X github.com/jvanmelckebeke/taxidermist/internal/cli.Version=${version#v}" \
  -o dist/taxidermist ./cmd/taxidermist
dist/taxidermist --version
