"""Validate the saved lineage and receipt claims of the fk832 synthesis."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = "docs/control-center/"
PARENTS = ["quality-20270101t093356z", "quality-20270101t160505z"]


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(relative):
    path = ROOT / relative
    require(path.resolve().is_relative_to(ROOT), "Citation escapes checkout")
    require(path.is_file() and not path.is_symlink(), "Missing regular citation: " + relative)
    return json.loads(path.read_text(encoding="utf-8"))


def counts(rows, key):
    result = {}
    for row in rows:
        value = row[key]
        result[value] = result.get(value, 0) + 1
    return result


fact = read(CENTER + "facts/synthesized/level-1-quality-empty-timing-diagnostic.json")
require(fact["derived_from"] == PARENTS, "Expected the two assigned direct inputs")
require(fact["level"] == 1, "Expected level 1")
cited = [item["path"] for item in fact["evidence"]]
require(len(cited) == len(set(cited)), "Duplicate citation")
for citation in cited:
    read(citation)

cohorts = []
unique = {}
receipts = []
for parent_id in PARENTS:
    raw_path = CENTER + "facts/raw/quality/" + parent_id + ".json"
    receipt_path = CENTER + "evidence/quality/" + parent_id + ".json"
    require(raw_path in cited and receipt_path in cited, "Missing direct source citation")
    raw = read(raw_path)
    receipt = read(receipt_path)
    receipts.append(receipt)
    require(raw["id"] == parent_id and raw["level"] == fact["level"] - 1, "Nonadjacent or wrong parent")
    require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed", "Expected observed fact.v2 parent")
    require(receipt_path in [item["path"] for item in raw["evidence"]], "Receipt not linked by parent")
    require(receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality", "Wrong receipt type")
    rows = receipt["data"]["runs"]
    row_ids = [row["record_id"] for row in rows]
    require(len(row_ids) == len(set(row_ids)), "Duplicate execution in a cohort")
    for row in rows:
        record_id = row["record_id"]
        require(record_id not in unique or unique[record_id] == row, "Conflicting repeated execution")
        unique[record_id] = row
    observation = raw["observation"]
    require(observation["observed_at"] == receipt["observed_at"], "Collection time mismatch")
    require(observation["run_count"] == len(rows), "Raw run count mismatch")
    require(observation["outcomes"] == counts(rows, "quality_outcome"), "Raw outcome mismatch")
    longest = max(rows, key=lambda row: row["duration_ms"])
    require(observation["longest_run_ms"] == longest["duration_ms"], "Raw maximum mismatch")
    require(observation["longest_run_record_id"] == longest["record_id"], "Raw maximum identity mismatch")
    require(observation["parsed_runs"] == 0 and observation["failed_cases"] is None, "Unexpected parsed evidence")
    cohorts.append({
        "fact_id": parent_id,
        "observed_at": receipt["observed_at"],
        "query": receipt["query"],
        "limitations": receipt["limitations"],
        "record_ids": sorted(row_ids),
        "observation": observation,
        "failure_signatures": receipt["data"]["failure_signatures"],
        "retained_main_boundary": receipt["data"]["retained_main_boundary"],
    })

rows = [unique[record_id] for record_id in sorted(unique)]
require(len(rows) == 15, "Expected 15 distinct included executions")
require(counts(rows, "quality_outcome") == {"passed": 14, "real_verification_failure": 1}, "Unexpected cohort outcomes")
require(counts(rows, "parser_status") == {"unknown": 15}, "Unexpected parser evidence")
require(all(not receipt["data"]["failure_signatures"] for receipt in receipts), "Unexpected failure signatures")
boundary = receipts[1]["data"]["retained_main_boundary"]
require(boundary["record_id"] == 13976, "Unexpected later boundary")
require(all(unique[13976][key] == value for key, value in boundary.items()), "Boundary identity mismatch")
require(13976 in cohorts[0]["record_ids"], "Boundary does not repeat earlier execution")
require(receipts[0]["data"]["retained_main_boundary"]["record_id"] == 13928 and 13928 not in unique, "Earlier boundary must remain excluded")
require(receipts[0]["query"]["checkpoint_recovery"] == {"missing_record_id": 13934, "overlap_record_id": 13928}, "Recovery mismatch")
require([receipt["query"]["total_count"] for receipt in receipts] == [46, 53], "Query populations changed")

failed = unique[14004]
require(failed == {
    "duration_ms": 356589,
    "finished_at": "2027-01-01T14:38:59.582758Z",
    "parser_status": "unknown",
    "population": "task",
    "profile": "run-quality",
    "quality_outcome": "real_verification_failure",
    "record_id": 14004,
    "revision": "88806f01d923682a38653f54498fee7f4909905a",
    "state": "fail",
}, "Assigned failure identity or outcome changed")
sample = receipts[1]["data"]["timing_sample"]
require(sample == {
    "at_least_one_second": 0, "available": True, "failed_events": 0,
    "longest": [], "record_id": failed["record_id"],
    "source_origin": "retained_native_task_log", "timed_events": 0,
    "truncated": False,
}, "Expected the attributed available, untruncated empty timing sample")
require(all(receipt["query"]["timing_sample_bytes"] == 65536 for receipt in receipts), "Sample bound changed")

strata = []
for population, profile in [("main", "main-evidence"), ("task", "run-quality")]:
    members = [row for row in rows if row["population"] == population and row["profile"] == profile]
    strata.append({"population": population, "profile": profile,
                   "record_ids": [row["record_id"] for row in members],
                   "quality_outcomes": counts(members, "quality_outcome")})
require(sum(len(group["record_ids"]) for group in strata) == 15, "Unexpected population/profile")
expected = {
    "cohorts": cohorts,
    "record_ids": sorted(unique),
    "distinct_executions": len(unique),
    "quality_outcomes": counts(rows, "quality_outcome"),
    "execution_states": counts(rows, "state"),
    "parser_statuses": counts(rows, "parser_status"),
    "strata": strata,
    "failed_execution": failed,
    "timing_sample": sample,
    "boundary_additional_executions": 0,
}
require(fact["comparison"] == expected, "Structured claims differ from original receipts")
print("fk832 evidence: adjacent parents, citations, 15 executions, boundary accounting and attributed empty timing sample verified")
