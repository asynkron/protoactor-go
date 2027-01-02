"""Validate the saved evidence behind the January 2 revision rollup comparison."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
FACT_ID = "level-1-quality-revision-rollup-hidden-outcomes"
INPUT_IDS = ["quality-20270102t061623z", "quality-20270102t124825z"]


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def main():
    target = CENTER / "facts/synthesized" / (FACT_ID + ".json")
    require(target.is_file(), "Missing revision rollup synthesis")
    fact = read(target)
    index = {}
    for path in sorted((CENTER / "facts").rglob("*.json")):
        document = read(path)
        identifier = document.get("id")
        require(identifier not in index, "Duplicate fact ID: " + str(identifier))
        index[identifier] = document
    require(fact["id"] == FACT_ID and fact["level"] == 1, "Wrong publication identity or level")
    require(fact["derived_from"] == INPUT_IDS, "Direct lineage changed")
    for identifier in fact["derived_from"]:
        require(identifier in index, "Unresolved direct input: " + identifier)
        require(index[identifier]["level"] == fact["level"] - 1, "Nonadjacent direct input")
    require(len(set(fact["derived_from"])) == 2, "Direct inputs must be distinct")

    citations = {item["path"] for item in fact["evidence"]}
    rows = {}
    collections = []
    receipts = []
    for identifier in INPUT_IDS:
        raw_path = "docs/control-center/facts/raw/quality/" + identifier + ".json"
        receipt_path = "docs/control-center/evidence/quality/" + identifier + ".json"
        require({raw_path, receipt_path} <= citations, "Missing separate source citations")
        raw = read(ROOT / raw_path)
        receipt = read(ROOT / receipt_path)
        receipts.append(receipt)
        observation = raw["observation"]
        runs = receipt["data"]["runs"]
        require(raw["id"] == identifier and raw["level"] == 0, "Wrong raw input")
        require(receipt_path in {item["path"] for item in raw["evidence"]}, "Raw receipt link differs")
        require(observation["observed_at"] == receipt["observed_at"], "Collection times disagree")
        require(observation["run_count"] == len(runs), "Raw run count disagrees")
        outcomes = {}
        for row in runs:
            require(row["record_id"] not in rows, "Duplicate incremental execution")
            rows[row["record_id"]] = row
            outcomes[row["quality_outcome"]] = outcomes.get(row["quality_outcome"], 0) + 1
            require(row["finished_at"] < receipt["observed_at"], "Execution postdates collection")
            require((row["population"], row["profile"]) == ("main", "main-evidence"), "Population changed")
        require(outcomes == observation["outcomes"], "Raw outcomes disagree")
        require(observation["parsed_runs"] == 0 and observation["failed_cases"] is None, "Parser limits changed")
        require(receipt["data"]["failure_signatures"] == [], "Failure detail changed")
        collections.append({
            "fact_id": identifier,
            "observed_at": receipt["observed_at"],
            "query": receipt["query"],
            "limitations": receipt["limitations"],
            "record_ids": sorted(row["record_id"] for row in runs),
        })

    boundary = receipts[1]["data"]["retained_main_boundary"]
    require(boundary["record_id"] in rows, "Later boundary is not a shared execution")
    require(boundary == {key: rows[boundary["record_id"]][key] for key in boundary}, "Boundary identity differs")
    require(boundary["record_id"] in collections[0]["record_ids"], "Boundary does not link the cohorts")
    require(receipts[0]["data"]["retained_main_boundary"]["record_id"] not in rows, "Earlier boundary enters cohort")

    ordered = sorted(rows.values(), key=lambda row: (row["finished_at"], row["record_id"]))
    by_revision = {}
    outcomes = {}
    parsers = {}
    for row in ordered:
        by_revision.setdefault(row["revision"], []).append(row)
        outcomes[row["quality_outcome"]] = outcomes.get(row["quality_outcome"], 0) + 1
        parsers[row["parser_status"]] = parsers.get(row["parser_status"], 0) + 1
    rollup = []
    for revision, runs in sorted(by_revision.items()):
        passes = [row for row in runs if row["quality_outcome"] == "passed" and row["state"] == "pass"]
        require(bool(passes), "A revision has no retained pass")
        rollup.append({
            "revision": revision,
            "record_ids_by_finish": [row["record_id"] for row in runs],
            "latest_execution_id": runs[-1]["record_id"],
            "last_pass_id": passes[-1]["record_id"],
        })
    pairs = []
    for row in ordered:
        if row["quality_outcome"] == "quality_evidence_unavailable":
            successors = [candidate for candidate in by_revision[row["revision"]]
                          if candidate["finished_at"] > row["finished_at"]
                          and candidate["quality_outcome"] == "passed" and candidate["state"] == "pass"]
            require(row["state"] == "fail" and bool(successors), "Unavailable episode changed")
            pairs.append({"unavailable_execution": row, "later_pass": successors[0]})
    require(len(rows) == 12 and len(rollup) == 10 and len(pairs) == 2, "Bounded cohort changed")
    require(outcomes == {"passed": 10, "quality_evidence_unavailable": 2}, "Outcome counts changed")
    require(parsers == {"unknown": 12}, "Parser availability changed")
    require(all(item["latest_execution_id"] == item["last_pass_id"] for item in rollup), "Latest rollup no longer all passing")
    expected = {
        "collections": collections,
        "run_count": len(rows),
        "quality_outcomes": outcomes,
        "parser_statuses": parsers,
        "revision_count": len(rollup),
        "revisions_with_latest_pass": sum(rows[item["latest_execution_id"]]["quality_outcome"] == "passed" for item in rollup),
        "revision_rollup": rollup,
        "unavailable_then_pass": pairs,
        "repeated_boundary": boundary,
        "boundary_additional_executions": 0,
    }
    require(fact["comparison"] == expected, "Published comparison differs from original saved receipts")
    require(fact["limits"] == {
        "historical_outcomes_recovered": False,
        "equivalent_execution_conditions_established": False,
        "complete_history_established": False,
        "current_acceptance_established": False,
        "test_level_diagnosis_available": False,
    }, "Required evidence limitations changed")
    for citation in citations:
        require(citation.startswith("docs/control-center/") and ".." not in Path(citation).parts,
                "Citation escapes control-center")
        require((ROOT / citation).is_file(), "Missing supporting citation: " + citation)
    print("Validated 1 synthesis: 2 adjacent inputs, 12 executions, 10 latest-passing revisions, 2 unrecovered outcomes; boundary counted once")


if __name__ == "__main__":
    main()
