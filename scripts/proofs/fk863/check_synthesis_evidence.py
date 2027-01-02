"""Check saved Git contributor distribution, lineage and omission arithmetic."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-git-proof-addition-distribution"
PARENTS = [
    "git-1612330995054d7a0192044420fbe20ee16829f7",
    "git-58b129185b08983f3e58f86bf0c8b75d3536ecdd",
]
CONTEXT = [
    "level-1-git-proof-addition-concentration",
    "level-1-git-activity-composition",
    "level-2-tooling-measurement-reconciliation",
]
POLICY = "First-parent deltas. Moves count as delete/add. Binary files contribute paths only. Fact, evidence, checkpoint and task lineage proof files are excluded. For oversized diffs, inspect the recorded SHA in Git."


def require(condition, message):
    """Reject claims unsupported by the saved source records."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read(path):
    """Read an existing contained JSON citation as data."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "existing contained source: " + path)
    return json.loads(target.read_text(encoding="utf-8"))


def citations(fact):
    """Check separate supporting citations without adding lineage."""
    paths = []
    for entry in fact["evidence"]:
        require(bool(entry["label"].strip()), "citation label")
        read(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "distinct citations")
    return paths


def main():
    """Recompute the bounded distribution finding from both original receipts."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["schema_version"] == "fact.v2" and fact["id"] == IDENTITY, "publication identity")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison", "publication type")
    require(type(fact["level"]) is int and fact["level"] == 1, "level-1 publication")
    require(fact["derived_from"] == PARENTS, "two exact distinct direct parents")
    expected_citations = [BASE + "facts/synthesized/" + name + ".json" for name in CONTEXT]
    snapshots = []
    sha_sets = []
    for identity in PARENTS:
        raw_path = BASE + "facts/raw/git/" + identity + ".json"
        receipt_path = BASE + "evidence/git/" + identity + ".json"
        expected_citations.extend([raw_path, receipt_path])
        raw, receipt = read(raw_path), read(receipt_path)
        require(raw["id"] == identity and raw["schema_version"] == "fact.v2", "parent identity")
        require(type(raw["level"]) is int and raw["level"] == fact["level"] - 1, "adjacent lineage")
        require(raw["state"] == "observed" and raw["source_type"] == "git" and not raw.get("derived_from"), "observed Git leaf")
        require(citations(raw) == [receipt_path], "original receipt link")
        require(receipt["schema_version"] == "git-history.v1" and receipt["policy"] == POLICY, "schema and exclusions")
        commits = receipt["commits"]
        require(bool(commits), "nonempty retained population")
        shas = {commit["sha"] for commit in commits}
        require(len(shas) == len(commits), "unique execution-independent commit identities")
        sha_sets.append(shas)
        times = [commit["committed_at"] for commit in commits]
        require(times == sorted(times), "ordered retained commit times")
        rows = []
        for commit in commits:
            require(set(commit) == {"sha", "committed_at", "changes"} and bool(commit["changes"]), "explicit retained paths without omitted totals")
            changes = commit["changes"]
            require(len({change["path"] for change in changes}) == len(changes), "unique per-commit paths")
            for change in changes:
                require(all(type(change[key]) is int and change[key] >= 0 for key in ("added", "deleted")), "nonnegative line counts")
            rows.append({
                "sha": commit["sha"],
                "committed_at": commit["committed_at"],
                "proof_additions": sum(change["added"] for change in changes if change["path"].startswith("scripts/proofs/")),
                "all_additions": sum(change["added"] for change in changes),
            })
        changes = [change for commit in commits for change in commit["changes"]]
        total = sum(row["all_additions"] for row in rows)
        proof = sum(row["proof_additions"] for row in rows)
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
        require(raw["observation"] == observation and identity == "git-" + receipt["through_inclusive"], "raw and receipt agreement")
        largest = max(row["proof_additions"] for row in rows)
        leaders = [row for row in rows if row["proof_additions"] == largest]
        require(len(leaders) == 1, "unique largest proof contributor")
        top = leaders[0]
        remaining_proof, remaining_total = proof - largest, total - top["all_additions"]
        require(remaining_total > 0 and 2 * remaining_proof > remaining_total, "majority survives removing largest contributor's entire retained commit")
        omission_majorities = all(
            total > row["all_additions"] and 2 * (proof - row["proof_additions"]) > total - row["all_additions"]
            for row in rows
        )
        require(omission_majorities, "majority survives every single retained commit removal")
        snapshots.append({
            "input_id": identity,
            "raw_fact": raw_path,
            "receipt": receipt_path,
            "observation": observation,
            "policy": receipt["policy"],
            "retained_commit_time_first": times[0],
            "proof_contributor_count": sum(row["proof_additions"] > 0 for row in rows),
            "proof_additions": proof,
            "all_single_commit_removals_preserve_proof_majority": omission_majorities,
            "largest_proof_contributor": top,
            "after_removing_largest_commit": {
                "proof_additions": remaining_proof,
                "all_additions": remaining_total,
            },
        })
    require(set(citations(fact)) == set(expected_citations), "direct parents, receipts and named novelty context")
    require(fact["comparison"] == {"path_prefix": "scripts/proofs/", "snapshots": snapshots}, "every structured count and provenance field")
    require(snapshots[0]["observation"]["through_inclusive"] == snapshots[1]["observation"]["base_exclusive"], "contiguous revision intervals")
    require(not sha_sets[0].intersection(sha_sets[1]), "disjoint retained commit sets")
    require([row["proof_contributor_count"] for row in snapshots] == [27, 17], "published contributor counts")
    require([row["after_removing_largest_commit"] for row in snapshots] == [
        {"proof_additions": 3817, "all_additions": 6898},
        {"proof_additions": 1976, "all_additions": 2910},
    ], "published single-commit omission comparison")
    print("PASS: fk863 synthesis-evidence; adjacent lineage; citations; original receipt agreement; 27/17 contributors; every single-commit removal preserves majority; largest removal leaves 3817/6898 and 1976/2910")


if __name__ == "__main__":
    main()
