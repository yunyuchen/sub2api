#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT_PATH="${1:-/tmp/spool-analytics-linux-amd64}"

echo "[1/3] Building frontend SPA..."
(cd "${ROOT_DIR}/web" && pnpm install --frozen-lockfile && pnpm run typecheck && pnpm run build)

echo "[2/3] Running Go tests..."
(cd "${ROOT_DIR}" && go test ./...)

echo "[3/3] Compiling Linux amd64 single binary -> ${OUT_PATH}"
(cd "${ROOT_DIR}" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "${OUT_PATH}" ./cmd/server)

shasum -a 256 "${OUT_PATH}"
