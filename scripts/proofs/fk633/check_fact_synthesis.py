"""Validate the retained coverage comparison as data without project execution."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-coverage-denominator-contraction"
PARENTS = ["test-coverage-20261228t005609z", "test-coverage-20261229t011601z"]
PUBLICATIONS = ["1876e903330b8fd49ac00cea5f7463485cc2410f", "20c96577549dbca5e94983273ff40dcb3843f890"]
CONTEXT = ["level-1-coverage-population-comparison", "level-1-persistent-zero-coverage-cohort", "level-1-coverage-quality-source-alignment", "level-2-test-confidence-evidence"]


def require(condition, message):
    """Reject an unsupported saved-data claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing regular evidence only inside this checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing input: " + path)
    return target


def read(path):
    """Parse JSON without importing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Check labeled, unique local citations."""
    paths = []
    for entry in item["evidence"]:
        require(entry["path"].startswith(BASE) and bool(entry["label"].strip()), "local labeled evidence")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations")
    return paths


def main():
    """Independently recompute published claims from original receipts."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 1, "level 1")
    require(fact["state"] == "synthesized" and fact["kind"] in ("comparison", "synthesis"), "synthesis state/kind")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exact direct lineage; no outcome evaluation")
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

    def visit(item, active):
        identity = item["id"]
        require(identity not in active and len(index.get(identity, [])) == 1, "unique acyclic identity: " + identity)
        require(item["schema_version"] == "fact.v2", "ancestry schema")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct inputs")
        require(not parents if item["level"] == 0 else len(parents) >= 2, "hierarchical input count")
        citations(item)
        for parent_id in parents:
            require(len(index.get(parent_id, [])) == 1, "resolving parent")
            parent = index[parent_id][0]
            require(parent["level"] == item["level"] - 1, "adjacent promotion")
            visit(parent, active + [identity])

    visit(fact, [])
    expected_paths = [BASE + "facts/synthesized/" + identity + ".json" for identity in CONTEXT]
    snapshots = []
    receipts = []
    for identity, publication in zip(PARENTS, PUBLICATIONS):
        raw_path = BASE + "facts/raw/test-coverage/" + identity + ".json"
        receipt_path = BASE + "evidence/test-coverage/" + identity + ".json"
        expected_paths.extend([raw_path, receipt_path])
        raw = read(raw_path)
        receipt = read(receipt_path)
        require(raw["id"] == identity and raw["state"] == "observed" and raw["kind"] == "observation", "raw observation")
        require(citations(raw) == [receipt_path], "original receipt linkage")
        require(receipt["schema_version"] == "test-coverage.v1" and receipt["source"] == "test-coverage", "receipt type")
        data = receipt["data"]
        metrics = data["metrics"]
        percentages = {unit: round(100 * metrics[unit + "_covered"] / metrics[unit + "_total"], 10) for unit in ("lines", "functions")}
        require(raw["observation"] == {"observed_at": receipt["observed_at"], "measurement_revision": data["source"]["revision"], "reported_files": metrics["reported_files"], "lines_percent": round(percentages["lines"], 2), "functions_percent": round(percentages["functions"], 2)}, "raw/receipt agreement")
        require(abs(data["root_score"] - percentages["lines"]) < 0.0000000001, "reported ratio")
        snapshots.append({"fact_id": identity, "publication_commit": publication, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "source": data["source"], "map": data["map"], "metrics": metrics, "percentages": percentages, "ranked_population_total": data["total"], "truncated": data["truncated"], "root_partial": data["root_partial"], "warning_count": data["warning_count"]})
        receipts.append(data)
    require(set(citations(fact)) == set(expected_paths), "direct inputs, receipts and novelty context")
    require(receipts[0]["ranked"] == receipts[1]["ranked"], "identical ranked cohort")
    cohort = receipts[0]["ranked"]
    require(len(cohort) == 8 and len({row["path"] for row in cohort}) == 8, "eight distinct returned paths")
    require(all(row["metrics"]["lines_covered"] == 0 and row["metrics"]["functions_covered"] == 0 and row["score"] == 0 and row["state"] == "ok" and row["partial"] is False for row in cohort), "zero covered cohort")
    totals = {key: sum(row["metrics"][key] for row in cohort) for key in cohort[0]["metrics"]}
    delta = {key: receipts[1]["metrics"][key] - receipts[0]["metrics"][key] for key in receipts[0]["metrics"]}
    pp = round(100 * receipts[1]["metrics"]["lines_covered"] / receipts[1]["metrics"]["lines_total"] - 100 * receipts[0]["metrics"]["lines_covered"] / receipts[0]["metrics"]["lines_total"], 10)
    require(delta["lines_covered"] == -3 and delta["lines_total"] == -6 and pp > 0, "contraction with rising percentage")
    require(delta["functions_covered"] == delta["functions_total"] == 0 and totals["lines_total"] == 119 and totals["functions_total"] == 19, "unchanged function counts and cohort totals")
    require(fact["comparison"] == {"snapshots": snapshots, "aggregate_delta": delta, "line_percentage_point_delta": pp, "persistent_returned_cohort": cohort, "persistent_cohort_totals_each": totals, "full_reported_file_membership": "unknown"}, "receipt-derived comparison")
    print("PASS: fk633 identity, adjacent acyclic lineage, citations, receipt provenance, arithmetic and unchanged zero cohort")


if __name__ == "__main__":
    main()
