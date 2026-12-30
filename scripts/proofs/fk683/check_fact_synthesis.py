"""Validate the combined coverage decision against saved JSON receipts only."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-2-source-pass-coverage-attribution"
PARENTS = ["level-1-coverage-denominator-contraction", "level-1-later-coverage-quality-source-match"]
COVERAGE = ["test-coverage-20261228t005609z", "test-coverage-20261229t011601z"]
QUALITY = "quality-20261229t054136z"
CONTEXT = "level-2-coverage-pass-nontransferability"


def require(condition, message):
    """Reject an unsupported published claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular data files confined to the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Read data without importing repository code or starting processes."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Resolve unique local evidence links with meaningful labels."""
    paths = []
    for entry in item["evidence"]:
        require(entry["path"].startswith(BASE) and entry["label"].strip(), "local labeled evidence")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations: " + item["id"])
    return paths


def main():
    """Resolve ancestry and independently recompute the new fact's claims."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 2, "level 2")
    require(fact["state"] == "synthesized" and fact["kind"] == "synthesis", "state/kind")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exact distinct direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and fact[field].strip(), "nonempty " + field)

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

    leaves = visit(IDENTITY, [])
    parent_leaves = [visit(identity, []) for identity in PARENTS]
    shared = parent_leaves[0] & parent_leaves[1]
    require(shared == {COVERAGE[1]} and leaves == set(COVERAGE + [QUALITY]), "three distinct raw ancestors, December 29 shared once")
    expected_paths = [BASE + "facts/synthesized/" + identity + ".json" for identity in PARENTS + [CONTEXT]]
    for identity, path in zip(PARENTS + [CONTEXT], expected_paths):
        require(len(index.get(identity, [])) == 1 and read(path) == index[identity][0], "citation resolves to unique fact")
    for entries in index.values():
        for other in entries:
            if other["id"] != IDENTITY and other.get("state") == "synthesized":
                require(set(other.get("derived_from", [])) != set(PARENTS), "no duplicate direct join")

    snapshots = []
    coverage = []
    for identity in COVERAGE:
        raw_path = BASE + "facts/raw/test-coverage/" + identity + ".json"
        receipt_path = BASE + "evidence/test-coverage/" + identity + ".json"
        expected_paths.extend([raw_path, receipt_path])
        raw, receipt = read(raw_path), read(receipt_path)
        require(raw == index[identity][0] and raw["state"] == "observed" and raw["kind"] == "observation", "terminal raw coverage")
        require(citations(raw) == [receipt_path], "original coverage receipt link")
        require(receipt["source"] == "test-coverage" and receipt["schema_version"] == "test-coverage.v1", "coverage receipt type")
        data, metrics = receipt["data"], receipt["data"]["metrics"]
        percentages = {unit: round(100 * metrics[unit + "_covered"] / metrics[unit + "_total"], 10) for unit in ("lines", "functions")}
        require(raw["observation"] == {"observed_at": receipt["observed_at"], "measurement_revision": data["source"]["revision"], "reported_files": metrics["reported_files"], "lines_percent": round(percentages["lines"], 2), "functions_percent": round(percentages["functions"], 2)}, "raw coverage agrees with receipt")
        require(data["source"]["revision"] == data["source"]["current_revision"] == data["map"]["revision"] == data["map"]["current_revision"], "source/map revisions align")
        require(data["source"]["state"] == data["map"]["state"] == "ok", "source/map states")
        require(data["truncated"] is True and receipt["query"]["limit"] == 8 and data["root_partial"] is False and data["warning_count"] == 0, "bounded ranking")
        snapshots.append({"fact_id": identity, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "source": data["source"], "map": data["map"], "metrics": metrics, "percentages": percentages, "ranked_population_total": data["total"], "truncated": data["truncated"], "root_partial": data["root_partial"], "warning_count": data["warning_count"]})
        coverage.append(data)

    earlier, later = coverage
    require(earlier["metrics"]["lines_covered"] == 11793 and earlier["metrics"]["lines_total"] == 16308 and later["metrics"]["lines_covered"] == 11790 and later["metrics"]["lines_total"] == 16302, "retained line counts")
    require(all(data["metrics"]["functions_covered"] == 1197 and data["metrics"]["functions_total"] == 1453 and data["metrics"]["reported_files"] == 210 for data in coverage), "stable functions and file count")
    require(earlier["ranked"] == later["ranked"], "same returned cohort, not full membership")
    cohort = later["ranked"]
    require(len(cohort) == len({row["path"] for row in cohort}) == 8, "eight distinct returned paths")
    require(all(row["metrics"]["lines_covered"] == row["metrics"]["functions_covered"] == 0 and row["state"] == "ok" and row["partial"] is False and row["score"] == 0 for row in cohort), "zero-covered cohort states")
    totals = {key: sum(row["metrics"][key] for row in cohort) for key in later["metrics"]}
    require(totals["lines_total"] == 119 and totals["functions_total"] == 19, "cohort totals")
    delta = {key: later["metrics"][key] - value for key, value in earlier["metrics"].items()}
    ratio_delta = round(100 * later["metrics"]["lines_covered"] / later["metrics"]["lines_total"] - 100 * earlier["metrics"]["lines_covered"] / earlier["metrics"]["lines_total"], 10)
    require(delta["lines_covered"] < 0 and delta["lines_total"] < 0 and ratio_delta > 0, "contraction with rising ratio")

    raw_path = BASE + "facts/raw/quality/" + QUALITY + ".json"
    receipt_path = BASE + "evidence/quality/" + QUALITY + ".json"
    expected_paths.extend([raw_path, receipt_path])
    raw, quality = read(raw_path), read(receipt_path)
    require(raw == index[QUALITY][0] and raw["state"] == "observed" and raw["kind"] == "observation" and citations(raw) == [receipt_path], "original quality receipt link")
    require(quality["source"] == "quality" and quality["schema_version"] == "quality.v1", "quality receipt type")
    runs = quality["data"]["runs"]
    require(len({run["record_id"] for run in runs}) == len(runs) == 9, "nine distinct saved executions")
    matching = [run for run in runs if run["revision"] == later["source"]["revision"]]
    require(len(matching) == 1, "unique exact later-source join")
    match = matching[0]
    require(match["revision"] == "2d436f491cc938b6a815a704ab8c61ca4271a288" and match["record_id"] == 13535 and match["state"] == "pass" and match["quality_outcome"] == "passed" and match["population"] == "main" and match["profile"] == "main-evidence", "separate later-source historical pass")
    outcomes = {value: sum(run["quality_outcome"] == value for run in runs) for value in sorted({run["quality_outcome"] for run in runs})}
    parsed = sum(run["parser_status"] != "unknown" for run in runs)
    require(parsed == 0, "parser evidence remains unknown")
    longest = max(runs, key=lambda run: run["duration_ms"])
    require(raw["observation"] == {"failed_cases": None, "longest_run_ms": longest["duration_ms"], "longest_run_record_id": longest["record_id"], "observed_at": quality["observed_at"], "outcomes": outcomes, "parsed_runs": parsed, "run_count": len(runs)}, "raw quality agrees with receipt")
    expected = {
        "ancestry": {"shared_level_0": sorted(shared), "unique_level_0": sorted(leaves), "distinct_raw_count": len(leaves)},
        "coverage": snapshots,
        "aggregate_delta": delta,
        "line_percentage_point_delta": ratio_delta,
        "persistent_returned_cohort": cohort,
        "persistent_cohort_totals_each": totals,
        "quality": {"fact_id": QUALITY, "observed_at": quality["observed_at"], "query": quality["query"], "limitations": quality["limitations"], "matching_later_runs": matching, "run_count": len(runs), "outcomes": outcomes, "parsed_runs": parsed, "failed_cases": None, "failure_signatures": quality["data"]["failure_signatures"], "retained_main_boundary": quality["data"]["retained_main_boundary"]},
        "linkage": {"later_source_match": True, "later_finish_same_utc_second": match["finished_at"][:19] == later["source"]["generated_at"][:19], "pass_transfer_from_earlier_source": False, "shared_execution_identity": "unknown", "suite_membership": "unknown", "environment_identity": "unknown", "full_reported_file_membership": "unknown", "test_improvement_attribution": "unknown"},
    }
    require(fact["comparison"] == expected, "published ancestry, arithmetic, source join and limits agree with original receipts")
    require(set(citations(fact)) == set(expected_paths), "direct parents, context, raw ancestors and receipts cited separately")
    print("PASS: fk683-coverage-synthesis-source-state; unique adjacent acyclic lineage; three raw ancestors, December 29 deduplicated; resolving citations; receipt-backed contraction, cohort and execution 13535 source join; explicit attribution limits")


if __name__ == "__main__":
    main()
