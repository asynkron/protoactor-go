"""Validate fk483's static fact metadata, direct lineage and local evidence."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
DIRECT_IDS = (
    "level-1-cleanup-review-priority",
    "level-1-architecture-growth-concentration",
)
SYNTHESIS_ID = "level-2-maintenance-triage-lenses"
RECEIPTS = (
    "project-health/project-health-31c652ba96ec451cba9568339abe642f9bd529d9.json",
    "project-health/project-health-84d982f7903e7c9bbb7d0560db3c2112d4580f7e.json",
    "architecture/architecture-20261226t061123z.json",
    "architecture/architecture-20261227t024733z.json",
)


def require(condition, message):
    """Stop with a useful diagnostic when the source contract is not met."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def load_fact(fact_id, level):
    """Check one expected fact's public metadata and repository references."""
    path = FACTS / "synthesized" / (fact_id + ".json")
    require(path.is_file(), "missing fact: " + fact_id)
    fact = json.loads(path.read_text(encoding="utf-8"))
    require(isinstance(fact, dict), fact_id + ": expected an object")
    require(fact.get("id") == path.stem, fact_id + ": ID must match filename")
    require(fact.get("schema_version") == "fact.v2", fact_id + ": expected fact.v2")
    require(fact.get("state") == "synthesized", fact_id + ": expected synthesized")
    require(fact.get("kind") in ("synthesis", "comparison"), fact_id + ": invalid kind")
    require(type(fact.get("level")) is int and fact["level"] == level, fact_id + ": wrong level")
    for field in ("title", "summary", "component", "body"):
        value = fact.get(field)
        require(isinstance(value, str) and value.strip(), fact_id + ": missing " + field)
    evidence = fact.get("evidence")
    require(isinstance(evidence, list) and evidence, fact_id + ": missing evidence")
    for entry in evidence:
        require(isinstance(entry, dict), fact_id + ": evidence must be an object")
        label = entry.get("label")
        require(isinstance(label, str) and label.strip(), fact_id + ": missing evidence label")
        reference = entry.get("path")
        require(isinstance(reference, str) and reference.startswith("docs/control-center/"), fact_id + ": expected local evidence path")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), fact_id + ": unresolved evidence " + reference)
    return fact


def main():
    """Inspect committed-format source data without running application code."""
    synthesis = load_fact(SYNTHESIS_ID, 2)
    direct = [load_fact(fact_id, 1) for fact_id in DIRECT_IDS]
    require(synthesis["kind"] == "synthesis", "expected synthesis kind")
    require("outcome" not in synthesis, "synthesis must omit outcome")
    lineage = synthesis.get("derived_from")
    require(isinstance(lineage, list) and len(lineage) == 2, "expected exactly two direct inputs")
    require(all(isinstance(fact_id, str) for fact_id in lineage), "direct IDs must be strings")
    require(len(set(lineage)) == 2 and set(lineage) == set(DIRECT_IDS), "wrong or duplicate direct inputs")
    require(all(synthesis["level"] == fact["level"] + 1 for fact in direct), "level must be one above each direct input")
    evidence_paths = {entry["path"] for entry in synthesis["evidence"]}
    for fact_id in DIRECT_IDS:
        require("docs/control-center/facts/synthesized/" + fact_id + ".json" in evidence_paths, "direct input missing from evidence: " + fact_id)
    for receipt in RECEIPTS:
        reference = "docs/control-center/evidence/" + receipt
        require(reference in evidence_paths, "original receipt missing from evidence: " + receipt)
        require(any(reference == entry["path"] for fact in direct for entry in fact["evidence"]), "receipt not linked by a direct input: " + receipt)
        require(isinstance(json.loads((ROOT / reference).read_text(encoding="utf-8")), dict), "receipt must be a JSON object: " + receipt)

    # Include legacy Markdown when checking the three participating identities.
    occurrences = {fact_id: 0 for fact_id in (SYNTHESIS_ID,) + DIRECT_IDS}
    for path in FACTS.rglob("*.json"):
        fact = json.loads(path.read_text(encoding="utf-8"))
        fact_id = fact.get("id")
        if fact_id in occurrences:
            occurrences[fact_id] += 1
    for path in FACTS.rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            frontmatter = text.split("---", 2)[1]
            for fact_id in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", frontmatter, re.MULTILINE):
                if fact_id in occurrences:
                    occurrences[fact_id] += 1
    require(all(count == 1 for count in occurrences.values()), "fact IDs must be unique: " + str(occurrences))
    print("PASS: fk483-synthesis-lineage (fact.v2 metadata, unique IDs, exact level-1 inputs, level 2, local evidence and original receipts)")


if __name__ == "__main__":
    main()
