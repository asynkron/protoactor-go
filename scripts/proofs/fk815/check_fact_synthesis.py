"""Check adjacent lineage and saved coverage evidence without collecting or testing."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
IDS = ["test-coverage-20261231t144249z", "test-coverage-20270101t152609z"]
REVISIONS = ["5fd01e3a5039d92b724607e44c311e68086c3aa6", "1403cc3be190255334eb9f52784b782ccd450471"]
SUBJECT = "level-1-coverage-freshness-recovery-with-persistent-gaps"
CONTEXT = ["level-1-coverage-gains-freshness-and-ranking-turnover", "level-2-architecture-coverage-freshness-separation"]


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(path):
    require(not path.is_symlink(), "Symlinked evidence: " + str(path))
    require(path.resolve().is_relative_to(CENTER.resolve()), "Escaping citation: " + str(path))
    require(path.is_file(), "Missing source: " + str(path))
    return json.loads(path.read_text(encoding="utf-8"))


def raw_path(identity):
    return CENTER / "facts/raw/test-coverage" / (identity + ".json")


def snapshot(identity, revision):
    raw = read(raw_path(identity))
    require(raw["id"] == identity and raw["schema_version"] == "fact.v2", "Invalid raw identity")
    require(raw["level"] == 0 and raw["state"] == "observed", "Expected observed level-0 parent")
    receipt_path = "docs/control-center/evidence/test-coverage/" + identity + ".json"
    require(any(c["path"] == receipt_path for c in raw["evidence"]), "Raw receipt citation missing")
    receipt = read(ROOT / receipt_path)
    require(receipt["schema_version"] == "test-coverage.v1", "Wrong receipt schema")
    data = receipt["data"]
    observation = raw["observation"]
    require(observation["observed_at"] == receipt["observed_at"], "Observation time mismatch")
    require(observation["measurement_revision"] == data["source"]["revision"] == revision, "Measured revision mismatch")
    require(data["map"]["revision"] == revision, "Map revision mismatch")
    require(observation["reported_files"] == data["metrics"]["reported_files"], "Reported files mismatch")
    percentages = {kind: round(100 * data["metrics"][kind + "_covered"] / data["metrics"][kind + "_total"], 10) for kind in ("lines", "functions")}
    for kind in percentages:
        require(observation[kind + "_percent"] == round(percentages[kind], 2), "Raw percentage mismatch")
    return {"fact_id": identity, "receipt": receipt_path, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "data": data, "percentages": percentages}


def main():
    fact = read(CENTER / "facts/synthesized" / (SUBJECT + ".json"))
    require(fact["id"] == SUBJECT and fact["schema_version"] == "fact.v2", "Wrong synthesis identity")
    require(fact["level"] == 1 and fact["state"] == "synthesized", "Expected level-1 synthesis")
    require(fact["derived_from"] == IDS and len(set(IDS)) == 2, "Expected exact distinct adjacent parents")
    citations = {c["path"] for c in fact["evidence"]}
    for path in citations:
        read(ROOT / path)
    snapshots = [snapshot(identity, revision) for identity, revision in zip(IDS, REVISIONS)]
    for identity, item in zip(IDS, snapshots):
        require(raw_path(identity).relative_to(ROOT).as_posix() in citations, "Uncited direct parent")
        require(item["receipt"] in citations, "Uncited original receipt")
    before, after = [item["data"] for item in snapshots]
    require(snapshots[0]["observed_at"] < snapshots[1]["observed_at"], "Reversed interval")
    for index, data in enumerate((before, after)):
        state = "stale" if index == 0 else "ok"
        require(data["map"]["state"] == data["source"]["state"] == state, "Freshness recovery unsupported")
        for source in (data["map"], data["source"]):
            require((source["revision"] == source["current_revision"]) == (index == 1), "Revision freshness mismatch")
        require(data["root_partial"] is (index == 0), "Root partial recovery unsupported")
        require(data["warning_count"] == 1 - index, "Warning recovery unsupported")
        require(data["truncated"] is True, "Reassess complete rankings")
        require(snapshots[index]["query"]["limit"] == len(data["ranked"]) == 8, "Unexpected ranking scope")
        require(len({entry["path"] for entry in data["ranked"]}) == 8, "Duplicate ranked path")
        for entry in data["ranked"]:
            require(entry["state"] == state and entry["partial"] is (index == 0), "Ranked freshness mismatch")
            require(entry["metrics"]["lines_covered"] == entry["metrics"]["functions_covered"] == entry["score"] == 0, "Nonzero ranked coverage")
    earlier = {entry["path"]: entry["metrics"] for entry in before["ranked"]}
    later = {entry["path"]: entry["metrics"] for entry in after["ranked"]}
    require(earlier == later, "Returned cohort or metrics changed")
    totals = {key: sum(metrics[key] for metrics in later.values()) for key in after["metrics"]}
    require(totals["lines_total"] == 120 and totals["functions_total"] == 16, "Persistent gap totals changed")
    delta = {key: value - before["metrics"][key] for key, value in after["metrics"].items()}
    require(delta == {"lines_covered": 5, "lines_total": 7, "functions_covered": 0, "functions_total": 0, "reported_files": 0}, "Interval arithmetic changed")
    expected = {
        "raw_ancestors": IDS,
        "snapshots": snapshots,
        "aggregate_delta": delta,
        "percentage_point_delta": {kind: round(100 * after["metrics"][kind + "_covered"] / after["metrics"][kind + "_total"] - 100 * before["metrics"][kind + "_covered"] / before["metrics"][kind + "_total"], 10) for kind in ("lines", "functions")},
        "rounded_percentages": [{kind: round(item["percentages"][kind], 2) for kind in ("lines", "functions")} for item in snapshots],
        "persistent_returned_paths": sorted(later),
        "persistent_returned_totals": totals,
        "ranked_population_delta": after["total"] - before["total"],
        "unknowns": ["full_reported_file_membership", "coverage_producing_execution", "suite_environment_equivalence", "cause_of_count_changes", "current_runtime_correctness"],
    }
    require(expected["rounded_percentages"] == [{"lines": 72.82, "functions": 82.89}] * 2, "Rounded plateau unsupported")
    require(fact["comparison"] == expected, "Receipt-derived comparison mismatch")
    # Nearby syntheses supply context, not additional direct parents or independent evidence.
    for identity in CONTEXT:
        path = CENTER / "facts/synthesized" / (identity + ".json")
        require(path.relative_to(ROOT).as_posix() in citations, "Uncited novelty context")
        context = read(path)
        ancestors = context["comparison"].get("raw_ancestors", context["derived_from"])
        require(IDS[1] not in ancestors, "Reassess overlapping interval")
    print("Validated 1 synthesis: 2 adjacent parents, original receipts, freshness recovery, rounded plateau and 8 persistent reported gaps (120 lines/16 functions)")


if __name__ == "__main__":
    main()
