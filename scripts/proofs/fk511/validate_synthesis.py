"""Validate the saved RootContext comparison against its retained records."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
FACT_ID = "level-1-rootcontext-envelope-issue-contrast"
PARENTS = ("github-issue-1250", "github-issue-1327")
ISSUE_DIR = "docs/control-center/evidence/github-issues/"
PR_RECORD = "docs/control-center/evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json"
PR_FACT = "docs/control-center/facts/raw/github-pull-requests/github-pr-1356.json"


def require(condition, message):
    if not condition:
        raise SystemExit("FAIL: " + message)


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def load_fact(path, state, kind, level):
    require(path.is_file(), "missing fact: " + str(path))
    fact = read_json(path)
    require(fact.get("schema_version") == "fact.v2" and fact.get("id") == path.stem, "invalid fact identity")
    require(fact.get("state") == state and fact.get("kind") == kind and type(fact.get("level")) is int and fact["level"] == level, "invalid fact metadata")
    for field in ("title", "summary", "component"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), "missing " + field)
    require(isinstance(fact.get("evidence"), list) and fact["evidence"], "missing evidence")
    for entry in fact["evidence"]:
        require(isinstance(entry, dict) and isinstance(entry.get("label"), str) and entry["label"].strip(), "invalid evidence label")
        reference = entry.get("path")
        require(isinstance(reference, str) and reference.startswith("docs/control-center/"), "invalid evidence path")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), "unresolved evidence: " + reference)
    return fact


def record(path, number):
    rows = [row for row in read_json(ROOT / path)["data"] if row["number"] == number]
    require(len(rows) == 1, "missing or duplicate record: " + str(number))
    return rows[0]


def main():
    synthesis = load_fact(FACTS / "synthesized" / (FACT_ID + ".json"), "synthesized", "comparison", 1)
    require(isinstance(synthesis.get("body"), str) and synthesis["body"].strip(), "missing body")
    lineage = synthesis.get("derived_from")
    require(isinstance(lineage, list) and len(lineage) == 2 and set(lineage) == set(PARENTS), "invalid direct lineage")
    evidence = {entry["path"] for entry in synthesis["evidence"]}
    for fact_id, year, number, state, reason in ((PARENTS[0], 2025, 1250, "open", None), (PARENTS[1], 2026, 1327, "closed", "completed")):
        fact_path = "docs/control-center/facts/raw/github-issues/" + fact_id + ".json"
        source = ISSUE_DIR + "github-issues-" + str(year) + "-20261224t135842z.json"
        fact = load_fact(ROOT / fact_path, "observed", "observation", 0)
        require(synthesis["level"] == fact["level"] + 1 and {fact_path, source} <= evidence, "missing parent or source citation")
        require(source in {entry["path"] for entry in fact["evidence"]}, "parent source missing")
        row = record(source, number)
        observation = fact["observation"]
        for field in ("number", "state", "state_reason", "related_prs", "closed_at"):
            require(observation[field] == row[field], "issue record mismatch: " + field)
        require(row["state"] == state and row["state_reason"] == reason, "issue status changed")
        if number == 1250:
            require(row["related_prs"] == [], "unexpected PR association")
        else:
            require(len(row["related_prs"]) == 1 and row["related_prs"][0]["number"] == 1356, "missing PR association")
            association = row["related_prs"][0]
    pr = load_fact(ROOT / PR_FACT, "observed", "observation", 0)
    require({PR_FACT, PR_RECORD} <= evidence and PR_RECORD in {entry["path"] for entry in pr["evidence"]}, "missing PR citations")
    row = record(PR_RECORD, 1356)
    for field in ("number", "state", "base_branch", "merge_commit_sha", "merged_at", "related_issues"):
        require(pr["observation"][field] == row[field], "PR record mismatch: " + field)
    require(row["state"] == "closed" and row["base_branch"] == "dev" and row["merged_at"] == "2026-12-23T00:37:46Z" and row["merge_commit_sha"] == "d965557ede89e2ca2a5cb2453335406b95bf086f" and row["related_issues"] == [1327], "PR merge changed")
    require(pr["observation"]["merged"] is True and association["state"] == row["state"] and association["merged_at"] == row["merged_at"], "PR association mismatch")
    count = 0
    for path in FACTS.rglob("*.json"):
        if read_json(path).get("id") == FACT_ID:
            count += 1
    for path in FACTS.rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            count += len([value for value in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE) if value == FACT_ID])
    require(count == 1, "synthesis ID must be unique")
    print("PASS: fk511-fact-lineage (identity, lineage, citations and retained issue/PR records)")


if __name__ == "__main__":
    main()
