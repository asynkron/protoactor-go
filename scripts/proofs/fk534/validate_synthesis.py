"""Recompute fk534's retained-path composition from its two saved Git receipts."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
FACT_ID = "level-1-git-activity-composition"
INPUT_IDS = (
    "git-1bfc4d5ac4f1a1d4f59b2fca0ab4d3d523fdb608",
    "git-b1eb52d6b87ae1625561e6239158d454c31c1616",
)
PUBLICATIONS = (
    "e9d3a1827da0a21edb648aafb45d07f97416d1d2",
    "0d088d745b985d50bdafd4dc28c0513e1cd07c72",
)
INSPECTED_BASE = "acf1f0006b7c754214b6b1ebda8d955d6dfc1126"
POLICY = "First-parent deltas. Moves count as delete/add. Binary files contribute paths only. Fact, evidence, checkpoint and task lineage proof files are excluded. For oversized diffs, inspect the recorded SHA in Git."


def require(condition, message):
    """Reject inconsistent saved records with a bounded diagnostic."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read_json(reference):
    """Read contained saved JSON without executing repository code."""
    path = (ROOT / reference).resolve()
    require(ROOT in path.parents and path.is_file(), "missing or escaping input: " + reference)
    return json.loads(path.read_text(encoding="utf-8"))


def validate_fact(fact, fact_id, level, state, kind):
    """Check fact identity, hierarchy and required display content."""
    require(fact.get("schema_version") == "fact.v2" and fact.get("id") == fact_id, "fact identity/schema")
    require(type(fact.get("level")) is int and fact["level"] == level, "fact level")
    require(fact.get("state") == state and fact.get("kind") == kind, "fact state/kind")
    for field in ("title", "summary", "component"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), "missing " + field)


def snapshot(fact_id, publication):
    """Partition each nonempty retained commit once using only its listed paths."""
    raw_path = "docs/control-center/facts/raw/git/" + fact_id + ".json"
    receipt_path = "docs/control-center/evidence/git/" + fact_id + ".json"
    raw = read_json(raw_path)
    receipt = read_json(receipt_path)
    validate_fact(raw, fact_id, 0, "observed", "observation")
    require(raw.get("source_type") == "git" and not raw.get("derived_from"), "direct source lineage")
    require(receipt.get("schema_version") == "git-history.v1" and receipt.get("policy") == POLICY, "receipt schema/policy")
    require(any(entry.get("path") == receipt_path for entry in raw.get("evidence", [])), "raw fact receipt citation")
    commits = receipt["commits"]
    require(commits and len({entry["sha"] for entry in commits}) == len(commits), "empty or duplicate commit population")
    groups = {key: [] for key in ("docs_only", "proof_scripts_only", "root_markdown_only", "other_outside_docs")}
    outside = []
    all_paths = set()
    added = 0
    deleted = 0
    for commit in commits:
        require(not commit.get("omitted_path_totals"), "omitted paths require reassessment")
        changes = commit["changes"]
        paths = [entry["path"] for entry in changes]
        require(paths and len(paths) == len(set(paths)), "empty or duplicate retained paths")
        for path in paths:
            require(isinstance(path, str) and path and not path.startswith("/") and ".." not in path.split("/") and "\\" not in path, "invalid retained path")
        all_paths.update(paths)
        # Null line counts, if present, represent binary paths rather than text.
        added += sum(entry["added"] for entry in changes if entry["added"] is not None)
        deleted += sum(entry["deleted"] for entry in changes if entry["deleted"] is not None)
        if all(path.startswith("docs/") for path in paths):
            group = "docs_only"
        else:
            outside.append(commit["sha"])
            if all(path.startswith("scripts/proofs/") for path in paths):
                group = "proof_scripts_only"
            elif all("/" not in path and path.endswith(".md") for path in paths):
                group = "root_markdown_only"
            else:
                group = "other_outside_docs"
        groups[group].append(commit["sha"])
    observation = {
        "base_exclusive": receipt["base_exclusive"],
        "through_inclusive": receipt["through_inclusive"],
        "observed_at": commits[-1]["committed_at"],
        "commit_count": len(commits),
        "commits_outside_docs": len(outside),
        "distinct_paths": len(all_paths),
        "lines_added": added,
        "lines_deleted": deleted,
    }
    require(raw.get("observation") == observation, "raw observation differs from original receipt")
    require(fact_id == "git-" + receipt["through_inclusive"], "measured revision identity")
    return {
        "input_id": fact_id,
        "raw_fact": raw_path,
        "receipt": receipt_path,
        "publication_revision": publication,
        "observation": observation,
        "policy": receipt["policy"],
        "retained_commit_time_first": commits[0]["committed_at"],
        "retained_commit_time_last": commits[-1]["committed_at"],
        "category_commit_shas": groups,
        "category_counts": {key: len(value) for key, value in groups.items()},
        "outside_docs_share": {"numerator": len(outside), "denominator": len(commits)},
        "retained_actor_paths": sorted(path for path in all_paths if path.startswith("actor/")),
        "retained_module_dependency_paths": sorted(path for path in all_paths if path.split("/")[-1] in ("go.mod", "go.sum")),
    }


def main():
    """Validate direct lineage, resolved citations and the complete published arithmetic."""
    fact = read_json("docs/control-center/facts/synthesized/" + FACT_ID + ".json")
    validate_fact(fact, FACT_ID, 1, "synthesized", "comparison")
    require(isinstance(fact.get("body"), str) and fact["body"].strip(), "missing body")
    require(fact.get("derived_from") == list(INPUT_IDS) and len(set(INPUT_IDS)) == 2, "exactly two distinct level-0 direct inputs required")
    snapshots = [snapshot(fact_id, publication) for fact_id, publication in zip(INPUT_IDS, PUBLICATIONS)]
    earlier, later = snapshots
    require(earlier["observation"]["through_inclusive"] == later["observation"]["base_exclusive"], "noncontiguous revision intervals")
    populations = [set(sha for group in entry["category_commit_shas"].values() for sha in group) for entry in snapshots]
    require(not populations[0].intersection(populations[1]), "overlapping retained populations")
    for entry, expected in zip(snapshots, ((14, 10, 0, 4, 6), (18, 15, 10, 2, 3))):
        counts = entry["category_counts"]
        actual = (entry["observation"]["commit_count"], entry["observation"]["commits_outside_docs"], counts["proof_scripts_only"], counts["root_markdown_only"], counts["other_outside_docs"])
        require(actual == expected, "candidate counts changed; reassess conclusion")
    require(later["retained_actor_paths"] and later["retained_module_dependency_paths"], "missing contrary evidence")
    comparison = {"inspected_base_revision": INSPECTED_BASE, "snapshots": snapshots}
    require(fact.get("comparison") == comparison, "published comparison differs from recomputed receipts")
    evidence = fact.get("evidence", [])
    expected_paths = {entry[key] for entry in snapshots for key in ("raw_fact", "receipt")}
    require(len(evidence) == 4 and {entry.get("path") for entry in evidence} == expected_paths, "exact four resolving input/receipt citations required")
    for entry in evidence:
        require(isinstance(entry.get("label"), str) and entry["label"].strip(), "missing evidence label")
    print("PASS: fk534-git-activity-composition (two level-0 inputs promoted once; resolved citations; retained commits 14/18, outside docs 10/15, proof-script-only 0/10, root-Markdown-only 4/2, residual 6/3)")


if __name__ == "__main__":
    main()
