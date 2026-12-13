#!/bin/sh
# Needs Go, Node, GTK 3 and WebKitGTK 4.1.
set -eu
cd "$(dirname "$0")/.."
(cd frontend && npm ci && npm run build)
go test ./internal/... ./cmd/...
go build -tags desktop,production,webkit2_41 -trimpath -ldflags "-s -w" -o build/bin/betterplay .
go build -trimpath -ldflags "-s -w" -o build/bin/betterplay-helper ./cmd/betterplay-helper
# Static, because Steam starts it with its own library path.
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o build/bin/betterplay-run ./cmd/betterplay-run
