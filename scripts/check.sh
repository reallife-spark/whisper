#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../06_Projects/voice-bridge"

go test ./...
go vet ./...

unformatted="$(git ls-files '*.go' | xargs -r gofmt -l)"
if [ -n "$unformatted" ]; then
  echo "gofmt needed:" >&2
  echo "$unformatted" >&2
  exit 1
fi
