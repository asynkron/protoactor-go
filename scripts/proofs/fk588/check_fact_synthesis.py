"""Check saved cohort arithmetic and adjacent-level fact lineage without execution."""

import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
IDENTITY = "level-3-open-cohort-delivery-evidence"
INPUTS = ["level-2-automation-efficiency-evidence", "level-2-delivery-and-verification-populations"]
RECEIPTS = [
    "docs/control-center/evidence/task-history/task-history-20261223t094146z.json",
    "docs/control-center/evidence/agent-runs/agent-runs-20261224t210444z.json",
    "docs/control-center/evidence/agent-runs/agent-runs-20261225t192130z.json",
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
    require(IDENTITY in facts, "missing cohort synthesis")
    fact = facts[IDENTITY]
    require(fact["schema_version"] == "fact.v2" and fact["level"] == 3, "fact.v2 level 3")
    require(fact["kind"] == "synthesis" and fact["state"] == "synthesized", "synthesis metadata")
    require(fact["derived_from"] == INPUTS, "exactly two named level-2 inputs")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and fact[field].strip(), "missing " + field)
    visited = set()

    def visit(identity, active):
        require(identity not in active and identity in facts, "resolving acyclic lineage")
        if identity in visited:
            return
        item = facts[identity]
        require(item["schema_version"] == "fact.v2", "lineage schema")
        citations = [entry["path"] for entry in item["evidence"]]
        require(len(citations) == len(set(citations)), "unique supporting citations")
        for entry in item["evidence"]:
            target = (ROOT / entry["path"]).resolve()
            require(ROOT in target.parents and target.is_file() and entry["label"].strip(), "contained resolving citation")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct parents")
        require(bool(parents) == (item["level"] > 0), "raw observation boundary")
        for parent in parents:
            require(parent in facts and facts[parent]["level"] == item["level"] - 1, "adjacent-level promotion")
            require(paths[parent] in citations, "cited direct parent")
            visit(parent, active | {identity})
        visited.add(identity)

    visit(IDENTITY, set())
    citations = [entry["path"] for entry in fact["evidence"]]
    require(all(paths[identity] in citations for identity in visited if identity != IDENTITY), "deduplicated supporting ancestry")
    snapshots = []
    records = []
    for reference in RECEIPTS:
        require(reference in citations, "cited original receipt")
        raw_id = Path(reference).stem
        require(raw_id in visited and reference in [entry["path"] for entry in facts[raw_id]["evidence"]], "receipt-linked ancestry")
        receipt = read(ROOT / reference)
        records.append(receipt["data"])
        snapshots.append({"receipt": reference, "observed_at": receipt["observed_at"], "query": receipt["query"]})
    require(fact["snapshots"] == snapshots, "exact observation and query metadata")
    tasks = records[0]
    require(len({row["task_id"] for row in tasks}) == len(tasks), "unique task snapshot rows")
    children = [row for row in tasks if row["automation_child"] is True]
    cohort = {row["task_id"]: row for row in children if row["state"] == "open"}
    require(sorted(cohort) == ["fk89", "fk91", "fk92", "fk93", "fk94", "fk95", "fk96"], "seven historical open children")
    deliveries = {}
    for reference, data in zip(RECEIPTS[1:], records[1:]):
        for row in data["receipts"]:
            require(row["task_id"] not in deliveries, "unique delivery task across receipts")
            deliveries[row["task_id"]] = (reference, row)
    members = []
    modes = {"exact_merge_quality": 0, "exact_no_change": 0}
    for identity in sorted(cohort):
        require(identity in deliveries, "matched cohort task")
        reference, row = deliveries[identity]
        delivery = row["delivery"]
        require(row["receipt_state"] == "exact", "exact receipt state")
        if delivery["merge"] == delivery["quality"] == "exact" and delivery["no_change"] == "unavailable":
            mode = "exact_merge_quality"
        elif delivery["no_change"] == "exact" and delivery["merge"] == delivery["quality"] == "unavailable":
            mode = "exact_no_change"
        else:
            raise SystemExit("FAIL: unclassified delivery mode")
        modes[mode] += 1
        require(cohort[identity]["closed_at"] is None, "no historical closure timestamp")
        members.append({
            "task_id": identity, "historical_state": cohort[identity]["state"],
            "historical_updated_at": cohort[identity]["updated_at"],
            "receipt": reference, "receipt_updated_at": row["updated_at"],
            "receipt_state": row["receipt_state"], "delivery": delivery, "mode": mode,
            "usage": row["usage"], "estimated_cost": row["estimated_cost"],
            "provider_billed_actual": row["provider_billed_actual"],
        })
    require(modes == {"exact_merge_quality": 6, "exact_no_change": 1}, "six merge/quality and one no-change")
    require(fact["cohort"] == members, "independently recomputed cohort claims")
    require(fact["comparison"] == {
        "historical_automation_children": len(children),
        "historical_closed_children": sum(row["state"] == "closed" for row in children),
        "historical_open_children": len(cohort), "matched_tasks": len(members),
        "exact_merge_quality": modes["exact_merge_quality"], "exact_no_change": modes["exact_no_change"],
    }, "independently recomputed delivery counts")
    print("PASS: fk588-cohort-lineage; 7 matched tasks, 6 exact merge/quality, 1 exact no-change; resolving adjacent-level acyclic lineage")


if __name__ == "__main__":
    main()
