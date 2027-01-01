"""Check fk827's saved coverage lineage and arithmetic without executing Go."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
SUBJECT = "level-2-coverage-ranking-omission-after-freshness-recovery"
PARENTS = [
    "level-1-coverage-gains-freshness-and-ranking-turnover",
    "level-1-coverage-freshness-recovery-with-persistent-gaps",
]
RAW_IDS = [
    "test-coverage-20261229t011601z",
    "test-coverage-20261231t144249z",
    "test-coverage-20270101t152609z",
]
CONTEXT = [
    "level-2-extensions-review-evidence-boundaries",
    "level-2-architecture-coverage-fresh-endpoint-mismatch",
]


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(path):
    require(not path.is_symlink(), "Symlinked source: " + str(path))
    require(path.resolve().is_relative_to(CENTER), "Source outside control center")
    require(path.is_file(), "Missing source: " + str(path))
    return json.loads(path.read_text(encoding="utf-8"))


def source_paths(identity):
    return (
        "docs/control-center/facts/raw/test-coverage/" + identity + ".json",
        "docs/control-center/evidence/test-coverage/" + identity + ".json",
    )


def snapshot(identity):
    raw_path, receipt_path = source_paths(identity)
    raw, receipt = read(ROOT / raw_path), read(ROOT / receipt_path)
    require(raw["id"] == identity and raw["level"] == 0, "Wrong original identity")
    require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed", "Wrong original state")
    require(receipt["schema_version"] == "test-coverage.v1", "Wrong receipt schema")
    require(receipt_path in {item["path"] for item in raw["evidence"]}, "Unlinked original receipt")
    observed, data = raw["observation"], receipt["data"]
    require(observed["observed_at"] == receipt["observed_at"], "Observation time mismatch")
    require(observed["measurement_revision"] == data["source"]["revision"] == data["map"]["revision"], "Measurement revision mismatch")
    require(observed["reported_files"] == data["metrics"]["reported_files"], "Reported-file mismatch")
    for unit in ("lines", "functions"):
        require(observed[unit + "_percent"] == round(100 * data["metrics"][unit + "_covered"] / data["metrics"][unit + "_total"], 2), "Raw percentage mismatch")
    return {
        "fact_id": identity,
        "receipt": receipt_path,
        "observed_at": receipt["observed_at"],
        "query": receipt["query"],
        "limitations": receipt["limitations"],
        "data": data,
    }


def main():
    by_id = {}
    for path in (CENTER / "facts").rglob("*.json"):
        item = read(path)
        by_id.setdefault(item.get("id"), []).append(item)

    def resolve(identity):
        require(len(by_id.get(identity, [])) == 1, "Missing or ambiguous fact: " + identity)
        return by_id[identity][0]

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
    ancestry = [leaves(parent, set()) for parent in PARENTS]
    require(leaves(SUBJECT, set()) == set(RAW_IDS), "Unexpected distinct raw ancestry")
    shared = sorted(ancestry[0] & ancestry[1])
    require(shared == [RAW_IDS[1]], "Expected the shared December 31 ancestor once")
    citations = {item["path"] for item in fact["evidence"]}
    require(len(citations) == len(fact["evidence"]), "Repeated citation")
    required = {path for identity in RAW_IDS for path in source_paths(identity)}
    required.update("docs/control-center/facts/synthesized/" + identity + ".json" for identity in PARENTS + CONTEXT)
    require(citations == required, "Expected parent, raw, receipt and comparison citations")
    for path in citations:
        read(ROOT / path)

    snapshots = [snapshot(identity) for identity in RAW_IDS]
    require([item["observed_at"] for item in snapshots] == sorted(item["observed_at"] for item in snapshots), "Reversed snapshot order")
    data = [item["data"] for item in snapshots]
    ranked = [{entry["path"]: entry for entry in item["ranked"]} for item in data]
    for index, item in enumerate(data):
        stale = index == 1
        for source in (item["map"], item["source"]):
            require(source["state"] == ("stale" if stale else "ok"), "Freshness state mismatch")
            require((source["revision"] == source["current_revision"]) is (not stale), "Receipt-time source alignment mismatch")
        require(item["root_partial"] is stale and item["warning_count"] == int(stale), "Completeness or warning claim mismatch")
        require(item["truncated"] and snapshots[index]["query"]["limit"] == 8 and len(ranked[index]) == len(item["ranked"]) == 8, "Expected truncated eight-path ranking")
        require(item["metrics"]["reported_files"] == 210, "Reported-file count changed")
        for entry in item["ranked"]:
            require(entry["state"] == ("stale" if stale else "ok") and entry["partial"] is stale, "Ranked freshness mismatch")
            require(entry["metrics"]["lines_covered"] == entry["metrics"]["functions_covered"] == 0, "Returned zero-coverage claim mismatch")

    common = sorted(set(ranked[0]) & set(ranked[1]) & set(ranked[2]))
    require(len(common) == 7, "Expected seven persistent returned paths")
    for path in common:
        require(ranked[0][path]["metrics"] == ranked[1][path]["metrics"] == ranked[2][path]["metrics"], "Persistent metrics changed: " + path)
    require({path: entry["metrics"] for path, entry in ranked[1].items()} == {path: entry["metrics"] for path, entry in ranked[2].items()}, "Recovery interval returned metrics changed")
    departed = sorted(set(ranked[0]) - set(ranked[1]))
    entered = sorted(set(ranked[1]) - set(ranked[0]))
    require(departed == ["extensions/extensions.go"] and entered == ["internal/core/debug.go"], "Turnover claim mismatch")
    presence = ["extensions/extensions.go" in item for item in ranked]
    require(presence == [True, False, False], "Extensions omission no longer persists")

    intervals = []
    for index in (0, 1):
        before, after = data[index]["metrics"], data[index + 1]["metrics"]
        intervals.append({
            "from": RAW_IDS[index],
            "to": RAW_IDS[index + 1],
            "aggregate_delta": {key: value - before[key] for key, value in after.items()},
            "percentage_point_delta": {
                unit: round(100 * after[unit + "_covered"] / after[unit + "_total"] - 100 * before[unit + "_covered"] / before[unit + "_total"], 10)
                for unit in ("lines", "functions")
            },
        })
    expected = {
        "raw_ancestors": RAW_IDS,
        "shared_raw_ancestors": shared,
        "snapshots": snapshots,
        "intervals": intervals,
        "persistent_returned_paths": common,
        "persistent_returned_metrics": {path: ranked[0][path]["metrics"] for path in common},
        "persistent_returned_totals": {key: sum(ranked[0][path]["metrics"][key] for path in common) for key in data[0]["metrics"]},
        "ranking_turnover": {
            "departed": departed,
            "entered": entered,
            "recovery_interval_paths_equal": set(ranked[1]) == set(ranked[2]),
            "extensions_returned": presence,
            "extensions_coverage_after_departure": "unknown",
            "debug_coverage_before_entry": "unknown",
        },
        "limits": {
            "full_reported_file_membership": "unknown",
            "coverage_producing_executions": "unknown",
            "suite_configuration_environment_equivalence": "unknown",
            "ranking_turnover_cause": "unknown",
        },
    }
    require(fact["comparison"] == expected, "Structured comparison differs from original receipts")
    print("PASS fk827: 2 adjacent parents, 3 distinct raw ancestors, 1 shared ancestor; 7 persistent zero-covered paths; omission survives freshness recovery")


if __name__ == "__main__":
    main()
