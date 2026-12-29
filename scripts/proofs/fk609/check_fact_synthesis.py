"""Check saved fact lineage and arithmetic; never execute repository code."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-2-tooling-measurement-reconciliation"
PARENTS = ["level-1-git-activity-composition", "level-1-architecture-file-growth-composition"]
PUBLICATIONS = ["4964385a8768ee957d5d31063c1f3eefc7ce186f", "2d436f491cc938b6a815a704ab8c61ca4271a288"]
BLOBS = ["d38f0f4bd9dd79c61b5a198395ee1d2127c2e583", "dd8bde6a5e9558c732e702c83ecb0975fdfe1377"]
GIT = ["git-1bfc4d5ac4f1a1d4f59b2fca0ab4d3d523fdb608", "git-b1eb52d6b87ae1625561e6239158d454c31c1616"]
ARCH = ["architecture-20261227t231717z", "architecture-20261228t195807z"]
CONTEXT = ["level-2-change-activity-structural-review", "level-2-architecture-retained-actor-growth"]


def require(condition, message):
    """Reject a claim unsupported by the saved source records."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read(path):
    """Read only contained JSON data."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing file: " + path)
    return json.loads(target.read_text(encoding="utf-8"))


def change(before, after):
    """Retain endpoints and their difference."""
    return {"before": before, "after": after, "delta": after - before}


def main():
    """Recompute published structured claims independently from original receipts."""
    facts = {}
    paths = {}
    for path in (ROOT / BASE / "facts").rglob("*.json"):
        item = read(path.relative_to(ROOT).as_posix())
        identity = item["id"]
        require(identity == path.stem and identity not in facts, "unique filename identity")
        facts[identity] = item
        paths[identity] = path.relative_to(ROOT).as_posix()
    identities = list(facts)
    for path in (ROOT / BASE / "facts").rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            identities.extend(re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE))
    require(len(identities) == len(set(identities)), "unique IDs including Markdown")
    require(IDENTITY in facts, "missing tooling reconciliation synthesis")
    fact = facts[IDENTITY]
    require(fact["schema_version"] == "fact.v2" and fact["level"] == 2, "fact.v2 level 2")
    require(fact["kind"] == "synthesis" and fact["state"] == "synthesized", "synthesis metadata")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exactly two named level-1 inputs")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and fact[field].strip(), "nonempty " + field)
    visited = set()

    def visit(identity, active):
        require(identity in facts and identity not in active, "resolving acyclic lineage")
        if identity in visited:
            return
        item = facts[identity]
        require(item["schema_version"] == "fact.v2", "lineage schema")
        cited = [entry["path"] for entry in item["evidence"]]
        require(len(cited) == len(set(cited)), "unique citations")
        for entry in item["evidence"]:
            target = (ROOT / entry["path"]).resolve()
            require(ROOT in target.parents and target.is_file() and entry["label"].strip(), "contained resolving citation")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct inputs")
        require(bool(parents) == (item["level"] > 0), "raw observation boundary")
        for parent in parents:
            require(parent in facts and facts[parent]["level"] == item["level"] - 1, "adjacent-level promotion")
            require(paths[parent] in cited, "cited direct input")
            visit(parent, active | {identity})
        visited.add(identity)

    visit(IDENTITY, set())
    cited = [entry["path"] for entry in fact["evidence"]]
    require(all(paths[key] in cited for key in visited if key != IDENTITY), "supporting raw ancestry cited")
    require(all(paths[key] in cited for key in CONTEXT), "closest novelty context cited")
    require(fact["input_provenance"] == {
        "inspected_task_base": "945d09064ab9df3c025019a9092c1fd99b679344",
        "parents": [{"id": identity, "path": paths[identity], "publication_revision": publication, "git_blob": blob} for identity, publication, blob in zip(PARENTS, PUBLICATIONS, BLOBS)],
    }, "separate task-base and immutable publication references")
    git_snapshots = []
    for index, identity in enumerate(GIT):
        reference = BASE + "evidence/git/" + identity + ".json"
        require(reference in cited and reference in [row["path"] for row in facts[identity]["evidence"]], "Git receipt citation")
        receipt = read(reference)
        require(receipt["schema_version"] == "git-history.v1", "Git receipt schema")
        commits = receipt["commits"]
        require(len({row["sha"] for row in commits}) == len(commits), "unique retained SHAs")
        counts = {key: 0 for key in ("docs_only", "proof_scripts_only", "root_markdown_only", "other_outside_docs")}
        retained = set()
        for commit in commits:
            changed = [row["path"] for row in commit["changes"]]
            require(bool(changed) and not commit.get("omitted_path_totals"), "explicit nonempty retained paths")
            retained.update(changed)
            if all(path.startswith("docs/") for path in changed):
                category = "docs_only"
            elif all(path.startswith("scripts/proofs/") for path in changed):
                category = "proof_scripts_only"
            elif all("/" not in path and path.endswith(".md") for path in changed):
                category = "root_markdown_only"
            else:
                category = "other_outside_docs"
            counts[category] += 1
        observation = {key: receipt[key] for key in ("base_exclusive", "through_inclusive")}
        observation.update({
            "commit_count": len(commits), "commits_outside_docs": len(commits) - counts["docs_only"],
            "distinct_paths": len(retained), "lines_added": sum(row["added"] for commit in commits for row in commit["changes"]),
            "lines_deleted": sum(row["deleted"] for commit in commits for row in commit["changes"]),
            "observed_at": max(commit["committed_at"] for commit in commits),
        })
        require(facts[identity]["observation"] == observation, "raw Git/receipt agreement")
        parent = facts[PARENTS[0]]["comparison"]["snapshots"][index]
        snapshot = {
            "input_id": identity, "raw_fact": paths[identity], "receipt": reference,
            "publication_revision": parent["publication_revision"], "observation": observation, "policy": receipt["policy"],
            "retained_commit_time_first": min(commit["committed_at"] for commit in commits),
            "retained_commit_time_last": max(commit["committed_at"] for commit in commits),
            "category_counts": counts,
            "retained_actor_paths": sorted(path for path in retained if path.startswith("actor/")),
            "retained_module_dependency_paths": sorted(path for path in retained if path.split("/")[-1] in ("go.mod", "go.sum")),
        }
        require(all(parent[key] == value for key, value in snapshot.items()), "level-1 Git agreement")
        git_snapshots.append(snapshot)
    require([list(row["category_counts"].values()) for row in git_snapshots] == [[4, 0, 4, 6], [3, 10, 2, 3]], "Git composition endpoints")
    records = []
    observations = []
    for identity in ARCH:
        reference = BASE + "evidence/architecture/" + identity + ".json"
        require(reference in cited and reference in [row["path"] for row in facts[identity]["evidence"]], "architecture receipt citation")
        receipt = read(reference)
        require(receipt["schema_version"] == "architecture.v1" and receipt["source"] == "architecture", "architecture receipt identity")
        data = receipt["data"]
        records.append(data)
        ranked = {row["path"]: row for row in data["ranked"]}
        require(len(ranked) == len(data["ranked"]) == data["total"] == 24, "24 unique ranked paths")
        groups = data["edge_groups"]
        edges = {"returned": sum(row["edges"] for row in groups), "static": sum(row["edges"] for row in groups if row["has_static"]), "observed": sum(row["edges"] for row in groups if row["has_observation"])}
        raw = {"observed_at": receipt["observed_at"], "revision": data["snapshot"]["code_revision"], "score": data["root_score"], "returned_edges": edges["returned"], "static_edges": edges["static"], "observed_edges": edges["observed"]}
        raw.update({key: data["root_metrics"][key] for key in ("cycle_pressure", "internal_dependencies", "model_relations", "production_files")})
        require(facts[identity]["observation"] == raw, "raw architecture/receipt agreement")
        require(ranked["scripts"]["partial"] is True and ranked["scripts"]["state"] == "unavailable" and ranked["scripts"]["score"] is None, "scripts scoring limit")
        require(data["page_complete"] is False and data["traversal_complete"] is True and edges == {"returned": 50, "static": 50, "observed": 0}, "separate relation/traversal boundaries")
        observations.append({
            "fact_id": identity, "receipt": reference, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"],
            "snapshot": data["snapshot"], "map": data["map"], "sources": data["sources"],
            "coverage": {key: data[key] for key in ("state", "total", "traversal_complete", "page_complete", "root_partial", "truncated", "warning_count")},
            "root_metrics": data["root_metrics"], "root_score": data["root_score"],
            "ranked_focus": [ranked[key] for key in ("scripts", "actor", "examples")], "edge_groups": groups, "edge_counts": edges,
        })
    before, after = records
    old = {row["path"]: row for row in before["ranked"]}
    new = {row["path"]: row for row in after["ranked"]}
    require(set(old) == set(new), "same ranked population")
    architecture = {
        "observations": observations,
        "root": {key: change(value, after["root_metrics"][key]) for key, value in before["root_metrics"].items()},
        "scripts_metrics": {key: change(value, new["scripts"]["metrics"][key]) for key, value in old["scripts"]["metrics"].items()},
        "changed_ranked_paths": sorted(key for key in old if old[key] != new[key]),
        "unchanged_ranked_paths": sorted(key for key in old if old[key] == new[key]),
    }
    architecture["root"]["score"] = change(before["root_score"], after["root_score"])
    require(architecture["changed_ranked_paths"] == ["scripts"] and len(architecture["unchanged_ranked_paths"]) == 23, "scripts alone changes")
    require(architecture["root"]["production_files"] == {"before": 492, "after": 505, "delta": 13}, "root file arithmetic")
    require(architecture["scripts_metrics"]["production_files"] == {"before": 7, "after": 20, "delta": 13}, "scripts file arithmetic")
    require(all(row["delta"] == 0 for key, row in architecture["root"].items() if key != "production_files"), "unchanged root coupling indicators")
    require(architecture == facts[PARENTS[1]]["comparison"], "level-1 architecture agreement")
    require(fact["comparison"] == {"git_snapshots": git_snapshots, "architecture": architecture}, "all published structured claims independently recomputed")
    require(git_snapshots[-1]["observation"]["through_inclusive"] != after["snapshot"]["code_revision"], "different measurement horizons retained")
    print("PASS: fk609-synthesis-source-state; adjacent acyclic lineage; resolving citations; Git 4/0/4/6 and 3/10/2/3; root 492->505, scripts 7->20; unchanged root coupling; parent agreement")


if __name__ == "__main__":
    main()
