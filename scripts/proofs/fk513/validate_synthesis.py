"""Validate the saved architecture comparison against its two original receipts."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
FACT_ID = "level-1-architecture-count-comparability"
DIRECT_IDS = ("architecture-20261227t024733z", "architecture-20261227t231717z")
COUNT_FIELDS = ("production_files", "internal_dependencies", "model_relations")
PRESSURE_FIELDS = ("cycle_pressure", "merge_pressure", "tree_excess")


def require(condition, message):
    """Fail with the broken public data claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read_json(path):
    """Read retained JSON source only; never execute application code."""
    require(path.is_file(), "missing source: " + str(path))
    return json.loads(path.read_text(encoding="utf-8"))


def load_fact(path, state, kind, level):
    """Validate public fact metadata and contained, resolvable local evidence."""
    fact = read_json(path)
    require(fact.get("schema_version") == "fact.v2" and fact.get("id") == path.stem, "invalid fact identity")
    require(fact.get("state") == state and fact.get("kind") == kind, "invalid state/kind")
    require(type(fact.get("level")) is int and fact["level"] == level, "invalid level")
    require("outcome" not in fact, "comparison/observation must omit outcome")
    for field in ("title", "summary", "component"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), "missing " + field)
    require(isinstance(fact.get("evidence"), list) and fact["evidence"], "missing evidence")
    for entry in fact["evidence"]:
        require(isinstance(entry, dict) and isinstance(entry.get("label"), str) and entry["label"].strip(), "missing evidence label")
        reference = entry.get("path")
        require(isinstance(reference, str) and reference.startswith("docs/control-center/"), "expected local evidence")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), "unresolved or escaping evidence: " + reference)
    return fact


def metrics(entry):
    """Select the numeric metrics and score of a ranked or root entry."""
    return dict(entry["metrics"], score=entry["score"])


def check_metrics(claim, before, after):
    """Independently recompute published counts and retain pressure indicators."""
    require(set(claim) == set(COUNT_FIELDS + PRESSURE_FIELDS + ("score",)), "incomplete metric comparison")
    for field in claim:
        expected = {"before": before[field], "after": after[field]}
        if field in COUNT_FIELDS or field == "score":
            expected["delta"] = after[field] - before[field]
        require(claim[field] == expected, "metric comparison mismatch: " + field)


def main():
    """Check lineage, receipt agreement, population, arithmetic and provenance."""
    synthesis = load_fact(FACTS / "synthesized" / (FACT_ID + ".json"), "synthesized", "comparison", 1)
    require(isinstance(synthesis.get("body"), str) and synthesis["body"].strip(), "missing analytical body")
    lineage = synthesis.get("derived_from")
    require(isinstance(lineage, list) and len(lineage) == 2 and all(isinstance(value, str) for value in lineage), "expected two direct IDs")
    require(len(set(lineage)) == 2 and set(lineage) == set(DIRECT_IDS), "wrong or duplicate direct inputs")
    citations = {entry["path"] for entry in synthesis["evidence"]}
    receipts = []
    for fact_id in DIRECT_IDS:
        reference = "docs/control-center/facts/raw/architecture/" + fact_id + ".json"
        source = "docs/control-center/evidence/architecture/" + fact_id + ".json"
        parent = load_fact(ROOT / reference, "observed", "observation", 0)
        require(synthesis["level"] == parent["level"] + 1, "not one-level promotion")
        require({reference, source} <= citations and source in {entry["path"] for entry in parent["evidence"]}, "missing direct/source citation")
        receipt = read_json(ROOT / source)
        require(receipt["schema_version"] == "architecture.v1" and receipt["source"] == "architecture", "wrong receipt schema")
        data = receipt["data"]
        observation = parent["observation"]
        for field in COUNT_FIELDS + ("cycle_pressure",):
            require(observation[field] == data["root_metrics"][field], "raw fact disagrees with root: " + field)
        for field, value in (("observed_at", receipt["observed_at"]), ("revision", data["snapshot"]["code_revision"]), ("score", data["root_score"])):
            require(observation[field] == value, "raw fact disagrees with receipt: " + field)
        for field, flag in (("returned_edges", None), ("static_edges", "has_static"), ("observed_edges", "has_observation")):
            expected = sum(group["edges"] for group in data["edge_groups"] if flag is None or group[flag])
            require(observation[field] == expected, "raw fact edge count mismatch: " + field)
        receipts.append(receipt)

    before, after = [receipt["data"] for receipt in receipts]
    comparison = synthesis["comparison"]
    check_metrics(comparison["root"], dict(before["root_metrics"], score=before["root_score"]), dict(after["root_metrics"], score=after["root_score"]))
    ranked = []
    for data in (before, after):
        entries = {entry["path"]: entry for entry in data["ranked"]}
        require(len(entries) == len(data["ranked"]) == data["total"], "duplicate paths or incorrect total")
        ranked.append(entries)
    old, new = ranked
    common = set(old) & set(new)
    changed = sorted(path for path in common if old[path] != new[path])
    population = comparison["ranked"]
    require(population["added_paths"] == sorted(set(new) - set(old)), "added population mismatch")
    require(population["removed_paths"] == sorted(set(old) - set(new)), "removed population mismatch")
    require(population["changed_common_paths"] == changed and population["unchanged_common_count"] == len(common) - len(changed), "changed population mismatch")
    require(changed == ["actor", "examples"], "reassess component comparison scope")
    for path in changed:
        check_metrics(population[path], metrics(old[path]), metrics(new[path]))
    scripts = new["scripts"]
    require(population["added_scripts"] == dict(scripts["metrics"], score=scripts["score"], state=scripts["state"], partial=scripts["partial"]), "scripts population mismatch")

    coverage = {field: [data[field] for data in (before, after)] for field in ("state", "total", "traversal_complete", "page_complete", "root_partial", "truncated", "warning_count")}
    for field in ("observed_state", "observed_span_count"):
        coverage[field] = [data["snapshot"][field] for data in (before, after)]
    for field, flag in (("returned_edges", None), ("static_edges", "has_static"), ("observed_edges", "has_observation")):
        coverage[field] = [sum(group["edges"] for group in data["edge_groups"] if flag is None or group[flag]) for data in (before, after)]
    require(comparison["coverage"] == coverage, "completeness/observation claim mismatch")
    require(comparison["query"] == receipts[0]["query"] == receipts[1]["query"], "query scope mismatch")
    provenance = []
    for receipt in receipts:
        data = receipt["data"]
        snapshot = data["snapshot"]
        require(data["map"]["revision"] == data["map"]["current_revision"] == snapshot["code_revision"], "map/source disagreement")
        require(data["map"]["generated_at"] == snapshot["generated_at"], "map timestamp disagreement")
        provenance.append(dict({field: snapshot[field] for field in ("code_revision", "mapping_revision", "spec_revision", "generated_at")}, observed_at=receipt["observed_at"], map_state=data["map"]["state"]))
    require(comparison["provenance"] == provenance, "source/mapping/spec provenance mismatch")

    occurrences = {fact_id: 0 for fact_id in (FACT_ID,) + DIRECT_IDS}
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
    print("PASS: fk513-fact-lineage-and-comparison (fact.v2, unique level-0 inputs, level-1 promotion, local evidence, receipt agreement, arithmetic, ranked population, completeness and provenance)")


if __name__ == "__main__":
    main()
