"""Validate saved fact lineage and source joins without executing project code."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-2-coverage-pass-nontransferability"
PARENTS = ["level-1-coverage-denominator-contraction", "level-1-coverage-quality-source-alignment"]
COVERAGE = ["test-coverage-20261228t005609z", "test-coverage-20261229t011601z"]
QUALITY = "quality-20261228t034354z"
CONTEXT = ["level-2-test-confidence-evidence", "level-2-shared-quality-lineage"]


def require(condition, message):
    """Reject unsupported source-state claims."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve regular inputs confined to the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Read JSON only as data."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Validate each local, labeled citation without following context lineage."""
    paths = []
    for entry in item["evidence"]:
        require(entry["path"].startswith(BASE) and bool(entry["label"].strip()), "local labeled evidence")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations: " + item["id"])
    return paths


def main():
    """Independently resolve ancestry and recompute published numerical claims."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 2, "level 2")
    require(fact["state"] == "synthesized" and fact["kind"] == "synthesis", "synthesized state/kind")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exact two distinct direct parents")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)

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
        require(item["schema_version"] == "fact.v2" and type(item["level"]) is int, "ancestry schema/level")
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
    require(shared == {COVERAGE[0]} and leaves == set(COVERAGE + [QUALITY]), "three distinct raw ancestors, one shared")
    expected_paths = [BASE + "facts/synthesized/" + identity + ".json" for identity in PARENTS + CONTEXT]
    snapshots = []
    receipts = []
    for identity in COVERAGE:
        raw_path = BASE + "facts/raw/test-coverage/" + identity + ".json"
        receipt_path = BASE + "evidence/test-coverage/" + identity + ".json"
        expected_paths.extend([raw_path, receipt_path])
        raw = read(raw_path)
        receipt = read(receipt_path)
        require(raw["id"] == identity and raw["state"] == "observed" and raw["kind"] == "observation", "raw coverage identity")
        require(citations(raw) == [receipt_path], "raw coverage receipt link")
        require(receipt["schema_version"] == "test-coverage.v1" and receipt["source"] == "test-coverage", "coverage receipt type")
        data = receipt["data"]
        metrics = data["metrics"]
        percentages = {unit: round(100 * metrics[unit + "_covered"] / metrics[unit + "_total"], 10) for unit in ("lines", "functions")}
        require(raw["observation"] == {"observed_at": receipt["observed_at"], "measurement_revision": data["source"]["revision"], "reported_files": metrics["reported_files"], "lines_percent": round(percentages["lines"], 2), "functions_percent": round(percentages["functions"], 2)}, "raw coverage agrees with receipt")
        require(abs(data["root_score"] - percentages["lines"]) < 0.0000000001, "coverage score recomputation")
        require(data["source"]["revision"] == data["source"]["current_revision"] == data["map"]["revision"] == data["map"]["current_revision"], "source and map alignment")
        require(data["source"]["state"] == data["map"]["state"] == "ok", "source/map states")
        require(data["truncated"] and receipt["query"]["limit"] == 8 and not data["root_partial"] and data["warning_count"] == 0, "bounded coverage population")
        snapshots.append({"fact_id": identity, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "source": data["source"], "map": data["map"], "metrics": metrics, "percentages": percentages, "ranked_population_total": data["total"], "truncated": data["truncated"], "root_partial": data["root_partial"], "warning_count": data["warning_count"]})
        receipts.append(data)

    raw_quality_path = BASE + "facts/raw/quality/" + QUALITY + ".json"
    quality_path = BASE + "evidence/quality/" + QUALITY + ".json"
    expected_paths.extend([raw_quality_path, quality_path])
    raw_quality = read(raw_quality_path)
    require(citations(raw_quality) == [quality_path] and raw_quality["id"] == QUALITY, "raw quality receipt link")
    quality = read(quality_path)
    require(quality["schema_version"] == "quality.v1" and quality["source"] == "quality", "quality receipt type")
    runs = quality["data"]["runs"]
    require(len({run["record_id"] for run in runs}) == len(runs) == 10, "ten distinct retained runs")
    earlier, later = receipts
    joins = [[run for run in runs if run["revision"] == data["source"]["revision"]] for data in receipts]
    require([run["record_id"] for run in joins[0]] == [13353] and not joins[1], "exact earlier join and bounded later absence")
    run = joins[0][0]
    require(run["state"] == "pass" and run["quality_outcome"] == "passed" and run["population"] == "main" and run["profile"] == "main-evidence", "positive earlier quality evidence")
    require(earlier["source"]["revision"] == "e39bdf419976b007e0adfdba11b43fafaefc02f9" and later["source"]["revision"] == "2d436f491cc938b6a815a704ab8c61ca4271a288", "distinct measured sources")
    same_second = run["finished_at"][:19] == earlier["source"]["generated_at"][:19]
    require(same_second and run["finished_at"] != earlier["source"]["generated_at"], "same UTC second, distinct precision")
    require(earlier["ranked"] == later["ranked"], "unchanged returned cohort")
    cohort = earlier["ranked"]
    require(len(cohort) == len({row["path"] for row in cohort}) == 8, "eight distinct returned paths")
    require(all(row["metrics"]["lines_covered"] == row["metrics"]["functions_covered"] == 0 for row in cohort), "zero covered cohort")
    totals = {key: sum(row["metrics"][key] for row in cohort) for key in earlier["metrics"]}
    require(totals["lines_total"] == 119 and totals["functions_total"] == 19, "cohort totals")
    delta = {key: later["metrics"][key] - value for key, value in earlier["metrics"].items()}
    ratio_delta = round(100 * later["metrics"]["lines_covered"] / later["metrics"]["lines_total"] - 100 * earlier["metrics"]["lines_covered"] / earlier["metrics"]["lines_total"], 10)
    require(delta["lines_covered"] == -3 and delta["lines_total"] == -6 and ratio_delta > 0, "contraction with rising ratio")
    require(earlier["metrics"]["functions_covered"] == later["metrics"]["functions_covered"] == 1197 and earlier["metrics"]["functions_total"] == later["metrics"]["functions_total"] == 1453, "stable function coverage")
    outcomes = {value: sum(run["quality_outcome"] == value for run in runs) for value in sorted({run["quality_outcome"] for run in runs})}
    expected = {
        "ancestry": {"shared_level_0": sorted(shared), "unique_level_0": sorted(leaves), "distinct_raw_count": len(leaves)},
        "coverage": snapshots,
        "aggregate_delta": delta,
        "line_percentage_point_delta": ratio_delta,
        "persistent_returned_cohort": cohort,
        "persistent_cohort_totals_each": totals,
        "quality": {"fact_id": QUALITY, "observed_at": quality["observed_at"], "query": quality["query"], "matching_earlier_runs": joins[0], "matching_later_runs": joins[1], "run_count": len(runs), "outcomes": outcomes, "parsed_runs": sum(run["parser_status"] == "parsed" for run in runs), "retained_main_boundary": quality["data"]["retained_main_boundary"]},
        "linkage": {"earlier_revision_match": bool(joins[0]), "later_revision_match": bool(joins[1]), "earlier_finish_same_utc_second": same_second, "pass_transfer_to_later_source": False, "named_quality_receipt_only": True, "shared_execution_identity": "unknown", "suite_membership": "unknown", "environment_identity": "unknown", "full_reported_file_membership": "unknown"},
    }
    require(fact["comparison"] == expected, "published lineage, arithmetic, joins and limits agree with original receipts")
    require(set(citations(fact)) == set(expected_paths), "direct parents, raw ancestors, original receipts and novelty context")
    for identity in CONTEXT:
        require(len(index.get(identity, [])) == 1, "unique novelty context identity")
        require(index[identity][0]["derived_from"] != PARENTS, "distinct existing synthesis lineage")
    print("PASS: fk659-fact-lineage-and-source-join; adjacent acyclic lineage; three deduplicated raw ancestors; resolving citations; receipt-backed coverage arithmetic and eight-path cohort; earlier pass 13353, no later-source match in named receipt")


if __name__ == "__main__":
    main()
