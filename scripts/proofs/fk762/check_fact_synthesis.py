"""Validate extensions synthesis lineage and structured claims from saved receipts."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
FACT_ID = "level-2-extensions-review-evidence-boundaries"
PARENTS = [
    "level-1-architecture-multicomponent-coupling",
    "level-1-coverage-gains-freshness-and-ranking-turnover",
]
RAW_IDS = {
    "architecture": ["architecture-20261229t164345z", "architecture-20261231t144214z"],
    "test-coverage": ["test-coverage-20261229t011601z", "test-coverage-20261231t144249z"],
}
CONTEXT = [
    "level-2-coverage-cleanup-selection",
    "level-3-actor-review-selection",
    "level-4-actor-review-discharge-boundaries",
]


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(relative):
    path = (ROOT / relative).resolve()
    require(path.is_relative_to(ROOT) and path.is_file(), f"Missing or unsafe source: {relative}")
    return json.loads(path.read_text(encoding="utf-8"))


index = {}
for path in (CENTER / "facts").rglob("*.json"):
    document = read(path.relative_to(ROOT))
    index.setdefault(document["id"], []).append(path.relative_to(ROOT).as_posix())


def resolve(fact_id):
    require(len(index.get(fact_id, [])) == 1, f"Unresolved or duplicate fact ID: {fact_id}")
    path = index[fact_id][0]
    document = read(path)
    require(document["schema_version"] == "fact.v2", f"Wrong fact schema: {fact_id}")
    require(Path(path).stem == fact_id, f"Filename/ID mismatch: {fact_id}")
    require(type(document["level"]) is int and document["level"] >= 0, f"Invalid level: {fact_id}")
    return document


def leaves(fact_id):
    document = resolve(fact_id)
    if document["level"] == 0:
        require(document["state"] == "observed", f"Invalid raw state: {fact_id}")
        return {fact_id}
    inputs = document["derived_from"]
    require(document["state"] == "synthesized", f"Invalid synthesis state: {fact_id}")
    require(len(set(inputs)) == len(inputs) and len(inputs) >= 2, f"Invalid direct inputs: {fact_id}")
    result = set()
    for parent_id in inputs:
        parent = resolve(parent_id)
        require(parent["level"] == document["level"] - 1, f"Nonadjacent lineage: {fact_id}")
        result.update(leaves(parent_id))
    return result


fact = resolve(FACT_ID)
require(fact["level"] == 2 and fact["kind"] == "synthesis", "Expected level-2 synthesis")
require(fact["derived_from"] == PARENTS, "Expected exactly the two specified level-1 inputs")
raw_ids = sorted(RAW_IDS["architecture"] + RAW_IDS["test-coverage"])
require(sorted(leaves(FACT_ID)) == raw_ids, "Raw ancestry must be the four deduplicated observations")

citations = [entry["path"] for entry in fact["evidence"]]
require(len(citations) == len(set(citations)), "Duplicate supporting citation")
for path in citations:
    read(path)
required_citations = {f"docs/control-center/facts/synthesized/{name}.json" for name in PARENTS + CONTEXT}
snapshots = []
for kind, ids in RAW_IDS.items():
    parent = resolve(PARENTS[0] if kind == "architecture" else PARENTS[1])
    require(parent["derived_from"] == ids, "Direct parent raw lineage changed")
    for fact_id in ids:
        raw_path = f"docs/control-center/facts/raw/{kind}/{fact_id}.json"
        receipt_path = f"docs/control-center/evidence/{kind}/{fact_id}.json"
        require(index[fact_id] == [raw_path], "Raw ancestor must resolve at its canonical path")
        raw = resolve(fact_id)
        receipt = read(receipt_path)
        require(raw["source_type"] == receipt["source"] == kind, "Collector mismatch")
        require(receipt["schema_version"] == kind + ".v1", "Wrong receipt schema")
        require([entry["path"] for entry in raw["evidence"]] == [receipt_path], "Wrong raw receipt citation")
        required_citations.update([raw_path, receipt_path])
        data = receipt["data"]
        require(len({row["path"] for row in data["ranked"]}) == len(data["ranked"]), "Duplicate ranked path")
        snapshot = {
            "fact_id": fact_id,
            "receipt": receipt_path,
            "observed_at": receipt["observed_at"],
            "query": receipt["query"],
            "limitations": receipt["limitations"],
            "map": data["map"],
            "sources": data["sources"] if kind == "architecture" else [data["source"]],
            "root_partial": data["root_partial"],
            "truncated": data["truncated"],
            "total": data["total"],
            "warning_count": data["warning_count"],
        }
        if kind == "architecture":
            groups = data["edge_groups"]
            raw_observation = {key: data["root_metrics"][key] for key in ("cycle_pressure", "internal_dependencies", "model_relations", "production_files")}
            raw_observation.update({
                "observed_at": receipt["observed_at"], "revision": data["snapshot"]["code_revision"],
                "score": data["root_score"], "returned_edges": sum(row["edges"] for row in groups),
                "static_edges": sum(row["edges"] for row in groups if row["has_static"]),
                "observed_edges": sum(row["edges"] for row in groups if row["has_observation"]),
            })
            snapshot.update({
                "snapshot": data["snapshot"], "state": data["state"],
                "traversal_complete": data["traversal_complete"], "page_complete": data["page_complete"],
                "extensions": next(row for row in data["ranked"] if row["path"] == "extensions"),
            })
        else:
            metrics = data["metrics"]
            raw_observation = {
                "observed_at": receipt["observed_at"], "measurement_revision": data["source"]["revision"],
                "reported_files": metrics["reported_files"],
                "lines_percent": round(100 * metrics["lines_covered"] / metrics["lines_total"], 2),
                "functions_percent": round(100 * metrics["functions_covered"] / metrics["functions_total"], 2),
            }
            snapshot.update({
                "aggregate": metrics, "ranked_paths": [row["path"] for row in data["ranked"]],
                "extensions": next((row for row in data["ranked"] if row["path"] == "extensions/extensions.go"), None),
            })
        require(raw["observation"] == raw_observation, "Raw observation differs from original receipt")
        snapshots.append(snapshot)
require(required_citations <= set(citations), "Missing parent, raw, receipt or inspected-context citation")

arch_before, arch_after, cov_before, cov_after = snapshots
alignment = {
    "later_measured_revision": arch_after["map"]["revision"],
    "later_current_revision": arch_after["map"]["current_revision"],
    "later_maps_equal": arch_after["map"] == cov_after["map"],
    "earlier_measured_revisions_equal": arch_before["map"]["revision"] == cov_before["map"]["revision"],
    "later_file_coverage": "unknown",
    "full_reported_unit_membership": "unknown",
    "execution_to_coverage_linkage": "unknown",
}
require(fact["comparison"] == {"raw_ancestors": raw_ids, "snapshots": snapshots, "alignment": alignment}, "Structured claims differ from original receipts")

# These are the evidence conditions under which the bounded decision applies.
left, right = arch_before["extensions"], arch_after["extensions"]
require((left["state"], left["evidence"], left["score"]) == ("unavailable", "insufficient_components", None), "Reassess earlier eligibility")
require((right["state"], right["evidence"], right["score"]) == ("stale", "scored", 100), "Reassess later eligibility")
for key, before, after in (("production_files", 1, 2), ("internal_dependencies", 0, 1), ("model_relations", 0, 2)):
    require((left["metrics"][key], right["metrics"][key]) == (before, after), "Reassess component counts")
for key in ("cycle_pressure", "merge_pressure", "tree_excess"):
    require(key not in left["metrics"] and right["metrics"][key] == 0, "Reassess newly available metric")
require(cov_before["extensions"]["metrics"] == {"lines_covered": 0, "lines_total": 19, "functions_covered": 0, "functions_total": 4, "reported_files": 1}, "Reassess earlier file coverage")
require(cov_after["extensions"] is None, "Later file coverage is now supplied; reassess decision")
require(alignment["later_maps_equal"] and not alignment["earlier_measured_revisions_equal"], "Reassess endpoint alignment")
require(alignment["later_measured_revision"] == "5fd01e3a5039d92b724607e44c311e68086c3aa6", "Later measured identity changed")
require(alignment["later_current_revision"] == "97ce440723b8ae2ed27959cacbdab4b52eb4b0d1", "Recorded current identity changed")
for snapshot in (arch_before, arch_after):
    require(snapshot["map"]["state"] == "stale" and snapshot["sources"][0]["state"] == "stale", "Reassess architecture freshness")
    require(snapshot["extensions"]["partial"] and snapshot["root_partial"] and not snapshot["page_complete"], "Reassess architecture completeness")
require([s["traversal_complete"] for s in (arch_before, arch_after)] == [False, True], "Traversal transition changed")
for snapshot in (cov_before, cov_after):
    require(snapshot["truncated"] and snapshot["query"]["limit"] == len(snapshot["ranked_paths"]) == 8, "Reassess coverage sampling")
require([s["map"]["state"] for s in (cov_before, cov_after)] == ["ok", "stale"], "Coverage freshness changed")
print("PASS fk762: 2 adjacent parents, 4 deduplicated raw ancestors, citations, extensions eligibility/ranking and receipt provenance agree")
