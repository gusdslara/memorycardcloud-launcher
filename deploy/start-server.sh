#!/bin/sh
set -eu
: "${CATALOG_BUILD_ROOT:=/data/robots}"
export CATALOG_BUILD_ROOT
mkdir -p "$CATALOG_BUILD_ROOT"
# Refresh the tools on deployment, keeping discovery results between runs.
if ! cmp -s /opt/bots/.version "$CATALOG_BUILD_ROOT/.version"; then
  cp -a /opt/bots/. "$CATALOG_BUILD_ROOT/"
fi
exec /app/memorycard-api
