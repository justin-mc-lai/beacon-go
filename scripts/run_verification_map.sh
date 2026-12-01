#!/usr/bin/env bash
# Execute every drive step in the committed verification map.
#
# The map says how each leaf is proven. This runs those commands for real and
# reports which recipes still hold, so a stale recipe is a failure rather than a
# line nobody rechecked.
#
# It reads only the map and runs only the commands inside it. Every command is
# printed before it runs. Steps that need a browser, a device or a human are
# not in this map; the map is CLI-driven by design.
set -uo pipefail

VERSION="v0.0.1"
ONLY=""
DRY_RUN=0
TIMEOUT=900
while [ $# -gt 0 ]; do
  case "$1" in
    --version) VERSION="${2:?}"; shift 2 ;;
    --only) ONLY="${2:?}"; shift 2 ;;
    --timeout) TIMEOUT="${2:?}"; shift 2 ;;
    --dry-run) DRY_RUN=1; shift ;;
    *) echo "unknown flag: $1" >&2; exit 2 ;;
  esac
done

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
MAP="docs/beacon/$VERSION/verifymap/map.json"
if [ ! -f "$MAP" ]; then
  echo "verification-map run: missing $MAP" >&2
  exit 1
fi

# One line per step: <node_id>\t<entry purpose>\t<action>\t<command>
STEPS="$(python3 - "$MAP" "$ONLY" <<'PY'
import json, sys
path, only = sys.argv[1], sys.argv[2]
doc = json.load(open(path))
for e in doc.get("entries", []):
    nid = e.get("node_id", "")
    if only and only not in nid and only not in e.get("purpose", ""):
        continue
    for step in e.get("drive", {}).get("steps", []):
        print("\t".join([nid, (e.get("purpose", "")[:60]).replace("\t", " "),
                         (step.get("action") or "").replace("\t", " "),
                         step.get("command", "").replace("\t", " ")]))
PY
)"

if [ -z "$STEPS" ]; then
  echo "verification-map run: nothing selected" >&2
  exit 1
fi

total=0
failed=0
failures=""
while IFS=$'\t' read -r node purpose action cmd; do
  [ -z "$node" ] && continue
  total=$((total + 1))
  echo
  echo "== $node :: $action"
  echo "   $cmd"
  if [ "$DRY_RUN" -eq 1 ]; then
    continue
  fi
  start=$(date +%s)
  # macOS has no GNU timeout; perl's alarm is the portable fallback.
  if command -v timeout >/dev/null 2>&1; then
    run_with_limit() { timeout "$TIMEOUT" bash -c "$1"; }
  elif command -v gtimeout >/dev/null 2>&1; then
    run_with_limit() { gtimeout "$TIMEOUT" bash -c "$1"; }
  else
    run_with_limit() { perl -e 'alarm shift; exec @ARGV' "$TIMEOUT" bash -c "$1"; }
  fi
  if run_with_limit "$cmd" >/tmp/vmr-step.log 2>&1; then
    echo "   PASS ($(( $(date +%s) - start ))s)"
  else
    echo "   FAIL ($(( $(date +%s) - start ))s); last lines:"
    tail -5 /tmp/vmr-step.log | sed 's/^/     /'
    failed=$((failed + 1))
    failures="$failures
  $node :: $cmd"
  fi
done <<< "$STEPS"

echo
if [ "$DRY_RUN" -eq 1 ]; then
  echo "verification-map run: dry run, $total steps listed ($VERSION)"
  exit 0
fi
if [ "$failed" -gt 0 ]; then
  echo "verification-map run: $failed of $total steps failed ($VERSION):$failures" >&2
  exit 1
fi
echo "verification-map run: all $total steps passed ($VERSION)"
