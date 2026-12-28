"""Validate the actor review-selection synthesis against saved source records."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
IDENTITY = "level-3-actor-review-selection"
INPUTS = ["level-2-maintenance-triage-lenses", "level-2-coverage-cleanup-selection"]
CONTEXT = "actor/actor_context.go"
LOGGING = "actor/middleware/logging.go"
RECEIPTS = [
    "architecture/architecture-20261226t061123z",
    "architecture/architecture-20261227t024733z",
    "project-health/project-health-31c652ba96ec451cba9568339abe642f9bd529d9",
    "project-health/project-health-84d982f7903e7c9bbb7d0560db3c2112d4580f7e",
    "test-coverage/test-coverage-20261227t002233z",
    "test-coverage/test-coverage-20261228t005609z",
]


def require(condition, message):
    if not condition:
        raise SystemExit("FAIL: " + message)


def read(path):
    return json.loads(path.read_text(encoding="utf-8"))


def main():
    facts = {}
    paths = {}
    for path in FACTS.rglob("*.json"):
        item = read(path)
        identity = item["id"]
        require(identity == path.stem and identity not in facts, "unique filename identity")
        facts[identity] = item
        paths[identity] = path.relative_to(ROOT).as_posix()
    for path in FACTS.rglob("*.md"):
        text = path.read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                require(identity not in facts, "duplicate Markdown identity")
                facts[identity] = {"id": identity}
    require(IDENTITY in facts, "missing actor synthesis")
    fact = facts[IDENTITY]
    require(fact["schema_version"] == "fact.v2" and fact["level"] == 3, "fact.v2 level 3")
    require(fact["kind"] == "synthesis" and fact["state"] == "synthesized", "synthesis metadata")
    require(fact["derived_from"] == INPUTS, "exactly two named direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and fact[field].strip(), "missing " + field)
    visited = set()

    def visit(identity, active):
        require(identity not in active and identity in facts, "resolving acyclic lineage")
        if identity in visited:
            return
        item = facts[identity]
        require(item["schema_version"] == "fact.v2", "lineage schema")
        references = [entry["path"] for entry in item["evidence"]]
        require(len(references) == len(set(references)), "unique supporting citations")
        for entry in item["evidence"]:
            target = (ROOT / entry["path"]).resolve()
            require(ROOT in target.parents and target.is_file() and entry["label"].strip(), "resolving contained citation")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct lineage")
        for parent in parents:
            require(parent in facts and facts[parent]["level"] == item["level"] - 1, "one-level promotion")
            require(paths[parent] in references, "cited direct parent")
            visit(parent, active | {identity})
        require(bool(parents) == (item["level"] > 0), "observation boundary")
        visited.add(identity)

    visit(IDENTITY, set())
    shared = sorted(set(facts[INPUTS[0]]["derived_from"]) & set(facts[INPUTS[1]]["derived_from"]))
    require(shared == ["level-1-cleanup-review-priority"], "shared cleanup ancestry")
    citations = [entry["path"] for entry in fact["evidence"]]
    require(all(paths[identity] in citations for identity in visited if identity != IDENTITY), "deduplicated supporting ancestry")
    snapshots = []
    records = []
    for reference in RECEIPTS:
        receipt_path = "docs/control-center/evidence/" + reference + ".json"
        require(receipt_path in citations, "cited original receipt")
        raw_id = reference.split("/")[1]
        require(raw_id in visited and receipt_path in [entry["path"] for entry in facts[raw_id]["evidence"]], "receipt-linked observation")
        receipt = read(ROOT / receipt_path)
        data = receipt["data"]
        records.append(data)
        snapshots.append({
            "receipt": receipt_path, "observed_at": receipt["observed_at"],
            "query": receipt["query"], "map": data["map"],
            "sources": data.get("sources", [data.get("source")]),
            "snapshot": data.get("snapshot"), "total": data["total"],
            "truncated": data["truncated"], "root_partial": data["root_partial"],
            "warning_count": data["warning_count"],
            "traversal_complete": data.get("traversal_complete"),
            "page_complete": data.get("page_complete"),
        })
    architecture = records[:2]
    cleanup = records[2:4]
    coverage = records[4:]
    fields = ["internal_dependencies", "model_relations", "production_files"]
    actor = [next(row for row in data["ranked"] if row["path"] == "actor") for data in architecture]
    actor_delta = {field: actor[1]["metrics"][field] - actor[0]["metrics"][field] for field in fields}
    root_delta = {field: architecture[1]["root_metrics"][field] - architecture[0]["root_metrics"][field] for field in fields}
    require(actor_delta == root_delta == dict(zip(fields, [13, 27, 1])), "reported actor/root growth")
    cleanup_rows = [next(row for row in data["ranked"] if row["path"] == CONTEXT) for data in cleanup]
    ranks = [[row["path"] for row in data["ranked"]].index(CONTEXT) + 1 for data in cleanup]
    require(ranks == [2, 3] and all(row["score"] == 64.13646765105048 for row in cleanup_rows), "context cleanup nomination")
    require(all(LOGGING not in [row["path"] for row in data["ranked"]] for data in cleanup), "logging omitted from both retained cleanup lists")
    logging_rows = [next(row for row in data["ranked"] if row["path"] == LOGGING) for data in coverage]
    require(all(row["metrics"] == {"functions_covered": 0, "functions_total": 1, "lines_covered": 0, "lines_total": 7, "reported_files": 1} for row in logging_rows), "logging reported zero coverage")
    require(all(data["truncated"] for data in cleanup + coverage), "bounded file rankings")
    require(all(data["root_partial"] for data in cleanup), "partial cleanup scoring")
    require(architecture[1]["traversal_complete"] is False, "incomplete later architecture traversal")
    expected = {
        "shared_ancestors": shared, "snapshots": snapshots,
        "actor_delta": actor_delta, "root_delta": root_delta,
        "context_cleanup_ranks": ranks,
        "context_cleanup_scores": [row["score"] for row in cleanup_rows],
        "logging_coverage_metrics": [row["metrics"] for row in logging_rows],
        "logging_in_cleanup_top_ten": [False, False],
    }
    require(fact["comparison"] == expected, "published selection/provenance matches original receipts")
    print("PASS: fk582-fact-synthesis; unique level-3 identity, two level-2 parents, resolving lineage/citations, shared cleanup ancestry once, six receipt-backed actor selection records")


if __name__ == "__main__":
    main()
