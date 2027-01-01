"""Validate fk821's saved source comparison without collecting or executing code."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
SUBJECT = "level-2-architecture-coverage-fresh-endpoint-mismatch"
PARENTS = [
    "level-1-architecture-freshness-recovery",
    "level-1-coverage-freshness-recovery-with-persistent-gaps",
]
RAW_IDS = [
    "architecture-20261231t144214z",
    "architecture-20270101t122301z",
    "test-coverage-20261231t144249z",
    "test-coverage-20270101t152609z",
]
CONTEXT = [
    "level-2-architecture-coverage-freshness-separation",
    "level-2-architecture-component-review-intervals",
    "level-3-architecture-review-baseline-selection",
    "level-2-extensions-review-evidence-boundaries",
    "level-4-actor-review-discharge-boundaries",
]
ARCHITECTURE_FIELDS = (
    "map", "sources", "snapshot", "root_score", "root_metrics", "root_partial",
    "state", "total", "truncated", "warning_count", "traversal_complete",
    "page_complete", "edge_groups",
)
COVERAGE_FIELDS = (
    "map", "source", "metrics", "root_score", "root_partial", "total",
    "truncated", "warning_count",
)


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(path):
    require(not path.is_symlink(), "Symlinked source: " + str(path))
    require(path.resolve().is_relative_to(ROOT), "Escaping source: " + str(path))
    require(path.is_file(), "Missing source: " + str(path))
    return json.loads(path.read_text(encoding="utf-8"))


def source_paths(identity):
    kind = "architecture" if identity.startswith("architecture-") else "test-coverage"
    return (
        "docs/control-center/facts/raw/" + kind + "/" + identity + ".json",
        "docs/control-center/evidence/" + kind + "/" + identity + ".json",
    )


def snapshot(identity):
    raw_path, receipt_path = source_paths(identity)
    raw, receipt = read(ROOT / raw_path), read(ROOT / receipt_path)
    require(raw["id"] == identity and raw["level"] == 0, "Wrong original identity")
    require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed", "Wrong original state")
    require(receipt_path in {item["path"] for item in raw["evidence"]}, "Unlinked original receipt")
    observed, data = raw["observation"], receipt["data"]
    require(observed["observed_at"] == receipt["observed_at"], "Observation time mismatch")
    architecture = identity.startswith("architecture-")
    if architecture:
        require(receipt["schema_version"] == "architecture.v1", "Wrong architecture schema")
        require(observed["revision"] == data["snapshot"]["code_revision"] == data["map"]["revision"], "Architecture revision mismatch")
        for key in ("internal_dependencies", "model_relations", "production_files", "cycle_pressure"):
            require(observed[key] == data["root_metrics"][key], "Raw architecture metric mismatch: " + key)
        require(observed["score"] == data["root_score"], "Raw score mismatch")
        require(observed["returned_edges"] == sum(item["edges"] for item in data["edge_groups"]), "Raw relation count mismatch")
        require(observed["static_edges"] == sum(item["edges"] for item in data["edge_groups"] if item["has_static"]), "Raw static support mismatch")
        require(observed["observed_edges"] == sum(item["edges"] for item in data["edge_groups"] if item["has_observation"]), "Raw observed support mismatch")
    else:
        require(receipt["schema_version"] == "test-coverage.v1", "Wrong coverage schema")
        require(observed["measurement_revision"] == data["source"]["revision"] == data["map"]["revision"], "Coverage revision mismatch")
        require(observed["reported_files"] == data["metrics"]["reported_files"], "Reported-file mismatch")
        for unit in ("lines", "functions"):
            require(observed[unit + "_percent"] == round(100 * data["metrics"][unit + "_covered"] / data["metrics"][unit + "_total"], 2), "Raw percentage mismatch")
    selected = {key: data[key] for key in (ARCHITECTURE_FIELDS if architecture else COVERAGE_FIELDS)}
    selected["ranked"] = [entry for entry in data["ranked"] if entry["path"] in ("actor", "cluster", "extensions", "scripts")] if architecture else data["ranked"]
    return {"fact_id": identity, "receipt": receipt_path, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "data": selected}


def main():
    # Frozen original JSON values are deterministic fixtures, not a run report.
    # Semantic comparison works with either checkout line-ending convention.
    originals = read(Path(__file__).resolve().parent / "originals.json")
    expected_paths = {path for identity in RAW_IDS for path in source_paths(identity)}
    require(set(originals) == expected_paths, "Incomplete preservation fixture")
    for path, original in originals.items():
        require(read(ROOT / path) == original, "Original observation or receipt changed: " + path)

    by_id = {}
    for path in (CENTER / "facts").rglob("*.json"):
        item = read(path)
        by_id.setdefault(item.get("id"), []).append((path, item))

    def resolve(identity):
        require(len(by_id.get(identity, [])) == 1, "Missing or ambiguous fact: " + identity)
        return by_id[identity][0][1]

    def leaves(identity, active):
        require(identity not in active, "Cyclic lineage: " + identity)
        item = resolve(identity)
        if item["level"] == 0:
            return {identity}
        inputs = item["derived_from"]
        require(len(set(inputs)) == len(inputs) and len(inputs) >= 2, "Non-distinct lineage inputs")
        result = set()
        for parent in inputs:
            require(resolve(parent)["level"] == item["level"] - 1, "Nonadjacent lineage: " + identity)
            result.update(leaves(parent, active | {identity}))
        return result

    fact = resolve(SUBJECT)
    require(fact["schema_version"] == "fact.v2" and fact["state"] == "synthesized", "Wrong synthesis state")
    require(fact["level"] == 2 and fact["derived_from"] == PARENTS, "Expected two exact level-1 parents")
    require(leaves(SUBJECT, set()) == set(RAW_IDS), "Unexpected deduplicated ancestry")
    citations = {item["path"] for item in fact["evidence"]}
    require(len(citations) == len(fact["evidence"]), "Repeated citation")
    for path in citations:
        require((ROOT / path).resolve().is_relative_to(CENTER), "Citation outside control center")
        read(ROOT / path)
    required = expected_paths | {"docs/control-center/facts/synthesized/" + identity + ".json" for identity in PARENTS + CONTEXT}
    require(required <= citations, "Missing parent, original or context citation")

    snapshots = [snapshot(identity) for identity in RAW_IDS]
    dec_arch, jan_arch, dec_cov, jan_cov = [item["data"] for item in snapshots]
    for earlier, later in ((0, 1), (2, 3)):
        require(snapshots[earlier]["observed_at"] < snapshots[later]["observed_at"], "Reversed interval")
    require(snapshots[1]["observed_at"] < snapshots[3]["observed_at"], "Unexpected January collection order")
    require(dec_arch["map"] == dec_cov["map"], "December maps no longer equal")
    for data in (dec_arch, dec_cov, jan_arch, jan_cov):
        sources = data["sources"] if "sources" in data else [data["source"]]
        for source in [data["map"]] + sources:
            december = data in (dec_arch, dec_cov)
            require(source["state"] == ("stale" if december else "ok"), "Freshness claim mismatch")
            require((source["revision"] == source["current_revision"]) is (not december), "Source alignment claim mismatch")
        require(data["root_partial"] is (data in (dec_arch, dec_cov)), "Root completeness claim mismatch")
    require(jan_arch["map"]["revision"] == "9fc1ad02eab22afa120ecafb310be2e375ba3ba9", "January architecture source changed")
    require(jan_cov["source"]["revision"] == "1403cc3be190255334eb9f52784b782ccd450471", "January coverage source changed")
    require(jan_arch["map"]["revision"] != jan_cov["source"]["revision"], "January mismatch no longer supported")

    for data in (dec_arch, jan_arch):
        require(data["root_score"] == 93 and data["root_metrics"]["internal_dependencies"] == 239 and data["root_metrics"]["model_relations"] == 449, "Root coupling claim mismatch")
        require(data["total"] == 24 and not data["truncated"] and data["traversal_complete"] and not data["page_complete"], "Architecture completeness mismatch")
        require(sum(group["edges"] for group in data["edge_groups"] if group["has_static"]) == 50, "Static page count mismatch")
        require(not any(group["has_observation"] for group in data["edge_groups"]), "Observed page support changed")
    before = {item["path"]: item for item in dec_arch["ranked"]}
    after = {item["path"]: item for item in jan_arch["ranked"]}
    for path in ("actor", "cluster", "extensions"):
        require(before[path]["metrics"] == after[path]["metrics"], "Component metrics changed")
        require(before[path]["state"] == "stale" and before[path]["partial"] and after[path]["state"] == "ok" and not after[path]["partial"], "Component freshness mismatch")
    require(after["scripts"]["state"] == "unavailable" and after["scripts"]["partial"] and after["scripts"]["score"] is None, "Scripts limitation changed")
    for data in (dec_cov, jan_cov):
        require(data["truncated"] and len(data["ranked"]) == 8 and data["metrics"]["reported_files"] == 210, "Coverage population mismatch")
        require(data["metrics"]["functions_covered"] == 1206 and data["metrics"]["functions_total"] == 1455, "Function aggregate mismatch")
        require(all(entry["metrics"]["lines_covered"] == entry["metrics"]["functions_covered"] == 0 for entry in data["ranked"]), "Returned gap claim mismatch")
    require({item["path"]: item["metrics"] for item in dec_cov["ranked"]} == {item["path"]: item["metrics"] for item in jan_cov["ranked"]}, "Returned coverage metrics changed")
    require(dec_cov["warning_count"] == 1 and jan_cov["warning_count"] == 0, "Warning recovery mismatch")
    require(dec_cov["total"] == 540 and jan_cov["total"] == 555, "Coverage ranked total mismatch")

    expected = {
        "raw_ancestors": RAW_IDS,
        "snapshots": snapshots,
        "alignment": {
            "december_maps_equal": dec_arch["map"] == dec_cov["map"],
            "december_measured_revisions_equal": dec_arch["map"]["revision"] == dec_cov["source"]["revision"],
            "january_both_source_aligned": all(data["map"]["revision"] == data["map"]["current_revision"] for data in (jan_arch, jan_cov)),
            "january_measured_revisions_equal": jan_arch["map"]["revision"] == jan_cov["source"]["revision"],
            "january_architecture_revision": jan_arch["map"]["revision"],
            "january_coverage_revision": jan_cov["source"]["revision"],
            "coverage_execution_linkage": "unknown",
            "full_cross_lens_membership": "unknown",
            "historical_dependency_identities": "unknown",
        },
        "architecture_delta": {
            "production_files": jan_arch["root_metrics"]["production_files"] - dec_arch["root_metrics"]["production_files"],
            "scripts_production_files": after["scripts"]["metrics"]["production_files"] - before["scripts"]["metrics"]["production_files"],
            "internal_dependencies": jan_arch["root_metrics"]["internal_dependencies"] - dec_arch["root_metrics"]["internal_dependencies"],
            "model_relations": jan_arch["root_metrics"]["model_relations"] - dec_arch["root_metrics"]["model_relations"],
        },
        "coverage_delta": {key: value - dec_cov["metrics"][key] for key, value in jan_cov["metrics"].items()},
        "january_returned_coverage_totals": {key: sum(entry["metrics"][key] for entry in jan_cov["ranked"]) for key in jan_cov["metrics"]},
    }
    require(fact["comparison"] == expected, "Structured claims differ from original receipts")
    print("PASS fk821: 1 synthesis, 2 adjacent parents, 4 distinct raw ancestors, 8 preserved originals; fresh January sources differ")


if __name__ == "__main__":
    main()
