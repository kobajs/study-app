#!/usr/bin/env bash
# Falha se o código gerado no disco não bate com o que `make gen` produz
# a partir de api/openapi.yaml e backend/db/. Deixa os arquivos regenerados.
set -euo pipefail
cd "$(dirname "$0")/.."

generated=(
  backend/internal/store
  backend/internal/httpapi/api.gen.go
  backend/internal/httpapi/stubs.go
  frontend/src/api/schema.d.ts
)

before=$(mktemp -d)
trap 'rm -rf "$before"' EXIT
for p in "${generated[@]}"; do
  mkdir -p "$before/$(dirname "$p")"
  cp -R "$p" "$before/$p"
done

make --no-print-directory gen >/dev/null

stale=0
for p in "${generated[@]}"; do
  if ! diff -r -q "$before/$p" "$p" >/dev/null; then
    echo "stale generated code: $p" >&2
    stale=1
  fi
done
if [ "$stale" = 1 ]; then
  echo "Generated code was out of date and has been regenerated; review and commit it." >&2
  exit 1
fi
echo "generated code is up to date"
