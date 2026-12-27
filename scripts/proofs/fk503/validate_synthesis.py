"""Validate fk503 metadata, direct lineage and retained receipt arithmetic."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
SYNTHESIS_ID = "level-1-agent-delivery-mode-comparison"
INPUTS = ("agent-runs-20261224t210444z", "agent-runs-20261225t192130z")


def require(condition, message):
    """Stop with a source-contract diagnostic."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read_json(path):
    """Read retained source without invoking application code."""
    return json.loads(path.read_text(encoding="utf-8"))


def load_fact(path, state, kind, level):
    """Check fact metadata and resolve contained local evidence."""
    require(path.is_file(), "missing fact: " + str(path.relative_to(ROOT)))
    fact = read_json(path)
    require(fact.get("id") == path.stem, "ID must match filename")
    require(fact.get("schema_version") == "fact.v2", "expected fact.v2")
    require(fact.get("state") == state and fact.get("kind") == kind, "wrong state or kind")
    require(type(fact.get("level")) is int and fact["level"] == level, "wrong level")
    for field in ("title", "summary", "component"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), "missing " + field)
    require(isinstance(fact.get("evidence"), list) and fact["evidence"], "missing evidence")
    for entry in fact["evidence"]:
        require(isinstance(entry, dict), "expected evidence object")
        require(isinstance(entry.get("label"), str) and entry["label"].strip(), "missing evidence label")
        reference = entry.get("path")
        require(isinstance(reference, str) and reference.startswith("docs/control-center/"), "expected local evidence")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), "unresolved evidence: " + reference)
    return fact


def main():
    """Recompute structured claims from original receipts, without prose assertions."""
    synthesis = load_fact(FACTS / "synthesized" / (SYNTHESIS_ID + ".json"), "synthesized", "synthesis", 1)
    require(isinstance(synthesis.get("body"), str) and synthesis["body"].strip(), "missing body")
    require("outcome" not in synthesis, "synthesis must omit outcome")
    lineage = synthesis.get("derived_from")
    require(isinstance(lineage, list) and len(lineage) == 2, "expected two direct inputs")
    require(all(isinstance(value, str) for value in lineage), "expected string IDs")
    require(set(lineage) == set(INPUTS), "wrong or duplicate direct lineage")
    evidence = {entry["path"] for entry in synthesis["evidence"]}
    samples = []
    task_sets = []
    for fact_id in INPUTS:
        fact_path = FACTS / "raw/agent-runs" / (fact_id + ".json")
        fact = load_fact(fact_path, "observed", "observation", 0)
        require(synthesis["level"] == fact["level"] + 1, "must promote exactly once")
        require(fact_path.relative_to(ROOT).as_posix() in evidence, "missing direct evidence")
        reference = "docs/control-center/evidence/agent-runs/" + fact_id + ".json"
        require(reference in evidence, "missing original receipt")
        require(reference in {entry["path"] for entry in fact["evidence"]}, "direct input must link receipt")
        receipt = read_json(ROOT / reference)
        require(receipt["schema_version"] == "agent-runs.v1" and receipt["source"] == "agent-runs", "wrong receipt schema")
        require(receipt["query"]["task_history"] == "task-history-20261223t183856z", "changed selection provenance")
        rows = receipt["data"]["receipts"]
        ids = {row["task_id"] for row in rows}
        require(len(ids) == len(rows) and rows, "duplicate or missing tasks")
        task_sets.append(ids)
        dates = [row["updated_at"] for row in rows]
        require(all(re.fullmatch(r"2026-12-23T\d{2}:\d{2}:\d{2}\.\d+Z", date) for date in dates), "unexpected task update date")
        require(all(date < receipt["observed_at"] for date in dates), "updates must predate collection")
        merges = 0
        no_changes = 0
        for row in rows:
            delivery = row["delivery"]
            require(row["receipt_state"] == "exact", "non-exact receipt")
            require(all(row[field] == "unavailable" for field in ("usage", "estimated_cost", "provider_billed_actual")), "resource evidence changed")
            require(delivery["senior_review"] == "unavailable", "review evidence changed")
            if delivery["merge"] == "exact":
                require(delivery["quality"] == "exact" and delivery["no_change"] == "unavailable", "ambiguous merge mode")
                merges += 1
            else:
                require(delivery["merge"] == "unavailable" and delivery["no_change"] == "exact" and delivery["quality"] == "unavailable", "unexpected delivery mode")
                no_changes += 1
        tools = receipt["data"]["tool_usage"]
        observation = fact["observation"]
        for field, value in (("observed_at", receipt["observed_at"]), ("tasks", len(rows)), ("exact_merge_evidence", merges), ("missing_usage", len(rows)), ("reported_usage", 0), ("billed_evidence", 0), ("tool_calls", tools["total_count"])):
            require(observation[field] == value, "direct observation/receipt mismatch: " + field)
        samples.append({
            "fact_id": fact_id,
            "observed_at": receipt["observed_at"],
            "tasks": len(rows),
            "exact_merge_quality": merges,
            "exact_no_change": no_changes,
            "updated_at_min": min(dates),
            "updated_at_max": max(dates),
            "tool_calls": tools["total_count"],
            "tool_window_days": tools["window_days"],
            "tool_capture": tools["capture"],
            "exact_proof": sum(row["delivery"]["proof"] == "exact" for row in rows),
            "unavailable_proof": sum(row["delivery"]["proof"] == "unavailable" for row in rows),
        })
    require([(sample["tasks"], sample["exact_merge_quality"], sample["exact_no_change"]) for sample in samples] == [(10, 4, 6), (3, 3, 0)], "receipt categories changed; reassess comparison")
    disjoint = task_sets[0].isdisjoint(task_sets[1])
    require(disjoint, "task sets overlap; reassess comparison")
    require(synthesis.get("comparison") == {"samples": samples, "task_sets_disjoint": disjoint}, "structured comparison differs from retained receipts")

    occurrences = {fact_id: 0 for fact_id in (SYNTHESIS_ID,) + INPUTS}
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
    require(all(count == 1 for count in occurrences.values()), "fact IDs must be unique: " + str(occurrences))
    print("PASS: fk503-synthesis-lineage (metadata, unique IDs, two level-0 inputs promoted once, local evidence, receipt categories, disjoint tasks, dates and partial captures)")


if __name__ == "__main__":
    main()
