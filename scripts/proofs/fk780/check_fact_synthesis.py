"""Validate fk780's saved fact lineage and receipt-backed diagnostic examples."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
FACT_ID = "level-2-quality-diagnostic-selection"
PARENTS = [
    "level-1-quality-evidence-selection",
    "level-1-quality-outcome-parser-separation",
]
COHORTS = [
    "quality-20261229t054136z",
    "quality-20261229t120606z",
    "quality-20261231t134738z",
    "quality-20261231t204200z",
]


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def citation(item):
    path = (ROOT / item["path"]).resolve()
    require(path.is_relative_to(CENTER), "Citation escapes control-center")
    require(path.is_file(), "Missing citation: " + item["path"])
    return path


def counts(rows, field):
    return {value: sum(row[field] == value for row in rows) for value in sorted({row[field] for row in rows})}


def finish(row):
    # Pad the optional fractional seconds so all retained RFC3339 UTC values sort correctly.
    parts = row["finished_at"].removesuffix("Z").split(".")
    return (parts[0], parts[1].ljust(9, "0") if len(parts) == 2 else "000000000")


def main():
    index = {}
    for path in sorted((CENTER / "facts").rglob("*.json")):
        fact = read(path)
        identity = fact["id"]
        require(identity not in index, "Duplicate fact ID: " + identity)
        require(identity == path.stem, "Filename does not match ID: " + identity)
        index[identity] = fact

    require(FACT_ID in index, "Missing diagnostic synthesis")
    fact = index[FACT_ID]
    require(fact["schema_version"] == "fact.v2" and fact["state"] == "synthesized", "Invalid publication state")
    require(fact["kind"] == "synthesis" and fact["level"] == 2, "Expected level-2 synthesis")
    require(fact["derived_from"] == PARENTS, "Direct parents changed")
    ancestors = []
    cited = {citation(item) for item in fact["evidence"]}
    for parent_id in PARENTS:
        parent = index[parent_id]
        require(parent["level"] == fact["level"] - 1, "Nonadjacent direct parent")
        require(len(set(parent["derived_from"])) >= 2, "Parent lacks distinct inputs")
        require((CENTER / "facts/synthesized" / (parent_id + ".json")).resolve() in cited, "Uncited direct parent")
        for item in parent["evidence"]:
            citation(item)
        for identity in parent["derived_from"]:
            ancestor = index[identity]
            require(ancestor["level"] == 0 and ancestor["state"] == "observed", "Invalid original observation")
            for item in ancestor["evidence"]:
                citation(item)
            ancestors.append(identity)
    require(sorted(ancestors) == COHORTS, "Unexpected level-0 lineage")

    comparison = fact["comparison"]
    require([item["fact_id"] for item in comparison["cohorts"]] == COHORTS, "Cohorts differ from lineage")
    receipts = {}
    runs = {}
    for cohort in comparison["cohorts"]:
        identity = cohort["fact_id"]
        path = CENTER / "evidence/quality" / (identity + ".json")
        raw_path = CENTER / "facts/raw/quality" / (identity + ".json")
        require(path.resolve() in cited and raw_path.resolve() in cited, "Original evidence is not cited")
        receipt = read(path)
        receipts[identity] = receipt
        rows = receipt["data"]["runs"]
        require(cohort == {
            "fact_id": identity,
            "observed_at": receipt["observed_at"],
            "query": receipt["query"],
            "limitations": receipt["limitations"],
        }, "Collection provenance differs from receipt: " + identity)
        observation = index[identity]["observation"]
        require(observation["observed_at"] == receipt["observed_at"], "Observation time mismatch")
        require(observation["run_count"] == len(rows), "Raw run count mismatch")
        require(observation["outcomes"] == counts(rows, "quality_outcome"), "Raw outcomes mismatch")
        require(observation["parsed_runs"] == 0 and observation["failed_cases"] is None, "Raw parsed-detail limits changed")
        require(receipt["data"]["failure_signatures"] == [], "Failure-detail limits changed")
        require(all(row["parser_status"] == "unknown" for row in rows), "Receipt parser availability changed")
        for row in rows:
            key = row["record_id"]
            require(key not in runs or runs[key] == row, "Conflicting execution identity")
            runs[key] = row

    require(comparison["example_execution_ids"] == [13578, 13586, 13587, 13896], "Missing required diagnostic examples")
    require(comparison["examples"] == [runs[key] for key in comparison["example_execution_ids"]], "Example differs from original receipt")
    expected_cases = []
    for key in [13586, 13896]:
        revision = runs[key]["revision"]
        rows = sorted([row for row in runs.values() if row["revision"] == revision], key=finish)
        passed = [row for row in rows if row["quality_outcome"] == "passed"]
        latest = rows[-1]
        outcome = latest["quality_outcome"]
        require(outcome in {"quality_evidence_unavailable", "real_verification_failure"}, "Unexpected diagnostic outcome")
        expected_cases.append({
            "revision": revision,
            "record_ids_by_finish": [row["record_id"] for row in rows],
            "latest_execution_id": latest["record_id"],
            "last_pass_id": passed[-1]["record_id"] if passed else None,
            "quality_outcome": outcome,
            "parser_status": latest["parser_status"],
            "next_check": "recover_outcome_evidence" if outcome == "quality_evidence_unavailable" else "explain_classified_failure",
        })
    require(comparison["diagnostic_cases"] == expected_cases, "Revision chronology or diagnostic selection differs")
    receipt_rows = receipts["quality-20261229t120606z"]["data"]["runs"]
    require(comparison["other_source_pass_id"] == max(receipt_rows, key=finish)["record_id"] == 13587, "Incorrect later other-source pass")
    require(runs[13587]["quality_outcome"] == "passed" and runs[13587]["revision"] != runs[13586]["revision"], "Pass does not demonstrate source mismatch")
    require(finish(runs[13578]) < finish(runs[13586]) < finish(runs[13587]), "Example chronology changed")
    require(all(row["parser_status"] == "unknown" for row in comparison["examples"]), "Parser example changed")
    boundary = receipts["quality-20261231t134738z"]["data"]["retained_main_boundary"]
    require(boundary == {key: runs[13587][key] for key in boundary}, "Shared boundary reference differs from execution 13587")
    require(boundary["record_id"] == 13587, "Shared boundary identity changed")
    print("fk780: unique level-2 identity, adjacent lineage, contained citations, four receipt rows and two revision-specific diagnostic cases verified")


if __name__ == "__main__":
    main()
