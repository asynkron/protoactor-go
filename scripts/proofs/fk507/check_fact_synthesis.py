"""Validate fk507's saved fact hierarchy, evidence links and receipt arithmetic."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
SYNTHESIS_ID = "level-1-quality-duration-attribution"
INPUTS = ("quality-20261227t141431z", "quality-20261227t204120z")
REVISION = "48898ff4f11a7db476472d4069beceda9c0c54bd"


def require(condition, message):
    """Stop with a diagnostic for the saved source contract."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read_json(path):
    """Read committed analytical data without executing application code."""
    return json.loads(path.read_text(encoding="utf-8"))


def load_fact(path, state, kind, level):
    """Validate identity, hierarchy metadata and contained evidence files."""
    require(path.is_file(), "missing fact: " + str(path.relative_to(ROOT)))
    fact = read_json(path)
    require(fact.get("schema_version") == "fact.v2", "expected fact.v2")
    require(fact.get("id") == path.stem, "ID must match filename")
    require(fact.get("state") == state and fact.get("kind") == kind, "wrong state or kind")
    require(type(fact.get("level")) is int and fact["level"] == level, "wrong level")
    for field in ("title", "summary", "component"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), "missing " + field)
    require(isinstance(fact.get("evidence"), list) and fact["evidence"], "missing evidence")
    for entry in fact["evidence"]:
        require(isinstance(entry, dict), "expected evidence object")
        require(isinstance(entry.get("label"), str) and entry["label"].strip(), "missing evidence label")
        reference = entry.get("path")
        require(isinstance(reference, str) and reference.startswith("docs/control-center/"), "expected repository-relative evidence")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), "unresolved evidence: " + reference)
    return fact


def counts(rows, field):
    """Count each retained execution's value separately for each evidence axis."""
    return {value: sum(row[field] == value for row in rows) for value in sorted({row[field] for row in rows})}


def main():
    """Recompute the published comparison from the two fixed original receipts."""
    synthesis = load_fact(FACTS / "synthesized" / (SYNTHESIS_ID + ".json"), "synthesized", "comparison", 1)
    require(isinstance(synthesis.get("body"), str) and synthesis["body"].strip(), "missing body")
    lineage = synthesis.get("derived_from")
    require(isinstance(lineage, list) and len(lineage) == 2, "expected two direct inputs")
    require(all(isinstance(value, str) for value in lineage), "expected string IDs")
    require(set(lineage) == set(INPUTS), "wrong or duplicate direct lineage")
    evidence = {entry["path"] for entry in synthesis["evidence"]}
    runs = {}
    receipts = []
    cohorts = []
    for fact_id in INPUTS:
        path = FACTS / "raw/quality" / (fact_id + ".json")
        fact = load_fact(path, "observed", "observation", 0)
        require(synthesis["level"] == fact["level"] + 1, "must promote exactly once")
        reference = "docs/control-center/evidence/quality/" + fact_id + ".json"
        require(path.relative_to(ROOT).as_posix() in evidence and reference in evidence, "missing direct fact or original receipt citation")
        require(reference in {entry["path"] for entry in fact["evidence"]}, "direct input must link original receipt")
        receipt = read_json(ROOT / reference)
        require(receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality", "wrong receipt schema")
        rows = receipt["data"]["runs"]
        require(rows and len({row["record_id"] for row in rows}) == len(rows), "missing or duplicate cohort IDs")
        for row in rows:
            require(row["population"] == "main" and row["profile"] == "main-evidence", "changed execution population")
            require(type(row["duration_ms"]) is int and row["duration_ms"] >= 0, "invalid duration")
            record_id = row["record_id"]
            require(record_id not in runs or runs[record_id] == row, "conflicting execution identity")
            runs[record_id] = row
        observation = fact["observation"]
        require(observation["observed_at"] == receipt["observed_at"], "collection time mismatch")
        require(observation["run_count"] == len(rows) and observation["outcomes"] == counts(rows, "quality_outcome"), "observation/receipt outcome mismatch")
        require(observation["parsed_runs"] == sum(row["parser_status"] == "parsed" for row in rows), "parsed-run mismatch")
        longest = max(rows, key=lambda row: row["duration_ms"])
        require((observation["longest_run_record_id"], observation["longest_run_ms"]) == (longest["record_id"], longest["duration_ms"]), "longest-run mismatch")
        cohorts.append({"fact_id": fact_id, "record_ids": sorted(row["record_id"] for row in rows)})
        receipts.append(receipt)
    rows = list(runs.values())
    require(len(rows) == sum(len(receipt["data"]["runs"]) for receipt in receipts) == 16, "cohorts must contain 16 distinct executions")
    boundary = receipts[1]["data"]["retained_main_boundary"]
    require(boundary["record_id"] == 13246 and all(runs[13246][key] == value for key, value in boundary.items()), "later boundary must repeat the earlier execution")
    passing = [row["duration_ms"] for row in rows if row["quality_outcome"] == "passed"]
    same_revision = sorted((row for row in rows if row["revision"] == REVISION), key=lambda row: row["finished_at"])
    fields = ("record_id", "finished_at", "duration_ms", "state", "quality_outcome", "parser_status")
    comparison = {
        "cohorts": cohorts,
        "distinct_executions": len(rows),
        "distinct_revisions": len({row["revision"] for row in rows}),
        "execution_states": counts(rows, "state"),
        "quality_outcomes": counts(rows, "quality_outcome"),
        "parser_statuses": counts(rows, "parser_status"),
        "passing_duration_ms": {"min": min(passing), "max": max(passing)},
        "repeated_boundary_record_id": boundary["record_id"],
        "same_revision": {"revision": REVISION, "runs_by_finish": [{field: row[field] for field in fields} for row in same_revision]},
    }
    require(comparison["distinct_revisions"] == 13 and comparison["quality_outcomes"] == {"passed": 15, "quality_evidence_unavailable": 1}, "receipt population changed; reassess inference")
    require([row["record_id"] for row in same_revision] == [13224, 13228, 13229], "same-revision sequence changed")
    require(synthesis.get("comparison") == comparison, "published comparison differs from original receipts")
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
    print("PASS: fk507-fact-hierarchy (fact.v2, unique IDs, two level-0 inputs promoted once, local evidence links, 16 executions, receipt arithmetic and boundary deduplication)")


if __name__ == "__main__":
    main()
