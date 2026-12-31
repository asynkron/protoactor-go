"""Validate the actor completion synthesis against saved source records only."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-2-actor-completion-evidence-boundaries"
PARENTS = {
    "level-1-mailbox-review-boundaries": ["github-issue-391", "github-issue-1016"],
    "level-1-actor-concurrency-review-boundaries": ["github-issue-1139", "github-issue-1145"],
}
ISSUES = {391: 2020, 1016: 2024, 1139: 2025, 1145: 2025}
PRS = {1354: 1139, 1389: 1145}
HORIZON = "2026-12-24T13:58:42Z"
PROVENANCE = {
    "verified_at_revision": "9fb431f65f13412e13a463aedd42433f82aa0fe2",
    "parents": {
        "level-1-mailbox-review-boundaries": {
            "publication_commit": "9df38c7f57d5c98f91f22cba90a8b6efeb384d98",
            "git_blob": "3b9954628c2ca86a58fa7ede9e7a3ff9501b2e06",
        },
        "level-1-actor-concurrency-review-boundaries": {
            "publication_commit": "2742aa958cfbb2c2182dc7b33bf04fb6f83aaa21",
            "git_blob": "7b4b91352924b7e7c02e3d4c6ba86d33cf7a9e5a",
        },
    },
}
CONTEXT = [
    BASE + "github-history.md",
    BASE + "facts/synthesized/level-2-delivery-boundary-evidence.json",
    BASE + "facts/synthesized/level-2-cluster-readiness-evidence.json",
]


def require(condition, message):
    """Reject an unsupported serialized claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular evidence within control-center."""
    target = (ROOT / path).resolve()
    require((ROOT / BASE).resolve() in target.parents and target.is_file(), "contained evidence: " + path)
    return target


def read(path):
    """Read JSON as data, without importing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Require unique labeled evidence paths that resolve."""
    paths = []
    for entry in item["evidence"]:
        require(isinstance(entry["label"], str) and bool(entry["label"].strip()), "citation label")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations")
    return paths


def identity_index():
    """Find duplicate relevant fact IDs across JSON and Markdown facts."""
    wanted = list(PARENTS) + [IDENTITY]
    wanted += ["github-issue-" + str(number) for number in ISSUES]
    wanted += ["github-pr-" + str(number) for number in PRS]
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        identity = json.loads(path.read_text(encoding="utf-8")).get("id")
        if identity in wanted:
            index.setdefault(identity, []).append(path.relative_to(ROOT).as_posix())
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                if identity in wanted:
                    index.setdefault(identity, []).append(path.relative_to(ROOT).as_posix())
    return index


def observation(number, year, is_pr, index):
    """Reconcile a raw observation with the selected original receipt row."""
    source = "github-pull-requests" if is_pr else "github-issues"
    identity = ("github-pr-" if is_pr else "github-issue-") + str(number)
    path = BASE + "facts/raw/" + source + "/" + identity + ".json"
    receipt = BASE + "evidence/" + source + "/" + source + "-" + str(year) + "-20261224t135842z.json"
    require(index.get(identity) == [path], "unique raw identity: " + identity)
    raw = read(path)
    require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed", "raw schema/state")
    require(raw["kind"] == "observation" and raw["source_type"] == source, "raw kind/source")
    require(type(raw["level"]) is int and raw["level"] == 0 and not raw.get("derived_from"), "level-0 observation")
    require(citations(raw) == [receipt], "original receipt citation")
    original = read(receipt)
    require(original["source"] == source and original["schema_version"] == source + ".v1", "receipt kind")
    require(original["observed_at"] == HORIZON, "shared collection horizon")
    require(original["query"]["repository"] == "asynkron/protoactor-go", "receipt repository")
    rows = [row for row in original["data"] if row["number"] == number]
    require(len(rows) == 1, "unique selected receipt row")
    row = rows[0]
    observed = raw["observation"]
    fields = ["number", "url", "state", "created_at", "updated_at", "closed_at"]
    fields += ["base_branch", "changed_files", "head_sha", "merge_commit_sha", "merged_at", "related_issues"] if is_pr else ["state_reason", "closure", "related_prs"]
    require(all(observed[field] == row[field] for field in fields), "receipt fidelity: " + identity)
    require(observed["observed_at"] == HORIZON and observed["repository"] == original["query"]["repository"], "observation scope")
    require(row["state"] == "closed", "historical closed status")
    if is_pr:
        require(observed["merged"] is True and observed["status"] == "merged", "merged observation")
        require(bool(row["merged_at"]) and row["base_branch"] == "dev", "recorded dev merge")
        require(row["related_issues"] == [PRS[number]], "PR issue relationship")
        require(all(re.fullmatch(r"[0-9a-f]{40}", row[field]) for field in ("head_sha", "merge_commit_sha")), "historical PR identities")
    else:
        require(observed["status"] == row["state"] and bool(observed["topic"].strip()), "saved status/topic")
        require(row["state_reason"] == "completed" and row["closure"]["commit_sha"] is None, "completed with no closing SHA")
        links = row["related_prs"]
        if number in (391, 1016):
            require(links == [], "absent recorded mailbox PR associations")
        else:
            pr_number = 1354 if number == 1139 else 1389
            require(len(links) == 1 and links[0]["number"] == pr_number, "separate recorded concurrency association")
            require(links[0]["basis"] == ["timeline_cross_reference", "pr_title"] and links[0]["state"] == "closed", "association basis/status")
    return {"fact_id": identity, "receipt_path": receipt, "query": original["query"], "limitations": original["limitations"], "observation": observed}


def main():
    """Validate adjacent lineage and independently reconstructed projections."""
    path = BASE + "facts/synthesized/" + IDENTITY + ".json"
    fact = read(path)
    index = identity_index()
    require(index.get(IDENTITY) == [path], "unique new identity")
    require(fact["schema_version"] == "fact.v2" and fact["id"] == IDENTITY, "schema/identity")
    require(fact["state"] == "synthesized" and fact["kind"] in ("synthesis", "comparison"), "state/kind")
    require(type(fact["level"]) is int and fact["level"] == 2, "level 2")
    require(len(fact["derived_from"]) == 2 and set(fact["derived_from"]) == set(PARENTS), "exact unique direct parents")
    require("outcome" not in fact, "omit unsupported outcome")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)
    cited = set(CONTEXT)
    ancestors = []
    for identity, expected in PARENTS.items():
        parent_path = BASE + "facts/synthesized/" + identity + ".json"
        require(index.get(identity) == [parent_path], "unique direct parent")
        parent = read(parent_path)
        require(parent["schema_version"] == "fact.v2" and parent["state"] == "synthesized", "parent schema/state")
        require(type(parent["level"]) is int and parent["level"] == fact["level"] - 1, "adjacent parent level")
        require(len(parent["derived_from"]) == 2 and set(parent["derived_from"]) == set(expected), "parent raw ancestry")
        citations(parent)
        ancestors += parent["derived_from"]
        cited.add(parent_path)
    unique = sorted(set(ancestors))
    require(len(ancestors) == len(unique) == 4, "four distinct transitive issue ancestors")
    issues = [observation(number, year, False, index) for number, year in ISSUES.items()]
    prs = [observation(number, 2026, True, index) for number in PRS]
    for issue in issues[2:]:
        link = issue["observation"]["related_prs"][0]
        matching = [pr for pr in prs if pr["observation"]["number"] == link["number"]]
        require(len(matching) == 1 and link["merged_at"] == matching[0]["observation"]["merged_at"], "issue/PR merge-time join")
    expected = {"observed_at": HORIZON, "ancestry": {"raw_by_parent": PARENTS, "shared_raw": [], "unique_raw": unique}, "issues": issues, "supporting_prs": prs}
    require(fact["comparison"] == expected, "published projections equal saved observations and original receipts")
    for item in issues + prs:
        source = "github-pull-requests" if item["fact_id"].startswith("github-pr-") else "github-issues"
        cited.add(BASE + "facts/raw/" + source + "/" + item["fact_id"] + ".json")
        cited.add(item["receipt_path"])
    require(set(citations(fact)) == cited, "complete labeled supporting citations")
    require(fact["input_provenance"] == PROVENANCE, "inspected parent publication/blob identities")
    print("PASS: fk729-synthesis-lineage-evidence-fidelity; adjacent unique parents; four distinct issue ancestors; resolving citations; four completed issues and two dev merges match original receipts")


if __name__ == "__main__":
    main()
