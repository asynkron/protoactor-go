"""Validate fk470's published metadata, direct lineage and receipt arithmetic."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
DIRECT_IDS = ("architecture-20261226t061123z", "architecture-20261227t024733z")
SYNTHESIS_ID = "level-1-architecture-growth-concentration"
COUNTS = ("internal_dependencies", "model_relations", "production_files")


def require(condition, message):
    """Stop with a useful diagnostic when the source contract is not met."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def load_json(path):
    """Read a contained repository JSON object without executing application code."""
    target = path.resolve()
    require(ROOT in target.parents and target.is_file(), "unresolved local file: " + str(path))
    value = json.loads(target.read_text(encoding="utf-8"))
    require(isinstance(value, dict), "expected JSON object: " + str(path))
    return value


def load_fact(fact_id, directory, level, state, kind):
    """Check fact.v2 metadata and resolve each local evidence reference."""
    path = FACTS / directory / (fact_id + ".json")
    fact = load_json(path)
    require(fact.get("id") == path.stem, fact_id + ": ID must match filename")
    require(fact.get("schema_version") == "fact.v2", fact_id + ": expected fact.v2")
    require(fact.get("state") == state and fact.get("kind") == kind, fact_id + ": wrong state/kind")
    require(type(fact.get("level")) is int and fact["level"] == level, fact_id + ": wrong level")
    for field in ("title", "summary", "component"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), fact_id + ": missing " + field)
    evidence = fact.get("evidence")
    require(isinstance(evidence, list) and evidence, fact_id + ": missing evidence")
    for entry in evidence:
        require(isinstance(entry, dict), fact_id + ": invalid evidence entry")
        require(isinstance(entry.get("label"), str) and entry["label"].strip(), fact_id + ": missing label")
        reference = entry.get("path")
        require(isinstance(reference, str) and reference.startswith("docs/control-center/"), fact_id + ": nonlocal evidence")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), fact_id + ": unresolved evidence " + reference)
    return fact


def main():
    """Independently recompute the comparison from its two original receipts."""
    synthesis = load_fact(SYNTHESIS_ID, "synthesized", 1, "synthesized", "comparison")
    require(isinstance(synthesis.get("body"), str) and synthesis["body"].strip(), "missing comparison body")
    lineage = synthesis.get("derived_from")
    require(isinstance(lineage, list) and len(lineage) == 2, "expected two direct inputs")
    require(all(isinstance(value, str) for value in lineage), "direct IDs must be strings")
    require(len(set(lineage)) == 2 and set(lineage) == set(DIRECT_IDS), "wrong or duplicate direct inputs")
    evidence_paths = {entry["path"] for entry in synthesis["evidence"]}
    receipts = []
    for fact_id in DIRECT_IDS:
        fact = load_fact(fact_id, "raw/architecture", 0, "observed", "observation")
        require(synthesis["level"] == fact["level"] + 1, "lineage must rise exactly one level")
        fact_path = "docs/control-center/facts/raw/architecture/" + fact_id + ".json"
        receipt_path = "docs/control-center/evidence/architecture/" + fact_id + ".json"
        require(fact_path in evidence_paths and receipt_path in evidence_paths, "missing direct evidence: " + fact_id)
        require(receipt_path in {entry["path"] for entry in fact["evidence"]}, "direct fact must link its original receipt")
        receipt = load_json(ROOT / receipt_path)
        require(receipt.get("schema_version") == "architecture.v1", "wrong receipt schema")
        data = receipt["data"]
        observation = fact["observation"]
        for field in COUNTS:
            require(observation[field] == data["root_metrics"][field], "raw fact/receipt count mismatch: " + field)
        require(observation["observed_at"] == receipt["observed_at"], "observation time mismatch")
        require(observation["revision"] == data["snapshot"]["code_revision"], "measured revision mismatch")
        require(observation["score"] == data["root_score"], "score mismatch")
        receipts.append(data)

    before, after = receipts
    ranked_before = {entry["path"]: entry for entry in before["ranked"]}
    ranked_after = {entry["path"]: entry for entry in after["ranked"]}
    require(len(ranked_before) == len(before["ranked"]), "duplicate earlier ranked paths")
    require(len(ranked_after) == len(after["ranked"]), "duplicate later ranked paths")
    require(ranked_before.keys() == ranked_after.keys(), "returned ranked path sets changed")
    changed = {path for path in ranked_before if ranked_before[path] != ranked_after[path]}
    require(changed == {"actor"}, "actor must be the only changed returned ranked entry")
    root_deltas = [after["root_metrics"][field] - before["root_metrics"][field] for field in COUNTS]
    actor_deltas = [ranked_after["actor"]["metrics"][field] - ranked_before["actor"]["metrics"][field] for field in COUNTS]
    require(root_deltas == actor_deltas == [13, 27, 1], "root/actor count deltas must both be +13, +27, +1")
    require(before["root_score"] == after["root_score"] == 93, "root score contrary evidence changed")
    for path, score in (("actor", 97), ("examples", 59)):
        require(ranked_before[path]["score"] == ranked_after[path]["score"] == score, "contrary score evidence changed: " + path)
    require(before["traversal_complete"] is True and after["traversal_complete"] is False, "traversal boundary changed")
    require(after["state"] == "incomplete" and after["map"]["state"] == "ok", "later completeness boundaries changed")
    require(after["root_partial"] is False and after["warning_count"] == 0, "later root/warning evidence changed")
    for data in receipts:
        require(data["page_complete"] is False, "relation coverage boundary changed")
    require(before["snapshot"]["code_revision"] != after["snapshot"]["code_revision"], "expected distinct measured source revisions")
    require(before["snapshot"]["mapping_revision"] != after["snapshot"]["mapping_revision"], "expected distinct mapping revisions")

    # Identity uniqueness covers JSON facts and legacy Markdown frontmatter.
    occurrences = {fact_id: 0 for fact_id in (SYNTHESIS_ID,) + DIRECT_IDS}
    for path in FACTS.rglob("*.json"):
        fact_id = load_json(path).get("id")
        if fact_id in occurrences:
            occurrences[fact_id] += 1
    for path in FACTS.rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            frontmatter = text.split("---", 2)[1]
            for fact_id in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", frontmatter, re.MULTILINE):
                if fact_id in occurrences:
                    occurrences[fact_id] += 1
    require(all(count == 1 for count in occurrences.values()), "IDs must be unique: " + str(occurrences))
    print("PASS: fk470-synthesis-lineage-arithmetic (fact.v2, unique IDs, exact level-0 lineage, local evidence, root/actor deltas +13/+27/+1, only actor changed, completeness limits)")


if __name__ == "__main__":
    main()
