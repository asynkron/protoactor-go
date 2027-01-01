"""Validate saved lineage and historical claims without collecting or executing code."""

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parents[3]
CENTER = ROOT / "docs/control-center"
SUBJECT = "level-3-quality-population-diagnostic-selection"
PARENTS = ["level-2-quality-task-continuity-checkpoints", "level-2-quality-diagnostic-selection"]
INTERMEDIATE = [
    "level-1-quality-checkpoint-composition", "level-1-quality-recent-task-query-omission",
    "level-1-quality-evidence-selection", "level-1-quality-outcome-parser-separation",
]
CONTEXT = [
    "level-2-quality-evidence-continuity", "level-3-quality-continuity-coverage-attribution",
    "level-1-classified-failure-later-same-source-pass",
]
RAW_IDS = [
    "quality-20261228t231142z", "quality-20261229t054136z", "quality-20261229t120606z",
    "quality-20261231t134738z", "quality-20261231t204200z",
    "quality-20270101t030251z", "quality-20270101t093356z",
]
CHECKPOINT = "docs/control-center/checkpoints/quality.json"


def require(condition, message):
    if not condition:
        raise SystemExit(message)


def read(path):
    require(not path.is_symlink(), "Symlinked source: " + str(path))
    require(path.resolve().is_relative_to(ROOT), "Escaping source: " + str(path))
    require(path.is_file(), "Missing source: " + str(path))
    return json.loads(path.read_text(encoding="utf-8"))


def fact_path(identity):
    folder = "facts/synthesized/" if identity.startswith("level-") else "facts/raw/quality/"
    return "docs/control-center/" + folder + identity + ".json"


def receipt_path(identity):
    return "docs/control-center/evidence/quality/" + identity + ".json"


def counts(rows, field):
    return {value: sum(row[field] == value for row in rows) for value in sorted({row[field] for row in rows})}


def main():
    # Frozen JSON values preserve originals across LF/CRLF checkout conventions.
    expected_paths = {fact_path(identity) for identity in RAW_IDS}
    expected_paths.update(receipt_path(identity) for identity in RAW_IDS)
    expected_paths.add(CHECKPOINT)
    originals = read(Path(__file__).resolve().parent / "originals.json")
    require(set(originals) == expected_paths, "Incomplete preservation fixture")
    for path, original in originals.items():
        require(read(ROOT / path) == original, "Original changed: " + path)

    by_id = {}
    for path in (CENTER / "facts").rglob("*.json"):
        item = read(path)
        by_id.setdefault(item.get("id"), []).append((path, item))

    def resolve(identity):
        require(len(by_id.get(identity, [])) == 1, "Missing or ambiguous fact: " + identity)
        path, item = by_id[identity][0]
        require(path.relative_to(ROOT).as_posix() == fact_path(identity), "Unexpected fact location")
        require(item["schema_version"] == "fact.v2", "Wrong fact schema")
        return item

    def leaves(identity, active):
        require(identity not in active, "Cyclic lineage: " + identity)
        item = resolve(identity)
        if item["level"] == 0:
            require(item["state"] == "observed", "Expected observed raw fact")
            return {identity}
        require(item["state"] == "synthesized", "Expected synthesized ancestor")
        inputs = item["derived_from"]
        require(len(set(inputs)) == len(inputs) and len(inputs) >= 2, "Non-distinct parents")
        result = set()
        for parent in inputs:
            require(resolve(parent)["level"] == item["level"] - 1, "Nonadjacent lineage: " + identity)
            require(fact_path(parent) in {c["path"] for c in item["evidence"]}, "Uncited direct input")
            result.update(leaves(parent, active | {identity}))
        return result

    fact = resolve(SUBJECT)
    require(fact["level"] == 3 and fact["derived_from"] == PARENTS, "Expected two exact level-2 inputs")
    require(fact["kind"] == "synthesis", "Wrong synthesis kind")
    for key in ("component", "title", "summary", "why", "how", "body"):
        require(isinstance(fact[key], str) and fact[key].strip(), "Missing reader-facing field: " + key)
    require("outcome" not in fact, "Historical synthesis cannot declare acceptance")
    parent_leaves = [leaves(identity, set()) for identity in PARENTS]
    require(leaves(SUBJECT, set()) == set(RAW_IDS), "Unexpected deduplicated ancestry")
    citations = {item["path"] for item in fact["evidence"]}
    require(len(citations) == len(fact["evidence"]), "Repeated supporting citation")
    required_citations = (expected_paths - {CHECKPOINT}) | {fact_path(identity) for identity in PARENTS + INTERMEDIATE + CONTEXT}
    require(required_citations <= citations, "Missing lineage, original or context citation")
    for path in citations:
        require((ROOT / path).resolve().is_relative_to(CENTER), "Citation outside control center")
        read(ROOT / path)

    receipts = {identity: read(ROOT / receipt_path(identity)) for identity in RAW_IDS}
    cohorts, executions = [], {}
    for identity, receipt in receipts.items():
        raw = resolve(identity)
        require(receipt["schema_version"] == "quality.v1", "Wrong receipt schema")
        require(receipt_path(identity) in {c["path"] for c in raw["evidence"]}, "Unlinked original receipt")
        rows, observation = receipt["data"]["runs"], raw["observation"]
        require(observation["observed_at"] == receipt["observed_at"], "Collection time mismatch")
        require(observation["run_count"] == len(rows), "Raw run count mismatch")
        require(observation["outcomes"] == counts(rows, "quality_outcome"), "Raw outcome count mismatch")
        require(observation["parsed_runs"] == 0 and observation["failed_cases"] is None, "Parser limitation changed")
        require(not receipt["data"]["failure_signatures"], "Failure detail now available; reassess prose")
        longest = max(rows, key=lambda row: row["duration_ms"])
        require(observation["longest_run_record_id"] == longest["record_id"] and observation["longest_run_ms"] == longest["duration_ms"], "Raw longest run mismatch")
        query = receipt["query"]
        require(query["days"] == 3 and query["limit"] == 50 and query["has_more"] is False, "Query scope changed")
        require(len({row["record_id"] for row in rows}) == len(rows), "Duplicate row within cohort")
        for row in rows:
            identity_key = row["record_id"]
            require(identity_key not in executions or executions[identity_key] == row, "Conflicting saved execution")
            executions[identity_key] = row
        cohorts.append({"fact_id": identity, "receipt": receipt_path(identity), "observed_at": receipt["observed_at"], "query": query, "limitations": receipt["limitations"], "record_ids": sorted(row["record_id"] for row in rows), "retained_main_boundary": receipt["data"]["retained_main_boundary"]})

    def run_set(ancestors):
        return {row["record_id"] for identity in ancestors for row in receipts[identity]["data"]["runs"]}

    parent_runs = [run_set(ancestors) for ancestors in parent_leaves]
    boundary_ids = set()
    for receipt in receipts.values():
        boundary = receipt["data"]["retained_main_boundary"]
        boundary_ids.add(boundary["record_id"])
        if boundary["record_id"] in executions:
            require(all(executions[boundary["record_id"]][key] == value for key, value in boundary.items()), "Boundary identity mismatch")

    continuity = []
    for earlier, later in ((RAW_IDS[0], RAW_IDS[1]), (RAW_IDS[5], RAW_IDS[6])):
        previous, current = receipts[earlier], receipts[later]
        recovery = current["query"]["checkpoint_recovery"]
        missing, overlap = [executions[recovery[key]] for key in ("missing_record_id", "overlap_record_id")]
        require(missing in previous["data"]["runs"] and overlap in previous["data"]["runs"], "Recovery source missing")
        require(missing["record_id"] not in {row["record_id"] for row in current["data"]["runs"]}, "Omitted row now present")
        require((missing["population"], missing["profile"], missing["quality_outcome"]) == ("task", "run-quality", "passed"), "Missing task classification changed")
        require((overlap["population"], overlap["profile"], overlap["quality_outcome"]) == ("main", "main-evidence", "passed"), "Overlap classification changed")
        require(overlap["finished_at"] < missing["finished_at"] < previous["observed_at"] < current["observed_at"], "Recovery chronology mismatch")
        require(all(row["population"] == "main" for row in current["data"]["runs"]), "Later cohort population changed")
        continuity.append({"earlier_fact_id": earlier, "later_fact_id": later, "missing_saved_execution": missing, "overlap_execution": overlap, "next_evidence": "task query-presence or retention evidence; preserve the saved pass"})

    diagnostics = []
    for record_id, outcome, question in ((13586, "quality_evidence_unavailable", "recover the attributed quality outcome"), (13896, "real_verification_failure", "explain the historical classified failure alongside the later pass")):
        selected = executions[record_id]
        require(selected["quality_outcome"] == outcome and selected["state"] == "fail", "Diagnostic class mismatch")
        same_scope = sorted((row for row in executions.values() if all(row[key] == selected[key] for key in ("revision", "population", "profile"))), key=lambda row: row["finished_at"])
        passes = [row for row in same_scope if row["quality_outcome"] == "passed"]
        diagnostics.append({"selected_execution": selected, "scope_runs_by_finish": same_scope, "latest_execution_id": same_scope[-1]["record_id"], "last_pass_id": passes[-1]["record_id"] if passes else None, "next_evidence": question})
    require(diagnostics[0]["latest_execution_id"] == 13586 and diagnostics[0]["last_pass_id"] == 13578, "Unavailable chronology changed")
    require(diagnostics[1]["latest_execution_id"] == diagnostics[1]["last_pass_id"] == 13898, "Later same-source pass must remain visible")
    require(executions[13587]["quality_outcome"] == "passed" and executions[13587]["revision"] != executions[13586]["revision"], "Different-source contrary pass changed")
    rows = list(executions.values())
    expected = {
        "ancestry": {"unique_raw_ids": sorted(RAW_IDS), "shared_raw_ids": sorted(parent_leaves[0] & parent_leaves[1])},
        "cohorts": cohorts,
        "execution_accounting": {
            "parent_counts": {identity: len(ids) for identity, ids in zip(PARENTS, parent_runs)},
            "shared_execution_count": len(parent_runs[0] & parent_runs[1]),
            "unique_record_ids": sorted(executions), "run_count": len(executions),
            "quality_outcomes": counts(rows, "quality_outcome"), "execution_states": counts(rows, "state"),
            "populations": counts(rows, "population"), "profiles": counts(rows, "profile"), "parser_statuses": counts(rows, "parser_status"),
            "repeated_boundary_ids": sorted(boundary_ids & executions.keys()),
            "outside_boundary_ids": sorted(boundary_ids - executions.keys()), "boundary_additional_executions": 0,
        },
        "continuity_cases": continuity, "diagnostic_cases": diagnostics,
        "different_source_pass": executions[13587],
    }
    require(fact["comparison"] == expected, "Receipt-derived structured claims disagree")
    require(len(rows) == 84 and counts(rows, "parser_status") == {"unknown": 84}, "Historical scope changed")
    print("PASS fk825: 2 adjacent parents, 7 raw ancestors, 84 unique executions; citations, continuity, outcome chronology and originals agree")


if __name__ == "__main__":
    main()
