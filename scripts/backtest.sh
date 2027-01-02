#!/usr/bin/env bash
# Run blast-radius's backtest harness over a bundle, on the answer key
# (registers/) and on the degraded copy (observed/). Each side carries the
# harness's inputs beside its registers: incidents.json (the truth as
# `actual`) and backtest_tolerance.json (declared in the world spec).
# Needs a blast-radius checkout at the pinned commit
# (export/schema/blastradius/PIN): $BLAST_RADIUS or ../blast-radius.
#
#   scripts/backtest.sh [bundle-dir]
#
# The harness exits 0 on pass, 1 on fail, 2 when it cannot run. A fail is a
# finding about the estimator (docs/design.md, First findings) and is reported,
# not an error. Only a run that printed its verdict counts as a fail: an
# uncaught Python exception also exits 1, and that is an error here, as is
# exit 2. --dry-run keeps the harness from writing backtest_result.json into
# the bundle: that file belongs to the consumer, and a bundle is immutable.
#
# A world without a `backtest` block gives a bundle with no tolerance file,
# and the harness refuses to run without one (exit 2), so this script fails
# for such a world by design.
set -uo pipefail
bundle=${1:-bundles/toy-gateway}
br=${BLAST_RADIUS:-../blast-radius}
if [ ! -f "$br/core/backtest_cli.py" ]; then
  echo "blast-radius with core/backtest_cli.py not found at $br (set BLAST_RADIUS)" >&2
  exit 2
fi
case "$bundle" in /*) abs=$bundle ;; *) abs=$PWD/$bundle ;; esac
# printed LINE: true when the harness output contains a line starting with
# LINE. Plain string matching, not `printf | grep -q`: grep -q stops at the
# first match and closes the pipe, and under pipefail the writer's broken
# pipe would turn a verdict that is there into "could not run".
printed() {
  case $'\n'"$out" in
    *$'\n'"$1"*) return 0 ;;
  esac
  return 1
}
status=0
for side in registers observed; do
  echo "══ $side ═══════════════════════════════════════════════════"
  out=$(cd "$br" && python3 -m core.backtest_cli "$abs/$side" --dry-run 2>&1)
  rc=$?
  printf '%s\n' "$out"
  if [ $rc -eq 0 ] && printed 'Backtest PASSED'; then
    echo "→ $side: harness PASSED"
  elif [ $rc -eq 1 ] && printed 'Backtest FAILED'; then
    echo "→ $side: harness FAILED the declared tolerance (a finding, see above)"
  else
    echo "→ $side: harness could not run (exit $rc)" >&2; status=1
  fi
done
exit $status
