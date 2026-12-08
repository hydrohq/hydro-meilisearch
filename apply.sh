#!/usr/bin/env bash
# Usage: ./apply.sh /path/to/hydrogo-checkout [--build]
#
# Applies the official Meilisearch sync & search proxy module onto a HydroGo checkout.
# Build with `-tags hydromeilisearch`.
set -euo pipefail
target="${1:?path to a HydroGo checkout}"
here="$(cd "$(dirname "$0")" && pwd)"
[ -f "$target/go.mod" ] || { echo "not a HydroGo checkout: $target"; exit 1; }

mkdir -p "$target/modules/search/meilisearch"
rsync -a --exclude .git --exclude README.md --exclude apply.sh --exclude LICENSE "$here/meilisearch/" "$target/modules/search/meilisearch/"
cp "$here"/wiring/*.go "$target/cmd/hydro/"

(cd "$target" && go mod tidy)

echo "hydro-meilisearch applied to $target (build with -tags hydromeilisearch)"
if [ "${2:-}" = "--build" ]; then
  (cd "$target" && go build -tags hydromeilisearch -o bin/hydro ./cmd/hydro)
  echo "built $target/bin/hydro"
fi
