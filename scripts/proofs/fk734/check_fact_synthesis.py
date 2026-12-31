"""Check level-3 delivery/completion lineage and saved evidence, without execution."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-3-delivery-versus-actor-completion-evidence"
PARENTS = [
    "level-2-delivery-boundary-evidence",
    "level-2-actor-completion-evidence-boundaries",
]
ISSUES = {391: 2020, 1016: 2024, 1114: 2024, 1139: 2025, 1145: 2025, 1250: 2025, 1327: 2026}
PRS = {1354: 1139, 1356: 1327, 1389: 1145}
HORIZON = "2026-12-24T13:58:42Z"


def require(condition, message):
    """Reject an unsupported source-state claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular evidence inside control-center."""
    target = (ROOT / path).resolve()
    require((ROOT / BASE).resolve() in target.parents and target.is_file(), "contained evidence: " + path)
    return target


def read(path):
    """Read JSON as data only."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(fact):
    """Check labeled, unique, resolving citations."""
    paths = []
    for entry in fact["evidence"]:
        require(isinstance(entry["label"], str) and bool(entry["label"].strip()), "citation label")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations")
    return set(paths)


def identity_index():
    """Index JSON identities and Markdown frontmatter without loading code."""
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        identity = json.loads(path.read_text(encoding="utf-8")).get("id")
        if identity:
            index.setdefault(identity, []).append(path.relative_to(ROOT).as_posix())
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append(path.relative_to(ROOT).as_posix())
    return index


def ancestors(identity, index, active):
    """Derive raw ancestry from actual adjacent-level edges, not cached summaries."""
    require(identity not in active, "acyclic lineage: " + identity)
    require(len(index.get(identity, [])) == 1, "unique lineage identity: " + identity)
    fact = read(index[identity][0])
    require(fact["schema_version"] == "fact.v2", "lineage schema")
    require(type(fact["level"]) is int and fact["level"] >= 0, "integer lineage level")
    if fact["level"] == 0:
        require(fact["state"] == "observed" and not fact.get("derived_from"), "observed leaf")
        return {identity}
    require(fact["state"] == "synthesized", "synthesized ancestor")
    parents = fact["derived_from"]
    require(bool(parents) and len(parents) == len(set(parents)), "unique nonempty lineage")
    result = set()
    for parent in parents:
        leaves = ancestors(parent, index, active + [identity])
        parent_fact = read(index[parent][0])
        require(parent_fact["level"] == fact["level"] - 1, "adjacent lineage: " + identity)
        result.update(leaves)
    return result


def observation(number, year, is_pr, index):
    """Reconcile a full saved observation with its original receipt metadata."""
    source = "github-pull-requests" if is_pr else "github-issues"
    identity = ("github-pr-" if is_pr else "github-issue-") + str(number)
    path = BASE + "facts/raw/" + source + "/" + identity + ".json"
    receipt = BASE + "evidence/" + source + "/" + source + "-" + str(year) + "-20261224t135842z.json"
    require(index.get(identity) == [path], "unique raw identity: " + identity)
    raw = read(path)
    require(raw["schema_version"] == "fact.v2" and raw["state"] == "observed", "raw schema/state")
    require(raw["kind"] == "observation" and raw["source_type"] == source, "raw kind/source")
    require(type(raw["level"]) is int and raw["level"] == 0 and not raw.get("derived_from"), "raw level")
    require(citations(raw) == {receipt}, "raw original receipt")
    original = read(receipt)
    require(original["source"] == source and original["schema_version"] == source + ".v1", "receipt kind")
    require(original["observed_at"] == HORIZON, "common collection horizon")
    rows = [row for row in original["data"] if row["number"] == number]
    require(len(rows) == 1, "unique receipt row: " + identity)
    row = rows[0]
    observed = raw["observation"]
    fields = ["number", "url", "state", "created_at", "updated_at", "closed_at"]
    fields += ["base_branch", "changed_files", "head_sha", "merge_commit_sha", "merged_at", "related_issues"] if is_pr else ["state_reason", "closure", "related_prs"]
    require(all(observed[field] == row[field] for field in fields), "receipt fidelity: " + identity)
    require(observed["repository"] == original["query"]["repository"] == "asynkron/protoactor-go", "repository")
    require(observed["observed_at"] == HORIZON, "observation horizon")
    if is_pr:
        require(observed["merged"] is True and observed["status"] == "merged", "positive merge evidence")
        require(row["state"] == "closed" and bool(row["merged_at"]) and row["base_branch"] == "dev", "dev merge")
        require(row["related_issues"] == [PRS[number]], "PR issue relationship")
    else:
        require(observed["status"] == row["state"] and bool(observed["topic"].strip()), "saved topic/status")
        if number == 1250:
            require(row["state"] == "open" and row["closure"] is None, "open header question")
        else:
            require(row["state"] == "closed" and row["state_reason"] == "completed", "positive completion evidence")
            require(row["closure"]["commit_sha"] is None, "unknown issue closing SHA")
        linked = [pr for pr, issue in PRS.items() if issue == number]
        require([link["number"] for link in row["related_prs"]] == linked, "recorded associations")
    return {"fact_id": identity, "receipt_path": receipt, "observation": observed}


def main():
    """Check the new fact's evidence contract without freezing narrative wording."""
    path = BASE + "facts/synthesized/" + IDENTITY + ".json"
    fact = read(path)
    index = identity_index()
    require(index.get(IDENTITY) == [path], "unique new identity")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(fact["state"] == "synthesized" and fact["kind"] in ("synthesis", "comparison"), "synthesized kind")
    require(type(fact["level"]) is int and fact["level"] == 3, "level 3")
    require(len(fact["derived_from"]) == 2 and set(fact["derived_from"]) == set(PARENTS), "exact direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)
    by_parent = {identity: sorted(ancestors(identity, index, [])) for identity in PARENTS}
    for identity in PARENTS:
        require(read(index[identity][0])["level"] == fact["level"] - 1, "adjacent direct parent")
    raw_sets = [set(by_parent[identity]) for identity in PARENTS]
    unique = sorted(raw_sets[0] | raw_sets[1])
    expected_raw = {"github-issue-" + str(number) for number in ISSUES}
    require(set(unique) == expected_raw, "seven unique issue ancestors; PRs are supporting only")
    expected_ancestry = {"raw_by_parent": by_parent, "shared_raw": sorted(raw_sets[0] & raw_sets[1]), "unique_raw": unique}
    comparison = fact["comparison"]
    require(comparison["ancestry"] == expected_ancestry, "deduplicated transitive ancestry")
    require(comparison["observed_at"] == HORIZON, "historical collection horizon")
    issues = [observation(number, year, False, index) for number, year in ISSUES.items()]
    prs = [observation(number, 2026, True, index) for number in PRS]
    for key, expected in (("issues", issues), ("supporting_prs", prs)):
        actual = comparison[key]
        require(len(actual) == len(expected), "projection count: " + key)
        require(sorted(actual, key=lambda item: item["fact_id"]) == sorted(expected, key=lambda item: item["fact_id"]), "full saved projection fidelity: " + key)
    for issue in issues:
        for link in issue["observation"]["related_prs"]:
            pr = next(item for item in prs if item["observation"]["number"] == link["number"])
            require(link["merged_at"] == pr["observation"]["merged_at"], "issue/PR merge-time join")
    required = {index[identity][0] for identity in PARENTS}
    required.add(BASE + "github-history.md")
    for item in issues + prs:
        required.add(index[item["fact_id"]][0])
        required.add(item["receipt_path"])
    require(required <= citations(fact), "complete supporting citations")
    print("PASS: fk734-synthesis-lineage-evidence-fidelity; exact adjacent parents; seven deduplicated issue ancestors; labeled resolving citations; seven issue and three PR projections match saved records and receipts")


if __name__ == "__main__":
    main()
