"""Validate the December 29-31 comparison against original saved receipts."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
FACT_ID = "level-1-architecture-multicomponent-coupling"
PARENTS = ["architecture-20261229t164345z", "architecture-20261231t144214z"]
CONTEXT = [
    "level-1-architecture-growth-freshness-comparison",
    "level-2-architecture-endpoint-phase-review",
    "level-3-architecture-review-horizons",
]


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(relative):
    path = (ROOT / relative).resolve()
    require(path.is_relative_to(ROOT) and path.is_file(), f"Missing or unsafe source: {relative}")
    return json.loads(path.read_text(encoding="utf-8"))


def difference(before, after):
    require(set(before) == set(after), "Metric populations differ")
    return {key: {"before": before[key], "after": after[key], "delta": after[key] - before[key]} for key in sorted(before)}


fact = read(f"docs/control-center/facts/synthesized/{FACT_ID}.json")
require(fact["id"] == FACT_ID and fact["schema_version"] == "fact.v2", "Wrong synthesis identity")
require(fact["level"] == 1 and fact["state"] == "synthesized", "Expected level-1 synthesis")
require(fact["derived_from"] == PARENTS, "Expected exactly the two chronological direct parents")
cited = {item["path"] for item in fact["evidence"]}
for path in cited:
    read(path)
required_citations = {f"docs/control-center/facts/synthesized/{name}.json" for name in CONTEXT}
observations = []
receipts = []
for fact_id in PARENTS:
    raw_path = f"docs/control-center/facts/raw/architecture/{fact_id}.json"
    receipt_path = f"docs/control-center/evidence/architecture/{fact_id}.json"
    raw = read(raw_path)
    receipt = read(receipt_path)
    require(raw["id"] == fact_id and raw["schema_version"] == "fact.v2", "Wrong raw identity")
    require(raw["level"] == fact["level"] - 1 and raw["state"] == "observed", "Non-adjacent direct input")
    require(raw["source_type"] == receipt["source"] == "architecture", "Collector mismatch")
    require(receipt["schema_version"] == "architecture.v1", "Wrong receipt schema")
    require(receipt_path in {item["path"] for item in raw["evidence"]}, "Parent receipt citation missing")
    required_citations.update([raw_path, receipt_path])
    data = receipt["data"]
    groups = data["edge_groups"]
    edges = {
        "returned": sum(row["edges"] for row in groups),
        "static": sum(row["edges"] for row in groups if row["has_static"]),
        "observed": sum(row["edges"] for row in groups if row["has_observation"]),
    }
    expected_raw = {key: data["root_metrics"][key] for key in ("cycle_pressure", "internal_dependencies", "model_relations", "production_files")}
    expected_raw.update({"observed_at": receipt["observed_at"], "revision": data["snapshot"]["code_revision"], "score": data["root_score"], "returned_edges": edges["returned"], "static_edges": edges["static"], "observed_edges": edges["observed"]})
    require(raw["observation"] == expected_raw, "Raw fact disagrees with original receipt")
    observations.append({
        "fact_id": fact_id,
        "receipt": receipt_path,
        "observed_at": receipt["observed_at"],
        "query": receipt["query"],
        "limitations": receipt["limitations"],
        "snapshot": data["snapshot"],
        "map": data["map"],
        "sources": data["sources"],
        "coverage": {key: data[key] for key in ("state", "total", "traversal_complete", "page_complete", "root_partial", "truncated", "warning_count")},
        "edge_groups": groups,
        "edge_counts": edges,
    })
    receipts.append(data)
require(required_citations <= cited, "Required source or novelty citation missing")
before, after = receipts
ranked_before = {row["path"]: row for row in before["ranked"]}
ranked_after = {row["path"]: row for row in after["ranked"]}
require(len(ranked_before) == len(before["ranked"]), "Duplicate earlier ranked path")
require(len(ranked_after) == len(after["ranked"]), "Duplicate later ranked path")
require(set(ranked_before) == set(ranked_after), "Ranked path population changed")
changed = sorted(path for path in ranked_before if ranked_before[path]["metrics"] != ranked_after[path]["metrics"])
coupling = sorted(path for path in ranked_before if any(ranked_before[path]["metrics"].get(key) != ranked_after[path]["metrics"].get(key) for key in ("internal_dependencies", "model_relations")))
require(changed == ["actor", "cluster", "extensions", "scripts"], "Reassess metric-change scope")
require(coupling == ["actor", "cluster", "extensions"], "Reassess coupling-change scope")
root_before = dict(before["root_metrics"], score=before["root_score"])
root_after = dict(after["root_metrics"], score=after["root_score"])
components = {}
for path in changed:
    left = ranked_before[path]
    right = ranked_after[path]
    keys = sorted(set(left["metrics"]) & set(right["metrics"]))
    components[path] = {
        "before": left,
        "after": right,
        "common_metric_changes": difference({key: left["metrics"][key] for key in keys}, {key: right["metrics"][key] for key in keys}),
        "added_metric_names": sorted(set(right["metrics"]) - set(left["metrics"])),
        "removed_metric_names": sorted(set(left["metrics"]) - set(right["metrics"])),
    }
expected = {
    "observations": observations,
    "root": difference(root_before, root_after),
    "ranked_paths": sorted(ranked_before),
    "metric_changed_paths": changed,
    "coupling_changed_paths": coupling,
    "unchanged_metric_paths": sorted(set(ranked_before) - set(changed)),
    "components": components,
    "file_delta_correspondence": {
        "scripts": ranked_after["scripts"]["metrics"]["production_files"] - ranked_before["scripts"]["metrics"]["production_files"],
        "root": root_after["production_files"] - root_before["production_files"],
        "additive_population_established": False,
    },
}
require(fact["comparison"] == expected, "Structured comparison differs from original receipts")
require([item["map"]["state"] for item in observations] == ["stale", "stale"], "Reassess freshness")
require([item["coverage"]["traversal_complete"] for item in observations] == [False, True], "Reassess traversal")
require(all(item["coverage"]["root_partial"] and not item["coverage"]["page_complete"] for item in observations), "Reassess completeness limits")
print("Validated 2 adjacent-level parents, citations, receipt identities, component eligibility, arithmetic and separate freshness/completeness limits")
