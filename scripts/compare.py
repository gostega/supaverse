#!/usr/bin/env python3
"""Compare a consumer's exposure estimate with a bundle's truth.

    compare.py <bundle> <incident> <exposure.json>

This is the consumer-compatibility check, not the backtest harness: the
harness belongs in blast-radius (it is the only thing allowed to write
backtest_result.json). Here we check that a bundle this repo writes can be
read and scored, and print estimate against truth with a verdict at the
order-of-magnitude tolerance blast-radius's gate names. The verdict is a
finding about the estimator, not a failure of the bundle, so the exit status
is non-zero only when the inputs cannot be read.
"""
import json
import sys
from pathlib import Path


def main(argv):
    if len(argv) != 4:
        print(__doc__, file=sys.stderr)
        return 2
    bundle, incident, estimate_path = Path(argv[1]), argv[2], Path(argv[3])
    truth = json.loads((bundle / "truth" / f"{incident}.summary.json").read_text())
    est = json.loads(estimate_path.read_text())
    metric = est["metric"]

    lost = {}
    for u in truth["units"]:
        if u["metric"] == metric:
            lost[u["party"]] = lost.get(u["party"], 0) + u["lost_value"]
    truth_total = sum(lost.values())
    est_total = est["total_exposed_volume"] or 0.0
    est_units = {u["exposure_unit_id"]: (u["exposed_volume"] or 0.0) for u in est["units"]}

    print(f"{incident}: {truth['title']}")
    print(f"  metric           {metric}")
    print(f"  truth lost       {truth_total:>16,.0f}")
    print(f"  estimate exposed {est_total:>16,.0f}")
    ratio = (est_total / truth_total) if truth_total else float("inf")
    print(f"  ratio            {ratio:>16.2f}x")
    top_truth = sorted(lost, key=lost.get, reverse=True)[:5]
    top_est = sorted(est_units, key=est_units.get, reverse=True)[:5]
    print(f"  worst hit, truth     {top_truth}")
    print(f"  worst hit, estimate  {top_est}")
    overlap = len(set(top_truth[:3]) & set(top_est[:3]))
    print(f"  top-3 overlap        {overlap}/3")
    missing = [p for p in lost if lost[p] > 0 and p not in est_units]
    if missing:
        print(f"  parties with loss the estimate never saw: {len(missing)} (e.g. {missing[:3]})")
    for note in est.get("notes", []):
        print(f"  note: {note}")

    ok = truth_total > 0 and 0.1 <= ratio <= 10
    print("  verdict: within an order of magnitude" if ok else "  verdict: OUTSIDE an order of magnitude")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
