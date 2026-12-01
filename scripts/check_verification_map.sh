#!/usr/bin/env bash
# Verification-map guard (read-only).
#
# The map is a derived projection, so this checks only that it still describes
# this tree: structural damage or an entry pointing at a node that no longer
# exists fails the build. Coverage gaps are printed and allowed, because a
# partially mapped project is a legitimate in-flight state.
#
# A missing map is also a failure here: for this repository the map is
# committed state, like a lockfile.
set -euo pipefail

VERSION="v0.0.1"
while [ $# -gt 0 ]; do
  case "$1" in
    --version) VERSION="${2:?--version needs a value}"; shift 2 ;;
    --version=*) VERSION="${1#--version=}"; shift ;;
    *) VERSION="$1"; shift ;;
  esac
done
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [ -n "${BEACON_BIN:-}" ]; then
  BEACON="$BEACON_BIN"
else
  TMP="$(mktemp -d)"
  trap 'rm -rf "$TMP"' EXIT
  BEACON="$TMP/beacon"
  go build -o "$BEACON" ./cmd/beacon
fi

MAP="$ROOT/docs/beacon/$VERSION/verifymap/map.json"
if [ ! -f "$MAP" ]; then
  echo "verification-map: missing $MAP" >&2
  exit 1
fi

"$BEACON" verify map lint --project "$ROOT" --version "$VERSION"
# The plan must stay a valid document even while leaves are unplanned.
"$BEACON" verify map plan --project "$ROOT" --version "$VERSION" --json >/dev/null
echo "verification-map: ok ($VERSION)"
