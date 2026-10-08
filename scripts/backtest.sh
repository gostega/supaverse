#!/usr/bin/env bash
# Run blast-radius over a bundle and compare with the truth, for every
# incident, on the answer key (registers/) and on the degraded copy
# (observed/). Needs a blast-radius checkout: $BLAST_RADIUS or ../blast-radius.
# Exits non-zero only when a step fails to run; the verdicts are findings.
#
#   scripts/backtest.sh [bundle-dir]
set -euo pipefail
bundle=${1:-bundles/toy-gateway}
br=${BLAST_RADIUS:-../blast-radius}
if [ ! -f "$br/core/exposure_cli.py" ]; then
  echo "blast-radius not found at $br (set BLAST_RADIUS)" >&2
  exit 2
fi
metric=$(python3 -c "import yaml,sys; print(yaml.safe_load(open('$bundle/world.yaml'))['spec']['metric'])" 2>/dev/null \
  || grep -m1 '^  metric:' "$bundle/world.yaml" | awk '{print $2}')
status=0
for inc in "$bundle"/incidents/*.json; do
  id=$(basename "$inc" .json)
  for regs in registers observed; do
    # observed/ carries its own (possibly shifted) incident record: the
    # engine under test only ever sees observed/.
    src=$inc
    [ "$regs" = observed ] && src="$bundle/observed/incidents/$id.json"
    service=$(python3 -c "import json; print(json.load(open('$src'))['service'])")
    from=$(python3 -c "import json; print(json.load(open('$src'))['window']['start'])")
    to=$(python3 -c "import json; print(json.load(open('$src'))['window']['end'])")
    if [ -z "$service" ]; then
      echo "$id on $regs: fault is beyond the observer's registers; skipped"
      continue
    fi
    out=$(mktemp)
    (cd "$br" && python3 -m core.exposure_cli "$OLDPWD/$bundle/$regs" --service "$service" \
        --from "$from" --to "$to" --metric "$metric" --json) > "$out"
    echo "── $regs ──────────────────────────────────────────────"
    python3 scripts/compare.py "$bundle" "$id" "$out" || status=1
    rm -f "$out"
  done
done
exit $status
