"""Validate the execution/callback fact's saved lineage and metadata as data only."""

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-execution-safety-callback-progress"
INPUTS = {795: 2023, 980: 2023, 1039: 2024, 1049: 2024}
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
    require(row["closure"]["commit_sha"] is None, "no closing commit recorded")
    if number == 980:
        require(row["related_prs"] == [{"basis": ["timeline_cross_reference"], "merged_at": "2023-12-16T15:45:40Z", "number": 983, "state": "closed"}], "timeline-only PR association")
    else:
        require(row["related_prs"] == [], "no related PR recorded")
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
    require(len(fact["derived_from"]) == len(INPUTS) and set(fact["derived_from"]) == set(parents), "exact distinct direct parents")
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
    require(len(actual) == len(INPUTS), "four saved issue projections")
    require(sorted(actual, key=lambda item: item["fact_id"]) == sorted(expected, key=lambda item: item["fact_id"]), "full observation/query/limitations fidelity")
    pr_path = BASE + "facts/raw/github-pull-requests/github-pr-983.json"
    receipt = BASE + "evidence/github-pull-requests/github-pull-requests-2023-20261224t135842z.json"
    pr = read(pr_path)
    original = read(receipt)
    require(pr["id"] == "github-pr-983" and pr["schema_version"] == "fact.v2", "PR identity/schema")
    require(pr["level"] == 0 and pr["state"] == "observed" and pr["kind"] == "observation" and not pr.get("derived_from"), "supporting PR leaf")
    require(pr["source_type"] == "github-pull-requests" and citations(pr) == {receipt}, "PR receipt citation")
    require(original["schema_version"] == "github-pull-requests.v1" and original["source"] == "github-pull-requests", "PR receipt kind")
    require(original["observed_at"] == HORIZON, "PR receipt horizon")
    query = original["query"]
    require(query["repository"] == "asynkron/protoactor-go" and query["record_type"] == "pull_request", "PR population")
    require(query["created_from"] == "2023-01-01T00:00:00Z" and query["created_through"] == "2023-12-31T23:59:59Z", "PR opening-year scope")
    rows = [row for row in original["data"] if row["number"] == 983]
    require(len(rows) == 1, "unique supporting PR row")
    row = rows[0]
    observed = pr["observation"]
    for field in ("number", "url", "state", "created_at", "updated_at", "closed_at", "merged_at", "base_branch", "head_sha", "merge_commit_sha", "related_issues", "changed_files"):
        require(observed[field] == row[field], "PR receipt fidelity: " + field)
    require(observed["repository"] == query["repository"] and observed["observed_at"] == HORIZON, "PR observation identity")
    require(observed["merged"] is True and observed["status"] == "merged" and row["merged_at"] == "2023-12-16T15:45:40Z", "positive historical PR merge")
    require(observed["base_branch"] == "dev" and 980 in observed["related_issues"], "supporting merge branch and issue")
    require(comparison["supporting_prs"] == [{"fact_id": pr["id"], "receipt_path": receipt, "query": query, "limitations": original["limitations"], "observation": observed}], "full supporting PR projection")
    required.add(pr_path)
    required.add(receipt)
    require(required == citations(fact), "exact supporting citations")
    print("PASS: fk739-fact-lineage-fidelity; exact adjacent parents; resolving citations; four full observations and supporting PR, query scopes and limitations match saved facts and receipt metadata")


if __name__ == "__main__":
    main()
