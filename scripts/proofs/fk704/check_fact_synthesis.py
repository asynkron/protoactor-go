"""Validate the actor review synthesis against saved fact and receipt data only."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-4-actor-review-discharge-boundaries"
PARENTS = ["level-3-actor-review-selection", "level-3-architecture-review-horizons"]
COMMITS = ["763d399d3086ee3fc76ccad7f5e32aa47fcbe50a", "a28ad46751095ab3d3b34ca65e338090faaa0c90"]
ARCHITECTURE = ["architecture-20261226t061123z", "architecture-20261227t024733z", "architecture-20261227t231717z", "architecture-20261228t195807z", "architecture-20261229t164345z"]
FILES = [("project-health", "project-health-84d982f7903e7c9bbb7d0560db3c2112d4580f7e", "actor/actor_context.go"), ("test-coverage", "test-coverage-20261228t005609z", "actor/middleware/logging.go")]


def require(condition, message):
    """Reject an unsupported structured publication claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular data inside the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained input: " + path)
    return target


def read(path):
    """Read JSON without executing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Resolve unique, labeled local citations."""
    paths = []
    for entry in item["evidence"]:
        require(entry["path"].startswith(BASE) and entry["label"].strip(), "local labeled evidence")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "deduplicated citations: " + item["id"])
    return paths


def main():
    """Check adjacent lineage, ancestry union and original-receipt projections."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["schema_version"] == "fact.v2" and fact["id"] == IDENTITY, "schema/identity")
    require(type(fact["level"]) is int and fact["level"] == 4, "level 4")
    require(fact["state"] == "synthesized" and fact["kind"] == "synthesis", "state/kind")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exact direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and fact[field].strip(), "nonempty " + field)
    index = {}
    paths = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        relative = path.relative_to(ROOT).as_posix()
        item = read(relative)
        if "id" in item:
            index.setdefault(item["id"], []).append(item)
            paths[item["id"]] = relative
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = contained(path.relative_to(ROOT).as_posix()).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append({"id": identity})

    def visit(identity, active):
        require(identity not in active and len(index.get(identity, [])) == 1, "unique acyclic identity: " + identity)
        item = index[identity][0]
        require(item["schema_version"] == "fact.v2" and type(item["level"]) is int, "ancestry schema/level")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct inputs")
        require(not parents if item["level"] == 0 else len(parents) >= 2, "hierarchical input count")
        cited = citations(item)
        ancestors = {identity}
        for parent in parents:
            require(len(index.get(parent, [])) == 1, "resolving parent: " + parent)
            require(index[parent][0]["level"] == item["level"] - 1, "adjacent promotion")
            require(paths[parent] in cited, "cited direct input")
            ancestors.update(visit(parent, active + [identity]))
        return ancestors

    visit(IDENTITY, [])
    left = visit(PARENTS[0], [])
    right = visit(PARENTS[1], [])
    ancestors = left | right
    lineage = {"ancestor_ids": sorted(ancestors), "shared_ancestor_ids": sorted(left & right), "raw_ancestor_ids": sorted(identity for identity in ancestors if index[identity][0]["level"] == 0)}
    publications = []
    for identity, commit in zip(PARENTS, COMMITS):
        path = paths[identity]
        publications.append({"fact_id": identity, "path": path, "last_change_commit": commit, "url": "https://github.com/asynkron/protoactor-go/blob/" + commit + "/" + path})
    expected_paths = [paths[identity] for identity in ancestors]
    observations = []
    for source, identity, focus in [("architecture", identity, "actor") for identity in ARCHITECTURE] + FILES:
        receipt_path = BASE + "evidence/" + source + "/" + identity + ".json"
        expected_paths.append(receipt_path)
        raw = index[identity][0]
        require(raw["level"] == 0 and raw["state"] == "observed" and raw["kind"] == "observation", "raw observation")
        require(citations(raw) == [receipt_path], "original receipt link")
        receipt = read(receipt_path)
        require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt type")
        data = receipt["data"]
        ranked = {row["path"]: row for row in data["ranked"]}
        require(len(ranked) == len(data["ranked"]), "unique ranked population")
        observation = {"fact_id": identity, "receipt": receipt_path, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "map": data["map"], "focus": ranked[focus], "population": {"total": data["total"], "returned_paths": [row["path"] for row in data["ranked"]], "truncated": data["truncated"], "root_partial": data["root_partial"], "warning_count": data["warning_count"]}}
        if source == "architecture":
            observation.update({"snapshot": data["snapshot"], "sources": data["sources"], "state": data["state"], "traversal_complete": data["traversal_complete"], "page_complete": data["page_complete"]})
        elif source == "project-health":
            observation["sources"] = data["sources"]
        else:
            observation.update({"source": data["source"], "aggregate_metrics": data["metrics"]})
        observations.append(observation)
    arithmetic = {}
    for metric in ("internal_dependencies", "model_relations", "production_files"):
        values = [row["focus"]["metrics"][metric] for row in observations[:5]]
        arithmetic[metric] = {"observations": values, "interval_deltas": [values[i + 1] - values[i] for i in range(len(values) - 1)], "endpoint_delta": values[-1] - values[0]}
    expected = {"inspected_at_revision": "db93ae3f0448e3f0226fa453ea19d28e423eb0d6", "direct_publications": publications, "lineage": lineage, "observations": observations, "actor_arithmetic": arithmetic}
    require(fact["comparison"] == expected, "receipt-backed provenance, populations and arithmetic")
    require(set(citations(fact)) == set(expected_paths), "exact deduplicated ancestry and receipt citations")
    print("PASS: fk704-synthesis-lineage-evidence-fidelity; adjacent level-3 parents promoted to level 4; deduplicated ancestry; resolving citations; seven original-receipt projections and actor arithmetic")


if __name__ == "__main__":
    main()
