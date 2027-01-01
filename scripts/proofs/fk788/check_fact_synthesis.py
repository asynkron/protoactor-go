"""Validate directional feedback lineage and original historical evidence."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-2-failure-feedback-return-direction"
PARENTS = {
    "level-1-recovery-direction-and-membership": {"github-issue-458", "github-issue-1133"},
    "level-1-startup-request-failure-feedback": {"github-issue-772", "github-issue-1105"},
}
HORIZON = "2026-12-24T13:58:42Z"
REPOSITORY = "asynkron/protoactor-go"


def require(condition, message):
    """Reject unsupported source-state claims."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing citation files within control-center."""
    target = (ROOT / path).resolve()
    require((ROOT / BASE).resolve() in target.parents and target.is_file(), "contained file: " + path)
    return target


def read(path):
    """Read saved JSON without executing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(fact):
    """Check labeled, unique, resolving citations."""
    paths = []
    for entry in fact["evidence"]:
        require(bool(entry["label"].strip()), "citation label")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations")
    return paths


def receipt_row(path, number, source):
    """Select an original record with collection provenance."""
    receipt = read(path)
    require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt kind")
    require(receipt["observed_at"] == HORIZON, "receipt horizon")
    require(receipt["query"]["repository"] == REPOSITORY, "receipt repository")
    rows = [row for row in receipt["data"] if row["number"] == number]
    require(len(rows) == 1, "unique original row")
    return rows[0]


def main():
    """Reconstruct lineage and history independently from original receipts."""
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        relative = path.relative_to(ROOT).as_posix()
        fact = read(relative)
        if "id" in fact:
            index.setdefault(fact["id"], []).append((relative, fact))
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append((path.relative_to(ROOT).as_posix(), {}))
    require(len(index.get(IDENTITY, [])) == 1, "unique synthesis identity")
    path, fact = index[IDENTITY][0]
    require(path == BASE + "facts/synthesized/" + IDENTITY + ".json", "filename/identity")
    require(fact["schema_version"] == "fact.v2" and fact["state"] == "synthesized", "synthesis schema/state")
    require(type(fact["level"]) is int and fact["level"] == 2 and fact["kind"] == "synthesis", "level/kind")
    require(len(fact["derived_from"]) == 2 and set(fact["derived_from"]) == set(PARENTS), "exact direct parents")
    required_paths = {BASE + "github-history.md"}
    ancestors = set()
    for identity, expected in PARENTS.items():
        require(len(index.get(identity, [])) == 1, "unique direct input")
        parent_path, parent = index[identity][0]
        require(parent["schema_version"] == "fact.v2" and parent["state"] == "synthesized", "parent schema/state")
        require(type(parent["level"]) is int and parent["level"] == fact["level"] - 1, "adjacent direct input")
        require(len(parent["derived_from"]) == 2 and set(parent["derived_from"]) == expected, "parent ancestors")
        ancestors.update(parent["derived_from"])
        required_paths.add(parent_path)
    require(ancestors == {"github-issue-458", "github-issue-772", "github-issue-1105", "github-issue-1133"}, "four distinct ancestors")
    issues = []
    for number, year in [(458, 2021), (772, 2023), (1105, 2024), (1133, 2024)]:
        identity = "github-issue-" + str(number)
        require(len(index.get(identity, [])) == 1, "unique raw issue")
        raw_path, raw = index[identity][0]
        require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed" and raw["source_type"] == "github-issues", "raw issue schema/state")
        require(type(raw["level"]) is int and raw["level"] == 0 and not raw.get("derived_from"), "level-zero ancestor")
        receipt_path = BASE + "evidence/github-issues/github-issues-" + str(year) + "-20261224t135842z.json"
        require(citations(raw) == [receipt_path], "original issue citation")
        observation = raw["observation"]
        row = receipt_row(receipt_path, number, "github-issues")
        require(observation["observed_at"] == HORIZON and observation["repository"] == REPOSITORY, "raw provenance")
        fields = ("number", "url", "state", "state_reason", "closed_at", "closure", "related_prs")
        require(all(observation[field] == row[field] for field in fields), "raw issue agrees with original record")
        projection = {field: row[field] for field in ("number", "state", "state_reason", "closed_at", "related_prs")}
        projection.update({"fact_id": identity, "receipt": receipt_path, "closure_commit_sha": row["closure"]["commit_sha"], "saved_topic": observation["topic"]})
        issues.append(projection)
        required_paths.update([raw_path, receipt_path])
    require(len(index.get("github-pr-1405", [])) == 1, "unique supporting PR")
    pr_path, pr = index["github-pr-1405"][0]
    pr_receipt = BASE + "evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json"
    require(pr["schema_version"] == "fact.v2" and pr["state"] == "observed" and pr["source_type"] == "github-pull-requests", "PR schema/state")
    require(type(pr["level"]) is int and pr["level"] == 0 and not pr.get("derived_from"), "supporting PR level")
    require(citations(pr) == [pr_receipt], "original PR citation")
    require(pr["observation"]["observed_at"] == HORIZON and pr["observation"]["repository"] == REPOSITORY, "PR provenance")
    row = receipt_row(pr_receipt, 1405, "github-pull-requests")
    fields = ("number", "state", "base_branch", "merged_at", "merge_commit_sha", "related_issues")
    projection = {field: row[field] for field in fields}
    require(all(pr["observation"][field] == value for field, value in projection.items()), "raw PR agrees with original record")
    projection.update({"fact_id": "github-pr-1405", "receipt": pr_receipt})
    require(fact["retained_history"] == {"observed_at": HORIZON, "repository": REPOSITORY, "issues": issues, "supporting_pr": projection}, "receipt-faithful historical claims")
    required_paths.update([pr_path, pr_receipt])
    for identity in ["level-2-failure-feedback-progress", "level-2-cluster-readiness-evidence", "level-3-delivery-versus-actor-completion-evidence"]:
        require(len(index.get(identity, [])) == 1, "unique comparison context")
        required_paths.add(index[identity][0][0])
    require(set(citations(fact)) == required_paths, "direct inputs, original records and review context cited separately")
    print("PASS: fk788; two adjacent inputs; four distinct ancestors; contained citations; original issue and PR receipt projections agree")


if __name__ == "__main__":
    main()
