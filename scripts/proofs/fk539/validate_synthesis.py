"""Validate the saved architecture/quality synthesis and measured-revision join."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
FACT_ID = "level-1-quality-pass-architecture-review"
PARENTS = ("architecture-20261227t231717z", "quality-20261228t034354z")
PUBLICATIONS = {
    "architecture": "1944e18617e40d7b3715c959e3937ca32d78ecad",
    "quality": "432745964b4e720162e07e51400de89c15ab3c37",
}
REVISION = "79fb4ed88927025654f13988334afb8b54319bf1"
CONTEXT = (
    "level-1-architecture-count-comparability",
    "level-1-quality-pass-cleanup-priority",
    "level-2-test-confidence-evidence",
)


def require(condition, message):
    if not condition:
        raise SystemExit("FAIL: " + message)


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def load_fact(path, state, kind, level):
    require(path.is_file(), "missing fact: " + str(path))
    fact = read_json(path)
    require(fact.get("schema_version") == "fact.v2" and fact.get("id") == path.stem, "invalid fact identity")
    require(fact.get("state") == state and fact.get("kind") == kind, "invalid fact state/kind")
    require(type(fact.get("level")) is int and fact["level"] == level, "invalid fact level")
    for field in ("title", "summary", "component"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), "missing " + field)
    require(isinstance(fact.get("evidence"), list) and fact["evidence"], "missing evidence")
    for entry in fact["evidence"]:
        require(isinstance(entry, dict) and isinstance(entry.get("label"), str) and entry["label"].strip(), "invalid evidence label")
        reference = entry.get("path")
        require(isinstance(reference, str) and reference.startswith("docs/control-center/"), "invalid evidence path")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), "unresolved evidence: " + reference)
    return fact


def main():
    fact = load_fact(FACTS / "synthesized" / (FACT_ID + ".json"), "synthesized", "synthesis", 1)
    require(isinstance(fact.get("body"), str) and fact["body"].strip(), "missing body")
    lineage = fact.get("derived_from")
    require(isinstance(lineage, list) and len(lineage) == 2 and set(lineage) == set(PARENTS), "invalid direct lineage")
    citations = {entry["path"] for entry in fact["evidence"]}
    receipts = {}
    for source, parent_id in zip(("architecture", "quality"), PARENTS):
        raw_path = "docs/control-center/facts/raw/" + source + "/" + parent_id + ".json"
        receipt_path = "docs/control-center/evidence/" + source + "/" + parent_id + ".json"
        parent = load_fact(ROOT / raw_path, "observed", "observation", 0)
        require(parent.get("source_type") == source and fact["level"] == parent["level"] + 1, "invalid promotion")
        require({raw_path, receipt_path} <= citations, "missing direct citations")
        require(receipt_path in {entry["path"] for entry in parent["evidence"]}, "missing parent receipt")
        receipt = read_json(ROOT / receipt_path)
        require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "wrong receipt source")
        require(parent["observation"]["observed_at"] == receipt["observed_at"], "observation time mismatch")
        receipts[source] = (parent["observation"], receipt)
    arch_raw, arch_receipt = receipts["architecture"]
    quality_raw, quality_receipt = receipts["quality"]
    arch = arch_receipt["data"]
    quality = quality_receipt["data"]
    revision = arch["snapshot"]["code_revision"]
    require(revision == REVISION and arch["map"]["revision"] == revision and arch["map"]["current_revision"] == revision, "architecture revision mismatch")
    require(all(row["revision"] == revision and row["current_revision"] == revision for row in arch["sources"]), "architecture source mismatch")
    groups = arch["edge_groups"]
    expected_arch_raw = {
        "observed_at": arch_receipt["observed_at"], "revision": revision,
        "score": arch["root_score"],
        "returned_edges": sum(row["edges"] for row in groups),
        "static_edges": sum(row["edges"] for row in groups if row["has_static"]),
        "observed_edges": sum(row["edges"] for row in groups if row["has_observation"]),
    }
    for key in ("cycle_pressure", "internal_dependencies", "model_relations", "production_files"):
        expected_arch_raw[key] = arch["root_metrics"][key]
    require(arch_raw == expected_arch_raw, "raw architecture disagrees with receipt")
    runs = quality["runs"]
    require(len({row["record_id"] for row in runs}) == len(runs), "duplicate quality execution")
    outcomes = {}
    for row in runs:
        outcome = row["quality_outcome"]
        outcomes[outcome] = outcomes.get(outcome, 0) + 1
    longest = max(runs, key=lambda row: row["duration_ms"])
    require(all(row["parser_status"] == "unknown" for row in runs), "quality parsing changed")
    require(quality_raw == {
        "observed_at": quality_receipt["observed_at"], "run_count": len(runs),
        "outcomes": outcomes, "parsed_runs": 0, "failed_cases": None,
        "longest_run_ms": longest["duration_ms"], "longest_run_record_id": longest["record_id"],
    }, "raw quality disagrees with receipt")
    matching = sorted([row for row in runs if row["revision"] == revision], key=lambda row: row["record_id"])
    require([row["record_id"] for row in matching] == [13335, 13336], "measured-revision join changed")
    require(all(row["state"] == "pass" and row["quality_outcome"] == "passed" and row["parser_status"] == "unknown" and row["population"] == "main" and row["profile"] == "main-evidence" for row in matching), "matching execution claims changed")
    publication_runs = sorted([row["record_id"] for row in runs if row["revision"] == PUBLICATIONS["architecture"]])
    require(publication_runs == [13342] and PUBLICATIONS["architecture"] != revision, "publication/source distinction changed")
    components = {}
    for name in ("actor", "examples"):
        rows = [row for row in arch["ranked"] if row["path"] == name]
        require(len(rows) == 1, "missing or duplicate component")
        components[name] = rows[0]
    require(arch["root_score"] == 93 and components["actor"]["score"] == 97 and components["examples"]["score"] == 52, "architecture scores changed")
    require(components["examples"]["metrics"]["cycle_pressure"] == 0.3333333333333333, "examples pressure changed")
    require(arch["traversal_complete"] is True and arch["page_complete"] is False and arch["snapshot"]["observed_span_count"] == 0, "architecture evidence limits changed")
    expected = {
        "measured_revision": revision, "publication_revisions": PUBLICATIONS,
        "matching_quality_runs": matching,
        "architecture_publication_quality_record_ids": publication_runs,
        "architecture": {
            "observed_at": arch_receipt["observed_at"], "query": arch_receipt["query"],
            "map": arch["map"], "snapshot": arch["snapshot"], "sources": arch["sources"],
            "root_score": arch["root_score"], "components": components,
            "coverage": {key: arch[key] for key in ("state", "total", "traversal_complete", "page_complete", "root_partial", "truncated", "warning_count")},
            "edge_counts": {key: expected_arch_raw[key] for key in ("returned_edges", "static_edges", "observed_edges")},
        },
        "quality_sample": {
            "observed_at": quality_receipt["observed_at"], "query": quality_receipt["query"],
            "run_count": len(runs), "outcomes": outcomes, "parsed_runs": 0,
            "failed_cases": None, "failure_signatures": quality["failure_signatures"],
            "retained_main_boundary": quality["retained_main_boundary"],
        },
    }
    require(fact.get("comparison") == expected, "structured claims disagree with original receipts")
    for context_id in CONTEXT:
        path = "docs/control-center/facts/synthesized/" + context_id + ".json"
        require(path in citations and read_json(ROOT / path)["id"] == context_id, "missing novelty context citation")
    count = 0
    for path in FACTS.rglob("*.json"):
        if read_json(path).get("id") == FACT_ID:
            count += 1
    for path in FACTS.rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            count += len([value for value in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE) if value == FACT_ID])
    require(count == 1, "synthesis ID must be unique")
    print("PASS: fk539-fact-lineage-and-revision-join (identity, level-0 lineage, citations, raw/receipt agreement, records 13335/13336 and architecture claims)")


if __name__ == "__main__":
    main()
