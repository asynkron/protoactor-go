"""Validate the failure-feedback synthesis against saved lineage and receipts."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
FACT_ID = "level-2-failure-feedback-progress"
PARENTS = {
    "level-1-startup-request-failure-feedback",
    "level-1-execution-safety-callback-progress",
}
ISSUES = {772, 1105, 795, 980, 1039, 1049}


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def contained_file(relative):
    path = (ROOT / relative).resolve()
    require(path.is_relative_to(ROOT) and path.is_file(), f"Invalid citation: {relative}")
    return path


def load_fact(fact_id):
    folder = "synthesized" if fact_id.startswith("level-") else "raw/github-issues"
    path = contained_file(f"docs/control-center/facts/{folder}/{fact_id}.json")
    fact = json.loads(path.read_text(encoding="utf-8"))
    require(fact["id"] == fact_id, f"ID mismatch: {path}")
    require(fact["schema_version"] == "fact.v2", f"Unexpected schema: {path}")
    for citation in fact["evidence"]:
        contained_file(citation["path"])
    return fact


def ancestors(fact):
    if fact["level"] == 0:
        require(fact["state"] == "observed", "Expected observed issue ancestor")
        return {fact["id"]}
    require(fact["state"] == "synthesized", "Expected synthesized parent")
    inputs = fact["derived_from"]
    require(len(inputs) >= 2 and len(set(inputs)) == len(inputs), "Invalid direct inputs")
    result = set()
    for fact_id in inputs:
        parent = load_fact(fact_id)
        require(parent["level"] == fact["level"] - 1, f"Non-adjacent input: {fact_id}")
        result.update(ancestors(parent))
    return result


fact = load_fact(FACT_ID)
require(fact["level"] == 2, "Expected level 2")
require(set(fact["derived_from"]) == PARENTS, "Unexpected direct parents")
lineage = ancestors(fact)
require(lineage == {f"github-issue-{number}" for number in ISSUES}, "Unexpected issue ancestry")
cited = {citation["path"] for citation in fact["evidence"]}
required_citations = {f"docs/control-center/facts/synthesized/{parent}.json" for parent in PARENTS}
observations = []
receipt_paths = set()
for fact_id in sorted(lineage):
    raw = load_fact(fact_id)
    observation = raw["observation"]
    number = observation["number"]
    require(fact_id == f"github-issue-{number}", "Issue number and ID disagree")
    year = observation["created_at"][:4]
    require(year in {"2023", "2024"}, "Unexpected opening-year receipt")
    receipt_path = f"docs/control-center/evidence/github-issues/github-issues-{year}-20261224t135842z.json"
    receipt = json.loads(contained_file(receipt_path).read_text(encoding="utf-8"))
    require(receipt["schema_version"] == "github-issues.v1", "Unexpected receipt schema")
    require(raw["source_type"] == receipt["source"] == "github-issues", "Collector mismatch")
    require(receipt["query"]["record_type"] == "issue", "Expected issue receipt")
    require(receipt["query"]["created_from"] == f"{year}-01-01T00:00:00Z", "Wrong receipt start")
    require(receipt["query"]["created_through"] == f"{year}-12-31T23:59:59Z", "Wrong receipt end")
    rows = [row for row in receipt["data"] if row["number"] == number]
    require(len(rows) == 1, f"Missing or duplicate receipt row: {number}")
    row = rows[0]
    for key in observation:
        if key not in {"topic", "status", "repository", "observed_at"}:
            require(observation[key] == row[key], f"Receipt mismatch: {number}/{key}")
    require(observation["status"] == row["state"], f"Status mismatch: {number}")
    require(observation["repository"] == receipt["query"]["repository"], "Repository mismatch")
    require(observation["observed_at"] == receipt["observed_at"], "Observation horizon mismatch")
    require(observation["observed_at"] == "2026-12-24T13:58:42Z", "Unexpected snapshot")
    require(observation["repository"] == "asynkron/protoactor-go", "Unexpected repository")
    require(row["state"] == "closed" and row["state_reason"] == "completed", "Expected completed closure")
    require(row["closure"]["commit_sha"] is None, "Unexpected closing commit")
    require(receipt_path in {item["path"] for item in raw["evidence"]}, "Raw receipt citation missing")
    required_citations.add(f"docs/control-center/facts/raw/github-issues/{fact_id}.json")
    required_citations.add(receipt_path)
    receipt_paths.add(receipt_path)
    observations.append(observation)

require(required_citations <= cited, "Missing supporting citations")
expected_snapshot = {
    "observed_at": "2026-12-24T13:58:42Z",
    "repository": "asynkron/protoactor-go",
    "issue_ids": sorted(lineage),
    "closed_completed_count": sum(item["state"] == "closed" and item["state_reason"] == "completed" for item in observations),
    "closing_commit_shas": sorted({item["closure"]["commit_sha"] for item in observations if item["closure"]["commit_sha"] is not None}),
    "receipt_paths": sorted(receipt_paths),
}
require(fact["source_snapshot"] == expected_snapshot, "Snapshot projection differs from saved evidence")
print("Validated 2 adjacent-level parents, 6 distinct issue ancestors, citations and original receipt metadata")
