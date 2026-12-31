"""Validate the delivery-boundary synthesis against saved source data only."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-2-delivery-boundary-evidence"
PARENTS = ["level-1-rootcontext-envelope-issue-contrast", "level-1-remote-delivery-size-envelope-boundaries"]
ISSUES = {1114: 2024, 1250: 2025, 1327: 2026}
HORIZON = "2026-12-24T13:58:42Z"
REVISION = "34b0c2408ff8016535043ae231d8a960e2181b71"
METADATA_AT_REVISION = BASE + "facts/synthesized/github-history-message-metadata-boundaries.md"
METADATA = BASE + "facts/synthesized/level-1-github-history-message-metadata-boundaries.json"
CONTEXT = [
    BASE + "facts/synthesized/level-1-request-header-roadmap-status.json",
    BASE + "facts/synthesized/level-2-request-header-backlog-cohort.json",
    BASE + "github-history.md",
]


def require(condition, message):
    """Reject an unsupported source-state claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular citation targets inside control-center."""
    target = (ROOT / path).resolve()
    require((ROOT / BASE).resolve() in target.parents and target.is_file(), "contained file: " + path)
    return target


def read(path):
    """Parse a saved JSON document as data."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Check labeled, unique, resolving repository citations."""
    paths = []
    for entry in item["evidence"]:
        require(bool(entry["label"].strip()), "citation label")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations: " + item["id"])
    return paths


def receipt_row(path, number, source):
    """Select exactly one original record at the saved collection horizon."""
    receipt = read(path)
    require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt kind")
    require(receipt["observed_at"] == HORIZON, "receipt horizon")
    rows = [row for row in receipt["data"] if row["number"] == number]
    require(len(rows) == 1, "unique receipt row: " + str(number))
    return rows[0]


def main():
    """Recompute ancestry and projections independently from original receipts."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 2, "level 2")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison", "state/kind")
    require(fact["derived_from"] == PARENTS, "exact direct inputs")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)

    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        relative = path.relative_to(ROOT).as_posix()
        item = read(relative)
        if "id" in item:
            index.setdefault(item["id"], []).append((relative, item))
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        relative = path.relative_to(ROOT).as_posix()
        text = contained(relative).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append((relative, {"id": identity}))

    def visit(identity, active):
        require(identity not in active and len(index.get(identity, [])) == 1, "unique acyclic identity: " + identity)
        path, item = index[identity][0]
        require(item["schema_version"] == "fact.v2" and type(item["level"]) is int and item["level"] >= 0, "lineage schema/level")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct inputs")
        require(not parents if item["level"] == 0 else len(parents) >= 2, "hierarchical input count")
        paths = citations(item)
        leaves = set()
        for parent_id in parents:
            require(len(index.get(parent_id, [])) == 1, "resolving parent")
            parent_path, parent = index[parent_id][0]
            require(parent["level"] == item["level"] - 1 and parent_path in paths, "cited adjacent parent")
            leaves.update(visit(parent_id, active + [identity]))
        return leaves if parents else {identity}

    leaves = visit(IDENTITY, [])
    parent_leaves = {identity: visit(identity, []) for identity in PARENTS}
    shared = parent_leaves[PARENTS[0]] & parent_leaves[PARENTS[1]]
    require(leaves == {"github-issue-" + str(number) for number in ISSUES}, "three unique raw issue ancestors")
    require(shared == {"github-issue-1327"}, "one shared ancestor")
    paths = [index[identity][0][0] for identity in PARENTS] + CONTEXT
    issues = []
    for number, year in ISSUES.items():
        identity = "github-issue-" + str(number)
        raw_path, raw = index[identity][0]
        receipt_path = BASE + "evidence/github-issues/github-issues-" + str(year) + "-20261224t135842z.json"
        require(raw["state"] == "observed" and raw["source_type"] == "github-issues", "raw issue identity")
        require(citations(raw) == [receipt_path] and raw["observation"]["observed_at"] == HORIZON, "raw receipt/horizon")
        row = receipt_row(receipt_path, number, "github-issues")
        fields = ("number", "url", "state", "state_reason", "closed_at", "closure", "related_prs")
        projection = {field: row[field] for field in fields}
        require(all(raw["observation"][field] == value for field, value in projection.items()), "raw agrees with receipt")
        projection.update({"fact_id": identity, "receipt": receipt_path, "saved_topic": raw["observation"]["topic"]})
        issues.append(projection)
        paths.extend([raw_path, receipt_path])

    pr_path = BASE + "facts/raw/github-pull-requests/github-pr-1356.json"
    pr_receipt = BASE + "evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json"
    pr = read(pr_path)
    require(pr["id"] == "github-pr-1356" and pr["level"] == 0 and pr["state"] == "observed", "supporting PR identity")
    require(len(index.get(pr["id"], [])) == 1 and citations(pr) == [pr_receipt], "unique supporting PR/receipt")
    require(pr["observation"]["observed_at"] == HORIZON, "PR horizon")
    row = receipt_row(pr_receipt, 1356, "github-pull-requests")
    fields = ("number", "url", "state", "base_branch", "head_sha", "merge_commit_sha", "merged_at", "related_issues")
    supporting_pr = {field: row[field] for field in fields}
    require(all(pr["observation"][field] == value for field, value in supporting_pr.items()), "raw PR agrees with receipt")
    supporting_pr.update({"fact_id": pr["id"], "receipt": pr_receipt})
    paths.extend([pr_path, pr_receipt])
    expected = {
        "observed_at": HORIZON,
        "ancestry": {"raw_by_parent": {identity: sorted(parent_leaves[identity]) for identity in PARENTS}, "shared_raw": sorted(shared), "unique_raw": sorted(leaves)},
        "issues": issues,
        "supporting_pr": supporting_pr,
    }
    require(fact["comparison"] == expected, "receipt-faithful projections and deduplicated lineage")
    require(set(citations(fact)) == set(paths) | {METADATA}, "parents, raw facts, original receipts and novelty context cited")
    require(fact["source_provenance"] == {"verified_at_revision": REVISION, "paths": sorted(set(paths) | {METADATA_AT_REVISION})}, "inspected task-base provenance")
    print("PASS: fk716-synthesis-lineage-receipt-fidelity; unique fact; adjacent acyclic lineage; 3 raw issue ancestors (1 shared); contained citations; original receipt status/merge fidelity")


if __name__ == "__main__":
    main()
