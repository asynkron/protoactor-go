"""Validate the review-horizons fact against saved JSON receipts, without execution."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-3-architecture-review-horizons"
PARENTS = ["level-2-architecture-retained-actor-growth", "level-2-architecture-endpoint-phase-review"]
RAW = ["architecture-20261226t061123z", "architecture-20261227t024733z", "architecture-20261227t231717z", "architecture-20261228t195807z", "architecture-20261229t164345z"]
CONTEXT = "level-3-actor-review-selection"
METRICS = ("internal_dependencies", "model_relations", "production_files")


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


def fact_path(identity):
    """Locate architecture observations or synthesized facts."""
    folder = "raw/architecture/" if identity in RAW else "synthesized/"
    return BASE + "facts/" + folder + identity + ".json"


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
    """Resolve ancestry and independently recompute the published comparison."""
    fact = read(fact_path(IDENTITY))
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 3, "level 3")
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
        require(item["schema_version"] == "fact.v2" and type(item["level"]) is int and item["level"] >= 0, "ancestry schema/level")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct inputs")
        require(not parents if item["level"] == 0 else len(parents) >= 2, "hierarchical input count")
        paths = citations(item)
        leaves = set()
        for parent_id in parents:
            require(len(index.get(parent_id, [])) == 1, "resolving parent")
            require(index[parent_id][0]["level"] == item["level"] - 1, "one-level promotion")
            require(fact_path(parent_id) in paths, "cited direct parent")
            leaves.update(visit(parent_id, active + [identity]))
        return leaves if parents else {identity}

    require(visit(IDENTITY, []) == set(RAW), "five deduplicated raw ancestors")
    require(visit(PARENTS[0], []) == set(RAW[:3]), "earlier parent window")
    require(visit(PARENTS[1], []) == set(RAW[2:]), "later parent window")
    require(visit(PARENTS[0], []) & visit(PARENTS[1], []) == {RAW[2]}, "one shared direct-parent ancestor")
    expected_paths = [fact_path(identity) for identity in PARENTS + [CONTEXT]]
    observations = []
    for identity in RAW:
        raw_path = fact_path(identity)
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
        edges = data["edge_groups"]
        counts = {"returned": sum(row["edges"] for row in edges), "static": sum(row["edges"] for row in edges if row["has_static"]), "observed": sum(row["edges"] for row in edges if row["has_observation"])}
        expected_raw = {key: data["root_metrics"][key] for key in ("cycle_pressure",) + METRICS}
        expected_raw.update({"observed_at": receipt["observed_at"], "revision": data["snapshot"]["code_revision"], "score": data["root_score"], "returned_edges": counts["returned"], "static_edges": counts["static"], "observed_edges": counts["observed"]})
        require(raw["observation"] == expected_raw, "raw agrees with original receipt")
        observations.append({"fact_id": identity, "receipt": receipt_path, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "snapshot": data["snapshot"], "map": data["map"], "sources": data["sources"], "coverage": {key: data[key] for key in ("state", "total", "traversal_complete", "page_complete", "root_partial", "truncated", "warning_count")}, "root_metrics": data["root_metrics"], "root_score": data["root_score"], "ranked_paths": sorted(ranked), "actor": ranked["actor"], "edge_groups": edges, "edge_counts": counts})

    comparisons = {}
    for scope in ("root", "actor"):
        comparisons[scope] = {}
        for metric in METRICS:
            values = [item["root_metrics"][metric] if scope == "root" else item["actor"]["metrics"][metric] for item in observations]
            comparisons[scope][metric] = {"observations": values, "interval_deltas": [values[i + 1] - values[i] for i in range(len(values) - 1)], "endpoint_delta": values[-1] - values[0]}
    expected = {"raw_ancestors": RAW, "shared_raw_ancestor": RAW[2], "observations": observations, "metrics": comparisons}
    require(fact["comparison"] == expected, "receipt-backed provenance, coverage and arithmetic")
    require(set(citations(fact)) == set(expected_paths), "exact parents, raw facts, receipts and novelty context citations")
    require(len(index.get(CONTEXT, [])) == 1 and index[CONTEXT][0]["level"] == 3, "unique level-3 novelty context")
    require(index[CONTEXT][0]["derived_from"] != PARENTS, "distinct existing synthesis lineage")

    # Check each differently shaped parent's published data against the receipts.
    earlier = index[PARENTS[0]][0]["comparison"]["observations"]
    require(len(earlier) == 3, "earlier parent observation count")
    for parent, original in zip(earlier, observations[:3]):
        for field in ("fact_id", "observed_at", "query", "snapshot", "map", "root_score", "coverage", "edge_counts"):
            require(parent[field] == original[field], "earlier parent receipt agreement: " + field)
        require(parent["root"] == {key: original["root_metrics"][key] for key in METRICS}, "earlier root agreement")
        require(parent["actor"] == {key: original["actor"]["metrics"][key] for key in METRICS}, "earlier actor agreement")
        require(parent["actor_score"] == original["actor"]["score"], "earlier actor score agreement")
    later = index[PARENTS[1]][0]["comparison"]["observations"]
    require(len(later) == 3, "later parent observation count")
    for parent, original in zip(later, observations[2:]):
        for field in ("fact_id", "receipt", "observed_at", "query", "limitations", "snapshot", "map", "sources", "coverage", "root_metrics", "root_score", "edge_groups", "edge_counts"):
            require(parent[field] == original[field], "later parent receipt agreement: " + field)
        require([row for row in parent["ranked_focus"] if row["path"] == "actor"] == [original["actor"]], "later actor agreement")

    require([item["coverage"]["traversal_complete"] for item in observations] == [True, False, True, True, False], "traversal sequence")
    require(all(not item["coverage"]["page_complete"] for item in observations), "incomplete relation pages")
    require(all(item["root_score"] == 93 and item["actor"]["score"] == 97 for item in observations), "unchanged scores")
    require(all(item["query"] == observations[0]["query"] for item in observations), "equal queries")
    require(len({item["snapshot"]["code_revision"] for item in observations}) == 5, "distinct measured code identities")
    require(len({item["snapshot"]["mapping_revision"] for item in observations}) == 5, "distinct mapping identities")
    require(len({item["snapshot"]["spec_revision"] for item in observations}) == 1, "equal spec identities")
    require(all(item["map"]["state"] == "ok" and item["map"]["revision"] == item["map"]["current_revision"] == item["snapshot"]["code_revision"] for item in observations[:-1]), "earlier fresh aligned maps")
    latest = observations[-1]
    require(latest["map"]["state"] == "stale" and latest["map"]["revision"] == latest["snapshot"]["code_revision"] != latest["map"]["current_revision"], "latest measured/current mismatch")
    require(latest["coverage"]["root_partial"] and latest["actor"]["partial"] and latest["actor"]["state"] == "stale", "latest partial actor/root")
    print("PASS: fk687-architecture-review-horizons; adjacent acyclic lineage; five deduplicated raw ancestors; one shared ancestor; resolving labeled citations; original-receipt provenance/completeness and all structured interval/endpoint arithmetic")


if __name__ == "__main__":
    main()
