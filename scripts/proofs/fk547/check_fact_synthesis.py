"""Check the saved coverage/quality source join without executing repository code."""

import json
from pathlib import Path
import re


ROOT = Path(__file__).resolve().parents[3]
FACTS = ROOT / "docs/control-center/facts"
FACT_ID = "level-1-coverage-quality-source-alignment"
INPUTS = ("test-coverage-20261228t005609z", "quality-20261228t034354z")
KINDS = ("test-coverage", "quality")
PUBLICATIONS = ("1876e903330b8fd49ac00cea5f7463485cc2410f", "432745964b4e720162e07e51400de89c15ab3c37")
REVISION = "e39bdf419976b007e0adfdba11b43fafaefc02f9"


def require(condition, message):
    """Reject an inconsistent published analytical claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def read_json(path):
    """Read only saved analytical source files."""
    require(path.is_file(), "missing file: " + str(path.relative_to(ROOT)))
    return json.loads(path.read_text(encoding="utf-8"))


def load_fact(path, level, state, kind):
    """Validate identity, hierarchy and contained, resolving evidence citations."""
    fact = read_json(path)
    require(fact["schema_version"] == "fact.v2" and fact["id"] == path.stem, "fact identity")
    require(type(fact["level"]) is int and fact["level"] == level, "hierarchy level")
    require(fact["state"] == state and fact["kind"] == kind, "fact state/kind")
    for field in ("title", "summary", "component"):
        require(isinstance(fact.get(field), str) and fact[field].strip(), "missing " + field)
    require(fact.get("evidence"), "missing evidence")
    for entry in fact["evidence"]:
        reference = entry["path"]
        require(entry.get("label") and reference.startswith("docs/control-center/"), "local labeled evidence")
        target = (ROOT / reference).resolve()
        require(ROOT in target.parents and target.is_file(), "unresolved evidence: " + reference)
    return fact


def main():
    """Recompute the exact revision join, coverage arithmetic and sample limits."""
    fact = load_fact(FACTS / "synthesized" / (FACT_ID + ".json"), 1, "synthesized", "synthesis")
    require(fact.get("derived_from") == list(INPUTS), "exactly two distinct level-0 direct inputs")
    require(isinstance(fact.get("body"), str) and fact["body"].strip(), "missing analytical body")
    citations = {entry["path"] for entry in fact["evidence"]}
    receipts = []
    inputs = []
    for fact_id, kind, publication in zip(INPUTS, KINDS, PUBLICATIONS):
        path = FACTS / "raw" / kind / (fact_id + ".json")
        direct = load_fact(path, 0, "observed", "observation")
        require(not direct.get("derived_from") and direct["source_type"] == kind, "direct observation provenance")
        reference = "docs/control-center/evidence/" + kind + "/" + fact_id + ".json"
        require(reference in {entry["path"] for entry in direct["evidence"]}, "direct receipt linkage")
        for required_path in (path.relative_to(ROOT).as_posix(), reference):
            require(required_path in citations, "missing direct fact/original receipt citation")
            require(any(entry["path"] == required_path and publication in entry["label"] for entry in fact["evidence"]), "publication citation")
        receipt = read_json(ROOT / reference)
        require(receipt["schema_version"] == kind + ".v1" and receipt["source"] == kind, "receipt schema/source")
        require(direct["observation"]["observed_at"] == receipt["observed_at"], "observation time")
        receipts.append(receipt)
        inputs.append(direct)
    coverage, quality = receipts
    data = coverage["data"]
    metrics = data["metrics"]
    require(metrics == {"lines_covered": 11793, "lines_total": 16308, "functions_covered": 1197, "functions_total": 1453, "reported_files": 210}, "aggregate counts")
    percentages = {unit: round(100 * metrics[unit + "_covered"] / metrics[unit + "_total"], 10) for unit in ("lines", "functions")}
    for unit in percentages:
        require(inputs[0]["observation"][unit + "_percent"] == round(percentages[unit], 2), "raw percentage")
    require(inputs[0]["observation"]["reported_files"] == metrics["reported_files"], "raw file count")
    require(inputs[0]["observation"]["measurement_revision"] == REVISION, "raw measured revision")
    for source in ("source", "map"):
        require(data[source]["state"] == "ok" and data[source]["revision"] == data[source]["current_revision"] == REVISION, "measured provenance")
    require(data["source"]["generated_at"] == "2026-12-28T00:42:16Z", "coverage generation")
    require(data["truncated"] is True and data["root_partial"] is False and data["warning_count"] == 0, "coverage limits")
    require(data["total"] == 493, "ranked population is distinct from reported files")
    require(coverage["query"] == {"clock": "request UTC", "days": 30, "lens": "coverage", "limit": 8, "tool": "get_project_health", "view": "files"}, "coverage query")
    rows = data["ranked"]
    require(len(rows) == len({row["path"] for row in rows}) == 8, "eight unique returned paths")
    for row in rows:
        require(row["state"] == "ok" and row["partial"] is False and row["score"] == 0, "cohort completeness")
        require(row["metrics"]["lines_covered"] == row["metrics"]["functions_covered"] == 0, "zero covered units")
        require(row["metrics"]["reported_files"] == 1, "per-file count")
    totals = {field: sum(row["metrics"][field] for row in rows) for field in metrics}
    require(totals == {"lines_covered": 0, "lines_total": 119, "functions_covered": 0, "functions_total": 19, "reported_files": 8}, "zero-cohort totals")
    runs = quality["data"]["runs"]
    require(len(runs) == len({run["record_id"] for run in runs}) == 10, "distinct quality executions")
    matching = [run for run in runs if run["revision"] == data["source"]["revision"]]
    require(len(matching) == 1 and matching[0]["record_id"] == 13353, "exact revision join membership")
    run = matching[0]
    require(run["state"] == "pass" and run["quality_outcome"] == "passed", "matching outcome")
    require(run["population"] == "main" and run["profile"] == "main-evidence" and run["parser_status"] == "unknown", "matching scope/parser")
    require(run["finished_at"] == "2026-12-28T00:42:16.146227Z", "matching finish time")
    outcomes = {outcome: sum(run["quality_outcome"] == outcome for run in runs) for outcome in sorted({run["quality_outcome"] for run in runs})}
    require(outcomes == {"passed": 9, "quality_evidence_unavailable": 1}, "retain contrary quality evidence")
    require(all(run["parser_status"] == "unknown" for run in runs), "unknown parser population")
    require(quality["query"] == {"days": 3, "deferred_runs": 0, "has_more": False, "limit": 50, "pages": 2, "timing_sample_bytes": 65536, "tool": "faktorial_workspace_read_context", "total_count": 51}, "quality sample limits")
    parsed = sum(run["parser_status"] == "parsed" for run in runs)
    observation = inputs[1]["observation"]
    require(observation["run_count"] == len(runs) and observation["outcomes"] == outcomes and observation["parsed_runs"] == parsed == 0 and observation["failed_cases"] is None, "quality observation totals")
    comparison = {
        "measured_revision": REVISION,
        "publication_revisions": dict(zip(KINDS, PUBLICATIONS)),
        "matching_quality_runs": matching,
        "coverage": {"observed_at": coverage["observed_at"], "query": coverage["query"], "source": data["source"], "map": data["map"], "metrics": metrics, "percentages": percentages, "ranked_population_total": data["total"], "truncated": data["truncated"], "root_partial": data["root_partial"], "warning_count": data["warning_count"], "returned_zero_cohort": [{"path": row["path"], "metrics": row["metrics"]} for row in rows], "returned_zero_cohort_totals": totals},
        "quality_sample": {"observed_at": quality["observed_at"], "query": quality["query"], "run_count": len(runs), "outcomes": outcomes, "parsed_runs": parsed, "failed_cases": observation["failed_cases"], "failure_signatures": quality["data"]["failure_signatures"], "retained_main_boundary": quality["data"]["retained_main_boundary"]},
        "linkage": {"source_revision_match": True, "shared_execution_identity": "unknown", "suite_membership": "unknown", "environment_identity": "unknown", "full_reported_file_membership": "unknown"},
    }
    require(fact.get("comparison") == comparison, "published comparison differs from original receipts")
    occurrences = {fact_id: 0 for fact_id in (FACT_ID,) + INPUTS}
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
    require(all(count == 1 for count in occurrences.values()), "fact IDs must be unique")
    print("PASS: fk547-coverage-quality-synthesis (one-level lineage, resolving citations, exact revision join: 13353; aggregate arithmetic; eight zero-covered paths: 119 lines, 19 functions; explicit unknown execution linkage)")


if __name__ == "__main__":
    main()
