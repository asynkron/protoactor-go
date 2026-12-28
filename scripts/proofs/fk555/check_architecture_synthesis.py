"""Validate the saved three-observation architecture synthesis without execution."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
FACT_ID = "level-2-architecture-retained-actor-growth"
PARENTS = (
    "level-1-architecture-growth-concentration",
    "level-1-architecture-count-comparability",
)
OBSERVATIONS = (
    "architecture-20261226t061123z",
    "architecture-20261227t024733z",
    "architecture-20261227t231717z",
)
PUBLICATIONS = (
    "b90c5054808d6b6cd522e6a22611915d09cddd3d",
    "612143e1687ac077b11fc43f4156503827ca23e7",
    "1944e18617e40d7b3715c959e3937ca32d78ecad",
)
METRICS = ("internal_dependencies", "model_relations", "production_files")


def require(condition, message):
    """Reject an unsupported saved claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read_json(path):
    """Read only repository data, never import repository code."""
    require(path.is_file(), "missing file: " + str(path.relative_to(ROOT)))
    return json.loads(path.read_text(encoding="utf-8"))


def load_fact(path, level, state, kind):
    """Validate identity, level and resolving contained citations."""
    fact = read_json(path)
    require(fact.get("schema_version") == "fact.v2" and fact.get("id") == path.stem, "fact identity")
    require(type(fact.get("level")) is int and fact["level"] == level, "hierarchy level")
    require(fact.get("state") == state and fact.get("kind") == kind, "state/kind")
    for field in ("title", "summary", "component"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), "missing " + field)
    require(fact.get("evidence"), "missing evidence")
    for entry in fact["evidence"]:
        reference = entry["path"]
        require(entry.get("label") and reference.startswith("docs/control-center/"), "local labeled evidence")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), "unresolved evidence: " + reference)
    return fact


def delta(before, after):
    """Subtract the saved metrics independently for each component."""
    return {component: {key: after[component][key] - before[component][key] for key in METRICS} for component in ("root", "actor")}


def main():
    """Check direct hierarchy and recompute intervals/endpoints from receipts."""
    fact = load_fact(FACTS / "synthesized" / (FACT_ID + ".json"), 2, "synthesized", "synthesis")
    require(fact.get("derived_from") == list(PARENTS), "exactly the two assigned level-1 inputs")
    require(isinstance(fact.get("body"), str) and fact["body"].strip(), "missing analytical body")
    citations = [entry["path"] for entry in fact["evidence"]]
    require(len(citations) == len(set(citations)), "duplicate evidence citation")
    parents = []
    for index, parent_id in enumerate(PARENTS):
        path = FACTS / "synthesized" / (parent_id + ".json")
        parent = load_fact(path, 1, "synthesized", "comparison")
        require(fact["level"] == parent["level"] + 1, "one-level promotion")
        require(parent.get("derived_from") == list(OBSERVATIONS[index:index + 2]), "adjacent original lineage")
        require(path.relative_to(ROOT).as_posix() in citations, "missing direct input citation")
        parents.append(parent)
    require(set(parents[0]["derived_from"]) & set(parents[1]["derived_from"]) == {OBSERVATIONS[1]}, "shared middle observation")
    snapshots = []
    counts = []
    for fact_id, publication in zip(OBSERVATIONS, PUBLICATIONS):
        raw_path = FACTS / "raw/architecture" / (fact_id + ".json")
        raw = load_fact(raw_path, 0, "observed", "observation")
        reference = "docs/control-center/evidence/architecture/" + fact_id + ".json"
        require(raw.get("source_type") == "architecture" and not raw.get("derived_from"), "level-0 source")
        require(reference in {entry["path"] for entry in raw["evidence"]}, "raw receipt linkage")
        for required_path in (raw_path.relative_to(ROOT).as_posix(), reference):
            require(required_path in citations, "missing original evidence")
            require(any(entry["path"] == required_path and publication in entry["label"] for entry in fact["evidence"]), "missing publication identity")
        receipt = read_json(ROOT / reference)
        require(receipt["source"] == "architecture" and receipt["schema_version"] == "architecture.v1", "receipt identity")
        data = receipt["data"]
        actor_rows = [row for row in data["ranked"] if row["path"] == "actor"]
        require(len(actor_rows) == 1, "unique actor component")
        actor = actor_rows[0]
        groups = data["edge_groups"]
        edge_counts = {
            "returned": sum(row["edges"] for row in groups),
            "static": sum(row["edges"] for row in groups if row["has_static"]),
            "observed": sum(row["edges"] for row in groups if row["has_observation"]),
        }
        expected_raw = {
            "observed_at": receipt["observed_at"], "revision": data["snapshot"]["code_revision"],
            "score": data["root_score"], "returned_edges": edge_counts["returned"],
            "static_edges": edge_counts["static"], "observed_edges": edge_counts["observed"],
            "cycle_pressure": data["root_metrics"]["cycle_pressure"],
        }
        for key in METRICS:
            expected_raw[key] = data["root_metrics"][key]
        require(raw["observation"] == expected_raw, "raw observation/receipt agreement")
        revision = data["snapshot"]["code_revision"]
        require(data["map"]["revision"] == data["map"]["current_revision"] == revision, "map/source identity")
        root = {key: data["root_metrics"][key] for key in METRICS}
        actor_metrics = {key: actor["metrics"][key] for key in METRICS}
        counts.append({"root": root, "actor": actor_metrics})
        snapshots.append({
            "fact_id": fact_id, "publication_revision": publication,
            "observed_at": receipt["observed_at"], "query": receipt["query"],
            "snapshot": data["snapshot"], "map": data["map"],
            "root": root, "actor": actor_metrics,
            "root_score": data["root_score"], "actor_score": actor["score"],
            "coverage": {key: data[key] for key in ("state", "total", "traversal_complete", "page_complete", "root_partial", "truncated", "warning_count")},
            "edge_counts": edge_counts,
        })
    require([row["coverage"]["traversal_complete"] for row in snapshots] == [True, False, True], "retain traversal changes")
    require(all(row["coverage"]["page_complete"] is False for row in snapshots), "retain incomplete relation pages")
    require(all(row["root_score"] == 93 and row["actor_score"] == 97 for row in snapshots), "contrary unchanged scores")
    intervals = [delta(counts[0], counts[1]), delta(counts[1], counts[2])]
    endpoint = delta(counts[0], counts[2])
    for component in endpoint:
        for key in METRICS:
            require(endpoint[component][key] == sum(row[component][key] for row in intervals), "shared middle counted once")
    comparison = {"observations": snapshots, "interval_deltas": intervals, "endpoint_delta": endpoint, "shared_observation": OBSERVATIONS[1]}
    require(fact.get("comparison") == comparison, "published comparison differs from original receipts")
    context = "docs/control-center/facts/synthesized/level-2-change-activity-structural-review.json"
    require(context in citations, "missing closest synthesis context")
    occurrences = {fact_id: 0 for fact_id in (FACT_ID,) + PARENTS + OBSERVATIONS}
    for path in FACTS.rglob("*.json"):
        fact_id = read_json(path).get("id")
        if fact_id in occurrences:
            occurrences[fact_id] += 1
    for path in FACTS.rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for fact_id in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                if fact_id in occurrences:
                    occurrences[fact_id] += 1
    require(all(count == 1 for count in occurrences.values()), "fact IDs must be unique")
    print("PASS: fk555-architecture-longitudinal-synthesis (one-level lineage; resolving citations; three receipts, shared middle once; endpoint root +3/+18/-57, actor +13/+28/+1; provenance and completeness)")


if __name__ == "__main__":
    main()
