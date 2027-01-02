"""Reconcile the published addition shares with the original saved Git receipts."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-git-proof-addition-concentration"
PARENTS = [
    "git-1612330995054d7a0192044420fbe20ee16829f7",
    "git-58b129185b08983f3e58f86bf0c8b75d3536ecdd",
]
CONTEXT = [
    BASE + "facts/synthesized/level-1-git-activity-composition.json",
    BASE + "facts/synthesized/level-1-git-change-stabilization-limits.json",
    BASE + "facts/synthesized/level-2-change-activity-structural-review.json",
]
POLICY = "First-parent deltas. Moves count as delete/add. Binary files contribute paths only. Fact, evidence, checkpoint and task lineage proof files are excluded. For oversized diffs, inspect the recorded SHA in Git."


def require(condition, message):
    """Reject a publication claim that disagrees with saved evidence."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve an existing local citation inside the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing citation: " + path)
    return target


def read(path):
    """Read saved JSON as data without importing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(fact):
    """Validate labels, existence, containment and uniqueness of citations."""
    paths = []
    for entry in fact["evidence"]:
        path = entry["path"]
        contained(path)
        require(isinstance(entry["label"], str) and bool(entry["label"].strip()), "citation label")
        paths.append(path)
    require(len(paths) == len(set(paths)), "distinct citations")
    return paths


def main():
    """Check adjacent lineage, receipt fidelity and every structured projection."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["schema_version"] == "fact.v2" and fact["id"] == IDENTITY, "publication identity")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison", "publication type")
    require(type(fact["level"]) is int and fact["level"] == 1, "level-1 comparison")
    require(fact["derived_from"] == PARENTS, "exactly two distinct direct Git inputs")
    for key in ("component", "title", "summary", "why", "how", "body"):
        require(isinstance(fact[key], str) and bool(fact[key].strip()), "nonempty " + key)
    cited = citations(fact)
    snapshots = []
    sha_sets = []
    expected_citations = list(CONTEXT)
    for identity in PARENTS:
        raw_path = BASE + "facts/raw/git/" + identity + ".json"
        receipt_path = BASE + "evidence/git/" + identity + ".json"
        expected_citations.extend([raw_path, receipt_path])
        raw = read(raw_path)
        receipt = read(receipt_path)
        require(raw["schema_version"] == "fact.v2" and raw["id"] == identity, "parent identity")
        require(type(raw["level"]) is int and raw["level"] == fact["level"] - 1, "adjacent parent level")
        require(not raw.get("derived_from"), "level-0 leaf lineage")
        require(raw["state"] == "observed" and raw["kind"] == "observation" and raw["source_type"] == "git", "observed Git parent")
        require(citations(raw) == [receipt_path], "parent cites its original receipt")
        require(receipt["schema_version"] == "git-history.v1" and receipt["policy"] == POLICY, "receipt schema and collector exclusions")
        commits = receipt["commits"]
        require(bool(commits), "nonempty saved interval")
        shas = {commit["sha"] for commit in commits}
        require(len(shas) == len(commits), "unique retained commits")
        sha_sets.append(shas)
        times = [commit["committed_at"] for commit in commits]
        require(times == sorted(times), "ordered saved commit times")
        for commit in commits:
            require(set(commit) == {"sha", "committed_at", "changes"} and bool(commit["changes"]), "complete explicit retained changes; no omitted totals")
            paths = [change["path"] for change in commit["changes"]]
            require(len(paths) == len(set(paths)), "one change per path per commit")
        changes = [change for commit in commits for change in commit["changes"]]
        for change in changes:
            for key in ("added", "deleted"):
                require(type(change[key]) is int and change[key] >= 0, "saved nonnegative line counts")
        total = sum(change["added"] for change in changes)
        proof = sum(change["added"] for change in changes if change["path"].startswith("scripts/proofs/"))
        observation = {
            "base_exclusive": receipt["base_exclusive"],
            "commit_count": len(commits),
            "commits_outside_docs": sum(any(not change["path"].startswith("docs/") for change in commit["changes"]) for commit in commits),
            "distinct_paths": len({change["path"] for change in changes}),
            "lines_added": total,
            "lines_deleted": sum(change["deleted"] for change in changes),
            "observed_at": times[-1],
            "through_inclusive": receipt["through_inclusive"],
        }
        require(raw["observation"] == observation, "raw observation independently reconciles to receipt")
        require(identity == "git-" + receipt["through_inclusive"], "parent identifies inclusive boundary")
        require(total > 0, "positive share denominator")
        snapshots.append({
            "input_id": identity,
            "raw_fact": raw_path,
            "receipt": receipt_path,
            "observation": observation,
            "policy": receipt["policy"],
            "retained_commit_time_first": times[0],
            "retained_commit_time_last": times[-1],
            "proof_additions": proof,
            "other_additions": total - proof,
            "proof_addition_share": {"numerator": proof, "denominator": total, "percent_rounded": (200 * proof + total) // (2 * total)},
        })
    require(set(cited) == set(expected_citations), "only direct inputs, original receipts and named review context cited")
    require(fact["comparison"] == {"path_prefix": "scripts/proofs/", "snapshots": snapshots}, "all published structured counts, boundaries, ratios and policy")
    earlier, later = snapshots
    require(earlier["observation"]["through_inclusive"] == later["observation"]["base_exclusive"], "contiguous revision intervals")
    require(not sha_sets[0].intersection(sha_sets[1]), "disjoint retained commit populations")
    require([(row["proof_additions"], row["observation"]["lines_added"]) for row in snapshots] == [(4019, 7100), (2166, 3100)], "published exact numerators and denominators")
    require(all(2 * row["proof_additions"] > row["observation"]["lines_added"] for row in snapshots), "proof majority in both intervals")
    require(later["proof_additions"] < earlier["proof_additions"] and later["observation"]["lines_added"] < earlier["observation"]["lines_added"], "contrary absolute declines")
    require(later["proof_additions"] * earlier["observation"]["lines_added"] > earlier["proof_additions"] * later["observation"]["lines_added"], "increasing share without float rounding")
    print("PASS: fk861-synthesis-evidence; two adjacent level-0 inputs; contained citations; raw/receipt reconciliation; 4019/7100 -> 2166/3100; declining additions, increasing majority share")


if __name__ == "__main__":
    main()
