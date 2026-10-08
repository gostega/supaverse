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
# finding about the estimator (DESIGN.md, First findings) and is reported,
# not an error; only exit 2 fails this script. --dry-run keeps the harness
# from writing backtest_result.json into the bundle: that file belongs to
# the consumer, and a bundle is immutable.
set -uo pipefail
bundle=${1:-bundles/toy-gateway}
br=${BLAST_RADIUS:-../blast-radius}
if [ ! -f "$br/core/backtest_cli.py" ]; then
  echo "blast-radius with core/backtest_cli.py not found at $br (set BLAST_RADIUS)" >&2
  exit 2
fi
case "$bundle" in /*) abs=$bundle ;; *) abs=$PWD/$bundle ;; esac
status=0
for side in registers observed; do
  echo "══ $side ═══════════════════════════════════════════════════"
  (cd "$br" && python3 -m core.backtest_cli "$abs/$side" --dry-run)
  rc=$?
  case $rc in
    0) echo "→ $side: harness PASSED" ;;
    1) echo "→ $side: harness FAILED the declared tolerance (a finding, see above)" ;;
    *) echo "→ $side: harness could not run (exit $rc)" >&2; status=1 ;;
  esac
done
exit $status
