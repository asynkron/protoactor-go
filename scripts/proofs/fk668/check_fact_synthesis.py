"""Validate saved architecture fact lineage and arithmetic using JSON data only."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-2-architecture-endpoint-phase-review"
PARENTS = ["level-1-architecture-file-growth-composition", "level-1-architecture-growth-freshness-comparison"]
RAW = ["architecture-20261227t231717z", "architecture-20261228t195807z", "architecture-20261229t164345z"]
CONTEXT = ["level-2-tooling-measurement-reconciliation", "level-2-architecture-retained-actor-growth"]


def require(condition, message):
    """Reject unsupported source-state claims."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular inputs confined to the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Read JSON as data without importing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Validate unique local labeled citations."""
    paths = []
    for entry in item["evidence"]:
        require(entry["path"].startswith(BASE) and bool(entry["label"].strip()), "local labeled evidence")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations: " + item["id"])
    return paths


def main():
    """Resolve adjacent acyclic ancestry and recompute every structured comparison."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 2, "level 2")
    require(fact["state"] == "synthesized" and fact["kind"] == "synthesis", "state/kind")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exact direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        item = read(path.relative_to(ROOT).as_posix())
        if "id" in item:
            index.setdefault(item["id"], []).append(item)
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
        paths = citations(item)
        leaves = set()
        for parent_id in parents:
            require(len(index.get(parent_id, [])) == 1, "resolving parent")
            parent = index[parent_id][0]
            require(parent["level"] == item["level"] - 1, "one-level promotion")
            folder = "raw/architecture/" if parent["level"] == 0 else "synthesized/"
            require(BASE + "facts/" + folder + parent_id + ".json" in paths, "cited direct parent")
            leaves.update(visit(parent_id, active + [identity]))
        return leaves if parents else {identity}

    require(visit(IDENTITY, []) == set(RAW), "three deduplicated raw ancestors")
    require(visit(PARENTS[0], []) & visit(PARENTS[1], []) == {RAW[1]}, "one shared middle ancestor")
    expected_paths = [BASE + "facts/synthesized/" + identity + ".json" for identity in PARENTS + CONTEXT]
    observations = []
    populations = []
    ranked_paths = []
    for identity in RAW:
        raw_path = BASE + "facts/raw/architecture/" + identity + ".json"
        receipt_path = BASE + "evidence/architecture/" + identity + ".json"
        expected_paths.extend([raw_path, receipt_path])
        raw = read(raw_path)
        receipt = read(receipt_path)
        require(raw["id"] == identity and raw["state"] == "observed" and raw["kind"] == "observation", "raw observation")
        require(citations(raw) == [receipt_path], "raw receipt link")
        require(receipt["source"] == "architecture" and receipt["schema_version"] == "architecture.v1", "receipt type")
        data = receipt["data"]
        ranked = {row["path"]: row for row in data["ranked"]}
        require(len(ranked) == len(data["ranked"]), "unique ranked paths")
        ranked_paths.append(set(ranked))
        edges = data["edge_groups"]
        counts = {"returned": sum(row["edges"] for row in edges), "static": sum(row["edges"] for row in edges if row["has_static"]), "observed": sum(row["edges"] for row in edges if row["has_observation"])}
        expected_raw = {key: data["root_metrics"][key] for key in ("cycle_pressure", "internal_dependencies", "model_relations", "production_files")}
        expected_raw.update({"observed_at": receipt["observed_at"], "revision": data["snapshot"]["code_revision"], "score": data["root_score"], "returned_edges": counts["returned"], "static_edges": counts["static"], "observed_edges": counts["observed"]})
        require(raw["observation"] == expected_raw, "raw agrees with original receipt")
        observation = {"fact_id": identity, "receipt": receipt_path, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "snapshot": data["snapshot"], "map": data["map"], "sources": data["sources"], "coverage": {key: data[key] for key in ("state", "total", "traversal_complete", "page_complete", "root_partial", "truncated", "warning_count")}, "root_metrics": data["root_metrics"], "root_score": data["root_score"], "ranked_focus": [ranked[path] for path in ("scripts", "actor", "examples")], "edge_groups": edges, "edge_counts": counts}
        observations.append(observation)
        populations.append({"root": data["root_metrics"], "scripts": ranked["scripts"]["metrics"], "actor": ranked["actor"]["metrics"]})

    comparisons = {}
    for scope in ("root", "scripts", "actor"):
        comparisons[scope] = {}
        for metric in ("production_files", "internal_dependencies", "model_relations"):
            values = [population[scope][metric] for population in populations]
            comparisons[scope][metric] = {"observations": values, "interval_deltas": [values[1] - values[0], values[2] - values[1]], "endpoint_delta": values[2] - values[0]}
    expected = {"raw_ancestors": RAW, "shared_raw_ancestor": RAW[1], "observations": observations, "metrics": comparisons}
    require(fact["comparison"] == expected, "receipt-backed provenance, coverage and arithmetic")
    for parent_id, positions in zip(PARENTS, ((0, 1), (1, 2))):
        parent_observations = index[parent_id][0]["comparison"]["observations"]
        for parent_observation, position in zip(parent_observations, positions):
            expected_observation = dict(observations[position])
            expected_observation["ranked_focus"] = sorted(expected_observation["ranked_focus"], key=lambda row: row["path"])
            actual_observation = dict(parent_observation)
            actual_observation["ranked_focus"] = sorted(actual_observation["ranked_focus"], key=lambda row: row["path"])
            require(actual_observation == expected_observation, "parent observations agree with original receipts")
        require(len(parent_observations) == len(positions), "parent observation count")
    require(set(citations(fact)) == set(expected_paths), "exact parents, raw facts, receipts and novelty context citations")
    for identity in CONTEXT:
        require(len(index.get(identity, [])) == 1, "unique novelty context identity")
        require(index[identity][0]["derived_from"] != PARENTS, "distinct existing synthesis lineage")
    # These are intentional published claims, not assertions about implementation shape.
    claims = []
    for scope, metric in (("root", "production_files"), ("scripts", "production_files"), ("actor", "production_files"), ("actor", "internal_dependencies"), ("actor", "model_relations")):
        values = comparisons[scope][metric]
        sequence = "/".join(str(value) for value in values["observations"])
        deltas = "/".join(f"{value:+d}" for value in values["interval_deltas"])
        endpoint = values["endpoint_delta"]
        claims.append(scope + " " + metric + ": " + sequence + "; intervals " + deltas + f"; endpoint {endpoint:+d}.")
    require(" ".join(claims) in fact["body"], "published numerical paragraph agrees with receipts")
    require([item["map"]["state"] for item in observations] == ["ok", "ok", "stale"], "freshness sequence")
    require([item["coverage"]["state"] for item in observations] == ["ok", "ok", "incomplete"], "coverage sequence")
    require([item["coverage"]["traversal_complete"] for item in observations] == [True, True, False], "traversal sequence")
    require([item["coverage"]["root_partial"] for item in observations] == [False, False, True], "root partial sequence")
    require(all(not item["coverage"]["page_complete"] for item in observations), "incomplete relation pages")
    require(all(paths == ranked_paths[0] for paths in ranked_paths), "equal returned ranked populations")
    require(len({item["root_score"] for item in observations}) == 1, "unchanged root scores")
    actor_rows = [item["ranked_focus"][1] for item in observations]
    require(len({row["score"] for row in actor_rows}) == 1, "unchanged actor scores")
    for metric in ("cycle_pressure", "merge_pressure"):
        require(observations[2]["root_metrics"][metric] < observations[1]["root_metrics"][metric], "later root pressure decreases")
    require(actor_rows[2]["metrics"]["merge_pressure"] < actor_rows[1]["metrics"]["merge_pressure"], "later actor merge pressure decreases")
    require(all(item["ranked_focus"][2]["metrics"] == observations[0]["ranked_focus"][2]["metrics"] for item in observations), "unchanged examples metrics")
    require(all(item["ranked_focus"][0]["partial"] and item["ranked_focus"][0]["state"] == "unavailable" and item["ranked_focus"][0]["score"] is None and item["ranked_focus"][0]["evidence"] == "no_internal_dependencies" for item in observations), "scripts remains partial/unavailable")
    require(len({item["snapshot"]["code_revision"] for item in observations}) == 3, "distinct measured code identities")
    require(len({item["snapshot"]["spec_revision"] for item in observations}) == 1, "equal spec identities")
    require(all(item["query"] == observations[0]["query"] for item in observations), "equal queries")
    require(all(item["map"]["revision"] == item["map"]["current_revision"] == item["snapshot"]["code_revision"] for item in observations[:2]), "earlier fresh aligned maps")
    require(observations[2]["map"]["revision"] == observations[2]["snapshot"]["code_revision"] != observations[2]["map"]["current_revision"], "latest measured/current mismatch")
    print("PASS: fk668-fact-lineage-and-receipt-arithmetic; adjacent acyclic lineage; three deduplicated raw ancestors; resolving citations; original-receipt endpoint/interval arithmetic and freshness/completeness")


if __name__ == "__main__":
    main()
