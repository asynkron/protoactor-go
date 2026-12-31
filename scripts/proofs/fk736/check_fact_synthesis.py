"""Validate the startup/request fact's saved lineage and metadata as data only."""

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-startup-request-failure-feedback"
INPUTS = {772: 2023, 1105: 2024}
HORIZON = "2026-12-24T13:58:42Z"


def require(condition, message):
    """Reject an unsupported source-state claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve regular evidence files inside control-center."""
    target = (ROOT / path).resolve()
    require((ROOT / BASE).resolve() in target.parents and target.is_file(), "contained evidence: " + path)
    return target


def read(path):
    """Parse saved JSON without executing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(fact):
    """Check distinct, labeled, locally resolving citations."""
    paths = []
    for entry in fact["evidence"]:
        require(isinstance(entry["label"], str) and bool(entry["label"].strip()), "citation label")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "distinct citations")
    return set(paths)


def source(number, year):
    """Reconcile one direct level-0 observation with its original receipt."""
    identity = "github-issue-" + str(number)
    path = BASE + "facts/raw/github-issues/" + identity + ".json"
    receipt = BASE + "evidence/github-issues/github-issues-" + str(year) + "-20261224t135842z.json"
    raw = read(path)
    require(raw["id"] == identity and raw["schema_version"] == "fact.v2", "raw identity/schema")
    require(raw["state"] == "observed" and raw["kind"] == "observation", "raw state/kind")
    require(raw["source_type"] == "github-issues", "raw source")
    require(type(raw["level"]) is int and raw["level"] == 0 and not raw.get("derived_from"), "adjacent level-0 leaf")
    require(citations(raw) == {receipt}, "original receipt citation")
    original = read(receipt)
    require(original["source"] == "github-issues" and original["schema_version"] == "github-issues.v1", "receipt kind")
    require(original["observed_at"] == HORIZON, "receipt horizon")
    query = original["query"]
    require(query["repository"] == "asynkron/protoactor-go" and query["record_type"] == "issue", "receipt population")
    require(query["created_from"] == str(year) + "-01-01T00:00:00Z", "opening-year start")
    require(query["created_through"] == str(year) + "-12-31T23:59:59Z", "opening-year end")
    rows = [row for row in original["data"] if row["number"] == number]
    require(len(rows) == 1, "unique receipt row: " + identity)
    row = rows[0]
    observed = raw["observation"]
    for field in ("number", "url", "state", "state_reason", "created_at", "updated_at", "closed_at", "closure", "related_prs"):
        require(observed[field] == row[field], "receipt fidelity: " + identity + " " + field)
    require(observed["repository"] == query["repository"], "observation repository")
    require(observed["observed_at"] == HORIZON, "observation horizon")
    require(observed["status"] == row["state"] == "closed" and row["state_reason"] == "completed", "positive completed status")
    require(row["closed_at"].startswith("2026-01-16T"), "completed closure date")
    require(row["closure"]["commit_sha"] is None and row["related_prs"] == [], "missing recorded repair links")
    require(isinstance(observed["topic"], str) and bool(observed["topic"].strip()), "saved topic interpretation")
    return path, {
        "fact_id": identity,
        "receipt_path": receipt,
        "query": query,
        "limitations": original["limitations"],
        "observation": observed,
    }


def main():
    """Check evidence fidelity; leave editorial inference and novelty to review."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "fact identity/schema")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison", "fact state/kind")
    require(type(fact["level"]) is int and fact["level"] == 1, "level 1")
    parents = ["github-issue-" + str(number) for number in INPUTS]
    require(len(fact["derived_from"]) == 2 and set(fact["derived_from"]) == set(parents), "exact distinct direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)
    expected = []
    required = {BASE + "github-history.md"}
    for number, year in INPUTS.items():
        path, item = source(number, year)
        required.add(path)
        required.add(item["receipt_path"])
        expected.append(item)
    comparison = fact["comparison"]
    require(comparison["observed_at"] == HORIZON, "comparison horizon")
    actual = comparison["issues"]
    require(len(actual) == 2, "two saved issue projections")
    require(sorted(actual, key=lambda item: item["fact_id"]) == sorted(expected, key=lambda item: item["fact_id"]), "full observation/query/limitations fidelity")
    require(required == citations(fact), "exact supporting citations")
    print("PASS: fk736-fact-lineage-fidelity; exact adjacent parents; resolving citations; both full observations, query scopes and limitations match saved facts and receipt metadata")


if __name__ == "__main__":
    main()
