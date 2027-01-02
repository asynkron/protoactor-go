"""Check adjacent lineage and saved receipt fidelity, without executing quality."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = "docs/control-center/"
FACT_ID = "level-2-quality-cross-outcome-task-omissions"
PARENTS = ["level-1-quality-recent-task-query-omission",
           "level-1-quality-failed-task-query-omission"]
PAIRS = [["quality-20270101t030251z", "quality-20270101t093356z"],
         ["quality-20270101t160505z", "quality-20270101t234542z"]]


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(relative):
    path = ROOT / relative
    require(path.resolve().is_relative_to(ROOT), "Source escapes checkout")
    require(path.is_file() and not path.is_symlink(), "Missing regular source: " + relative)
    return json.loads(path.read_text(encoding="utf-8"))


def counts(rows, key):
    result = {}
    for row in rows:
        value = row[key]
        result[value] = result.get(value, 0) + 1
    return result


fact = read(CENTER + "facts/synthesized/" + FACT_ID + ".json")
require(fact["level"] == 2 and fact["derived_from"] == PARENTS, "Expected exact adjacent parents")
cited = [item["path"] for item in fact["evidence"]]
require(len(cited) == len(set(cited)), "Duplicate citation")
for path in cited:
    read(path)

episodes = []
for index, parent_id in enumerate(PARENTS):
    parent_path = CENTER + "facts/synthesized/" + parent_id + ".json"
    require(parent_path in cited, "Missing parent citation")
    parent = read(parent_path)
    pair = PAIRS[index]
    require(parent["id"] == parent_id and parent["level"] == fact["level"] - 1,
            "Parent identity or adjacent level changed")
    require(parent["schema_version"] == "fact.v2" and parent["state"] == "synthesized",
            "Expected synthesized fact.v2 parent")
    require(parent["derived_from"] == pair, "Parent raw lineage changed")
    receipts = []
    for raw_id in pair:
        raw_path = CENTER + "facts/raw/quality/" + raw_id + ".json"
        receipt_path = CENTER + "evidence/quality/" + raw_id + ".json"
        require(raw_path in cited and receipt_path in cited, "Missing original source citation")
        raw, receipt = read(raw_path), read(receipt_path)
        require(raw["id"] == raw_id and raw["level"] == 0 and raw["state"] == "observed"
                and raw["schema_version"] == "fact.v2", "Expected original level-0 observation")
        require(receipt_path in [item["path"] for item in raw["evidence"]], "Raw/receipt link changed")
        require(receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality",
                "Wrong receipt type")
        rows = receipt["data"]["runs"]
        observation = raw["observation"]
        require(observation["observed_at"] == receipt["observed_at"], "Collection times disagree")
        require(observation["run_count"] == len(rows) and
                observation["outcomes"] == counts(rows, "quality_outcome"), "Raw accounting disagrees")
        require(observation["parsed_runs"] == 0 and observation["failed_cases"] is None and
                receipt["data"]["failure_signatures"] == [] and
                all(row["parser_status"] == "unknown" for row in rows), "Unknown diagnosis changed")
        require(receipt["query"]["days"] == 3 and receipt["query"]["limit"] == 50 and
                receipt["query"]["has_more"] is False, "Retained query bounds changed")
        require(all(row["finished_at"] < receipt["observed_at"] for row in rows), "Collection precedes execution")
        receipts.append(receipt)
    earlier, later = receipts
    recovery = later["query"]["checkpoint_recovery"]
    missing_id, overlap_id = [(13934, 13928), (14004, 14003)][index]
    require(recovery == {"missing_record_id": missing_id, "overlap_record_id": overlap_id},
            "Assigned omission/overlap identities changed")
    saved = {row["record_id"]: row for row in earlier["data"]["runs"]}
    missing, overlap = saved[missing_id], saved[overlap_id]
    state, outcome, revision = [
        ("pass", "passed", "e3f307c5ef8efe263a9ab8899f10170a59837e42"),
        ("fail", "real_verification_failure", "88806f01d923682a38653f54498fee7f4909905a"),
    ][index]
    require((missing["population"], missing["profile"], missing["state"],
             missing["quality_outcome"], missing["revision"]) ==
            ("task", "run-quality", state, outcome, revision), "Saved task classification changed")
    require((overlap["population"], overlap["profile"], overlap["state"], overlap["quality_outcome"]) ==
            ("main", "main-evidence", "pass", "passed"), "Expected contrary main pass")
    require(overlap["finished_at"] < missing["finished_at"] < earlier["observed_at"] < later["observed_at"],
            "Omission chronology changed")
    boundary = later["data"]["retained_main_boundary"]
    require(boundary == {key: overlap[key] for key in boundary} and boundary["record_id"] == overlap_id,
            "Boundary must repeat saved main execution")
    later_rows = later["data"]["runs"]
    require(missing_id not in [row["record_id"] for row in later_rows], "Missing task reappeared")
    require(all((row["population"], row["profile"], row["state"], row["quality_outcome"]) ==
                ("main", "main-evidence", "pass", "passed") for row in later_rows), "Later cohort must contain main passes")
    require(all(row["finished_at"] > missing["finished_at"] for row in later_rows), "Expected later passes")
    same_revision = sorted(row["record_id"] for row in later_rows if row["revision"] == missing["revision"])
    require(same_revision == [], "Later pass unexpectedly measures task revision")
    sample = earlier["data"]["timing_sample"]
    require(sample["record_id"] == missing_id and sample["available"] is True and
            sample["truncated"] == (index == 0) and sample["timed_events"] == 0 and
            sample["failed_events"] == 0 and sample["longest"] == [], "Task timing limits changed")
    episodes.append({
        "parent_id": parent_id, "fact_ids": pair,
        "first_observed_at": earlier["observed_at"], "later_observed_at": later["observed_at"],
        "recovery_query": later["query"], "query_limitations": later["limitations"],
        "missing_execution": missing, "overlap_execution": overlap,
        "missing_query_presence": "explicitly_absent",
        "later_record_ids": sorted(row["record_id"] for row in later_rows),
        "later_same_revision_record_ids": same_revision, "earlier_task_timing_sample": sample,
    })
require(fact["comparison"]["episodes"] == episodes, "Published comparison differs from original receipts")
print("fk843 evidence: exact adjacent parents, original citations, opposite task outcomes, older main overlaps, chronology and diagnostic limits verified")
