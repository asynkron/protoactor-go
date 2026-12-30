"""Validate the continuity/coverage synthesis using saved repository data only."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-3-quality-continuity-coverage-attribution"
PARENTS = ["level-2-quality-evidence-continuity", "level-2-source-pass-coverage-attribution"]
CONTEXT = ["level-2-coverage-pass-nontransferability", "level-2-shared-quality-lineage", "level-2-test-confidence-evidence"]
QUALITY = ["quality-20261228t231142z", "quality-20261229t054136z", "quality-20261229t120606z"]
COVERAGE = ["test-coverage-20261228t005609z", "test-coverage-20261229t011601z"]


def require(condition, message):
    """Reject unsupported source-state claims."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular input files inside the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Read JSON without executing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Check labeled, unique, resolving local evidence references."""
    paths = []
    for entry in item["evidence"]:
        require(entry["path"].startswith(BASE) and entry["label"].strip(), "local labeled evidence")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations: " + item["id"])
    return paths


def counts(rows, field):
    """Count original rows by their observed field values."""
    return {value: sum(row[field] == value for row in rows) for value in sorted({row[field] for row in rows})}


def main():
    """Resolve lineage and recompute published accounting from original receipts."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 3, "level 3")
    require(fact["state"] == "synthesized" and fact["kind"] == "synthesis", "state/kind")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exact direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and fact[field].strip(), "nonempty " + field)

    print("Checking fact identities and lineage...", flush=True)
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        item = read(path.relative_to(ROOT).as_posix())
        if "id" in item:
            index.setdefault(item["id"], []).append(item)
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = contained(path.relative_to(ROOT).as_posix()).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append({"id": identity})

    def visit(identity, active):
        require(identity not in active and len(index.get(identity, [])) == 1, "unique acyclic identity: " + identity)
        item = index[identity][0]
        require(item["schema_version"] == "fact.v2" and type(item["level"]) is int and item["level"] >= 0, "ancestry schema/level")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct inputs")
        require(not parents if item["level"] == 0 else len(parents) >= 2, "hierarchical input count")
        citations(item)
        leaves = set()
        for parent_id in parents:
            require(len(index.get(parent_id, [])) == 1, "resolving parent")
            require(index[parent_id][0]["level"] == item["level"] - 1, "one-level promotion")
            leaves.update(visit(parent_id, active + [identity]))
        return leaves if parents else {identity}

    print("Checking receipt accounting...", flush=True)
    leaves = visit(IDENTITY, [])
    parent_leaves = [visit(identity, []) for identity in PARENTS]
    shared = parent_leaves[0] & parent_leaves[1]
    require(shared == {QUALITY[1]} and leaves == set(QUALITY + COVERAGE), "five raw ancestors; shared quality counted once")
    expected_paths = [BASE + "facts/synthesized/" + identity + ".json" for identity in PARENTS + CONTEXT]
    for identity, path in zip(PARENTS + CONTEXT, expected_paths):
        require(len(index.get(identity, [])) == 1 and read(path) == index[identity][0], "unique cited identity")
    for entries in index.values():
        for other in entries:
            if other["id"] != IDENTITY and other.get("state") == "synthesized":
                require(set(other.get("derived_from", [])) != set(PARENTS), "no duplicate direct join")

    receipts = {}
    for identity in QUALITY + COVERAGE:
        source = "quality" if identity in QUALITY else "test-coverage"
        raw_path = BASE + "facts/raw/" + source + "/" + identity + ".json"
        receipt_path = BASE + "evidence/" + source + "/" + identity + ".json"
        raw, receipt = read(raw_path), read(receipt_path)
        require(raw == index[identity][0] and raw["state"] == "observed" and raw["kind"] == "observation", "terminal raw observation")
        require(citations(raw) == [receipt_path], "original receipt link")
        require(receipt["source"] == source and receipt["schema_version"] == source + ".v1", "receipt type")
        receipts[identity] = receipt
        expected_paths.extend([raw_path, receipt_path])

    runs = {}
    cohorts = []
    for identity in QUALITY:
        receipt = receipts[identity]
        rows = receipt["data"]["runs"]
        require(len(rows) == len({row["record_id"] for row in rows}), "distinct cohort executions")
        for row in rows:
            require(row["record_id"] not in runs or runs[row["record_id"]] == row, "consistent repeated execution")
            runs[row["record_id"]] = row
        longest = max(rows, key=lambda row: row["duration_ms"])
        require(index[identity][0]["observation"] == {"observed_at": receipt["observed_at"], "failed_cases": None, "longest_run_ms": longest["duration_ms"], "longest_run_record_id": longest["record_id"], "outcomes": counts(rows, "quality_outcome"), "parsed_runs": 0, "run_count": len(rows)}, "raw quality accounting")
        require(all(row["parser_status"] == "unknown" for row in rows) and receipt["data"]["failure_signatures"] == [], "unknown parsers and absent signatures")
        cohorts.append({"fact_id": identity, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "record_ids": sorted(row["record_id"] for row in rows), "retained_main_boundary": receipt["data"]["retained_main_boundary"]})

    parent_ids = []
    for raw_ids in parent_leaves:
        parent_ids.append({row["record_id"] for identity in raw_ids if identity in QUALITY for row in receipts[identity]["data"]["runs"]})
    require(len(runs) == 27 and len(parent_ids[0] & parent_ids[1]) == 9, "deduplicated execution union")
    rows = list(runs.values())
    missing = receipts[QUALITY[1]]["query"]["checkpoint_recovery"]
    require(missing == {"missing_record_id": 13518, "overlap_record_id": 13512}, "query recovery identities")
    require(13518 not in cohorts[1]["record_ids"] and runs[13518]["quality_outcome"] == "passed", "query absence preserves saved pass")
    require(runs[13578]["revision"] == runs[13586]["revision"] and runs[13578]["finished_at"] < runs[13586]["finished_at"], "same-source chronology")
    require(runs[13578]["quality_outcome"] == "passed" and runs[13586]["quality_outcome"] == "quality_evidence_unavailable" and runs[13586]["state"] == "fail", "retained unavailability distinct from test failure")

    coverage = []
    for identity in COVERAGE:
        receipt = receipts[identity]
        data, metrics = receipt["data"], receipt["data"]["metrics"]
        require(data["source"]["revision"] == data["source"]["current_revision"] == data["map"]["revision"] == data["map"]["current_revision"], "aligned source/map")
        require(data["source"]["state"] == data["map"]["state"] == "ok", "source/map state")
        require(data["truncated"] is True and data["root_partial"] is False and data["warning_count"] == 0 and receipt["query"]["limit"] == 8, "bounded coverage ranking")
        require(index[identity][0]["observation"] == {"observed_at": receipt["observed_at"], "measurement_revision": data["source"]["revision"], "reported_files": metrics["reported_files"], "lines_percent": round(100 * metrics["lines_covered"] / metrics["lines_total"], 2), "functions_percent": round(100 * metrics["functions_covered"] / metrics["functions_total"], 2)}, "raw coverage accounting")
        coverage.append({"fact_id": identity, "observed_at": receipt["observed_at"], "source": data["source"], "map": data["map"], "metrics": metrics, "line_percent": round(100 * metrics["lines_covered"] / metrics["lines_total"], 10), "query": receipt["query"], "limitations": receipt["limitations"], "ranked_population_total": data["total"], "truncated": data["truncated"], "root_partial": data["root_partial"], "warning_count": data["warning_count"]})
    earlier, later = [receipts[identity]["data"] for identity in COVERAGE]
    require(earlier["ranked"] == later["ranked"], "unchanged returned cohort")
    require(len(later["ranked"]) == len({row["path"] for row in later["ranked"]}) == 8, "eight distinct ranked paths")
    require(all(row["metrics"]["lines_covered"] == row["metrics"]["functions_covered"] == 0 for row in later["ranked"]), "zero-covered returned cohort")
    matching = sorted([row for row in rows if row["revision"] == later["source"]["revision"]], key=lambda row: row["finished_at"])
    require([row["record_id"] for row in matching] == [13535] and matching[0]["quality_outcome"] == "passed", "only retained later-coverage-source execution is a pass")
    require(runs[13586]["revision"] != later["source"]["revision"], "unavailable execution measures another source")
    expected = {
        "ancestry": {"shared_level_0": sorted(shared), "unique_level_0": sorted(leaves)},
        "quality_cohorts": cohorts,
        "execution_accounting": {"parent_counts": {identity: len(ids) for identity, ids in zip(PARENTS, parent_ids)}, "shared_execution_count": len(parent_ids[0] & parent_ids[1]), "unique_record_ids": sorted(runs), "run_count": len(runs), "quality_outcomes": counts(rows, "quality_outcome"), "execution_states": counts(rows, "state"), "parser_statuses": counts(rows, "parser_status"), "populations": counts(rows, "population")},
        "historical_missing_execution": runs[missing["missing_record_id"]],
        "other_source_chronology": [runs[13578], runs[13586]],
        "global_latest_execution": max(rows, key=lambda row: row["finished_at"]),
        "coverage": coverage,
        "aggregate_delta": {key: later["metrics"][key] - value for key, value in earlier["metrics"].items()},
        "line_percentage_point_delta": round(100 * later["metrics"]["lines_covered"] / later["metrics"]["lines_total"] - 100 * earlier["metrics"]["lines_covered"] / earlier["metrics"]["lines_total"], 10),
        "returned_cohort_totals_each": {key: sum(row["metrics"][key] for row in later["ranked"]) for key in later["metrics"]},
        "retained_coverage_source_runs": matching,
        "linkage": {"source_match": True, "shared_execution_identity": "unknown", "suite_membership": "unknown", "environment_identity": "unknown", "full_reported_file_membership": "unknown", "test_improvement_attribution": "unknown"},
    }
    require(fact["comparison"] == expected, "published accounting, joins, arithmetic and limits match original receipts")
    require(set(citations(fact)) == set(expected_paths), "direct parents, context, raw ancestors and receipts cited")
    print("PASS: fk691-fact-synthesis-source-state; unique adjacent acyclic lineage; five raw ancestors; 27 executions with shared nine counted once; receipt-backed coverage arithmetic and source-specific chronology; resolving citations")


if __name__ == "__main__":
    main()
