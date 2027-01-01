"""Validate saved-fact lineage and receipt-derived claims; never collect or execute tests."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
ARCH_IDS = ["architecture-20261231t144214z", "architecture-20270101t122301z"]
COV_IDS = ["test-coverage-20261229t011601z", "test-coverage-20261231t144249z"]
FIRST = "level-1-architecture-freshness-recovery"
SECOND = "level-2-architecture-coverage-freshness-separation"
COVERAGE = "level-1-coverage-gains-freshness-and-ranking-turnover"


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(path):
    require(not path.is_symlink(), "Symlinked evidence: " + str(path))
    require(path.resolve().is_relative_to(CENTER.resolve()), "Escaping citation: " + str(path))
    return json.loads(path.read_text(encoding="utf-8"))


def raw_path(identity):
    category = "architecture" if identity.startswith("architecture-") else "test-coverage"
    return CENTER / "facts/raw" / category / (identity + ".json")


def fact_path(identity):
    if identity.startswith("level-"):
        return CENTER / "facts/synthesized" / (identity + ".json")
    return raw_path(identity)


def lineage(identity, active):
    require(identity not in active, "Cyclic lineage: " + identity)
    fact = read(fact_path(identity))
    require(fact["id"] == identity and fact["schema_version"] == "fact.v2", "Invalid identity: " + identity)
    citations = fact.get("evidence", [])
    require(citations, "Missing evidence: " + identity)
    for citation in citations:
        read(ROOT / citation["path"])
    if fact["level"] == 0:
        require(fact["state"] == "observed", "Expected observed raw fact")
        return {identity}
    parents = fact["derived_from"]
    require(len(parents) >= 2 and len(parents) == len(set(parents)), "Distinct parents required: " + identity)
    ancestors = set()
    for parent in parents:
        parent_fact = read(fact_path(parent))
        require(parent_fact["level"] == fact["level"] - 1, "Nonadjacent lineage: " + parent)
        require(any(c["path"] == fact_path(parent).relative_to(ROOT).as_posix() for c in citations), "Uncited parent: " + parent)
        ancestors.update(lineage(parent, active + [identity]))
    return ancestors


def snapshot(identity):
    raw = read(raw_path(identity))
    receipt_path = raw["evidence"][0]["path"]
    receipt = read(ROOT / receipt_path)
    data = receipt["data"]
    observation = raw["observation"]
    require(observation["observed_at"] == receipt["observed_at"], "Observation time mismatch")
    source = data["sources"][0] if identity.startswith("architecture-") else data["source"]
    revision_key = "revision" if identity.startswith("architecture-") else "measurement_revision"
    require(observation[revision_key] == source["revision"], "Measured revision mismatch")
    result = {"fact_id": identity, "receipt": receipt_path, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "map": data["map"], "sources": data.get("sources", [source]), "root_partial": data["root_partial"], "root_score": data["root_score"], "truncated": data["truncated"], "total": data["total"], "warning_count": data["warning_count"]}
    if identity.startswith("architecture-"):
        for key in ("score", "production_files", "internal_dependencies", "model_relations", "cycle_pressure"):
            expected = data["root_score"] if key == "score" else data["root_metrics"][key]
            require(observation[key] == expected, "Raw architecture mismatch: " + key)
        groups = data["edge_groups"]
        counts = {"returned_edges": sum(g["edges"] for g in groups), "static_edges": sum(g["edges"] for g in groups if g["has_static"]), "observed_edges": sum(g["edges"] for g in groups if g["has_observation"])}
        for key, value in counts.items():
            require(observation[key] == value, "Raw relation count mismatch: " + key)
        for key in ("snapshot", "state", "traversal_complete", "page_complete", "root_metrics", "ranked", "edge_groups"):
            result[key] = data[key]
        result["relation_counts"] = counts
    else:
        require(observation["reported_files"] == data["metrics"]["reported_files"], "Raw coverage population mismatch")
        for kind in ("lines", "functions"):
            percent = round(100 * data["metrics"][kind + "_covered"] / data["metrics"][kind + "_total"], 2)
            require(observation[kind + "_percent"] == percent, "Raw coverage percentage mismatch")
        result["metrics"] = data["metrics"]
        result["ranked"] = data["ranked"]
    return result


def architecture_comparison(snapshots):
    before, after = snapshots
    ranked_before = {entry["path"]: entry for entry in before["ranked"]}
    ranked_after = {entry["path"]: entry for entry in after["ranked"]}
    require(ranked_before.keys() == ranked_after.keys(), "Ranked population changed")
    return {"raw_ancestors": sorted(ARCH_IDS), "snapshots": snapshots, "root_delta": {key: value - before["root_metrics"][key] for key, value in after["root_metrics"].items()}, "score_delta": after["root_score"] - before["root_score"], "ranked_metric_changes": {key: {metric: value - ranked_before[key]["metrics"][metric] for metric, value in entry["metrics"].items()} for key, entry in ranked_after.items() if entry["metrics"] != ranked_before[key]["metrics"]}, "ranked_state_changes": sorted(key for key in ranked_before if ranked_before[key]["state"] != ranked_after[key]["state"])}


def cross_comparison(architecture, coverage):
    before, after = coverage
    old_arch, new_arch = architecture
    earlier = {entry["path"]: entry for entry in before["ranked"]}
    later = {entry["path"]: entry for entry in after["ranked"]}
    require("extensions/extensions.go" in earlier and "extensions/extensions.go" not in later, "Departing file status no longer unknown")
    require("internal/core/debug.go" in later and "internal/core/debug.go" not in earlier, "Entering file status no longer unknown")
    require(before["truncated"] and after["truncated"], "Reassess full file membership with complete coverage")
    return {"raw_ancestors": sorted(ARCH_IDS + COV_IDS), "snapshots": architecture + coverage, "alignment": {"december_maps_equal": old_arch["map"] == after["map"], "january_architecture_matches_own_current": new_arch["map"]["revision"] == new_arch["map"]["current_revision"], "january_architecture_matches_saved_coverage": new_arch["map"]["revision"] == after["sources"][0]["revision"]}, "coverage_delta": {key: value - before["metrics"][key] for key, value in after["metrics"].items()}, "coverage_percentage_point_delta": {kind: round(100 * after["metrics"][kind + "_covered"] / after["metrics"][kind + "_total"] - 100 * before["metrics"][kind + "_covered"] / before["metrics"][kind + "_total"], 10) for kind in ("lines", "functions")}, "persistent_ranked_paths": sorted(earlier.keys() & later.keys()), "departing_ranked_paths": sorted(earlier.keys() - later.keys()), "entering_ranked_paths": sorted(later.keys() - earlier.keys()), "missing_statuses": {"extensions/extensions.go:later": "unknown", "internal/core/debug.go:earlier": "unknown", "full_file_membership": "unknown", "coverage_producing_execution": "unknown"}}


def main():
    architecture = [snapshot(identity) for identity in ARCH_IDS]
    coverage = [snapshot(identity) for identity in COV_IDS]
    for identity, parents, expected in ((FIRST, ARCH_IDS, architecture_comparison(architecture)), (SECOND, [FIRST, COVERAGE], cross_comparison(architecture, coverage))):
        fact = read(fact_path(identity))
        require(fact["derived_from"] == parents, "Unexpected direct parents: " + identity)
        ancestors = lineage(identity, [])
        require(fact["comparison"] == expected, "Receipt-derived comparison mismatch: " + identity)
        require(fact["comparison"]["raw_ancestors"] == sorted(ancestors), "Raw ancestry not deduplicated: " + identity)
        cited = {item["path"] for item in fact["evidence"]}
        for item in expected["snapshots"]:
            require(item["receipt"] in cited, "Uncited receipt: " + item["receipt"])
    # Validate the coverage parent's structured data from originals, not from its descendant.
    parent = read(fact_path(COVERAGE))["comparison"]
    require(len(parent["snapshots"]) == len(coverage), "Coverage parent snapshot count mismatch")
    for recorded, original in zip(parent["snapshots"], coverage):
        for key in ("fact_id", "observed_at", "query", "limitations", "map", "metrics", "ranked", "root_partial", "root_score", "total", "truncated", "warning_count"):
            require(recorded[key] == original[key], "Coverage parent receipt mismatch: " + key)
        require(recorded["source"] == original["sources"][0], "Coverage parent source mismatch")
    require(parent["aggregate_delta"] == cross_comparison(architecture, coverage)["coverage_delta"], "Coverage parent arithmetic mismatch")
    print("Validated 2 syntheses: adjacent lineage, 4 distinct raw ancestors, citations, receipt fidelity, arithmetic and separate freshness/completeness")


if __name__ == "__main__":
    main()
