"""Check fk777's historical quality comparison against its original saved receipts.

Shared fact.v2 text fields are checked by check_synthesis_format.py separately.
This source-only proof checks lineage and structured claims, not editorial novelty,
current quality, or the cause of the historical verification failure.
"""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
SYNTHESIS_ID = "level-1-quality-outcome-parser-separation"
INPUTS = ("quality-20261231t134738z", "quality-20261231t204200z")
CONTEXT = ("level-1-quality-evidence-selection", "level-2-quality-evidence-continuity")


def require(condition, message):
    """Stop when a saved source or published claim violates the contract."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read_json(path):
    """Load analytical source data without executing repository code."""
    require(path.is_file(), "missing source: " + str(path.relative_to(ROOT)))
    return json.loads(path.read_text(encoding="utf-8"))


def load_fact(path, state, kind, level):
    """Resolve fact identity, hierarchy metadata and contained citations."""
    fact = read_json(path)
    require(fact.get("schema_version") == "fact.v2", "expected fact.v2")
    require(fact.get("id") == path.stem, "ID must match filename")
    require(fact.get("state") == state and fact.get("kind") == kind, "wrong state or kind")
    require(type(fact.get("level")) is int and fact["level"] == level, "wrong level")
    require(isinstance(fact.get("evidence"), list) and fact["evidence"], "missing citations")
    for entry in fact["evidence"]:
        require(isinstance(entry, dict), "expected citation object")
        require(isinstance(entry.get("label"), str) and entry["label"].strip(), "missing citation label")
        reference = entry.get("path")
        require(isinstance(reference, str) and reference.startswith("docs/control-center/"), "expected local citation")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), "unresolved citation: " + reference)
    return fact


def counts(rows, field):
    """Count each execution once for one recorded evidence dimension."""
    return {value: sum(row[field] == value for row in rows) for value in sorted({row[field] for row in rows})}


def main():
    """Recompute the bounded comparison independently from both source receipts."""
    synthesis = load_fact(FACTS / "synthesized" / (SYNTHESIS_ID + ".json"), "synthesized", "comparison", 1)
    lineage = synthesis.get("derived_from")
    require(isinstance(lineage, list) and len(lineage) == 2, "expected exactly two direct inputs")
    require(all(isinstance(value, str) for value in lineage) and set(lineage) == set(INPUTS), "wrong or duplicate direct inputs")
    citations = {entry["path"] for entry in synthesis["evidence"]}
    for fact_id in CONTEXT:
        require("docs/control-center/facts/synthesized/" + fact_id + ".json" in citations, "missing novelty context citation")
    runs = {}
    receipts = []
    cohorts = []
    for fact_id in INPUTS:
        path = FACTS / "raw/quality" / (fact_id + ".json")
        fact = load_fact(path, "observed", "observation", synthesis["level"] - 1)
        reference = "docs/control-center/evidence/quality/" + fact_id + ".json"
        require(path.relative_to(ROOT).as_posix() in citations and reference in citations, "missing input or receipt citation")
        require(reference in {entry["path"] for entry in fact["evidence"]}, "input does not cite its original receipt")
        receipt = read_json(ROOT / reference)
        require(receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality", "wrong receipt schema")
        rows = receipt["data"]["runs"]
        require(rows and len({row["record_id"] for row in rows}) == len(rows), "duplicate cohort executions")
        for row in rows:
            require(row["population"] == "main" and row["profile"] == "main-evidence", "changed execution population")
            require(re.fullmatch(r"[0-9a-f]{40}", row["revision"]) is not None, "invalid measured revision")
            require(row["finished_at"] < receipt["observed_at"], "execution must finish before collection")
            require(row["record_id"] not in runs, "cohorts must be disjoint; reassess shared membership")
            runs[row["record_id"]] = row
        observation = fact["observation"]
        require(observation["observed_at"] == receipt["observed_at"], "collection time mismatch")
        require(observation["run_count"] == len(rows), "raw execution count differs from receipt")
        require(observation["outcomes"] == counts(rows, "quality_outcome"), "raw outcome counts differ from receipt")
        require(observation["parsed_runs"] == sum(row["parser_status"] == "parsed" for row in rows) == 0, "parsed detail changed")
        require(observation["failed_cases"] is None and receipt["data"]["failure_signatures"] == [], "detail availability changed")
        longest = max(rows, key=lambda row: row["duration_ms"])
        require((observation["longest_run_record_id"], observation["longest_run_ms"]) == (longest["record_id"], longest["duration_ms"]), "raw duration accounting differs")
        cohorts.append({
            "fact_id": fact_id,
            "observed_at": receipt["observed_at"],
            "query": receipt["query"],
            "limitations": receipt["limitations"],
            "record_ids": sorted(row["record_id"] for row in rows),
            "quality_outcomes": counts(rows, "quality_outcome"),
            "parsed_runs": observation["parsed_runs"],
            "failed_cases": observation["failed_cases"],
            "failure_signatures": receipt["data"]["failure_signatures"],
            "retained_main_boundary": receipt["data"]["retained_main_boundary"],
        })
        receipts.append(receipt)
    require([len(receipt["data"]["runs"]) for receipt in receipts] == [39, 4], "selected cohort sizes changed")
    rows = sorted(runs.values(), key=lambda row: row["finished_at"])
    require(len(rows) == 43, "expected 43 distinct executions")
    outcomes = counts(rows, "quality_outcome")
    require(outcomes == {"passed": 38, "quality_evidence_unavailable": 4, "real_verification_failure": 1}, "historical outcomes changed")
    require(counts(rows, "parser_status") == {"unknown": 43}, "historical parser statuses changed")
    boundary = receipts[1]["data"]["retained_main_boundary"]
    require(boundary["record_id"] == 13854 and all(runs[13854][key] == value for key, value in boundary.items()), "later boundary must repeat earlier execution")
    require(13854 in {row["record_id"] for row in receipts[0]["data"]["runs"]}, "boundary must belong to earlier cohort")
    require(receipts[0]["data"]["retained_main_boundary"]["record_id"] not in runs, "earlier boundary must remain outside union")
    failure = runs[13896]
    require(rows[-1] == failure and failure["revision"] == "acc014d4a2fb9378794d5e6862da48f71656a29b", "classified failure identity changed")
    require(failure["state"] == "fail" and failure["quality_outcome"] == "real_verification_failure", "failure classification changed")
    comparison = {
        "cohorts": cohorts,
        "distinct_executions": len(rows),
        "execution_states": counts(rows, "state"),
        "quality_outcomes": outcomes,
        "parser_statuses": counts(rows, "parser_status"),
        "runs_by_finish": rows,
        "classified_failure": failure,
        "repeated_boundary": boundary,
        "boundary_additional_executions": 0,
    }
    require(synthesis.get("comparison") == comparison, "published structured claims differ from original receipts")
    occurrences = {fact_id: 0 for fact_id in (SYNTHESIS_ID,) + INPUTS}
    for path in FACTS.rglob("*.json"):
        fact_id = read_json(path).get("id")
        if fact_id in occurrences:
            occurrences[fact_id] += 1
    for path in FACTS.rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for fact_id in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                if fact_id in occurrences:
                    occurrences[fact_id] += 1
    require(all(count == 1 for count in occurrences.values()), "fact IDs must be unique: " + str(occurrences))
    print("PASS: fk777-synthesis-evidence (adjacent lineage, resolving citations, original receipts, 43 distinct executions, 38 passed / 4 unavailable / 1 classified failure, 43 unknown parsers, repeated boundary adds zero)")


if __name__ == "__main__":
    main()
