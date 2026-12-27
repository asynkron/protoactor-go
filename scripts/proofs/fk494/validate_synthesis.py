"""Validate fk494's static fact metadata, direct lineage and retained receipts."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
SYNTHESIS_ID = "level-1-etcd-recovery-membership"
DIRECT_PATHS = {
    "github-issue-1083": "raw/github-issues/github-issue-1083.json",
    "github-issue-1133": "raw/github-issues/github-issue-1133.json",
    "github-pr-1405": "raw/github-pull-requests/github-pr-1405.json",
}
RECEIPTS = {
    "docs/control-center/evidence/github-issues/github-issues-2024-20261224t135842z.json": (1083, 1133),
    "docs/control-center/evidence/github-pull-requests/github-pull-requests-2026-20261224t135842z.json": (1405,),
}
HORIZON = "2026-12-24T13:58:42Z"


def require(condition, message):
    """Stop with a useful source-contract diagnostic."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def load_fact(path, state, kind, level):
    """Inspect fact metadata and resolve contained local evidence."""
    require(path.is_file(), "missing fact: " + str(path.relative_to(ROOT)))
    fact = json.loads(path.read_text(encoding="utf-8"))
    require(isinstance(fact, dict), "expected fact object")
    require(fact.get("id") == path.stem, "ID must match filename: " + path.stem)
    require(fact.get("schema_version") == "fact.v2", "expected fact.v2")
    require(fact.get("state") == state and fact.get("kind") == kind, "wrong state or kind")
    require(type(fact.get("level")) is int and fact["level"] == level, "wrong level")
    for field in ("title", "summary", "component"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), "missing " + field)
    evidence = fact.get("evidence")
    require(isinstance(evidence, list) and evidence, "missing evidence")
    for entry in evidence:
        require(isinstance(entry, dict), "evidence must be an object")
        require(isinstance(entry.get("label"), str) and entry["label"].strip(), "missing evidence label")
        reference = entry.get("path")
        require(isinstance(reference, str) and reference.startswith("docs/control-center/"), "expected local evidence")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), "unresolved evidence: " + reference)
    return fact


def main():
    """Validate source data only; never execute application code or quality."""
    synthesis = load_fact(FACTS / "synthesized" / (SYNTHESIS_ID + ".json"), "synthesized", "synthesis", 1)
    require(isinstance(synthesis.get("body"), str) and synthesis["body"].strip(), "missing body")
    require("outcome" not in synthesis, "synthesis must omit outcome")
    lineage = synthesis.get("derived_from")
    require(isinstance(lineage, list) and len(lineage) == 3, "expected three direct inputs")
    require(all(isinstance(value, str) for value in lineage), "direct IDs must be strings")
    require(len(set(lineage)) == 3 and set(lineage) == set(DIRECT_PATHS), "wrong or duplicate direct inputs")
    evidence_paths = {entry["path"] for entry in synthesis["evidence"]}
    direct = {}
    for fact_id, relative_path in DIRECT_PATHS.items():
        path = FACTS / relative_path
        fact = load_fact(path, "observed", "observation", 0)
        direct[fact_id] = fact
        require(synthesis["level"] == fact["level"] + 1, "must promote exactly one level")
        require(path.relative_to(ROOT).as_posix() in evidence_paths, "direct input missing from evidence")
        require(fact["observation"]["observed_at"] == HORIZON, "unexpected observation horizon")
    records = {}
    for reference, numbers in RECEIPTS.items():
        require(reference in evidence_paths, "original receipt missing from evidence")
        receipt = json.loads((ROOT / reference).read_text(encoding="utf-8"))
        require(receipt.get("observed_at") == HORIZON, "unexpected receipt horizon")
        for number in numbers:
            matches = [record for record in receipt["data"] if record.get("number") == number]
            require(len(matches) == 1, "receipt record missing or ambiguous: " + str(number))
            records[number] = matches[0]
            fact_id = ("github-pr-" if number == 1405 else "github-issue-") + str(number)
            fact = direct[fact_id]
            require(reference in {entry["path"] for entry in fact["evidence"]}, "receipt not linked by direct input")
            observation = fact["observation"]
            for field in ("number", "state", "closed_at", "url"):
                require(observation[field] == matches[0][field], "fact/receipt mismatch: " + field)
            fields = ("base_branch", "head_sha", "merge_commit_sha", "merged_at", "related_issues") if number == 1405 else ("closure", "related_prs")
            for field in fields:
                require(observation[field] == matches[0][field], "fact/receipt mismatch: " + field)
    require(all(records[number]["state"] == "closed" and records[number]["closure"]["commit_sha"] is None for number in (1083, 1133)), "retain closed issues without closing commit")
    require(records[1405]["base_branch"] == "dev" and records[1405]["merged_at"] == "2026-12-23T20:18:26Z", "retain merged repair")

    occurrences = {fact_id: 0 for fact_id in (SYNTHESIS_ID,) + tuple(DIRECT_PATHS)}
    for path in FACTS.rglob("*.json"):
        fact_id = json.loads(path.read_text(encoding="utf-8")).get("id")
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
    print("PASS: fk494-synthesis-lineage (fact.v2 metadata, unique IDs, three level-0 inputs, level 1, local evidence and receipt lineage)")


if __name__ == "__main__":
    main()
