"""Validate recovery synthesis lineage and historical receipt projections."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-recovery-direction-and-membership"
PARENTS = ["github-issue-458", "github-issue-1133"]
HORIZON = "2026-12-24T13:58:42Z"
REVISION = "b3c58e1ccbab7edbf59bb59c42da8164549b1d05"
CONTEXT = [BASE + "github-history.md", BASE + "facts/synthesized/level-1-etcd-recovery-membership.json", BASE + "facts/synthesized/level-2-cluster-readiness-evidence.json"]


def require(condition, message):
    """Reject unsupported source-state claims."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve regular citation targets inside control-center."""
    target = (ROOT / path).resolve()
    require((ROOT / BASE).resolve() in target.parents and target.is_file(), "contained file: " + path)
    return target


def read(path):
    """Read saved JSON as data."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(fact):
    """Validate labeled, unique, resolving citations."""
    paths = []
    for entry in fact["evidence"]:
        require(bool(entry["label"].strip()), "citation label")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations")
    return paths


def receipt_row(path, number, source):
    """Select one original row and check collection provenance."""
    receipt = read(path)
    require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt kind")
    require(receipt["observed_at"] == HORIZON, "receipt horizon")
    rows = [row for row in receipt["data"] if row["number"] == number]
    require(len(rows) == 1, "unique receipt row")
    return rows[0]


def main():
    """Check adjacent inputs and independently reconstruct saved history."""
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        relative = path.relative_to(ROOT).as_posix()
        item = read(relative)
        if "id" in item:
            index.setdefault(item["id"], []).append((relative, item))
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append((path.relative_to(ROOT).as_posix(), {}))
    require(len(index.get(IDENTITY, [])) == 1, "unique synthesis identity")
    path, fact = index[IDENTITY][0]
    require(path == BASE + "facts/synthesized/" + IDENTITY + ".json", "filename/identity")
    require(fact["schema_version"] == "fact.v2" and fact["state"] == "synthesized", "synthesis schema/state")
    require(type(fact["level"]) is int and fact["level"] == 1 and fact["kind"] == "synthesis", "level/kind")
    require(fact["derived_from"] == PARENTS, "exact distinct direct parents")
    paths = list(CONTEXT)
    issues = []
    for number, year in [(458, 2021), (1133, 2024)]:
        identity = "github-issue-" + str(number)
        require(len(index.get(identity, [])) == 1, "unique input identity")
        raw_path, raw = index[identity][0]
        require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed" and raw["source_type"] == "github-issues", "raw issue schema/state")
        require(type(raw["level"]) is int and raw["level"] == fact["level"] - 1 and not raw.get("derived_from"), "adjacent raw input")
        receipt_path = BASE + "evidence/github-issues/github-issues-" + str(year) + "-20261224t135842z.json"
        require(citations(raw) == [receipt_path], "original issue citation")
        observation = raw["observation"]
        require(observation["observed_at"] == HORIZON and observation["repository"] == "asynkron/protoactor-go", "issue provenance")
        row = receipt_row(receipt_path, number, "github-issues")
        fields = ("number", "url", "state", "state_reason", "closed_at", "closure", "related_prs")
        projection = {field: row[field] for field in fields}
        require(all(observation[field] == value for field, value in projection.items()), "raw issue agrees with original receipt")
        projection.update({"fact_id": identity, "receipt": receipt_path, "saved_topic": observation["topic"]})
        issues.append(projection)
        paths.extend([raw_path, receipt_path])
    identity = "github-pr-1405"
    require(len(index.get(identity, [])) == 1, "unique supporting PR")
    pr_path, pr = index[identity][0]
    pr_receipt = BASE + "evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json"
    require(pr["schema_version"] == "fact.v2" and pr["state"] == "observed" and type(pr["level"]) is int and pr["level"] == 0, "supporting PR schema/level")
    require(citations(pr) == [pr_receipt], "original PR citation")
    require(pr["observation"]["observed_at"] == HORIZON and pr["observation"]["repository"] == "asynkron/protoactor-go", "PR provenance")
    row = receipt_row(pr_receipt, 1405, "github-pull-requests")
    fields = ("number", "url", "state", "base_branch", "head_sha", "merge_commit_sha", "merged_at", "related_issues")
    supporting_pr = {field: row[field] for field in fields}
    require(all(pr["observation"][field] == value for field, value in supporting_pr.items()), "raw PR agrees with original receipt")
    supporting_pr.update({"fact_id": identity, "receipt": pr_receipt})
    paths.extend([pr_path, pr_receipt])
    require(fact["retained_history"] == {"observed_at": HORIZON, "repository": "asynkron/protoactor-go", "issues": issues, "supporting_pr": supporting_pr}, "receipt-faithful structured history")
    require(set(citations(fact)) == set(paths), "parents, support, receipts and editorial context cited")
    require(fact["source_provenance"] == {"verified_at_revision": REVISION, "paths": sorted(paths)}, "task-base provenance")
    print("PASS: fk784-recovery-lineage; unique adjacent inputs; contained citations; original receipt status, relationships and provenance agree")


if __name__ == "__main__":
    main()
