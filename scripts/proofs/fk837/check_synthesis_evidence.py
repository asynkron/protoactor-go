"""Validate the saved failure-omission comparison without executing quality."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
FACT_ID = "level-1-quality-failed-task-query-omission"
PARENTS = ["quality-20270101t160505z", "quality-20270101t234542z"]


def load(path):
    return json.loads(path.read_text(encoding="utf-8"))


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def counts(rows, field):
    result = {}
    for row in rows:
        value = row[field]
        result[value] = result.get(value, 0) + 1
    return result


fact = load(CENTER / "facts/synthesized" / (FACT_ID + ".json"))
require(fact["derived_from"] == PARENTS, "Expected exactly the two original direct parents")
require(fact["level"] == 1, "Expected adjacent level-1 synthesis")
comparison = fact["comparison"]
receipts = []
all_rows = {}
cohorts = []
for parent_id in PARENTS:
    raw_path = "docs/control-center/facts/raw/quality/" + parent_id + ".json"
    receipt_path = "docs/control-center/evidence/quality/" + parent_id + ".json"
    raw = load(ROOT / raw_path)
    receipt = load(ROOT / receipt_path)
    receipts.append(receipt)
    require(raw["id"] == parent_id and raw["level"] == 0, "Parent identity/level changed")
    require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed", "Expected original observation")
    require(receipt["schema_version"] == "quality.v1", "Expected original quality receipt")
    require(raw["evidence"][0]["path"] == receipt_path, "Raw/receipt link changed")
    rows = receipt["data"]["runs"]
    observation = raw["observation"]
    require(observation["observed_at"] == receipt["observed_at"], "Collection times disagree")
    require(observation["run_count"] == len(rows), "Raw run count disagrees")
    require(observation["outcomes"] == counts(rows, "quality_outcome"), "Raw outcomes disagree")
    require(observation["parsed_runs"] == 0 and observation["failed_cases"] is None, "Unknown diagnosis changed")
    require(receipt["data"]["failure_signatures"] == [], "Unexpected failure signatures")
    for row in rows:
        require(row["record_id"] not in all_rows, "Incremental cohorts overlap")
        require(row["finished_at"] < receipt["observed_at"], "Execution/collection chronology changed")
        all_rows[row["record_id"]] = row
    cohorts.append({
        "fact_id": parent_id,
        "observed_at": receipt["observed_at"],
        "query": receipt["query"],
        "limitations": receipt["limitations"],
        "record_ids": sorted(row["record_id"] for row in rows),
        "retained_main_boundary": receipt["data"]["retained_main_boundary"],
    })
    require({raw_path, receipt_path} <= {item["path"] for item in fact["evidence"]}, "Missing source citations")
require(comparison["cohorts"] == cohorts, "Published cohorts must preserve original receipt metadata")

earlier, later = receipts
recovery = later["query"]["checkpoint_recovery"]
require(recovery == {"missing_record_id": 14004, "overlap_record_id": 14003}, "Recovery identities changed")
missing = all_rows[recovery["missing_record_id"]]
overlap = all_rows[recovery["overlap_record_id"]]
require((missing["population"], missing["profile"], missing["state"], missing["quality_outcome"]) ==
        ("task", "run-quality", "fail", "real_verification_failure"), "Missing execution must be a classified task failure")
require(missing["revision"] == "88806f01d923682a38653f54498fee7f4909905a", "Failed revision changed")
require((overlap["population"], overlap["profile"], overlap["quality_outcome"]) ==
        ("main", "main-evidence", "passed"), "Overlap must be a main pass")
require(overlap["finished_at"] < missing["finished_at"], "Overlap must predate failure")
boundary = later["data"]["retained_main_boundary"]
require(boundary == {key: overlap[key] for key in boundary}, "Boundary must repeat original execution")
later_rows = later["data"]["runs"]
require(len(later_rows) == 4 and len(earlier["data"]["runs"]) == 7, "Expected seven then four executions")
require(all(row["record_id"] != missing["record_id"] for row in later_rows), "Missing execution reappeared")
require(all((row["population"], row["profile"], row["quality_outcome"], row["state"]) ==
            ("main", "main-evidence", "passed", "pass") for row in later_rows), "Later cohort must contain only main passes")
require(all(row["revision"] != missing["revision"] for row in later_rows), "Later pass matches failed task revision")
require(all(row["finished_at"] > missing["finished_at"] for row in later_rows), "Expected later execution finishes")
require(comparison["episode"] == {
    "missing_execution": missing,
    "overlap_execution": overlap,
    "later_same_revision_record_ids": [],
    "missing_query_presence": "explicitly_absent",
}, "Published episode differs from original execution/query evidence")

rows = list(all_rows.values())
require(len(rows) == 11, "Expected eleven distinct incremental executions")
require(counts(rows, "quality_outcome") == {"passed": 10, "real_verification_failure": 1}, "Expected ten passes and one failure")
require(counts(rows, "population") == {"main": 10, "task": 1}, "Population accounting changed")
require(counts(rows, "parser_status") == {"unknown": 11}, "Parser details must remain unknown")
strata = []
for population, profile in [("main", "main-evidence"), ("task", "run-quality")]:
    subset = [row for row in rows if row["population"] == population and row["profile"] == profile]
    strata.append({"population": population, "profile": profile,
                   "record_ids": sorted(row["record_id"] for row in subset),
                   "quality_outcomes": counts(subset, "quality_outcome")})
require(comparison["union"] == {
    "record_ids": sorted(all_rows), "run_count": len(rows),
    "quality_outcomes": counts(rows, "quality_outcome"),
    "execution_states": counts(rows, "state"),
    "parser_statuses": counts(rows, "parser_status"), "strata": strata,
}, "Published union differs from independent accounting")
require(comparison["boundary_additional_executions"] == 0, "Repeated boundary adds no execution")
require(earlier["data"]["retained_main_boundary"]["record_id"] not in all_rows, "Outside boundary entered union")
sample = earlier["data"]["timing_sample"]
require(sample["record_id"] == missing["record_id"] and sample["available"] is True and
        sample["truncated"] is False and sample["timed_events"] == 0 and
        sample["failed_events"] == 0 and sample["at_least_one_second"] == 0 and
        sample["longest"] == [], "Expected available empty task timing sample")
require(comparison["timing_sample"] == sample, "Published timing sample changed")
require(comparison["unknowns"] == ["query_omission_cause", "failed_gate_phase", "test_identity",
                                    "suite_environment_equivalence", "present_task_outcome"], "Unknowns must remain explicit")
for receipt in receipts:
    require(receipt["query"]["days"] == 3 and receipt["query"]["has_more"] is False,
            "Expected bounded retained three-day queries")
print("Validated adjacent lineage, 11 executions (10 main passes, 1 task failure), repeated boundary and unknown diagnosis")
