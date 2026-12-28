"""Validate shared analytical lineage using committed observations only."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
FACT_ID = "level-2-shared-quality-lineage"
INPUTS = ["level-1-quality-pass-architecture-review", "level-1-coverage-quality-source-alignment"]
QUALITY = "quality-20261228t034354z"


def require(condition, message):
    if not condition:
        raise SystemExit("FAIL: " + message)


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def main():
    facts = {}
    for path in FACTS.rglob("*.json"):
        item = read(path)
        require(item["id"] == path.stem, "fact filename identity")
        require(item["id"] not in facts, "duplicate fact ID")
        facts[item["id"]] = item
    for path in FACTS.rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                require(identity not in facts, "duplicate Markdown ID")
                facts[identity] = {"id": identity}
    fact = facts[FACT_ID]
    require(fact["schema_version"] == "fact.v2" and fact["level"] == 2, "identity/level")
    require(fact["state"] == "synthesized" and fact["kind"] == "synthesis", "state/kind")
    require(fact["derived_from"] == INPUTS, "exact direct lineage")
    citations = set()
    for item in [fact] + [facts[identity] for identity in INPUTS]:
        for entry in item["evidence"]:
            target = (ROOT / entry["path"]).resolve()
            require(ROOT in target.parents and target.is_file() and entry["label"], "resolving citation")
        if item is fact:
            citations = {entry["path"] for entry in item["evidence"]}
    ancestors = []
    for identity in INPUTS:
        direct = facts[identity]
        require(direct["level"] == fact["level"] - 1, "one-level promotion")
        require("docs/control-center/facts/synthesized/" + identity + ".json" in citations, "direct citation")
        parents = direct["derived_from"]
        require(len(parents) == len(set(parents)) == 2, "distinct observation parents")
        require(all(facts[parent]["level"] == 0 and not facts[parent].get("derived_from") for parent in parents), "resolved observation lineage")
        ancestors.append(set(parents))
    shared = sorted(ancestors[0] & ancestors[1])
    require(shared == [QUALITY], "shared quality ancestor")
    receipts = {}
    for identity in sorted(ancestors[0] | ancestors[1]):
        raw = facts[identity]
        kind = raw["source_type"]
        reference = "docs/control-center/evidence/" + kind + "/" + identity + ".json"
        require(reference in citations and reference in {entry["path"] for entry in raw["evidence"]}, "original receipt linkage")
        receipts[kind] = read(ROOT / reference)
    quality = receipts["quality"]
    runs = quality["data"]["runs"]
    require(len(runs) == len({run["record_id"] for run in runs}) == 10, "ten distinct runs")
    outcomes = {value: sum(run["quality_outcome"] == value for run in runs) for value in sorted({run["quality_outcome"] for run in runs})}
    require(outcomes == {"passed": 9, "quality_evidence_unavailable": 1}, "contrary outcomes")
    require(all(run["parser_status"] == "unknown" for run in runs), "unknown parser statuses")
    joins = {}
    for kind, expected_revision, expected_ids in [("architecture", "79fb4ed88927025654f13988334afb8b54319bf1", [13335, 13336]), ("test-coverage", "e39bdf419976b007e0adfdba11b43fafaefc02f9", [13353])]:
        data = receipts[kind]["data"]
        revision = data["snapshot"]["code_revision"] if kind == "architecture" else data["source"]["revision"]
        require(revision == data["map"]["revision"] == expected_revision, "measured revision")
        matching = [run for run in runs if run["revision"] == revision]
        require(sorted(run["record_id"] for run in matching) == expected_ids, "exact join")
        require(all(run["state"] == "pass" and run["quality_outcome"] == "passed" for run in matching), "positive joins")
        joins[kind] = {"measured_revision": revision, "matching_quality_runs": matching}
    expected = {"shared_ancestors": shared, "distinct_quality_runs": 10, "outcomes": outcomes, "parser_status": "unknown", "joins": joins, "quality_query": quality["query"], "retained_main_boundary": quality["data"]["retained_main_boundary"], "linkage": {"shared_execution_identity": "unknown", "suite_membership": "unknown", "environment_identity": "unknown", "full_reported_file_membership": "unknown"}}
    require(fact["comparison"] == expected, "published comparison matches original receipts")
    require(fact["body"].strip() and fact["summary"].strip(), "analytical content")
    print("PASS: fk564-shared-quality-lineage; two level-1 inputs, shared ancestor, ten distinct runs (nine passed, one unavailable), unknown parsers; architecture 13335/13336 and coverage 13353 at separate measured revisions")


if __name__ == "__main__":
    main()
