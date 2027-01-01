"""Reconstruct fk804 lineage and execution claims from saved JSON receipts.

This is read-only source inspection, not a quality/test runner or a novelty check.
Only data.runs defines execution membership; boundary references add no rows.
"""

import json
import re
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
JANUARY = "level-1-quality-recent-task-query-omission"
RECURRENCE = "level-2-quality-task-continuity-checkpoints"
DECEMBER = "level-1-quality-checkpoint-composition"
PAIRS = (
    ("quality-20261228t231142z", "quality-20261229t054136z"),
    ("quality-20270101t030251z", "quality-20270101t093356z"),
)


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(path):
    resolved = path.resolve()
    require(resolved.is_relative_to(ROOT), "Path escapes checkout: " + str(path))
    require(resolved.is_file(), "Missing source: " + str(path))
    return json.loads(resolved.read_text(encoding="utf-8"))


def fact_path(fact_id):
    if fact_id.startswith("quality-"):
        return CENTER / "facts/raw/quality" / (fact_id + ".json")
    return CENTER / "facts/synthesized" / (fact_id + ".json")


def fact(fact_id):
    value = read(fact_path(fact_id))
    require(value["id"] == fact_id, "Fact ID disagrees with filename: " + fact_id)
    require(value["schema_version"] == "fact.v2", "Wrong fact schema: " + fact_id)
    return value


def leaves(fact_id):
    value = fact(fact_id)
    if value["level"] == 0:
        return {fact_id}
    parents = value["derived_from"]
    require(len(parents) >= 2 and len(parents) == len(set(parents)), "Invalid lineage: " + fact_id)
    result = set()
    for parent in parents:
        require(fact(parent)["level"] == value["level"] - 1, "Nonadjacent parent: " + parent)
        result.update(leaves(parent))
    return result


def receipt(fact_id):
    value = read(CENTER / "evidence/quality" / (fact_id + ".json"))
    require(value["schema_version"] == "quality.v1", "Wrong receipt schema")
    return value


def counts(rows, field):
    result = {}
    for row in rows:
        key = row[field]
        result[key] = result.get(key, 0) + 1
    return result


def executions(fact_ids):
    result = {}
    for fact_id in fact_ids:
        source = receipt(fact_id)
        raw = fact(fact_id)
        rows = source["data"]["runs"]
        require(len(rows) == len({row["record_id"] for row in rows}), "Duplicate receipt row")
        observation = raw["observation"]
        require(raw["level"] == 0 and raw["state"] == "observed", "Expected original observation")
        require(observation["observed_at"] == source["observed_at"], "Collection time mismatch")
        require(observation["run_count"] == len(rows), "Raw run count mismatch")
        require(observation["outcomes"] == counts(rows, "quality_outcome"), "Raw outcomes mismatch")
        require(observation["longest_run_ms"] == max(row["duration_ms"] for row in rows), "Raw maximum mismatch")
        require(any(row["record_id"] == observation["longest_run_record_id"] and row["duration_ms"] == observation["longest_run_ms"] for row in rows), "Raw maximum identity mismatch")
        require(observation["parsed_runs"] == 0 and observation["failed_cases"] is None, "Parsing limits changed")
        require(source["data"]["failure_signatures"] == [], "Failure-signature limits changed")
        require(source["query"]["days"] == 3 and source["query"]["limit"] == 50 and source["query"]["has_more"] is False, "Query limits changed")
        for row in rows:
            record_id = row["record_id"]
            require(record_id not in result or result[record_id] == row, "Conflicting execution identity")
            require(re.fullmatch(r"[0-9a-f]{40}", row["revision"]) is not None, "Invalid measured revision")
            require(row["finished_at"] < source["observed_at"], "Execution finished after collection")
            result[record_id] = row
    return [result[record_id] for record_id in sorted(result)]


def accounting(rows):
    strata = []
    for population, profile in (("main", "main-evidence"), ("task", "run-quality")):
        group = [row for row in rows if (row["population"], row["profile"]) == (population, profile)]
        strata.append({"population": population, "profile": profile, "record_ids": [row["record_id"] for row in group], "run_count": len(group), "quality_outcomes": counts(group, "quality_outcome")})
    require(sum(group["run_count"] for group in strata) == len(rows), "Unexpected population/profile")
    return {"record_ids": [row["record_id"] for row in rows], "run_count": len(rows), "quality_outcomes": counts(rows, "quality_outcome"), "execution_states": counts(rows, "state"), "parser_statuses": counts(rows, "parser_status"), "strata": strata}


def cohort(fact_id):
    source = receipt(fact_id)
    return {"fact_id": fact_id, "observed_at": source["observed_at"], "query": source["query"], "limitations": source["limitations"], "record_ids": sorted(row["record_id"] for row in source["data"]["runs"]), "retained_main_boundary": source["data"]["retained_main_boundary"]}


def timestamp(stamp):
    match = re.fullmatch(r"(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.(\d+))?Z", stamp)
    require(match is not None, "Expected UTC timestamp")
    year, month, day, hour, minute, second = [int(value) for value in match.groups()[:6]]
    prior = year - 1
    months = (31, 28 + int(year % 4 == 0 and (year % 100 != 0 or year % 400 == 0)), 31, 30, 31, 30, 31, 31, 30, 31, 30, 31)
    ordinal = 365 * prior + prior // 4 - prior // 100 + prior // 400 + sum(months[:month - 1]) + day
    fraction = float("0." + (match.group(7) or "0"))
    return ordinal * 86400 + hour * 3600 + minute * 60 + second + fraction


def episode(pair, missing_id, overlap_id, duration):
    first, later = [receipt(fact_id) for fact_id in pair]
    recovery = later["query"]["checkpoint_recovery"]
    require(recovery == {"missing_record_id": missing_id, "overlap_record_id": overlap_id}, "Wrong recovery IDs")
    first_rows = {row["record_id"]: row for row in first["data"]["runs"]}
    missing, overlap = first_rows[missing_id], first_rows[overlap_id]
    require(missing_id not in {row["record_id"] for row in later["data"]["runs"]}, "Missing ID appears in incremental rows")
    require((missing["population"], missing["profile"], missing["state"], missing["quality_outcome"], missing["duration_ms"]) == ("task", "run-quality", "pass", "passed", duration), "Missing execution contract changed")
    require((overlap["population"], overlap["profile"], overlap["state"], overlap["quality_outcome"]) == ("main", "main-evidence", "pass", "passed"), "Overlap is not a main pass")
    boundary = later["data"]["retained_main_boundary"]
    require(boundary == {key: overlap[key] for key in boundary}, "Boundary disagrees with original execution")
    require(boundary["record_id"] == overlap_id, "Wrong boundary ID")
    require(timestamp(overlap["finished_at"]) < timestamp(missing["finished_at"]), "Overlap must predate missing task")
    age = timestamp(later["observed_at"]) - timestamp(missing["finished_at"])
    require(0 < age < 86400 and age < later["query"]["days"] * 86400, "Missing task is outside claimed recency")
    sample = first["data"]["timing_sample"]
    require(sample["record_id"] == missing_id and sample["truncated"] is True and sample["timed_events"] == 0, "Timing limits changed")
    return {"fact_ids": list(pair), "first_observed_at": first["observed_at"], "later_observed_at": later["observed_at"], "recovery_query": later["query"], "missing_execution": missing, "overlap_execution": overlap, "overlap_precedes_missing": True, "missing_finished_on_collection_day_or_previous_day": True}


def check_fact(fact_id, parents, source_ids):
    value = fact(fact_id)
    require(value["derived_from"] == list(parents), "Wrong direct parents: " + fact_id)
    require(value["state"] == "synthesized" and value["kind"] == "comparison", "Wrong synthesis state/kind")
    require(fact_id.startswith("level-" + str(value["level"]) + "-"), "Level/ID mismatch")
    require(leaves(fact_id) == set(source_ids), "Wrong raw ancestry")
    citations = set()
    for citation in value["evidence"]:
        require(isinstance(citation["label"], str) and citation["label"].strip(), "Unlabeled citation")
        path = Path(citation["path"])
        require(not path.is_absolute() and ".." not in path.parts, "Citation must be contained and relative")
        resolved = (ROOT / path).resolve()
        require(resolved.is_relative_to(CENTER.resolve()) and resolved.is_file(), "Missing or escaping citation")
        citations.add(citation["path"])
    for source_id in set(parents) | set(source_ids):
        require(fact_path(source_id).relative_to(ROOT).as_posix() in citations, "Uncited input: " + source_id)
    for source_id in source_ids:
        require("docs/control-center/evidence/quality/" + source_id + ".json" in citations, "Uncited receipt")
    comparison = value["comparison"]
    require(comparison["cohorts"] == [cohort(source_id) for source_id in source_ids], "Cohort provenance mismatch")
    rows = executions(source_ids)
    require(comparison["union"] == accounting(rows), "Execution accounting mismatch")
    require(comparison["boundary_additional_executions"] == 0, "Boundaries counted as executions")
    return comparison, rows


def main():
    january, january_rows = check_fact(JANUARY, PAIRS[1], PAIRS[1])
    recent_episode = episode(PAIRS[1], 13934, 13928, 1305334)
    require(january["episode"] == recent_episode, "January episode differs from receipts")
    require(len(january_rows) == 14 and counts(january_rows, "quality_outcome") == {"passed": 14}, "January totals changed")
    all_ids = PAIRS[0] + PAIRS[1]
    recurrence, union = check_fact(RECURRENCE, (DECEMBER, JANUARY), all_ids)
    require(recurrence["episodes"] == [episode(PAIRS[0], 13518, 13512, 926239), recent_episode], "Recurrence differs from receipts")
    parent_sets = {parent: {row["record_id"] for row in executions(sorted(leaves(parent)))} for parent in (DECEMBER, JANUARY)}
    require(recurrence["parent_run_counts"] == {parent: len(ids) for parent, ids in parent_sets.items()}, "Wrong parent counts")
    require(recurrence["shared_parent_execution_count"] == len(parent_sets[DECEMBER] & parent_sets[JANUARY]) == 0, "Wrong shared execution count")
    require(recurrence["shared_ancestors"] == sorted(leaves(DECEMBER) & leaves(JANUARY)) == [], "Wrong shared ancestors")
    require(len(union) == 34 and counts(union, "quality_outcome") == {"quality_evidence_unavailable": 1, "passed": 33}, "Combined totals changed")
    require(counts(union, "parser_status") == {"unknown": 34}, "Parser limits changed")
    print("fk804: 2 adjacent-level syntheses; 4 original cohorts; 34 unique executions (33 passed, 1 unavailable); task omissions 13518/13934 and main overlaps 13512/13928 reconstructed; citations contained. Editorial novelty remains review-owned.")


if __name__ == "__main__":
    main()
