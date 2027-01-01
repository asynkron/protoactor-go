"""Validate joint review baselines against four original architecture receipts."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
FACT_ID = "level-3-architecture-review-baseline-selection"
PARENTS = [
    "level-2-architecture-endpoint-phase-review",
    "level-2-architecture-component-review-intervals",
]
LEAVES = [
    "architecture-20261227t231717z",
    "architecture-20261228t195807z",
    "architecture-20261229t164345z",
    "architecture-20261231t144214z",
]
CONTEXT = [
    "level-3-architecture-review-horizons",
    "level-4-actor-review-discharge-boundaries",
    "level-2-extensions-review-evidence-boundaries",
]
COMPONENTS = ("actor", "cluster", "extensions", "scripts")
METRICS = ("internal_dependencies", "model_relations", "production_files")


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(relative):
    path = (ROOT / relative).resolve()
    require(path.is_relative_to(ROOT) and path.is_file(), f"Missing or unsafe source: {relative}")
    return json.loads(path.read_text(encoding="utf-8"))


# Index the actual IDs, rather than assuming a folder from an ID prefix.
index = {}
for path in sorted((ROOT / "docs/control-center/facts").rglob("*.json")):
    value = read(path.relative_to(ROOT))
    fact_id = value.get("id")
    require(isinstance(fact_id, str) and fact_id, f"Missing fact identity: {path}")
    require(fact_id not in index, f"Ambiguous fact identity: {fact_id}")
    require(path.stem == fact_id, f"Filename/ID mismatch: {path}")
    index[fact_id] = value


def load_fact(fact_id):
    require(fact_id in index, f"Unresolved fact: {fact_id}")
    fact = index[fact_id]
    require(fact["schema_version"] == "fact.v2", f"Wrong fact schema: {fact_id}")
    for citation in fact["evidence"]:
        read(citation["path"])
    return fact


def ancestors(fact):
    level = fact["level"]
    require(type(level) is int and level >= 0, "Invalid fact level")
    if level == 0:
        require(fact["state"] == "observed", "Expected observed raw ancestor")
        return {fact["id"]}
    require(fact["state"] == "synthesized", "Expected synthesized input")
    inputs = fact["derived_from"]
    require(len(inputs) >= 2 and len(inputs) == len(set(inputs)), "Invalid direct inputs")
    leaves = set()
    for fact_id in inputs:
        parent = load_fact(fact_id)
        require(parent["level"] == level - 1, f"Non-adjacent input: {fact_id}")
        leaves.update(ancestors(parent))
    return leaves


fact = load_fact(FACT_ID)
require(fact["level"] == 3 and fact["derived_from"] == PARENTS, "Wrong level or direct parents")
require(ancestors(fact) == set(LEAVES), "Expected four deduplicated raw ancestors")
parent_leaves = [ancestors(load_fact(fact_id)) for fact_id in PARENTS]
shared = sorted(parent_leaves[0] & parent_leaves[1])
require(shared == LEAVES[1:3], "Expected two shared observations")
cited = {citation["path"] for citation in fact["evidence"]}
required_citations = {f"docs/control-center/facts/synthesized/{name}.json" for name in PARENTS + CONTEXT}
observations = []
rankings = []
for fact_id in LEAVES:
    raw_path = f"docs/control-center/facts/raw/architecture/{fact_id}.json"
    receipt_path = f"docs/control-center/evidence/architecture/{fact_id}.json"
    raw = load_fact(fact_id)
    require(read(raw_path) == raw, "Raw citation differs from indexed ancestor")
    receipt = read(receipt_path)
    require(raw["source_type"] == receipt["source"] == "architecture", "Collector mismatch")
    require(receipt["schema_version"] == "architecture.v1", "Wrong receipt schema")
    require(receipt_path in {item["path"] for item in raw["evidence"]}, "Raw receipt citation missing")
    required_citations.update([raw_path, receipt_path])
    data = receipt["data"]
    groups = data["edge_groups"]
    edges = {
        "returned": sum(row["edges"] for row in groups),
        "static": sum(row["edges"] for row in groups if row["has_static"]),
        "observed": sum(row["edges"] for row in groups if row["has_observation"]),
    }
    expected_raw = {key: data["root_metrics"][key] for key in ("cycle_pressure",) + METRICS}
    expected_raw.update({"observed_at": receipt["observed_at"], "revision": data["snapshot"]["code_revision"], "score": data["root_score"], "returned_edges": edges["returned"], "static_edges": edges["static"], "observed_edges": edges["observed"]})
    require(raw["observation"] == expected_raw, "Raw fact disagrees with original receipt")
    ranked = {row["path"]: row for row in data["ranked"]}
    require(len(ranked) == len(data["ranked"]), "Ambiguous ranked path")
    rankings.append(ranked)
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
        "root_metrics": data["root_metrics"],
        "root_score": data["root_score"],
        "components": {name: ranked[name] for name in COMPONENTS},
        "edge_groups": groups,
        "edge_counts": edges,
    })
require(required_citations <= cited, "Required source or context citation missing")
require(all(set(ranked) == set(rankings[0]) for ranked in rankings), "Ranked population changed")
intervals = []
for i in range(3):
    before, after = rankings[i], rankings[i + 1]
    coupling = sorted(name for name in before if any(before[name]["metrics"].get(key) != after[name]["metrics"].get(key) for key in METRICS[:2]))
    intervals.append({
        "from": LEAVES[i],
        "to": LEAVES[i + 1],
        "coupling_changed_paths": coupling,
        "component_deltas": {name: {key: after[name]["metrics"][key] - before[name]["metrics"][key] for key in METRICS} for name in COMPONENTS},
        "root_file_delta": observations[i + 1]["root_metrics"]["production_files"] - observations[i]["root_metrics"]["production_files"],
    })
require([item["coupling_changed_paths"] for item in intervals] == [[], ["actor"], ["actor", "cluster", "extensions"]], "Reassess interval-specific review scope")
file_windows = {}
for name in ("root", "scripts"):
    values = [item["root_metrics"]["production_files"] if name == "root" else item["components"][name]["metrics"]["production_files"] for item in observations]
    file_windows[name] = {
        "observations": values,
        "endpoint_delta": values[-1] - values[0],
        "latest_delta": values[-1] - values[-2],
        "earlier_net_delta": values[-2] - values[0],
    }
expected = {
    "raw_ancestors": LEAVES,
    "shared_raw_ancestors": shared,
    "observations": observations,
    "intervals": intervals,
    "file_windows": file_windows,
}
require(fact["comparison"] == expected, "Structured claims differ from original receipts")
require(file_windows["scripts"] == {"observations": [7, 20, 31, 52], "endpoint_delta": 45, "latest_delta": 21, "earlier_net_delta": 24}, "Reassess scripts file horizon")
require(file_windows["root"]["observations"] == [492, 505, 517, 540], "Reassess root file horizon")
require([item["map"]["state"] for item in observations] == ["ok", "ok", "stale", "stale"], "Reassess freshness")
require([item["coverage"]["traversal_complete"] for item in observations] == [True, True, False, True], "Reassess traversal")
require(all(not item["coverage"]["page_complete"] for item in observations), "Reassess incomplete relation pages")
print("Validated 2 adjacent-level inputs, 4 deduplicated raw ancestors, 2 shared ancestors, citations, original receipt provenance and all structured baseline arithmetic")

