"""Recompute fk529's bounded selection claim from retained JSON receipts only."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
FACT_ID = "level-2-coverage-cleanup-selection"
INPUT_IDS = ("level-1-persistent-zero-coverage-cohort", "level-1-cleanup-review-priority")
COVERAGE_IDS = ("test-coverage-20261227t002233z", "test-coverage-20261228t005609z")
CLEANUP_IDS = ("project-health-31c652ba96ec451cba9568339abe642f9bd529d9", "project-health-84d982f7903e7c9bbb7d0560db3c2112d4580f7e")


def require(condition, message):
    """Reject inconsistent saved facts with a useful diagnostic."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read_json(path):
    """Read contained saved data without executing repository code."""
    resolved = path.resolve()
    require(ROOT in resolved.parents and resolved.is_file(), "missing or escaping input: " + str(path))
    return json.loads(resolved.read_text(encoding="utf-8"))


def load_fact(fact_id, kind, level):
    """Validate the fact.v2 identity and its local evidence references."""
    fact = read_json(CENTER / "facts/synthesized" / (fact_id + ".json"))
    require(fact.get("schema_version") == "fact.v2" and fact.get("id") == fact_id, "fact schema/identity")
    require(fact.get("state") == "synthesized" and fact.get("kind") == kind, "fact state/kind")
    require(type(fact.get("level")) is int and fact["level"] == level, "fact hierarchy")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), "missing " + field)
    require(isinstance(fact.get("evidence"), list) and fact["evidence"], "missing evidence")
    for entry in fact["evidence"]:
        require(isinstance(entry.get("label"), str) and entry["label"].strip(), "missing evidence label")
        reference = entry.get("path")
        require(isinstance(reference, str) and reference.startswith("docs/control-center/"), "nonlocal evidence")
        read_json(ROOT / reference)
    return fact


def snapshot(receipt_id, source, lens, limit, cited_paths):
    """Extract provenance, completeness and ranking data from an original receipt."""
    reference = "docs/control-center/evidence/" + source + "/" + receipt_id + ".json"
    require(reference in cited_paths, "missing original receipt citation")
    receipt = read_json(ROOT / reference)
    require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt identity")
    require(receipt["query"] == {"clock": "request UTC", "days": 30, "lens": lens, "limit": limit, "tool": "get_project_health", "view": "files"}, "changed query scope")
    data = receipt["data"]
    rows = data["ranked"]
    require(len(rows) == len({row["path"] for row in rows}) == limit, "unexpected retained population")
    require(data["truncated"] is True, "reassess ranking completeness")
    sources = [data["source"]] if source == "test-coverage" else data["sources"]
    for entry in [data["map"]] + sources:
        require(entry["revision"] == entry["current_revision"] == data["map"]["revision"], "inconsistent measurement revisions")
    summary = {"receipt": reference, "observed_at": receipt["observed_at"], "query": receipt["query"], "map": data["map"], "sources": sources, "ranked_population_total": data["total"], "truncated": data["truncated"], "root_partial": data["root_partial"], "warning_count": data["warning_count"]}
    return data, rows, summary


def main():
    """Independently compare both saved coverage cohorts with both cleanup lists."""
    fact = load_fact(FACT_ID, "synthesis", 2)
    require(fact.get("derived_from") == list(INPUT_IDS) and len(set(INPUT_IDS)) == 2, "expected exactly two distinct direct inputs")
    cited_paths = {entry["path"] for entry in fact["evidence"]}
    inputs = [load_fact(fact_id, "comparison", 1) for fact_id in INPUT_IDS]
    for direct in inputs:
        require(fact["level"] == direct["level"] + 1, "must promote exactly once")
        require("docs/control-center/facts/synthesized/" + direct["id"] + ".json" in cited_paths, "missing direct input citation")
    require(inputs[0]["derived_from"] == list(COVERAGE_IDS) and inputs[1]["derived_from"] == list(CLEANUP_IDS), "changed supporting lineage")
    coverage_snapshots = []
    cohorts = []
    for receipt_id in COVERAGE_IDS:
        data, rows, summary = snapshot(receipt_id, "test-coverage", "coverage", 8, cited_paths)
        require(data["root_partial"] is False and data["warning_count"] == 0, "coverage limits changed")
        for row in rows:
            metrics = row["metrics"]
            require(row["state"] == "ok" and row["partial"] is False and row["score"] == 0, "coverage row state")
            require(metrics["lines_covered"] == metrics["functions_covered"] == 0, "nonzero coverage in retained cohort")
            for unit in ("lines_total", "functions_total"):
                require(type(metrics[unit]) is int and metrics[unit] > 0, "invalid coverage denominator")
        cohorts.append({row["path"]: row["metrics"] for row in rows})
        summary["aggregate_metrics"] = data["metrics"]
        coverage_snapshots.append(summary)
    require(cohorts[0] == cohorts[1] and len(cohorts[0]) == 8, "cohort changed; reassess selection claim")
    cohort = [{"path": path, "lines_total": metrics["lines_total"], "functions_total": metrics["functions_total"]} for path, metrics in sorted(cohorts[0].items())]
    totals = {"paths": len(cohort), "lines_total": sum(row["lines_total"] for row in cohort), "functions_total": sum(row["functions_total"] for row in cohort)}
    require(totals == {"paths": 8, "lines_total": 119, "functions_total": 19}, "unexpected cohort totals")
    cleanup_snapshots = []
    for receipt_id in CLEANUP_IDS:
        data, rows, summary = snapshot(receipt_id, "project-health", "cleanup-priority", 10, cited_paths)
        require(data["root_partial"] is True and data["warning_count"] == 4, "cleanup limits changed")
        for row in rows:
            require(row["partial"] is True and row["state"] == "partial" and row["evidence"] == "partial_lower_bound" and row["formula_version"] == "cleanup-priority.v1", "cleanup scoring limits changed")
        summary["scored_files"] = data["scored_files"]
        summary["unscored_files"] = data["total"] - data["scored_files"]
        summary["top_ten_paths"] = [row["path"] for row in rows]
        summary["leader"] = {"path": rows[0]["path"], "score": rows[0]["score"], "max_complexity": rows[0]["metrics"]["max_complexity"]}
        cleanup_snapshots.append(summary)
    intersections = []
    for coverage, paths in zip(coverage_snapshots, cohorts):
        for cleanup in cleanup_snapshots:
            matches = sorted(set(paths).intersection(cleanup["top_ten_paths"]))
            require(not matches, "intersection changed; reassess omission")
            intersections.append({"coverage_receipt": coverage["receipt"], "cleanup_receipt": cleanup["receipt"], "matching_paths": matches, "omitted_coverage_paths": sorted(set(paths).difference(cleanup["top_ten_paths"]))})
    earlier, later = [entry["aggregate_metrics"] for entry in coverage_snapshots]
    delta = {key: later[key] - earlier[key] for key in earlier}
    comparison = {"coverage_snapshots": coverage_snapshots, "cleanup_snapshots": cleanup_snapshots, "persistent_zero_coverage_cohort": cohort, "cohort_totals_each": totals, "coverage_aggregate_delta": delta, "retained_ranking_intersections": intersections}
    require(fact.get("comparison") == comparison, "published comparison differs from original saved receipts")
    for fact_id in (FACT_ID,) + INPUT_IDS:
        occurrences = [path for path in (CENTER / "facts").rglob("*.json") if read_json(path).get("id") == fact_id]
        require(len(occurrences) == 1, "duplicate fact identity: " + fact_id)
    print("PASS: fk529-coverage-cleanup-selection (fact.v2, two level-1 inputs promoted once, resolved evidence, identical eight-path cohort: 119 lines/19 functions, four empty retained-ranking intersections)")


if __name__ == "__main__":
    main()
