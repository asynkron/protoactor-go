"""Validate the saved delivery-population synthesis using retained JSON only."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
FACT_ID = "level-2-delivery-and-verification-populations"
DIRECT_IDS = [
    "level-1-agent-delivery-mode-comparison",
    "level-1-main-quality-stability",
]
AGENT_IDS = ["agent-runs-20261224t210444z", "agent-runs-20261225t192130z"]
QUALITY_IDS = ["quality-20261223t184004z", "quality-20261224t021657z"]


def require(condition, message):
    if not condition:
        raise ValueError(message)


def load(path):
    resolved = path.resolve()
    require(resolved.is_relative_to(ROOT), "JSON path escapes checkout")
    require(resolved.is_file(), "Missing JSON: " + str(path.relative_to(ROOT)))
    return json.loads(resolved.read_text(encoding="utf-8"))


def main():
    fact_path = FACTS / "synthesized" / (FACT_ID + ".json")
    fact = load(fact_path)
    for key, expected in {
        "schema_version": "fact.v2", "id": FACT_ID, "state": "synthesized",
        "kind": "synthesis", "level": 2,
    }.items():
        require(fact.get(key) == expected, "Invalid fact metadata: " + key)
    for key in ["title", "summary", "component", "body"]:
        require(isinstance(fact.get(key), str) and fact[key].strip(), "Missing " + key)
    matches = [path for path in FACTS.rglob("*.json") if load(path).get("id") == FACT_ID]
    require(matches == [fact_path], "Fact identity must occur exactly once")
    require(len(fact["derived_from"]) == 2 and set(fact["derived_from"]) == set(DIRECT_IDS),
            "Exactly the two specified direct inputs are required")

    required_paths = set()
    for fact_id in DIRECT_IDS:
        path = FACTS / "synthesized" / (fact_id + ".json")
        direct = load(path)
        require(direct["id"] == fact_id and direct["schema_version"] == "fact.v2",
                "Direct fact identity mismatch")
        require(direct["state"] == "synthesized" and direct["level"] == fact["level"] - 1,
                "Direct facts must be same-level inputs promoted once")
        expected = AGENT_IDS if fact_id == DIRECT_IDS[0] else QUALITY_IDS
        require(len(direct["derived_from"]) == 2 and set(direct["derived_from"]) == set(expected),
                "Original receipt lineage changed")
        required_paths.add(path.relative_to(ROOT).as_posix())

    receipts = []
    quality = []
    for source, ids in [("agent-runs", AGENT_IDS), ("quality", QUALITY_IDS)]:
        for receipt_id in ids:
            relative = "docs/control-center/evidence/" + source + "/" + receipt_id + ".json"
            required_paths.add(relative)
            receipt = load(ROOT / relative)
            require(receipt["source"] == source, "Receipt source mismatch")
            if source == "agent-runs":
                rows = receipt["data"]["receipts"]
                require(all(row["updated_at"] < receipt["observed_at"] for row in rows),
                        "Collection is no longer later than task updates")
                receipts.extend(rows)
            else:
                quality.append(receipt["data"])

    evidence = fact["evidence"]
    paths = [item["path"] for item in evidence]
    require(len(paths) == len(set(paths)), "Duplicate evidence reference")
    require(required_paths.issubset(set(paths)), "Missing direct fact or original receipt reference")
    for item in evidence:
        require(isinstance(item.get("label"), str) and item["label"].strip(), "Evidence needs a label")
        path = Path(item["path"])
        require(not path.is_absolute() and ".." not in path.parts, "Evidence must be repository-relative")
        load(ROOT / path)

    task_ids = {row["task_id"] for row in receipts}
    require(len(task_ids) == len(receipts) == 13, "Expected thirteen distinct task receipts")
    require(all(row["receipt_state"] == "exact" for row in receipts), "Non-exact task receipt")
    merge = [row for row in receipts if row["delivery"]["merge"] == "exact"
             and row["delivery"]["quality"] == "exact"
             and row["delivery"]["no_change"] == "unavailable"]
    no_change = [row for row in receipts if row["delivery"]["no_change"] == "exact"
                 and row["delivery"]["merge"] == "unavailable"
                 and row["delivery"]["quality"] == "unavailable"]
    require(len(merge) == 7 and len(no_change) == 6, "Delivery-mode counts changed")

    runs = quality[0]["runs"] + quality[1]["runs"]
    by_id = {row["record_id"]: row for row in runs}
    require(len(by_id) == len(runs) == 14, "Expected fourteen distinct main executions")
    boundary = quality[1]["retained_main_boundary"]
    require(boundary["record_id"] == 12648, "Unexpected retained boundary")
    require(all(by_id[12648][key] == value for key, value in boundary.items()),
            "Retained boundary must duplicate the earlier execution")
    require(all(row["population"] == "main" and row["profile"] == "main-evidence" for row in runs),
            "Quality population changed")
    require(all("revision" not in row and "execution_id" not in row and "record_id" not in row
                for row in receipts), "Agent receipts now expose execution/revision linkage")
    require(all("task_id" not in row for row in runs), "Main executions now expose task linkage")
    require(by_id[12709]["revision"] == by_id[12710]["revision"]
            and by_id[12709]["state"] == "fail" and by_id[12710]["state"] == "pass"
            and by_id[12709]["finished_at"] < by_id[12710]["finished_at"],
            "Same-revision later-pass evidence changed")

    counts = {
        "tasks": len(task_ids), "exact_merge_quality": len(merge), "exact_no_change": len(no_change),
        "executions": len(by_id), "revisions": len({row["revision"] for row in runs}),
        "passed_quality": sum(row["quality_outcome"] == "passed" for row in runs),
        "unknown_quality": sum(row["quality_outcome"] == "unknown" for row in runs),
        "parsed_runs": sum(row["parser_status"] == "parsed" for row in runs),
    }
    require(counts == {"tasks": 13, "exact_merge_quality": 7, "exact_no_change": 6,
                       "executions": 14, "revisions": 13, "passed_quality": 13,
                       "unknown_quality": 1, "parsed_runs": 0}, "Receipt arithmetic changed")
    require(fact["comparison"] == counts, "Saved comparison differs from original receipts")
    print("PASS fk544-delivery-population-lineage: " + json.dumps(counts, sort_keys=True))


if __name__ == "__main__":
    main()
