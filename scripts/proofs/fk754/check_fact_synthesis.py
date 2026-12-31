"""Validate the fk754 fact's lineage and receipt-backed structured comparison."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
IDS = ["test-coverage-20261229t011601z", "test-coverage-20261231t144249z"]
FACT_ID = "level-1-coverage-gains-freshness-and-ranking-turnover"


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def require(condition, message):
    if not condition:
        raise SystemExit(message)


fact = read(CENTER / "facts/synthesized" / (FACT_ID + ".json"))
require(fact["id"] == FACT_ID and fact["schema_version"] == "fact.v2", "Invalid identity")
require(type(fact["level"]) is int and fact["level"] == 1, "Expected level 1")
require(fact["state"] == "synthesized" and fact["kind"] == "comparison", "Invalid fact kind/state")
require(fact["derived_from"] == IDS, "Expected exactly the two ordered coverage parents")

citations = [entry["path"] for entry in fact["evidence"]]
expected_citations = []
snapshots = []
receipts = []
for parent_id in IDS:
    matches = []
    for path in (CENTER / "facts").rglob("*.json"):
        candidate = read(path)
        if candidate.get("id") == parent_id:
            matches.append(path)
    parent_path = CENTER / "facts/raw/test-coverage" / (parent_id + ".json")
    require(matches == [parent_path], "Parent must resolve uniquely at its canonical path")
    parent = read(parent_path)
    require(parent["schema_version"] == "fact.v2" and parent["state"] == "observed", "Invalid parent")
    require(type(parent["level"]) is int and parent["level"] == fact["level"] - 1, "Nonadjacent parent")
    receipt_path = CENTER / "evidence/test-coverage" / (parent_id + ".json")
    receipt_ref = receipt_path.relative_to(ROOT).as_posix()
    require([entry["path"] for entry in parent["evidence"]] == [receipt_ref], "Parent receipt mismatch")
    receipt = read(receipt_path)
    require(receipt["schema_version"] == "test-coverage.v1", "Invalid receipt schema")
    data = receipt["data"]
    percentages = {}
    for unit in ("lines", "functions"):
        percentages[unit] = round(100 * data["metrics"][unit + "_covered"] / data["metrics"][unit + "_total"], 10)
        require(parent["observation"][unit + "_percent"] == round(percentages[unit], 2), "Raw ratio mismatch")
    require(parent["observation"]["observed_at"] == receipt["observed_at"], "Observation time mismatch")
    require(parent["observation"]["measurement_revision"] == data["source"]["revision"], "Measured revision mismatch")
    require(parent["observation"]["reported_files"] == data["metrics"]["reported_files"], "File count mismatch")
    expected_citations.extend([parent_path.relative_to(ROOT).as_posix(), receipt_ref])
    snapshots.append({
        "fact_id": parent_id,
        "observed_at": receipt["observed_at"],
        "query": receipt["query"],
        "limitations": receipt["limitations"],
        **data,
        "percentages": percentages,
    })
    receipts.append(data)

require(citations == expected_citations, "Expected exact resolving parent and receipt citations")
before, after = receipts
before_paths = [entry["path"] for entry in before["ranked"]]
after_paths = [entry["path"] for entry in after["ranked"]]
require(len(set(before_paths)) == len(before_paths), "Duplicate earlier ranked path")
require(len(set(after_paths)) == len(after_paths), "Duplicate later ranked path")
shared = [path for path in before_paths if path in after_paths]
for path in shared:
    earlier = next(entry for entry in before["ranked"] if entry["path"] == path)
    later = next(entry for entry in after["ranked"] if entry["path"] == path)
    require(earlier["metrics"] == later["metrics"], "Persistent path metrics changed")
    require(earlier["metrics"]["lines_covered"] == 0 and earlier["metrics"]["functions_covered"] == 0, "Nonzero persistent path")
require(len(shared) == 7, "Expected seven persistent returned paths")

expected = {
    "snapshots": snapshots,
    "aggregate_delta": {key: after["metrics"][key] - before["metrics"][key] for key in before["metrics"]},
    "percentage_point_delta": {
        unit: round(100 * after["metrics"][unit + "_covered"] / after["metrics"][unit + "_total"] - 100 * before["metrics"][unit + "_covered"] / before["metrics"][unit + "_total"], 10)
        for unit in ("lines", "functions")
    },
    "persistent_returned_paths": shared,
    "left_returned_ranking": [path for path in before_paths if path not in after_paths],
    "entered_returned_ranking": [path for path in after_paths if path not in before_paths],
    "full_reported_unit_membership": "unknown",
    "execution_to_coverage_linkage": "unknown",
}
require(fact["comparison"] == expected, "Structured comparison differs from original receipt arithmetic/provenance")
print("PASS fk754: exact adjacent lineage, citations, metrics, ratios/deltas, ranking overlap/turnover and freshness match original receipts")
